package testcase

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

func TestLoadTestCasesRejectsMissingWork(t *testing.T) {
	const header = "case_id,case_title,step_id,sleep_ms,step_desc,action_type,verify_required,test_tool,msg_type,test_data\n"
	for _, tt := range []struct{ name, content, want string }{
		{"empty.json", `{"cases":[]}`, "no test cases"},
		{"mixed.json", `{"cases":[{"steps":[{"actionType":"Send"}]},{"caseId":"empty","steps":[]}]}`, `case 2 ("empty")`},
		{"header.csv", header, "no test cases"},
		{"verify.csv", header + "c1,,s1,0,d,Receive,Yes,tool,1,data\n", "invalid verify_required"},
		{"orphan.csv", header + ",,s1,0,d,Send,N,tool,1,data\nc2,,s2,0,d,Send,N,tool,1,data\n", "before the first case_id"},
		{"bad.csv", "\"missing quote", "read case header"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tt.name)
			require.NoError(t, os.WriteFile(path, []byte(tt.content), 0600))
			_, err := LoadTestCases(path)
			require.ErrorContains(t, err, tt.want)
		})
	}
}

func TestLoadTestCasesEmptyWorkbook(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.xlsx")
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	require.NoError(t, f.SaveAs(path))
	_, err := LoadTestCases(path)
	require.ErrorContains(t, err, "is empty")
}
