package tcp

import (
	"fmt"
	"log"
	"net"
	"sync"
	"time"

	fin_codec "github.com/xinchentechnote/fin-proto-runtime-bin-go/codec"
	"github.com/xinchentechnote/gt-auto/pkg/codec"
)

// receiveQueueCapacity bounds how many received messages are buffered while
// a consumer is between Receive calls.
const receiveQueueCapacity = 1024

// receivedMessage couples a decoded body with its wire message type so
// consumers can verify they received the message they expected.
type receivedMessage struct {
	MsgType uint32
	Body    fin_codec.BinaryCodec
}

// Simulator interface defines the methods for both OMS and TGW simulators
type Simulator[T fin_codec.BinaryCodec] interface {
	Start() error
	// Ready reports whether the simulator finished starting: a dialed
	// connection for OMS, a bound listener for TGW.
	Ready() bool
	Send(msgType uint32, message fin_codec.BinaryCodec) error
	//SendFromJSON to send JSON-like map,it should implement convert JSON-like map to T
	SendFromJSON(message map[string]interface{}) error
	// Receive waits up to timeout for the next message and reports its wire
	// message type.
	Receive(timeout time.Duration) (T, uint32, error)
	GetCodec() codec.MessageCodec
	Close() error
}

// shutdown is a zero-value, one-shot cancellation signal shared by all
// readers and consumers of one simulator. Only the signal channel is closed.
type shutdown struct {
	init sync.Once
	stop sync.Once
	ch   chan struct{}
}

func (s *shutdown) done() <-chan struct{} {
	s.init.Do(func() { s.ch = make(chan struct{}) })
	return s.ch
}
func (s *shutdown) cancel() {
	s.done()
	s.stop.Do(func() { close(s.ch) })
}
func (s *shutdown) closed() bool {
	select {
	case <-s.done():
		return true
	default:
		return false
	}
}

// OmsSimulator simulates the OMS client
type OmsSimulator[T fin_codec.BinaryCodec] struct {
	ServerAddress string
	shutdown      shutdown
	connMu        sync.Mutex
	writer        frameWriter
	conn          net.Conn
	// queue buffers decoded messages; set at construction (see
	// CreateSimulator) and never mutated afterwards, so reads are race-free.
	queue  chan receivedMessage
	Codec  codec.MessageCodec
	Framer codec.Framer
	// AutoReply 会话自动应答表：收到 key 消息即回写 value 帧（协议级握手，
	// 独立于用例步骤；如 SSE 网关登录 → PlatformState Open）。
	AutoReply map[uint32][]byte
}

// TgwSimulator simulates the TGW server
type TgwSimulator[T fin_codec.BinaryCodec] struct {
	ListenAddress string
	listener      net.Listener
	stopMu        sync.Mutex
	clients       map[net.Conn]struct{}
	shutdown      shutdown
	connMu        sync.Mutex
	writer        frameWriter
	// conn is the most recently accepted client connection, used by Send.
	conn   net.Conn
	queue  chan receivedMessage
	Codec  codec.MessageCodec
	Framer codec.Framer
	// AutoReply 会话自动应答表：收到 key 消息即回写 value 帧（协议级握手，
	// 独立于用例步骤；如 SSE 网关登录 → PlatformState Open）。
	AutoReply map[uint32][]byte
}

func (sim *OmsSimulator[T]) GetCodec() codec.MessageCodec {
	return sim.Codec
}

// Ready reports whether the connection to the server is established.
func (sim *OmsSimulator[T]) Ready() bool {
	sim.connMu.Lock()
	defer sim.connMu.Unlock()
	return sim.conn != nil
}

// Start connects to the TGWServer
func (sim *OmsSimulator[T]) Start() error {
	conn, err := net.DialTimeout("tcp", sim.ServerAddress, 5*time.Second)
	if err != nil {
		log.Printf("failed to connect to server: %s", err)
		return fmt.Errorf("failed to connect to server: %w", err)

	}
	sim.connMu.Lock()
	if sim.shutdown.closed() || sim.conn != nil {
		sim.connMu.Unlock()
		_ = conn.Close()
		return fmt.Errorf("OMS already started or closed")
	}
	sim.conn = conn
	sim.connMu.Unlock()
	log.Printf("Connected to TGW server at %s", sim.ServerAddress)
	go sim.receiveLoop(conn)
	return nil
}

