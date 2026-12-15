package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/arabcoders/dcompose/internal/protocol"
)

var errFingerprint = errors.New("public-key fingerprint mismatch")
var errNodeHealth = errors.New("invalid node health response")
var errNodePaused = errors.New("Node is paused. Resume it in node settings before using it.")

type nodeHTTPError struct {
	operation string
	status    int
	message   string
}

func (err nodeHTTPError) Error() string {
	if "" != err.message {
		return fmt.Sprintf("%s HTTP status %d: %s", err.operation, err.status, err.message)
	}
	return fmt.Sprintf("%s HTTP status %d", err.operation, err.status)
}

func readNodeHTTPError(response *http.Response, operation string) nodeHTTPError {
	var body struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&body)
	return nodeHTTPError{operation: operation, status: response.StatusCode, message: body.Error}
}

func nodeClient(node NodeConfig) *http.Client {
	pin, _ := base64.StdEncoding.DecodeString(node.Fingerprint)
	transport := &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		IdleConnTimeout:       60 * time.Second,
		MaxIdleConnsPerHost:   8,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
			// A pinned SPKI authenticates self-signed agents in place of CA/hostname validation.
			InsecureSkipVerify: true,
			VerifyConnection: func(state tls.ConnectionState) error {
				if 0 == len(state.PeerCertificates) {
					return errors.New("missing peer certificate")
				}
				digest := sha256.Sum256(state.PeerCertificates[0].RawSubjectPublicKeyInfo)
				if 1 != subtle.ConstantTimeCompare(pin, digest[:]) {
					return errFingerprint
				}
				return nil
			},
		},
	}
	return &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (s *Server) connect(ctx context.Context, nodeID, method, path string, body io.Reader) (*http.Response, error) {
	config, clients := s.snapshot()
	node, ok := config.Nodes[nodeID]
	if !ok {
		return nil, errors.New("node removed")
	}
	return nodeRequest(ctx, node, clients[nodeID], method, path, body)
}

func nodeRequest(ctx context.Context, node NodeConfig, client *http.Client, method, path string, body io.Reader) (*http.Response, error) {
	if node.Paused {
		return nil, errNodePaused
	}
	r, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(node.URL, "/")+path, body)
	if nil != err {
		return nil, err
	}
	r.Header.Set("Authorization", "Bearer "+node.token)
	r.Header.Set(protocol.Header, strconv.Itoa(protocol.AgentAPI))
	r.Header.Set("Accept", "application/json")
	if nil != body {
		r.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(r)
	if nil != err {
		return nil, err
	}
	if http.StatusUpgradeRequired == response.StatusCode {
		_ = response.Body.Close()
		return nil, incompatibleAgent{}
	}
	return response, nil
}

type nodeHealth struct {
	Version    string `json:"version"`
	APIVersion int    `json:"api_version"`
}

type incompatibleAgent struct{}

func (incompatibleAgent) Error() string {
	return "Node version is incompatible. Update the node and server."
}

func checkNode(ctx context.Context, node NodeConfig, client *http.Client) (nodeHealth, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var health nodeHealth
	response, err := nodeRequest(ctx, node, client, "GET", "/health", nil)
	if nil != err {
		return health, err
	}
	defer func() { _ = response.Body.Close() }()
	if 200 != response.StatusCode {
		return health, readNodeHTTPError(response, "node health check")
	}
	decoder := json.NewDecoder(io.LimitReader(response.Body, 64<<10))
	if err := protocol.DecodeJSON(decoder, &health); nil != err {
		return health, errNodeHealth
	}
	if protocol.AgentAPI != health.APIVersion {
		return health, incompatibleAgent{}
	}
	return health, nil
}

type proxyResponse struct {
	*http.Response
	operation string
	label     string
}

func (s *Server) proxy(w http.ResponseWriter, r *http.Request, path, operation, safeMessage string) {
	response := s.proxyRequest(w, r, path, operation, nil)
	if nil != response {
		response.forward(w, r, safeMessage)
	}
}

