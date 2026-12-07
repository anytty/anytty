package server

import (
	"bytes"
	"compress/flate"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	terminalprovider "github.com/anytty/anytty/access/provider/terminal"
	"github.com/anytty/anytty/access/server/terminalmap"
	"github.com/anytty/anytty/access/sessions"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/internal/providerproto"
	"github.com/anytty/anytty/internal/screenmodel"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/proto/access/wire"
	providerv1 "github.com/anytty/anytty/proto/provider/v1"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/datachannel"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
)

const (
	protocolErrorBadRequest  = 400
	protocolErrorForbidden   = 403
	protocolErrorNotFound    = 404
	protocolErrorExhausted   = 429
	protocolErrorUnavailable = 503
	protocolErrorInternal    = 500
)

// defaultMaxInFlightRequests 是一条客户端连接上并发 control request 的上限。
const defaultMaxInFlightRequests = 64

// sessionCloseFrameTimeout bounds the best-effort wire SessionClose frame in
// Session mode. The legacy raw path keeps its synchronous send semantics.
const sessionCloseFrameTimeout = 2 * time.Second

// maxProtocolChannelID 与 framing uint16 channel 空间一致。
const maxProtocolChannelID uint32 = math.MaxUint16

// accessTokenBytes 是 access 重写后 resource token 的长度，保持与 pool token 一致的不透明性。
const accessTokenBytes = 32

type session struct {
	server *Server
	// conn is the legacy raw transport. It stays set only on the
	// ServeTransport path; Session mode leaves it nil so no code can
	// accidentally start a second raw reader.
	conn    transport.Transport
	carrier sessionCarrier
	logger  *slog.Logger

	// transportSession/control are set only on the ServeSession path.
	// transportSession owns the single streammux reader; control is the
	// first accepted MessageStream carrying complete wire frames.
	transportSession transport.Session
	control          transport.MessageStream

	stateMu        sync.RWMutex
	helloAccepted  bool
	sessionCtx     context.Context
	sessionCancel  context.CancelFunc
	info           sessions.RemoteSessionInfo
	liveViewOnly   atomic.Bool
	closeOnce      sync.Once
	closeReason    transport.CloseReason
	closeReasonSet bool

	providerMu sync.Mutex
	provider   terminalprovider.Provider

	caps sessionCapabilities
	// trace 打开后，慢的 live screen / 输入应答会打一行日志，用来定位
	// 「事件积累」发生在哪一段（ANYTTY_ACCESS_TRACE=1）。
	trace bool

	requestSlots   chan struct{}
	requests       sync.WaitGroup
	resourceWG     sync.WaitGroup
	acceptorWG     sync.WaitGroup
	requestMu      sync.Mutex
	activeRequests map[uint64]context.CancelFunc

	streamsMu   sync.Mutex
	channels    map[uint16]*streamBinding
	tokens      map[string]*streamBinding
	retired     map[uint16]struct{}
	nextChannel uint32

	localMu            sync.Mutex
	localSubscriptions map[string]*localSubscription

	subscriptionsMu sync.Mutex
	subscriptions   map[string]*eventSubscription

	eventsMu      sync.Mutex
	eventProvider terminalprovider.Provider
	eventCancel   context.CancelFunc
	eventWG       sync.WaitGroup

	desktopResources atomic.Int32
	activityMu       sync.Mutex
	activityListener func()
}

// streamBinding 把一个 access-issued channel/token 映射到 provider attachment
// 或 access-local resource（文件传输、browser proxy）。
// attachment 由 provider Attach 返回的 typed Attachment 承载；客户端 bootstrap
// 后通过 Attachment.Stream 建立 PTY 双向流。
type streamBinding struct {
	clientChannel uint16
	kind          apipb.ResourceKind
	accessToken   []byte
	attachment    terminalprovider.Attachment
	localID       string
	local         localResource

	mu         sync.Mutex
	generation uint64
	duplex     terminalprovider.Duplex
	// screenCancel 停止本代 screen pump（客户端 bootstrap 会换代）。
	screenCancel context.CancelFunc

	// stream is the single transport.Session resource stream bound to this
	// token. Session mode binds it once after token validation; the legacy raw
	// path leaves it nil. It is detached exactly once by retireBinding or
	// releaseAllStreams so no stream is closed twice.
	streamMu     sync.Mutex
	stream       transport.MessageStream
	readerCancel context.CancelFunc

	// localCloseOnce makes resource teardown idempotent when a control command,
	// the resource Done watcher and session cleanup race.
	localCloseOnce sync.Once

	// screenStream 附件要求服务端推屏而不是原始 PTY 字节流；provider 与
	// terminalID 只给 screen pump 用（attachment 句柄里也有 id，但这里避免
	// 每次经 Handle() 取）。
	screenStream bool
	provider     terminalprovider.Provider
	terminalID   string
	endpointID   string

	input *terminalInputQueue
}

// bindStream records the one resource stream allowed to serve this binding.
// It returns false when another stream already owns the binding; callers must
// then reject the new stream without touching the resource.
func (binding *streamBinding) bindStream(stream transport.MessageStream) bool {
	if binding == nil || stream == nil {
		return false
	}
	binding.streamMu.Lock()
	defer binding.streamMu.Unlock()
	if binding.stream != nil {
		return false
	}
	binding.stream = stream
	return true
}

// takeStream detaches the bound stream exactly once. The caller owns closing or
// resetting it; later takeStream calls return nil.
func (binding *streamBinding) takeStream() transport.MessageStream {
	if binding == nil {
		return nil
	}
	binding.streamMu.Lock()
	stream := binding.stream
	binding.stream = nil
	binding.streamMu.Unlock()
	return stream
}

// holdsStream reports whether stream is still the binding's active stream.
func (binding *streamBinding) holdsStream(stream transport.MessageStream) bool {
	if binding == nil || stream == nil {
		return false
	}
	binding.streamMu.Lock()
	defer binding.streamMu.Unlock()
	return binding.stream == stream
}

// setReaderCancel records the per-stream reader cancellation function. It
// returns false when the stream was already detached, so the caller must not
// start a reader after retirement.
func (binding *streamBinding) setReaderCancel(stream transport.MessageStream, cancel context.CancelFunc) bool {
	if binding == nil || stream == nil || cancel == nil {
		return false
	}
	binding.streamMu.Lock()
	defer binding.streamMu.Unlock()
	if binding.stream != stream {
		return false
	}
	binding.readerCancel = cancel
	return true
}

// takeReaderCancel detaches the reader cancellation function exactly once.
// The caller invokes it outside streamsMu so a resource blocked in I/O that
// honours ctx can unblock without holding a session lock.
func (binding *streamBinding) takeReaderCancel() context.CancelFunc {
	if binding == nil {
		return nil
	}
	binding.streamMu.Lock()
	cancel := binding.readerCancel
	binding.readerCancel = nil
	binding.streamMu.Unlock()
	return cancel
}

// closeLocal releases the access-local resource exactly once. A reset cause
// wins over a later graceful close; a graceful close that won first is never
// replaced by an abort, because the resource is already gone.
func (binding *streamBinding) closeLocal(cause error) {
	if binding == nil || binding.local == nil {
		return
	}
	binding.localCloseOnce.Do(func() {
		if resource, ok := binding.local.(*desktopResource); ok {
			resource.releaseActive()
		}
		if cause != nil {
			if resetter, ok := binding.local.(resourceResetter); ok {
				_ = resetter.Reset(cause)
				return
			}
		}
		_ = binding.local.Close()
	})
}

// sessionCapabilities 记录客户端在 Hello 里声明的增量能力位。
type sessionCapabilities struct {
	screenCompression atomic.Bool
	screenZstd        atomic.Bool
}

