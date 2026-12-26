package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOfflinePreflight(t *testing.T) {
	listener, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	defer listener.Close()
	dir := t.TempDir()
	cfg, cases, report := filepath.Join(dir, "cfg.toml"), filepath.Join(dir, "cases.json"), filepath.Join(dir, "report.json")
	require.NoError(t, os.WriteFile(cfg, []byte(fmt.Sprintf(`[[simulators]]
name="client"
type="oms"
protocol="binary-risk"
server_address=%q
auto_start=true
`, listener.Addr().String())), 0600))
	require.NoError(t, os.WriteFile(report, []byte("previous run"), 0600))
	args := []string{"gt-auto", "--config", cfg, "--casePath", cases, "--report", report}
	for _, tt := range []struct {
		name  string
		check bool
		msg   string
	}{
		{"check valid", true, "100101"}, {"check invalid", true, "-1"}, {"run invalid", false, "-1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			input := fmt.Sprintf(`{"cases":[{"caseId":"order","steps":[
 {"stepId":"first","actionType":"Send","testTool":"client","msgType":100101},
 {"stepId":"last","actionType":"Receive","testTool":"client","msgType":%s}]}]}`, tt.msg)
			require.NoError(t, os.WriteFile(cases, []byte(input), 0600))
			argv := args
			if tt.check {
				argv = append(argv, "--check")
			}
			err := newApp().Run(argv)
			if tt.msg == "-1" {
				require.ErrorContains(t, err, `case 1 ("order"), step 2 ("last")`)
				require.ErrorContains(t, err, "invalid MsgType")
			} else {
				require.NoError(t, err)
			}
			saved, err := os.ReadFile(report)
			require.NoError(t, err)
			require.Equal(t, "previous run", string(saved))
			require.NoError(t, listener.SetDeadline(time.Now().Add(20*time.Millisecond)))
			conn, err := listener.Accept()
			if conn != nil {
				_ = conn.Close()
			}
			require.ErrorIs(t, err, os.ErrDeadlineExceeded)
		})
	}
}

func TestCheckExampleSuites(t *testing.T) {
	for _, pair := range [][2]string{{"risk", "csv"}, {"risk", "json"}, {"risk", "xlsx"}, {"sse", "csv"}, {"szse", "csv"}} {
		t.Run(pair[0]+"-"+pair[1], func(t *testing.T) {
			require.NoError(t, newApp().Run([]string{"gt-auto", "--check", "--config", "../../pkg/config/testdata/gw-auto-" + pair[0] + ".toml", "--casePath", "../../pkg/testcase/testdata/" + pair[0] + "_test_case." + pair[1], "--report", filepath.Join(t.TempDir(), "unused.json")}))
		})
	}
}

func TestPreflightRejectsUnknownMessageFields(t *testing.T) {
	dir := t.TempDir()
	cfg := "../../pkg/config/testdata/gw-auto-risk.toml"
	cases := map[string]string{
		"inline.json": `{"cases":[{"caseId":"order","steps":[{"stepId":"s1","actionType":"Receive","testTool":"risk_bin_oms_1","msgType":100101,"testData":{"Prcie":"42"}}]}]}`,
		"sheet.csv":   "case_id,case_title,step_id,sleep_ms,step_desc,action_type,verify_required,test_tool,msg_type,test_data\norder,,s1,,,Send,N,risk_bin_oms_1,100101,order_data\n",
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "order_data.csv"), []byte("StepId,Prcie\ns1,42\n"), 0600))
	for name, content := range cases {
		path := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(path, []byte(content), 0600))
		err := newApp().Run([]string{"gt-auto", "--config", cfg, "--casePath", path, "--check"})
		require.ErrorContains(t, err, `case 1 ("order"), step 1 ("s1")`)
		require.ErrorContains(t, err, "Prcie")
	}
}
