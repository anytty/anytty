package apimapping

import (
	"time"

	accesscontract "github.com/anytty/anytty/access/contract"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	maxPairingTicketLifetimeSeconds = int64((7 * 24 * time.Hour) / time.Second)
	maxClientGrantLifetimeSeconds   = int64((365 * 24 * time.Hour) / time.Second)
	deviceIdentityChallengeBytes    = 32
)

// ValidateAccessRemoteCommand 校验 client access 与 remote pool control 的 typed command。
func ValidateAccessRemoteCommand(command *apipb.CommandEnvelope) error {
	if err := ValidateRequestContext(RequestContextForCommand(command)); err != nil {
		return err
	}
	switch value := command.GetCommand().(type) {
	case *apipb.CommandEnvelope_ClientAccessIdentity:
		if len(value.ClientAccessIdentity.GetChallenge()) != deviceIdentityChallengeBytes {
			return validation("client_access_identity.challenge", "fresh identity challenge must be 32 bytes")
		}
	case *apipb.CommandEnvelope_ClientAccessList,
		*apipb.CommandEnvelope_ActiveSessionList,
		*apipb.CommandEnvelope_AssistConsentList,
		*apipb.CommandEnvelope_RemoteStatus, *apipb.CommandEnvelope_RemoteLocalStatus,
		*apipb.CommandEnvelope_RemoteLocalDisable, *apipb.CommandEnvelope_RemoteCloudStatus,
		*apipb.CommandEnvelope_RemoteCloudEnable, *apipb.CommandEnvelope_RemoteCloudDisable,
		*apipb.CommandEnvelope_RemoteCloudEdges,
		*apipb.CommandEnvelope_RemoteCloudReselectEdge:
		return nil
	case *apipb.CommandEnvelope_ClientAccessTicketCreate:
		request := value.ClientAccessTicketCreate.GetRequest()
		if request == nil || request.GetPolicy() == nil {
			return validation("client_access_ticket_create.request", "access policy is required")
		}
		if request.GetTicketTtlSeconds() <= 0 || request.GetTicketTtlSeconds() > maxPairingTicketLifetimeSeconds || request.GetGrantLifetimeSeconds() < 0 || request.GetGrantLifetimeSeconds() > maxClientGrantLifetimeSeconds {
			return validation("client_access_ticket_create.request", "ticket lifetime must be between one second and seven days; grant lifetime must be zero or at most one year")
		}
	case *apipb.CommandEnvelope_ClientAccessRevoke:
		if value.ClientAccessRevoke.GetRequest().GetGrantId() == "" {
			return validation("client_access_revoke.request.grant_id", "grant id is required")
		}
	case *apipb.CommandEnvelope_ActiveSessionSetViewOnly:
		if value.ActiveSessionSetViewOnly.GetSessionId() == "" {
			return validation("active_session_set_view_only.session_id", "session id is required")
		}
	case *apipb.CommandEnvelope_ActiveSessionKick:
		if value.ActiveSessionKick.GetSessionId() == "" {
			return validation("active_session_kick.session_id", "session id is required")
		}
	case *apipb.CommandEnvelope_AssistCodeCreate:
		if value.AssistCodeCreate.GetTtlSeconds() < 0 || value.AssistCodeCreate.GetTtlSeconds() > 600 {
			return validation("assist_code_create.ttl_seconds", "assist TTL must be between 0 and 600 seconds")
		}
	case *apipb.CommandEnvelope_AssistCodeCancel:
		if value.AssistCodeCancel.GetAssistCode() == "" {
			return validation("assist_code_cancel.assist_code", "assist code is required")
		}
	case *apipb.CommandEnvelope_AssistConsentDecide:
		if value.AssistConsentDecide.GetRequestId() == "" {
			return validation("assist_consent_decide.request_id", "consent request id is required")
		}
	case *apipb.CommandEnvelope_RemoteLocalEnable:
		if value.RemoteLocalEnable.GetLocalWebAddress() == "" {
			return validation("remote_local_enable.local_web_address", "address is required")
		}
	case *apipb.CommandEnvelope_RemoteCloudPreferEdge:
		if value.RemoteCloudPreferEdge.GetExpectedPreferenceRevision() == 0 {
			return validation("remote_cloud_prefer_edge.expected_preference_revision", "preference revision is required")
		}
	default:
		return validation("command", "access or remote command is required")
	}
	return nil
}

