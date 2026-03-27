package server

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"sync"

	"github.com/didi/corerpc/codec"
	"github.com/didi/corerpc/filter"
	"github.com/didi/corerpc/filter/builtin"
	"github.com/didi/corerpc/protocol"
	protohttp "github.com/didi/corerpc/protocol/http"
	"github.com/didi/corerpc/rpcerr"
	"github.com/didi/corerpc/transport"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// MethodHandler is the business-logic handler for a single RPC method.
// req is the deserialized protobuf request; the handler returns a protobuf response.
type MethodHandler func(ctx context.Context, req proto.Message) (proto.Message, error)

// MethodDesc describes a single method registered on a service.
type MethodDesc struct {
	MethodName string
	NewRequest func() proto.Message // factory for the request proto.Message
	Handler    MethodHandler
}

// ServiceDesc describes a service with its methods.
type ServiceDesc struct {
	ServiceName string
	Methods     []MethodDesc
}

// ServiceOption configures a Service.
type ServiceOption func(*Service)

// WithFilters sets the filter chain for the service.
func WithFilters(filters ...filter.Filter) ServiceOption {
	return func(s *Service) {
		s.filters = append(s.filters, filters...)
	}
}

// WithTransport sets the server transport.
func WithTransport(t transport.ServerTransport) ServiceOption {
	return func(s *Service) { s.transport = t }
}

// Service binds a ServiceDesc to a transport and exposes it.
type Service struct {
	desc      ServiceDesc
	methods   map[string]MethodDesc // methodName -> desc
	filters   []filter.Filter
	transport transport.ServerTransport
	address   string

	// httpAddress is non-empty when an HTTP listener should also be started.
	httpAddress string

	// drainWg tracks in-flight requests for graceful shutdown.
	drainWg sync.WaitGroup

	// listener is the bound TCP listener for the binary protocol.
	listener net.Listener
	// httpListener is the bound TCP listener for HTTP.
	httpListener net.Listener
}

