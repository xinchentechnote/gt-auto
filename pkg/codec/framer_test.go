package codec

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"net"
	"strings"
	"testing"
)

// TestFramersReadFrameTruncatedBody verifies that a truncated frame body
// surfaces the underlying read error instead of wrapping a nil error.
func TestFramersReadFrameTruncatedBody(t *testing.T) {
	tests := []struct {
		name     string
		framer   Framer
		headSize int
		lenAt    int
	}{
		{"szse", &SzseBinFramer{}, 8, 4},
		{"risk", &RiskBinFramer{}, 12, 8},
		{"sse", &SseBinFramer{}, 16, 12},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			head := make([]byte, tt.headSize)
			binary.BigEndian.PutUint32(head[tt.lenAt:tt.lenAt+4], 100)

			server, client := net.Pipe()
			go func() {
				_, _ = client.Write(head)
				_ = client.Close()
			}()

			_, err := tt.framer.ReadFrame(server)
			if err == nil {
				t.Fatal("expected error for truncated body, got nil")
			}
			if strings.Contains(err.Error(), "%!w") {
				t.Fatalf("error lost the wrapped cause: %v", err)
			}
			if !strings.Contains(err.Error(), "EOF") {
				t.Fatalf("expected EOF cause in error, got: %v", err)
			}
		})
	}
}

type frameReader struct {
	net.Conn
	r *bytes.Reader
}

func (c *frameReader) Read(p []byte) (int, error) { return c.r.Read(p) }

func TestFrameLengthBoundaries(t *testing.T) {
	for _, tt := range []struct {
		framer           Framer
		header, checksum int
	}{
		{&RiskBinFramer{}, 12, 0}, {&SseBinFramer{}, 16, 4}, {&SzseBinFramer{}, 8, 4},
	} {
		t.Run(tt.framer.ProtoName(), func(t *testing.T) {
			header := make([]byte, tt.header)
			for _, size := range []uint32{maxBodyLength + 1, math.MaxUint32 - 3, math.MaxUint32} {
				binary.BigEndian.PutUint32(header[tt.header-4:], size)
				conn := &frameReader{r: bytes.NewReader(append(header, 0xaa))}
				frame, err := tt.framer.ReadFrame(conn)
				if !errors.Is(err, ErrInvalidPacket) || frame != nil || conn.r.Len() != 1 {
					t.Fatalf("length %d: expected rejection before reading payload, got %v, %d bytes left", size, err, conn.r.Len())
				}
			}
			// The upper bound is inclusive, so a missing body must be a read error.
			binary.BigEndian.PutUint32(header[tt.header-4:], maxBodyLength)
			if _, err := tt.framer.ReadFrame(&frameReader{r: bytes.NewReader(header)}); !errors.Is(err, io.EOF) {
				t.Fatalf("maximum body length: expected EOF, got %v", err)
			}
			for _, size := range []int{0, 3} {
				binary.BigEndian.PutUint32(header[tt.header-4:], uint32(size))
				want := append(header, bytes.Repeat([]byte{0x42}, size+tt.checksum)...)
				conn := &frameReader{r: bytes.NewReader(bytes.Repeat(want, 2))}
				for i := 0; i < 2; i++ {
					got, err := tt.framer.ReadFrame(conn)
					if err != nil || !bytes.Equal(got, want) {
						t.Fatalf("frame %d: got %x, want %x, err %v", i, got, want, err)
					}
				}
			}
		})
	}
}
