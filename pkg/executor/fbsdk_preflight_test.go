//go:build fbsdk

package executor

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/gt-auto/pkg/config"
	"github.com/xinchentechnote/gt-auto/pkg/testcase"
)

func TestFbsdkRequestPreflight(t *testing.T) {
	cfg := config.GwAutoConfig{Simulators: []config.SimulatorConfig{{Name: "sdk", Type: "fbsdk", Protocol: "fbsdk", ServerAddress: "localhost:19401"}}}
	for _, tt := range []struct {
		typ  string
		data map[string]any
		want string
	}{
		{"80", map[string]any{"AccountID": "42"}, ""},
		{"82", map[string]any{"AccountID": "42", "SecurityID": "600000"}, ""},
		{"84", map[string]any{"ClOrdID": "18446744073709551615"}, ""},
		{"86", map[string]any{"ClOrdID": "10", "ExecID": "123"}, ""},
		{"80", map[string]any{"AccountID": "4294967296"}, "AccountID"},
		{"84", map[string]any{"ExecID": "1"}, "unknown fields"},
		{"66", nil, "66"},
	} {
		t.Run(tt.typ, func(t *testing.T) {
			step := testcase.TestStep{ActionType: "Send", TestTool: "sdk", MsgType: tt.typ, TestDatas: tt.data}
			err := Preflight(cfg, []*testcase.TestCase{{Steps: []testcase.TestStep{step}}})
			if tt.want == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tt.want)
			}
		})
	}
}
