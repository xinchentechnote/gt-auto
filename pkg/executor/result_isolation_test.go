package executor

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/gt-auto/pkg/codec"
	"github.com/xinchentechnote/gt-auto/pkg/config"
	"github.com/xinchentechnote/gt-auto/pkg/testcase"
)

func TestSharedDefinitionsKeepIndependentReports(t *testing.T) {
	cases := []*testcase.TestCase{{CaseID: "shared", CaseTitle: "original", Steps: []testcase.TestStep{
		{StepID: "order", TestTool: "client", ActionType: "Send", MsgType: "100101", TestDatas: map[string]any{"Price": "42"}},
	}}}
	first := NewCaseExecutor(config.GwAutoConfig{}, cases)
	second := NewCaseExecutor(config.GwAutoConfig{}, cases)
	useSimulators(first, map[string]simulator{"client": &stubSimulator{}})
	useSimulators(second, map[string]simulator{"client": &failedSender{}})
	require.Equal(t, 1, first.Execute().PassedSteps)
	before := first.BuildReport()
	require.Equal(t, 1, second.Execute().FailedSteps)
	require.Equal(t, before, first.BuildReport())
	require.Contains(t, second.BuildReport().Cases[0].Steps[0].Error, "connection lost")
	require.Empty(t, cases[0].ValidateResults)
	require.Equal(t, map[string]any{"Price": "42"}, cases[0].Steps[0].TestDatas)
	cases[0].CaseTitle = "edited"
	cases[0].Steps[0].StepID = "edited"
	require.Equal(t, before, first.BuildReport())
}

func TestConcurrentExecutorsShareDefinitions(t *testing.T) {
	cases, err := testcase.LoadTestCases("../testcase/testdata/risk_test_case.json")
	require.NoError(t, err)
	c := &codec.BinaryRiskMessageCodec{}
	order, err := c.JSONToStruct(stepMessage(&cases[0].Steps[1]))
	require.NoError(t, err)
	confirmation, err := c.JSONToStruct(stepMessage(&cases[0].Steps[3]))
	require.NoError(t, err)
	var group sync.WaitGroup
	for i := range 8 {
		group.Add(1)
		go func() {
			defer group.Done()
			e := NewCaseExecutor(config.GwAutoConfig{}, cases)
			oms := stubSimulator{msgType: 200102, body: confirmation}
			tools := map[string]simulator{"risk_bin_oms_1": &oms}
			tools["risk_bin_tgw_1"] = &stubSimulator{msgType: 100101, body: order}
			wantFailures := 0
			if i%2 == 0 {
				wantFailures = 1
				tools["risk_bin_oms_1"] = &failedSender{oms}
			}
			useSimulators(e, tools)
			summary := e.Execute()
			report := e.BuildReport()
			if summary != report.Summary || summary.TotalSteps != 4 || summary.FailedSteps != wantFailures || summary.FieldChecks != 2 || report.Cases[0].Steps[0].Passed != (i%2 != 0) {
				t.Errorf("executor %d returned inconsistent results: %+v", i, report)
			}
		}()
	}
	group.Wait()
}

func TestRerunKeepsPriorReportAndResetsEmptyRun(t *testing.T) {
	tc := &testcase.TestCase{CaseID: "rerun", Steps: []testcase.TestStep{{StepID: "first", SkipReason: "bad data"}}}
	e := NewCaseExecutor(config.GwAutoConfig{}, []*testcase.TestCase{tc})
	require.Empty(t, e.BuildReport().Cases)
	e.Execute()
	previous := e.BuildReport()
	tc.Steps[0].StepID = "second"
	tc.Steps[0].SkipReason = "different input"
	e.Execute()
	require.Equal(t, "second", e.BuildReport().Cases[0].Steps[0].StepID)
	require.Equal(t, "first", previous.Cases[0].Steps[0].StepID)
	require.Contains(t, previous.Cases[0].Steps[0].Error, "bad data")
	e.Cases = nil
	require.Equal(t, RunSummary{}, e.Execute())
	require.Empty(t, e.BuildReport().Cases)
}