// RemoteCloudEdgeSelectionToProto maps the pool-local Edge ranking without exposing CA material.
func RemoteCloudEdgeSelectionToProto(selection accesscontract.RemoteCloudEdgeSelection) *apipb.RemoteCloudEdgesResult {
	projected := &cloudv1.DaemonEdgeSelection{DaemonId: selection.DaemonID, PreferredEdgeId: selection.PreferredEdgeID, PreferenceRevision: selection.PreferenceRevision, CurrentEdgeId: selection.CurrentEdgeID, SelectedEdgeId: selection.SelectedEdgeID, EvaluatedAt: timestamppb.New(selection.EvaluatedAt), Candidates: make([]*cloudv1.DaemonEdgeCandidate, 0, len(selection.Candidates))}
	for _, candidate := range selection.Candidates {
		value := &cloudv1.DaemonEdgeCandidate{Locator: &cloudv1.EdgeLocator{EdgeId: candidate.EdgeID, Name: candidate.Name, Region: candidate.Region, PublicEndpoint: candidate.PublicEndpoint}, Online: candidate.Online, Eligible: candidate.Eligible, Preferred: candidate.Preferred, Current: candidate.Current, Score: candidate.Score, Status: candidate.Status}
		if measurement := candidate.Measurement; measurement != nil {
			value.Measurement = &cloudv1.DaemonEdgeMeasurement{EdgeId: candidate.EdgeID, Reachable: measurement.Reachable, ConnectLatencyMs: measurement.ConnectLatencyMS, ConnectionFailureRate: measurement.ConnectionFailureRate, SampleCount: measurement.SampleCount, MeasuredAt: timestamppb.New(measurement.MeasuredAt)}
		}
		projected.Candidates = append(projected.Candidates, value)
	}
	return &apipb.RemoteCloudEdgesResult{Selection: projected}
}

// ClientAccessTicketRequestFromProto 转为 core-native ticket request。
func ClientAccessTicketRequestFromProto(command *apipb.ClientAccessTicketCreateCommand) accesscontract.ClientAccessTicketRequest {
	request := command.GetRequest()
	routes := make([]*remoteauthpb.EndpointRouteConfigV1, 0, len(request.GetRoutes()))
	for _, route := range request.GetRoutes() {
		if route != nil {
			routes = append(routes, proto.Clone(route).(*remoteauthpb.EndpointRouteConfigV1))
		}
	}
	return accesscontract.ClientAccessTicketRequest{Label: request.GetLabel(), AccessLabel: request.GetAccessLabel(), Policy: accessPolicyFromProto(request.GetPolicy()), TicketTTL: time.Duration(request.GetTicketTtlSeconds()) * time.Second, GrantLifetime: time.Duration(request.GetGrantLifetimeSeconds()) * time.Second, Routes: routes}
}

// ClientAccessIdentityToProto 转为公开 DeviceIdentity 投影，私钥不在输入模型中。
func ClientAccessIdentityToProto(identity accesscontract.ClientAccessIdentity) *remoteauthpb.ClientAccessIdentityResult {
	return &remoteauthpb.ClientAccessIdentityResult{DeviceId: identity.DeviceID, DeviceFingerprint: identity.DeviceFingerprint, DevicePublicKey: cloneBytes(identity.DevicePublicKey)}
}

// ClientAccessTicketToProto 转为一次性 pairing claim result；官方 consumer 只能展示 claim_offer/claim_code。
func ClientAccessTicketToProto(ticket accesscontract.ClientAccessTicket) *remoteauthpb.ClientAccessTicketCreateResult {
	return &remoteauthpb.ClientAccessTicketCreateResult{TicketId: ticket.TicketID, ExpiresAtUnixNano: unixNanoOrZero(ticket.ExpiresAt), ClaimOffer: cloneBytes(ticket.ClaimOffer), ClaimCode: ticket.ClaimCode}
}

// ClientAccessRecordToProto 转为不包含 grant body/public key 的脱敏记录。
func ClientAccessRecordToProto(record accesscontract.ClientAccessRecord) *remoteauthpb.ClientAccessRecord {
	return &remoteauthpb.ClientAccessRecord{GrantId: record.GrantID, RevocationId: record.RevocationID, SubjectKeyFingerprint: record.SubjectKeyFingerprint, ClientLabel: record.ClientLabel, Policy: accessPolicyToProto(record.Policy), IssuedAtUnixNano: unixNanoOrZero(record.IssuedAt), ExpiresAtUnixNano: unixNanoOrZero(record.ExpiresAt), RevokedAtUnixNano: unixNanoOrZero(record.RevokedAt), AccessLabel: record.AccessLabel}
}

