package codec_test

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/gt-auto/pkg/codec"
	"github.com/xinchentechnote/gt-auto/pkg/testcase"
)

func TestJSONCaseExactIntegers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "orders.json")
	const data = `{"cases":[{"steps":[{"msgType":100101,"testData":{
 "ID":9007199254740993,"Price":-9223372036854775808,"Orders":[{"Qty":18446744073709551615}]
 }}]}]}`
	require.NoError(t, os.WriteFile(path, []byte(data), 0600))
	cases, err := testcase.LoadTestCases(path)
	require.NoError(t, err)
	var msg struct {
		ID     string
		Price  int64
		Orders []struct{ Qty uint64 }
	}
	require.NoError(t, codec.ConvertMapToStruct(cases[0].Steps[0].TestDatas, &msg))
	require.Equal(t, "9007199254740993", msg.ID)
	require.Equal(t, int64(math.MinInt64), msg.Price)
	require.Len(t, msg.Orders, 1)
	require.Equal(t, uint64(math.MaxUint64), msg.Orders[0].Qty)
}

func TestIntegerFieldBounds(t *testing.T) {
	type side uint8
	var msg struct {
		Side   side
		Offset int8
		Qty    uint64
	}
	require.NoError(t, codec.ConvertMapToStruct(map[string]any{"Side": "255", "Offset": float64(-128), "Qty": json.Number("9007199254740993")}, &msg))
	require.Equal(t, side(255), msg.Side)
	require.Equal(t, int8(-128), msg.Offset)
	require.Equal(t, uint64(9007199254740993), msg.Qty)
	for field, inputs := range map[string][]any{
		"Side":   {"256", "-1", -1.0, 1.5, json.Number("255.00000000000000001")},
		"Offset": {"128", "-129", json.Number("1e2"), math.NaN(), math.Inf(1)},
		"Qty":    {"18446744073709551616", float64(1 << 53)},
	} {
		for _, input := range inputs {
			err := codec.ConvertMapToStruct(map[string]any{field: input}, &msg)
			require.ErrorContains(t, err, "field '"+field+"'", "input %v", input)
		}
	}
}
