package assist

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/remoteauth"
)

func TestBrokerAuthorizesOnceAndAllowsViewOnlyDowngrade(t *testing.T) {
	broker := NewBroker(BrokerOptions{Random: bytes.NewReader(bytes.Repeat([]byte{0x31}, 4096))})
	code, err := broker.CreateCode(context.Background(), CreateCodeOptions{MaxLevel: remoteauth.AccessLevelViewOnly})
	if err != nil {
		t.Fatal(err)
	}
	client, err := remoteauth.GenerateClientAccessIdentity("assist-test", bytes.NewReader(bytes.Repeat([]byte{0x42}, 64)))
	if err != nil {
		t.Fatal(err)
	}
	pending := make(chan PendingConsent, 1)
	done := make(chan error, 1)
	go func() {
		level, err := broker.Authorize(context.Background(), remoteauth.AssistAuthorizeRequest{
			AssistCode: code.Code, ClientLabel: "phone", ClientPublicKey: client.PublicKey,
			SubjectKeyFingerprint: client.Fingerprint, RequestedLevel: remoteauth.AccessLevelFull,
		}, func(requestID string, deadline time.Time) error {
			pending <- PendingConsent{RequestID: requestID, ExpiresAt: deadline}
			return nil
		})
		if err == nil && level != remoteauth.AccessLevelViewOnly {
			err = errors.New("full access was not downgraded")
		}
		done <- err
	}()
	request := <-pending
	if err := broker.Decide(context.Background(), request.RequestID, true, remoteauth.AccessLevelViewOnly); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := broker.Authorize(context.Background(), remoteauth.AssistAuthorizeRequest{
		AssistCode: code.Code, ClientPublicKey: client.PublicKey, SubjectKeyFingerprint: client.Fingerprint,
	}, nil); !errors.Is(err, remoteauth.ErrAssistCodeInvalid) {
		t.Fatalf("consumed assist code error = %v", err)
	}
}

func TestBrokerDeniesAndCancelsPendingConsent(t *testing.T) {
	broker := NewBroker(BrokerOptions{Random: bytes.NewReader(bytes.Repeat([]byte{0x53}, 4096))})
	code, err := broker.CreateCode(context.Background(), CreateCodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	client, _ := remoteauth.GenerateClientAccessIdentity("assist-deny", bytes.NewReader(bytes.Repeat([]byte{0x44}, 64)))
	pending := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		_, err := broker.Authorize(context.Background(), remoteauth.AssistAuthorizeRequest{
			AssistCode: code.Code, ClientPublicKey: client.PublicKey, SubjectKeyFingerprint: client.Fingerprint,
		}, func(requestID string, _ time.Time) error {
			pending <- requestID
			return nil
		})
		done <- err
	}()
	requestID := <-pending
	if err := broker.Decide(context.Background(), requestID, false, ""); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, remoteauth.ErrAssistHostDenied) {
		t.Fatalf("assist denial error = %v", err)
	}
	if err := broker.CancelCode(context.Background(), code.Code); err != nil {
		t.Fatal(err)
	}
}

type fakeAssistRegistrar struct {
	mu         sync.Mutex
	calls      int
	blockFirst bool
	started    chan string
	release    chan struct{}
	err        error
	cancelErr  error
	canceled   []string
}

