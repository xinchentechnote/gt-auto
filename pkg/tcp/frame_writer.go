package tcp

import (
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

// frameWriter serializes deadline changes and writes without holding connMu.
// Close can interrupt an in-flight write. Each write replaces the last deadline.
type frameWriter struct {
	mu      sync.Mutex
	timeout time.Duration
}

func (w *frameWriter) write(conn net.Conn, frame []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	timeout := w.timeout
	if timeout == 0 {
		timeout = 5 * time.Second
	}
	if err := conn.SetWriteDeadline(time.Now().Add(timeout)); err != nil {
		return fmt.Errorf("set write deadline: %w", err)
	}
	n, err := conn.Write(frame)
	if err == nil && n != len(frame) {
		err = io.ErrShortWrite
	}
	if err != nil {
		// A partial frame cannot safely be followed by a new frame.
		_ = conn.Close()
		return fmt.Errorf("failed to send message (%d/%d bytes, timeout %s): %w", n, len(frame), timeout, err)
	}
	return nil
}