// ClientAccessIdentityResultToProto 包装公开 identity projection。
func ClientAccessIdentityResultToProto(identity accesscontract.ClientAccessIdentity) *apipb.ClientAccessIdentityResult {
	return &apipb.ClientAccessIdentityResult{Identity: ClientAccessIdentityToProto(identity), Challenge: cloneBytes(identity.Challenge), Proof: cloneBytes(identity.Proof)}
}

// ClientAccessListToProto 映射脱敏 client access record 列表。
func ClientAccessListToProto(records []accesscontract.ClientAccessRecord) *apipb.ClientAccessListResult {
	result := &apipb.ClientAccessListResult{Access: &remoteauthpb.ClientAccessListResult{Records: make([]*remoteauthpb.ClientAccessRecord, 0, len(records))}}
	for _, record := range records {
		result.Access.Records = append(result.Access.Records, ClientAccessRecordToProto(record))
	}
	return result
}

// ClientAccessTicketResultToProto 包装一次性 pairing ticket projection。
func ClientAccessTicketResultToProto(ticket accesscontract.ClientAccessTicket) *apipb.ClientAccessTicketCreateResult {
	return &apipb.ClientAccessTicketCreateResult{Ticket: ClientAccessTicketToProto(ticket)}
}

// ClientAccessRevokeToProto 包装撤销后的脱敏 access record。
func ClientAccessRevokeToProto(record accesscontract.ClientAccessRecord) *apipb.ClientAccessRevokeResult {
	return &apipb.ClientAccessRevokeResult{Record: ClientAccessRecordToProto(record)}
}

// RemoteLocalEnableRequestFromProto 转为 core-native local remote runtime request。
func RemoteLocalEnableRequestFromProto(command *apipb.RemoteLocalEnableCommand) accesscontract.RemoteLocalEnableRequest {
	return accesscontract.RemoteLocalEnableRequest{LocalWebAddress: command.GetLocalWebAddress(), ICETCPAddress: command.GetIceTcpAddress(), HubURLs: append([]string(nil), command.GetHubUrls()...), ControlURL: command.GetControlUrl(), AccessToken: command.GetAccessToken(), Region: command.GetRegion(), LocalWebPassword: append([]byte(nil), command.GetLocalWebPassword()...)}
}

// RemoteStatusToProto 转为公共 remote runtime 状态。
func RemoteStatusToProto(status accesscontract.RemoteStatus) *apipb.RemoteStatusResult {
	return &apipb.RemoteStatusResult{State: status.State, Detail: status.Detail, DeviceId: status.DeviceID, DeviceName: status.DeviceName, ControlUrl: status.ControlURL, HubUrl: status.HubURL, HubUrls: append([]string(nil), status.HubURLs...), DataDirectory: status.DataDirectory, Mode: status.Mode, AllowLan: status.AllowLAN, TerminalCount: int32(status.TerminalCount), UpdatedAtUnixNano: unixNanoOrZero(status.UpdatedAt)}
}

// RemoteLocalStatusToProto 转为公共 local remote runtime 状态。
func RemoteLocalStatusToProto(status accesscontract.RemoteLocalStatus) *apipb.RemoteLocalStatusResult {
	return &apipb.RemoteLocalStatusResult{Enabled: status.Enabled, HttpUrl: status.HTTPURL, LocalWebAddress: status.LocalWebAddress, LocalPairUrl: status.LocalPairURL, IceTcpEnabled: status.ICETCPEnabled, IceTcpAddress: status.ICETCPAddress, IceTcpPort: int32(status.ICETCPPort), UpdatedAtUnixNano: unixNanoOrZero(status.UpdatedAt), PasswordProtected: status.PasswordProtected}
}

// RemoteCloudStatusToProto 转为公共 Cloud runtime 状态。
func RemoteCloudStatusToProto(status accesscontract.RemoteCloudStatus) *apipb.RemoteCloudStatusResult {
	return &apipb.RemoteCloudStatusResult{
		Enrolled: status.Enrolled, Enabled: status.Enabled, Running: status.Running, State: status.State, Detail: status.Detail,
		DaemonId: status.DaemonID, AccountId: status.AccountID,
		EdgeId: status.EdgeID, EdgeName: status.EdgeName, EdgeRegion: status.EdgeRegion,
		PublicEndpoint: status.PublicEndpoint, ServerName: status.ServerName,
		LifecycleState: status.LifecycleState, LifecycleRevision: status.LifecycleRevision,
		Ready: status.Ready, ActiveSessions: int32(status.ActiveSessions),
		EnrolledAtUnixNano: unixNanoOrZero(status.EnrolledAt), UpdatedAtUnixNano: unixNanoOrZero(status.UpdatedAt),
		RecordPath: status.RecordPath, DisabledPath: status.DisabledPath,
	}
}

