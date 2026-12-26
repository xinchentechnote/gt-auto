package tcp

import (
	"errors"
	"io"
	"math"
	"net"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	fin "github.com/xinchentechnote/fin-proto-runtime-bin-go/codec"
	"github.com/xinchentechnote/gt-auto/pkg/codec"
	"github.com/xinchentechnote/gt-auto/pkg/config"
)

func TestWriteTimeoutConfig(t *testing.T) {
	for _, ms := range []int64{-1, math.MaxInt64} {
		_, err := CreateSimulator[fin.BinaryCodec](config.SimulatorConfig{Type: "oms", Protocol: codec.BinaryRisk, WriteTimeoutMs: ms})
		require.ErrorContains(t, err, "write_timeout_ms")
	}
}

func TestBlockedFrameWrite(t *testing.T) {
	for _, role := range []string{"oms", "tgw"} {
		for _, mode := range []string{"timeout", "close"} {
			t.Run(role+"/"+mode, func(t *testing.T) {
				conn, peer := net.Pipe()
				defer peer.Close()
				defer conn.Close()
				require.NoError(t, peer.SetDeadline(time.Now().Add(2*time.Second)))
				var ms int64
				if mode == "timeout" {
					ms = 100
				}
				sim, err := CreateSimulator[fin.BinaryCodec](config.SimulatorConfig{Type: role, Protocol: codec.BinaryRisk, WriteTimeoutMs: ms})
				require.NoError(t, err)
				var send func([]byte) error
				switch s := sim.(type) {
				case *OmsSimulator[fin.BinaryCodec]:
					s.conn = conn
					send = s.sendByte
				case *TgwSimulator[fin.BinaryCodec]:
					s.attach(conn)
					send = s.sendByte
				}
				done := make(chan error, 1)
				go func() { done <- send([]byte("frame")) }()
				// Reading only the first byte ensures the writer is in flight.
				_, err = io.ReadFull(peer, make([]byte, 1))
				require.NoError(t, err)
				if mode == "close" {
					closed := make(chan error, 1)
					go func() { closed <- sim.Close() }()
					select {
					case err := <-closed:
						require.NoError(t, err)
					case <-time.After(time.Second):
						t.Fatal("Close blocked behind Write")
					}
				}
				select {
				case err := <-done:
					if mode == "timeout" {
						require.ErrorIs(t, err, os.ErrDeadlineExceeded)
					} else {
						require.Error(t, err)
						require.False(t, errors.Is(err, os.ErrDeadlineExceeded))
					}
				case <-time.After(time.Second):
					t.Fatal("Write did not return")
				}
				_, err = peer.Read(make([]byte, 1))
				require.ErrorIs(t, err, io.EOF)
			})
		}
	}
}

func TestAutoReplyTimeoutClosesOrigin(t *testing.T) {
	c, f := newTestSimulatorCodec()
	origin, peer := net.Pipe()
	defer origin.Close()
	defer peer.Close()
	latest, other := net.Pipe()
	defer latest.Close()
	defer other.Close()
	sim := &TgwSimulator[fin.BinaryCodec]{
		Codec: c, Framer: f,
		writeTimeout: 50 * time.Millisecond,
		AutoReply:    map[uint32][]byte{999998: []byte("reply")},
	}
	frame, err := c.Encode(999998, &dummyFrame{})
	require.NoError(t, err)
	require.NoError(t, peer.SetDeadline(time.Now().Add(2*time.Second)))
	done := make(chan struct{})
	sim.attach(latest)
	session := newTgwSession(sim.writeTimeout)
	session.conn = origin
	go func() { sim.handleClient(session); close(done) }()
	_, err = peer.Write(frame)
	require.NoError(t, err)
	prefix := make([]byte, 1)
	_, err = io.ReadFull(peer, prefix)
	require.NoError(t, err)
	require.Equal(t, "r", string(prefix))
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("auto-reply did not time out")
	}
	require.Empty(t, session.queue)
	require.NoError(t, latest.SetWriteDeadline(time.Now().Add(time.Second)))
}
