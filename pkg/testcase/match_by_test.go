package testcase

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

func TestMatchByTableFormats(t *testing.T) {
	dir := t.TempDir()
	csv := filepath.Join(dir, "suite.csv")
	require.NoError(t, os.WriteFile(csv, []byte("case_id,case_title,step_id,sleep_ms,step_desc,action_type,verify_required,test_tool,msg_type,test_data,match_by\nc,,s,0,,Receive,N,tool,200102,data,\"ClOrdID,ExecType\"\n"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "data.csv"), []byte("StepId,ClOrdID,ExecType\ns,A,1\n"), 0600))
	cases, err := LoadTestCases(csv)
	require.NoError(t, err)
	require.Equal(t, "ClOrdID,ExecType", cases[0].Steps[0].MatchBy)
	workbook, err := excelize.OpenFile("testdata/risk_test_case.xlsx")
	require.NoError(t, err)
	defer workbook.Close()
	sheet := workbook.GetSheetList()[0]
	require.NoError(t, workbook.SetCellStr(sheet, "K1", "match_by"))
	require.NoError(t, workbook.SetCellStr(sheet, "K3", "ClOrdID"))
	path := filepath.Join(dir, "suite.xlsx")
	require.NoError(t, workbook.SaveAs(path))
	cases, err = LoadTestCases(path)
	require.NoError(t, err)
	require.Empty(t, cases[0].Steps[0].MatchBy)
	require.Equal(t, "ClOrdID", cases[0].Steps[1].MatchBy)
}