// terminalInputQueue 串行化同一 attachment 的 PTY 写入。
//
// 请求在 session 读循环里并发分发，两个相邻的输入请求如果各自直接写
// PTY，落盘顺序取决于 goroutine 调度。客户端允许输入在飞后，这里用
// 单一 drainer 保证写入顺序与到达顺序一致；应答在写入完成后由
// drainer 发送，错误语义与旧路径一致。
const terminalInputQueueDepth = 256

type terminalInputItem struct {
	data    []byte
	respond func(error)
}

type terminalInputQueue struct {
	session   *session
	binding   *streamBinding
	items     chan terminalInputItem
	closeOnce sync.Once
}

func (queue *terminalInputQueue) enqueue(item terminalInputItem) error {
	select {
	case queue.items <- item:
		return nil
	default:
		return errTerminalInputQueueFull
	}
}

func (queue *terminalInputQueue) drain() {
	ctx := queue.session.lifetimeContext()
	for item := range queue.items {
		err := queue.session.writeTerminalInput(ctx, queue.binding, item.data)
		if item.respond != nil {
			item.respond(err)
		}
	}
}

func (queue *terminalInputQueue) close() {
	queue.closeOnce.Do(func() { close(queue.items) })
}

var errTerminalInputQueueFull = errors.New("terminal input queue is full")

// eventSubscription 是 access 会话上的一个 provider event 订阅投影。
// terminalEvents=false 表示只订阅 access-local 事件（storage），没有 provider token。
type eventSubscription struct {
	token          []byte
	session        *apipb.EndpointSessionStamp
	endpointID     string
	terminalID     string
	types          []providerv1.TerminalEventType
	terminalEvents bool
	synthetic      bool
}

// localResource 是 access-local stream 的 session 侧契约：
// HandleFrame 返回 done=true 表示终态；Close 必须幂等并释放 OS 资源。
type localResource interface {
	HandleFrame(ctx context.Context, typ uint8, payload []byte) (bool, error)
	Done() <-chan struct{}
	Close() error
}

// resourceHalfCloser/resourceResetter mirror the optional access/proxy
// capabilities without making the server core depend on a concrete resource
// implementation. Resources that do not support them fall back to Close.
type resourceHalfCloser interface {
	CloseWrite() error
}

type resourceResetter interface {
	Reset(error) error
}

// sessionStream 是 access session 暴露给本地文件/转发服务的帧通道。
type sessionStream struct {
	session *session
	channel uint16
}

func (stream sessionStream) Send(typ uint8, payload []byte) error {
	return stream.session.sendFrame(stream.channel, typ, payload)
}

func (stream sessionStream) OutboundBuffered() uint64 {
	return stream.session.outboundBuffered()
}

func (stream sessionStream) Done() <-chan struct{} {
	return stream.session.lifetimeContext().Done()
}

func newSession(server *Server, connection transport.Transport) (*session, error) {
	if server == nil || connection == nil {
		return nil, errors.New("access/server: session requires server and transport")
	}
	return newSessionWithCarrier(server, connection, &legacyCarrier{conn: connection})
}

func newSessionWithCarrier(server *Server, connection transport.Transport, carrier sessionCarrier) (*session, error) {
	if server == nil || carrier == nil {
		return nil, errors.New("access/server: session requires server and carrier")
	}
	logger := server.cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &session{
		server:         server,
		conn:           connection,
		carrier:        carrier,
		logger:         logger,
		requestSlots:   make(chan struct{}, defaultMaxInFlightRequests),
		activeRequests: make(map[uint64]context.CancelFunc),
		channels:       make(map[uint16]*streamBinding),
		tokens:         make(map[string]*streamBinding),
		retired:        make(map[uint16]struct{}),
		nextChannel:    6,
		trace:          accessTraceEnabled(),
	}, nil
}

func accessTraceEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("ANYTTY_ACCESS_TRACE"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func (session *session) run(ctx context.Context) error {
	sessionCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	session.stateMu.Lock()
	session.sessionCtx = sessionCtx
	session.stateMu.Unlock()

	defer func() {
		cancel()
		session.requests.Wait()
		session.stopEventRelay()
		session.releaseAllLocalSubscriptions()
		session.releaseAllStreams()
		session.closeProvider()
	}()

	for {
		frame, err := session.conn.Recv()
		if err != nil {
			return err
		}
		channel, typ, payload, err := wire.DecodeFrame(frame)
		if err != nil {
			return err
		}
		if channel == 0 {
			if err := session.handleControlFrame(sessionCtx, typ, payload); err != nil {
				return err
			}
			continue
		}
		if !session.isHelloAccepted() {
			if err := session.sendStreamError(channel, protocolErrorBadRequest, "protocol Hello is required before stream frames"); err != nil {
				return err
			}
			continue
		}
		if err := session.handleStreamFrame(sessionCtx, channel, typ, payload); err != nil {
			if sendErr := session.sendStreamError(channel, protocolErrorBadRequest, err.Error()); sendErr != nil {
				return sendErr
			}
		}
	}
}

func (session *session) handleControlFrame(ctx context.Context, typ uint8, payload []byte) error {
	switch typ {
	case wire.TypeHello:
		if session.isHelloAccepted() {
			return session.sendError(0, protocolErrorBadRequest, "protocol Hello was already accepted")
		}
		hello, err := internalprotocol.DecodeHelloPayload(payload)
		if err != nil {
			return session.sendError(0, protocolErrorBadRequest, err.Error())
		}
		if hello.Version != 0 && hello.Version != wire.Version {
			return session.sendError(0, protocolErrorBadRequest, fmt.Sprintf("unsupported wire version %d", hello.Version))
		}
		for _, capability := range hello.Capabilities {
			switch capability {
			case internalprotocol.ScreenCompressionCapability:
				session.caps.screenCompression.Store(true)
			case internalprotocol.ScreenZstdCapability:
				session.caps.screenZstd.Store(true)
			}
		}
		response, err := internalprotocol.EncodeHelloPayload(internalprotocol.Hello{Version: wire.Version, Server: ModuleName})
		if err != nil {
			return err
		}
		if err := session.sendFrame(0, wire.TypeHello, response); err != nil {
			return err
		}
		session.stateMu.Lock()
		session.helloAccepted = true
		session.stateMu.Unlock()
		return nil
	case wire.TypeRequest:
		if !session.isHelloAccepted() {
			return session.sendError(0, protocolErrorBadRequest, "protocol Hello is required before requests")
		}
		request, err := internalprotocol.DecodeRequestPayload(payload)
		if err != nil {
			return session.sendError(0, protocolErrorBadRequest, err.Error())
		}
		if request.ID == 0 || request.Method == "" {
			return session.sendError(request.ID, protocolErrorBadRequest, "protocol request ID and method are required")
		}
		requestCtx, requestCancel := context.WithCancel(ctx)
		if !session.claimActiveRequest(request.ID, requestCancel) {
			requestCancel()
			_ = session.closeConnection()
			return fmt.Errorf("duplicate in-flight protocol request ID %d", request.ID)
		}
		select {
		case session.requestSlots <- struct{}{}:
		default:
			session.releaseActiveRequest(request.ID)
			return session.sendError(request.ID, protocolErrorExhausted, "protocol in-flight request capacity is exhausted")
		}
		session.requests.Add(1)
		go func() {
			defer session.requests.Done()
			defer session.releaseActiveRequest(request.ID)
			defer func() { <-session.requestSlots }()
			if err := session.handleRequest(requestCtx, request); err != nil {
				_ = session.closeConnection()
			}
		}()
		return nil
	case wire.TypeRequestCancel:
		if !session.isHelloAccepted() {
			return session.sendError(0, protocolErrorBadRequest, "protocol Hello is required before request cancellation")
		}
		id, err := internalprotocol.DecodeRequestCancelPayload(payload)
		if err != nil {
			return session.sendError(0, protocolErrorBadRequest, err.Error())
		}
		session.cancelActiveRequest(id)
		return nil
	case wire.TypeSessionClose:
		if err := internalprotocol.DecodeSessionClosePayload(payload); err != nil {
			return session.sendError(0, protocolErrorBadRequest, err.Error())
		}
		return io.EOF
	default:
		return session.sendError(0, protocolErrorBadRequest, fmt.Sprintf("unsupported control frame type %d", typ))
	}
}

func (session *session) handleRequest(ctx context.Context, request internalprotocol.Request) error {
	if request.Method != "api.execute" {
		return session.sendError(request.ID, protocolErrorNotFound, fmt.Sprintf("unknown method: %s", request.Method))
	}
	command, err := internalprotocol.DecodeApplicationCommand(request.Params)
	if err != nil {
		return session.sendError(request.ID, protocolErrorBadRequest, err.Error())
	}
	if isManagementCommand(command) {
		if manageErr := session.requireManagementAccess(); manageErr != nil {
			result := providerErrorResult(command, manageErr)
			payload, encodeErr := internalprotocol.EncodeApplicationResult(result)
			if encodeErr != nil {
				return session.sendError(request.ID, protocolErrorInternal, encodeErr.Error())
			}
			response, encodeErr := internalprotocol.EncodeResponsePayload(internalprotocol.Response{ID: request.ID, Result: payload})
			if encodeErr != nil {
				return session.sendError(request.ID, protocolErrorInternal, encodeErr.Error())
			}
			return session.sendFrame(0, wire.TypeResponse, response)
		}
	}
	if accessErr := session.authorizeCommand(command); accessErr != nil {
		result := providerErrorResult(command, accessErr)
		payload, encodeErr := internalprotocol.EncodeApplicationResult(result)
		if encodeErr != nil {
			return session.sendError(request.ID, protocolErrorInternal, encodeErr.Error())
		}
		response, encodeErr := internalprotocol.EncodeResponsePayload(internalprotocol.Response{ID: request.ID, Result: payload})
		if encodeErr != nil {
			return session.sendError(request.ID, protocolErrorInternal, encodeErr.Error())
		}
		return session.sendFrame(0, wire.TypeResponse, response)
	}
	if input := command.GetTerminalInput(); input != nil {
		// 终端输入走有序队列：应答由 drainer 在 PTY 写入后发送。
		// 其余命令保持原有并发分发路径。
		return session.handleTerminalInput(request, command, input)
	}
	requestStarted := time.Now()
	result, executeErr := session.routeCommand(ctx, command)
	if executeErr != nil {
		result = providerErrorResult(command, executeErr)
	}
	payload, err := internalprotocol.EncodeApplicationResult(result)
	if err != nil {
		return session.sendError(request.ID, protocolErrorInternal, err.Error())
	}
	encoding := internalprotocol.ResponseEncodingRaw
	if command.GetLiveScreenNext() != nil {
		// zstd 优先：比 deflate 小约 1.5×、CPU 低一个数量级；老客户端仍走 deflate。
		if session.caps.screenZstd.Load() && len(payload) >= 1024 {
			if compressed, ok := internalprotocol.CompressZstdApplicationResult(payload); ok && len(compressed) < len(payload) {
				payload, encoding = compressed, internalprotocol.ResponseEncodingZstd
			}
		} else if session.caps.screenCompression.Load() {
			if compressed, ok := compressLiveScreenResult(payload); ok {
				payload, encoding = compressed, internalprotocol.ResponseEncodingDeflate
			}
		}
	}
	response, err := internalprotocol.EncodeResponsePayload(internalprotocol.Response{
		ID: request.ID, Result: payload, Encoding: encoding,
	})
	if err != nil {
		return session.sendError(request.ID, protocolErrorInternal, err.Error())
	}
	if session.trace && command.GetLiveScreenNext() != nil {
		elapsed := time.Since(requestStarted)
		buffered := session.outboundBuffered()
		session.logger.Info("access live screen trace",
			"observed", command.GetLiveScreenNext().GetObservedRevision(),
			"revision", result.GetLiveScreen().GetLiveRevision(),
			"rows", len(result.GetLiveScreen().GetRowReplacements()),
			"full", result.GetLiveScreen().GetFullReplace(),
			"bytes", len(payload),
			"encoding", encoding,
			"compute_ms", elapsed.Milliseconds(),
			"outbound_buffered", buffered)
	}
	if err := session.sendFrame(0, wire.TypeResponse, response); err != nil {
		// 屏幕帧是可丢的：背压时放弃这一帧，客户端下一次轮询会拿到新的净 delta。
		// 控制帧/其它响应仍然按失败处理。
		if errors.Is(err, datachannel.ErrBackpressure) && command.GetLiveScreenNext() != nil {
			session.logger.Warn("access screen frame dropped on backpressure", "bytes", len(response))
			return nil
		}
		return err
	}
	return nil
}

// compressLiveScreenResult 只压缩够大的屏幕帧；压缩收益不足时保持明文。
//
// 屏幕帧是逐 cell protobuf，重复样式多，deflate(BestSpeed) 在真实 TUI 内容上
// 仍有 3~4 倍收益，而 CPU 开销可以忽略。
func compressLiveScreenResult(payload []byte) ([]byte, bool) {
	if len(payload) < 1024 {
		return nil, false
	}
	var buffer bytes.Buffer
	writer, err := flate.NewWriter(&buffer, flate.BestSpeed)
	if err != nil {
		return nil, false
	}
	if _, err := writer.Write(payload); err != nil {
		_ = writer.Close()
		return nil, false
	}
	if err := writer.Close(); err != nil {
		return nil, false
	}
	if buffer.Len() >= len(payload) {
		return nil, false
	}
	return buffer.Bytes(), true
}

// handleTerminalInput 把一条终端输入排进所属 attachment 的有序队列。
//
// 应答（acknowledge 或 provider error）由 drainer 在 PTY 写入完成后发送，
// 语义与旧的同步路径一致；区别只是写入顺序不再受请求 goroutine 调度影响，
// 客户端可以安全地让多条输入同时在飞。
func (session *session) handleTerminalInput(
	request internalprotocol.Request,
	command *apipb.CommandEnvelope,
	input *apipb.TerminalInputCommand,
) error {
	binding, err := session.attachmentBinding(input.GetAttachment().GetOpaqueToken())
	if err != nil {
		return session.respondTerminalInput(request, command, err)
	}
	queue, err := session.ensureInputQueue(binding)
	if err != nil {
		return session.respondTerminalInput(request, command, err)
	}
	inputStarted := time.Now()
	if err := queue.enqueue(terminalInputItem{
		data: append([]byte(nil), input.GetData()...),
		respond: func(writeErr error) {
			if session.trace {
				if elapsed := time.Since(inputStarted); elapsed >= 20*time.Millisecond {
					session.logger.Info("access input ack slow", "ms", elapsed.Milliseconds(), "bytes", len(input.GetData()), "write_error", writeErr)
				}
			}
			_ = session.respondTerminalInput(request, command, writeErr)
		},
	}); err != nil {
		return session.respondTerminalInput(request, command, err)
	}
	return nil
}

func (session *session) ensureInputQueue(binding *streamBinding) (*terminalInputQueue, error) {
	binding.mu.Lock()
	if binding.input != nil {
		queue := binding.input
		binding.mu.Unlock()
		return queue, nil
	}
	queue := &terminalInputQueue{
		session: session,
		binding: binding,
		items:   make(chan terminalInputItem, terminalInputQueueDepth),
	}
	binding.input = queue
	binding.mu.Unlock()
	go queue.drain()
	return queue, nil
}

// writeTerminalInput 写 PTY；与其他 input 请求共享一个 duplex。
func (session *session) writeTerminalInput(ctx context.Context, binding *streamBinding, data []byte) error {
	if binding == nil || binding.attachment == nil {
		return errors.New("terminal attachment is not bound")
	}
	return binding.attachment.Stream().Send(ctx, data)
}

func (session *session) respondTerminalInput(
	request internalprotocol.Request,
	command *apipb.CommandEnvelope,
	executeErr error,
) error {
	result := acknowledgeEnvelope(command)
	if executeErr != nil {
		result = providerErrorResult(command, executeErr)
	}
	payload, err := internalprotocol.EncodeApplicationResult(result)
	if err != nil {
		return session.sendError(request.ID, protocolErrorInternal, err.Error())
	}
	response, err := internalprotocol.EncodeResponsePayload(internalprotocol.Response{
		ID: request.ID, Result: payload,
	})
	if err != nil {
		return session.sendError(request.ID, protocolErrorInternal, err.Error())
	}
	return session.sendFrame(0, wire.TypeResponse, response)
}

func (session *session) allocateChannelLocked() (uint16, error) {
	if session.nextChannel >= maxProtocolChannelID {
		return 0, fmt.Errorf("access/server: stream channel IDs are exhausted")
	}
	session.nextChannel++
	return uint16(session.nextChannel), nil
}

// allocateLocalChannel 为 access-local resource 分配客户端 channel。
func (session *session) allocateLocalChannel() (uint16, error) {
	session.streamsMu.Lock()
	defer session.streamsMu.Unlock()
	return session.allocateChannelLocked()
}

// releaseLocalChannel 在本地资源建立失败时归还尚未发布的 channel。
func (session *session) releaseLocalChannel(channel uint16) {
	if channel == 0 {
		return
	}
	session.streamsMu.Lock()
	delete(session.channels, channel)
	session.streamsMu.Unlock()
}

// registerLocalBinding 发布一个 access-local stream：channel/token 归 access 所有，
// 资源终态或 session 结束时自动回收。
func (session *session) registerLocalBinding(kind apipb.ResourceKind, token []byte, channel uint16, localID string, resource localResource) *streamBinding {
	binding := &streamBinding{
		clientChannel: channel,
		kind:          kind,
		accessToken:   append([]byte(nil), token...),
		localID:       localID,
		local:         resource,
	}
	session.streamsMu.Lock()
	session.channels[channel] = binding
	session.tokens[string(token)] = binding
	session.streamsMu.Unlock()
	if resource != nil {
		go func() {
			select {
			case <-resource.Done():
				session.retireBinding(binding)
			case <-session.lifetimeContext().Done():
			}
		}()
	}
	return binding
}

// bindingForToken returns the binding published for an access-issued token,
// regardless of whether it is a provider attachment or an access-local
// resource (file transfer, browser proxy, desktop). Session resource streams
// use the same lookup so every resource kind shares one token namespace.
func (session *session) bindingForToken(token []byte) *streamBinding {
	if len(token) == 0 {
		return nil
	}
	session.streamsMu.Lock()
	binding := session.tokens[string(token)]
	session.streamsMu.Unlock()
	return binding
}

// localBindingForToken 返回当前 session 持有的本地资源 binding。
func (session *session) localBindingForToken(token []byte) *streamBinding {
	binding := session.bindingForToken(token)
	if binding == nil || binding.local == nil {
		return nil
	}
	return binding
}

// handleStreamFrame 处理客户端 stream frame：attachment 走 bootstrap/close 握手，
// provider file/browser 原样双向转发，access-local 资源交给资源自己处理。
func (session *session) handleStreamFrame(ctx context.Context, channel uint16, typ uint8, payload []byte) error {
	session.streamsMu.Lock()
	binding := session.channels[channel]
	session.streamsMu.Unlock()
	if binding == nil {
		// channel ID 在同一 session 内单调分配、从不重用；终态后迟到的 ack/close
		// 是幂等帧，静默忽略，避免把已经完成的 transfer 变成 stream error。
		session.streamsMu.Lock()
		_, wasRetired := session.retired[channel]
		session.streamsMu.Unlock()
		if wasRetired || typ == wire.TypeClosed && len(payload) == 0 {
			return nil
		}
		return fmt.Errorf("stream channel %d is not bound to a resource", channel)
	}
	return session.handleBindingFrame(ctx, binding, typ, payload)
}

// handleBindingFrame dispatches one already-decoded client frame to a binding
// without re-resolving the channel. Session resource readers use it after they
// validate the wire channel against binding.clientChannel; legacy raw frames
// use handleStreamFrame, which looks the binding up by channel first.
func (session *session) handleBindingFrame(ctx context.Context, binding *streamBinding, typ uint8, payload []byte) error {
	if binding == nil {
		return errors.New("access/server: stream binding is required")
	}
	if binding.local != nil {
		done, err := binding.local.HandleFrame(ctx, typ, payload)
		if done {
			session.retireBinding(binding)
		}
		return err
	}
	switch binding.kind {
	case apipb.ResourceKind_RESOURCE_KIND_TERMINAL_ATTACHMENT:
		return session.handleAttachmentFrame(binding, typ, payload)
	default:
		return fmt.Errorf("unsupported stream resource kind %s", binding.kind)
	}
}

func (session *session) handleAttachmentFrame(binding *streamBinding, typ uint8, payload []byte) error {
	switch typ {
	case wire.TypeBootstrapDone:
		if len(payload) != 0 {
			return errors.New("terminal attachment bootstrap payload must be empty")
		}
		if binding.screenStream {
			session.startScreenStream(binding)
			return nil
		}
		session.startAttachmentStream(binding)
		return nil
	case wire.TypeClosed:
		if len(payload) != 0 {
			return errors.New("terminal attachment stream close payload must be empty")
		}
		session.stopAttachmentStream(binding)
		return nil
	default:
		return fmt.Errorf("unsupported attachment stream frame type %d", typ)
	}
}

// startAttachmentStream 在客户端 bootstrap 后打开 provider attachment 的 PTY
// 流：等待 provider bootstrap/ready 后回写 TypeStreamReady，再开始转发输出。
func (session *session) startAttachmentStream(binding *streamBinding) {
	binding.mu.Lock()
	binding.generation++
	generation := binding.generation
	binding.mu.Unlock()

	attachment := binding.attachment
	if attachment == nil {
		_ = session.sendStreamError(binding.clientChannel, protocolErrorUnavailable, "terminal attachment is not bound")
		return
	}
	go func() {
		duplex := attachment.Stream()
		if err := duplex.WaitReady(session.lifetimeContext()); err != nil {
			if session.lifetimeContext().Err() == nil {
				_ = session.sendStreamError(binding.clientChannel, protocolErrorUnavailable, err.Error())
			}
			return
		}
		binding.mu.Lock()
		if binding.generation != generation || binding.duplex != nil {
			binding.mu.Unlock()
			_ = duplex.Close()
			return
		}
		binding.duplex = duplex
		binding.mu.Unlock()
		if err := session.sendFrame(binding.clientChannel, wire.TypeStreamReady, nil); err != nil {
			return
		}
		session.forwardProviderFrames(binding, duplex)
	}()
}

// stopAttachmentStream 停止当前 provider 输出流，但保留 attachment resource，
// 客户端可以重新 bootstrap。
func (session *session) stopAttachmentStream(binding *streamBinding) {
	binding.mu.Lock()
	binding.generation++
	duplex := binding.duplex
	binding.duplex = nil
	stopScreen := binding.screenCancel
	binding.screenCancel = nil
	binding.mu.Unlock()
	if duplex != nil {
		_ = duplex.Close()
	}
	if stopScreen != nil {
		stopScreen()
	}
}

// screenStreamPollTimeout 是一次 LiveScreen 长轮询的上限：超时只用来检查
// 终端是否已经退出，不推进 observed。
const screenStreamPollTimeout = 2 * time.Second

// startScreenStream 在 attachment channel 上主动推送行级屏幕 delta。
//
// 和原始 PTY 流的区别是「谁决定节奏」：客户端不再每帧发一次 LiveScreenNext
// 等一次往返，服务端用本地 provider 循环把最新画面连续推出去。observed 只在
// 一帧成功写入连接后推进，所以客户端跟不上或链路背压时，下一次调用会直接从
// 客户端真实持有的 revision 算到最新——中间帧自动合并，不需要补发。
func (session *session) startScreenStream(binding *streamBinding) {
	if binding == nil || binding.provider == nil || binding.terminalID == "" {
		_ = session.sendStreamError(binding.clientChannel, protocolErrorUnavailable, "screen stream is not bound to a terminal")
		return
	}
	binding.mu.Lock()
	binding.generation++
	generation := binding.generation
	if binding.screenCancel != nil {
		binding.screenCancel()
	}
	ctx, cancel := context.WithCancel(session.lifetimeContext())
	binding.screenCancel = cancel
	binding.mu.Unlock()

	go func() {
		defer cancel()
		if err := session.sendFrame(binding.clientChannel, wire.TypeStreamReady, nil); err != nil {
			return
		}
		var observed uint64
		for ctx.Err() == nil {
			binding.mu.Lock()
			stale := binding.generation != generation
			binding.mu.Unlock()
			if stale {
				return
			}
			pollCtx, cancelPoll := context.WithTimeout(ctx, screenStreamPollTimeout)
			snapshot, err := binding.provider.LiveScreen(pollCtx, binding.terminalID, observed)
			cancelPoll()
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				if errors.Is(err, context.DeadlineExceeded) {
					if session.screenStreamExited(ctx, binding) {
						return
					}
					continue
				}
				// 终端移除/provider 抖动：交给客户端既有的 sync-lost 重连语义。
				_ = session.sendFrame(binding.clientChannel, wire.TypeSyncLost, wire.EncodeSyncLostPayload(0))
				return
			}
			payload, err := proto.MarshalOptions{Deterministic: true}.Marshal(terminalmap.NativeScreenToAPI(binding.endpointID, snapshot))
			if err != nil {
				return
			}
			if err := session.sendFrame(binding.clientChannel, wire.TypeScreen, screenmodel.EncodeFrame(payload)); err != nil {
				if errors.Is(err, datachannel.ErrBackpressure) {
					// observed 不推进：下一次 LiveScreen 自然把中间 revision 合并掉。
					select {
					case <-time.After(15 * time.Millisecond):
					case <-ctx.Done():
						return
					}
					continue
				}
				return
			}
			observed = snapshot.GetLiveRevision()
		}
	}()
}

