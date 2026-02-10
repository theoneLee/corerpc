package codec

import (
	"corerpc/errs"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// Codec 定义了序列化与反序列化的接口.
// 它是连接业务对象(Go struct)与传输层字节流([]byte)的桥梁.
type Codec interface {
	// Encode 将业务对象(通常是 proto.Message)序列化为字节流.
	Encode(v interface{}) ([]byte, error)

	// Decode 将字节流反序列化为业务对象.
	Decode(data []byte, v interface{}) error

	// Name 返回编解码器的名称，用于在协议头中标识使用的编解码方式.
	Name() string
}

// 为什么要这么设计：
// 1. 屏蔽序列化细节：业务逻辑不需要关心数据是 PB 还是 JSON，只需调用 Encode/Decode。
// 2. 插件化：通过实现该接口，可以轻松扩展其他序列化方式（如 MsgPack, Avro）。
// 3. 协议协商：Transport 层通过获取 Codec.Name()，可以在协议帧中填入 Codec ID，实现客户端/服务端的一致性交互。

// PbCodec pb 实现
type PbCodec struct {
}

var DefaultPbCodec = &PbCodec{}

func (c *PbCodec) Encode(v interface{}) ([]byte, error) {
	if msg, ok := v.(proto.Message); ok {
		return proto.Marshal(msg)
	}
	return nil, errs.Wrap(errs.ErrEncodeFail, "v is not proto.Message")
}

func (c *PbCodec) Decode(data []byte, v interface{}) error {
	if msg, ok := v.(proto.Message); ok {
		return proto.Unmarshal(data, msg)
	}
	return errs.Wrap(errs.ErrDecodeFail, "v is not proto.Message")
}

func (c *PbCodec) Name() string {
	return "pb"
}

type PbJsonCodec struct {
}

func (c *PbJsonCodec) Encode(v interface{}) ([]byte, error) {
	if msg, ok := v.(proto.Message); ok {
		return protojson.Marshal(msg)
	}
	return nil, errs.Wrap(errs.ErrEncodeFail, "v is not proto.Message")
}

func (c *PbJsonCodec) Decode(data []byte, v interface{}) error {
	if msg, ok := v.(proto.Message); ok {
		return protojson.Unmarshal(data, msg)
	}
	return errs.Wrap(errs.ErrDecodeFail, "v is not proto.Message")
}

func (c *PbJsonCodec) Name() string {
	return "pbjson"
}

var DefaultPbJsonCodec = &PbJsonCodec{}
