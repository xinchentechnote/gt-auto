package codec

import "net"

// SzseBinFramer is a framer for the SZSE binary protocol.
type SzseBinFramer struct{}

// ProtoName implements Framer.
func (r *SzseBinFramer) ProtoName() string {
	return BinarySZSE
}

// ReadFrame implements Framer.
func (r *SzseBinFramer) ReadFrame(conn net.Conn) ([]byte, error) {
	return readBinaryFrame(conn, 8, 4)
}