func (s *Server) proxyRequest(w http.ResponseWriter, r *http.Request, path, operation string, requestBody []byte) *proxyResponse {
	nodeID := r.PathValue("node")
	config, _ := s.snapshot()
	label := nodeLogLabel(config.Nodes[nodeID])
	var body io.Reader
	if nil != requestBody {
		body = bytes.NewReader(requestBody)
	}
	response, err := s.connect(r.Context(), nodeID, r.Method, path, body)
	if nil != err {
		if context.Canceled == r.Context().Err() {
			return nil
		}
		if errors.Is(err, errNodePaused) {
			proxyError(w, err)
			return nil
		}
		detail := safeTransportError(err)
		slog.Error(fmt.Sprintf("Could not %s on %s: %s", operation, label, detail), "node", label, "operation", operation, "error", detail)
		proxyError(w, err)
		return nil
	}
	return &proxyResponse{Response: response, operation: operation, label: label}
}

func (response *proxyResponse) forward(w http.ResponseWriter, r *http.Request, safeMessage string) {
	if payload := response.decode(w, r, safeMessage); nil != payload {
		jsonResponse(w, response.StatusCode, payload)
	}
}

func decodeProxyObject(body io.Reader) (map[string]json.RawMessage, string) {
	var payload map[string]json.RawMessage
	decoder := json.NewDecoder(io.LimitReader(body, 16<<20))
	if err := protocol.DecodeJSON(decoder, &payload); nil != err {
		return nil, safeTransportError(err)
	}
	if nil == payload {
		return nil, "expected a JSON object"
	}
	return payload, ""
}

func (response *proxyResponse) decode(w http.ResponseWriter, r *http.Request, safeMessage string) map[string]json.RawMessage {
	defer func() { _ = response.Body.Close() }()
	operation, label := response.operation, response.label
	payload, detail := decodeProxyObject(response.Body)
	if nil == payload {
		if context.Canceled == r.Context().Err() {
			return nil
		}
		slog.Error(
			fmt.Sprintf("Could not %s on %s: invalid JSON response (HTTP %d): %s", operation, label, response.StatusCode, detail),
			"node",
			label,
			"operation",
			operation,
			"status",
			response.StatusCode,
			"error",
			detail,
		)
		apiError(w, 502, "Could not load data from this node. Try again.")
		return nil
	}
	if 200 > response.StatusCode || 300 <= response.StatusCode {
		var detail string
		_ = json.Unmarshal(payload["error"], &detail)
		if "" == detail {
			detail = http.StatusText(response.StatusCode)
		}
		slog.Error(
			fmt.Sprintf("Could not %s on %s (HTTP %d): %s", operation, label, response.StatusCode, detail),
			"node",
			label,
			"operation",
			operation,
			"status",
			response.StatusCode,
			"error",
			detail,
		)

		message := safeMessage
		switch response.StatusCode {
		case http.StatusUnauthorized:
			message = "Node authentication failed. Check its token in node settings."
		case http.StatusForbidden:
			message = "Node rejected this request. Check its allowed IP settings."
		}
		status := response.StatusCode
		if 400 > status {
			status = 502
		}
		apiError(w, status, message)
		return nil
	}
	return payload
}

func validSize(cols, rows int) bool { return 1 <= cols && 500 >= cols && 1 <= rows && 500 >= rows }

func onlyFields(payload map[string]json.RawMessage, fields ...string) map[string]json.RawMessage {
	filtered := make(map[string]json.RawMessage)
	for _, field := range fields {
		if value, ok := payload[field]; ok {
			filtered[field] = value
		}
	}
	return filtered
}

func proxyError(w http.ResponseWriter, err error) {
	if errors.Is(err, errNodePaused) {
		apiError(w, http.StatusConflict, errNodePaused.Error())
		return
	}
	if incompatible, ok := errors.AsType[incompatibleAgent](err); ok {
		apiError(w, http.StatusUpgradeRequired, incompatible.Error())
		return
	}
	var network net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &network) && network.Timeout()) {
		apiError(w, 504, "The node took too long to respond. Try again.")
		return
	}
	apiError(w, 502, "Cannot connect to the node. Check its address, network connection and public-key fingerprint.")
}
