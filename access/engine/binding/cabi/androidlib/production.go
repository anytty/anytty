//go:build cgo

package main

import (
	"context"

	"github.com/anytty/anytty/access/engine/binding"
	"github.com/anytty/anytty/access/engine/binding/enginehost"
	"github.com/anytty/anytty/access/engine/mobileconfig"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	"github.com/anytty/anytty/proto/access/bindingpb"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
)

var androidSessionAuthority = clientruntime.NewSessionGenerationAuthority()

// androidProductionHost 只装配 Android generation 与共享 engine host。
// credential/auth/Hello/API 逻辑不得在 JNI 包内形成平台分叉。
type androidProductionHost struct {
	*enginehost.Host
	broker *binding.PlatformBroker
}

func newAndroidProductionHost() (*androidProductionHost, error) {
	configureAndroidLogging()
	broker := binding.NewPlatformBroker()
	host, err := enginehost.New(enginehost.Options{
		Broker: broker, RouteControl: androidRouteControl, ClientName: "anytty-android", CredentialPrefix: "android-access-",
		SessionAuthority: androidSessionAuthority, CloudProduct: cloudv1.ClientProduct_CLIENT_PRODUCT_ANDROID, EnableLocalDiscovery: true,
		CloudProfileResolve: func(_ context.Context, reference string) (*bindingpb.CloudProfileRecord, error) {
			return mobileconfig.ResolveCloudProfile(reference)
		},
	})
	if err != nil {
		_ = broker.Close()
		return nil, err
	}
	return &androidProductionHost{Host: host, broker: broker}, nil
}

func (host *androidProductionHost) close() error { return host.Close() }