// screenStreamExited 在长轮询超时后判断终端是否已退出；退出时补发 TypeClosed。
func (session *session) screenStreamExited(ctx context.Context, binding *streamBinding) bool {
	getCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	info, err := binding.provider.Get(getCtx, binding.terminalID)
	if err != nil || info.GetState() != "exited" {
		return false
	}
	_ = session.sendFrame(binding.clientChannel, wire.TypeClosed, wire.EncodeClosedPayload(int(info.GetExitCode())))
	return true
}

// forwardProviderFrames 把 provider PTY 流投影为客户端 stream frame：
// 输出原样转发；provider 缺口/关闭投影为 sync-lost/closed 帧。
//
// 读取与发送由 ptyForwarder 解耦，客户端背压时只会积压在有界缓冲里，
// 不会把 provider 的 stream 缓冲撑爆（见 pty_forward.go）。
func (session *session) forwardProviderFrames(binding *streamBinding, duplex terminalprovider.Duplex) {
	forwarder := &ptyForwarder{
		receive: duplex.Receive,
		send: func(payload []byte) error {
			return session.sendFrame(binding.clientChannel, wire.TypePTYOutput, payload)
		},
		onEnd: func(end ptyForwardEnd) {
			if end.Overflow {
				session.logger.Warn("access PTY forward buffer overflow", "terminal_channel", binding.clientChannel)
				_ = session.sendFrame(binding.clientChannel, wire.TypeSyncLost, wire.EncodeSyncLostPayload(0))
				session.notifyStreamFailure(binding)
				return
			}
			var syncLost *terminalprovider.StreamSyncLostError
			if errors.As(end.Err, &syncLost) {
				// legacy parity：转发 sync-lost 后立即以 closed(-1) 结束桥接，
				// 不再转发 provider 随后的 closed（客户端语义与旧路径一致）。
				_ = session.sendFrame(binding.clientChannel, wire.TypeSyncLost, wire.EncodeSyncLostPayload(syncLost.DroppedBytes))
				session.notifyStreamFailure(binding)
				return
			}
			var closed *terminalprovider.StreamClosedError
			if errors.As(end.Err, &closed) {
				_ = session.sendFrame(binding.clientChannel, wire.TypeClosed, wire.EncodeClosedPayload(closed.ExitCode))
				return
			}
			session.notifyStreamFailure(binding)
		},
	}
	forwarder.Run(session.lifetimeContext())
}

