package codec

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"

	"github.com/xinchentechnote/fin-proto-runtime-bin-go/codec"
)

// ErrInvalidPacket is returned when a packet is invalid.
var ErrInvalidPacket = errors.New("invalid packet")

// msgTypeFromMap extracts the MsgType field from a JSON-like message map and
// converts it to the numeric message type used by the binary protocols.
// It reports a descriptive error instead of panicking on missing or
// mistyped fields.
func msgTypeFromMap(message map[string]interface{}) (uint32, error) {
	raw, ok := message["MsgType"]
	if !ok {
		return 0, fmt.Errorf("missing MsgType field")
	}
	str, ok := raw.(string)
	if !ok {
		return 0, fmt.Errorf("MsgType must be a string, got %T", raw)
	}
	msgType, err := strconv.ParseUint(str, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid MsgType %q: %w", str, err)
	}
	return uint32(msgType), nil
}

// MessageCodec is an interface for encoding and decoding messages.
type MessageCodec interface {
	//ProtoName name of the proto
	ProtoName() string
	// EncodeJSONMap encodes a map into a byte slice.
	EncodeJSONMap(map[string]interface{}) ([]byte, error)
	// JSONToStruct converts a JSON-like map to a Message.
	JSONToStruct(map[string]interface{}) (codec.BinaryCodec, error)
	// Encode encodes a Message into a byte slice prefixed with its message
	// type. It returns the encoded byte slice and an error if any.
	Encode(msgType uint32, message codec.BinaryCodec) ([]byte, error)
	// Decode decodes a byte slice into a Message.
	// It returns the decoded Message and an error if any.
	// The byte slice must be of the correct length for the message type.
	Decode([]byte) (interface{}, codec.BinaryCodec, error)
}

// ConvertMapToStruct converts a map to a struct.
func ConvertMapToStruct(data map[string]interface{}, target interface{}) error {
	v := reflect.ValueOf(target)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return fmt.Errorf("target must be a non-nil pointer to struct")
	}
	v = v.Elem()
	t := v.Type()

	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		fieldValue := v.Field(i)

		// 使用 JSON tag，如果有的话
		jsonKey := field.Tag.Get("json")
		if jsonKey == "" {
			jsonKey = field.Name
		}

		raw, ok := data[jsonKey]
		if !ok {
			continue
		}

		if !fieldValue.CanSet() {
			continue
		}

		converted, err := convertValue(raw, field.Type)
		if err != nil {
			return fmt.Errorf("field '%s': %w", field.Name, err)
		}
		fieldValue.Set(converted)
	}

	return nil
}

func convertValue(input interface{}, targetType reflect.Type) (reflect.Value, error) {
	switch targetType.Kind() {
	case reflect.String:
		switch v := input.(type) {
		case json.Number:
			return reflect.ValueOf(v.String()).Convert(targetType), nil
		case string:
			return reflect.ValueOf(v).Convert(targetType), nil
		case float64:
			return reflect.ValueOf(strconv.FormatFloat(v, 'f', -1, 64)), nil
		case int:
			return reflect.ValueOf(strconv.Itoa(v)), nil
		default:
			return reflect.Value{}, fmt.Errorf("cannot convert %T to string", input)
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return convertInteger(input, targetType)

	case reflect.Bool:
		switch v := input.(type) {
		case bool:
			return reflect.ValueOf(v), nil
		case string:
			b, err := strconv.ParseBool(v)
			if err != nil {
				return reflect.Value{}, err
			}
			return reflect.ValueOf(b), nil
		default:
			return reflect.Value{}, fmt.Errorf("cannot convert %T to bool", input)
		}

	case reflect.Struct:
		// 支持嵌套 struct（递归）
		if m, ok := input.(map[string]interface{}); ok {
			val := reflect.New(targetType).Elem()
			err := ConvertMapToStruct(m, val.Addr().Interface())
			return val, err
		}
	case reflect.Pointer:
		// 支持嵌套指针 struct（如 []*PartitionReport 的元素）
		if m, ok := input.(map[string]interface{}); ok {
			val := reflect.New(targetType.Elem())
			if err := ConvertMapToStruct(m, val.Interface()); err != nil {
				return reflect.Value{}, err
			}
			return val, nil
		}
	case reflect.Slice:
		// 支持嵌套列表：逐元素递归，保留字符串到数值等宽松转换；
		// 非数组输入交给 JSON 解码 fallback
		if arr, ok := input.([]interface{}); ok {
			out := reflect.MakeSlice(targetType, 0, len(arr))
			for _, item := range arr {
				element, err := convertValue(item, targetType.Elem())
				if err != nil {
					return reflect.Value{}, fmt.Errorf("element: %w", err)
				}
				out = reflect.Append(out, element)
			}
			return out, nil
		}
	}

	// 默认处理为 JSON 解码
	bytes, err := json.Marshal(input)
	if err != nil {
		return reflect.Value{}, err
	}
	val := reflect.New(targetType).Interface()
	if err := json.Unmarshal(bytes, val); err != nil {
		return reflect.Value{}, err
	}
	return reflect.ValueOf(val).Elem(), nil
}

// convertInteger parses at the destination width so narrowing cannot wrap.
func convertInteger(input any, target reflect.Type) (reflect.Value, error) {
	var text string
	switch v := input.(type) {
	case string:
		text = v
	case json.Number:
		text = v.String()
	case float64:
		// Callers using the default JSON decoder may already have lost digits.
		if v <= -(1<<53) || v >= 1<<53 {
			return reflect.Value{}, fmt.Errorf("unsafe float64 %v for %s: use a decimal string or json.Number", v, target)
		}
		text = strconv.FormatFloat(v, 'f', -1, 64)
	default:
		return reflect.Value{}, fmt.Errorf("cannot convert %T to %s", input, target)
	}

	out := reflect.New(target).Elem()
	if out.CanInt() {
		n, err := strconv.ParseInt(text, 10, target.Bits())
		if err != nil {
			return reflect.Value{}, fmt.Errorf("invalid %s: %w", target, err)
		}
		out.SetInt(n)
	} else {
		n, err := strconv.ParseUint(text, 10, target.Bits())
		if err != nil {
			return reflect.Value{}, fmt.Errorf("invalid %s: %w", target, err)
		}
		out.SetUint(n)
	}
	return out, nil
}
