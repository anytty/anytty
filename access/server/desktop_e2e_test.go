package server_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anytty/anytty/access/desktop"
	"github.com/anytty/anytty/access/desktop/endpointhost"
	clientendpoint "github.com/anytty/anytty/access/engine/endpoint"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	terminalprovider "github.com/anytty/anytty/access/provider/terminal"
	accessserver "github.com/anytty/anytty/access/server"
	"github.com/anytty/anytty/access/sessions"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
)

type desktopE2EMedia struct {
	frames chan transport.MediaFrame
	closed chan struct{}
	once   sync.Once
}

func newDesktopE2EMedia() *desktopE2EMedia {
	return &desktopE2EMedia{frames: make(chan transport.MediaFrame, 64), closed: make(chan struct{})}
}

func (media *desktopE2EMedia) SendFrame(ctx context.Context, frame transport.MediaFrame) error {
	select {
	case media.frames <- frame:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-media.closed:
		return transport.ErrStreamClosed
	}
}

func (*desktopE2EMedia) RecvFrame(context.Context) (transport.MediaFrame, error) {
	return transport.MediaFrame{}, transport.ErrMediaUnsupported
}

func (*desktopE2EMedia) RequestKeyframe()            {}
func (*desktopE2EMedia) SetBitrate(int64)            {}
func (*desktopE2EMedia) OnTargetBitrate(func(int64)) {}
func (*desktopE2EMedia) OnBackpressure(func(bool))   {}
func (*desktopE2EMedia) Stats() transport.MediaStats { return transport.MediaStats{} }
func (media *desktopE2EMedia) Close() error {
	media.once.Do(func() { close(media.closed) })
	return nil
}

type desktopE2ESession struct {
	transport.Session
	media transport.MediaSession
}

func (session *desktopE2ESession) AcceptMedia(context.Context) (transport.MediaSession, error) {
	return session.media, nil
}

type fakeDesktopService struct {
	mu                sync.Mutex
	opened            []desktop.OpenRequest
	session           *fakeDesktopSession
	openErr           error
	started           bool
	viewOnly          bool
	displays          []desktop.DisplayInfo
	selectedDisplayID uint32
}

func (service *fakeDesktopService) Open(_ context.Context, request desktop.OpenRequest, _ desktop.MediaSink) (desktop.EndpointSession, desktop.OpenResult, error) {
	service.mu.Lock()
	defer service.mu.Unlock()
	service.opened = append(service.opened, request)
	if service.openErr != nil {
		return nil, desktop.OpenResult{}, service.openErr
	}
	service.session = &fakeDesktopSession{service: service, done: make(chan struct{})}
	return service.session, desktop.OpenResult{
		Width:             1280,
		Height:            832,
		ViewOnly:          request.ViewOnly,
		Displays:          append([]desktop.DisplayInfo(nil), service.displays...),
		SelectedDisplayID: service.selectedDisplayID,
	}, nil
}

type fakeDesktopSession struct {
	service  *fakeDesktopService
	done     chan struct{}
	closeOne sync.Once
}

func (session *fakeDesktopSession) Start(context.Context) error {
	session.service.mu.Lock()
	session.service.started = true
	session.service.mu.Unlock()
	return nil
}

func (session *fakeDesktopSession) SetViewOnly(viewOnly bool) error {
	session.service.mu.Lock()
	session.service.viewOnly = viewOnly
	session.service.mu.Unlock()
	return nil
}

func (session *fakeDesktopSession) Done() <-chan struct{} { return session.done }

func (session *fakeDesktopSession) Close() error {
	session.closeOne.Do(func() { close(session.done) })
	return nil
}