func (session *session) notifyStreamFailure(binding *streamBinding) {
	if session.lifetimeContext().Err() != nil {
		return
	}
	// provider 连接中断时，客户端只关心 stream 终止；显式发送 closed 让上层
	// 不用等待 transport 超时。
	payload := wire.EncodeClosedPayload(-1)
	_ = session.sendFrame(binding.clientChannel, wire.TypeClosed, payload)
}

// ensureProvider 返回当前可用的 provider；连接缺失或已终止时按需重连。
func (session *session) ensureProvider(ctx context.Context) (terminalprovider.Provider, error) {
	session.providerMu.Lock()
	defer session.providerMu.Unlock()
	if session.provider != nil {
		select {
		case <-session.provider.Done():
			// provider 连接终止时，旧 session 发布的 attachment/file resource 与
			// provider event 订阅已经失效；先释放 bridge，避免客户端继续拿到 stale token。
			_ = session.provider.Close()
			session.provider = nil
			session.releaseAllStreams()
			session.releaseProviderSubscriptions()
		default:
			return session.provider, nil
		}
	}
	provider, err := session.server.cfg.Provider(ctx)
	if err != nil {
		return nil, fmt.Errorf("terminal provider unavailable: %w", err)
	}
	session.provider = provider
	session.startEventRelay(provider)
	return provider, nil
}

// startEventRelay 把 typed provider terminal event 投影为 apipb event envelope
// 并转发成 channel-0 event frame。每个 provider 连接最多一个 relay；provider
// 更换时旧 relay 随 ctx 结束。
func (session *session) startEventRelay(provider terminalprovider.Provider) {
	session.eventsMu.Lock()
	if session.eventProvider == provider {
		session.eventsMu.Unlock()
		return
	}
	if session.eventCancel != nil {
		session.eventCancel()
	}
	ctx, cancel := context.WithCancel(session.lifetimeContext())
	session.eventCancel = cancel
	session.eventProvider = provider
	session.eventsMu.Unlock()

	events, err := provider.Events(ctx)
	if err != nil {
		return
	}
	session.eventWG.Add(1)
	go func() {
		defer session.eventWG.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-events:
				if !ok {
					return
				}
				session.dispatchProviderEvent(event)
			}
		}
	}()
}

func (session *session) stopEventRelay() {
	session.eventsMu.Lock()
	cancel := session.eventCancel
	session.eventCancel = nil
	session.eventProvider = nil
	session.eventsMu.Unlock()
	if cancel != nil {
		cancel()
	}
	session.eventWG.Wait()
}

func (session *session) closeProvider() {
	session.providerMu.Lock()
	provider := session.provider
	session.provider = nil
	session.providerMu.Unlock()
	if provider != nil {
		_ = provider.Close()
	}
}

// retireBinding 释放一个 access stream binding：解除 registry 并停止桥接，
// 但 provider resource 的释放由 provider 命令负责。
func (session *session) retireBinding(binding *streamBinding) {
	session.retireBindingWithCause(binding, nil)
}

