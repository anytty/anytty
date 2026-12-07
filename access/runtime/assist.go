package accessruntime

import (
	"context"
	"time"

	"github.com/anytty/anytty/access/assist"
	accesscontract "github.com/anytty/anytty/access/contract"
	"github.com/anytty/anytty/shared/remoteauth"
)

// AssistService adapts assist.Broker to the public management contract.
type AssistService struct {
	Broker *assist.Broker
}

// CreateCode implements contract.AssistService.
func (service AssistService) CreateCode(ctx context.Context, ttl time.Duration, maxLevel remoteauth.AccessLevel) (accesscontract.AssistCodeRecord, error) {
	issued, err := service.Broker.CreateCode(ctx, assist.CreateCodeOptions{TTL: ttl, MaxLevel: maxLevel})
	if err != nil {
		return accesscontract.AssistCodeRecord{}, err
	}
	return accesscontract.AssistCodeRecord{Code: issued.Code, LANPin: issued.LANPin, ExpiresAt: issued.ExpiresAt}, nil
}

// CancelCode implements contract.AssistService.
func (service AssistService) CancelCode(ctx context.Context, code string) error {
	return service.Broker.CancelCode(ctx, code)
}

// ListPendingConsent implements contract.AssistService.
func (service AssistService) ListPendingConsent(context.Context) ([]accesscontract.PendingConsentRecord, error) {
	pending := service.Broker.ListPending()
	result := make([]accesscontract.PendingConsentRecord, 0, len(pending))
	for _, request := range pending {
		result = append(result, accesscontract.PendingConsentRecord{
			RequestID: request.RequestID, AssistCode: request.AssistCode, ClientLabel: request.ClientLabel,
			SubjectKeyFingerprint: request.SubjectKeyFingerprint, RequestedLevel: request.RequestedLevel,
			ExpiresAt: request.ExpiresAt,
		})
	}
	return result, nil
}

// DecideConsent implements contract.AssistService.
func (service AssistService) DecideConsent(ctx context.Context, requestID string, allow bool, grantedLevel remoteauth.AccessLevel) error {
	return service.Broker.Decide(ctx, requestID, allow, grantedLevel)
}
