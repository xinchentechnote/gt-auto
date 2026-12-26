package codec

import "net"

// SseBinFramer is a framer for the SSE binary protocol.
type SseBinFramer struct{}

// ProtoName implements Framer.
func (r *SseBinFramer) ProtoName() string {
	return BinarySSE
}

// ReadFrame implements Framer.
func (r *SseBinFramer) ReadFrame(conn net.Conn) ([]byte, error) {
	return readBinaryFrame(conn, 16, 4)
}
