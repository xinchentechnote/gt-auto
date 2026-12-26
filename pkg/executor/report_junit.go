package executor

import (
	"encoding/xml"
	"fmt"
	"strings"
)

type junitCounts struct {
	Tests    int    `xml:"tests,attr"`
	Failures int    `xml:"failures,attr"`
	Errors   int    `xml:"errors,attr"`
	Skipped  int    `xml:"skipped,attr"`
	Time     string `xml:"time,attr"`
}

type junitReport struct {
	XMLName xml.Name `xml:"testsuites"`
	Name    string   `xml:"name,attr"`
	junitCounts
	Suites []junitSuite `xml:"testsuite"`
}

type junitSuite struct {
	Name string `xml:"name,attr"`
	junitCounts
	Steps []junitStep `xml:"testcase"`
}

type junitStep struct {
	Name    string        `xml:"name,attr"`
	Class   string        `xml:"classname,attr"`
	Time    string        `xml:"time,attr"`
	Failure *junitProblem `xml:"failure,omitempty"`
	Error   *junitProblem `xml:"error,omitempty"`
	Output  string        `xml:"system-out,omitempty"`
}

type junitProblem struct {
	Message string `xml:"message,attr"`
	Type    string `xml:"type,attr"`
	Detail  string `xml:",chardata"`
}

func junitSeconds(ms int64) string { return fmt.Sprintf("%d.%03d", ms/1000, ms%1000) }

// WriteJUnitReport maps cases to suites and steps to tests. The run time
// includes simulator startup and shutdown, while suite times sum their steps.
func WriteJUnitReport(report Report, path string) error {
	doc := junitReport{Name: "gt-auto"}
	doc.Time = junitSeconds(report.DurationMs)
	for i, c := range report.Cases {
		suite := junitSuite{Name: c.CaseID}
		if suite.Name == "" {
			suite.Name = fmt.Sprintf("case-%d", i+1)
		}
		var elapsed int64
		for j, s := range c.Steps {
			test := junitStep{Name: s.StepID, Class: suite.Name, Time: junitSeconds(s.DurationMs)}
			if test.Name == "" {
				test.Name = fmt.Sprintf("step-%d", j+1)
			}
			test.Output = fmt.Sprintf("action=%s simulator=%s fieldsCompared=%t", s.ActionType, s.TestTool, s.FieldsCompared)
			elapsed += s.DurationMs
			if s.Error != "" {
				suite.Errors++
				test.Error = &junitProblem{Type: "ExecutionError", Message: s.Error, Detail: s.Error}
			} else if !s.Passed {
				suite.Failures++
				var detail strings.Builder
				for _, d := range s.Diffs {
					fmt.Fprintf(&detail, "%s: expected %s, actual %s\n", d.Path, diffValueToString(d.Expect), diffValueToString(d.Actual))
				}
				test.Failure = &junitProblem{Type: "AssertionError", Message: "Field comparison failed", Detail: detail.String()}
			}
			suite.Steps = append(suite.Steps, test)
		}
		suite.Tests = len(suite.Steps)
		suite.Time = junitSeconds(elapsed)
		doc.Tests += suite.Tests
		doc.Failures += suite.Failures
		doc.Errors += suite.Errors
		doc.Suites = append(doc.Suites, suite)
	}
	data, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal JUnit report: %w", err)
	}
	return writeReportFile(path, append([]byte(xml.Header), data...))
}
