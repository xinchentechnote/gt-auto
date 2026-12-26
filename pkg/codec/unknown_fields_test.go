package codec

import (
	"testing"

	"github.com/stretchr/testify/require"
	szse "github.com/xinchentechnote/fin-proto-szse-bin-go/messages"
)

func TestUnknownFieldsAcrossProtocols(t *testing.T) {
	for _, tt := range []struct {
		c   MessageCodec
		typ string
	}{
		{&BinaryRiskMessageCodec{}, "100101"},
		{&BinarySseMessageCodec{}, "58"},
		{&BinarySzseMessageCodec{}, "100101"},
	} {
		t.Run(tt.c.ProtoName(), func(t *testing.T) {
			data := map[string]any{"StepId": "row1", "MsgType": tt.typ, "ClOrdID": "123", "Prcie": "sensitive-value", "clordid": ""}
			_, err := tt.c.JSONToStruct(data)
			require.ErrorContains(t, err, "unknown")
			require.Contains(t, err.Error(), "Prcie")
			require.Contains(t, err.Error(), "clordid")
			require.NotContains(t, err.Error(), "sensitive-value")
			require.NotContains(t, err.Error(), "StepId")
			require.NotContains(t, err.Error(), "MsgType")
			_, err = tt.c.EncodeJSONMap(data)
			require.ErrorContains(t, err, "Prcie")
			require.Len(t, data, 5)
		})
	}
}

func TestStrictNestedFields(t *testing.T) {
	msg := szse.NewReportSynchronization()
	parts := []any{
		map[string]any{"StepId": "a", "PartitionNo": "1", "ReportIndex": "2"},
		map[string]any{"StepId": "b", "PartitonNo": "3", "ReportIndex": "4"},
	}
	err := ConvertMapToStruct(map[string]any{"PartitionReport": parts}, msg)
	require.ErrorContains(t, err, "PartitionReport")
	require.ErrorContains(t, err, "[1]")
	require.ErrorContains(t, err, "PartitonNo")
	parts[1] = map[string]any{"StepId": "b", "PartitionNo": "3", "ReportIndex": "4"}
	require.NoError(t, ConvertMapToStruct(map[string]any{"PartitionReport": parts}, msg))
	require.Len(t, msg.PartitionReport, 2)
}

func TestStrictJSONTags(t *testing.T) {
	type inner struct {
		ID      string `json:"OrderID,omitempty"`
		Ignored string `json:"-"`
		Name    string `json:",omitempty"`
	}
	var msg struct{ Order inner }
	data := map[string]any{"OrderID": "123", "Name": "name"}
	require.NoError(t, ConvertMapToStruct(map[string]any{"Order": data}, &msg))
	require.Equal(t, inner{ID: "123", Name: "name"}, msg.Order)
	for _, key := range []string{"ID", "Ignored", "-", "MsgType"} {
		err := ConvertMapToStruct(map[string]any{"Order": map[string]any{key: "value"}}, &msg)
		require.ErrorContains(t, err, "unknown")
		require.ErrorContains(t, err, key)
	}
}

func TestStrictSZSEExtension(t *testing.T) {
	c := &BinarySzseMessageCodec{}
	data := map[string]any{"MsgType": "100101", "ApplID": "010", "ApplExtend": map[string]any{"StepId": "child", "StopPx": "42"}}
	msg, err := c.JSONToStruct(data)
	require.NoError(t, err)
	require.Equal(t, int64(42), msg.(*szse.NewOrder).ApplExtend.(*szse.Extend100101).StopPx)
	data["ApplExtend"] = map[string]any{"StopPxx": "42"}
	_, err = c.JSONToStruct(data)
	require.ErrorContains(t, err, "ApplExtend")
	require.ErrorContains(t, err, "StopPxx")
}