// retireBindingWithCause retires a binding and its single resource stream.
// A nil cause is a graceful close; a non-nil cause aborts the binding, using
// the resource's optional Reset and a stream Reset instead of a normal EOF.
func (session *session) retireBindingWithCause(binding *streamBinding, cause error) {
	if binding == nil {
		return
	}
	session.streamsMu.Lock()
	if session.channels[binding.clientChannel] == binding {
		delete(session.channels, binding.clientChannel)
	}
	if session.tokens[string(binding.accessToken)] == binding {
		delete(session.tokens, string(binding.accessToken))
	}
	session.retired[binding.clientChannel] = struct{}{}
	stream := binding.takeStream()
	readerCancel := binding.takeReaderCancel()
	if carrier, ok := session.carrier.(*muxCarrier); ok {
		carrier.unbindStream(binding.clientChannel)
	}
	session.streamsMu.Unlock()

	// Wake a reader blocked in resource I/O before touching the stream, then
	// close the stream so a reader blocked in Recv also exits. Neither call is
	// made under streamsMu.
	if readerCancel != nil {
		readerCancel()
	}
	if stream != nil {
		if cause != nil {
			_ = stream.Reset(cause)
		} else {
			_ = stream.Close()
		}
	}
	if binding.local != nil {
		binding.closeLocal(cause)
		return
	}
	binding.mu.Lock()
	binding.generation++
	duplex := binding.duplex
	binding.duplex = nil
	input := binding.input
	binding.mu.Unlock()
	if input != nil {
		input.close()
	}
	if duplex != nil {
		_ = duplex.Close()
	}
}

func (session *session) releaseAllStreams() {
	session.streamsMu.Lock()
	bindings := make([]*streamBinding, 0, len(session.channels))
	for _, binding := range session.channels {
		bindings = append(bindings, binding)
	}
	for channel := range session.channels {
		session.retired[channel] = struct{}{}
	}
	session.channels = make(map[uint16]*streamBinding)
	session.tokens = make(map[string]*streamBinding)
	streams := make([]transport.MessageStream, 0, len(bindings))
	cancels := make([]context.CancelFunc, 0, len(bindings))
	for _, binding := range bindings {
		if stream := binding.takeStream(); stream != nil {
			streams = append(streams, stream)
		}
		if cancel := binding.takeReaderCancel(); cancel != nil {
			cancels = append(cancels, cancel)
		}
	}
	session.streamsMu.Unlock()
	if carrier, ok := session.carrier.(*muxCarrier); ok {
		for _, binding := range bindings {
			carrier.unbindStream(binding.clientChannel)
		}
	}
	for _, cancel := range cancels {
		cancel()
	}
	for _, stream := range streams {
		_ = stream.Close()
	}
	for _, binding := range bindings {
		if binding.local != nil {
			binding.closeLocal(nil)
			continue
		}
		binding.mu.Lock()
		binding.generation++
		duplex := binding.duplex
		binding.duplex = nil
		binding.mu.Unlock()
		if duplex != nil {
			_ = duplex.Close()
		}
	}
}

func (session *session) claimActiveRequest(id uint64, cancel context.CancelFunc) bool {
	session.requestMu.Lock()
	defer session.requestMu.Unlock()
	if _, exists := session.activeRequests[id]; exists {
		return false
	}
	session.activeRequests[id] = cancel
	return true
}

func (session *session) releaseActiveRequest(id uint64) {
	session.requestMu.Lock()
	cancel := session.activeRequests[id]
	delete(session.activeRequests, id)
	session.requestMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (session *session) cancelActiveRequest(id uint64) {
	session.requestMu.Lock()
	cancel := session.activeRequests[id]
	session.requestMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (session *session) applyRemoteInfo(info sessions.RemoteSessionInfo) {
	session.stateMu.Lock()
	defer session.stateMu.Unlock()
	if info.SessionID == "" {
		info.SessionID = uuid.NewString()
	}
	if info.ConnectedAt.IsZero() {
		info.ConnectedAt = time.Now().UTC()
	}
	session.info = info
}

func (session *session) Info() sessions.RemoteSessionInfo {
	session.stateMu.RLock()
	defer session.stateMu.RUnlock()
	return session.info
}

func (session *session) EffectiveLevel() remoteauth.AccessLevel {
	if session.isViewOnly() {
		return remoteauth.AccessLevelViewOnly
	}
	return remoteauth.AccessLevelFull
}

// DesktopActive reports whether this session currently owns at least one
// registered desktop capture resource.
func (session *session) DesktopActive() bool {
	return session != nil && session.desktopResources.Load() > 0
}

// SetActivityListener lets the active-session registry observe desktop
// open/close without polling. The callback is always invoked outside session
// locks; a nil listener detaches a released session.
func (session *session) SetActivityListener(listener func()) {
	if session == nil {
		return
	}
	session.activityMu.Lock()
	session.activityListener = listener
	session.activityMu.Unlock()
}

func (session *session) notifyActivity() {
	if session == nil {
		return
	}
	session.activityMu.Lock()
	listener := session.activityListener
	session.activityMu.Unlock()
	if listener != nil {
		listener()
	}
}

func (session *session) retainDesktopResource() {
	if session == nil {
		return
	}
	if session.desktopResources.Add(1) == 1 {
		session.notifyActivity()
	}
}

func (session *session) releaseDesktopResource() {
	if session == nil {
		return
	}
	if session.desktopResources.Add(-1) == 0 {
		session.notifyActivity()
	}
}

func (session *session) SetViewOnly(viewOnly bool) error {
	info := session.Info()
	if info.Level == remoteauth.AccessLevelViewOnly && !viewOnly {
		// A grant-level view-only permission can never be upgraded by a live
		// control command.
		viewOnly = true
	}
	session.liveViewOnly.Store(viewOnly)

	// Snapshot under the lock, then perform every blocking stream/resource call
	// after unlocking. A binding retired concurrently is simply processed
	// idempotently.
	session.streamsMu.Lock()
	bindings := make([]*streamBinding, 0, len(session.channels))
	for _, binding := range session.channels {
		bindings = append(bindings, binding)
	}
	session.streamsMu.Unlock()

	var errs []error
	for _, binding := range bindings {
		if resource, ok := binding.local.(*desktopResource); ok {
			// Desktop capture stays alive and switches to the server-enforced
			// input mode; its resource stream is preserved for the media path.
			if resource == nil || resource.session == nil {
				if session.logger != nil {
					session.logger.Warn("access desktop resource has no capture session", "channel", binding.clientChannel)
				}
				continue
			}
			if err := resource.session.SetViewOnly(viewOnly); err != nil {
				if session.logger != nil {
					session.logger.Warn("access desktop view-only update failed",
						"channel", binding.clientChannel, "view_only", viewOnly, "error", err)
				}
				errs = append(errs, err)
			}
			continue
		}
		if viewOnly {
			session.retireBinding(binding)
		}
	}
	return errors.Join(errs...)
}

// sessionCloseReasonProto maps the transport-neutral close reason to the
// existing wire enum. The mapping is unchanged from the legacy
// sessions.CloseReason implementation; an unknown or unspecified reason keeps
// the historical normal close.
func sessionCloseReasonProto(reason sessions.CloseReason) remoteauthpb.SessionCloseReason {
	switch reason {
	case sessions.CloseReasonAuthRevoked:
		return remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_AUTH_REVOKED
	case sessions.CloseReasonAuthExpired:
		return remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_AUTH_EXPIRED
	case sessions.CloseReasonEphemeralEnded:
		return remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_EPHEMERAL_ENDED
	case sessions.CloseReasonHostDenied:
		return remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_HOST_DENIED
	default:
		return remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_NORMAL
	}
}

func (session *session) CloseWithReason(reason sessions.CloseReason) error {
	var closeErr error
	session.closeOnce.Do(func() {
		if session.transportSession == nil {
			// Legacy raw path: unchanged ordering (one wire frame, then close the
			// raw transport; the run loop's deferred cleanup releases streams).
			if payload, err := internalprotocol.EncodeSessionClosePayloadWithReason(sessionCloseReasonProto(reason)); err == nil {
				_ = session.sendFrame(0, wire.TypeSessionClose, payload)
			}
			closeErr = session.closeConnection()
			return
		}

		// Reserve the first terminal reason before touching the transport. An
		// adapter's CloseWithReason is first-wins, so the reserved value must be
		// visible to ServeSession's final transport close as well.
		reserved := session.reserveCloseReason(transport.CloseReason(reason))

		// 1. Best-effort wire SessionClose on the control stream, bounded so a
		// peer that stopped reading cannot hang shutdown.
		session.sendSessionCloseFrame(reason)

		// 2. Cancel the lifetime and release every resource binding/stream. This
		// wakes per-resource readers blocked in Recv and, when they honour ctx,
		// readers blocked in resource I/O.
		session.cancelSessionContext()
		session.releaseAllStreams()

		// 3. Close the control stream before terminating the whole Session.
		if session.control != nil {
			_ = session.control.Close()
		}

		// 4. Terminate the transport last with the reserved reason.
		closeErr = session.transportSession.CloseWithReason(reserved)

		// 5. Wait for the acceptor and resource readers with one bounded
		// deadline. The acceptor is waited first so no new reader can be added
		// while resource readers are counted.
		session.waitSessionGoroutines(resourceReaderDrainTimeout)
	})
	return closeErr
}

// reserveCloseReason records the first terminal reason for the access session.
// It is read by ServeSession's final transport close so a concurrent adapter
// close cannot overwrite an auth/revocation reason with "normal".
func (session *session) reserveCloseReason(reason transport.CloseReason) transport.CloseReason {
	session.stateMu.Lock()
	defer session.stateMu.Unlock()
	if !session.closeReasonSet {
		session.closeReason = reason
		session.closeReasonSet = true
	}
	return session.closeReason
}

func (session *session) reservedCloseReason() transport.CloseReason {
	session.stateMu.RLock()
	defer session.stateMu.RUnlock()
	if !session.closeReasonSet {
		return transport.CloseReasonNormal
	}
	return session.closeReason
}

// sendSessionCloseFrame writes the access wire SessionClose frame. Session mode
// bounds the send; the legacy raw path delegates to sendFrame unchanged.
func (session *session) sendSessionCloseFrame(reason sessions.CloseReason) {
	payload, err := internalprotocol.EncodeSessionClosePayloadWithReason(sessionCloseReasonProto(reason))
	if err != nil {
		return
	}
	if carrier, ok := session.carrier.(*muxCarrier); ok && carrier.control != nil {
		frame, err := wire.EncodeFrame(0, wire.TypeSessionClose, payload)
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), sessionCloseFrameTimeout)
		defer cancel()
		if err := carrier.control.Send(ctx, frame); err != nil && session.logger != nil {
			session.logger.Debug("access session close frame was not delivered", "error", err)
		}
		return
	}
	_ = session.sendFrame(0, wire.TypeSessionClose, payload)
}

