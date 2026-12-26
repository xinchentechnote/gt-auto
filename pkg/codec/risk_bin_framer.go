package codec

import "net"

// RiskBinFramer is a framer for the risk binary protocol.
type RiskBinFramer struct{}

// ProtoName implements Framer.
func (r *RiskBinFramer) ProtoName() string {
	return BinaryRisk
}

// ReadFrame implements Framer.
func (r *RiskBinFramer) ReadFrame(conn net.Conn) ([]byte, error) {
	return readBinaryFrame(conn, 12, 0)
}