func newDesktopTestAccessServer(t *testing.T, desktopService desktop.EndpointService, registry *sessions.Registry) *accessserver.Server {
	t.Helper()
	server, err := accessserver.New(accessserver.Config{
		Socket:  filepath.Join(t.TempDir(), "unused.sock"),
		Tracker: registry,
		Desktop: desktopService,
		Provider: func(context.Context) (terminalprovider.Provider, error) {
			return nil, errors.New("terminal provider is not used by desktop tests")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return server
}

func openDesktopTestApplication(t *testing.T, server *accessserver.Server, registry *sessions.Registry, grantID string) (*clientruntime.ApplicationSession, *internalprotocol.Client, *sessions.Registry, <-chan error, func()) {
	t.Helper()
	application, client, sessionsRegistry, done, cleanup, _ := openDesktopTestApplicationWithMedia(t, server, registry, grantID)
	return application, client, sessionsRegistry, done, cleanup
}

func openDesktopTestApplicationWithMedia(t *testing.T, server *accessserver.Server, registry *sessions.Registry, grantID string) (*clientruntime.ApplicationSession, *internalprotocol.Client, *sessions.Registry, <-chan error, func(), *desktopE2EMedia) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ctx = sessions.WithRemoteSessionInfo(ctx, sessions.RemoteSessionInfo{
		GrantID: grantID, ExpiresAt: time.Now().Add(time.Hour),
	})
	client, serverSession := newMemorySessionAccessClient(t, ctx, "desktop-e2e")
	media := newDesktopE2EMedia()
	serverSession = &desktopE2ESession{Session: serverSession, media: media}
	done := make(chan error, 1)
	go func() { done <- server.ServeSession(ctx, serverSession) }()
	if err := client.Hello(ctx, internalprotocol.Hello{Version: wire.Version, Client: "desktop-e2e"}); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		cancel()
		_ = client.Close()
		_ = media.Close()
	}
	t.Cleanup(cleanup)
	application, err := clientruntime.NewApplicationSession(clientruntime.EndpointSessionStamp{
		EndpointID: clientendpoint.EndpointID("local"),
		RouteID:    clientendpoint.RouteID("access-desktop-test"),
		Generation: 1,
	}, client)
	if err != nil {
		t.Fatal(err)
	}
	return application, client, registry, done, cleanup, media
}

func TestDesktopSignalingOverAccessSessionAndGrantRevoke(t *testing.T) {
	t.Parallel()
	service := &fakeDesktopService{}
	registry := sessions.NewRegistry()
	t.Cleanup(registry.CloseAll)
	server := newDesktopTestAccessServer(t, service, registry)
	application, _, _, sessionDone, _ := openDesktopTestApplication(t, server, registry, "grant-desktop")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	opened, err := application.DesktopSessionOpen(ctx, &apipb.DesktopSessionOpenCommand{ViewOnly: true})
	if err != nil {
		t.Fatalf("desktop session open: %v", err)
	}
	if opened.GetResource().GetKind() != apipb.ResourceKind_RESOURCE_KIND_DESKTOP_SESSION {
		t.Fatalf("resource kind = %s", opened.GetResource().GetKind())
	}
	if len(opened.GetResource().GetOpaqueToken()) == 0 || opened.GetOffer() != "" || opened.GetWidth() != 1280 || opened.GetHeight() != 832 || !opened.GetViewOnly() {
		t.Fatalf("desktop open result = %+v", opened)
	}
	if len(service.opened) != 1 || !service.opened[0].ViewOnly {
		t.Fatalf("desktop service open requests = %+v", service.opened)
	}

	if err := application.DesktopSessionAnswer(ctx, &apipb.DesktopSessionAnswerCommand{
		Resource: opened.GetResource(), Answer: "v=0\r\nanswer",
	}); err != nil {
		t.Fatalf("desktop session answer: %v", err)
	}
	service.mu.Lock()
	started := service.started
	service.mu.Unlock()
	if !started {
		t.Fatal("desktop session was not started")
	}

	if err := application.DesktopSessionControl(ctx, &apipb.DesktopSessionControlCommand{
		Resource: opened.GetResource(), ViewOnly: false,
	}); err != nil {
		t.Fatalf("desktop session control: %v", err)
	}
	service.mu.Lock()
	viewOnly := service.viewOnly
	service.mu.Unlock()
	if viewOnly {
		t.Fatal("desktop control command did not reach the endpoint")
	}

	if closed := registry.CloseGrant("grant-desktop"); closed != 1 {
		t.Fatalf("CloseGrant closed %d access sessions, want 1", closed)
	}
	select {
	case <-sessionDone:
	case <-time.After(5 * time.Second):
		t.Fatal("access session did not stop after grant revoke")
	}
	service.mu.Lock()
	session := service.session
	service.mu.Unlock()
	if session == nil {
		t.Fatal("desktop session was not opened")
	}
	select {
	case <-session.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("desktop peer was not closed after grant revoke")
	}
}

func TestActiveSessionProjectionTracksDesktopLifecycle(t *testing.T) {
	t.Parallel()
	service := &fakeDesktopService{}
	registry := sessions.NewRegistry()
	t.Cleanup(registry.CloseAll)
	server := newDesktopTestAccessServer(t, service, registry)
	application, _, _, _, _ := openDesktopTestApplication(t, server, registry, "grant-desktop-projection")
	events, unsubscribe := registry.Subscribe()
	defer unsubscribe()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	opened, err := application.DesktopSessionOpen(ctx, &apipb.DesktopSessionOpenCommand{})
	if err != nil {
		t.Fatalf("desktop session open: %v", err)
	}
	waitDesktopActiveEvent(t, events, true)
	if active := registry.ListActive(); len(active) != 1 || !active[0].DesktopActive {
		t.Fatalf("active sessions after open = %+v", active)
	}

	if err := application.DesktopSessionClose(ctx, &apipb.DesktopSessionCloseCommand{Resource: opened.GetResource()}); err != nil {
		t.Fatalf("desktop session close: %v", err)
	}
	waitDesktopActiveEvent(t, events, false)
	if active := registry.ListActive(); len(active) != 1 || active[0].DesktopActive {
		t.Fatalf("active sessions after close = %+v", active)
	}

	if _, err := application.DesktopSessionOpen(ctx, &apipb.DesktopSessionOpenCommand{}); err != nil {
		t.Fatalf("second desktop session open: %v", err)
	}
	waitDesktopActiveEvent(t, events, true)
	if closed := registry.CloseGrant("grant-desktop-projection"); closed != 1 {
		t.Fatalf("CloseGrant closed %d sessions", closed)
	}
	waitDesktopActiveEvent(t, events, false)
	if active := registry.ListActive(); len(active) != 0 {
		t.Fatalf("active sessions after revoke = %+v", active)
	}
}

func waitDesktopActiveEvent(t *testing.T, events <-chan sessions.ActiveSessionEvent, want bool) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case event := <-events:
			if event.Session.DesktopActive == want {
				return
			}
		case <-deadline:
			t.Fatalf("timed out waiting for desktop_active=%t event", want)
		}
	}
}