func (registrar *fakeAssistRegistrar) RegisterAssistCode(ctx context.Context, code string, _ time.Time) error {
	registrar.mu.Lock()
	registrar.calls++
	call := registrar.calls
	block := registrar.blockFirst && call == 1
	started := registrar.started
	release := registrar.release
	registrar.mu.Unlock()
	if started != nil {
		select {
		case started <- code:
		default:
		}
	}
	if block {
		select {
		case <-release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	registrar.mu.Lock()
	defer registrar.mu.Unlock()
	return registrar.err
}

func (registrar *fakeAssistRegistrar) CancelAssistCode(_ context.Context, code string) error {
	registrar.mu.Lock()
	defer registrar.mu.Unlock()
	registrar.canceled = append(registrar.canceled, code)
	return registrar.cancelErr
}

func (registrar *fakeAssistRegistrar) setError(err error) {
	registrar.mu.Lock()
	registrar.err = err
	registrar.mu.Unlock()
}

func (registrar *fakeAssistRegistrar) canceledCodes() []string {
	registrar.mu.Lock()
	defer registrar.mu.Unlock()
	return append([]string(nil), registrar.canceled...)
}

func newMultiCodeBroker(registrar CloudAssistRegistrar) *Broker {
	sequence := make([]byte, 0, 4096)
	for index := 0; index < 4096; index++ {
		sequence = append(sequence, byte(1+index%9))
	}
	return NewBroker(BrokerOptions{Random: bytes.NewReader(sequence), Cloud: registrar, ConsentTimeout: time.Second})
}

func assistTestClient(t *testing.T) remoteauth.ClientAccessIdentity {
	t.Helper()
	client, err := remoteauth.GenerateClientAccessIdentity("assist-lock-test", bytes.NewReader(bytes.Repeat([]byte{0x61}, 64)))
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestCreateCodeKeepsBrokerAvailableWhileCloudRegistrationBlocks(t *testing.T) {
	registrar := &fakeAssistRegistrar{blockFirst: true, started: make(chan string, 1), release: make(chan struct{})}
	broker := newMultiCodeBroker(registrar)

	type createResult struct {
		code IssuedAssistCode
		err  error
	}
	firstDone := make(chan createResult, 1)
	go func() {
		code, err := broker.CreateCode(context.Background(), CreateCodeOptions{})
		firstDone <- createResult{code: code, err: err}
	}()
	var firstRaw string
	select {
	case firstRaw = <-registrar.started:
	case <-time.After(2 * time.Second):
		t.Fatal("Cloud registration did not start")
	}

	// Every other broker operation must proceed while the first registration
	// is blocked on the fake network call.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	second, err := broker.CreateCode(ctx, CreateCodeOptions{})
	if err != nil {
		t.Fatalf("second CreateCode blocked or failed: %v", err)
	}
	client := assistTestClient(t)
	pending := make(chan string, 1)
	authorizeDone := make(chan error, 1)
	go func() {
		_, err := broker.Authorize(ctx, remoteauth.AssistAuthorizeRequest{
			AssistCode: second.Code, ClientPublicKey: client.PublicKey, SubjectKeyFingerprint: client.Fingerprint,
		}, func(requestID string, _ time.Time) error {
			pending <- requestID
			return nil
		})
		authorizeDone <- err
	}()
	requestID := <-pending
	if err := broker.Decide(ctx, requestID, true, remoteauth.AccessLevelFull); err != nil {
		t.Fatalf("Decide while registration blocked: %v", err)
	}
	if err := <-authorizeDone; err != nil {
		t.Fatalf("Authorize while registration blocked: %v", err)
	}
	third, err := broker.CreateCode(ctx, CreateCodeOptions{})
	if err != nil {
		t.Fatalf("third CreateCode blocked or failed: %v", err)
	}
	if err := broker.CancelCode(ctx, third.Code); err != nil {
		t.Fatalf("CancelCode while registration blocked: %v", err)
	}

	close(registrar.release)
	select {
	case result := <-firstDone:
		if result.err != nil || result.code.RawCode == "" {
			t.Fatalf("blocked registration result = %+v err=%v", result.code, result.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("CreateCode did not finish after registration was released")
	}
	if err := broker.CancelCode(context.Background(), remoteauth.FormatAssistCode(firstRaw)); err != nil {
		t.Fatalf("cancel first code: %v", err)
	}
	if _, err := broker.Authorize(context.Background(), remoteauth.AssistAuthorizeRequest{
		AssistCode: remoteauth.FormatAssistCode(firstRaw), ClientPublicKey: client.PublicKey, SubjectKeyFingerprint: client.Fingerprint,
	}, nil); !errors.Is(err, remoteauth.ErrAssistCodeInvalid) {
		t.Fatalf("cancelled registered code authorize error = %v", err)
	}
}

func TestCreateCodeRegistrationFailureRollsBackLocalCode(t *testing.T) {
	registrar := &fakeAssistRegistrar{started: make(chan string, 1), err: errors.New("cloud unavailable")}
	broker := newMultiCodeBroker(registrar)
	_, err := broker.CreateCode(context.Background(), CreateCodeOptions{})
	if err == nil {
		t.Fatal("CreateCode accepted a failed registration")
	}
	raw := <-registrar.started
	client := assistTestClient(t)
	if _, err := broker.Authorize(context.Background(), remoteauth.AssistAuthorizeRequest{
		AssistCode: remoteauth.FormatAssistCode(raw), ClientPublicKey: client.PublicKey, SubjectKeyFingerprint: client.Fingerprint,
	}, nil); !errors.Is(err, remoteauth.ErrAssistCodeInvalid) {
		t.Fatalf("rolled-back code error = %v", err)
	}
	if pending := broker.ListPending(); len(pending) != 0 {
		t.Fatalf("failed registration left pending consent: %+v", pending)
	}
}

func TestCreateCodeRegistrationFailureDeniesPendingConsent(t *testing.T) {
	registrar := &fakeAssistRegistrar{blockFirst: true, started: make(chan string, 1), release: make(chan struct{})}
	broker := newMultiCodeBroker(registrar)
	createDone := make(chan error, 1)
	go func() {
		_, err := broker.CreateCode(context.Background(), CreateCodeOptions{})
		createDone <- err
	}()
	var raw string
	select {
	case raw = <-registrar.started:
	case <-time.After(2 * time.Second):
		t.Fatal("Cloud registration did not start")
	}
	client := assistTestClient(t)
	pending := make(chan string, 1)
	authorizeDone := make(chan error, 1)
	go func() {
		_, err := broker.Authorize(context.Background(), remoteauth.AssistAuthorizeRequest{
			AssistCode: remoteauth.FormatAssistCode(raw), ClientPublicKey: client.PublicKey, SubjectKeyFingerprint: client.Fingerprint,
		}, func(requestID string, _ time.Time) error {
			pending <- requestID
			return nil
		})
		authorizeDone <- err
	}()
	<-pending
	registrar.setError(errors.New("cloud registration failed"))
	close(registrar.release)
	if err := <-createDone; err == nil {
		t.Fatal("CreateCode accepted a failed registration")
	}
	if err := <-authorizeDone; !errors.Is(err, remoteauth.ErrAssistHostDenied) {
		t.Fatalf("pending consent error = %v, want host denied", err)
	}
	if pending := broker.ListPending(); len(pending) != 0 {
		t.Fatalf("failed registration left pending consent: %+v", pending)
	}
}

func TestCreateCodeCancelsCloudCodeConsumedDuringRegistration(t *testing.T) {
	registrar := &fakeAssistRegistrar{blockFirst: true, started: make(chan string, 1), release: make(chan struct{})}
	broker := newMultiCodeBroker(registrar)
	createDone := make(chan error, 1)
	go func() {
		_, err := broker.CreateCode(context.Background(), CreateCodeOptions{})
		createDone <- err
	}()
	var raw string
	select {
	case raw = <-registrar.started:
	case <-time.After(2 * time.Second):
		t.Fatal("Cloud registration did not start")
	}
	client := assistTestClient(t)
	pending := make(chan string, 1)
	authorizeDone := make(chan error, 1)
	go func() {
		_, err := broker.Authorize(context.Background(), remoteauth.AssistAuthorizeRequest{
			AssistCode: remoteauth.FormatAssistCode(raw), ClientPublicKey: client.PublicKey, SubjectKeyFingerprint: client.Fingerprint,
		}, func(requestID string, _ time.Time) error {
			pending <- requestID
			return nil
		})
		authorizeDone <- err
	}()
	requestID := <-pending
	if err := broker.Decide(context.Background(), requestID, true, remoteauth.AccessLevelFull); err != nil {
		t.Fatal(err)
	}
	if err := <-authorizeDone; err != nil {
		t.Fatal(err)
	}
	close(registrar.release)
	if err := <-createDone; !errors.Is(err, ErrCodeClaimedDuringRegistration) {
		t.Fatalf("consumed code CreateCode error = %v", err)
	}
	if canceled := registrar.canceledCodes(); len(canceled) != 1 || canceled[0] != raw {
		t.Fatalf("orphan Cloud code was not cancelled: %+v", canceled)
	}
}

func TestCreateCodeContextCancellationRollsBack(t *testing.T) {
	registrar := &fakeAssistRegistrar{blockFirst: true, started: make(chan string, 1), release: make(chan struct{})}
	defer close(registrar.release)
	broker := newMultiCodeBroker(registrar)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := broker.CreateCode(ctx, CreateCodeOptions{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancelled registration error = %v", err)
	}
	raw := <-registrar.started
	client := assistTestClient(t)
	if _, err := broker.Authorize(context.Background(), remoteauth.AssistAuthorizeRequest{
		AssistCode: remoteauth.FormatAssistCode(raw), ClientPublicKey: client.PublicKey, SubjectKeyFingerprint: client.Fingerprint,
	}, nil); !errors.Is(err, remoteauth.ErrAssistCodeInvalid) {
		t.Fatalf("cancelled registration left code usable: %v", err)
	}
}

func TestBrokerTimeoutDoesNotConsumeCode(t *testing.T) {
	broker := NewBroker(BrokerOptions{
		Random: bytes.NewReader(bytes.Repeat([]byte{0x55}, 4096)), ConsentTimeout: 20 * time.Millisecond,
	})
	code, err := broker.CreateCode(context.Background(), CreateCodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	client, _ := remoteauth.GenerateClientAccessIdentity("assist-timeout", bytes.NewReader(bytes.Repeat([]byte{0x46}, 64)))
	_, err = broker.Authorize(context.Background(), remoteauth.AssistAuthorizeRequest{
		AssistCode: code.Code, ClientPublicKey: client.PublicKey, SubjectKeyFingerprint: client.Fingerprint,
	}, nil)
	if !errors.Is(err, remoteauth.ErrAssistConsentTimeout) {
		t.Fatalf("assist timeout error = %v", err)
	}
	if len(broker.ListPending()) != 0 {
		t.Fatal("timed-out request remained pending")
	}
}

func TestCreateCodeCloudUnavailableKeepsLocalCode(t *testing.T) {
	registrar := &fakeAssistRegistrar{err: ErrCloudUnavailable}
	broker := newMultiCodeBroker(registrar)
	code, err := broker.CreateCode(context.Background(), CreateCodeOptions{})
	if err != nil {
		t.Fatalf("Cloud-unavailable CreateCode failed locally: %v", err)
	}
	if code.CloudRegistered {
		t.Fatal("Cloud-unavailable code claimed Cloud registration")
	}
	if canceled := registrar.canceledCodes(); len(canceled) != 0 {
		t.Fatalf("Cloud-unavailable code invoked cancel: %+v", canceled)
	}

	client := assistTestClient(t)
	pending := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		_, authorizeErr := broker.Authorize(context.Background(), remoteauth.AssistAuthorizeRequest{
			AssistCode: code.Code, ClientPublicKey: client.PublicKey, SubjectKeyFingerprint: client.Fingerprint,
		}, func(requestID string, _ time.Time) error {
			pending <- requestID
			return nil
		})
		done <- authorizeErr
	}()
	requestID := <-pending
	if err := broker.Decide(context.Background(), requestID, true, remoteauth.AccessLevelFull); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("LAN-assisted code was not usable: %v", err)
	}
}

func TestCreateCodeCloudSuccessMarksRegistered(t *testing.T) {
	registrar := &fakeAssistRegistrar{}
	broker := newMultiCodeBroker(registrar)
	code, err := broker.CreateCode(context.Background(), CreateCodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !code.CloudRegistered {
		t.Fatal("successful Cloud registration was not reported")
	}
}

func TestCancelCodeCloudUnavailableStillSucceedsLocally(t *testing.T) {
	registrar := &fakeAssistRegistrar{err: ErrCloudUnavailable, cancelErr: ErrCloudUnavailable}
	broker := newMultiCodeBroker(registrar)
	code, err := broker.CreateCode(context.Background(), CreateCodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := broker.CancelCode(context.Background(), code.Code); err != nil {
		t.Fatalf("local cancel failed when Cloud was unavailable: %v", err)
	}
	client := assistTestClient(t)
	if _, err := broker.Authorize(context.Background(), remoteauth.AssistAuthorizeRequest{
		AssistCode: code.Code, ClientPublicKey: client.PublicKey, SubjectKeyFingerprint: client.Fingerprint,
	}, nil); !errors.Is(err, remoteauth.ErrAssistCodeInvalid) {
		t.Fatalf("cancelled local code remained usable: %v", err)
	}
}
