package agent

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

func (a *agent) routes() http.Handler {
	r := chi.NewRouter()
	r.Use(agentProtocol)
	r.Post("/pair", handle(a.pair))
	r.With(a.authenticate).Get("/health", a.getHealth)

	r.Group(func(r chi.Router) {
		r.Use(a.authenticate, checkVersion)
		r.NotFound(handle(a.routeError))
		r.MethodNotAllowed(handle(a.routeError))
		r.Post("/unpair", handle(a.unpair))
		r.Get("/channel", a.channel)
		r.Get("/updates", handle(a.listUpdates))
		r.Get("/relays", a.listRelays)
		r.Delete("/shells/{id}", handle(a.deleteShell))

		r = r.With(requestTimeout)
		r.Get("/info", handle(a.getInfo))
		r.Get("/backup", handle(a.backup))
		r.Get("/stacks", handle(a.listStacks))
		r.Post("/images/inspect", handle(a.inspectImages))
		r.Post("/registry/request", handle(a.registryRequest))
		r.Get("/stacks/{name}", stackHandler(a.getStack))
		r.Post("/stacks/{name}", stackHandler(a.createStack))
		r.Put("/stacks/{name}", stackHandler(a.putStack))
		r.Delete("/stacks/{name}", stackHandler(a.deleteStack))
		r.Post("/stacks/{name}/shells", stackHandler(a.createShell))
		r.Post("/stacks/{name}/actions", stackHandler(a.stackAction))
		r.Get("/stacks/{name}/status", stackHandler(a.getStackStatus))
	})
	return r
}

func handle(fn func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); nil != err {
			respondError(w, r, err)
		}
	}
}

func stackHandler(fn func(http.ResponseWriter, *http.Request, string) error) http.HandlerFunc {
	return handle(func(w http.ResponseWriter, r *http.Request) error {
		name := r.PathValue("name")
		if !stackName.MatchString(name) {
			return invalidStackName()
		}
		return fn(w, r, name)
	})
}

func invalidStackName() error {
	return fault(400, "stack name must be 1-128 lowercase letters, digits, underscores or hyphens, starting with a letter or digit")
}

func (a *agent) routeError(_ http.ResponseWriter, r *http.Request) error {
	// Invalid stack names and missing shells take precedence over unknown methods and subpaths.
	if path, ok := strings.CutPrefix(r.URL.Path, "/stacks/"); ok {
		name, _, _ := strings.Cut(path, "/")
		if !stackName.MatchString(name) {
			return invalidStackName()
		}
	}
	if path, ok := strings.CutPrefix(r.URL.Path, "/shells/"); ok {
		id, _, _ := strings.Cut(path, "/")
		if nil == a.lookupShell(id) {
			return fault(404, "shell not found")
		}
	}
	return fault(404, "route not found")
}
