package server

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/arabcoders/dcompose/internal/engine"
	"github.com/arabcoders/dcompose/internal/engine/registry"
	"github.com/arabcoders/dcompose/internal/protocol"
)

func imageRequests(f *imageNodeFixture) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func imageActions(f *imageNodeFixture) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.actions...)
}

func TestImageBackground(t *testing.T) {
	f := imageNode(t, imageService("web"))
	s := imageServer(t, f, true)
	startChannels(t, s)
	_ = nextConnection(t, f.channel)
	awaitImage(t, func() bool { return "available" == imageStatus(s, "home", "demo", "web") })
	if 3 != imageRequests(f) {
		t.Fatal("server did not perform one metadata lookup through the node", imageRequests(f))
	}
	s.hubMu.Lock()
	watchers := len(s.watchers)
	s.hubMu.Unlock()
	if 0 != watchers {
		t.Fatal("background checks required a browser")
	}
	for _, path := range []string{"/api/nodes/home/stacks/demo", "/api/nodes/home/stacks/demo/status"} {
		response := perform(t, s, "GET", path, "")
		if 200 != response.Code || !strings.Contains(response.Body.String(), `"image_update":{"status":"available"`) {
			t.Fatal("HTTP runtime did not use server comparison state", response.Code, response.Body.String())
		}
	}
	w := perform(t, s, "POST", "/api/nodes/home/stacks/demo/images/check", "")
	if 202 != w.Code || `{"status":"checking"}` != strings.TrimSpace(w.Body.String()) {
		t.Fatal(w.Code, w.Body.String())
	}
	awaitImage(t, func() bool {
		s.hubMu.Lock()
		defer s.hubMu.Unlock()
		state := s.images.stacks[imageStackKey{"home", "demo"}]
		return !state.manual && !state.inflight
	})
	if 3 != imageRequests(f) || "available" != imageStatus(s, "home", "demo", "web") {
		t.Fatal("manual check repeated a known available lookup", imageRequests(f))
	}
}

func TestImageManualScope(t *testing.T) {
	f := imageNode(t, imageService("web"), imageService("worker"))
	s := imageServer(t, f, false)
	startChannels(t, s)
	_ = nextConnection(t, f.channel)
	imageReady(t, s, "home")
	w := perform(t, s, "POST", "/api/nodes/home/stacks/demo/images/check", `{"container":"web"}`)
	if 202 != w.Code {
		t.Fatal(w.Code, w.Body.String())
	}
	awaitImage(t, func() bool { return "available" == imageStatus(s, "home", "demo", "web") })
	if "" != imageStatus(s, "home", "demo", "worker") || 3 != imageRequests(f) || 0 != len(imageActions(f)) {
		t.Fatal("manual selection checked another container or started an update")
	}
	if w := perform(t, s, "POST", "/api/nodes/home/stacks/demo/images/check", `{"container":"outside"}`); 404 != w.Code {
		t.Fatal("container outside stack accepted", w.Code)
	}
	if w := perform(t, s, "POST", "/api/nodes/home/stacks/missing/images/check", ""); 404 != w.Code {
		t.Fatal("missing stack accepted", w.Code)
	}
}

func TestImageManualSharedRef(t *testing.T) {
	f := imageNode(t, imageService("web"), imageService("worker"))
	s := imageServer(t, f, false)
	startChannels(t, s)
	_ = nextConnection(t, f.channel)
	imageReady(t, s, "home")
	if w := perform(t, s, "POST", "/api/nodes/home/images/check", ""); 202 != w.Code {
		t.Fatal(w.Code, w.Body.String())
	}
	awaitImage(t, func() bool { return "available" == imageStatus(s, "home", "demo", "worker") })
	if 3 != imageRequests(f) {
		t.Fatal("replicas repeated a forced metadata lookup", imageRequests(f))
	}
	if w := perform(t, s, "POST", "/api/nodes/home/stacks/demo/images/check", `{"container":"web"}`); 202 != w.Code {
		t.Fatal(w.Code, w.Body.String())
	}
	awaitImage(t, func() bool {
		s.hubMu.Lock()
		defer s.hubMu.Unlock()
		state := s.images.stacks[imageStackKey{"home", "demo"}]
		return !state.manual && !state.inflight
	})
	if 3 != imageRequests(f) {
		t.Fatal("manual check repeated a known shared lookup", imageRequests(f))
	}
	if "available" != imageStatus(s, "home", "demo", "worker") {
		t.Fatal("manual refresh discarded an unselected comparison")
	}
}

