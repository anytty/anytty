package accessruntime

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/anytty/anytty/access/assist"
	cloud "github.com/anytty/anytty/access/cloud"
)

// CloudAssistRegistrar publishes host assistance codes through the currently
// connected Cloud Edge. It implements assist.CloudAssistRegistrar.
//
// Cloud is optional: when no enrolled, enabled, ready runtime exists it returns
// assist.ErrCloudUnavailable so the local/LAN code remains valid. A real Edge
// rejection is returned unchanged and keeps broker rollback semantics.
type CloudAssistRegistrar struct {
	Control *CloudControl
}

// RegisterAssistCode implements assist.CloudAssistRegistrar.
func (registrar CloudAssistRegistrar) RegisterAssistCode(ctx context.Context, code string, expiresAt time.Time) error {
	runtime, err := registrar.currentRuntime()
	if err != nil {
		return err
	}
	return mapCloudAssistError(runtime.RegisterAssistCode(ctx, code, expiresAt))
}

// CancelAssistCode implements assist.CloudAssistRegistrar.
func (registrar CloudAssistRegistrar) CancelAssistCode(ctx context.Context, code string) error {
	runtime, err := registrar.currentRuntime()
	if err != nil {
		return err
	}
	return mapCloudAssistError(runtime.CancelAssistCode(ctx, code))
}

func (registrar CloudAssistRegistrar) currentRuntime() (*cloud.Runtime, error) {
	if registrar.Control == nil {
		return nil, assist.ErrCloudUnavailable
	}
	runtime, disabled, err := registrar.Control.currentRuntime()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", assist.ErrCloudUnavailable, err)
	}
	if disabled || runtime == nil {
		return nil, assist.ErrCloudUnavailable
	}
	return runtime, nil
}

func mapCloudAssistError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, cloud.ErrAssistRegistrationRejected):
		// The connected Edge explicitly rejected this code. Surface the real
		// error so the broker rolls the local code back (P0-1 semantics).
		return err
	case errors.Is(err, cloud.ErrAssistCloudUnavailable),
		errors.Is(err, cloud.ErrAssistRegistrationTimeout),
		errors.Is(err, cloud.ErrAssistRegistrationDisconnected):
		// Transport/Edge availability problems must not fail local assistance.
		return fmt.Errorf("%w: %v", assist.ErrCloudUnavailable, err)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		// The caller abandoned this code; keep the existing rollback behavior.
		return err
	default:
		return fmt.Errorf("Cloud assist code operation: %w", err)
	}
}
