package executor

import (
	"fmt"
	"time"

	log "github.com/sirupsen/logrus"
	"github.com/xinchentechnote/fin-proto-runtime-bin-go/codec"
	"github.com/xinchentechnote/gt-auto/pkg/config"
	"github.com/xinchentechnote/gt-auto/pkg/tcp"
)

const (
	// readyPollInterval is how often startAndWait checks simulator readiness.
	readyPollInterval = 10 * time.Millisecond
	// readyTimeout bounds how long startAndWait waits for a simulator to start.
	readyTimeout = 5 * time.Second
)

type simulator = tcp.Simulator[codec.BinaryCodec]
type simulatorFactory func(config.SimulatorConfig) (simulator, error)

// simulatorManager owns all simulator instances and startup failures for one
// serial run. Failed starts are retried only on the next run.
type simulatorManager struct {
	config      config.GwAutoConfig
	create      simulatorFactory
	active      map[string]simulator
	startErrors map[string]error
}

func newSimulatorManager(cfg config.GwAutoConfig, create simulatorFactory) *simulatorManager {
	if create == nil {
		create = tcp.CreateSimulator[codec.BinaryCodec]
	}
	return &simulatorManager{
		config:      cfg,
		create:      create,
		active:      make(map[string]simulator),
		startErrors: make(map[string]error),
	}
}

func (m *simulatorManager) startAuto() {
	for _, cfg := range m.config.Simulators {
		if cfg.AutoStart {
			if _, err := m.get(cfg.Name); err != nil {
				log.Error(err)
			}
		}
	}
}

func (m *simulatorManager) close() {
	for name, sim := range m.active {
		if err := sim.Close(); err != nil {
			log.Errorf("close simulator %s: %v", name, err)
		}
		delete(m.active, name)
	}
	clear(m.startErrors)
}

// Start blocks in the TGW accept loop but returns after dialing for OMS.
// Observe startup errors directly while waiting for readiness.
func startAndWait(sim simulator, timeout time.Duration) error {
	started := make(chan error, 1)
	go func() { started <- sim.Start() }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	ticker := time.NewTicker(readyPollInterval)
	defer ticker.Stop()
	for {
		select {
		case err := <-started:
			if err != nil {
				return err
			}
			started = nil
		case <-ticker.C:
		case <-timer.C:
			return fmt.Errorf("not ready within %s", timeout)
		}
		if sim.Ready() {
			return nil
		}
	}
}

// get returns the simulator for the test tool, lazily
// creating and starting it on first use.
func (m *simulatorManager) get(testTool string) (simulator, error) {
	if simulator, ok := m.active[testTool]; ok {
		return simulator, nil
	}
	if err := m.startErrors[testTool]; err != nil {
		return nil, err
	}
	conf, ok := m.config.SimulatorMap[testTool]
	if !ok {
		return nil, fmt.Errorf("test tool %q not found in config simulators", testTool)
	}
	simulator, err := m.create(conf)
	if err == nil {
		err = startAndWait(simulator, readyTimeout)
		if err != nil {
			_ = simulator.Close()
		}
	}
	if err != nil {
		err = fmt.Errorf("simulator %q: %w", testTool, err)
		m.startErrors[testTool] = err
		return nil, err
	}
	m.active[testTool] = simulator
	return simulator, nil
}
