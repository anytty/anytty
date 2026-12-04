// Package datachannel 提供面向可靠有序 DataChannel 的 anytty protocol transport。
package datachannel

import (
	"context"
	"errors"
	"io"
	"log"
	"sync"
	"time"

	"github.com/anytty/anytty/proto/access/wire"
	sharedtransport "github.com/anytty/anytty/shared/transport"
)

const (
	defaultReceiveQueueCapacity = 256
	maxReceiveQueuedBytes       = 8 << 20
	maxLogicalFrameSize         = wire.MaxEncodedFrameSize
	// 发送队列必须保持"浅"：这条 DataChannel 是有序单流，回显/控制帧只能排在
	// 已经入队的数据后面。窗口给 512KB 时，0.5MB/s 的链路上一次突发就能把
	// 控制帧压到数秒之后（"点了没反应"）。48KB 把最坏排队压到 ~100ms。
	defaultSendBufferHigh = 48 * 1024
	defaultSendBufferLow  = 8 * 1024
	// bulkSendBufferHigh 让文件/浏览器流量比屏幕更早让路，给控制帧留空间。
	bulkSendBufferHigh = 24 * 1024
	// mediaSendBufferHigh 让实时视频更早让路；丢帧由上层显式恢复。
	mediaSendBufferHigh = 16 * 1024
	defaultDrainTimeout = 5 * time.Second
	defaultDrainPoll    = time.Millisecond
)

// ErrReceiveQueueExhausted reports that the bounded pre-auth/protocol receive queue was exceeded.
var ErrReceiveQueueExhausted = errors.New("transport/datachannel: receive queue exhausted")

// Priority 是发送类别。控制/输入应答永远不等待水位；bulk 流量更早让路。
// 所有类别仍共享同一条有序 DataChannel，因此水位（而不是优先级）决定了
// 控制帧最坏要排在多少字节之后。
type Priority int

const (
	// PriorityControl 承载输入应答、错误和流控帧：不等水位，直接写。
	PriorityControl Priority = iota
	// PriorityNormal 承载屏幕 delta、PTY 输出和事件。
	PriorityNormal
	// PriorityBulk 承载文件/浏览器数据。
	PriorityBulk
	// PriorityMedia 承载可丢的实时媒体帧：水位比 normal 更低，避免视频
	// 在一帧关键帧/大帧后面排出一段可见延迟。
	PriorityMedia
)

// ErrBackpressure 表示发送缓冲在 drain 窗口内没有降下来。
//
// 这是可重试的拥塞信号，不是连接故障：调用方可以丢弃可丢的帧（屏幕）或稍后
// 重试；旧行为是直接 failSend 拆掉整条 transport，代价过大。
var ErrBackpressure = errors.New("transport/datachannel: send backpressure timeout")

// Channel 是 WebRTC 实现需要适配的可靠有序消息通道。
// 该接口只暴露 protocol frame 传输和 buffered amount 背压，不承担信令、身份验证、grant 校验或 terminal lifecycle。
type Channel interface {
	SetMessageHandler(func([]byte))
	SetCloseHandler(func())
	BufferedAmount() uint64
	SetBufferedAmountLowThreshold(uint64)
	SetBufferedAmountLowHandler(func())
	Send([]byte) error
	Close() error
}

// Transport 把一个已经协商的可靠有序 DataChannel 投影为 message transport。
// 同一实例可以先承载 remote auth envelope，再在 CapabilityAccepted 后承载 anytty frame；调用方在授权成功前不得交给 protocol client 或 core-v2。
type Transport struct {
	channel          Channel
	recvMu           sync.Mutex
	recvQueue        [][]byte
	recvQueuedBytes  int
	recvClosed       bool
	recvErr          error
	recvNotify       chan struct{}
	recvSpace        chan struct{}
	recvBackpressure bool
	drainCh          chan struct{}
	done             chan struct{}
	sendMu           sync.Mutex
	channelCloseOnce sync.Once
	closeErr         error
	drainTimeout     time.Duration

	mediaMu      sync.RWMutex
	mediaChannel sharedtransport.MediaChannel
}

// New 创建 DataChannel message transport。
// channel 必须保证消息可靠且有序；该构造函数不判断 auth/protocol 阶段、不创建 peer connection，也不提供旧 remote/session-token fallback。
func New(channel Channel) *Transport {
	transport := &Transport{
		channel:      channel,
		recvQueue:    make([][]byte, 0, defaultReceiveQueueCapacity),
		recvNotify:   make(chan struct{}, 1),
		recvSpace:    make(chan struct{}, 1),
		drainCh:      make(chan struct{}, 1),
		done:         make(chan struct{}),
		drainTimeout: defaultDrainTimeout,
	}
	if channel == nil {
		transport.closeDone()
		return transport
	}
	channel.SetMessageHandler(transport.handleMessage)
	channel.SetCloseHandler(transport.closeDone)
	channel.SetBufferedAmountLowThreshold(defaultSendBufferLow)
	channel.SetBufferedAmountLowHandler(func() {
		select {
		case transport.drainCh <- struct{}{}:
		default:
		}
	})
	return transport
}

