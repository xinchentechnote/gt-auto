package executor

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	log "github.com/sirupsen/logrus"
	"github.com/xinchentechnote/fin-proto-runtime-bin-go/codec"
	"github.com/xinchentechnote/gt-auto/pkg/config"
	"github.com/xinchentechnote/gt-auto/pkg/tcp"
	"github.com/xinchentechnote/gt-auto/pkg/testcase"
	"github.com/xinchentechnote/gt-auto/pkg/validate"
)

// defaultReceiveTimeout is used when the config does not set
// receive_timeout_ms.
const defaultReceiveTimeout = 5 * time.Second

const (
	// readyPollInterval is how often waitReady checks simulator readiness.
	readyPollInterval = 10 * time.Millisecond
	// readyTimeout bounds how long waitReady waits for a simulator to start.
	readyTimeout = 5 * time.Second
)

// caseResult snapshots the case identity and owns this run's step results.
type caseResult struct {
	CaseID    string
	CaseTitle string
	Steps     []testcase.StepValidateResult
}

// CaseExecutor runs a read-only suite. Separate executors may share definitions.
// Calls on the same executor must be serialized.
type CaseExecutor struct {
	Cases          []*testcase.TestCase
	Config         config.GwAutoConfig
	simulatorMap   map[string]tcp.Simulator[codec.BinaryCodec]
	startErrors    map[string]error
	receiveTimeout time.Duration
	results        []caseResult
	startedAt      time.Time
	finishedAt     time.Time
}

// NewCaseExecutor creates a new CaseExecutor instance.
func NewCaseExecutor(config config.GwAutoConfig, cases []*testcase.TestCase) *CaseExecutor {
	receiveTimeout := defaultReceiveTimeout
	if config.ReceiveTimeoutMs > 0 {
		receiveTimeout = time.Duration(config.ReceiveTimeoutMs) * time.Millisecond
	}
	if config.SimulatorMap == nil {
		config.InitConfigMap()
	}
	return &CaseExecutor{
		Cases:          cases,
		Config:         config,
		simulatorMap:   make(map[string]tcp.Simulator[codec.BinaryCodec]),
		receiveTimeout: receiveTimeout,
	}
}

func (e *CaseExecutor) initSimulator() {
	for _, cfg := range e.Config.Simulators {
		if cfg.AutoStart {
			if _, err := e.getOrStartSimulator(cfg.Name); err != nil {
				log.Error(err)
			}
		}
	}
}

func (e *CaseExecutor) closeSimulators() {
	for name, sim := range e.simulatorMap {
		if err := sim.Close(); err != nil {
			log.Errorf("close simulator %s: %v", name, err)
		}
		delete(e.simulatorMap, name)
	}
	clear(e.startErrors)
}

// Start blocks in the TGW accept loop but returns after dialing for OMS.
// Observe startup errors directly while waiting for readiness.
func startAndWait(sim tcp.Simulator[codec.BinaryCodec], timeout time.Duration) error {
	started := make(chan error, 1)
	go func() { started <- sim.Start() }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	ticker := time.NewTicker(readyPollInterval)
	defer ticker.Stop()
	for {
		select {
		case err := <-started:
			if err != nil {
				return err
			}
			started = nil
		case <-ticker.C:
		case <-timer.C:
			return fmt.Errorf("not ready within %s", timeout)
		}
		if sim.Ready() {
			return nil
		}
	}
}

// RunSummary aggregates the outcome of a full test run.
type RunSummary struct {
	TotalCases  int
	TotalSteps  int
	FieldChecks int // steps that actually ran a field comparison, including mismatches
	PassedSteps int
	FailedSteps int
}

// Execute runs the test cases and returns a run summary.
func (e *CaseExecutor) Execute() RunSummary {
	e.startedAt = time.Now()
	e.results = make([]caseResult, 0, len(e.Cases))
	defer func() { e.finishedAt = time.Now() }()
	defer e.closeSimulators()
	if len(e.Cases) == 0 {
		return RunSummary{}
	}
	e.initSimulator()
	for i, c := range e.Cases {
		e.results = append(e.results, e.executeCase(i, c))
	}

	for i, c := range e.results {
		e.showResult(i, c)
	}
	return e.summarize()
}

// summarize aggregates the recorded validation results across all cases.
func (e *CaseExecutor) summarize() RunSummary {
	summary := RunSummary{TotalCases: len(e.results)}
	for _, c := range e.results {
		for _, result := range c.Steps {
			summary.TotalSteps++
			if result.FieldsCompared {
				summary.FieldChecks++
			}
			if result.Passed {
				summary.PassedSteps++
			} else {
				summary.FailedSteps++
			}
		}
	}
	return summary
}