func TestImageAvailableExpiry(t *testing.T) {
	for _, interval := range []string{"", "30m"} {
		t.Run("interval="+interval, func(t *testing.T) {
			service := imageService("web")
			service.CheckInterval = interval
			f := imageNode(t, service)
			s := imageServer(t, f, "" == interval)
			now := time.Now().UTC()
			var clock atomic.Int64
			clock.Store(now.UnixNano())
			s.images.now = func() time.Time { return time.Unix(0, clock.Load()).UTC() }
			s.registryClient.Now = s.images.now
			startChannels(t, s)
			_ = nextConnection(t, f.channel)
			awaitImage(t, func() bool { return "available" == imageStatus(s, "home", "demo", "web") })
			awaitImage(t, func() bool {
				s.hubMu.Lock()
				defer s.hubMu.Unlock()
				return !s.images.stacks[imageStackKey{"home", "demo"}].inflight
			})
			s.hubMu.Lock()
			state := s.images.stacks[imageStackKey{"home", "demo"}]
			checked := state.checked["web"]
			// Registry cache expiry or eviction must not discard known availability.
			clear(s.images.cache)
			clock.Store(now.Add(7 * time.Hour).UnixNano())
			s.scheduleImagesLocked()
			work := s.imageWorkLocked(imageStackKey{"home", "demo"}, state)
			retained := state.checked["web"]
			s.hubMu.Unlock()
			if work || "available" != retained.update.Status || !checked.update.CheckedAt.Equal(*retained.update.CheckedAt) ||
				3 != imageRequests(f) {
				t.Fatal("known availability expired or scheduled another lookup", work, imageRequests(f))
			}
		})
	}
}

func TestImageManualMixed(t *testing.T) {
	for _, scope := range []string{"/api/nodes/home/images/check", "/api/nodes/home/stacks/demo/images/check"} {
		t.Run(scope, func(t *testing.T) {
			f := imageNode(t, imageService("web"), imageService("worker"))
			f.local["worker"] = "sha256:" + strings.Repeat("a", 64)
			s := imageServer(t, f, false)
			startChannels(t, s)
			_ = nextConnection(t, f.channel)
			imageReady(t, s, "home")
			if w := perform(t, s, "POST", scope, ""); 202 != w.Code {
				t.Fatal(w.Code, w.Body.String())
			}
			awaitImage(t, func() bool { return "current" == imageStatus(s, "home", "demo", "worker") })
			s.hubMu.Lock()
			checked := s.images.stacks[imageStackKey{"home", "demo"}].checked["web"]
			s.hubMu.Unlock()
			f.mu.Lock()
			f.metadata = func(r *http.Request) *http.Response { return metadataResponse(r, 503, "provider unavailable") }
			f.mu.Unlock()
			if w := perform(t, s, "POST", scope, ""); 202 != w.Code {
				t.Fatal(w.Code, w.Body.String())
			}
			awaitImage(t, func() bool { return "error" == imageStatus(s, "home", "demo", "worker") })
			s.hubMu.Lock()
			retained := s.images.stacks[imageStackKey{"home", "demo"}].checked["web"]
			s.hubMu.Unlock()
			if "available" != retained.update.Status || !checked.update.CheckedAt.Equal(*retained.update.CheckedAt) ||
				4 != imageRequests(f) {
				t.Fatal("mixed check replaced known availability or skipped the current image", retained.update, imageRequests(f))
			}
		})
	}
}

func TestImageLocalChange(t *testing.T) {
	f := imageNode(t, imageService("web"))
	f.local["web"] = "sha256:" + strings.Repeat("c", 64)
	s := imageServer(t, f, false)
	startChannels(t, s)
	_ = nextConnection(t, f.channel)
	imageReady(t, s, "home")
	if w := perform(t, s, "POST", "/api/nodes/home/stacks/demo/images/check", ""); 202 != w.Code {
		t.Fatal(w.Code, w.Body.String())
	}
	awaitImage(t, func() bool { return "available" == imageStatus(s, "home", "demo", "web") })
	f.mu.Lock()
	f.local["web"] = "sha256:" + strings.Repeat("a", 64)
	f.mu.Unlock()
	if w := perform(t, s, "POST", "/api/nodes/home/stacks/demo/images/check", ""); 202 != w.Code {
		t.Fatal(w.Code, w.Body.String())
	}
	awaitImage(t, func() bool { return "current" == imageStatus(s, "home", "demo", "web") })
	if 4 != imageRequests(f) {
		t.Fatal("changed local image reused known availability", imageRequests(f))
	}
}

