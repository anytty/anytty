package assist

import "context"

// ConsentPrompter is the host UI boundary for one assistance request.
// Implementations must return only after the host explicitly approves or denies.
type ConsentPrompter interface {
	Prompt(ctx context.Context, request PendingConsent) (ConsentDecision, error)
}
