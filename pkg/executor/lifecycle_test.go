package executor

import (
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/gt-auto/pkg/config"
	"github.com/xinchentechnote/gt-auto/pkg/testcase"
)

func TestRunReleasesListenerAndResetsResults(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer occupied.Close()
	addr := occupied.Addr().String()
	cfg := config.GwAutoConfig{Simulators: []config.SimulatorConfig{{Name: "server", Type: "tgw", Protocol: "binary-risk", ListenAddress: addr, AutoStart: true}}}
	cfg.InitConfigMap()
	tc := &testcase.TestCase{Steps: []testcase.TestStep{{TestTool: "server", ActionType: "invalid", StepID: "s1"}}}
	start := time.Now()
	e := NewCaseExecutor(cfg, []*testcase.TestCase{tc})
	require.Empty(t, e.simulatorMap, "constructor should not start network services")
	first := e.Execute()
	require.Less(t, time.Since(start), 2*time.Second, "bind errors should not wait for readiness timeout")
	require.Equal(t, 1, first.FailedSteps)
	require.Contains(t, e.BuildReport().Cases[0].Steps[0].Error, "error starting server")
	require.NoError(t, occupied.Close())
	second := e.Execute()
	require.Equal(t, 1, second.FailedSteps)
	require.Len(t, e.BuildReport().Cases[0].Steps, 1)
	require.Contains(t, e.BuildReport().Cases[0].Steps[0].Error, "unknown action")
	require.Empty(t, e.simulatorMap)
	rebound, err := net.Listen("tcp", addr)
	require.NoError(t, err)
	require.NoError(t, rebound.Close())
}

// Exercise both directions over real loopback TCP using the repository's
// order/confirmation fixture. No external gateway or fixed port is required.
func TestRepeatedLoopbackRun(t *testing.T) {
	cases, err := testcase.LoadTestCases("../testcase/testdata/risk_test_case.json")
	require.NoError(t, err)
	reservation, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := reservation.Addr().String()
	require.NoError(t, reservation.Close())
	e := NewCaseExecutor(config.GwAutoConfig{ReceiveTimeoutMs: 1000, Simulators: []config.SimulatorConfig{
		{Name: "risk_bin_tgw_1", Type: "tgw", Protocol: "binary-risk", ListenAddress: addr, AutoStart: true},
		{Name: "risk_bin_oms_1", Type: "oms", Protocol: "binary-risk", ServerAddress: addr},
	}}, cases)
	var previous RunSummary
	for run := range 2 {
		summary := e.Execute()
		require.Zero(t, summary.FailedSteps, "%+v", e.BuildReport())
		require.Equal(t, len(cases[0].Steps), summary.PassedSteps)
		require.Equal(t, 2, summary.FieldChecks)
		if run > 0 {
			require.Equal(t, previous, summary)
		}
		previous = summary
		require.Empty(t, e.simulatorMap)
	}
}