func TestImageCheckWaitsForStack(t *testing.T) {
	service := imageService("web")
	s := imageServer(t, imageNode(t, service), true)
	assumeRegistriesApplied(s)
	key := imageStackKey{"home", "demo"}
	state := newImageStack()
	state.services = []engine.Service{service}
	s.images.stacks[key] = state
	services, err := json.Marshal(state.services)
	if nil != err {
		t.Fatal(err)
	}
	payload := map[string]json.RawMessage{"services": services}
	action := map[string]json.RawMessage{"name": json.RawMessage(`"demo"`), "phase": json.RawMessage(`"start"`)}

	s.stackActionLocked(key.node, action)
	s.decorateImagesLocked(key, payload)
	var decorated []engine.Service
	if err := json.Unmarshal(payload["services"], &decorated); nil != err {
		t.Fatal(err)
	}
	if nil != decorated[0].ImageUpdate || s.imageWorkLocked(key, state) {
		t.Fatal("busy stack reported or scheduled a check")
	}

	action["phase"] = json.RawMessage(`"exit"`)
	s.stackActionLocked(key.node, action)
	s.decorateImagesLocked(key, payload)
	if err := json.Unmarshal(payload["services"], &decorated); nil != err {
		t.Fatal(err)
	}
	if nil == decorated[0].ImageUpdate || "checking" != decorated[0].ImageUpdate.Status ||
		!s.imageWorkLocked(key, state) {
		t.Fatal("idle stack did not report and schedule its pending check")
	}
}

func TestImageCheckIntervals(t *testing.T) {
	weekly, ignored := imageService("weekly"), imageService("ignored")
	weekly.CheckInterval, ignored.CheckInterval = "1w", "off"
	f := imageNode(t, weekly, ignored)
	f.local[weekly.Name] = "sha256:" + strings.Repeat("a", 64)
	s := imageServer(t, f, true)
	assumeRegistriesApplied(s)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s.images.now = func() time.Time { return now }
	s.registryClient.Now = s.images.now
	key := imageStackKey{"home", "demo"}
	state := newImageStack()
	s.images.stacks[key] = state
	state.services = []engine.Service{weekly, ignored}

	s.scheduleImagesLocked()
	s.refreshImages(key)
	if 1 != len(state.checked) || "current" != state.checked[weekly.Name].update.Status {
		t.Fatal("unexpected scheduled checks", state.checked)
	}
	now = now.Add(7*24*time.Hour - time.Second)
	s.scheduleImagesLocked()
	if s.imageWorkLocked(key, state) {
		t.Fatal("check scheduled before the weekly interval")
	}
	now = now.Add(time.Second)
	s.scheduleImagesLocked()
	if 1 != len(state.custom) || !state.custom[weekly.Name] {
		t.Fatal("unexpected checks after one week", state.custom)
	}
	s.imageCheckFailed(key, state.revision, context.DeadlineExceeded)
	if _, exists := state.checked[ignored.Name]; exists {
		t.Fatal("background failure affected disabled service")
	}

	state.manual = true
	state.selected = map[string]bool{ignored.Name: true}
	s.refreshImages(key)
	if !state.checked[ignored.Name].available(ignored) {
		t.Fatal("manual check skipped disabled service")
	}
}

