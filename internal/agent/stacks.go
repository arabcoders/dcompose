package agent

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"golang.org/x/sync/errgroup"
)

func (a *agent) listStacks(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	names, err := a.inventory()
	if nil != err {
		return err
	}
	type summary struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	stacks := make([]summary, len(names))
	var workers errgroup.Group
	workers.SetLimit(4)
	for i, name := range names {
		workers.Go(func() error {
			status := "unknown"
			if state, err := a.runtimeStatus(ctx, name); nil == err {
				status = state.Status
			}
			stacks[i] = summary{name, status}
			return nil
		})
	}
	_ = workers.Wait()
	respond(w, http.StatusOK, struct {
		Stacks []summary `json:"stacks"`
	}{stacks})
	return nil
}

func (a *agent) getStack(w http.ResponseWriter, r *http.Request, name string) error {
	ctx := r.Context()
	dir, err := a.stackPath(name, false)
	if nil != err {
		return err
	}
	file, err := composeFile(dir)
	if nil != err {
		return err
	}
	compose, _, err := readManagedCompose(file)
	if nil != err {
		return err
	}
	env, err := managedFile(dir, ".env")
	if nil != err {
		return err
	}
	s := stack{Name: name, Status: "unknown", Compose: string(compose), Services: []service{}}
	if s.Env, err = readOptional(env); nil != err {
		return err
	}
	if services, err := a.containers(ctx, name, dir); nil == err {
		s.Services = services
		s.Status = a.stackStatus(services)
	} else {
		if context.Canceled == ctx.Err() {
			slog.Debug(fmt.Sprintf("Container status request for stack %q was canceled: %v", name, err), "stack", name, "error", err)
		} else {
			slog.Error(fmt.Sprintf("Could not read container status for stack %q: %v", name, err), "stack", name, "error", err)
		}
	}
	respond(w, 200, s)
	return nil
}

func (a *agent) createStack(w http.ResponseWriter, r *http.Request, name string) error {
	var input struct {
		Compose   *string `json:"compose"`
		Env       string  `json:"env"`
		Overwrite bool    `json:"overwrite"`
	}
	if err := decodeBody(r, &input); nil != err {
		return err
	}
	if nil == input.Compose || "" == strings.TrimSpace(*input.Compose) {
		return fault(400, "compose must be a nonempty string")
	}
	if err := a.lockStack(name); nil != err {
		return err
	}
	defer a.unlockStack(name)
	if err := a.saveFiles(r.Context(), name, *input.Compose, input.Env, false, input.Overwrite); nil != err {
		if errors.Is(err, errUnmanagedStack) {
			return fault(http.StatusConflict, "destination stack is unmanaged and cannot be overwritten")
		}
		return err
	}
	respond(w, 200, struct {
		Name string `json:"name"`
	}{name})
	return nil
}

func (a *agent) putStack(w http.ResponseWriter, r *http.Request, name string) error {
	var input struct {
		Compose *string `json:"compose"`
		Env     *string `json:"env"`
	}
	if err := decodeBody(r, &input); nil != err {
		return err
	}
	if nil == input.Compose || nil == input.Env || "" == strings.TrimSpace(*input.Compose) {
		return fault(400, "compose and env strings are required. The compose string cannot be empty")
	}
	if err := a.lockStack(name); nil != err {
		return err
	}
	defer a.unlockStack(name)
	if err := a.save(r.Context(), name, *input.Compose, *input.Env); nil != err {
		return err
	}
	respond(w, 200, struct {
		Name string `json:"name"`
	}{name})
	return nil
}

func (a *agent) deleteStack(w http.ResponseWriter, r *http.Request, name string) error {
	return a.startOperation(r.Context(), w, name, "delete", "", false)
}

func (a *agent) getStackStatus(w http.ResponseWriter, r *http.Request, name string) error {
	state, err := a.runtimeStatus(r.Context(), name)
	if nil != err {
		return err
	}
	respond(w, http.StatusOK, state)
	return nil
}

func (a *agent) stackAction(w http.ResponseWriter, r *http.Request, name string) error {
	var input struct {
		Action    string `json:"action"`
		Service   string `json:"service"`
		Automatic bool   `json:"automatic,omitempty"`
	}
	if err := decodeBody(r, &input); nil != err {
		return err
	}
	if "delete" == input.Action {
		return fault(400, "use DELETE to delete a stack")
	}
	return a.startOperation(r.Context(), w, name, input.Action, input.Service, input.Automatic)
}
