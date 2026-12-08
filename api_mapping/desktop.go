package apimapping

import (
	"strings"

	"github.com/anytty/anytty/proto/access/apipb"
)

const maxDesktopAnswerBytes = 256 << 10

// ValidateDesktopCommand validates the endpoint desktop signaling envelope.
// The resource token is opaque to this layer; ownership is checked by the
// access session that issued it.
func ValidateDesktopCommand(command *apipb.CommandEnvelope) error {
	if err := ValidateRequestContext(RequestContextForCommand(command)); err != nil {
		return err
	}
	switch value := command.GetCommand().(type) {
	case *apipb.CommandEnvelope_DesktopSessionOpen:
		open := value.DesktopSessionOpen
		if open.GetWidth() > 3840 {
			return validation("desktop_session_open.width", "must not exceed 3840")
		}
		if open.GetHeight() > 2160 {
			return validation("desktop_session_open.height", "must not exceed 2160")
		}
		if open.GetFps() > 120 {
			return validation("desktop_session_open.fps", "must not exceed 120")
		}
		if open.GetBitrateKbps() > 100000 {
			return validation("desktop_session_open.bitrate_kbps", "must not exceed 100000")
		}
		if len(open.GetCodecs()) > 8 {
			return validation("desktop_session_open.codecs", "must not exceed 8 entries")
		}
		for _, codec := range open.GetCodecs() {
			switch strings.ToLower(strings.TrimSpace(codec)) {
			case "h264", "avc", "avc1", "h265", "hevc", "hvc1", "hev1", "pyrowave", "pyro":
			default:
				return validation("desktop_session_open.codecs", "contains an unsupported codec")
			}
		}
		return nil
	case *apipb.CommandEnvelope_DesktopSessionAnswer:
		if err := validateDesktopResource(value.DesktopSessionAnswer.GetResource(), command.GetContext().GetSession()); err != nil {
			return err
		}
		answer := value.DesktopSessionAnswer.GetAnswer()
		if answer == "" {
			return validation("desktop_session_answer.answer", "is required")
		}
		if len(answer) > maxDesktopAnswerBytes {
			return validation("desktop_session_answer.answer", "exceeds 256 KiB")
		}
	case *apipb.CommandEnvelope_DesktopSessionControl:
		return validateDesktopResource(value.DesktopSessionControl.GetResource(), command.GetContext().GetSession())
	case *apipb.CommandEnvelope_DesktopSessionClose:
		return validateDesktopResource(value.DesktopSessionClose.GetResource(), command.GetContext().GetSession())
	default:
		return validation("command", "desktop command is required")
	}
	return nil
}

func validateDesktopResource(resource *apipb.ResourceHandle, session *apipb.EndpointSessionStamp) error {
	if err := ValidateResourceHandle(resource); err != nil {
		return err
	}
	if resource.GetKind() != apipb.ResourceKind_RESOURCE_KIND_DESKTOP_SESSION {
		return validation("resource.kind", "must be a desktop session resource")
	}
	if session == nil || !SessionStampsEqual(resource.GetSession(), session) {
		return validation("resource.session", "must match context.session")
	}
	return nil
}
