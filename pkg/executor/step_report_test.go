package executor

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	risk "github.com/xinchentechnote/fin-proto-risk-bin-go/messages"
	"github.com/xinchentechnote/gt-auto/pkg/config"
	"github.com/xinchentechnote/gt-auto/pkg/testcase"
)

type failedSender struct{ stubSimulator }

func (*failedSender) SendFromJSON(map[string]any) error { return errors.New("connection lost") }

func TestStepReportAcrossFormats(t *testing.T) {
	tc := &testcase.TestCase{CaseID: "mixed", Steps: []testcase.TestStep{
		{StepID: "sent", ActionType: "Send", TestTool: "ok", MsgType: "200102", TestDatas: map[string]any{}},
		{StepID: "type-only", ActionType: "Receive", TestTool: "ok", MsgType: "200102", TestDatas: map[string]any{}},
		{StepID: "verified", ActionType: "Receive", VerifyRequired: true, TestTool: "ok", MsgType: "200102", TestDatas: map[string]any{}},
		{StepID: "failed-send", ActionType: "Send", TestTool: "offline", MsgType: "200102", TestDatas: map[string]any{}},
		{StepID: "wrong-type", ActionType: "Receive", TestTool: "ok", MsgType: "100101", TestDatas: map[string]any{}},
		{StepID: "field-diff", ActionType: "Receive", VerifyRequired: true, TestTool: "ok", MsgType: "200102", TestDatas: map[string]any{"ClOrdID": "expected"}},
	}}
	e := NewCaseExecutor(config.GwAutoConfig{}, []*testcase.TestCase{tc})
	useSimulators(e, map[string]simulator{"ok": &stubSimulator{msgType: 200102, body: &risk.OrderConfirm{}}, "offline": &failedSender{}})
	summary := e.Execute()
	require.Equal(t, len(tc.Steps), summary.TotalSteps)
	require.Equal(t, 2, summary.FieldChecks)
	require.Equal(t, 3, summary.PassedSteps)
	require.Equal(t, 3, summary.FailedSteps)
	report := e.BuildReport()
	dir := t.TempDir()
	for _, ext := range []string{"json", "html", "xml"} {
		path := filepath.Join(dir, "report."+ext)
		require.NoError(t, WriteReport(report, path))
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		if ext == "json" {
			var saved Report
			require.NoError(t, json.Unmarshal(data, &saved))
			require.Equal(t, summary, saved.Summary)
			require.Len(t, saved.Cases, 1)
			require.False(t, saved.Cases[0].Passed)
			rows := saved.Cases[0].Steps
			require.Len(t, rows, len(tc.Steps))
			for i, row := range rows {
				require.Equal(t, i, row.Index)
				require.Equal(t, tc.Steps[i].ActionType, row.ActionType)
				require.Equal(t, tc.Steps[i].TestTool, row.TestTool)
				require.Equal(t, i == 2 || i == 5, row.FieldsCompared)
				require.NotContains(t, tc.Steps[i].TestDatas, "MsgType")
				require.Equal(t, tc.Steps[i].StepID, row.StepID)
				require.Equal(t, i < 3, row.Passed)
			}
			require.Contains(t, rows[3].Error, "connection lost")
			require.Contains(t, rows[4].Error, "received MsgType")
			require.NotEmpty(t, rows[5].Diffs)
		} else if ext == "xml" {
			var doc parsedJUnit
			require.NoError(t, xml.Unmarshal(data, &doc))
			require.Equal(t, summary.TotalSteps, doc.Tests)
			require.Equal(t, summary.FailedSteps, doc.Failures+doc.Errors)
			require.Equal(t, 1, doc.Failures)
			require.Equal(t, 2, doc.Errors)
			require.Len(t, doc.Suites, 1)
			require.Len(t, doc.Suites[0].Steps, len(tc.Steps))
			for i, row := range doc.Suites[0].Steps {
				require.Equal(t, tc.Steps[i].StepID, row.Name)
				require.Equal(t, i < 3, row.Error == nil && row.Failure == nil)
			}
		} else {
			html := string(data)
			require.Equal(t, 2, strings.Count(html, "<td>已执行</td>"))
			require.Equal(t, 2, strings.Count(html, "<td>Send</td>"))
			require.Equal(t, 4, strings.Count(html, "<td>Receive</td>"))
			require.Contains(t, html, `<div class="num">6</div><div class="label">步骤总数</div>`)
			for _, step := range tc.Steps {
				require.Equal(t, 1, strings.Count(html, "<td>"+step.StepID+"</td>"))
			}
			require.Equal(t, 3, strings.Count(html, `<tr class="step-failed">`))
			require.Contains(t, html, "connection lost")
			require.Contains(t, html, "expected")
		}
	}
}
