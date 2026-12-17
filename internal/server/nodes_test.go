package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPausedNodeRoutes(t *testing.T) {
	s := testServer(t, nil)
	s.config.Nodes["paused"] = NodeConfig{Paused: true}
	for _, tc := range []struct {
		path   string
		status int
	}{
		{"", 404},
		{"/", 404},
		{"/unknown", 409},
		{"/info", 409},
	} {
		w := perform(t, s, http.MethodPost, "/api/nodes/paused"+tc.path, "")
		if tc.status != w.Code {
			t.Errorf("path %q: got %d, want %d", tc.path, w.Code, tc.status)
		}
	}
}

func TestNodeShellRoutes(t *testing.T) {
	var calls atomic.Int32
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body, err := io.ReadAll(r.Body)
		if nil != err {
			t.Error(err)
		}
		switch {
		case http.MethodPost == r.Method && "/stacks/demo/shells" == r.RequestURI:
			if `{"container":"web","shell":"sh","cols":120,"rows":30}` != string(body) {
				t.Errorf("shell defaults: %s", body)
			}
		case http.MethodPost == r.Method && "/stacks/minimal/shells" == r.RequestURI:
			switch string(body) {
			case `{"container":"app","shell":"sh","cols":120,"rows":30}`:
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = io.WriteString(w, `{"error":"private-diagnostics"}`)
				return
			case `{"container":"app","shell":"busybox","cols":100,"rows":25}`:
				w.WriteHeader(http.StatusCreated)
			default:
				t.Errorf("unexpected shell: %s", body)
			}
		case http.MethodDelete == r.Method && "/shells/a_B-1" == r.RequestURI:
			if 0 != len(body) {
				t.Error("forwarded DELETE body")
			}
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.RequestURI)
		}
		_, _ = io.WriteString(w, `{}`)
	}))
	defer up.Close()
	s := testServer(t, up)
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"POST", "/stacks/demo/shells?extra=1", `{"container":"web"}`, 200},
		{"POST", "/stacks/minimal/shells", `{"container":"app"}`, 422},
		{"POST", "/stacks/minimal/shells", `{"container":"app","shell":"busybox","cols":100,"rows":25}`, 201},
		{"DELETE", "/shells/a_B-1?extra=1", "ignored", 200},
		{"POST", "/stacks/demo/shells", `{"container":"web","shell":"other"}`, 400},
		{"POST", "/stacks/demo/shells", `{"container":"web","cols":501}`, 400},
		{"POST", "/stacks/demo/shells", `{"container":"web","extra":1}`, 400},
		{"POST", "/stacks//shells", `{"container":"web"}`, 404},
		{"DELETE", "/shells/bad.id", "", 404},
		{"DELETE", "/stacks/demo/shells", "", 404},
	} {
		w := perform(t, s, tc.method, "/api/nodes/home"+tc.path, tc.body)
		if tc.status != w.Code {
			t.Errorf("%s %s: got %d, want %d", tc.method, tc.path, w.Code, tc.status)
		}
		if strings.Contains(w.Body.String(), "private-diagnostics") {
			t.Error("shell response leaked node diagnostics")
		}
	}
	if 4 != calls.Load() {
		t.Fatalf("agent calls: %d", calls.Load())
	}
}
