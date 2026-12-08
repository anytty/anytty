package lan

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// Conn is one authenticated LAN media session. It is safe for one sender and
// multiple Receive waiters, matching the desktop capture/decoder split.
type Conn struct {
	cfg     Config
	pc      net.PacketConn
	remote  net.Addr
	mtu     int
	keys    sessionKeys
	sendKey [sha256.Size]byte
	recvKey [sha256.Size]byte
	queue   *frameQueue
	recv    *receiver
	stats   counters

	sendMu    sync.Mutex
	nextFrame uint64
	nextSeq   uint64
	sendBuf   []byte

	ownsPC    bool
	closed    atomic.Bool
	closeOnce sync.Once
	done      chan struct{}
	readWG    sync.WaitGroup
	onClose   func(*Conn)

	// Server-side handshake cache. A repeated HELLO with the same nonce must
	// receive the same ACK instead of creating a second connection.
	sessionID   SessionID
	ackPacket   []byte
	clientNonce [16]byte
	serverNonce [16]byte
}

func newConn(
	cfg Config,
	pc net.PacketConn,
	remote net.Addr,
	mtu int,
	keys sessionKeys,
	sendKey, recvKey [sha256.Size]byte,
	ownsPC bool,
	onClose func(*Conn),
) *Conn {
	conn := &Conn{
		cfg:       cfg,
		pc:        pc,
		remote:    remote,
		mtu:       mtu,
		keys:      keys,
		sendKey:   sendKey,
		recvKey:   recvKey,
		queue:     newFrameQueue(cfg.MaxQueuedFrames, cfg.MaxQueuedBytes),
		nextFrame: 1,
		nextSeq:   1,
		sendBuf:   make([]byte, 0, mtu),
		ownsPC:    ownsPC,
		done:      make(chan struct{}),
		onClose:   onClose,
	}
	conn.recv = newReceiver(cfg, mtu, conn.queue, &conn.stats)
	return conn
}

// SendFrame packetizes one complete PYW1 frame and writes it as consecutive
// datagrams. It returns after every fragment has been handed to the kernel.
// A send error means the frame is incomplete on the wire; because PyroWave is
// intra-only the receiver simply drops it and decodes the next complete frame.
func (conn *Conn) SendFrame(frame []byte) error {
	return conn.sendFrame(frame, FlagIntra)
}

func (conn *Conn) sendFrame(frame []byte, flags uint8) error {
	if conn == nil || conn.pc == nil {
		return ErrClosed
	}
	if len(frame) == 0 {
		return nil
	}
	if len(frame) > conn.cfg.MaxFrameSize {
		return ErrFrameTooLarge
	}
	capacity := payloadCapacity(conn.mtu)
	count := fragmentCount(len(frame), capacity)
	if capacity <= 0 || count <= 0 || count > int(^uint16(0)) {
		return ErrFrameTooLarge
	}

	conn.sendMu.Lock()
	defer conn.sendMu.Unlock()
	if conn.closed.Load() {
		return ErrClosed
	}
	frameID := conn.nextFrame
	conn.nextFrame++

	for index := 0; index < count; index++ {
		start := index * capacity
		end := start + capacity
		if end > len(frame) {
			end = len(frame)
		}
		payload := frame[start:end]
		conn.sendBuf = conn.sendBuf[:0]
		conn.sendBuf = appendDataPacket(conn.sendBuf, dataPacket{
			Flags:     flags,
			Tag:       conn.keys.Tag,
			FrameID:   frameID,
			Sequence:  conn.nextSeq,
			TotalLen:  uint32(len(frame)),
			FragIndex: uint16(index),
			FragCount: uint16(count),
			FragLen:   uint16(len(payload)),
			Payload:   payload,
		}, conn.sendKey[:])
		conn.nextSeq++
		n, err := conn.pc.WriteTo(conn.sendBuf, conn.remote)
		if err != nil {
			if conn.closed.Load() || errors.Is(err, net.ErrClosed) {
				return ErrClosed
			}
			return fmt.Errorf("lan: send video fragment %d/%d: %w", index+1, count, err)
		}
		conn.stats.packetsSent.Add(1)
		conn.stats.bytesSent.Add(uint64(n))
	}
	conn.stats.framesSent.Add(1)
	return nil
}

// Receive returns the next complete PYW1 frame. A queue overflow evicts older
// frames and is reported through Stats.
func (conn *Conn) Receive(ctx context.Context) ([]byte, error) {
	if conn == nil || conn.queue == nil {
		return nil, ErrClosed
	}
	frame, err := conn.queue.receive(ctx)
	if err != nil {
		return nil, err
	}
	conn.stats.framesReceived.Add(1)
	return frame, nil
}

// Done closes when the Conn is closed.
func (conn *Conn) Done() <-chan struct{} {
	if conn == nil {
		closed := make(chan struct{})
		close(closed)
		return closed
	}
	return conn.done
}

// MTU returns the negotiated datagram budget.
func (conn *Conn) MTU() int {
	if conn == nil {
		return 0
	}
	return conn.mtu
}

// LocalAddr and RemoteAddr expose the UDP endpoints for diagnostics.
func (conn *Conn) LocalAddr() net.Addr {
	if conn == nil || conn.pc == nil {
		return nil
	}
	return conn.pc.LocalAddr()
}

func (conn *Conn) RemoteAddr() net.Addr {
	if conn == nil {
		return nil
	}
	return conn.remote
}

// Stats returns a point-in-time snapshot.
func (conn *Conn) Stats() Stats {
	if conn == nil {
		return Stats{}
	}
	return conn.stats.snapshot()
}

// Close is idempotent. A server Conn closes only its queue and session binding;
// the shared PacketConn remains owned by the Server.
func (conn *Conn) Close() error {
	if conn == nil {
		return nil
	}
	conn.closeOnce.Do(func() {
		conn.closed.Store(true)
		close(conn.done)
		conn.queue.close()
		if conn.ownsPC && conn.pc != nil {
			_ = conn.pc.Close()
			conn.readWG.Wait()
		}
		if conn.onClose != nil {
			conn.onClose(conn)
		}
	})
	return nil
}

func (conn *Conn) handleDataPacket(packet []byte, from net.Addr, now time.Time) {
	if conn == nil || conn.closed.Load() {
		return
	}
	if from != nil && conn.remote != nil && from.String() != conn.remote.String() {
		conn.stats.packetsDroppedAddress.Add(1)
		return
	}
	decoded, err := decodeDataPacket(packet, conn.recvKey[:], conn.mtu)
	if err != nil {
		conn.stats.recordMalformed(err)
		return
	}
	if decoded.Tag != conn.keys.Tag {
		conn.stats.packetsDroppedUnknownTag.Add(1)
		return
	}
	conn.stats.packetsReceived.Add(1)
	conn.stats.bytesReceived.Add(uint64(len(packet)))
	conn.recv.handle(decoded, now)
}

func (conn *Conn) readLoop() {
	defer conn.readWG.Done()
	buffer := make([]byte, 65535)
	for {
		n, from, err := conn.pc.ReadFrom(buffer)
		if err != nil {
			if conn.closed.Load() || errors.Is(err, net.ErrClosed) {
				return
			}
			if networkErr, ok := err.(net.Error); ok && networkErr.Timeout() {
				continue
			}
			return
		}
		conn.handleDataPacket(buffer[:n], from, conn.cfg.Now())
	}
}

func (conn *Conn) writeRaw(packet []byte, address net.Addr) error {
	if conn == nil || conn.pc == nil {
		return ErrClosed
	}
	_, err := conn.pc.WriteTo(packet, address)
	return err
}