// NewService creates a Service.
// address is the TCP address for the CoreRPC binary protocol.
func NewService(desc ServiceDesc, address string, opts ...ServiceOption) *Service {
	s := &Service{
		desc:    desc,
		address: address,
		methods: make(map[string]MethodDesc),
		filters: []filter.Filter{
			builtin.Recovery(),
			builtin.Logging(),
		},
	}
	for _, m := range desc.Methods {
		s.methods[m.MethodName] = m
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// WithHTTP enables an additional HTTP listener on the given address.
func WithHTTP(address string) ServiceOption {
	return func(s *Service) { s.httpAddress = address }
}

// Listener returns the bound TCP listener for the binary protocol.
// Only valid after Serve has been called.
func (s *Service) Listener() net.Listener { return s.listener }

// HTTPListener returns the bound TCP listener for HTTP.
// Only valid after Serve has been called (and only when WithHTTP is used).
func (s *Service) HTTPListener() net.Listener { return s.httpListener }

// DrainWait waits for all in-flight requests to complete.
func (s *Service) DrainWait() { s.drainWg.Wait() }

// bind pre-binds the TCP listeners. Called by Serve (and by ServeWithRestart
// which may inject inherited listeners first).
func (s *Service) bind(rpcLn, httpLn net.Listener) (net.Listener, net.Listener, error) {
	var err error
	if rpcLn == nil {
		rpcLn, err = net.Listen("tcp", s.address)
		if err != nil {
			return nil, nil, fmt.Errorf("service %q: listen %s: %w", s.desc.ServiceName, s.address, err)
		}
	}
	s.listener = rpcLn

	if s.httpAddress != "" && httpLn == nil {
		httpLn, err = net.Listen("tcp", s.httpAddress)
		if err != nil {
			rpcLn.Close()
			return nil, nil, fmt.Errorf("service %q: listen http %s: %w", s.desc.ServiceName, s.httpAddress, err)
		}
	}
	s.httpListener = httpLn
	return rpcLn, httpLn, nil
}

// Serve starts the service transports and blocks.
func (s *Service) Serve(ctx context.Context) error {
	return s.serveWithListeners(ctx, nil, nil)
}

// serveWithListeners starts the service using pre-bound listeners (may be nil to bind fresh).
func (s *Service) serveWithListeners(ctx context.Context, rpcLn, httpLn net.Listener) error {
	if s.transport == nil {
		return fmt.Errorf("service %q: no transport set", s.desc.ServiceName)
	}

	rpcLn, httpLn, err := s.bind(rpcLn, httpLn)
	if err != nil {
		return err
	}

	errCh := make(chan error, 2)

	// Wrap the handler to track in-flight requests.
	handler := func(ctx context.Context, payload []byte) ([]byte, error) {
		s.drainWg.Add(1)
		defer s.drainWg.Done()
		return s.handleRaw(ctx, payload)
	}

	// Start binary protocol transport.
	go func() {
		errCh <- s.transport.ListenAndServe(ctx, transport.ServerTransportOptions{
			Address:  s.address,
			Handler:  handler,
			Listener: rpcLn,
		})
	}()

	// Optionally start HTTP transport.
	if s.httpAddress != "" && httpLn != nil {
		httpHandler := &protohttp.Handler{Dispatcher: s.dispatchHTTP}
		httpSrv := &http.Server{
			Handler: httpHandler,
		}
		go func() {
			<-ctx.Done()
			httpSrv.Shutdown(context.Background())
		}()
		go func() {
			if err := httpSrv.Serve(httpLn); err != nil && err != http.ErrServerClosed {
				errCh <- err
			}
		}()
	}

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		return nil
	}
}

// handleRaw is the transport.Handler: decodes the envelope, runs filters, returns serialized response.
func (s *Service) handleRaw(ctx context.Context, payload []byte) ([]byte, error) {
	// The payload from the transport is the raw envelope (after frame decoding).
	// For the binary protocol, the transport layer passes through the body bytes
	// which were decoded by the protocol layer. However, in this design the
	// transport operates at raw bytes — we need to unpack the envelope here.
	//
	// The binary protocol corerpc.Protocol.DecodeRequest already unpacks the
	// envelope. Since the transport calls handleRaw with already-framed data
	// (the transport reads via FrameCodec internally), we receive just the
	// payload (body after frame header). But the body still contains the
	// service/method envelope. We unpack it here.
	svcName, methodName, body, err := decodeEnvelope(payload)
	if err != nil {
		return nil, rpcerr.Newf(rpcerr.CodeInvalidFrame, "service: decode envelope: %s", err)
	}

	_ = svcName // already routed by the transport address

	rspPayload, err := s.dispatch(ctx, &dispatchReq{
		ServiceName: svcName,
		MethodName:  methodName,
		Payload:     body,
	})
	return rspPayload, err
}

// dispatchReq is a minimal adapter so dispatch can be called from both handleRaw and HTTP.
type dispatchReq = struct {
	ServiceName string
	MethodName  string
	Payload     []byte
	UseJSON     bool
}

// dispatchHTTP adapts a *protocol.Request to the internal dispatch method.
func (s *Service) dispatchHTTP(ctx context.Context, req *protocol.Request) ([]byte, error) {
	return s.dispatch(ctx, &dispatchReq{
		ServiceName: req.ServiceName,
		MethodName:  req.MethodName,
		Payload:     req.Payload,
		UseJSON:     req.UseJSON,
	})
}

func (s *Service) dispatch(ctx context.Context, req interface{}) ([]byte, error) {
	var svcName, methodName string
	var body []byte
	var useJSON bool

	switch r := req.(type) {
	case *dispatchReq:
		svcName, methodName, body, useJSON = r.ServiceName, r.MethodName, r.Payload, r.UseJSON
	default:
		return nil, fmt.Errorf("service: unknown request type %T", req)
	}
	_ = svcName

	md, ok := s.methods[methodName]
	if !ok {
		return nil, rpcerr.Newf(rpcerr.CodeMethodNotFound, "method %q not found", methodName)
	}

	// Build the filter chain.
	finalHandler := filter.Handler(func(ctx context.Context, req interface{}) (interface{}, error) {
		pbReq := md.NewRequest()
		if useJSON {
			if err := protojson.Unmarshal(body, pbReq); err != nil {
				return nil, rpcerr.Newf(rpcerr.CodeUnmarshal, "service: unmarshal JSON request: %s", err)
			}
		} else {
			if err := codec.DefaultSerializer.Unmarshal(body, pbReq); err != nil {
				return nil, rpcerr.Newf(rpcerr.CodeUnmarshal, "service: unmarshal request: %s", err)
			}
		}
		return md.Handler(ctx, pbReq)
	}) //TODO 更详细一些，搞清楚这里的参数传递。

	chain := filter.Chain(s.filters, finalHandler)
	rsp, err := chain(ctx, body)
	if err != nil {
		return nil, err
	}

	pbRsp, ok := rsp.(proto.Message)
	if !ok {
		return nil, rpcerr.Newf(rpcerr.CodeMarshal, "service: handler returned non-proto response")
	}
	if useJSON {
		result, err := protojson.Marshal(pbRsp)
		if err != nil {
			return nil, rpcerr.Newf(rpcerr.CodeMarshal, "service: marshal JSON response: %s", err)
		}
		return result, nil
	}
	result, err := codec.DefaultSerializer.Marshal(pbRsp)
	if err != nil {
		return nil, rpcerr.Newf(rpcerr.CodeMarshal, "service: marshal response: %s", err)
	}
	return result, nil
}

// decodeEnvelope mirrors the corerpc protocol package's internal function.
// It is duplicated here to avoid a circular import.
func decodeEnvelope(data []byte) (svcName, methodName string, body []byte, err error) {
	if len(data) < 2 {
		return "", "", nil, fmt.Errorf("envelope too short")
	}
	off := 0
	svcLen := int(uint16(data[off])<<8 | uint16(data[off+1]))
	off += 2
	if len(data) < off+svcLen {
		return "", "", nil, fmt.Errorf("truncated service name")
	}
	svcName = string(data[off : off+svcLen])
	off += svcLen
	if len(data) < off+2 {
		return "", "", nil, fmt.Errorf("truncated method length")
	}
	methLen := int(uint16(data[off])<<8 | uint16(data[off+1]))
	off += 2
	if len(data) < off+methLen {
		return "", "", nil, fmt.Errorf("truncated method name")
	}
	methodName = string(data[off : off+methLen])
	off += methLen
	body = data[off:]
	return
}