// EnableReceiveBackpressure may be called only after peer authentication. The
// ordered channel callback then waits for bounded queue space instead of
// treating a temporarily slow authenticated consumer as an unauthenticated flood.
func (transport *Transport) EnableReceiveBackpressure() {
	transport.recvMu.Lock()
	transport.recvBackpressure = true
	transport.recvMu.Unlock()
}

// SetMediaChannel attaches the optional unordered media DataChannel that
// belongs to the same WebRTC peer. It must not replace or reopen a connection.
func (transport *Transport) SetMediaChannel(channel sharedtransport.MediaChannel) {
	if transport == nil {
		return
	}
	transport.mediaMu.Lock()
	transport.mediaChannel = channel
	transport.mediaMu.Unlock()
}

// MediaChannel returns the attached best-effort video channel, if any.
func (transport *Transport) MediaChannel() sharedtransport.MediaChannel {
	if transport == nil {
		return nil
	}
	transport.mediaMu.RLock()
	defer transport.mediaMu.RUnlock()
	return transport.mediaChannel
}

// Send 发送一个完整 anytty protocol frame（默认普通优先级）。
func (transport *Transport) Send(frame []byte) error {
	return transport.SendWithPriority(frame, PriorityNormal)
}

// SendWithPriority 按优先级发送一个完整 anytty protocol frame。
// 当 DataChannel 缓冲超过该优先级对应的水位时等待；PriorityControl 不等待，
// 保证输入应答/错误不会排在已经积压的屏幕数据后面。
func (transport *Transport) SendWithPriority(frame []byte, priority Priority) error {
	if len(frame) > maxLogicalFrameSize {
		return wire.ErrFrameTooLarge
	}
	if transport == nil || transport.channel == nil {
		return io.EOF
	}
	started := time.Now()
	initialBuffered := transport.channel.BufferedAmount()
	var drainDuration, lockDuration time.Duration
	drainEnded := false
	defer func() {
		elapsed := time.Since(started)
		if !drainEnded {
			drainDuration = elapsed
		}
		if elapsed >= 100*time.Millisecond {
			log.Printf("anytty transport stage=datachannel_send bytes=%d total_us=%d drain_us=%d lock_us=%d channel_us=%d initial_buffered=%d final_buffered=%d", len(frame), elapsed.Microseconds(), drainDuration.Microseconds(), lockDuration.Microseconds(), (elapsed - drainDuration - lockDuration).Microseconds(), initialBuffered, transport.channel.BufferedAmount())
		}
	}()
	highWatermark := uint64(defaultSendBufferHigh)
	switch priority {
	case PriorityControl:
		// 控制帧很小，直接写；等待水位只会把回显推到数秒之后。
		highWatermark = ^uint64(0)
	case PriorityBulk:
		highWatermark = uint64(bulkSendBufferHigh)
	case PriorityMedia:
		highWatermark = uint64(mediaSendBufferHigh)
	}
	var drainTimer *time.Timer
	for transport.channel.BufferedAmount() > highWatermark {
		if drainTimer == nil {
			// Drain notifications are only hints; repeated wakeups must not
			// extend this send's total backpressure wait indefinitely.
			drainTimer = time.NewTimer(transport.drainTimeout)
			defer drainTimer.Stop()
		}
		select {
		case <-transport.drainCh:
		case <-transport.done:
			return io.EOF
		case <-drainTimer.C:
			return ErrBackpressure
		}
	}
	drainDuration = time.Since(started)
	drainEnded = true
	lockStarted := time.Now()
	transport.sendMu.Lock()
	lockDuration = time.Since(lockStarted)
	defer transport.sendMu.Unlock()
	select {
	case <-transport.done:
		return io.EOF
	default:
	}
	err := transport.channel.Send(append([]byte(nil), frame...))
	if err != nil {
		transport.failSend(err)
	}
	return err
}

// OutboundBufferedAmount 返回 DataChannel 尚未发出的字节数，供上层批量流量主动预留控制帧空间。
func (transport *Transport) OutboundBufferedAmount() uint64 {
	if transport == nil || transport.channel == nil {
		return 0
	}
	return transport.channel.BufferedAmount()
}

// Drain 等待已经成功交给 DataChannel 的 outbound message 被底层发送完毕。
// 它只用于 pairing 等“发送最终响应后必须关闭 transport”的协议边界；普通 session 关闭仍走 Close，不能因 drain 阻塞 teardown。
func (transport *Transport) Drain(ctx context.Context) error {
	if transport == nil || transport.channel == nil {
		return io.EOF
	}
	if ctx == nil {
		ctx = context.Background()
	}
	drainCtx, cancel := context.WithTimeout(ctx, transport.drainTimeout)
	defer cancel()
	ticker := time.NewTicker(defaultDrainPoll)
	defer ticker.Stop()
	for {
		transport.sendMu.Lock()
		buffered := transport.channel.BufferedAmount()
		transport.sendMu.Unlock()
		if buffered == 0 {
			return nil
		}
		select {
		case <-drainCtx.Done():
			return drainCtx.Err()
		case <-transport.done:
			return io.EOF
		case <-ticker.C:
		}
	}
}

