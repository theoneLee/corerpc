// Package http provides an HTTP protocol adapter for CoreRPC.
//
// URL convention:  POST /{ServiceName}/{MethodName}
// Content-Type: application/protobuf or application/json
package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/didi/corerpc/protocol"
	"github.com/didi/corerpc/rpcerr"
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

	useJSON := strings.Contains(r.Header.Get("Content-Type"), "application/json")
	req := &protocol.Request{
		ServiceName: parts[0],
		MethodName:  parts[1],
		Payload:     body,
		UseJSON:     useJSON,
	}

	// h.Dispatcher -> Service.dispatchHTTP
	rspPayload, err := h.Dispatcher(r.Context(), req)
	if err != nil {
		writeJSONError(w, err)
		return
	}

	if useJSON {
		w.Header().Set("Content-Type", "application/json")
	} else {
		w.Header().Set("Content-Type", "application/protobuf")
	}
	w.WriteHeader(http.StatusOK)
	w.Write(rspPayload)
}

// writeJSONError writes a structured JSON error body with an appropriate HTTP status.
func writeJSONError(w http.ResponseWriter, err error) {
	var re *rpcerr.Error
	if !errors.As(err, &re) {
		re = rpcerr.FromError(err)
	}

	status := codeToHTTPStatus(re.Code)
	body, _ := json.Marshal(struct {
		Code    uint32 `json:"code"`
		Message string `json:"message"`
	}{Code: uint32(re.Code), Message: re.Message})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(body)
}

// codeToHTTPStatus maps an rpcerr.Code to an HTTP status code.
func codeToHTTPStatus(c rpcerr.Code) int {
	switch {
	case c == 0:
		return http.StatusOK
	case c <= 99:
		return http.StatusBadRequest
	case c <= 199:
		return http.StatusNotFound
	case c <= 299:
		return http.StatusInternalServerError
	case c < rpcerr.CodeBusinessBase:
		return http.StatusInternalServerError
	default:
		return http.StatusOK
	}
}
