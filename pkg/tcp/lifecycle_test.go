package tcp

import (
	"io"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	fin "github.com/xinchentechnote/fin-proto-runtime-bin-go/codec"
)

func TestCloseUnblocksFullQueue(t *testing.T) {
	for _, role := range []string{"oms", "tgw"} {
		t.Run(role, func(t *testing.T) {
			c, f := newTestSimulatorCodec()
			conn, peer := net.Pipe()
			defer peer.Close()
			defer conn.Close()
			queue := make(chan receivedMessage, 1)
			queue <- receivedMessage{}
			defer func() { <-queue }()
			oms := &OmsSimulator[fin.BinaryCodec]{conn: conn, Codec: c, Framer: f, queue: queue}
			tgw := &TgwSimulator[fin.BinaryCodec]{Codec: c, Framer: f}
			var session *tgwSession
			if role == "tgw" {
				session = tgw.attach(conn)
				session.queue = queue
			}
			done := make(chan struct{})
			go func() {
				defer close(done)
				if role == "oms" {
					oms.receiveLoop(conn)
				} else {
					tgw.handleClient(session)
				}
			}()
			frame, err := c.Encode(999998, &dummyFrame{})
			require.NoError(t, err)
			require.NoError(t, peer.SetDeadline(time.Now().Add(time.Second)))
			_, err = peer.Write(frame)
			require.NoError(t, err)
			var sim Simulator[fin.BinaryCodec] = oms
			if role == "tgw" {
				sim = tgw
			}
			require.NoError(t, sim.Close())
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("reader blocked on full queue after Close")
			}
			require.False(t, sim.Ready())
			require.NoError(t, sim.Close())
		})
	}
}

func TestTgwShutdownClosesAllClients(t *testing.T) {
	c, f := newTestSimulatorCodec()
	sim := &TgwSimulator[fin.BinaryCodec]{ListenAddress: "127.0.0.1:0", Codec: c, Framer: f}
	done := make(chan error, 1)
	go func() { done <- sim.Start() }()
	defer sim.Close()
	waitForReady(t, sim)
	addr := sim.listener.Addr().String()
	var peers []net.Conn
	for range 2 {
		peer, err := net.DialTimeout("tcp", addr, time.Second)
		require.NoError(t, err)
		defer peer.Close()
		peers = append(peers, peer)
	}
	require.Eventually(t, func() bool {
		sim.connMu.Lock()
		defer sim.connMu.Unlock()
		return sim.session != nil && sim.session.conn.RemoteAddr().String() == peers[1].LocalAddr().String()
	}, time.Second, time.Millisecond)
	require.NoError(t, sim.Close())
	require.False(t, sim.Ready())
	for _, peer := range peers {
		require.NoError(t, peer.SetReadDeadline(time.Now().Add(time.Second)))
		_, err := peer.Read(make([]byte, 1))
		require.ErrorIs(t, err, io.EOF)
	}
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("accept still running")
	}
}

func TestCloseCancelsReceive(t *testing.T) {
	for _, sim := range []Simulator[fin.BinaryCodec]{&OmsSimulator[fin.BinaryCodec]{}, &TgwSimulator[fin.BinaryCodec]{}} {
		done := make(chan error, 1)
		go func() { _, _, err := sim.Receive(time.Minute); done <- err }()
		require.NoError(t, sim.Close())
		select {
		case err := <-done:
			require.ErrorIs(t, err, net.ErrClosed)
		case <-time.After(time.Second):
			t.Fatal("Receive still blocked")
		}
	}
}
