package codec

import (
	"fmt"
	"reflect"
	"strings"

	fin "github.com/xinchentechnote/fin-proto-runtime-bin-go/codec"
)

// Match typed values, not their source text (e.g. CSV "001" and numeric 1).
func matchPayload(msg fin.BinaryCodec) reflect.Value {
	var body any = msg
	if v := reflect.ValueOf(msg); v.Kind() == reflect.Pointer && v.IsNil() {
		return reflect.Value{}
	}
	if wrapped, ok := msg.(interface{ matchPayload() any }); ok {
		body = wrapped.matchPayload()
	}
	return reflect.Indirect(reflect.ValueOf(body))
}

// FieldMatch builds a predicate for explicitly supplied top-level scalar fields.
// The caller checks the wire message type separately.
func FieldMatch(expected fin.BinaryCodec, data map[string]any, names string) (func(fin.BinaryCodec) bool, error) {
	want := matchPayload(expected)
	if want.Kind() != reflect.Struct {
		return nil, fmt.Errorf("matchBy requires a message body")
	}
	fields := messageFields(want.Type())
	var indices []int
	for _, part := range strings.Split(names, ",") {
		key := strings.TrimSpace(part)
		i, ok := fields[key]
		if !ok || key == "" {
			return nil, fmt.Errorf("invalid matchBy field %q", key)
		}
		delete(fields, key)
		if v := data[key]; v == nil || v == "" {
			return nil, fmt.Errorf("missing matchBy value for %q", key)
		}
		switch want.Field(i).Kind() {
		case reflect.String, reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			indices = append(indices, i)
		default:
			return nil, fmt.Errorf("matchBy field %q must be scalar", key)
		}
	}
	return func(msg fin.BinaryCodec) bool {
		got := matchPayload(msg)
		if !got.IsValid() || got.Type() != want.Type() {
			return false
		}
		for _, i := range indices {
			if !want.Field(i).Equal(got.Field(i)) {
				return false
			}
		}
		return true
	}, nil
}
