package server

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestAPIFallback(t *testing.T) {
	s := testServer(t, nil)
	session := testSession(t, s)
	for _, route := range []struct{ method, path string }{
		{"GET", "/api"},
		{"GET", "/api/"},
		{"GET", "/api/missing"},
		{"GET", "/%61pi/missing"},
		{"PROPFIND", "/api/version"},
		{"POST", "/api/version"},
		{"HEAD", "/api/auth/status"},
		{"OPTIONS", "/api/events"},
		{"GET", "/api/version//"},
		{"GET", "/api/settings//"},
		{"DELETE", "/api/settings/registries"},
		{"PUT", "/api/settings/nodes/bad.id"},
		{"GET", "/api/nodes//"},
		{"POST", "/api/nodes"},
	} {
		for _, status := range []int{401, 404} {
			r := httptest.NewRequest(route.method, route.path, nil)
			if 404 == status {
				r.AddCookie(session)
			}
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			var result struct {
				Error struct{ Code int }
			}
			if err := json.Unmarshal(w.Body.Bytes(), &result); nil != err || status != w.Code || status != result.Error.Code {
				t.Errorf("%s %s: want %d, got %d %s", route.method, route.path, status, w.Code, w.Body.String())
			}
		}
	}
}

func TestAPITrailingSlash(t *testing.T) {
	s := testServer(t, nil)
	for _, path := range []string{"/api/version", "/api/settings", "/api/nodes", "/api/auth/user"} {
		plain := perform(t, s, "GET", path, "")
		slashed := perform(t, s, "GET", path+"/", "")
		if 200 != plain.Code || 200 != slashed.Code || plain.Body.String() != slashed.Body.String() {
			t.Errorf("%s: got %d and %d with trailing slash", path, plain.Code, slashed.Code)
		}
	}
}
