package executor

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/gt-auto/pkg/config"
	"github.com/xinchentechnote/gt-auto/pkg/testcase"
)

func TestPreflightCollectsProblemsWithoutChangingInputs(t *testing.T) {
	tool := config.SimulatorConfig{Name: "client", Type: "oms", Protocol: "binary-risk", ServerAddress: "[::1]:9001"}
	cfg := config.GwAutoConfig{ReceiveTimeoutMs: -1, Simulators: []config.SimulatorConfig{tool, tool, {Name: "", Token: "private-token"}}}
	steps := []testcase.TestStep{
		{StepID: "action", TestTool: "client", ActionType: "Sent"},
		{StepID: "ref", TestTool: "typo", ActionType: "Send"},
		{StepID: "sleep", TestTool: "client", ActionType: "Send", SleepMs: "9223372036854775807"},
		{StepID: "data", TestTool: "client", ActionType: "Receive", SkipReason: "missing data row"},
		{StepID: "range", TestTool: "client", ActionType: "Send", MsgType: "100101", TestDatas: map[string]any{"Price": "99999999999999999999999999"}},
	}
	err := Preflight(cfg, []*testcase.TestCase{{CaseID: "c1", Steps: steps}})
	for _, want := range []string{"receive_timeout_ms", "duplicate simulator", "missing name", "unknown action", "unknown test tool", "sleep_ms", "missing data row", `step 5 ("range")`, "Price"} {
		require.ErrorContains(t, err, want)
	}
	require.NotContains(t, err.Error(), "private-token")
	require.NotContains(t, steps[4].TestDatas, "MsgType")
}

func TestPreflightSimulatorSettings(t *testing.T) {
	for _, tt := range []struct {
		s    config.SimulatorConfig
		want string
	}{
		{config.SimulatorConfig{Type: "tgw"}, "listen_address"},
		{config.SimulatorConfig{Type: "oms", ServerAddress: "example:65536"}, "server_address"},
		{config.SimulatorConfig{Type: "oms", ServerAddress: "host:1", Protocol: "bad"}, "unsupported protocol"},
		{config.SimulatorConfig{Type: "bad"}, "unknown simulator type"},
		{config.SimulatorConfig{Communication: "udp"}, "communication"},
		{config.SimulatorConfig{Type: "oms", Protocol: "fbsdk"}, "matching type"},
		{config.SimulatorConfig{WriteTimeoutMs: maxMilliseconds + 1}, "write_timeout_ms"},
	} {
		_, err := checkSimulator(tt.s)
		require.ErrorContains(t, err, tt.want)
	}
}