func TestImageRuntimeDefaultsChange(t *testing.T) {
	service := imageService("web")
	service.CheckInterval = "30m"
	f := imageNode(t, service)
	s := imageServer(t, f, false)
	assumeRegistriesApplied(s)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s.images.now = func() time.Time { return now }
	s.registryClient.Now = s.images.now
	key := imageStackKey{"home", "demo"}
	state := newImageStack()
	s.images.stacks[key] = state
	state.services = []engine.Service{service}
	s.scheduleImagesLocked()
	s.refreshImages(key)
	if "available" != state.checked[service.Name].update.Status || !now.Add(30*time.Minute).Equal(state.next[service.Name]) {
		t.Fatal("unexpected initial image check", state.checked, state.next)
	}
	send := func(service engine.Service) {
		t.Helper()
		data, err := json.Marshal([]engine.Service{service})
		if nil != err {
			t.Fatal(err)
		}
		s.imageRuntimeLocked("home", map[string]json.RawMessage{"name": json.RawMessage(`"demo"`), "services": data})
	}

	state.custom[service.Name] = true
	state.autoPending[service.Service] = service.ID
	state.autoNext[service.Service] = now
	service.CheckInterval = "1h"
	send(service)
	if _, exists := state.next[service.Name]; exists || "" != state.timerIDs[service.Name] ||
		state.custom[service.Name] || 0 != len(state.autoPending) || 0 != len(state.autoNext) {
		t.Fatal(
			"interval change retained stale schedule state",
			state.next,
			state.timerIDs,
			state.custom,
			state.autoPending,
			state.autoNext,
		)
	}
	s.scheduleImagesLocked()
	if !now.Add(time.Hour).Equal(state.next[service.Name]) || service.ID != state.timerIDs[service.Name] {
		t.Fatal("interval change did not reschedule", state.next, state.timerIDs)
	}

	state.autoPending[service.Service] = service.ID
	state.autoNext[service.Service] = now
	service.AutoUpdate = true
	send(service)
	if 0 != len(state.autoPending) || 0 != len(state.autoNext) {
		t.Fatal("auto update change retained stale queue", state.autoPending, state.autoNext)
	}
	if "available" != state.checked[service.Name].update.Status {
		t.Fatal("scheduling change discarded known image state")
	}

	state.autoPending[service.Service] = service.ID
	state.autoNext[service.Service] = now
	service.AutoUpdate = false
	send(service)
	if 0 != len(state.autoPending) || 0 != len(state.autoNext) || s.imageWorkLocked(key, state) {
		t.Fatal("disabled auto update remained queued", state.autoPending, state.autoNext)
	}

	state.custom[service.Name] = true
	state.autoPending[service.Service] = service.ID
	state.autoNext[service.Service] = now
	service.CheckInterval = "off"
	send(service)
	if _, exists := state.next[service.Name]; exists || "" != state.timerIDs[service.Name] || state.custom[service.Name] ||
		0 != len(state.autoPending) || 0 != len(state.autoNext) || s.imageWorkLocked(key, state) {
		t.Fatal("disabled checks retained queued work", state)
	}
}

func TestImageInspectFailure(t *testing.T) {
	s := imageServer(t, imageNode(t), false)
	key := imageStackKey{"home", "demo"}
	state := newImageStack()
	state.services = []engine.Service{imageService("web"), imageService("worker")}
	at := time.Now().UTC()
	state.checked["web"] = checkedImage{
		id:     "web-id",
		image:  state.services[0].Image,
		update: engine.ImageUpdate{Status: "available", CheckedAt: &at},
	}
	s.images.stacks[key] = state
	s.imageCheckFailed(key, state.revision, context.DeadlineExceeded)
	if "available" != state.checked["web"].update.Status || "error" != state.checked["worker"].update.Status {
		t.Fatal("stack inspection failure replaced known availability", state.checked)
	}
}

func TestImageAvailableAuto(t *testing.T) {
	for _, interval := range []string{"", "30m"} {
		t.Run("interval="+interval, func(t *testing.T) {
			service := imageService("web")
			service.CheckInterval = interval
			f := imageNode(t, service)
			handler := f.channel.http
			f.channel.http = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/actions") && 3 != imageRequests(f) {
					t.Error("automatic update repeated a known available lookup", imageRequests(f))
				}
				handler.ServeHTTP(w, r)
			})
			s := imageServer(t, f, "" == interval)
			now := time.Now().UTC()
			var clock atomic.Int64
			clock.Store(now.UnixNano())
			s.images.now = func() time.Time { return time.Unix(0, clock.Load()).UTC() }
			s.registryClient.Now = s.images.now
			startChannels(t, s)
			conn := nextConnection(t, f.channel)
			awaitImage(t, func() bool { return "available" == imageStatus(s, "home", "demo", "web") })
			service.AutoUpdate = true
			f.mu.Lock()
			f.services["demo"][0] = service
			f.mu.Unlock()
			payload, _ := json.Marshal(map[string]any{"name": "demo", "status": "running", "services": []engine.Service{service}})
			sendRuntime(t, conn, "stack.runtime", string(payload))
			clock.Store(now.Add(31 * time.Minute).UnixNano())
			awaitImage(t, func() bool { return 1 == len(imageActions(f)) })
			awaitImage(t, func() bool { return "current" == imageStatus(s, "home", "demo", "web") })
		})
	}
}