func TestDesktopDisplayCatalogRoundTripsThroughAccessSession(t *testing.T) {
	t.Parallel()
	service := &fakeDesktopService{
		displays: []desktop.DisplayInfo{
			{
				ID: 7, Name: "Studio Display", X: -2560, Y: 0,
				Width: 2560, Height: 1440, PixelWidth: 5120, PixelHeight: 2880,
				Scale: 2,
			},
			{
				ID: 1, Name: "Built-in", Width: 1710, Height: 1112,
				PixelWidth: 3420, PixelHeight: 2224, Primary: true, Scale: 2,
			},
		},
		selectedDisplayID: 7,
	}
	registry := sessions.NewRegistry()
	t.Cleanup(registry.CloseAll)
	server := newDesktopTestAccessServer(t, service, registry)
	application, _, _, _, _ := openDesktopTestApplication(t, server, registry, "grant-desktop-displays")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	opened, err := application.DesktopSessionOpen(ctx, &apipb.DesktopSessionOpenCommand{
		DisplayId: 7,
		Width:     1600,
		Height:    900,
	})
	if err != nil {
		t.Fatalf("desktop session open: %v", err)
	}
	if opened.GetSelectedDisplayId() != 7 {
		t.Fatalf("selected display = %d, want 7", opened.GetSelectedDisplayId())
	}
	if len(opened.GetDisplays()) != 2 {
		t.Fatalf("display catalog = %+v", opened.GetDisplays())
	}
	display := opened.GetDisplays()[0]
	if display.GetId() != 7 || display.GetName() != "Studio Display" ||
		display.GetX() != -2560 || display.GetPixelWidth() != 5120 || display.GetScale() != 2 {
		t.Fatalf("display info = %+v", display)
	}
	service.mu.Lock()
	openedRequests := append([]desktop.OpenRequest(nil), service.opened...)
	service.mu.Unlock()
	if len(openedRequests) != 1 || openedRequests[0].DisplayID != 7 {
		t.Fatalf("endpoint open requests = %+v", openedRequests)
	}
}