// Send sends a message to the server
func (sim *OmsSimulator[T]) Send(msgType uint32, message fin_codec.BinaryCodec) error {
	data, e := sim.Codec.Encode(msgType, message)
	if e != nil {
		return fmt.Errorf("failed to encode message: %w", e)
	}
	return sim.sendByte(data)
}

func (sim *OmsSimulator[T]) sendByte(message []byte) error {
	sim.connMu.Lock()
	conn := sim.conn
	sim.connMu.Unlock()
	if conn == nil {
		return fmt.Errorf("no connection established")
	}
	return sim.writer.write(conn, message)
}

func (sim *OmsSimulator[T]) SendFromJSON(message map[string]interface{}) error {
	data, e := sim.Codec.EncodeJSONMap(message)
	if e != nil {
		return fmt.Errorf("failed to encode message: %w", e)
	}
	return sim.sendByte(data)
}

// Receive waits up to timeout for the next message from the server.
func (sim *OmsSimulator[T]) Receive(timeout time.Duration) (T, uint32, error) {
	return dequeueWithContext[T](sim.queue, sim.shutdown.done(), timeout)
}

// Framing failures lose stream alignment. Only skip decode errors after a
// complete frame has been consumed.
func (sim *OmsSimulator[T]) receiveLoop(conn net.Conn) {
	defer func() {
		_ = conn.Close()
		sim.connMu.Lock()
		if sim.conn == conn {
			sim.conn = nil
		}
		sim.connMu.Unlock()
	}()
	for {
		data, err := sim.Framer.ReadFrame(conn)
		if err != nil {
			log.Printf("receive loop stopped: %v", err)
			return
		}
		if err := sim.decodeFrame(data); err != nil {
			log.Printf("decode frame: %v", err)
		}
	}
}

func (sim *OmsSimulator[T]) decodeFrame(data []byte) error {
	msgTypeRaw, msg, e := sim.Codec.Decode(data)
	if e != nil {
		return fmt.Errorf("failed to decode message: %w", e)
	}
	msgType, ok := msgTypeRaw.(uint32)
	if !ok {
		return fmt.Errorf("unexpected msg type %T from codec decode", msgTypeRaw)
	}
	log.Printf("Received message type %d: %+v", msgType, msg)
	select {
	case sim.queue <- receivedMessage{MsgType: msgType, Body: msg}:
	case <-sim.shutdown.done():
	}

	return nil
}

// Close closes the OMSClient connection. Closing the connection also stops
// the receive loop. It is safe to call before Start.
func (sim *OmsSimulator[T]) Close() error {
	sim.shutdown.cancel()
	sim.connMu.Lock()
	conn := sim.conn
	sim.conn = nil
	sim.connMu.Unlock()
	if conn == nil {
		return nil
	}
	return conn.Close()
}

// GetCodec returns the message codec used by the simulator
func (sim *TgwSimulator[T]) GetCodec() codec.MessageCodec {
	return sim.Codec
}

// Ready reports whether the listener is bound and accepting connections.
func (sim *TgwSimulator[T]) Ready() bool {
	sim.stopMu.Lock()
	defer sim.stopMu.Unlock()
	return sim.listener != nil
}

// Start listens for incoming connections on the TGWServer
func (sim *TgwSimulator[T]) Start() error {
	listener, err := net.Listen("tcp", sim.ListenAddress)
	if err != nil {
		return fmt.Errorf("error starting server: %w", err)
	}
	sim.stopMu.Lock()
	if sim.shutdown.closed() || sim.listener != nil {
		sim.stopMu.Unlock()
		_ = listener.Close()
		return fmt.Errorf("TGW already started or closed")
	}
	sim.listener = listener
	sim.stopMu.Unlock()
	log.Printf("TGW server started on %s", sim.ListenAddress)
	for {
		conn, err := listener.Accept()
		if err != nil {
			if sim.shutdown.closed() {
				return nil
			}
			return fmt.Errorf("accept client: %w", err)
		}
		sim.connMu.Lock()
		if sim.shutdown.closed() {
			sim.connMu.Unlock()
			_ = conn.Close()
			return nil
		}
		if sim.clients == nil {
			sim.clients = make(map[net.Conn]struct{})
		}
		sim.clients[conn] = struct{}{}
		sim.conn = conn
		sim.connMu.Unlock()
		go sim.handleClient(conn)
	}
}

