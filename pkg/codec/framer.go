package codec

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
)

// Framer interface defines methods for framing messages in a specific protocol.
type Framer interface {
	// ProtoName returns the name of the protocol.
	ProtoName() string
	// ReadFrame reads a frame from the connection and returns the raw byte slice.
	ReadFrame(conn net.Conn) ([]byte, error)
}

// maxBodyLength is a local allocation limit, excluding headers and checksums.
const maxBodyLength = 16 << 20

// All three binary protocols end the header with a big-endian uint32 body
// length. Validate it before converting to int or adding the checksum size.
func readBinaryFrame(r io.Reader, headerSize, checksumSize int) ([]byte, error) {
	header := make([]byte, headerSize)
	if _, err := io.ReadFull(r, header); err != nil {
		return nil, fmt.Errorf("read frame header: %w", err)
	}
	size := binary.BigEndian.Uint32(header[headerSize-4:])
	if size > maxBodyLength {
		return nil, fmt.Errorf("%w: body length %d exceeds limit %d", ErrInvalidPacket, size, maxBodyLength)
	}
	frame := make([]byte, headerSize+int(size)+checksumSize)
	copy(frame, header)
	if _, err := io.ReadFull(r, frame[headerSize:]); err != nil {
		return nil, fmt.Errorf("read frame payload: %w", err)
	}
	return frame, nil
}
