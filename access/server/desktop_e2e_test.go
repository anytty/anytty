package server_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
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
	"github.com/anytty/anytty/shared/transport/memory"
)

type fakeDesktopService struct {
	mu                sync.Mutex
	opened            []desktop.EndpointOpenRequest
	session           *fakeDesktopSession
	openErr           error
	answer            string
	viewOnly          bool
	displays          []desktop.DisplayInfo
	selectedDisplayID uint32
}

func (service *fakeDesktopService) Open(_ context.Context, request desktop.EndpointOpenRequest) (desktop.EndpointSession, desktop.EndpointOffer, error) {
	service.mu.Lock()
	defer service.mu.Unlock()
	service.opened = append(service.opened, request)
	if service.openErr != nil {
		return nil, desktop.EndpointOffer{}, service.openErr
	}
	service.session = &fakeDesktopSession{service: service, done: make(chan struct{})}
	return service.session, desktop.EndpointOffer{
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

func (session *fakeDesktopSession) SetAnswer(_ context.Context, answer string) error {
	session.service.mu.Lock()
	session.service.answer = answer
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
	clientTransport, serverTransport := memory.NewPair()
	ctx, cancel := context.WithCancel(context.Background())
	ctx = sessions.WithRemoteSessionInfo(ctx, sessions.RemoteSessionInfo{
		GrantID: grantID, ExpiresAt: time.Now().Add(time.Hour),
	})
	done := make(chan error, 1)
	go func() { done <- server.ServeTransport(ctx, serverTransport) }()
	client := internalprotocol.NewClient(clientTransport)
	cleanup := func() {
		cancel()
		_ = client.Close()
	}
	t.Cleanup(cleanup)
	if err := client.Hello(ctx, internalprotocol.Hello{Version: wire.Version, Client: "desktop-e2e"}); err != nil {
		t.Fatal(err)
	}
	application, err := clientruntime.NewApplicationSession(clientruntime.EndpointSessionStamp{
		EndpointID: clientendpoint.EndpointID("local"),
		RouteID:    clientendpoint.RouteID("access-desktop-test"),
		Generation: 1,
	}, client)
	if err != nil {
		t.Fatal(err)
	}
	return application, client, registry, done, cleanup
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
	answer := service.answer
	service.mu.Unlock()
	if answer != "v=0\r\nanswer" {
		t.Fatalf("endpoint received answer %q", answer)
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
	openedRequests := append([]desktop.EndpointOpenRequest(nil), service.opened...)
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
	application, client, _, _, _ := openDesktopTestApplication(t, server, registry, "grant-desktop-video")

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
	frames, stop := client.Stream(channel)
	defer stop()
	if err := client.SendDesktopFrame(channel, wire.TypeDesktopReady, nil); err != nil {
		t.Fatalf("desktop ready: %v", err)
	}
	for {
		select {
		case <-ctx.Done():
			t.Fatal("timed out waiting for desktop video")
		case frame, ok := <-frames:
			if !ok {
				t.Fatal("desktop stream closed before video")
			}
			switch frame.Type {
			case wire.TypeDesktopVideo:
				if len(frame.Payload) == 0 {
					t.Fatal("endpoint streamed an empty H.264 frame")
				}
				if !bytes.Contains(frame.Payload, []byte{0, 0, 1}) {
					t.Fatalf("endpoint frame has no Annex-B start code: %x", frame.Payload[:min(len(frame.Payload), 16)])
				}
				return
			case wire.TypeDesktopControl:
				continue
			default:
				t.Fatalf("unexpected desktop frame type %d", frame.Type)
			}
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