// Recv 接收一个完整 anytty protocol frame。
// DataChannel 正常关闭时返回 io.EOF；本地接收边界关闭会返回对应的稳定错误。
// 接收内容是独立副本，不能被底层实现后续复用或修改。
func (transport *Transport) Recv() ([]byte, error) {
	if transport == nil {
		return nil, io.EOF
	}
	for {
		transport.recvMu.Lock()
		if transport.recvClosed {
			err := transport.recvErr
			transport.recvMu.Unlock()
			if err != nil {
				return nil, err
			}
			return nil, io.EOF
		}
		if len(transport.recvQueue) > 0 {
			frame := transport.recvQueue[0]
			copy(transport.recvQueue, transport.recvQueue[1:])
			last := len(transport.recvQueue) - 1
			transport.recvQueue[last] = nil
			transport.recvQueue = transport.recvQueue[:last]
			transport.recvQueuedBytes -= len(frame)
			transport.recvMu.Unlock()
			select {
			case transport.recvSpace <- struct{}{}:
			default:
			}
			return frame, nil
		}
		transport.recvMu.Unlock()
		select {
		case <-transport.done:
			continue
		case <-transport.recvNotify:
		}
	}
}

// Close 关闭 DataChannel 并解除所有等待中的 Send/Recv。
// 关闭只结束当前 transport，不修改 endpoint registry、reducer state 或 pool terminal lifecycle。
func (transport *Transport) Close() error {
	if transport == nil {
		return nil
	}
	transport.closeDone()
	transport.closeChannel()
	transport.sendMu.Lock()
	//lint:ignore SA2001 sendMu is an intentional wait barrier for an in-flight Channel.Send.
	transport.sendMu.Unlock()
	return transport.closeErr
}

// Done 返回当前 DataChannel transport 的生命周期结束信号。
func (transport *Transport) Done() <-chan struct{} {
	if transport == nil {
		done := make(chan struct{})
		close(done)
		return done
	}
	return transport.done
}

func (transport *Transport) closeDone() {
	transport.closeReceive(nil)
}

func (transport *Transport) handleMessage(payload []byte) {
	if len(payload) > maxLogicalFrameSize {
		transport.closeForReceiveOverflow(wire.ErrFrameTooLarge)
		return
	}
	var timer *time.Timer
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	for {
		transport.recvMu.Lock()
		if transport.recvClosed {
			transport.recvMu.Unlock()
			return
		}
		if len(transport.recvQueue) < defaultReceiveQueueCapacity && len(payload) <= maxReceiveQueuedBytes-transport.recvQueuedBytes {
			break
		}
		if !transport.recvBackpressure {
			transport.closeReceiveLocked(ErrReceiveQueueExhausted)
			transport.recvMu.Unlock()
			transport.closeChannel()
			return
		}
		transport.recvMu.Unlock()
		if timer == nil {
			timer = time.NewTimer(transport.drainTimeout)
		}
		select {
		case <-transport.done:
			return
		case <-timer.C:
			transport.closeForReceiveOverflow(errors.Join(ErrReceiveQueueExhausted, context.DeadlineExceeded))
			return
		case <-transport.recvSpace:
		}
	}
	transport.recvQueuedBytes += len(payload)
	frame := append([]byte(nil), payload...)
	transport.recvQueue = append(transport.recvQueue, frame)
	transport.recvMu.Unlock()
	select {
	case transport.recvNotify <- struct{}{}:
	default:
	}
}

func (transport *Transport) closeForReceiveOverflow(err error) {
	transport.closeReceive(err)
	transport.closeChannel()
}

func (transport *Transport) failSend(err error) {
	transport.closeReceive(err)
	transport.closeChannel()
}

func (transport *Transport) closeReceive(err error) {
	transport.recvMu.Lock()
	transport.closeReceiveLocked(err)
	transport.recvMu.Unlock()
}

func (transport *Transport) closeReceiveLocked(err error) {
	if transport.recvClosed {
		return
	}
	transport.recvClosed = true
	transport.recvErr = err
	for index := range transport.recvQueue {
		transport.recvQueue[index] = nil
	}
	transport.recvQueue = nil
	transport.recvQueuedBytes = 0
	close(transport.done)
}

func (transport *Transport) closeChannel() {
	transport.channelCloseOnce.Do(func() {
		if transport.channel != nil {
			transport.closeErr = transport.channel.Close()
		}
	})
}
