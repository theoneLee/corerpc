package codec

import (
	"google.golang.org/protobuf/proto"
)

// ProtoSerializer implements Serializer using protobuf.
type ProtoSerializer struct{}

func (p *ProtoSerializer) Marshal(v proto.Message) ([]byte, error) {
	return proto.Marshal(v)
}

func (p *ProtoSerializer) Unmarshal(data []byte, v proto.Message) error {
	return proto.Unmarshal(data, v)
}

// DefaultSerializer is the package-level ProtoSerializer.
var DefaultSerializer Serializer = &ProtoSerializer{}
