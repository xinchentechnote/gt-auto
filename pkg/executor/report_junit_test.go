package executor

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/gt-auto/pkg/testcase"
	"github.com/xinchentechnote/gt-auto/pkg/validate"
)

// Decode with a consumer-side model so mistakes in the writer's XML tags
// cannot also change what the tests look for.
type parsedJUnit struct {
	XMLName  xml.Name `xml:"testsuites"`
	Tests    int      `xml:"tests,attr"`
	Failures int      `xml:"failures,attr"`
	Errors   int      `xml:"errors,attr"`
	Time     string   `xml:"time,attr"`
	Suites   []struct {
		Name     string `xml:"name,attr"`
		Tests    int    `xml:"tests,attr"`
		Failures int    `xml:"failures,attr"`
		Errors   int    `xml:"errors,attr"`
		Time     string `xml:"time,attr"`
		Steps    []struct {
			Name    string  `xml:"name,attr"`
			Class   string  `xml:"classname,attr"`
			Time    string  `xml:"time,attr"`
			Failure *string `xml:"failure"`
			Error   *string `xml:"error"`
		} `xml:"testcase"`
	} `xml:"testsuite"`
}

func TestJUnitReport(t *testing.T) {
	e := CaseExecutor{results: []caseResult{
		{CaseID: "order<&", Steps: []testcase.StepValidateResult{
			{StepID: "send", Passed: true, DurationMs: 12},
			{StepID: "校验", DurationMs: 1001, FieldsCompared: true, Detail: validate.CompareResult{Diffs: []validate.Diff{
				{Path: "OrderID", Expect: uint64(9007199254740993), Actual: uint64(9007199254740992)},
				{Path: "Note", Expect: "<a>&", Actual: "b"},
			}}},
		}},
		{CaseID: "cancel", Steps: []testcase.StepValidateResult{{StepID: "send", Error: "timeout <&", DurationMs: 100}}},
	}}
	report := e.BuildReport()
	report.DurationMs = 1200
	dir := t.TempDir()
	for _, ext := range []string{"json", "html"} {
		other := filepath.Join(dir, "results."+ext)
		require.NoError(t, WriteReport(report, other))
		raw, err := os.ReadFile(other)
		require.NoError(t, err)
		require.Contains(t, string(raw), "9007199254740993")
		require.Contains(t, string(raw), "9007199254740992")
	}
	path := filepath.Join(dir, "nested", "results.XML")
	require.NoError(t, WriteReport(report, path))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var doc parsedJUnit
	require.NoError(t, xml.Unmarshal(data, &doc))
	require.Equal(t, 3, doc.Tests)
	require.Equal(t, 1, doc.Failures)
	require.Equal(t, 1, doc.Errors)
	require.Equal(t, "1.200", doc.Time)
	require.Len(t, doc.Suites, 2)
	s := doc.Suites[0]
	require.Equal(t, "order<&", s.Name)
	require.Equal(t, 2, s.Tests)
	require.Equal(t, 1, s.Failures)
	require.Zero(t, s.Errors)
	require.Equal(t, "1.013", s.Time)
	require.Len(t, s.Steps, 2)
	require.Equal(t, "0.012", s.Steps[0].Time)
	require.Nil(t, s.Steps[0].Failure)
	require.Nil(t, s.Steps[0].Error)
	require.Equal(t, "校验", s.Steps[1].Name)
	require.Equal(t, s.Name, s.Steps[1].Class)
	require.NotNil(t, s.Steps[1].Failure)
	for _, want := range []string{"OrderID", "9007199254740993", "9007199254740992", "Note", "<a>&"} {
		require.Contains(t, *s.Steps[1].Failure, want)
	}
	require.Equal(t, 1, doc.Suites[1].Errors)
	require.NotNil(t, doc.Suites[1].Steps[0].Error)
	require.Contains(t, *doc.Suites[1].Steps[0].Error, "timeout <&")
}
