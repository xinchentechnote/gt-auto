package executor

import (
	"testing"
	"time"

	fin_codec "github.com/xinchentechnote/fin-proto-runtime-bin-go/codec"
	"github.com/xinchentechnote/gt-auto/pkg/config"
	"github.com/xinchentechnote/gt-auto/pkg/testcase"
)

// TestSummarizeCountsResults verifies the run summary aggregates recorded
// step results across cases.
func TestSummarizeCountsResults(t *testing.T) {
	e := &CaseExecutor{}
	e.results = []caseResult{
		{
			CaseID: "c1",
			Steps: []testcase.StepValidateResult{
				{StepID: "s1", Passed: true},
				{StepID: "s2", Passed: false, Error: "boom"},
			},
		},
		{
			CaseID: "c2",
			Steps: []testcase.StepValidateResult{
				{StepID: "s3", Passed: true},
			},
		},
	}
	summary := e.summarize()
	if summary.TotalCases != 2 || summary.TotalSteps != 3 ||
		summary.PassedSteps != 2 || summary.FailedSteps != 1 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
}

// useSimulators exercises the normal manager path with in-memory transports.
func useSimulators(e *CaseExecutor, tools map[string]simulator) {
	for name := range tools {
		e.Config.SimulatorMap[name] = config.SimulatorConfig{Name: name}
	}
	e.createSimulator = func(c config.SimulatorConfig) (simulator, error) { return tools[c.Name], nil }
}

type timeoutProbe struct {
	stubSimulator
	timeout time.Duration
}

func (p *timeoutProbe) Receive(timeout time.Duration) (fin_codec.BinaryCodec, uint32, error) {
	p.timeout = timeout
	return p.stubSimulator.Receive(timeout)
}

func TestRunPassesConfiguredTimeoutToReceive(t *testing.T) {
	tc := &testcase.TestCase{Steps: []testcase.TestStep{{TestTool: "client", ActionType: "Receive", MsgType: "200102"}}}
	e := NewCaseExecutor(config.GwAutoConfig{ReceiveTimeoutMs: 1234}, []*testcase.TestCase{tc})
	probe := &timeoutProbe{stubSimulator: stubSimulator{msgType: 200102}}
	useSimulators(e, map[string]simulator{"client": probe})
	if summary := e.Execute(); summary.PassedSteps != 1 || probe.timeout != 1234*time.Millisecond {
		t.Fatalf("unexpected receive timeout %v, summary %+v", probe.timeout, summary)
	}
}