func TestImageSequentialUpdates(t *testing.T) {
	web, worker, stopped := imageService("web"), imageService("worker"), imageService("stopped")
	web.AutoUpdate, worker.AutoUpdate, stopped.AutoUpdate = true, true, true
	web.CheckInterval, worker.CheckInterval, stopped.CheckInterval = "30m", "30m", "30m"
	stopped.State = "exited"
	f := imageNode(t, web, worker, stopped)
	s := imageServer(t, f, false)
	startChannels(t, s)
	_ = nextConnection(t, f.channel)
	awaitImage(t, func() bool { return 2 == len(imageActions(f)) })
	actions := imageActions(f)
	if "web,worker" != strings.Join(actions, ",") {
		t.Fatal("automatic updates were not running-only and service sequential", actions)
	}
	// The refresh publishes each status before pruning replaced container IDs.
	awaitImage(t, func() bool {
		s.hubMu.Lock()
		defer s.hubMu.Unlock()
		state := s.images.stacks[imageStackKey{"home", "demo"}]
		return !state.inflight && "current" == state.checked["worker"].update.Status
	})
	s.hubMu.Lock()
	state := s.images.stacks[imageStackKey{"home", "demo"}]
	remaining := len(state.autoPending)
	s.hubMu.Unlock()
	if 0 != remaining {
		t.Fatal("updated services remained queued", remaining)
	}
}

func TestImageManualNoAutomatic(t *testing.T) {
	service := imageService("web")
	service.AutoUpdate = true
	f := imageNode(t, service)
	s := imageServer(t, f, false)
	startChannels(t, s)
	_ = nextConnection(t, f.channel)
	imageReady(t, s, "home")
	if w := perform(t, s, "POST", "/api/nodes/home/stacks/demo/images/check", ""); 202 != w.Code {
		t.Fatal(w.Code)
	}
	awaitImage(t, func() bool { return "available" == imageStatus(s, "home", "demo", "web") })
	if 0 != len(imageActions(f)) {
		t.Fatal("manual-only lookup initiated an automatic update")
	}
}

func TestImageMetadataNonblocking(t *testing.T) {
	f := imageNode(t, imageService("web"))
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	f.metadata = func(request *http.Request) *http.Response {
		once.Do(func() { close(entered) })
		select {
		case <-release:
		case <-request.Context().Done():
		}
		return nativeMetadata(request)
	}
	s := imageServer(t, f, true)
	startChannels(t, s)
	conn := nextConnection(t, f.channel)
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("metadata did not start")
	}
	sendRuntime(t, conn, "stack.runtime", `{"name":"other","status":"stopped","services":[]}`)
	awaitCache(t, s, `"name":"other"`, "")
	close(release)
	awaitImage(t, func() bool { return "available" == imageStatus(s, "home", "demo", "web") })
}

func TestImageInvalidation(t *testing.T) {
	f := imageNode(t, imageService("web"))
	s := imageServer(t, f, true)
	startChannels(t, s)
	conn := nextConnection(t, f.channel)
	awaitImage(t, func() bool { return "available" == imageStatus(s, "home", "demo", "web") })
	data, _ := json.Marshal(protocol.ImageInvalidated{Stack: "demo", Refs: []string{"docker.io/library/nginx:latest"}})
	sendRuntime(t, conn, "images.invalidated", string(data))
	awaitImage(t, func() bool { return 4 == imageRequests(f) && "available" == imageStatus(s, "home", "demo", "web") })
	// Same reference, new container identity must force a new central observation.
	f.mu.Lock()
	f.services["demo"][0].ID = "replacement"
	runtime, _ := json.Marshal(map[string]any{"name": "demo", "status": "running", "services": f.services["demo"]})
	f.mu.Unlock()
	sendRuntime(t, conn, "stack.runtime", string(runtime))
	awaitImage(t, func() bool { return 5 == imageRequests(f) && "available" == imageStatus(s, "home", "demo", "web") })
	// A changed image reference must invalidate availability even with the same container ID.
	f.mu.Lock()
	f.services["demo"][0].Image = "docker.io/library/nginx:stable"
	runtime, _ = json.Marshal(map[string]any{"name": "demo", "status": "running", "services": f.services["demo"]})
	f.mu.Unlock()
	sendRuntime(t, conn, "stack.runtime", string(runtime))
	awaitImage(t, func() bool { return 8 == imageRequests(f) && "available" == imageStatus(s, "home", "demo", "web") })
}

