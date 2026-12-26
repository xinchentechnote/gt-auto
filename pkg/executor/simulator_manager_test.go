package executor

import (
	"errors"
	"net"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/gt-auto/pkg/config"
	"github.com/xinchentechnote/gt-auto/pkg/testcase"
)

type lifecycleProbe struct {
	stubSimulator
	startErr error
	starts   atomic.Int32
	closes   int
	sends    int
}

func (p *lifecycleProbe) Start() error {
	p.starts.Add(1)
	return p.startErr
}
func (p *lifecycleProbe) Ready() bool                       { return p.startErr == nil && p.starts.Load() > 0 }
func (p *lifecycleProbe) Close() error                      { p.closes++; return nil }
func (p *lifecycleProbe) SendFromJSON(map[string]any) error { p.sends++; return nil }

func TestManagerOwnsInstancesForOneRun(t *testing.T) {
	for _, auto := range []bool{true, false} {
		name := "lazy"
		if auto {
			name = "auto"
		}
		t.Run(name, func(t *testing.T) {
			cfg := config.GwAutoConfig{Simulators: []config.SimulatorConfig{
				{Name: "client", AutoStart: auto},
				{Name: "unused"},
			}}
			step := testcase.TestStep{TestTool: "client", ActionType: "Send", MsgType: "100101"}
			e := NewCaseExecutor(cfg, []*testcase.TestCase{{Steps: []testcase.TestStep{step}}, {Steps: []testcase.TestStep{step}}})
			var instances []*lifecycleProbe
			e.createSimulator = func(s config.SimulatorConfig) (simulator, error) {
				require.Equal(t, "client", s.Name)
				p := &lifecycleProbe{}
				if len(instances) == 0 {
					p.startErr = errors.New("dial failed")
				}
				instances = append(instances, p)
				return p, nil
			}
			require.Equal(t, 2, e.Execute().FailedSteps)
			require.Len(t, instances, 1)
			for _, c := range e.BuildReport().Cases {
				require.Contains(t, c.Steps[0].Error, "dial failed")
			}
			require.Equal(t, 0, instances[0].sends)
			require.Equal(t, 1, instances[0].closes)
			require.Equal(t, 2, e.Execute().PassedSteps)
			require.Len(t, instances, 2)
			require.Equal(t, 2, instances[1].sends)
			for _, p := range instances {
				require.Equal(t, int32(1), p.starts.Load())
				require.Equal(t, 1, p.closes)
			}
		})
	}
}

// TestInitSimulatorStartsAllSimulators verifies all auto-start simulators are
// created and started. Run with -race: the start goroutines used to write the
// loop's err variable, racing with the next CreateSimulator call.
func TestInitSimulatorStartsAllSimulators(t *testing.T) {
	conf := config.GwAutoConfig{
		Simulators: []config.SimulatorConfig{
			{Name: "tgw1", Type: "tgw", Protocol: "binary-risk", ListenAddress: "127.0.0.1:0", AutoStart: true},
			{Name: "tgw2", Type: "tgw", Protocol: "binary-risk", ListenAddress: "127.0.0.1:0", AutoStart: true},
		},
	}
	conf.InitConfigMap()
	e := newSimulatorManager(conf, nil)
	defer e.close()
	e.startAuto()
	if len(e.active) != 2 {
		t.Fatalf("expected 2 simulators, got %d", len(e.active))
	}
	for name, sim := range e.active {
		if !sim.Ready() {
			t.Fatalf("simulator %s should be ready after init", name)
		}
	}
}

// TestInitSimulatorHonorsAutoStart verifies only auto_start simulators are
// started up front; the rest start lazily on first use.
func TestInitSimulatorHonorsAutoStart(t *testing.T) {
	// A real listener so the lazily started OMS simulator can dial successfully.
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to bind dummy listener: %v", err)
	}
	defer func() { _ = lis.Close() }()

	conf := config.GwAutoConfig{
		Simulators: []config.SimulatorConfig{
			{Name: "tgw_auto", Type: "tgw", Protocol: "binary-risk", ListenAddress: "127.0.0.1:0", AutoStart: true},
			{Name: "oms_lazy", Type: "oms", Protocol: "binary-risk", ServerAddress: lis.Addr().String(), AutoStart: false},
		},
	}
	conf.InitConfigMap()
	e := newSimulatorManager(conf, nil)
	defer e.close()
	e.startAuto()

	if _, ok := e.active["tgw_auto"]; !ok {
		t.Fatal("auto_start simulator should be started during init")
	}
	if _, ok := e.active["oms_lazy"]; ok {
		t.Fatal("non-auto simulator should not be started during init")
	}

	sim, err := e.get("oms_lazy")
	if err != nil {
		t.Fatalf("lazy start failed: %v", err)
	}
	if sim == nil {
		t.Fatal("lazy start returned nil simulator")
	}
}
