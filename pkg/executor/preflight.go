package executor

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/xinchentechnote/gt-auto/pkg/codec"
	"github.com/xinchentechnote/gt-auto/pkg/config"
	"github.com/xinchentechnote/gt-auto/pkg/testcase"
)

const maxMilliseconds = (1<<63 - 1) / int64(time.Millisecond)

// Preflight checks the original simulator list before indexing can hide
// duplicate names. It never opens sockets or starts a simulator.
func Preflight(cfg config.GwAutoConfig, cases []*testcase.TestCase) error {
	var problems []error
	if cfg.ReceiveTimeoutMs < 0 || int64(cfg.ReceiveTimeoutMs) > maxMilliseconds {
		problems = append(problems, fmt.Errorf("invalid receive_timeout_ms: %d", cfg.ReceiveTimeoutMs))
	}
	tools := make(map[string]codec.MessageCodec)
	for i, s := range cfg.Simulators {
		if strings.TrimSpace(s.Name) == "" {
			problems = append(problems, fmt.Errorf("simulator %d: missing name", i+1))
			continue
		}
		if _, exists := tools[s.Name]; exists {
			problems = append(problems, fmt.Errorf("duplicate simulator name %q", s.Name))
			continue
		}
		c, err := checkSimulator(s)
		if err != nil {
			problems = append(problems, fmt.Errorf("simulator %q: %w", s.Name, err))
		}
		tools[s.Name] = c
	}
	if len(cases) == 0 {
		problems = append(problems, errors.New("no test cases"))
	}
	for i, tc := range cases {
		if tc == nil || len(tc.Steps) == 0 {
			problems = append(problems, fmt.Errorf("case %d has no steps", i+1))
			continue
		}
		for j := range tc.Steps {
			step := &tc.Steps[j]
			if err := checkStep(step, tools); err != nil {
				problems = append(problems, fmt.Errorf("case %d (%q), step %d (%q): %w", i+1, tc.CaseID, j+1, step.StepID, err))
			}
		}
	}
	return errors.Join(problems...)
}

func checkSimulator(s config.SimulatorConfig) (codec.MessageCodec, error) {
	if s.WriteTimeoutMs < 0 || s.WriteTimeoutMs > maxMilliseconds {
		return nil, fmt.Errorf("invalid write_timeout_ms: %d", s.WriteTimeoutMs)
	}
	if s.Communication != "" && s.Communication != "tcp" {
		return nil, fmt.Errorf("unsupported communication %q", s.Communication)
	}
	addr, key := s.ServerAddress, "server_address"
	switch s.Type {
	case "tgw":
		addr, key = s.ListenAddress, "listen_address"
	case "oms", "fbsdk":
	default:
		return nil, fmt.Errorf("unknown simulator type %q", s.Type)
	}
	if (s.Type == "fbsdk") != (s.Protocol == codec.Fbsdk) {
		return nil, errors.New("fbsdk requires matching type and protocol")
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil || (s.Type != "tgw" && strings.TrimSpace(host) == "") {
		return nil, fmt.Errorf("invalid %s: expected host:port", key)
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || (s.Type != "tgw" && n == 0) {
		return nil, fmt.Errorf("invalid %s port %q", key, port)
	}
	return codec.GetDefaultMessageCodecFactory().GetCodec(s.Protocol)
}

func checkStep(step *testcase.TestStep, tools map[string]codec.MessageCodec) error {
	if step.SkipReason != "" {
		return errors.New(step.SkipReason)
	}
	if step.ActionType != "Send" && step.ActionType != "Receive" {
		return fmt.Errorf("unknown action type %q", step.ActionType)
	}
	if raw := strings.TrimSpace(step.SleepMs); raw != "" {
		ms, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || ms < 0 || ms > maxMilliseconds {
			return fmt.Errorf("invalid sleep_ms %q", raw)
		}
	}
	c, ok := tools[step.TestTool]
	if !ok {
		return fmt.Errorf("unknown test tool %q", step.TestTool)
	}
	if c == nil {
		return nil // Invalid simulator already reported above.
	}
	if step.MatchBy != "" && step.ActionType != "Receive" {
		return fmt.Errorf("matchBy is only valid for Receive")
	}
	data := stepMessage(step)
	if step.ActionType == "Send" {
		if validator, ok := c.(interface{ ValidateSend(map[string]any) error }); ok {
			return validator.ValidateSend(data)
		}
	}
	expected, err := c.JSONToStruct(data)
	if err == nil && step.MatchBy != "" {
		_, err = codec.FieldMatch(expected, step.TestDatas, step.MatchBy)
	}
	return err
}