// Handle incoming client connections and put messages in the queue
func (sim *TgwSimulator[T]) handleClient(conn net.Conn) {
	defer func() {
		_ = conn.Close()
		sim.connMu.Lock()
		delete(sim.clients, conn)
		if sim.conn == conn {
			sim.conn = nil
		}
		sim.connMu.Unlock()
	}()

	for {
		data, err := sim.Framer.ReadFrame(conn)
		if err != nil {
			// A framing error means the peer disconnected or the stream is
			// desynchronized; stop reading instead of busy-looping.
			log.Printf("client %s disconnected: %v", conn.RemoteAddr(), err)
			return
		}
		msgTypeRaw, msg, e := sim.Codec.Decode(data)
		if e != nil {
			log.Printf("Error decoding message: %v", e)
			continue
		}
		msgType, ok := msgTypeRaw.(uint32)
		if !ok {
			log.Printf("Unexpected msg type %T from codec decode", msgTypeRaw)
			continue
		}
		log.Printf("Received message type %d: %+v", msgType, msg)
		// 会话级自动应答（协议握手，如 SSE 网关登录 → PlatformState Open）：
		// 应答后该帧即被会话层消费——不入用例队列，避免污染后续 Receive 步骤
		if reply, ok := sim.AutoReply[msgType]; ok {
			if err := sim.writer.write(conn, reply); err != nil {
				log.Printf("auto-reply failed (msg %d): %v", msgType, err)
				return
			}
			log.Printf("auto-replied session frame for msg %d", msgType)
			continue
		}
		select {
		case sim.queue <- receivedMessage{MsgType: msgType, Body: msg}:
		case <-sim.shutdown.done():
		}
	}
}

// Send sends a message to the client
func (sim *TgwSimulator[T]) Send(msgType uint32, message fin_codec.BinaryCodec) error {
	data, e := sim.Codec.Encode(msgType, message)
	if e != nil {
		return fmt.Errorf("failed to encode message: %w", e)
	}
	return sim.sendByte(data)
}

func (sim *TgwSimulator[T]) sendByte(message []byte) error {
	sim.connMu.Lock()
	conn := sim.conn
	sim.connMu.Unlock()
	if conn == nil {
		return fmt.Errorf("no client connection established")
	}
	return sim.writer.write(conn, message)
}

func (sim *TgwSimulator[T]) SendFromJSON(message map[string]interface{}) error {
	bytes, e := sim.Codec.EncodeJSONMap(message)
	if e != nil {
		return fmt.Errorf("failed to encode message: %w", e)
	}
	return sim.sendByte(bytes)
}

// Receive waits up to timeout for the next message from the queue.
func (sim *TgwSimulator[T]) Receive(timeout time.Duration) (T, uint32, error) {
	return dequeueWithContext[T](sim.queue, sim.shutdown.done(), timeout)
}

// dequeueWithContext receives the next message, waiting at most timeout
// before giving up so callers cannot block forever on a silent peer.
func dequeueWithContext[T fin_codec.BinaryCodec](queue <-chan receivedMessage, done <-chan struct{}, timeout time.Duration) (T, uint32, error) {
	var zero T
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case received, ok := <-queue:
		if !ok {
			return zero, 0, fmt.Errorf("receive queue is closed")
		}
		body, ok := received.Body.(T)
		if !ok {
			return zero, received.MsgType, fmt.Errorf("unexpected message body type %T", received.Body)
		}
		return body, received.MsgType, nil
	case <-done:
		return zero, 0, net.ErrClosed
	case <-timer.C:
		return zero, 0, fmt.Errorf("no message received within %s", timeout)
	}
}

// Close releases the listener and all accepted connections, including
// older connections that are no longer the current Send target.
func (sim *TgwSimulator[T]) Close() error {
	sim.shutdown.cancel()
	sim.stopMu.Lock()
	listener := sim.listener
	sim.listener = nil
	sim.stopMu.Unlock()
	if listener != nil {
		_ = listener.Close()
	}
	sim.connMu.Lock()
	clients := sim.clients
	sim.clients = nil
	conn := sim.conn
	sim.conn = nil
	sim.connMu.Unlock()
	if _, tracked := clients[conn]; conn != nil && !tracked {
		_ = conn.Close()
	}
	for client := range clients {
		_ = client.Close()
	}
	return nil
}
