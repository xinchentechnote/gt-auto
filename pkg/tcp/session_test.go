package tcp

import (
	"io"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	risk "github.com/xinchentechnote/fin-proto-risk-bin-go/messages"
	fin "github.com/xinchentechnote/fin-proto-runtime-bin-go/codec"
)

// A reply to the second frame proves the first frame has reached the queue.
// This avoids depending on sleeps or scheduler ordering across connections.
func TestTgwReconnectIsolatesQueuedFrames(t *testing.T) {
	c, f := newTestSimulatorCodec()
	sim := &TgwSimulator[fin.BinaryCodec]{ListenAddress: "127.0.0.1:0", Codec: c, Framer: f, AutoReply: map[uint32][]byte{999998: []byte("ack")}}
	go func() { _ = sim.Start() }()
	defer sim.Close()
	waitForReady(t, sim)
	addr := sim.listener.Addr().String()
	handshake, err := c.Encode(999998, &dummyFrame{})
	require.NoError(t, err)
	connect := func(id string) net.Conn {
		peer, err := net.DialTimeout("tcp", addr, time.Second)
		require.NoError(t, err)
		t.Cleanup(func() { _ = peer.Close() })
		require.NoError(t, peer.SetDeadline(time.Now().Add(2*time.Second)))
		order, err := c.Encode(200102, &risk.OrderConfirm{ClOrdId: id})
		require.NoError(t, err)
		_, err = peer.Write(append(order, handshake...))
		require.NoError(t, err)
		ack := make([]byte, 3)
		_, err = io.ReadFull(peer, ack)
		require.NoError(t, err)
		require.Equal(t, "ack", string(ack))
		return peer
	}
	first := connect("old")
	second := connect("new")
	msg, _, err := sim.Receive(time.Second)
	require.NoError(t, err)
	require.Equal(t, "new", msg.(*risk.OrderConfirm).ClOrdId)
	_, err = first.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.EOF)
	require.NoError(t, sim.sendByte([]byte("response")))
	response := make([]byte, 8)
	_, err = io.ReadFull(second, response)
	require.NoError(t, err)
	require.Equal(t, "response", string(response))
}

func TestTgwWaitingReceiveCannotCrossSessions(t *testing.T) {
	sim := &TgwSimulator[fin.BinaryCodec]{}
	defer sim.Close()
	result := make(chan error, 1)
	go func() { _, _, err := sim.Receive(2 * time.Second); result <- err }()
	// Observe the waiting receiver before the first client is accepted.
	require.Eventually(t, func() bool {
		sim.connMu.Lock()
		defer sim.connMu.Unlock()
		return sim.session != nil
	}, time.Second, time.Millisecond)
	first, oldPeer := net.Pipe()
	defer oldPeer.Close()
	old := sim.attach(first)
	require.False(t, old.retired.closed())
	second, newPeer := net.Pipe()
	defer newPeer.Close()
	current := sim.attach(second)
	current.queue <- receivedMessage{MsgType: 999998, Body: &dummyFrame{}}
	select {
	case err := <-result:
		require.ErrorIs(t, err, net.ErrClosed)
	case <-time.After(time.Second):
		t.Fatal("old Receive did not stop on replacement")
	}
	_, typ, err := sim.Receive(time.Second)
	require.NoError(t, err)
	require.Equal(t, uint32(999998), typ)
}

func TestTgwReconnectUnblocksFullQueue(t *testing.T) {
	c, f := newTestSimulatorCodec()
	sim := &TgwSimulator[fin.BinaryCodec]{Codec: c, Framer: f}
	defer sim.Close()
	first, peer := net.Pipe()
	defer peer.Close()
	old := sim.attach(first)
	old.queue = make(chan receivedMessage, 1)
	old.queue <- receivedMessage{}
	done := make(chan struct{})
	go func() { sim.handleClient(old); close(done) }()
	frame, err := c.Encode(999998, &dummyFrame{})
	require.NoError(t, err)
	require.NoError(t, peer.SetDeadline(time.Now().Add(time.Second)))
	_, err = peer.Write(frame)
	require.NoError(t, err)
	second, other := net.Pipe()
	defer other.Close()
	current := sim.attach(second)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("old reader blocked on full queue")
	}
	require.Empty(t, current.queue)
}

func TestTgwFinalFrameAfterPeerClose(t *testing.T) {
	c, f := newTestSimulatorCodec()
	sim := &TgwSimulator[fin.BinaryCodec]{Codec: c, Framer: f}
	defer sim.Close()
	conn, peer := net.Pipe()
	defer peer.Close()
	session := sim.attach(conn)
	done := make(chan struct{})
	go func() { sim.handleClient(session); close(done) }()
	frame, err := c.Encode(999998, &dummyFrame{})
	require.NoError(t, err)
	require.NoError(t, peer.SetDeadline(time.Now().Add(time.Second)))
	_, err = peer.Write(frame)
	require.NoError(t, err)
	require.NoError(t, peer.Close())
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("reader did not stop on EOF")
	}
	_, typ, err := sim.Receive(time.Second)
	require.NoError(t, err)
	require.Equal(t, uint32(999998), typ)
	_, _, err = sim.Receive(time.Second)
	require.ErrorContains(t, err, "queue is closed")
}
