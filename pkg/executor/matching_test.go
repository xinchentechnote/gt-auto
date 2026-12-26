package executor

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/gt-auto/pkg/config"
	"github.com/xinchentechnote/gt-auto/pkg/testcase"
)

func TestLoopbackOutOfOrderAndLateReplies(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := listener.Addr().String()
	require.NoError(t, listener.Close())
	cfg := config.GwAutoConfig{ReceiveTimeoutMs: 200, Simulators: []config.SimulatorConfig{
		{Name: "server", Type: "tgw", Protocol: "binary-risk", ListenAddress: addr, AutoStart: true},
		{Name: "client", Type: "oms", Protocol: "binary-risk", ServerAddress: addr},
	}}
	path := filepath.Join(t.TempDir(), "case.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"cases":[{"caseId":"late","steps":[
 {"stepId":"timeout","actionType":"Receive","testTool":"server","msgType":200102,"matchBy":"ClOrdID","testData":{"ClOrdID":"A"}},
 {"stepId":"late-A","actionType":"Send","testTool":"client","msgType":200102,"testData":{"ClOrdID":"A"}},
 {"stepId":"send-B","actionType":"Send","testTool":"client","msgType":200102,"testData":{"ClOrdID":"B"}},
 {"stepId":"receive-B","actionType":"Receive","testTool":"server","msgType":200102,"matchBy":"ClOrdID","verifyRequired":true,"testData":{"ClOrdID":"B"}},
 {"stepId":"fifo-A","actionType":"Receive","testTool":"server","msgType":200102,"verifyRequired":true,"testData":{"ClOrdID":"A"}}
 ]}]}`), 0600))
	cases, err := testcase.LoadTestCases(path)
	require.NoError(t, err)
	require.NoError(t, Preflight(cfg, cases))
	e := NewCaseExecutor(cfg, cases)
	summary := e.Execute()
	require.Equal(t, 1, summary.FailedSteps)
	require.Equal(t, 4, summary.PassedSteps)
	require.Equal(t, 2, summary.FieldChecks)
	first := e.BuildReport().Cases[0].Steps[0]
	require.False(t, first.Passed)
	require.Contains(t, first.Error, "no matching message")
	require.Contains(t, first.Error, "ClOrdID")
}

func TestMatchByPreflight(t *testing.T) {
	cfg := config.GwAutoConfig{Simulators: []config.SimulatorConfig{{Name: "server", Type: "tgw", Protocol: "binary-risk", ListenAddress: ":0"}}}
	step := testcase.TestStep{ActionType: "Receive", TestTool: "server", MsgType: "200102", TestDatas: map[string]any{"ClOrdID": "A", "UniqueOrderID": "1"}}
	check := func(fields string) error {
		step.MatchBy = fields
		return Preflight(cfg, []*testcase.TestCase{{Steps: []testcase.TestStep{step}}})
	}
	require.NoError(t, check("ClOrdID, UniqueOrderID"))
	for _, fields := range []string{"ClOrdId", "ClOrdID,", "ClOrdID,ClOrdID", "ExecType", "StepId", "MsgType"} {
		require.ErrorContains(t, check(fields), "matchBy")
	}
	step.ActionType = "Send"
	require.ErrorContains(t, check("ClOrdID"), "only valid for Receive")
}
