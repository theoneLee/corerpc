// Package client implements the CoreRPC client.
package client

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync/atomic"

	"github.com/didi/corerpc/codec"
	"github.com/didi/corerpc/filter"
	"github.com/didi/corerpc/protocol/corerpc"
	"github.com/didi/corerpc/rpcerr"
	"github.com/didi/corerpc/transport"

	"google.golang.org/protobuf/proto"
)

// Client sends RPCs to a CoreRPC server.
type Client struct {
	opts  Options
	proto *corerpc.Protocol
	reqID atomic.Uint32
}

// New creates a new Client.
func New(opts ...Option) *Client {
	o := &Options{}
	for _, opt := range opts {
		opt(o)
	}
	if o.Transport == nil {
		o.Transport = newClientTransport()
	}
	return &Client{
		opts:  *o,
		proto: corerpc.New(),
	}
}

// Call invokes methodName on serviceName, sending pbReq and deserializing the
// response into pbRsp.
func (c *Client) Call(ctx context.Context, serviceName, methodName string, pbReq proto.Message, pbRsp proto.Message) error {
	// Serialize request.
	body, err := codec.DefaultSerializer.Marshal(pbReq)
	if err != nil {
		return fmt.Errorf("client: marshal request: %w", err)
	}

	reqID := c.reqID.Add(1)

	// Build raw frame bytes.
	frame, err := c.proto.EncodeRequest(reqID, serviceName, methodName, body)
	if err != nil {
		return fmt.Errorf("client: encode request: %w", err)
	}

	// Resolve target address.
	var address string
	if c.opts.Selector != nil {
		info, err := c.opts.Selector.Select(serviceName)
		if err != nil {
			return fmt.Errorf("client: select %q: %w", serviceName, err)
		}
		address = info.Address
	}

	// Build filter chain wrapping the actual send.
	finalHandler := filter.Handler(func(ctx context.Context, req interface{}) (interface{}, error) {
		rspBytes, err := c.opts.Transport.Send(ctx, frame, transport.ClientTransportOptions{
			Address: address,
		})
		if err != nil {
			return nil, fmt.Errorf("client: transport send: %w", err)
		}
		return rspBytes, nil
	})

	chain := filter.Chain(c.opts.Filters, finalHandler)
	rspRaw, err := chain(ctx, frame)
	if err != nil {
		return err
	}

	rspBytes, ok := rspRaw.([]byte)
	if !ok {
		return fmt.Errorf("client: unexpected response type %T", rspRaw)
	}

	// The transport returns the raw response frame bytes. Decode it.
	br := bytesReader(rspBytes)
	rsp, err := c.proto.DecodeResponse(&br)
	if err != nil {
		return fmt.Errorf("client: decode response: %w", err)
	}
	if rsp.Err != "" {
		return &rpcerr.Error{Code: rpcerr.Code(rsp.ErrCode), Message: rsp.Err}
	}

	if err := codec.DefaultSerializer.Unmarshal(rsp.Payload, pbRsp); err != nil {
		return fmt.Errorf("client: unmarshal response: %w", err)
	}
	return nil
}

// newClientTransport returns a simple single-connection client transport.
func newClientTransport() transport.ClientTransport {
	return &connClientTransport{}
}

// connClientTransport dials a new TCP connection per request (simple, no pooling).
type connClientTransport struct{}

func (t *connClientTransport) Send(ctx context.Context, req []byte, opts transport.ClientTransportOptions) ([]byte, error) {
	if opts.Address == "" {
		return nil, fmt.Errorf("client transport: no address")
	}

	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", opts.Address)
	if err != nil {
		return nil, fmt.Errorf("client transport: dial %s: %w", opts.Address, err)
	}
	defer conn.Close()

	if _, err := conn.Write(req); err != nil {
		return nil, fmt.Errorf("client transport: write: %w", err)
	}

	// Read response frame.
	msg, err := codec.DefaultFrameCodec.ReadFrame(conn)
	if err != nil {
		return nil, fmt.Errorf("client transport: read response: %w", err)
	}

	// Re-encode the message into a frame so DecodeResponse can parse it.
	var buf writerBuffer
	if err := codec.DefaultFrameCodec.WriteFrame(&buf, msg.Payload, codec.FrameMeta{
		ReqID:   msg.ReqID,
		MsgType: msg.MsgType,
		Flags:   msg.Flags,
	}); err != nil {
		return nil, err
	}
	return buf.data, nil
}

// bytesReader wraps a []byte as an io.Reader.
type bytesReader []byte

func (b *bytesReader) Read(p []byte) (int, error) {
	if len(*b) == 0 {
		return 0, io.EOF
	}
	n := copy(p, *b)
	*b = (*b)[n:]
	return n, nil
}

type writerBuffer struct{ data []byte }

func (b *writerBuffer) Write(p []byte) (int, error) {
	b.data = append(b.data, p...)
	return len(p), nil
}
