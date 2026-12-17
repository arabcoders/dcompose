package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

var serviceName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

func (s *Server) nodeRoutes(r chi.Router) {
	r.NotFound(apiNotFound)
	r.MethodNotAllowed(apiNotFound)
	r.Get("/", s.listNodes)
	r.Route("/{node}", s.nodeProxyRoutes)
}

func (s *Server) nodeProxyRoutes(r chi.Router) {
	r.Use(s.requireNode)
	r.NotFound(apiNotFound)
	r.MethodNotAllowed(apiNotFound)

	r.Get("/health", s.nodeHealth)
	r.Get("/info", s.nodeInfo)
	r.Get("/updates", s.nodeUpdates)
	r.Get("/stacks", s.nodeStacks)
	r.Delete("/shells/{shell:"+identity.String()+"}", s.nodeCloseShell)
	r.Post("/images/check", s.nodeImages)

	r = r.With(requireStackName)
	const stackPath = "/stacks/{stack}"
	r.Get(stackPath, s.nodeStack)
	r.Post(stackPath, s.nodeCreateStack)
	r.Put(stackPath, s.nodeSaveStack)
	r.Delete(stackPath, s.nodeDeleteStack)
	r.Get(stackPath+"/status", s.nodeStackStatus)
	r.Post(stackPath+"/actions", s.nodeAction)
	r.Post(stackPath+"/shells", s.nodeShell)
	r.Post(stackPath+"/images/check", s.nodeStackImages)
}