func TestDesktopCommandsFailClosedWithoutEndpointService(t *testing.T) {
	t.Parallel()
	registry := sessions.NewRegistry()
	t.Cleanup(registry.CloseAll)
	server := newDesktopTestAccessServer(t, nil, registry)
	application, _, _, _, _ := openDesktopTestApplication(t, server, registry, "grant-desktop-denied")

	_, err := application.DesktopSessionOpen(context.Background(), &apipb.DesktopSessionOpenCommand{})
	if err == nil || clientruntime.CodeOf(err) != clientruntime.ErrorUnavailable {
		t.Fatalf("desktop open without endpoint service error = %v, want unavailable", err)
	}
}

func TestDesktopResourceTokenMustBelongToCurrentSession(t *testing.T) {
	t.Parallel()
	service := &fakeDesktopService{}
	registry := sessions.NewRegistry()
	t.Cleanup(registry.CloseAll)
	server := newDesktopTestAccessServer(t, service, registry)
	application, _, _, _, _ := openDesktopTestApplication(t, server, registry, "grant-desktop-stale")

	err := application.DesktopSessionAnswer(context.Background(), &apipb.DesktopSessionAnswerCommand{
		Resource: &apipb.ResourceHandle{
			OpaqueToken: []byte("missing"),
			Kind:        apipb.ResourceKind_RESOURCE_KIND_DESKTOP_SESSION,
			Session:     application.ProtoStamp(),
			Generation:  1,
		},
		Answer: "v=0\r\nanswer",
	})
	if err == nil || clientruntime.CodeOf(err) != clientruntime.ErrorNotFound {
		t.Fatalf("unknown desktop resource error = %v, want not_found", err)
	}
	if len(service.opened) != 0 {
		t.Fatalf("unknown token opened a desktop session: %+v", service.opened)
	}
}

func TestDesktopResourceValidationRejectsWrongSession(t *testing.T) {
	t.Parallel()
	service := &fakeDesktopService{}
	registry := sessions.NewRegistry()
	t.Cleanup(registry.CloseAll)
	server := newDesktopTestAccessServer(t, service, registry)
	application, _, _, _, _ := openDesktopTestApplication(t, server, registry, "grant-desktop-validation")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	opened, err := application.DesktopSessionOpen(ctx, &apipb.DesktopSessionOpenCommand{})
	if err != nil {
		t.Fatal(err)
	}
	opened.GetResource().Session.Generation = 99
	err = application.DesktopSessionAnswer(ctx, &apipb.DesktopSessionAnswerCommand{
		Resource: opened.GetResource(), Answer: "v=0\r\nanswer",
	})
	if err == nil || clientruntime.CodeOf(err) != clientruntime.ErrorInvalidRequest {
		t.Fatalf("wrong-session desktop resource error = %v, want invalid_request", err)
	}
}