// finishTransport closes the control stream and the transport Session with the
// reason reserved by CloseWithReason (or normal). It is idempotent and used by
// ServeSession's final cleanup after runSession already released resources.
func (session *session) finishTransport() {
	if session.transportSession == nil {
		return
	}
	reason := session.reservedCloseReason()
	if session.control != nil {
		_ = session.control.Close()
	}
	_ = session.transportSession.CloseWithReason(reason)
}

// cancelSessionContext cancels the runSession lifetime. It is used by
// CloseWithReason so request and resource work stops before the bounded wait.
func (session *session) cancelSessionContext() {
	session.stateMu.RLock()
	cancel := session.sessionCancel
	session.stateMu.RUnlock()
	if cancel != nil {
		cancel()
	}
}

func (session *session) isViewOnly() bool {
	info := session.Info()
	return info.Level == remoteauth.AccessLevelViewOnly || session.liveViewOnly.Load()
}

func (session *session) requireFullAccess() *routeError {
	if !session.isViewOnly() {
		return nil
	}
	return &routeError{apiError: &apipb.ApiError{
		Code: apipb.ApiErrorCode_API_ERROR_CODE_FORBIDDEN, Message: "session is currently in view-only mode",
	}}
}

// authorizeCommand is the single view-only admission point for api.execute.
// It mutates a desktop open to the server-enforced read-only mode instead of
// trusting the client's requested view_only flag.
func (session *session) requireManagementAccess() *routeError {
	info := session.Info()
	if info.GrantID == "" || info.Manage {
		return nil
	}
	return &routeError{apiError: &apipb.ApiError{
		Code: apipb.ApiErrorCode_API_ERROR_CODE_FORBIDDEN, Message: "session does not have access-management capability",
	}}
}

func isManagementCommand(command *apipb.CommandEnvelope) bool {
	switch command.GetCommand().(type) {
	case *apipb.CommandEnvelope_ClientAccessIdentity,
		*apipb.CommandEnvelope_ClientAccessList,
		*apipb.CommandEnvelope_ClientAccessTicketCreate,
		*apipb.CommandEnvelope_ClientAccessRevoke,
		*apipb.CommandEnvelope_ActiveSessionList,
		*apipb.CommandEnvelope_ActiveSessionSetViewOnly,
		*apipb.CommandEnvelope_ActiveSessionKick,
		*apipb.CommandEnvelope_AssistCodeCreate,
		*apipb.CommandEnvelope_AssistCodeCancel,
		*apipb.CommandEnvelope_AssistConsentList,
		*apipb.CommandEnvelope_AssistConsentDecide,
		*apipb.CommandEnvelope_RemoteStatus,
		*apipb.CommandEnvelope_RemoteLocalStatus,
		*apipb.CommandEnvelope_RemoteLocalEnable,
		*apipb.CommandEnvelope_RemoteLocalDisable,
		*apipb.CommandEnvelope_RemoteCloudStatus,
		*apipb.CommandEnvelope_RemoteCloudEnable,
		*apipb.CommandEnvelope_RemoteCloudDisable,
		*apipb.CommandEnvelope_RemoteCloudEdges,
		*apipb.CommandEnvelope_RemoteCloudPreferEdge,
		*apipb.CommandEnvelope_RemoteCloudReselectEdge:
		return true
	default:
		return false
	}
}

func (session *session) authorizeCommand(command *apipb.CommandEnvelope) *routeError {
	if !session.isViewOnly() {
		return nil
	}
	switch value := command.GetCommand().(type) {
	case *apipb.CommandEnvelope_DesktopSessionOpen:
		if value.DesktopSessionOpen != nil {
			value.DesktopSessionOpen.ViewOnly = true
		}
		return nil
	case *apipb.CommandEnvelope_DesktopSessionAnswer:
		return nil
	case *apipb.CommandEnvelope_DesktopSessionControl:
		if value.DesktopSessionControl != nil && value.DesktopSessionControl.GetViewOnly() {
			return nil
		}
		return session.requireFullAccess()
	case *apipb.CommandEnvelope_DesktopSessionClose:
		return nil
	case *apipb.CommandEnvelope_ReleaseResource, *apipb.CommandEnvelope_CancelOperation:
		return nil
	default:
		return session.requireFullAccess()
	}
}

func (session *session) isHelloAccepted() bool {
	session.stateMu.RLock()
	defer session.stateMu.RUnlock()
	return session.helloAccepted
}

func (session *session) lifetimeContext() context.Context {
	session.stateMu.RLock()
	defer session.stateMu.RUnlock()
	if session.sessionCtx != nil {
		return session.sessionCtx
	}
	return context.Background()
}

func (session *session) sendFrame(channel uint16, typ uint8, payload []byte) error {
	return session.sendFrameClass(channel, typ, payload, framePriority(typ, payload))
}