func accessPolicyFromProto(policy *remoteauthpb.AccessPolicy) remoteauth.AccessPolicy {
	if policy == nil {
		return remoteauth.AccessPolicy{}
	}
	out := remoteauth.AccessPolicy{Level: accessLevelFromProto(policy.GetLevel()), Mode: grantModeFromProto(policy.GetMode()), Origin: grantOriginFromProto(policy.GetOrigin()), ManageAccess: policy.GetManageAccess()}
	return out
}

func accessPolicyToProto(policy remoteauth.AccessPolicy) *remoteauthpb.AccessPolicy {
	return &remoteauthpb.AccessPolicy{Level: accessLevelToProto(policy.Level), Mode: grantModeToProto(policy.Mode), Origin: grantOriginToProto(policy.Origin), ManageAccess: policy.ManageAccess}
}

func accessLevelFromProto(level remoteauthpb.AccessLevel) remoteauth.AccessLevel {
	switch level {
	case remoteauthpb.AccessLevel_ACCESS_LEVEL_FULL:
		return remoteauth.AccessLevelFull
	case remoteauthpb.AccessLevel_ACCESS_LEVEL_VIEW_ONLY:
		return remoteauth.AccessLevelViewOnly
	default:
		return ""
	}
}

func accessLevelToProto(level remoteauth.AccessLevel) remoteauthpb.AccessLevel {
	switch level {
	case remoteauth.AccessLevelFull:
		return remoteauthpb.AccessLevel_ACCESS_LEVEL_FULL
	case remoteauth.AccessLevelViewOnly:
		return remoteauthpb.AccessLevel_ACCESS_LEVEL_VIEW_ONLY
	default:
		return remoteauthpb.AccessLevel_ACCESS_LEVEL_UNSPECIFIED
	}
}

func grantModeFromProto(mode remoteauthpb.GrantMode) remoteauth.GrantMode {
	switch mode {
	case remoteauthpb.GrantMode_GRANT_MODE_PERSISTENT:
		return remoteauth.GrantModePersistent
	case remoteauthpb.GrantMode_GRANT_MODE_EPHEMERAL:
		return remoteauth.GrantModeEphemeral
	default:
		return ""
	}
}

func grantModeToProto(mode remoteauth.GrantMode) remoteauthpb.GrantMode {
	switch mode {
	case remoteauth.GrantModePersistent:
		return remoteauthpb.GrantMode_GRANT_MODE_PERSISTENT
	case remoteauth.GrantModeEphemeral:
		return remoteauthpb.GrantMode_GRANT_MODE_EPHEMERAL
	default:
		return remoteauthpb.GrantMode_GRANT_MODE_UNSPECIFIED
	}
}

func grantOriginFromProto(origin remoteauthpb.GrantOrigin) remoteauth.GrantOrigin {
	switch origin {
	case remoteauthpb.GrantOrigin_GRANT_ORIGIN_QR_CLAIM:
		return remoteauth.GrantOriginQRClaim
	case remoteauthpb.GrantOrigin_GRANT_ORIGIN_ASSIST_CODE:
		return remoteauth.GrantOriginAssistCode
	case remoteauthpb.GrantOrigin_GRANT_ORIGIN_ACCOUNT_ATTESTED:
		return remoteauth.GrantOriginAccountAttested
	default:
		return ""
	}
}

func grantOriginToProto(origin remoteauth.GrantOrigin) remoteauthpb.GrantOrigin {
	switch origin {
	case remoteauth.GrantOriginQRClaim:
		return remoteauthpb.GrantOrigin_GRANT_ORIGIN_QR_CLAIM
	case remoteauth.GrantOriginAssistCode:
		return remoteauthpb.GrantOrigin_GRANT_ORIGIN_ASSIST_CODE
	case remoteauth.GrantOriginAccountAttested:
		return remoteauthpb.GrantOrigin_GRANT_ORIGIN_ACCOUNT_ATTESTED
	default:
		return remoteauthpb.GrantOrigin_GRANT_ORIGIN_UNSPECIFIED
	}
}
