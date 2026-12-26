package codec

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestFieldMatchUsesEveryTypedKey(t *testing.T) {
	c := &BinaryRiskMessageCodec{}
	data := map[string]any{"MsgType": "100101", "Price": "00042", "ClOrdID": "A", "OrderQty": "10"}
	expected, err := c.JSONToStruct(data)
	require.NoError(t, err)
	matches, err := FieldMatch(expected, data, "ClOrdID, Price")
	require.NoError(t, err)
	for _, tt := range []struct {
		id, price string
		want      bool
	}{{"A", "42", true}, {"B", "42", false}, {"A", "43", false}} {
		actual, err := c.JSONToStruct(map[string]any{"MsgType": "100101", "Price": tt.price, "ClOrdID": tt.id, "OrderQty": "22"})
		require.NoError(t, err)
		require.Equal(t, tt.want, matches(actual))
	}
	require.False(t, matches(nil))
}
