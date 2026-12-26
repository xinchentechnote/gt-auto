package executor

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	log "github.com/sirupsen/logrus"
	fin "github.com/xinchentechnote/fin-proto-runtime-bin-go/codec"
	"github.com/xinchentechnote/gt-auto/pkg/codec"
	"github.com/xinchentechnote/gt-auto/pkg/tcp"
	"github.com/xinchentechnote/gt-auto/pkg/testcase"
	"github.com/xinchentechnote/gt-auto/pkg/validate"
)

// defaultReceiveTimeout is used when the config does not set
// receive_timeout_ms.
const defaultReceiveTimeout = 5 * time.Second

// stepExecutor resolves simulators on demand without owning their lifecycle.
type stepExecutor struct {
	resolve        func(string) (simulator, error)
	receiveTimeout time.Duration
}

func newStepExecutor(resolve func(string) (simulator, error), timeoutMs int) stepExecutor {
	timeout := defaultReceiveTimeout
	if timeoutMs > 0 {
		timeout = time.Duration(timeoutMs) * time.Millisecond
	}
	return stepExecutor{resolve: resolve, receiveTimeout: timeout}
}

func (e stepExecutor) executeStep(index int, step *testcase.TestStep) testcase.StepValidateResult {
	log.Infof("Start to execute step: %d, %s\n", index, step.StepID)
	started := time.Now()
	comparison, err := e.runStep(step)
	result := testcase.StepValidateResult{
		Index:      index,
		StepID:     step.StepID,
		ActionType: step.ActionType,
		TestTool:   step.TestTool,
		DurationMs: time.Since(started).Milliseconds(),
		Passed:     err == nil,
	}
	if err != nil {
		result.Error = err.Error()
		log.Errorf("Step %d-%s failed: %v", index, step.StepID, err)
	} else if comparison != nil {
		result.FieldsCompared = true
		result.Detail = *comparison
		result.Passed = comparison.Equal
	}
	return result
}

func stepMessage(step *testcase.TestStep) map[string]any {
	data := make(map[string]any, len(step.TestDatas)+1)
	for k, v := range step.TestDatas {
		data[k] = v
	}
	data["MsgType"] = step.MsgType
	return data
}

// runStep returns a comparison only when field verification actually ran.
func (e stepExecutor) runStep(step *testcase.TestStep) (*validate.CompareResult, error) {
	if step.SkipReason != "" {
		return nil, fmt.Errorf("step skipped: %s", step.SkipReason)
	}
	simulator, err := e.resolve(step.TestTool)
	if err != nil {
		return nil, err
	}
	sleepBeforeStep(step)
	data := stepMessage(step)
	switch step.ActionType {
	case "Send":
		if err := simulator.SendFromJSON(data); err != nil {
			return nil, fmt.Errorf("send failed: %w", err)
		}
		return nil, nil
	case "Receive":
		expect, err := simulator.GetCodec().JSONToStruct(data)
		if err != nil {
			return nil, fmt.Errorf("build expected message: %w", err)
		}
		expectedMsgType, err := strconv.ParseUint(strings.TrimSpace(step.MsgType), 10, 32)
		if err != nil {
			return nil, fmt.Errorf("invalid MsgType %q in step", step.MsgType)
		}
		actual, actualMsgType, err := e.receive(simulator, step, expect, uint32(expectedMsgType))
		if err != nil {
			return nil, fmt.Errorf("receive failed: %w", err)
		}
		if actualMsgType != uint32(expectedMsgType) {
			return nil, fmt.Errorf("received MsgType %d, expected %d", actualMsgType, expectedMsgType)
		}
		if !step.VerifyRequired {
			return nil, nil
		}
		result := validate.CompareStruct(expect, actual)
		return &result, nil
	default:
		return nil, fmt.Errorf("unknown action type: %s", step.ActionType)
	}
}

// sleepBeforeStep honors the step's sleep_ms column, delaying execution of
// the step. Empty or invalid values mean no delay.
func sleepBeforeStep(step *testcase.TestStep) {
	ms, err := strconv.Atoi(strings.TrimSpace(step.SleepMs))
	if err != nil || ms <= 0 {
		return
	}
	time.Sleep(time.Duration(ms) * time.Millisecond)
}

// Keep FIFO available to existing simulator implementations.
type matchingReceiver interface {
	ReceiveMatching(time.Duration, tcp.MessageMatch) (fin.BinaryCodec, uint32, error)
}

func (e stepExecutor) receive(sim simulator, step *testcase.TestStep, expect fin.BinaryCodec, typ uint32) (fin.BinaryCodec, uint32, error) {
	if step.MatchBy == "" {
		return sim.Receive(e.receiveTimeout)
	}
	receiver, ok := sim.(matchingReceiver)
	if !ok {
		return nil, 0, fmt.Errorf("simulator %q does not support matchBy", step.TestTool)
	}
	matches, err := codec.FieldMatch(expect, step.TestDatas, step.MatchBy)
	if err != nil {
		return nil, 0, err
	}
	msg, id, err := receiver.ReceiveMatching(e.receiveTimeout, func(id uint32, body fin.BinaryCodec) bool { return id == typ && matches(body) })
	if err != nil {
		return nil, 0, fmt.Errorf("MsgType %d matchBy %q: %w", typ, step.MatchBy, err)
	}
	return msg, id, nil
}
