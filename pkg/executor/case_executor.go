package executor

import (
	"time"

	log "github.com/sirupsen/logrus"
	"github.com/xinchentechnote/gt-auto/pkg/config"
	"github.com/xinchentechnote/gt-auto/pkg/testcase"
	"github.com/xinchentechnote/gt-auto/pkg/validate"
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
	Cases           []*testcase.TestCase
	Config          config.GwAutoConfig
	createSimulator simulatorFactory
	results         []caseResult
	startedAt       time.Time
	finishedAt      time.Time
}

// NewCaseExecutor creates a new CaseExecutor instance.
func NewCaseExecutor(config config.GwAutoConfig, cases []*testcase.TestCase) *CaseExecutor {
	if config.SimulatorMap == nil {
		config.InitConfigMap()
	}
	return &CaseExecutor{
		Cases:  cases,
		Config: config,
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

	if len(e.Cases) == 0 {
		return RunSummary{}
	}
	manager := newSimulatorManager(e.Config, e.createSimulator)
	defer manager.close()
	manager.startAuto()
	steps := newStepExecutor(manager.get, e.Config.ReceiveTimeoutMs)
	for i, c := range e.Cases {
		e.results = append(e.results, executeCase(i, c, steps))
	}

	for i, c := range e.results {
		showResult(i, c)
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

func showResult(index int, c caseResult) {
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

func executeCase(index int, c *testcase.TestCase, steps stepExecutor) caseResult {
	log.Infof("Start to execute case: %d, %s - %s\n", index, c.CaseID, c.CaseTitle)
	result := caseResult{
		CaseID:    c.CaseID,
		CaseTitle: c.CaseTitle,
		Steps:     make([]testcase.StepValidateResult, len(c.Steps)),
	}
	for i := range c.Steps {
		result.Steps[i] = steps.executeStep(i, &c.Steps[i])
	}
	return result
}
