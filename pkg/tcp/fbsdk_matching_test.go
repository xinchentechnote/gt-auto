//go:build fbsdk

package tcp

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/fbsdk/go/fbsdk"
	fin "github.com/xinchentechnote/fin-proto-runtime-bin-go/codec"
	"github.com/xinchentechnote/gt-auto/pkg/codec"
)

func TestSDKMatchAndReconnect(t *testing.T) {
	s := &FbsdkSimulator{}
	defer s.Close()
	bridge := &spiBridge{sim: s}
	bridge.OnFrontConnected()
	for _, id := range []uint64{1, 2} {
		bridge.OnOrderConfirm(&fbsdk.OrderConfirm{ClOrdID: id})
	}
	data := map[string]any{"MsgType": "66", "ClOrdID": "002"}
	expected, err := s.GetCodec().JSONToStruct(data)
	require.NoError(t, err)
	matches, err := codec.FieldMatch(expected, data, "ClOrdID")
	require.NoError(t, err)
	got, _, err := s.ReceiveMatching(time.Second, func(_ uint32, m fin.BinaryCodec) bool { return matches(m) })
	require.NoError(t, err)
	require.Equal(t, uint64(2), got.(*codec.FbsdkMessage).Confirm.ClOrdID)
	bridge.OnDisconnected("test")
	bridge.OnFrontConnected()
	bridge.OnOrderConfirm(&fbsdk.OrderConfirm{ClOrdID: 3})
	got, _, err = s.Receive(time.Second)
	require.NoError(t, err)
	require.Equal(t, uint64(3), got.(*codec.FbsdkMessage).Confirm.ClOrdID)
}
