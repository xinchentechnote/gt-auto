package config_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	log "github.com/sirupsen/logrus"

	"github.com/stretchr/testify/assert"
	"github.com/xinchentechnote/gt-auto/pkg/config"
)

func TestParseConfig(t *testing.T) {
	config, err := config.ParseConfig("testdata/gw-auto-szse.toml")
	if err != nil {
		t.Fatalf("failed to parse config: %v", err)
	}
	assert.NotNil(t, config)
	assert.Len(t, config.Simulators, 2)
	assert.Equal(t, 3000, config.ReceiveTimeoutMs)
	assert.Equal(t, int64(1200), config.Simulators[0].WriteTimeoutMs)
	assert.Zero(t, config.Simulators[1].WriteTimeoutMs)
	// Check the first simulator
	assert.Equal(t, "szse_bin_oms_1", config.Simulators[1].Name)
	assert.Equal(t, "oms", config.Simulators[1].Type)
	assert.Equal(t, "tcp", config.Simulators[1].Communication)
	assert.Equal(t, "binary-szse", config.Simulators[1].Protocol)
	assert.Equal(t, "localhost:9003", config.Simulators[1].ServerAddress)
	assert.Equal(t, "", config.Simulators[1].ListenAddress)
	assert.False(t, config.Simulators[1].AutoStart)
	// Check the second simulator
	assert.Equal(t, "szse_bin_tgw_1", config.Simulators[0].Name)
	assert.Equal(t, "tgw", config.Simulators[0].Type)
	assert.Equal(t, "tcp", config.Simulators[0].Communication)
	assert.Equal(t, "binary-szse", config.Simulators[0].Protocol)
	assert.Equal(t, "", config.Simulators[0].ServerAddress)
	assert.Equal(t, ":9003", config.Simulators[0].ListenAddress)
	assert.True(t, config.Simulators[0].AutoStart)

	config.InitConfigMap()
	assert.Equal(t, len(config.SimulatorMap), 2)
}

// TestParseConfigMissingFile verifies a missing config file returns an error
// instead of exiting the process (ParseConfig used to log.Fatalf).
func TestParseConfigMissingFile(t *testing.T) {
	_, err := config.ParseConfig("testdata/no_such_config.toml")
	assert.ErrorContains(t, err, "failed to open config file")

	_, err = config.ParseConfig("testdata/gw-auto-szse.toml")
	assert.NoError(t, err)
}

// TestParseFcounterConfig —— fcounter 全链路配置（工具自测样例）：
// 覆盖 fbsdk 模拟器类型/协议与 client_id/token 会话字段解析。
func TestParseFcounterConfig(t *testing.T) {
	config, err := config.ParseConfig("testdata/gw-auto-fcounter.toml")
	if err != nil {
		t.Fatalf("failed to parse config: %v", err)
	}
	assert.NotNil(t, config)
	assert.Len(t, config.Simulators, 2)

	// 声明序：tgw（SSE 交易所侧，自启动）在前
	assert.Equal(t, "fcounter_sse_tgw", config.Simulators[0].Name)
	assert.Equal(t, "tgw", config.Simulators[0].Type)
	assert.Equal(t, "binary-sse", config.Simulators[0].Protocol)
	assert.Equal(t, "127.0.0.1:19301", config.Simulators[0].ListenAddress)
	assert.True(t, config.Simulators[0].AutoStart)

	// fbsdk 客户端侧：惰性启动，携带会话字段
	fbsdk := config.Simulators[1]
	assert.Equal(t, "fcounter_fbsdk_oms", fbsdk.Name)
	assert.Equal(t, "fbsdk", fbsdk.Type)
	assert.Equal(t, "fbsdk", fbsdk.Protocol)
	assert.Equal(t, "127.0.0.1:19401", fbsdk.ServerAddress)
	assert.Equal(t, "gt-auto", fbsdk.ClientID)
	assert.Equal(t, "", fbsdk.Token)
	assert.False(t, fbsdk.AutoStart)

	config.InitConfigMap()
	assert.Equal(t, len(config.SimulatorMap), 2)
}

func TestParseConfigDoesNotLogToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	const token = "test-only-token"
	if err := os.WriteFile(path, []byte("[[simulators]]\ntoken = \""+token+"\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	defer log.SetOutput(log.StandardLogger().Out)
	log.SetOutput(&logs)
	cfg, err := config.ParseConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, token, cfg.Simulators[0].Token)
	assert.NotContains(t, logs.String(), token)
}
