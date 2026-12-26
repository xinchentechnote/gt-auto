package tcp

import (
	"fmt"
	"net"
	"slices"
	"sync"
	"time"

	fin "github.com/xinchentechnote/fin-proto-runtime-bin-go/codec"
)

// MessageMatch selects a decoded message without modifying it.
type MessageMatch func(uint32, fin.BinaryCodec) bool

// inbox belongs to a single connection. Serialize consumers, including FIFO
// reads, so skipped messages keep their original arrival order.
type inbox struct {
	init    sync.Once
	gate    chan struct{}
	pending []receivedMessage
}

func (b *inbox) take(queue <-chan receivedMessage, done <-chan struct{}, timeout time.Duration, match MessageMatch) (receivedMessage, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	expired := func() error {
		if match != nil {
			return fmt.Errorf("no matching message received within %s", timeout)
		}
		return fmt.Errorf("no message received within %s", timeout)
	}
	b.init.Do(func() { b.gate = make(chan struct{}, 1) })
	select {
	case b.gate <- struct{}{}:
		defer func() { <-b.gate }()
	case <-done:
		return receivedMessage{}, net.ErrClosed
	case <-timer.C:
		return receivedMessage{}, expired()
	}
	for i, msg := range b.pending {
		if match == nil || match(msg.MsgType, msg.Body) {
			b.pending = slices.Delete(b.pending, i, i+1)
			return msg, nil
		}
	}
	for {
		if len(b.pending) >= receiveQueueCapacity {
			return receivedMessage{}, fmt.Errorf("unmatched message limit reached (%d)", receiveQueueCapacity)
		}
		select {
		case <-done:
			return receivedMessage{}, net.ErrClosed
		case <-timer.C:
			return receivedMessage{}, expired()
		case msg, ok := <-queue:
			if !ok {
				return receivedMessage{}, fmt.Errorf("receive queue is closed")
			}
			if match == nil || match(msg.MsgType, msg.Body) {
				return msg, nil
			}
			b.pending = append(b.pending, msg)
		}
	}
}

func receiveFrom[T fin.BinaryCodec](b *inbox, queue <-chan receivedMessage, done <-chan struct{}, timeout time.Duration, match MessageMatch) (T, uint32, error) {
	var zero T
	msg, err := b.take(queue, done, timeout, match)
	if err != nil {
		return zero, 0, err
	}
	body, ok := msg.Body.(T)
	if !ok {
		return zero, msg.MsgType, fmt.Errorf("unexpected message body type %T", msg.Body)
	}
	return body, msg.MsgType, nil
}
