// Package http provides an HTTP protocol adapter for CoreRPC.
//
// URL convention:  POST /{ServiceName}/{MethodName}
// Content-Type: application/protobuf (request and response bodies are raw protobuf bytes)
package http

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/didi/corerpc/protocol"
)

// Handler wraps a protocol.Handler dispatcher as an http.Handler.
// dispatcher is called with a *protocol.Request and must return ([]byte, error).
type Handler struct {
	Dispatcher func(ctx context.Context, req *protocol.Request) ([]byte, error)
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Parse /{ServiceName}/{MethodName} from URL path.
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		http.Error(w, fmt.Sprintf("invalid path %q, expected /{service}/{method}", r.URL.Path), http.StatusBadRequest)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}

	req := &protocol.Request{
		ServiceName: parts[0],
		MethodName:  parts[1],
		Payload:     body,
	}

	rspPayload, err := h.Dispatcher(r.Context(), req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/protobuf")
	w.WriteHeader(http.StatusOK)
	w.Write(rspPayload)
}