func (s *Server) requireNode(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if "/" == chi.RouteContext(r.Context()).RoutePath || !identity.MatchString(r.PathValue("node")) {
			apiNotFound(w, r)
			return
		}
		config, _ := s.snapshot()
		node, ok := config.Nodes[r.PathValue("node")]
		if !ok {
			apiError(w, 404, "Node not found. Choose another node.")
			return
		}
		if node.Paused {
			apiError(w, http.StatusConflict, errNodePaused.Error())
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func requireStackName(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !stackName.MatchString(r.PathValue("stack")) {
			apiNotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) nodeHealth(w http.ResponseWriter, r *http.Request) {
	s.proxy(w, r, "/health", "check node health", "Could not check node health. Try again.")
}

func (s *Server) nodeInfo(w http.ResponseWriter, r *http.Request) {
	s.proxy(w, r, "/info", "load node information", "Could not load node information. Try again.")
}

func (s *Server) nodeUpdates(w http.ResponseWriter, r *http.Request) {
	response := s.proxyRequest(w, r, "/updates", "load update history", nil)
	if nil == response {
		return
	}
	// Older v1 agents do not expose update history.
	if http.StatusNotFound == response.StatusCode {
		_ = response.Body.Close()
		jsonResponse(w, http.StatusOK, map[string][]json.RawMessage{"updates": {}})
		return
	}
	response.forward(w, r, "Could not load update history. Try again.")
}

func (s *Server) nodeStacks(w http.ResponseWriter, r *http.Request) {
	s.proxy(w, r, "/stacks", "list stacks", "Could not load stacks. Try again.")
}

func (s *Server) nodeCloseShell(w http.ResponseWriter, r *http.Request) {
	shell := r.PathValue("shell")
	s.proxy(w, r, "/shells/"+shell, fmt.Sprintf("close shell %q", shell), "Could not close the shell. Try again.")
}

func (s *Server) nodeStack(w http.ResponseWriter, r *http.Request) {
	stack := r.PathValue("stack")
	response := s.proxyRequest(w, r, "/stacks/"+stack, fmt.Sprintf("load stack %q", stack), nil)
	if nil == response {
		return
	}
	payload := response.decode(w, r, "Could not load the stack. Try again.")
	if nil != payload {
		s.stackResponse(w, r, response.StatusCode, payload)
	}
}

func (s *Server) nodeStackStatus(w http.ResponseWriter, r *http.Request) {
	stack := r.PathValue("stack")
	response := s.proxyRequest(w, r, "/stacks/"+stack+"/status", fmt.Sprintf("load status for stack %q", stack), nil)
	if nil == response {
		return
	}
	payload := response.decode(w, r, "Could not load stack status. Try again.")
	if nil != payload {
		s.stackResponse(w, r, response.StatusCode, onlyFields(payload, "name", "status", "services", "busy"))
	}
}

func (s *Server) stackResponse(w http.ResponseWriter, r *http.Request, status int, payload map[string]json.RawMessage) {
	s.hubMu.Lock()
	s.imageRuntimeLocked(r.PathValue("node"), payload)
	s.hubMu.Unlock()
	jsonResponse(w, status, payload)
}

func (s *Server) nodeDeleteStack(w http.ResponseWriter, r *http.Request) {
	stack := r.PathValue("stack")
	response := s.proxyRequest(w, r, "/stacks/"+stack, fmt.Sprintf("delete stack %q", stack), nil)
	if nil != response {
		s.actionResponse(w, r, response, "Could not delete the stack. Try again.")
	}
}

func (s *Server) nodeImages(w http.ResponseWriter, r *http.Request) {
	input := &struct{}{}
	if 0 != r.ContentLength && !decodeBody(w, r, &input, 16<<10) {
		return
	}
	if nil == input {
		apiError(w, 400, "Invalid JSON request.")
		return
	}
	s.requestImageChecks(w, r, r.PathValue("node"), "", "")
}

func (s *Server) nodeStackImages(w http.ResponseWriter, r *http.Request) {
	input := &struct {
		Container json.RawMessage `json:"container"`
	}{}
	if 0 != r.ContentLength && !decodeBody(w, r, &input, 16<<10) {
		return
	}
	if nil == input {
		apiError(w, 400, "Invalid JSON request.")
		return
	}
	var container string
	if 0 != len(input.Container) {
		if err := json.Unmarshal(input.Container, &container); nil != err || "" == strings.TrimSpace(container) {
			apiError(w, 400, "Specify a nonempty container name.")
			return
		}
	}
	s.requestImageChecks(w, r, r.PathValue("node"), r.PathValue("stack"), container)
}

func (s *Server) nodeCreateStack(w http.ResponseWriter, r *http.Request) {
	input := struct {
		Compose   string `json:"compose"`
		Env       string `json:"env"`
		Overwrite bool   `json:"overwrite"`
	}{}
	if !decodeBody(w, r, &input, 4<<20) {
		return
	}
	if "" == strings.TrimSpace(input.Compose) {
		apiError(w, 400, "Compose content is required.")
		return
	}
	stack := r.PathValue("stack")
	body, _ := json.Marshal(input)
	response := s.proxyRequest(w, r, "/stacks/"+stack, fmt.Sprintf("create stack %q", stack), body)
	if nil == response {
		return
	}
	message := "Could not create the stack. Try again."
	if http.StatusConflict == response.StatusCode {
		message = "The destination stack already exists or is busy."
	}
	s.actionResponse(w, r, response, message)
}

func (s *Server) nodeSaveStack(w http.ResponseWriter, r *http.Request) {
	input := struct {
		Compose string `json:"compose"`
		Env     string `json:"env"`
	}{}
	if !decodeBody(w, r, &input, 4<<20) {
		return
	}
	if "" == strings.TrimSpace(input.Compose) {
		apiError(w, 400, "Compose content is required.")
		return
	}
	stack := r.PathValue("stack")
	body, _ := json.Marshal(input)
	response := s.proxyRequest(w, r, "/stacks/"+stack, fmt.Sprintf("save stack %q", stack), body)
	if nil == response {
		return
	}
	message := "Could not save the stack. Try again."
	if http.StatusBadRequest == response.StatusCode {
		message = "Compose validation failed. Check the Compose and .env files."
	}
	response.forward(w, r, message)
}

func (s *Server) nodeAction(w http.ResponseWriter, r *http.Request) {
	input := struct {
		Action  string `json:"action"`
		Service string `json:"service,omitempty"`
	}{}
	if !decodeBody(w, r, &input, 16<<10) {
		return
	}
	switch input.Action {
	case "deploy", "start", "stop", "restart", "pull", "update", "down":
	default:
		apiError(w, 400, "Invalid stack action.")
		return
	}
	if "" != input.Service &&
		(!serviceName.MatchString(input.Service) || ("start" != input.Action && "stop" != input.Action && "restart" != input.Action && "update" != input.Action)) {
		apiError(w, 400, "Use a valid service name with start, stop, restart or update only.")
		return
	}
	stack := r.PathValue("stack")
	nodeID := r.PathValue("node")
	operation := fmt.Sprintf("%s stack %q", input.Action, stack)
	if "" != input.Service {
		operation = fmt.Sprintf("%s service %q in stack %q", input.Action, input.Service, stack)
	}
	if "deploy" == input.Action || "start" == input.Action || "pull" == input.Action || "update" == input.Action {
		if err := s.awaitRegistries(r.Context(), nodeID); nil != err {
			if errors.Is(err, errNodePaused) {
				proxyError(w, err)
				return
			}
			config, _ := s.snapshot()
			label := nodeLogLabel(config.Nodes[nodeID])
			slog.Error(
				fmt.Sprintf("Could not %s on %s: %v", operation, label, err),
				"node",
				label,
				"operation",
				operation,
				"status",
				http.StatusServiceUnavailable,
				"error",
				err,
			)
			apiError(
				w,
				http.StatusServiceUnavailable,
				"Registry credentials are not synchronized with this node. Check registry settings or reconnect the node.",
			)
			return
		}
	}
	body, _ := json.Marshal(input)
	response := s.proxyRequest(w, r, "/stacks/"+stack+"/actions", operation, body)
	if nil != response {
		s.actionResponse(w, r, response, "Could not run the stack action. Try again.")
	}
}

func (s *Server) nodeShell(w http.ResponseWriter, r *http.Request) {
	input := struct {
		Container string `json:"container"`
		Shell     string `json:"shell"`
		Cols      int    `json:"cols"`
		Rows      int    `json:"rows"`
	}{Shell: "sh", Cols: 120, Rows: 30}
	if !decodeBody(w, r, &input, 16<<10) {
		return
	}
	if "" == strings.TrimSpace(input.Container) ||
		("sh" != input.Shell && "bash" != input.Shell && "ash" != input.Shell && "dash" != input.Shell && "busybox" != input.Shell) ||
		!validSize(input.Cols, input.Rows) {
		apiError(w, 400, "Specify a container, an allowed shell (sh, bash, ash, dash or busybox), and 1-500 columns and rows.")
		return
	}
	stack := r.PathValue("stack")
	operation := fmt.Sprintf("open a %s shell in container %q for stack %q", input.Shell, input.Container, stack)
	body, _ := json.Marshal(input)
	response := s.proxyRequest(w, r, "/stacks/"+stack+"/shells", operation, body)
	if nil != response {
		message := "Could not open the shell. Try again."
		if http.StatusUnprocessableEntity == response.StatusCode {
			message = "The selected shell or a required tool is missing."
			if "busybox" == input.Shell {
				message = "Check the node's static BusyBox binary and whether the container root allows writes and execution."
			}
		}
		response.forward(w, r, message)
	}
}

func (s *Server) actionResponse(w http.ResponseWriter, r *http.Request, response *proxyResponse, safeMessage string) {
	payload := response.decode(w, r, safeMessage)
	if nil == payload {
		return
	}
	if http.StatusAccepted != response.StatusCode {
		jsonResponse(w, response.StatusCode, payload)
		return
	}
	operation, label := response.operation, response.label
	var status, relay string
	_ = json.Unmarshal(payload["status"], &status)
	_ = json.Unmarshal(payload["relay"], &relay)
	if "accepted" != status || ("" != relay && !identity.MatchString(relay)) {
		slog.Error(
			fmt.Sprintf("Could not %s on %s: invalid action acceptance response", operation, label),
			"node",
			label,
			"operation",
			operation,
		)
		apiError(w, http.StatusBadGateway, "Could not run the stack action. Check the node logs.")
		return
	}
	if "" != relay {
		s.startRelay(r.PathValue("node"), relay)
	}
	jsonResponse(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}
