package protocol

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

// Encoding est le format de serialisation sur le fil.
type Encoding string

const (
	EncodingJSON     Encoding = "json"
	EncodingProtobuf Encoding = "protobuf"
)

// Codec encode/decode les messages dans un format donne.
type Codec interface {
	Encode(m *Message) ([]byte, error)
	Decode(data []byte) (*Message, error)
	Name() Encoding
}

// JSONCodec est le codec par defaut (debug, curl-friendly).
type JSONCodec struct{}

func (JSONCodec) Name() Encoding { return EncodingJSON }

func (JSONCodec) Encode(m *Message) ([]byte, error) {
	return json.Marshal(m)
}

func (JSONCodec) Decode(data []byte) (*Message, error) {
	var m Message
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("decode message: %w", err)
	}
	if m.Version != Version {
		return nil, fmt.Errorf("unsupported protocol version: %d (expected %d)", m.Version, Version)
	}
	return &m, nil
}

// CodecFor retourne le codec demande (defaut: JSON).
func CodecFor(enc Encoding) Codec {
	if enc == EncodingProtobuf {
		return ProtoCodec{}
	}
	return JSONCodec{}
}

// EncodeWith encode avec l'encodage demande.
func EncodeWith(m *Message, enc Encoding) ([]byte, error) {
	return CodecFor(enc).Encode(m)
}

// DecodeAuto detecte le format (JSON si commence par '{', sinon protobuf).
func DecodeAuto(data []byte) (*Message, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("decode message: empty frame")
	}
	if trimmed[0] == '{' {
		return JSONCodec{}.Decode(data)
	}
	return ProtoCodec{}.Decode(data)
}

// ---------------------------------------------------------------------------
// Protobuf : enveloppe binaire. Le payload reste du JSON brut (octets),
// ce qui permet une migration incrementale JSON -> protobuf.
// Schema de reference : proto/c2forge.proto
//
//	version   = 1 (int32)
//	type      = 2 (string)
//	id        = 3 (string)
//	timestamp = 4 (string, RFC3339Nano)
//	agent_id  = 5 (string)
//	task_id   = 6 (string)
//	payload   = 7 (bytes)
// ---------------------------------------------------------------------------

var (
	envelopeDesc protoreflect.MessageDescriptor
	envelopeOnce sync.Once
	envelopeErr  error
)

func strp(s string) *string { return &s }

func envelopeDescriptor() (protoreflect.MessageDescriptor, error) {
	envelopeOnce.Do(func() {
		int32t := descriptorpb.FieldDescriptorProto_TYPE_INT32
		stringt := descriptorpb.FieldDescriptorProto_TYPE_STRING
		bytest := descriptorpb.FieldDescriptorProto_TYPE_BYTES
		optional := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL
		field := func(name string, num int32, typ descriptorpb.FieldDescriptorProto_Type) *descriptorpb.FieldDescriptorProto {
			return &descriptorpb.FieldDescriptorProto{
				Name:   strp(name),
				Number: proto.Int32(num),
				Label:  &optional,
				Type:   &typ,
			}
		}
		fd := &descriptorpb.FileDescriptorProto{
			Name:    strp("c2forge/envelope.proto"),
			Package: strp("c2forge.v1"),
			Syntax:  strp("proto3"),
			MessageType: []*descriptorpb.DescriptorProto{
				{
					Name: strp("Envelope"),
					Field: []*descriptorpb.FieldDescriptorProto{
						field("version", 1, int32t),
						field("type", 2, stringt),
						field("id", 3, stringt),
						field("timestamp", 4, stringt),
						field("agent_id", 5, stringt),
						field("task_id", 6, stringt),
						field("payload", 7, bytest),
					},
				},
			},
		}
		f, err := protodesc.NewFile(fd, nil)
		if err != nil {
			envelopeErr = fmt.Errorf("build envelope descriptor: %w", err)
			return
		}
		envelopeDesc = f.Messages().ByName("Envelope")
	})
	return envelopeDesc, envelopeErr
}

// ProtoCodec implemente Codec en protobuf binaire.
type ProtoCodec struct{}

func (ProtoCodec) Name() Encoding { return EncodingProtobuf }

func (ProtoCodec) Encode(m *Message) ([]byte, error) {
	desc, err := envelopeDescriptor()
	if err != nil {
		return nil, err
	}
	msg := dynamicpb.NewMessage(desc)
	fields := desc.Fields()
	msg.Set(fields.ByNumber(1), protoreflect.ValueOfInt32(int32(m.Version)))
	msg.Set(fields.ByNumber(2), protoreflect.ValueOfString(string(m.Type)))
	msg.Set(fields.ByNumber(3), protoreflect.ValueOfString(m.ID))
	msg.Set(fields.ByNumber(4), protoreflect.ValueOfString(m.Timestamp.UTC().Format(time.RFC3339Nano)))
	msg.Set(fields.ByNumber(5), protoreflect.ValueOfString(m.AgentID))
	msg.Set(fields.ByNumber(6), protoreflect.ValueOfString(m.TaskID))
	msg.Set(fields.ByNumber(7), protoreflect.ValueOfBytes([]byte(m.Payload)))
	return proto.Marshal(msg)
}

func (ProtoCodec) Decode(data []byte) (*Message, error) {
	desc, err := envelopeDescriptor()
	if err != nil {
		return nil, err
	}
	msg := dynamicpb.NewMessage(desc)
	if err := proto.Unmarshal(data, msg); err != nil {
		return nil, fmt.Errorf("decode message: %w", err)
	}
	fields := desc.Fields()
	m := &Message{
		Version: int(msg.Get(fields.ByNumber(1)).Int()),
		Type:    MessageType(msg.Get(fields.ByNumber(2)).String()),
		ID:      msg.Get(fields.ByNumber(3)).String(),
		AgentID: msg.Get(fields.ByNumber(5)).String(),
		TaskID:  msg.Get(fields.ByNumber(6)).String(),
		Payload: json.RawMessage(msg.Get(fields.ByNumber(7)).Bytes()),
	}
	if ts, err := time.Parse(time.RFC3339Nano, msg.Get(fields.ByNumber(4)).String()); err == nil {
		m.Timestamp = ts
	}
	if m.Version != Version {
		return nil, fmt.Errorf("unsupported protocol version: %d (expected %d)", m.Version, Version)
	}
	return m, nil
}
