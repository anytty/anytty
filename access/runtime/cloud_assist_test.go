package accessruntime

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/anytty/anytty/access/assist"
	cloud "github.com/anytty/anytty/access/cloud"
)

func TestCloudAssistRegistrarWithoutCloudKeepsLocalCode(t *testing.T) {
	control := &CloudControl{}
	broker := assist.NewBroker(assist.BrokerOptions{
		Random: bytes.NewReader(bytes.Repeat([]byte{0x61}, 4096)),
		Cloud:  CloudAssistRegistrar{Control: control},
	})
	code, err := broker.CreateCode(context.Background(), assist.CreateCodeOptions{})
	if err != nil {
		t.Fatalf("local code issuance failed without Cloud: %v", err)
	}
	if code.RawCode == "" || code.CloudRegistered {
		t.Fatalf("issued code = %+v, want local-only code", code)
	}
}

func TestCloudAssistRegistrarInactiveRuntimeKeepsLocalCode(t *testing.T) {
	control := &CloudControl{runtime: new(cloud.Runtime)}
	broker := assist.NewBroker(assist.BrokerOptions{
		Random: bytes.NewReader(bytes.Repeat([]byte{0x62}, 4096)),
		Cloud:  CloudAssistRegistrar{Control: control},
	})
	code, err := broker.CreateCode(context.Background(), assist.CreateCodeOptions{})
	if err != nil {
		t.Fatalf("code issuance failed while Edge was inactive: %v", err)
	}
	if code.CloudRegistered {
		t.Fatal("inactive Edge reported Cloud registration")
	}
}

func TestMapCloudAssistError(t *testing.T) {
	if err := mapCloudAssistError(nil); err != nil {
		t.Fatalf("nil error = %v", err)
	}
	unavailable := mapCloudAssistError(cloud.ErrAssistCloudUnavailable)
	if !errors.Is(unavailable, assist.ErrCloudUnavailable) {
		t.Fatalf("unavailable mapping = %v", unavailable)
	}
	for _, source := range []error{cloud.ErrAssistRegistrationTimeout, cloud.ErrAssistRegistrationDisconnected} {
		if mapped := mapCloudAssistError(source); !errors.Is(mapped, assist.ErrCloudUnavailable) {
			t.Fatalf("%v mapping = %v", source, mapped)
		}
	}
	rejection := &cloud.AssistRegistrationError{Code: "ASSIST_CODE_INVALID", Message: "bad code"}
	if mapped := mapCloudAssistError(rejection); !errors.Is(mapped, cloud.ErrAssistRegistrationRejected) {
		t.Fatalf("rejection mapping = %v", mapped)
	}
	if mapped := mapCloudAssistError(context.Canceled); !errors.Is(mapped, context.Canceled) {
		t.Fatalf("cancellation mapping = %v", mapped)
	}
}

func TestCloudAssistRegistrarCancelUnavailableIsLocal(t *testing.T) {
	control := &CloudControl{}
	registrar := CloudAssistRegistrar{Control: control}
	if err := registrar.CancelAssistCode(context.Background(), "842917304"); !errors.Is(err, assist.ErrCloudUnavailable) {
		t.Fatalf("cancel without Cloud = %v", err)
	}
	if err := registrar.RegisterAssistCode(context.Background(), "842917304", time.Now().Add(time.Minute)); !errors.Is(err, assist.ErrCloudUnavailable) {
		t.Fatalf("register without Cloud = %v", err)
	}
}