func TestImageCooldownRestart(t *testing.T) {
	f := imageNode(t, imageService("web"))
	f.metadata = func(r *http.Request) *http.Response {
		response := metadataResponse(r, 429, `{"errors":[{"message":"quota exhausted"}]}`)
		response.Header.Set("Retry-After", "3600")
		return response
	}
	s := imageServer(t, f, true)
	s.config.path = filepath.Join(t.TempDir(), "dcompose.toml")
	startChannels(t, s)
	_ = nextConnection(t, f.channel)
	awaitImage(t, func() bool { return "error" == imageStatus(s, "home", "demo", "web") })
	if 1 != imageRequests(f) {
		t.Fatal("registry limit retried", imageRequests(f))
	}
	if w := perform(t, s, "POST", "/api/nodes/home/stacks/demo/images/check", ""); 202 != w.Code {
		t.Fatal(w.Code)
	}
	awaitImage(t, func() bool { return "error" == imageStatus(s, "home", "demo", "web") })
	if 1 != imageRequests(f) {
		t.Fatal("manual check bypassed provider cooldown")
	}
	s.Close()
	restarted := imageServer(t, f, true)
	restarted.config.path = s.config.path
	startChannels(t, restarted)
	_ = nextConnection(t, f.channel)
	awaitImage(t, func() bool { return "error" == imageStatus(restarted, "home", "demo", "web") })
	if 1 != imageRequests(f) || 1 != len(restarted.registryClient.Cooldowns()) {
		t.Fatal("server restart discarded account cooldown")
	}
}

func TestImageCacheRestart(t *testing.T) {
	service := imageService("web")
	service.CheckInterval = "30m"
	f := imageNode(t, service)
	f.local["web"] = "sha256:" + strings.Repeat("a", 64)
	path := filepath.Join(t.TempDir(), "dcompose.toml")
	checkedAt := time.Date(2026, 11, 19, 6, 0, 0, 0, time.UTC)
	now := checkedAt
	key := imageStackKey{"home", "demo"}
	restart := func(password string) *Server {
		s := imageServer(t, f, false)
		s.config.path = path
		s.config.Registries[0].auth["password"] = password
		s.registrySync = registrySnapshot(s.config.Registries)
		s.images.now = func() time.Time { return now }
		s.registryClient.Now = s.images.now
		s.loadImageObservations()
		assumeRegistriesApplied(s)
		s.images.stacks[key] = newImageStack()
		s.images.stacks[key].services = []engine.Service{service}
		s.scheduleImagesLocked()
		s.refreshImages(key)
		return s
	}
	check := func(s *Server, requests int, observed time.Time) {
		t.Helper()
		update := s.images.stacks[key].checked["web"].update
		if "current" != update.Status || nil == update.CheckedAt || !observed.Equal(*update.CheckedAt) || requests != imageRequests(f) {
			t.Fatalf(
				"check = %+v, registry requests = %d; want observation at %v and %d requests",
				update,
				imageRequests(f),
				observed,
				requests,
			)
		}
	}

	s := restart("test-secret")
	check(s, 3, checkedAt)
	data, err := os.ReadFile(s.images.observationsFile)
	if nil != err || strings.Contains(string(data), "test-secret") {
		t.Fatal("image cache was not saved without credentials", err)
	}

	now = checkedAt.Add(20 * time.Minute)
	s = restart("test-secret")
	check(s, 3, checkedAt)
	due := checkedAt.Add(30 * time.Minute)
	if next := s.images.stacks[key].next["web"]; !due.Equal(next) {
		t.Fatalf("restart shifted the scheduled check to %v", next)
	}

	now = due
	s.scheduleImagesLocked()
	s.refreshImages(key)
	check(s, 4, now)

	now = now.Add(time.Minute)
	if w := perform(t, s, "POST", "/api/nodes/home/stacks/demo/images/check", ""); http.StatusAccepted != w.Code {
		t.Fatal("manual check rejected", w.Code)
	}
	s.refreshImages(key)
	check(s, 5, now)

	check(restart("changed-secret"), 8, now)
}

func TestImageScheduleIntervals(t *testing.T) {
	f := imageNode(t, imageService("web"))
	f.local["web"] = "sha256:" + strings.Repeat("a", 64)
	s := imageServer(t, f, true)
	now := time.Now().UTC()
	var clock atomic.Int64
	clock.Store(now.UnixNano())
	s.images.now = func() time.Time { return time.Unix(0, clock.Load()).UTC() }
	s.registryClient.Now = s.images.now
	startChannels(t, s)
	conn := nextConnection(t, f.channel)
	awaitImage(t, func() bool { return "current" == imageStatus(s, "home", "demo", "web") })
	service := imageService("web")
	service.CheckInterval = "30m"
	f.mu.Lock()
	f.services["demo"][0] = service
	f.mu.Unlock()
	payload, _ := json.Marshal(map[string]any{"name": "demo", "status": "running", "services": []engine.Service{service}})
	sendRuntime(t, conn, "stack.runtime", string(payload))
	awaitImage(t, func() bool {
		s.hubMu.Lock()
		defer s.hubMu.Unlock()
		return "explicit" == s.images.stacks[imageStackKey{"home", "demo"}].checked["web"].key.purpose
	})
	clock.Store(now.Add(31 * time.Minute).UnixNano())
	awaitImage(t, func() bool { return 4 == imageRequests(f) })
	// Disconnected nodes retain completed cache entries but start no new work.
	_ = conn.CloseNow()
	awaitImage(t, func() bool {
		s.hubMu.Lock()
		defer s.hubMu.Unlock()
		return !s.imageReadyLocked("home")
	})
	s.hubMu.Lock()
	s.scheduleImagesLocked()
	state := s.images.stacks[imageStackKey{"home", "demo"}]
	manual := state.manual
	cache := len(s.images.cache)
	s.hubMu.Unlock()
	if manual || 0 == cache {
		t.Fatal("disconnect discarded completed metadata or retained manual state")
	}
}

