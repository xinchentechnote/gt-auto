package tcp

import (
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	fin "github.com/xinchentechnote/fin-proto-runtime-bin-go/codec"
)

func typeIs(want uint32) MessageMatch {
	return func(id uint32, _ fin.BinaryCodec) bool { return id == want }
}

func TestMatchingTimeoutPreservesFIFO(t *testing.T) {
	sim := &OmsSimulator[fin.BinaryCodec]{queue: make(chan receivedMessage, 4)}
	for _, id := range []uint32{1, 2, 3, 4} {
		sim.queue <- receivedMessage{id, &dummyFrame{}}
	}
	_, _, err := sim.ReceiveMatching(20*time.Millisecond, typeIs(99))
	require.ErrorContains(t, err, "within")
	_, id, err := sim.ReceiveMatching(time.Second, typeIs(2))
	require.NoError(t, err)
	require.Equal(t, uint32(2), id)
	for _, want := range []uint32{1, 3, 4} {
		_, id, err = sim.Receive(time.Second)
		require.NoError(t, err)
		require.Equal(t, want, id)
	}
}

func TestMatchBacklogBounded(t *testing.T) {
	s := &OmsSimulator[fin.BinaryCodec]{queue: make(chan receivedMessage, receiveQueueCapacity)}
	for i := range receiveQueueCapacity {
		s.queue <- receivedMessage{uint32(i), &dummyFrame{}}
	}
	_, _, err := s.ReceiveMatching(time.Second, typeIs(9999))
	require.ErrorContains(t, err, "limit reached")
	_, id, err := s.Receive(time.Second)
	require.NoError(t, err)
	require.Zero(t, id)
}

func TestReconnectDiscardsPending(t *testing.T) {
	sim := &TgwSimulator[fin.BinaryCodec]{}
	defer sim.Close()
	a, x := net.Pipe()
	defer x.Close()
	old := sim.attach(a)
	old.queue <- receivedMessage{1, &dummyFrame{}}
	old.queue <- receivedMessage{2, &dummyFrame{}}
	_, _, err := sim.ReceiveMatching(time.Second, typeIs(2))
	require.NoError(t, err)
	b, y := net.Pipe()
	defer y.Close()
	sim.attach(b).queue <- receivedMessage{3, &dummyFrame{}}
	_, id, err := sim.Receive(time.Second)
	require.NoError(t, err)
	require.Equal(t, uint32(3), id)
}
