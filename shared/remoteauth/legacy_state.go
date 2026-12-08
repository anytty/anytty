package remoteauth

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// The v4 on-disk schema used the old granular Scope shape. It is decoded only
// for migration; new writes always use AccessPolicy and schema version 5.
type legacyPairingTicketClaims struct {
	Version                 uint32      `json:"version"`
	TicketID                string      `json:"ticket_id"`
	IssuerDeviceID          string      `json:"issuer_device_id"`
	IssuerDeviceFingerprint string      `json:"issuer_device_fingerprint"`
	ScopeCeiling            legacyScope `json:"scope_ceiling"`
	IssuedAt                time.Time   `json:"issued_at"`
	NotBefore               time.Time   `json:"not_before"`
	ExpiresAt               time.Time   `json:"expires_at"`
	GrantLifetimeSeconds    int64       `json:"grant_lifetime_seconds"`
	Nonce                   string      `json:"nonce"`
	MaxRedemptions          uint32      `json:"max_redemptions"`
}

type legacyStoredPairingTicket struct {
	Claims                 legacyPairingTicketClaims `json:"claims"`
	TicketDigest           string                    `json:"ticket_digest"`
	SubjectKeyFingerprint  string                    `json:"subject_key_fingerprint,omitempty"`
	ClientLabel            string                    `json:"client_label,omitempty"`
	GrantID                string                    `json:"grant_id,omitempty"`
	ResultGrantDigest      string                    `json:"result_grant_digest,omitempty"`
	DeliveryReceiptDigest  string                    `json:"delivery_receipt_digest,omitempty"`
	RedeemedAt             time.Time                 `json:"redeemed_at,omitempty"`
	DeliveryGraceUntil     time.Time                 `json:"delivery_grace_until,omitempty"`
	CloudRouteGrantDigest  string                    `json:"cloud_route_grant_digest,omitempty"`
	CloudEdgeLocatorDigest string                    `json:"cloud_edge_locator_digest,omitempty"`
	AccessLabel            string                    `json:"access_label,omitempty"`
}

type legacyStoredAccessGrant struct {
	Claims           legacyClaims `json:"claims"`
	ClientLabel      string       `json:"client_label,omitempty"`
	RevokedAt        time.Time    `json:"revoked_at,omitempty"`
	CloudRouteGrant  []byte       `json:"cloud_route_grant,omitempty"`
	CloudEdgeLocator []byte       `json:"cloud_edge_locator,omitempty"`
	AccessLabel      string       `json:"access_label,omitempty"`
}

type legacyStoredAccessState struct {
	Version                  uint32                               `json:"version"`
	IssuerDeviceID           string                               `json:"issuer_device_id"`
	IssuerFingerprint        string                               `json:"issuer_fingerprint"`
	Tickets                  map[string]legacyStoredPairingTicket `json:"tickets"`
	Grants                   map[string]legacyStoredAccessGrant   `json:"grants"`
	StateSignature           string                               `json:"state_signature"`
	AccessProjectionRevision uint64                               `json:"access_projection_revision"`
}

