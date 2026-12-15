package agent

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"runtime"
	"sync"
	"time"

	"github.com/arabcoders/dcompose/internal/engine"
	"github.com/arabcoders/dcompose/internal/engine/docker"
	"github.com/arabcoders/dcompose/internal/engine/podman"
	"github.com/arabcoders/dcompose/internal/protocol"
	"golang.org/x/sync/singleflight"
)

type apiError struct {
	code    int
	message string
}

func (e *apiError) Error() string { return e.message }
func fault(code int, message string) error {
	return &apiError{code, message}
}

type agent struct {
	router     http.Handler
	ctx        context.Context
	config     config
	mu         sync.Mutex
	busy       map[string]bool
	active     int
	ops        map[string]*operation
	shells     map[string]*shellSession
	samplers   map[string]*statsSampler
	order      []string
	work       sync.WaitGroup
	events     *runtimeEvents
	registries *managedRegistries
	logs       *nodeLogBuffer
	engine     engine.Driver
	dns        hostCache

	infoFlight singleflight.Group
	updatesMu  sync.Mutex

	detachedExecutor engine.DetachedOperations
	selfContainer    *engine.SelfContainer
	selfErr          error
	operationsDir    string

	startedAt    time.Time
	pairingToken string
}

func newAgent(ctx context.Context, c config) *agent {
	a := &agent{
		ctx: ctx, config: c, busy: make(map[string]bool), ops: make(map[string]*operation), shells: make(map[string]*shellSession),
		samplers: make(map[string]*statsSampler), startedAt: time.Now().UTC(), events: newRuntimeEvents(), logs: &nodeLogBuffer{},
		dns: hostCache{entries: make(map[string]hostAddresses), lookup: net.DefaultResolver.LookupNetIP},
	}
	switch c.Global.Engine {
	case "podman":
		a.engine = podman.New(captureCommand)
	default:
		a.engine = docker.New(captureCommand)
	}
	if !c.Global.Paired {
		a.pairingToken = rand.Text()
	}
	a.router = a.routes()
	return a
}

// any (the interface{} alias) is limited to JSON encoding of the concrete response structs below.
func respond(w http.ResponseWriter, code int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(data)
}

func respondError(w http.ResponseWriter, r *http.Request, err error) {
	code := 500
	message := "Could not complete the request. Try again."
	if apiErr, ok := errors.AsType[*apiError](err); ok {
		code = apiErr.code
		message = apiErr.message
	} else if engineErr, ok := errors.AsType[*engine.Error](err); ok {
		code = engineErr.Code
		message = engineErr.Message
	}
	if 500 <= code || message != err.Error() {
		level := slog.LevelWarn
		if 500 <= code {
			level = slog.LevelError
		}
		if context.Canceled == r.Context().Err() {
			level = slog.LevelDebug
		}
		slog.Log(
			r.Context(),
			level,
			fmt.Sprintf("%s %s from peer %s failed (HTTP %d): %v", r.Method, r.URL.Path, r.RemoteAddr, code, err),
			"peer",
			r.RemoteAddr,
			"method",
			r.Method,
			"resource",
			r.URL.Path,
			"status",
			code,
			"error",
			err,
		)
	}
	respond(w, code, struct {
		Error string `json:"error"`
	}{message})
}

func decodeBody[T any](r *http.Request, target *T) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, (2<<20)+1))
	decoder.DisallowUnknownFields()
	if err := protocol.DecodeJSON(decoder, target); nil != err {
		if errors.Is(err, protocol.ErrTrailingJSON) {
			return fault(400, "expected one JSON object")
		}
		slog.Warn(
			fmt.Sprintf("Could not decode %s %s from peer %s: %v", r.Method, r.URL.Path, r.RemoteAddr, err),
			"peer",
			r.RemoteAddr,
			"method",
			r.Method,
			"resource",
			r.URL.Path,
			"error",
			err,
		)
		return fault(400, "Invalid JSON request.")
	}
	return nil
}

func (a *agent) lockStack(name string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.busy[name] {
		return fault(409, "stack has an active operation")
	}
	if nil != a.ctx.Err() {
		return fault(409, "node is shutting down")
	}
	a.busy[name] = true
	return nil
}

func (a *agent) unlockStack(name string) {
	a.mu.Lock()
	delete(a.busy, name)
	a.mu.Unlock()
	a.signalRuntime(name)
}

type nodeHealth struct {
	Status             string    `json:"status"`
	Version            string    `json:"version"`
	CommitSHA          string    `json:"commit_sha,omitempty"`
	BuildDate          string    `json:"build_date,omitempty"`
	Branch             string    `json:"branch,omitempty"`
	APIVersion         int       `json:"api_version"`
	OS                 string    `json:"os"`
	Arch               string    `json:"arch"`
	StartedAt          time.Time `json:"started_at"`
	ImageCheckInterval string    `json:"image_check_interval"`
}

func (a *agent) getHealth(w http.ResponseWriter, _ *http.Request) {
	respond(w, http.StatusOK, a.health())
}

func (a *agent) health() nodeHealth {
	return nodeHealth{
		Status: "ok", Version: version, APIVersion: protocol.AgentAPI,
		CommitSHA: commitSHA, BuildDate: buildDate, Branch: buildBranch,
		OS: runtime.GOOS, Arch: runtime.GOARCH, StartedAt: a.startedAt,
		ImageCheckInterval: a.config.Global.ImageCheckInterval,
	}
}

func (a *agent) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.router.ServeHTTP(w, r)
}

func exitCode(err error) int {
	if nil == err {
		return 0
	}
	var exit interface{ ExitCode() int }
	if errors.As(err, &exit) && 0 <= exit.ExitCode() {
		return exit.ExitCode()
	}
	return 1
}