// framePriority 把 wire 帧映射到发送优先级。
//
// 这条 DataChannel 是有序单流：控制帧只能排在已入队的数据后面，所以
// 小应答（输入 ack、错误）必须走 control，文件/browser 走 bulk 更早让路，
// 屏幕/PTY 维持 normal。这样一次屏幕突发不会把按键回显压到几秒之后。
func framePriority(typ uint8, payload []byte) datachannel.Priority {
	switch typ {
	case wire.TypeFileData, wire.TypeBrowserData, wire.TypeFileAck:
		return datachannel.PriorityBulk
	case wire.TypePTYOutput, wire.TypeEvent:
		return datachannel.PriorityNormal
	case wire.TypeDesktopVideo:
		return datachannel.PriorityMedia
	case wire.TypeResponse:
		// 输入应答和大多数控制应答都很小；屏幕 delta 通常更大，走 normal。
		if len(payload) <= 8<<10 {
			return datachannel.PriorityControl
		}
		return datachannel.PriorityNormal
	default:
		// ready/closed/sync-lost/error 等流控帧必须尽快送达。
		return datachannel.PriorityControl
	}
}

type priorityTransport interface {
	SendWithPriority([]byte, datachannel.Priority) error
}

func (session *session) sendFrameClass(channel uint16, typ uint8, payload []byte, priority datachannel.Priority) error {
	carrier := session.activeCarrier()
	if carrier == nil {
		return errors.New("access/server: session has no transport carrier")
	}
	return carrier.SendFrameClass(channel, typ, payload, priority)
}

// activeCarrier resolves the send path lazily so tests and internal callers that
// construct &session{conn: ...} directly keep the legacy behavior unchanged.
func (session *session) activeCarrier() sessionCarrier {
	if session.carrier != nil {
		return session.carrier
	}
	if session.conn != nil {
		return &legacyCarrier{conn: session.conn}
	}
	return nil
}

func (session *session) outboundBuffered() uint64 {
	if carrier := session.activeCarrier(); carrier != nil {
		return carrier.OutboundBuffered()
	}
	return 0
}

// closeConnection terminates the underlying transport for protocol faults. The
// legacy path closes the raw transport exactly as before; Session mode closes
// the whole transport.Session (all streams and media).
func (session *session) closeConnection() error {
	if session.conn != nil {
		return session.conn.Close()
	}
	if session.transportSession != nil {
		return session.transportSession.Close()
	}
	if carrier := session.carrier; carrier != nil {
		return carrier.Close()
	}
	return nil
}

func (session *session) sendError(id uint64, code int, message string) error {
	payload, err := internalprotocol.EncodeErrorPayload(internalprotocol.ErrorMessage{
		ID:    id,
		Error: internalprotocol.ProtocolError{Code: code, Message: message},
	})
	if err != nil {
		return err
	}
	return session.sendFrame(0, wire.TypeError, payload)
}

func (session *session) sendStreamError(channel uint16, code int, message string) error {
	payload, err := internalprotocol.EncodeErrorPayload(internalprotocol.ErrorMessage{Error: internalprotocol.ProtocolError{Code: code, Message: message}})
	if err != nil {
		return err
	}
	return session.sendFrame(channel, wire.TypeError, payload)
}

// providerErrorResult 把 provider/路由 Go error 映射为带 correlation 的 typed envelope。
// 错误码沿用公共 ApiErrorCode，不新增客户端可见错误码。
func providerErrorResult(command *apipb.CommandEnvelope, err error) *apipb.ResultEnvelope {
	if command == nil {
		command = &apipb.CommandEnvelope{}
	}
	requestContext := command.GetContext()
	result := &apipb.ResultEnvelope{
		RequestId:     requestContext.GetRequestId(),
		OriginSession: cloneSessionStamp(requestContext.GetSession()),
	}
	var routeErr *routeError
	if errors.As(err, &routeErr) {
		result.Result = &apipb.ResultEnvelope_Error{Error: routeErr.apiError}
		return result
	}
	apiError := &apipb.ApiError{Code: apipb.ApiErrorCode_API_ERROR_CODE_UNAVAILABLE, Message: "terminal provider is unavailable", Retryable: true}
	var codedErr *terminalprovider.CodedError
	switch {
	case errors.As(err, &codedErr):
		apiError = apiErrorFromCodedError(codedErr)
	case errors.Is(err, errUnsupportedCommand):
		apiError = &apipb.ApiError{Code: apipb.ApiErrorCode_API_ERROR_CODE_INVALID_REQUEST, Message: err.Error()}
	case errors.Is(err, terminalprovider.ErrNotFound):
		apiError = &apipb.ApiError{Code: apipb.ApiErrorCode_API_ERROR_CODE_NOT_FOUND, Message: err.Error()}
	case errors.Is(err, terminalprovider.ErrConflict):
		apiError = &apipb.ApiError{Code: apipb.ApiErrorCode_API_ERROR_CODE_CONFLICT, Message: err.Error()}
	case errors.Is(err, terminalprovider.ErrUnavailable):
		apiError = &apipb.ApiError{Code: apipb.ApiErrorCode_API_ERROR_CODE_UNAVAILABLE, Message: err.Error(), Retryable: true}
	case errors.Is(err, terminalprovider.ErrUnsupported):
		apiError.Message = "terminal provider capability is unsupported"
	case errors.Is(err, context.Canceled):
		apiError = &apipb.ApiError{Code: apipb.ApiErrorCode_API_ERROR_CODE_CANCELLED, Message: "request was cancelled"}
	default:
		apiError.Message = err.Error()
	}
	var requestErr *internalprotocol.RequestError
	if errors.As(err, &requestErr) {
		apiError = apiErrorFromRequestError(requestErr)
	}
	result.Result = &apipb.ResultEnvelope_Error{Error: apiError}
	return result
}

// apiErrorFromCodedError 复刻 legacy passthrough 的 wire code 映射：
// 客户端可见 ApiErrorCode 不变，只换运输路径。
func apiErrorFromCodedError(codedErr *terminalprovider.CodedError) *apipb.ApiError {
	apiError := &apipb.ApiError{Message: codedErr.Message}
	switch codedErr.Code {
	case providerproto.ErrorBadRequest:
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_INVALID_REQUEST
	case providerproto.ErrorForbidden:
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_FORBIDDEN
	case providerproto.ErrorNotFound:
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_NOT_FOUND
	case providerproto.ErrorConflict:
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_CONFLICT
	case providerproto.ErrorStaleResource:
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_STALE_RESOURCE
	case providerproto.ErrorExhausted:
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_RESOURCE_EXHAUSTED
		apiError.Retryable = true
	case providerproto.ErrorUnavailable:
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_UNAVAILABLE
		apiError.Retryable = true
	default:
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_INTERNAL
	}
	return apiError
}

// routeError 是 access-local handler 返回的 typed command 错误。
// 它已经带有最终 ApiError，不再经过 provider 错误分类。
type routeError struct {
	apiError *apipb.ApiError
}

func (err *routeError) Error() string {
	if err == nil || err.apiError == nil {
		return "access route error"
	}
	return err.apiError.GetMessage()
}

func cloneSessionStamp(stamp *apipb.EndpointSessionStamp) *apipb.EndpointSessionStamp {
	if stamp == nil {
		return nil
	}
	return proto.Clone(stamp).(*apipb.EndpointSessionStamp)
}

func apiErrorFromRequestError(err *internalprotocol.RequestError) *apipb.ApiError {
	apiError := &apipb.ApiError{Message: err.Message}
	switch err.Code {
	case protocolErrorBadRequest:
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_INVALID_REQUEST
	case protocolErrorForbidden:
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_FORBIDDEN
	case protocolErrorNotFound:
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_NOT_FOUND
	case protocolErrorExhausted:
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_RESOURCE_EXHAUSTED
		apiError.Retryable = true
	case protocolErrorUnavailable:
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_UNAVAILABLE
		apiError.Retryable = true
	default:
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_INTERNAL
	}
	return apiError
}