func loadLegacyStoredAccessState(payload []byte, identity Identity) (storedAccessState, bool, error) {
	var state legacyStoredAccessState
	decoder := json.NewDecoder(strings.NewReader(string(payload)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&state); err != nil {
		return storedAccessState{}, false, err
	}
	if state.Version != 4 || state.IssuerDeviceID != identity.DeviceID || state.IssuerFingerprint != identity.Fingerprint {
		return storedAccessState{}, false, fmt.Errorf("legacy client access store version or issuer identity is invalid")
	}
	signature, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(state.StateSignature))
	if err != nil || len(signature) != ed25519.SignatureSize {
		return storedAccessState{}, false, fmt.Errorf("legacy client access store signature is invalid")
	}
	signingBytes, err := legacyStateSigningBytes(state)
	if err != nil || !ed25519.Verify(identity.PublicKey, signingBytes, signature) {
		return storedAccessState{}, false, fmt.Errorf("legacy client access store signature does not match daemon identity")
	}
	if state.Tickets == nil {
		state.Tickets = map[string]legacyStoredPairingTicket{}
	}
	if state.Grants == nil {
		state.Grants = map[string]legacyStoredAccessGrant{}
	}
	converted := storedAccessState{
		Version: accessStoreVersion, IssuerDeviceID: state.IssuerDeviceID, IssuerFingerprint: state.IssuerFingerprint,
		Tickets:                  make(map[string]storedPairingTicket, len(state.Tickets)),
		Grants:                   make(map[string]storedAccessGrant, len(state.Grants)),
		AccessProjectionRevision: state.AccessProjectionRevision,
	}
	for id, grant := range state.Grants {
		converted.Grants[id] = storedAccessGrant{
			Claims: legacyClaimsToClaims(grant.Claims), ClientLabel: grant.ClientLabel, RevokedAt: grant.RevokedAt,
			CloudRouteGrant: append([]byte(nil), grant.CloudRouteGrant...), CloudEdgeLocator: append([]byte(nil), grant.CloudEdgeLocator...), AccessLabel: grant.AccessLabel,
		}
	}
	for id, ticket := range state.Tickets {
		resultGrantDigest := ticket.ResultGrantDigest
		if ticket.GrantID != "" && validPayloadDigest(resultGrantDigest) {
			// Legacy v4 tickets stored the SHA-256 of the v2 grant envelope.
			// Migrating the grant to v3 changes its signed bytes, so recompute
			// the digest for the migrated grant after the v4 state signature
			// has already been verified above.
			if grant, ok := converted.Grants[ticket.GrantID]; ok {
				if migratedGrant, err := Issue(identity.PrivateKey, grant.Claims); err == nil {
					resultGrantDigest = payloadDigest([]byte(migratedGrant))
				}
			}
		}
		converted.Tickets[id] = storedPairingTicket{
			Claims: PairingTicketClaims{
				Version: ticket.Claims.Version, TicketID: ticket.Claims.TicketID,
				IssuerDeviceID: ticket.Claims.IssuerDeviceID, IssuerDeviceFingerprint: ticket.Claims.IssuerDeviceFingerprint,
				Policy: legacyPolicy(ticket.Claims.ScopeCeiling), IssuedAt: ticket.Claims.IssuedAt,
				NotBefore: ticket.Claims.NotBefore, ExpiresAt: ticket.Claims.ExpiresAt,
				GrantLifetimeSeconds: ticket.Claims.GrantLifetimeSeconds, Nonce: ticket.Claims.Nonce, MaxRedemptions: ticket.Claims.MaxRedemptions,
			},
			TicketDigest: ticket.TicketDigest, SubjectKeyFingerprint: ticket.SubjectKeyFingerprint, ClientLabel: ticket.ClientLabel,
			GrantID: ticket.GrantID, ResultGrantDigest: resultGrantDigest, DeliveryReceiptDigest: ticket.DeliveryReceiptDigest,
			RedeemedAt: ticket.RedeemedAt, DeliveryGraceUntil: ticket.DeliveryGraceUntil,
			CloudRouteGrantDigest: ticket.CloudRouteGrantDigest, CloudEdgeLocatorDigest: ticket.CloudEdgeLocatorDigest, AccessLabel: ticket.AccessLabel,
		}
	}
	return converted, true, nil
}

func legacyStateSigningBytes(state legacyStoredAccessState) ([]byte, error) {
	state.StateSignature = ""
	payload, err := json.Marshal(state)
	if err != nil {
		return nil, fmt.Errorf("encode legacy client access state signature input: %w", err)
	}
	return append([]byte(accessStateSignatureDomain+"\x00"), payload...), nil
}

func legacyPolicy(scope legacyScope) AccessPolicy {
	level := AccessLevelViewOnly
	if scope.AllowDaemon || scope.FileReadMetadata || scope.FileReadContent || scope.FileWriteContent || scope.FileMutate {
		level = AccessLevelFull
	}
	return AccessPolicy{Level: level, Mode: GrantModePersistent, Origin: GrantOriginQRClaim, ManageAccess: scope.ManageClientAccess}
}