func (e *CaseExecutor) showResult(index int, c caseResult) {
	log.Infof("Show to case result: %d, %s - %s\n", index, c.CaseID, c.CaseTitle)
	for _, result := range c.Steps {
		if result.Error != "" {
			log.Errorf("Show to case result: %d, %s❌ step failed: %s", result.Index, result.StepID, result.Error)
			continue
		}
		if !result.Passed {
			log.Errorf("Show to case result: %d, %s❌", result.Index, result.StepID)
			validate.RenderDiffTable(result.Detail)
		} else {
			log.Infof("Show to case result: %d-%s:✅", result.Index, result.StepID)
		}
	}
}

func (e *CaseExecutor) executeCase(index int, c *testcase.TestCase) caseResult {
	log.Infof("Start to execute case: %d, %s - %s\n", index, c.CaseID, c.CaseTitle)
	result := caseResult{CaseID: c.CaseID, CaseTitle: c.CaseTitle, Steps: make([]testcase.StepValidateResult, len(c.Steps))}
	for i := range c.Steps {
		result.Steps[i] = e.executeStep(i, &c.Steps[i])
	}
	return result
}

func (e *CaseExecutor) executeStep(index int, step *testcase.TestStep) testcase.StepValidateResult {
	log.Infof("Start to execute step: %d, %s\n", index, step.StepID)
	started := time.Now()
	comparison, err := e.runStep(step)
	result := testcase.StepValidateResult{
		Index:      index,
		StepID:     step.StepID,
		ActionType: step.ActionType,
		TestTool:   step.TestTool,
		DurationMs: time.Since(started).Milliseconds(),
		Passed:     err == nil,
	}
	if err != nil {
		result.Error = err.Error()
		log.Errorf("Step %d-%s failed: %v", index, step.StepID, err)
	} else if comparison != nil {
		result.FieldsCompared = true
		result.Detail = *comparison
		result.Passed = comparison.Equal
	}
	return result
}

func stepMessage(step *testcase.TestStep) map[string]any {
	data := make(map[string]any, len(step.TestDatas)+1)
	for k, v := range step.TestDatas {
		data[k] = v
	}
	data["MsgType"] = step.MsgType
	return data
}

// runStep returns a comparison only when field verification actually ran.
func (e *CaseExecutor) runStep(step *testcase.TestStep) (*validate.CompareResult, error) {
	if step.SkipReason != "" {
		return nil, fmt.Errorf("step skipped: %s", step.SkipReason)
	}
	simulator, err := e.getOrStartSimulator(step.TestTool)
	if err != nil {
		return nil, err
	}
	sleepBeforeStep(step)
	data := stepMessage(step)
	switch step.ActionType {
	case "Send":
		if err := simulator.SendFromJSON(data); err != nil {
			return nil, fmt.Errorf("send failed: %w", err)
		}
		return nil, nil
	case "Receive":
		expect, err := simulator.GetCodec().JSONToStruct(data)
		if err != nil {
			return nil, fmt.Errorf("build expected message: %w", err)
		}
		actual, actualMsgType, err := simulator.Receive(e.receiveTimeout)
		if err != nil {
			return nil, fmt.Errorf("receive failed: %w", err)
		}
		expectedMsgType, err := strconv.ParseUint(strings.TrimSpace(step.MsgType), 10, 32)
		if err != nil {
			return nil, fmt.Errorf("invalid MsgType %q in step", step.MsgType)
		}
		if actualMsgType != uint32(expectedMsgType) {
			return nil, fmt.Errorf("received MsgType %d, expected %d", actualMsgType, expectedMsgType)
		}
		if !step.VerifyRequired {
			return nil, nil
		}
		result := validate.CompareStruct(expect, actual)
		return &result, nil
	default:
		return nil, fmt.Errorf("unknown action type: %s", step.ActionType)
	}
}

// getOrStartSimulator returns the simulator for the test tool, lazily
// creating and starting it on first use.
func (e *CaseExecutor) getOrStartSimulator(testTool string) (tcp.Simulator[codec.BinaryCodec], error) {
	if simulator, ok := e.simulatorMap[testTool]; ok {
		return simulator, nil
	}
	if err := e.startErrors[testTool]; err != nil {
		return nil, err
	}
	conf, ok := e.Config.SimulatorMap[testTool]
	if !ok {
		return nil, fmt.Errorf("test tool %q not found in config simulators", testTool)
	}
	simulator, err := tcp.CreateSimulator[codec.BinaryCodec](conf)
	if err == nil {
		err = startAndWait(simulator, readyTimeout)
		if err != nil {
			_ = simulator.Close()
		}
	}
	if err != nil {
		err = fmt.Errorf("simulator %q: %w", testTool, err)
		if e.startErrors == nil {
			e.startErrors = make(map[string]error)
		}
		e.startErrors[testTool] = err
		return nil, err
	}
	e.simulatorMap[testTool] = simulator
	return simulator, nil
}

// sleepBeforeStep honors the step's sleep_ms column, delaying execution of
// the step. Empty or invalid values mean no delay.
func sleepBeforeStep(step *testcase.TestStep) {
	ms, err := strconv.Atoi(strings.TrimSpace(step.SleepMs))
	if err != nil || ms <= 0 {
		return
	}
	time.Sleep(time.Duration(ms) * time.Millisecond)
}
