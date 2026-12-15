package server

import (
	"context"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/arabcoders/dcompose/internal/engine/registry"
	"github.com/arabcoders/dcompose/internal/protocol"
)

type Server struct {
	router         http.Handler
	config         Config
	configMu       sync.RWMutex
	version        string
	assets         fs.FS
	nodes          map[string]*http.Client
	loginMu        sync.Mutex
	loginNext      time.Time
	oidcMu         sync.Mutex
	oidcPending    map[string]oidcLogin
	oidcCache      oidcProviderCache
	ticketMu       sync.Mutex
	tickets        map[string]websocketTicket
	hubMu          sync.Mutex
	hubContext     context.Context
	hubCancel      context.CancelFunc
	hubClosed      bool
	hubWorkers     sync.WaitGroup
	channels       map[string]*nodeChannel
	runtime        map[string]*nodeRuntime
	watchers       map[chan []byte]struct{}
	nextStream     atomic.Uint64
	registrySync   protocol.RegistrySync // guarded by hubMu
	registryClient *registry.Client
	images         *imageChecks // guarded by hubMu
	logHistory     *logHistory
	logLogger      *slog.Logger
	logPrevious    *slog.Logger

	relays map[relayKey]bool // guarded by hubMu; only node self-update relays
}

func New(config Config, assets fs.FS, versions ...string) *Server {
	s := &Server{
		config:      cloneConfig(config),
		assets:      assets,
		version:     "dev",
		nodes:       make(map[string]*http.Client),
		oidcPending: make(map[string]oidcLogin),
		tickets:     make(map[string]websocketTicket),
		channels:    make(map[string]*nodeChannel),
		runtime:     make(map[string]*nodeRuntime),
		watchers:    make(map[chan []byte]struct{}),
	}
	s.registrySync = registrySnapshot(config.Registries)
	s.registryClient = registry.NewClient(&http.Client{Transport: registryTransport{server: s}, Timeout: 30 * time.Second})
	s.images = newImageChecks()
	s.relays = make(map[relayKey]bool)
	if 0 < len(versions) {
		s.version = versions[0]
	}
	for id, node := range config.Nodes {
		s.nodes[id] = nodeClient(node)
	}
	s.router = s.routes()
	return s
}

// Snapshots share maps and slices that are replaced, never mutated, by settings writes.
func (s *Server) snapshot() (Config, map[string]*http.Client) {
	s.configMu.RLock()
	defer s.configMu.RUnlock()
	return s.config, s.nodes
}

func apiError(w http.ResponseWriter, status int, message string) {
	jsonResponse(w, status, map[string]any{"error": map[string]any{"code": status, "message": message}})
}

func jsonResponse(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.router.ServeHTTP(w, r)
}

func decodeBody[T any](w http.ResponseWriter, r *http.Request, target *T, limit int64) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if err := protocol.DecodeJSON(decoder, target); nil != err {
		apiError(w, 400, "Invalid JSON request.")
		return false
	}
	return true
}

func (s *Server) listNodes(w http.ResponseWriter, _ *http.Request) {
	config, _ := s.snapshot()
	ids := orderedNodeIDs(config)
	type publicNodeInfo struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		PublicHost string `json:"public_host"`
		Paused     bool   `json:"paused,omitempty"`
	}
	nodes := make([]publicNodeInfo, 0, len(ids))
	for _, id := range ids {
		node := config.Nodes[id]
		nodes = append(nodes, publicNodeInfo{ID: id, Name: node.Name, PublicHost: strings.Trim(node.PublicHost, "[]"), Paused: node.Paused})
	}
	jsonResponse(w, 200, map[string]any{"nodes": nodes})
}

func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	if "GET" != r.Method && "HEAD" != r.Method {
		http.NotFound(w, r)
		return
	}
	if nil == s.assets {
		http.NotFound(w, r)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if "" == name {
		name = "index.html"
	}
	if !fs.ValidPath(name) {
		http.NotFound(w, r)
		return
	}
	if stat, err := fs.Stat(s.assets, name); nil != err || stat.IsDir() {
		if strings.Contains(name[strings.LastIndex(name, "/")+1:], ".") {
			http.NotFound(w, r)
			return
		}
		data, err := fs.ReadFile(s.assets, "index.html")
		if nil != err {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		if "HEAD" != r.Method {
			_, _ = w.Write(data)
		}
		return
	}
	http.FileServer(http.FS(s.assets)).ServeHTTP(w, r)
}
