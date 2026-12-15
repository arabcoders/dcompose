package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/arabcoders/dcompose/internal/protocol"
)

func TestStrictRoutes(t *testing.T) {
	a, _ := fixture(t)
	for _, test := range []struct {
		method, path string
		code         int
	}{
		{"HEAD", "/health", 404},
		{"GET", "/pair", 404},
		{"GET", "/health/", 404},
		{"GET", "/stacks/", 400},
		{"GET", "/stacks//status", 400},
		{"POST", "/stacks//shells", 400},
		{"POST", "/stacks//actions", 400},
		{"GET", "/stacks/demo/", 404},
		{"GET", "/stacks/demo/status/", 404},
		{"PATCH", "/stacks/demo", 404},
		{"PATCH", "/stacks/Invalid", 400},
		{"GET", "/stacks/Invalid/unknown", 400},
		{"GET", "/stacks/Invalid", 400},
		{"GET", "/stacks%2FInvalid", 400},
		{"DELETE", "/shells/missing/", 404},
	} {
		w := request(a, test.method, test.path, "")
		var body struct {
			Error string `json:"error"`
		}
		if test.code != w.Code || nil != json.Unmarshal(w.Body.Bytes(), &body) || "" == body.Error {
			t.Errorf("%s %s: %d %s", test.method, test.path, w.Code, w.Body)
		}
	}
	if w := request(a, http.MethodGet, "/%68ealth", ""); http.StatusOK != w.Code {
		t.Fatalf("encoded health: %d %s", w.Code, w.Body)
	}
}

func TestFallbackAuth(t *testing.T) {
	a, _ := fixture(t)
	for _, path := range []string{"/unknown", "/pair", "/stacks/Invalid", "/shells/missing"} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.RemoteAddr = "127.0.0.1:42"
		r.Header.Set(protocol.Header, "invalid")
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if http.StatusUnauthorized != w.Code {
			t.Errorf("GET %s: %d %s", path, w.Code, w.Body)
		}
	}
}