func TestDesktopSignalingStreamsRealEndpointVideo(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	encoder := "libx264"
	if runtime.GOOS == "darwin" {
		encoder = "h264_videotoolbox"
	}
	if err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-h", "encoder="+encoder).Run(); err != nil {
		t.Skipf("ffmpeg encoder %s is unavailable", encoder)
	}

	endpoint, err := endpointhost.New(endpointhost.Config{
		Source: "test", Width: 320, Height: 180, FPS: 30, Inject: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = endpoint.Close() }()
	registry := sessions.NewRegistry()
	t.Cleanup(registry.CloseAll)
	server := newDesktopTestAccessServer(t, endpoint, registry)
	application, client, _, _, _, media := openDesktopTestApplicationWithMedia(t, server, registry, "grant-desktop-video")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	opened, err := application.DesktopSessionOpen(ctx, &apipb.DesktopSessionOpenCommand{})
	if err != nil {
		t.Fatalf("desktop session open: %v", err)
	}
	token := opened.GetResource().GetOpaqueToken()
	if len(token) < 2 {
		t.Fatal("desktop resource token is missing its channel")
	}
	channel := binary.BigEndian.Uint16(token[:2])
	if err := client.SendDesktopFrame(channel, wire.TypeDesktopReady, nil); err != nil {
		t.Fatalf("desktop ready: %v", err)
	}
	for {
		select {
		case <-ctx.Done():
			t.Fatal("timed out waiting for desktop video")
		case frame, ok := <-media.frames:
			if !ok {
				t.Fatal("desktop media session closed before video")
			}
			if frame.Track != transport.MediaTrackVideo {
				continue
			}
			if len(frame.Data) == 0 {
				t.Fatal("endpoint streamed an empty H.264 frame")
			}
			if !bytes.Contains(frame.Data, []byte{0, 0, 1}) {
				t.Fatalf("endpoint frame has no Annex-B start code: %x", frame.Data[:min(len(frame.Data), 16)])
			}
			return
		}
	}
}

func TestDesktopReleaseResourceClosesPeer(t *testing.T) {
	t.Parallel()
	service := &fakeDesktopService{}
	registry := sessions.NewRegistry()
	t.Cleanup(registry.CloseAll)
	server := newDesktopTestAccessServer(t, service, registry)
	application, _, _, _, _ := openDesktopTestApplication(t, server, registry, "grant-desktop-release")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	opened, err := application.DesktopSessionOpen(ctx, &apipb.DesktopSessionOpenCommand{})
	if err != nil {
		t.Fatal(err)
	}
	if err := application.ReleaseResource(ctx, &apipb.ReleaseResourceCommand{Resource: opened.GetResource()}); err != nil {
		t.Fatalf("release desktop resource: %v", err)
	}
	service.mu.Lock()
	session := service.session
	service.mu.Unlock()
	select {
	case <-session.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("releasing the resource did not close the desktop peer")
	}
}

func openDesktopTestApplicationWithInfo(t *testing.T, server *accessserver.Server, info sessions.RemoteSessionInfo) *clientruntime.ApplicationSession {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	if info.ExpiresAt.IsZero() {
		info.ExpiresAt = time.Now().Add(time.Hour)
	}
	ctx = sessions.WithRemoteSessionInfo(ctx, info)
	client, serverSession := newMemorySessionAccessClient(t, ctx, "desktop-e2e-info")
	media := newDesktopE2EMedia()
	serverSession = &desktopE2ESession{Session: serverSession, media: media}
	go func() { _ = server.ServeSession(ctx, serverSession) }()
	if err := client.Hello(ctx, internalprotocol.Hello{Version: wire.Version, Client: "desktop-e2e-info"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		_ = client.Close()
		_ = media.Close()
	})
	application, err := clientruntime.NewApplicationSession(clientruntime.EndpointSessionStamp{
		EndpointID: clientendpoint.EndpointID("local"),
		RouteID:    clientendpoint.RouteID("access-desktop-test"),
		Generation: 1,
	}, client)
	if err != nil {
		t.Fatal(err)
	}
	return application
}