func TestImageDisabledGlobal(t *testing.T) {
	f := imageNode(t, imageService("web"))
	s := imageServer(t, f, false)
	startChannels(t, s)
	_ = nextConnection(t, f.channel)
	imageReady(t, s, "home")
	s.hubMu.Lock()
	s.scheduleImagesLocked()
	work := s.imageWorkLocked(imageStackKey{"home", "demo"}, s.images.stacks[imageStackKey{"home", "demo"}])
	s.hubMu.Unlock()
	if work || 0 != imageRequests(f) {
		t.Fatal("pull-only credentials enabled global checks")
	}
}

func TestImageFailureRetry(t *testing.T) {
	service := imageService("web")
	service.CheckInterval = "30m"
	f := imageNode(t, service)
	f.metadata = func(r *http.Request) *http.Response { return metadataResponse(r, 503, "provider unavailable") }
	s := imageServer(t, f, false)
	var clock atomic.Int64
	now := time.Now().UTC()
	clock.Store(now.UnixNano())
	s.images.now = func() time.Time { return time.Unix(0, clock.Load()).UTC() }
	s.registryClient.Now = s.images.now
	startChannels(t, s)
	_ = nextConnection(t, f.channel)
	awaitImage(t, func() bool { return "error" == imageStatus(s, "home", "demo", "web") })
	s.hubMu.Lock()
	retry := s.images.stacks[imageStackKey{"home", "demo"}].next["web"]
	s.hubMu.Unlock()
	if !now.Add(imageErrorRetry).Equal(retry) || 1 != imageRequests(f) {
		t.Fatal("scheduled failure did not use five-minute retry", retry, imageRequests(f))
	}
	clock.Store(now.Add(imageErrorRetry).UnixNano())
	awaitImage(t, func() bool { return 2 == imageRequests(f) })
}

func TestImageCooldownAccount(t *testing.T) {
	f := imageNode(t)
	f.metadata = func(r *http.Request) *http.Response {
		response := metadataResponse(r, 429, "quota exhausted")
		response.Header.Set("Retry-After", "3600")
		return response
	}
	s := imageServer(t, f, false)
	lookup := func(username string) engine.RegistryImage {
		data, _ := json.Marshal(
			map[string]any{"auths": map[string]any{"docker.io": map[string]string{"username": username, "password": "secret"}}},
		)
		return s.registryClient.InspectConfig(
			registryNodeContext(context.Background(), "home"),
			engine.ImageKey{Ref: "docker.io/library/nginx:latest", OS: "linux", Architecture: "amd64"},
			data,
			0,
		)
	}
	first := lookup("one")
	second := lookup("one")
	if nil == first.Cooldown || nil == second.Cooldown || !first.Cooldown.Until.Equal(second.Cooldown.Until) || 1 != imageRequests(f) {
		t.Fatal("shared account bypassed provider deadline")
	}
	third := lookup("two")
	if nil == third.Cooldown || 2 != imageRequests(f) || first.Cooldown.Account == third.Cooldown.Account {
		t.Fatal("provider cooldown crossed account boundaries")
	}
}

