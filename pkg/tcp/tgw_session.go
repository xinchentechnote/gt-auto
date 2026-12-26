package tcp

import (
	"fmt"
	"net"
	"time"
)

// Each accepted connection owns its queue and write deadlines. A session
// may exist before the first connection so Receive can wait for a client.
type tgwSession struct {
	conn    net.Conn
	writer  frameWriter
	queue   chan receivedMessage
	retired shutdown
	inbox   inbox
}

func newTgwSession(timeout time.Duration) *tgwSession {
	return &tgwSession{writer: frameWriter{timeout: timeout}, queue: make(chan receivedMessage, receiveQueueCapacity)}
}

// attach publishes a fresh session before starting its reader. Closing the
// old socket interrupts reads/writes; cancellation also releases a full queue.
func (sim *TgwSimulator[T]) attach(conn net.Conn) *tgwSession {
	sim.connMu.Lock()
	if sim.shutdown.closed() {
		sim.connMu.Unlock()
		_ = conn.Close()
		return nil
	}
	old := sim.session
	if old == nil || old.conn != nil {
		sim.session = newTgwSession(sim.writeTimeout)
	}
	current := sim.session
	current.conn = conn
	if old != nil && old != current {
		old.retired.cancel()
	}
	sim.connMu.Unlock()
	if old != nil && old != current {
		_ = old.conn.Close()
	}
	return current
}

// Receive binds to one session, including when called before the first accept.
func (sim *TgwSimulator[T]) Receive(timeout time.Duration) (T, uint32, error) {
	return sim.ReceiveMatching(timeout, nil)
}

// ReceiveMatching never carries skipped messages across a reconnect.
func (sim *TgwSimulator[T]) ReceiveMatching(timeout time.Duration, match MessageMatch) (T, uint32, error) {
	var zero T
	sim.connMu.Lock()
	if sim.shutdown.closed() {
		sim.connMu.Unlock()
		return zero, 0, net.ErrClosed
	}
	if sim.session == nil {
		sim.session = newTgwSession(sim.writeTimeout)
	}
	session := sim.session
	sim.connMu.Unlock()
	body, typ, err := receiveFrom[T](&session.inbox, session.queue, session.retired.done(), timeout, match)
	// Both a buffered frame and cancellation can be selectable simultaneously.
	if session.retired.closed() {
		return zero, 0, net.ErrClosed
	}
	return body, typ, err
}

func (sim *TgwSimulator[T]) sendByte(message []byte) error {
	sim.connMu.Lock()
	session := sim.session
	if session == nil || session.conn == nil {
		sim.connMu.Unlock()
		return fmt.Errorf("no client connection established")
	}
	sim.connMu.Unlock()
	return session.writer.write(session.conn, message)
}
