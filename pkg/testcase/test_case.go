package testcase

import (
	"github.com/xinchentechnote/gt-auto/pkg/validate"
)

// TestStep represents a single step in a test case.
type TestStep struct {
	StepID         string
	SleepMs        string
	StepDesc       string
	ActionType     string
	TestTool       string
	MsgType        string
	TestData       string
	VerifyRequired bool
	MatchBy        string
	TestDatas      map[string]any
	// Deprecated: execution compares local values without mutating the step.
	Expect any
	actual any
	// SkipReason is non-empty when the parser could not fully build the step
	// (e.g. its test data could not be resolved); the executor records such
	// steps as failures instead of dropping them.
	SkipReason string
}

// SetActual set receive actual data
//
// Deprecated: Use validate.CompareStruct with local values.
func (t *TestStep) SetActual(actual interface{}) {
	t.actual = actual
}

// SetExpect sets the expected value for the step.
//
// Deprecated: Use validate.CompareStruct with local values.
func (t *TestStep) SetExpect(expect interface{}) {
	t.Expect = expect
}

// Validate expect and actual
//
// Deprecated: Use validate.CompareStruct with local values.
func (t *TestStep) Validate() validate.CompareResult {
	result := validate.CompareStruct(t.Expect, t.actual)
	return result
}

// StepValidateResult records one executed step, with optional field comparison.
type StepValidateResult struct {
	Index          int
	ActionType     string
	TestTool       string
	DurationMs     int64
	FieldsCompared bool
	StepID         string
	Passed         bool
	Detail         validate.CompareResult
	// Error is non-empty when the step could not execute at all
	// (e.g. simulator unavailable, send failed, receive timeout).
	Error string
}

// TestCase represents a test case with its steps.
type TestCase struct {
	CaseID    string
	CaseTitle string
	Steps     []TestStep
	// Deprecated: executors no longer populate this field. Use CaseExecutor.BuildReport.
	ValidateResults []StepValidateResult
}

// AddValidateResult collect validate result for test case
//
// Deprecated: Read results from CaseExecutor.BuildReport.
func (t *TestCase) AddValidateResult(index int, stepID string, result validate.CompareResult) {
	t.ValidateResults = append(t.ValidateResults, StepValidateResult{
		Index:          index,
		StepID:         stepID,
		Passed:         result.Equal,
		FieldsCompared: true,
		Detail:         result,
	})
}

// AddStepError records a step that could not execute as a failed result so
// infrastructure problems surface in the report instead of being skipped.
//
// Deprecated: Read results from CaseExecutor.BuildReport.
func (t *TestCase) AddStepError(index int, stepID string, err error) {
	t.ValidateResults = append(t.ValidateResults, StepValidateResult{
		Index:  index,
		StepID: stepID,
		Passed: false,
		Error:  err.Error(),
	})
}

// CaseParser is an interface for parsing test cases from different formats.
type CaseParser interface {
	Parse() ([]*TestCase, error)
}
