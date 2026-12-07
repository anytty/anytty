package apimapping

import (
	accesscontract "github.com/anytty/anytty/access/contract"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/shared/remoteauth"
)

// AccessLevelFromProto maps the public access level enum into the core model.
func AccessLevelFromProto(level remoteauthpb.AccessLevel) remoteauth.AccessLevel {
	return accessLevelFromProto(level)
}

// AccessLevelToProto maps the core access level into the public enum.
func AccessLevelToProto(level remoteauth.AccessLevel) remoteauthpb.AccessLevel {
	return accessLevelToProto(level)
}

// AccessPolicyFromProto maps the public 2x2 policy into the core model.
func AccessPolicyFromProto(policy *remoteauthpb.AccessPolicy) remoteauth.AccessPolicy {
	return accessPolicyFromProto(policy)
}

// AccessPolicyToProto maps the core 2x2 policy into the public schema.
func AccessPolicyToProto(policy remoteauth.AccessPolicy) *remoteauthpb.AccessPolicy {
	return accessPolicyToProto(policy)
}

// ActiveSessionToProto projects one active session without credentials.
func ActiveSessionToProto(record accesscontract.ActiveSessionRecord) *apipb.ActiveRemoteSession {
	return &apipb.ActiveRemoteSession{
		SessionId: record.SessionID, GrantId: record.GrantID, ClientLabel: record.ClientLabel,
		AccessLabel: record.AccessLabel, EffectiveLevel: accessLevelToProto(record.Level),
		GrantMode: grantModeToProto(record.Mode), Origin: grantOriginToProto(record.Origin),
		ConnectedAtUnixNano: unixNanoOrZero(record.ConnectedAt), ExpiresAtUnixNano: unixNanoOrZero(record.ExpiresAt),
		DesktopActive: record.DesktopActive,
	}
}

// ActiveSessionListToProto projects the complete active-session list.
func ActiveSessionListToProto(records []accesscontract.ActiveSessionRecord) *apipb.ActiveSessionListResult {
	result := &apipb.ActiveSessionListResult{Sessions: make([]*apipb.ActiveRemoteSession, 0, len(records))}
	for _, record := range records {
		result.Sessions = append(result.Sessions, ActiveSessionToProto(record))
	}
	return result
}

// AssistCodeToProto projects an issued 9-digit assistance code.
func AssistCodeToProto(record accesscontract.AssistCodeRecord) *apipb.AssistCodeCreateResult {
	return &apipb.AssistCodeCreateResult{AssistCode: record.Code, LanPin: record.LANPin, ExpiresAtUnixNano: unixNanoOrZero(record.ExpiresAt)}
}

// PendingConsentToProto projects one pending consent request.
func PendingConsentToProto(record accesscontract.PendingConsentRecord) *apipb.AssistConsentRequestView {
	return &apipb.AssistConsentRequestView{
		RequestId: record.RequestID, AssistCode: record.AssistCode, ClientLabel: record.ClientLabel,
		SubjectKeyFingerprint: record.SubjectKeyFingerprint, RequestedLevel: accessLevelToProto(record.RequestedLevel),
		ExpiresAtUnixNano: unixNanoOrZero(record.ExpiresAt),
	}
}

// PendingConsentListToProto projects pending consent requests.
func PendingConsentListToProto(records []accesscontract.PendingConsentRecord) *apipb.AssistConsentListResult {
	result := &apipb.AssistConsentListResult{Requests: make([]*apipb.AssistConsentRequestView, 0, len(records))}
	for _, record := range records {
		result.Requests = append(result.Requests, PendingConsentToProto(record))
	}
	return result
}
