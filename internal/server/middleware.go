package server

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"
)

func requestDefaults(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")

		// Dispatch by decoded path only, even for methods Chi doesn't register.
		ctx := chi.RouteContext(r.Context())
		ctx.RoutePath = r.URL.Path
		ctx.RouteMethod = http.MethodGet
		next.ServeHTTP(w, r)
	})
}

func apiRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if "GET" != r.Method && "HEAD" != r.Method && !sameOrigin(r) {
			apiError(w, http.StatusForbidden, "Cross-origin requests are not allowed.")
			return
		}

		ctx := chi.RouteContext(r.Context())
		ctx.RouteMethod = r.Method
		if "/" != ctx.RoutePath && !strings.HasSuffix(ctx.RoutePath, "//") {
			ctx.RoutePath = strings.TrimSuffix(ctx.RoutePath, "/")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.authenticated(r) {
			next.ServeHTTP(w, r)
			return
		}
		if 0 < len(r.Header.Values("Authorization")) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			apiError(w, 401, "Invalid API key.")
		} else {
			w.Header().Set("WWW-Authenticate", "Session")
			apiError(w, 401, "Sign in to continue.")
		}
	})
}

func sameOrigin(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); "" != site {
		return strings.EqualFold(site, "none") || strings.EqualFold(site, "same-origin")
	}
	origin := r.Header.Get("Origin")
	if "" == origin {
		return true
	}
	parsed, err := url.Parse(origin)
	if nil != err || ("http" != parsed.Scheme && "https" != parsed.Scheme) || "" == parsed.Host || "" != parsed.Path ||
		"" != parsed.RawQuery ||
		"" != parsed.Fragment ||
		nil != parsed.User {
		return false
	}
	return strings.EqualFold(parsed.Host, r.Host)
}
