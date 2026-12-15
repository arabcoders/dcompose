package server

import (
	"net/http"

	"github.com/arabcoders/dcompose/internal/protocol"
	"github.com/go-chi/chi/v5"
)

func (s *Server) routes() http.Handler {
	r := chi.NewRouter()
	r.Use(requestDefaults)
	r.NotFound(s.static)
	r.Route("/api", func(r chi.Router) {
		r.Use(apiRequest)

		r.Get("/version", s.apiVersion)
		r.Post("/auth/login", s.login)
		r.Get("/auth/status", s.authStatus)
		r.Post("/auth/setup", s.setup)
		r.Get("/auth/oidc/login", s.oidcStart)
		r.Get("/auth/oidc/callback", s.oidcCallback)
		r.Get("/events", s.workspaceEvents)

		r.Group(func(r chi.Router) {
			r.Use(s.requireAuth)
			r.NotFound(apiNotFound)
			r.MethodNotAllowed(apiNotFound)

			r.Get("/logs", s.logs)
			r.Delete("/logs/active", s.clearActiveLog)
			r.Get("/logs/stream", s.streamLogs)
			r.Post("/auth/tickets", s.createWebsocketTicket)
			r.Get("/auth/user", s.currentUser)
			r.Post("/auth/logout", s.logout)
			r.Post("/backup", s.backup)

			r.Route("/settings", s.settingsRoutes)
			r.Route("/nodes", s.nodeRoutes)
		})
	})
	return r
}

func (s *Server) settingsRoutes(r chi.Router) {
	r.NotFound(apiNotFound)
	r.MethodNotAllowed(apiNotFound)
	r.Get("/", s.settings)
	r.Get("/registries", s.registries)
	r.Put("/registries", s.saveRegistries)
	r.Put("/node-order", s.saveNodeOrder)
	r.Post("/account", s.account)
	r.Post("/nodes/pair", s.pairNode)
	r.Post("/nodes/test", s.testNode)
	r.Post("/nodes", s.saveNode)
	node := "/nodes/{id:" + identity.String() + "}"
	r.Put(node, s.saveNode)
	r.Delete(node, s.deleteNode)
}

func apiNotFound(w http.ResponseWriter, _ *http.Request) {
	apiError(w, http.StatusNotFound, "Not found.")
}

func (s *Server) apiVersion(w http.ResponseWriter, _ *http.Request) {
	jsonResponse(w, 200, map[string]any{"version": s.version, "api_version": protocol.ServerAPI, "agent_api_version": protocol.AgentAPI})
}

func (s *Server) currentUser(w http.ResponseWriter, _ *http.Request) {
	config, _ := s.snapshot()
	jsonResponse(w, 200, map[string]any{"account": map[string]string{"username": config.Auth.Username}, "authenticated": true})
}