func TestDesktopSessionPreemptsStaleOwnerAndBlocksEphemeralGuest(t *testing.T) {
	t.Parallel()
	host, err := endpointhost.New(endpointhost.Config{
		Source: "test", Width: 320, Height: 180, FPS: 30, Inject: false,
		CaptureCommand: func(int, int, int, int) *exec.Cmd {
			return exec.Command("true")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Close() })

	registry := sessions.NewRegistry()
	t.Cleanup(registry.CloseAll)
	server := newDesktopTestAccessServer(t, host, registry)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 1. Owner opens desktop on session 1 (simulating a connection that later
	// drops abruptly while still half-open on the server).
	ownerFirst := openDesktopTestApplicationWithInfo(t, server, sessions.RemoteSessionInfo{
		SessionID:   "owner-session-1",
		GrantID:     "grant-owner-phone",
		PrincipalID: "principal-owner-phone",
		Level:       remoteauth.AccessLevelFull,
		Mode:        remoteauth.GrantModePersistent,
	})
	if _, err := ownerFirst.DesktopSessionOpen(ctx, &apipb.DesktopSessionOpenCommand{}); err != nil {
		t.Fatalf("first owner desktop open: %v", err)
	}

	// 2. Same owner reconnects on a new session BEFORE session 1 times out.
	// It must preempt the stale binding cleanly instead of failing with ErrEndpointBusy.
	ownerReconnect := openDesktopTestApplicationWithInfo(t, server, sessions.RemoteSessionInfo{
		SessionID:   "owner-session-2",
		GrantID:     "grant-owner-phone",
		PrincipalID: "principal-owner-phone",
		Level:       remoteauth.AccessLevelFull,
		Mode:        remoteauth.GrantModePersistent,
	})
	if _, err := ownerReconnect.DesktopSessionOpen(ctx, &apipb.DesktopSessionOpenCommand{}); err != nil {
		t.Fatalf("reconnecting owner desktop open should preempt stale binding, got: %v", err)
	}

	// 3. Another persistent full-access owner device (e.g. second phone) may
	// also take over the desktop cleanly.
	ownerSecondDevice := openDesktopTestApplicationWithInfo(t, server, sessions.RemoteSessionInfo{
		SessionID:   "owner-session-3",
		GrantID:     "grant-owner-tablet",
		PrincipalID: "principal-owner-tablet",
		Level:       remoteauth.AccessLevelFull,
		Mode:        remoteauth.GrantModePersistent,
	})
	if _, err := ownerSecondDevice.DesktopSessionOpen(ctx, &apipb.DesktopSessionOpenCommand{}); err != nil {
		t.Fatalf("second full-access owner desktop open should preempt cleanly, got: %v", err)
	}

	// 4. An ephemeral view-only assist guest must NOT displace an active
	// owner's desktop session and still receives the busy conflict error.
	assistGuest := openDesktopTestApplicationWithInfo(t, server, sessions.RemoteSessionInfo{
		SessionID:   "assist-session-1",
		GrantID:     "grant-assist-guest",
		PrincipalID: "principal-assist-guest",
		Level:       remoteauth.AccessLevelViewOnly,
		Mode:        remoteauth.GrantModeEphemeral,
	})
	if _, err := assistGuest.DesktopSessionOpen(ctx, &apipb.DesktopSessionOpenCommand{ViewOnly: true}); err == nil {
		t.Fatal("ephemeral view-only guest unexpectedly displaced active owner desktop session")
	} else if !strings.Contains(err.Error(), "endpoint already has an active desktop session") {
		t.Fatalf("guest error = %v, want active desktop session conflict", err)
	}
}