func TestImagePurposes(t *testing.T) {
	f := imageNode(t, imageService("web"))
	f.local["web"] = "sha256:" + strings.Repeat("a", 64)
	var mu sync.Mutex
	logins := []string{}
	f.metadata = func(r *http.Request) *http.Response {
		username, _, ok := r.BasicAuth()
		if !ok {
			response := metadataResponse(r, 401, "")
			response.Header.Set("WWW-Authenticate", `Basic realm="registry"`)
			return response
		}
		mu.Lock()
		logins = append(logins, username)
		mu.Unlock()
		return nativeMetadata(r)
	}
	s := imageServer(t, f, true)
	s.config.Registries = []RegistryConfig{
		{
			ID:               "background",
			Registry:         "docker.io",
			BackgroundChecks: true,
			auth:             map[string]string{"username": "background", "password": "background-secret"},
		},
		{ID: "pull", Registry: "docker.io", auth: map[string]string{"username": "pull", "password": "pull-secret"}},
	}
	s.registrySync = registrySnapshot(s.config.Registries)
	startChannels(t, s)
	_ = nextConnection(t, f.channel)
	awaitImage(t, func() bool { return "current" == imageStatus(s, "home", "demo", "web") })
	if w := perform(t, s, "POST", "/api/nodes/home/stacks/demo/images/check", ""); 202 != w.Code {
		t.Fatal(w.Code)
	}
	awaitImage(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return strings.Contains(strings.Join(logins, ","), "pull")
	})
	mu.Lock()
	selected := strings.Join(logins, ",")
	mu.Unlock()
	if !strings.Contains(selected, "background") || !strings.Contains(selected, "pull") {
		t.Fatal("background and manual lookups shared credential permissions", selected)
	}
}

func TestImageNodeFailure(t *testing.T) {
	one, two := imageNode(t), imageNode(t)
	one.metadata = func(r *http.Request) *http.Response { return metadataResponse(r, 503, "node route unavailable") }
	s := imageServer(t, one, false)
	node := NodeConfig{
		Name:        "away",
		URL:         two.channel.server.URL,
		token:       "agent-test-token",
		Fingerprint: testFingerprint(two.channel.server),
	}
	s.config.Nodes["away"] = node
	s.nodes["away"] = nodeClient(node)
	config, _ := json.Marshal(registry.DockerConfig{Auths: map[string]map[string]string{}})
	key := imageKey{Ref: "docker.io/library/nginx:latest", OS: "linux", Architecture: "amd64", purpose: "explicit", node: "home"}
	first := s.registryImage(registryNodeContext(context.Background(), "home"), key, config, time.Hour, time.Hour)
	key.node = "away"
	second := s.registryImage(registryNodeContext(context.Background(), "away"), key, config, time.Hour, time.Hour)
	if "error" != first.Status || "" != second.Status || "" == second.Digest || 3 != imageRequests(two) {
		t.Fatal("one execution node's failure poisoned another node's check", first, second)
	}
}

func TestImageManualCacheScope(t *testing.T) {
	f := imageNode(t, imageService("web"))
	s := imageServer(t, f, false)
	startChannels(t, s)
	_ = nextConnection(t, f.channel)
	imageReady(t, s, "home")
	key := imageKey{Ref: "private.example/other:latest", node: "away", purpose: "explicit"}
	entry := &imageCacheEntry{result: engine.RegistryImage{Digest: "retained", CheckedAt: time.Now()}}
	s.hubMu.Lock()
	s.images.cache[key] = entry
	s.hubMu.Unlock()
	if w := perform(t, s, "POST", "/api/nodes/home/images/check", ""); 202 != w.Code {
		t.Fatal(w.Code)
	}
	s.hubMu.Lock()
	retained := s.images.cache[key] == entry
	s.hubMu.Unlock()
	if !retained {
		t.Fatal("node-wide manual request discarded another node's unrelated metadata")
	}
}

func TestImageFleetCooldown(t *testing.T) {
	one, two := imageNode(t), imageNode(t)
	one.metadata = func(r *http.Request) *http.Response {
		response := metadataResponse(r, 429, "provider limit")
		response.Header.Set("Retry-After", "3600")
		return response
	}
	s := imageServer(t, one, false)
	node := NodeConfig{
		Name:        "away",
		URL:         two.channel.server.URL,
		token:       "agent-test-token",
		Fingerprint: testFingerprint(two.channel.server),
	}
	s.config.Nodes["away"] = node
	s.nodes["away"] = nodeClient(node)
	config, _ := json.Marshal(registry.DockerConfig{Auths: map[string]map[string]string{}})
	key := imageKey{Ref: "docker.io/library/nginx:latest", OS: "linux", Architecture: "amd64", purpose: "explicit", node: "home"}
	first := s.registryImage(registryNodeContext(context.Background(), "home"), key, config, 0, time.Hour)
	key.node = "away"
	second := s.registryImage(registryNodeContext(context.Background(), "away"), key, config, 0, time.Hour)
	if nil == first.Cooldown || nil == second.Cooldown || !first.Cooldown.Until.Equal(second.Cooldown.Until) || 0 != imageRequests(two) {
		t.Fatal("another execution node bypassed the central account cooldown", first, second)
	}
}
