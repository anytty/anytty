package server

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/anytty/anytty/access/desktop"
	apimapping "github.com/anytty/anytty/api_mapping"
	"github.com/anytty/anytty/proto/access/apipb"
)

// desktopResource is the access-session binding for one endpoint desktop peer.
// It deliberately accepts no stream frames: SDP/control travel as typed
// commands and input travels on the desktop peer's own data channel.
type desktopResource struct {
	session desktop.EndpointSession
}

func (resource *desktopResource) HandleFrame(context.Context, uint8, []byte) (bool, error) {
	return false, errors.New("desktop session does not accept access stream frames")
}

func (resource *desktopResource) Done() <-chan struct{} {
	return resource.session.Done()
}

func (resource *desktopResource) Close() error {
	return resource.session.Close()
}

// executeDesktop routes the authenticated desktop signaling commands to the
// endpoint-owned Pion service. Resource release, access session end and grant
// revocation all close the desktop peer through the normal stream binding
// lifecycle.
func (session *session) executeDesktop(ctx context.Context, command *apipb.CommandEnvelope) (*apipb.ResultEnvelope, error) {
	if err := apimapping.ValidateDesktopCommand(command); err != nil {
		return nil, &routeError{apiError: apimapping.ErrorToProto(err, false)}
	}
	service := session.server.cfg.Desktop
	if service == nil {
		return nil, desktopRouteError(desktop.ErrEndpointUnavailable)
	}
	switch value := command.GetCommand().(type) {
	case *apipb.CommandEnvelope_DesktopSessionOpen:
		return session.openDesktop(ctx, service, command, value.DesktopSessionOpen)
	case *apipb.CommandEnvelope_DesktopSessionAnswer:
		binding, resource, err := session.desktopBinding(value.DesktopSessionAnswer.GetResource().GetOpaqueToken())
		if err != nil {
			return nil, err
		}
		if err := resource.session.SetAnswer(ctx, value.DesktopSessionAnswer.GetAnswer()); err != nil {
			session.retireBinding(binding)
			return nil, desktopRouteError(err)
		}
		return acknowledgeEnvelope(command), nil
	case *apipb.CommandEnvelope_DesktopSessionControl:
		_, resource, err := session.desktopBinding(value.DesktopSessionControl.GetResource().GetOpaqueToken())
		if err != nil {
			return nil, err
		}
		if err := resource.session.SetViewOnly(value.DesktopSessionControl.GetViewOnly()); err != nil {
			return nil, desktopRouteError(err)
		}
		return acknowledgeEnvelope(command), nil
	case *apipb.CommandEnvelope_DesktopSessionClose:
		binding, _, err := session.desktopBinding(value.DesktopSessionClose.GetResource().GetOpaqueToken())
		if err != nil {
			return nil, err
		}
		session.retireBinding(binding)
		return acknowledgeEnvelope(command), nil
	default:
		return nil, errUnsupportedCommand
	}
}

func (session *session) openDesktop(
	ctx context.Context,
	service desktop.EndpointService,
	command *apipb.CommandEnvelope,
	open *apipb.DesktopSessionOpenCommand,
) (*apipb.ResultEnvelope, error) {
	resource, offer, err := service.Open(ctx, desktop.EndpointOpenRequest{
		ViewOnly:    open.GetViewOnly(),
		Width:       int(open.GetWidth()),
		Height:      int(open.GetHeight()),
		FPS:         int(open.GetFps()),
		BitrateKbps: int(open.GetBitrateKbps()),
		Codecs:      append([]string(nil), open.GetCodecs()...),
		DisplayID:   open.GetDisplayId(),
	})
	if err != nil {
		return nil, desktopRouteError(err)
	}
	channel, err := session.allocateLocalChannel()
	if err != nil {
		_ = resource.Close()
		return nil, &routeError{apiError: &apipb.ApiError{
			Code: apipb.ApiErrorCode_API_ERROR_CODE_RESOURCE_EXHAUSTED, Message: err.Error(), Retryable: true,
		}}
	}
	token := make([]byte, accessTokenBytes)
	if _, err := rand.Read(token); err != nil {
		_ = resource.Close()
		session.releaseLocalChannel(channel)
		return nil, desktopRouteError(fmt.Errorf("allocate desktop resource token: %w", err))
	}
	binary.BigEndian.PutUint16(token[:2], channel)
	session.registerLocalBinding(apipb.ResourceKind_RESOURCE_KIND_DESKTOP_SESSION, token, channel, "", &desktopResource{session: resource})

	envelope := newResultEnvelope(command)
	envelope.Result = &apipb.ResultEnvelope_DesktopSessionOpen{DesktopSessionOpen: &apipb.DesktopSessionOpenResult{
		Resource: &apipb.ResourceHandle{
			OpaqueToken: append([]byte(nil), token...),
			Kind:        apipb.ResourceKind_RESOURCE_KIND_DESKTOP_SESSION,
			Session:     cloneSessionStamp(command.GetContext().GetSession()),
			Generation:  1,
		},
		Offer:             offer.SDP,
		Width:             uint32(offer.Width),
		Height:            uint32(offer.Height),
		ViewOnly:          offer.ViewOnly,
		Codec:             offer.Codec,
		Displays:          desktopDisplayInfos(offer.Displays),
		SelectedDisplayId: offer.SelectedDisplayID,
	}}
	return envelope, nil
}

func desktopDisplayInfos(displays []desktop.DisplayInfo) []*apipb.DesktopDisplayInfo {
	if len(displays) == 0 {
		return nil
	}
	result := make([]*apipb.DesktopDisplayInfo, 0, len(displays))
	for _, display := range displays {
		result = append(result, &apipb.DesktopDisplayInfo{
			Id:          display.ID,
			Name:        display.Name,
			X:           int32(display.X),
			Y:           int32(display.Y),
			Width:       uint32(display.Width),
			Height:      uint32(display.Height),
			PixelWidth:  uint32(display.PixelWidth),
			PixelHeight: uint32(display.PixelHeight),
			Primary:     display.Primary,
			Scale:       display.Scale,
		})
	}
	return result
}

func (session *session) desktopBinding(token []byte) (*streamBinding, *desktopResource, error) {
	if len(token) == 0 {
		return nil, nil, desktopResourceNotBound()
	}
	session.streamsMu.Lock()
	binding := session.tokens[string(token)]
	session.streamsMu.Unlock()
	if binding == nil || binding.kind != apipb.ResourceKind_RESOURCE_KIND_DESKTOP_SESSION || binding.local == nil {
		return nil, nil, desktopResourceNotBound()
	}
	resource, ok := binding.local.(*desktopResource)
	if !ok || resource == nil || resource.session == nil {
		return nil, nil, desktopResourceNotBound()
	}
	return binding, resource, nil
}

func desktopResourceNotBound() *routeError {
	return &routeError{apiError: &apipb.ApiError{
		Code: apipb.ApiErrorCode_API_ERROR_CODE_NOT_FOUND, Message: "desktop session resource is not bound",
	}}
}

func desktopRouteError(err error) *routeError {
	apiError := &apipb.ApiError{Message: err.Error()}
	switch {
	case errors.Is(err, desktop.ErrEndpointBusy):
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_CONFLICT
		apiError.Message = "endpoint already has an active desktop session"
	case errors.Is(err, desktop.ErrEndpointUnavailable):
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_UNAVAILABLE
		apiError.Retryable = true
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_CANCELLED
	default:
		apiError.Code = apipb.ApiErrorCode_API_ERROR_CODE_INVALID_REQUEST
	}
	return &routeError{apiError: apiError}
}
