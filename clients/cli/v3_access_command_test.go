package cli

import (
	"testing"

	"github.com/anytty/anytty/proto/access/remoteauthpb"
)

func TestFormatClientAccessPolicy(t *testing.T) {
	for name, test := range map[string]struct {
		policy *remoteauthpb.AccessPolicy
		want   string
	}{
		"full":      {policy: &remoteauthpb.AccessPolicy{Level: remoteauthpb.AccessLevel_ACCESS_LEVEL_FULL, Mode: remoteauthpb.GrantMode_GRANT_MODE_PERSISTENT, Origin: remoteauthpb.GrantOrigin_GRANT_ORIGIN_QR_CLAIM}, want: "full,persistent,qr_claim"},
		"view only": {policy: &remoteauthpb.AccessPolicy{Level: remoteauthpb.AccessLevel_ACCESS_LEVEL_VIEW_ONLY, Mode: remoteauthpb.GrantMode_GRANT_MODE_EPHEMERAL, Origin: remoteauthpb.GrantOrigin_GRANT_ORIGIN_ASSIST_CODE}, want: "view-only,ephemeral,assist_code"},
		"admin":     {policy: &remoteauthpb.AccessPolicy{Level: remoteauthpb.AccessLevel_ACCESS_LEVEL_FULL, Mode: remoteauthpb.GrantMode_GRANT_MODE_PERSISTENT, Origin: remoteauthpb.GrantOrigin_GRANT_ORIGIN_QR_CLAIM, ManageAccess: true}, want: "full,persistent,qr_claim,manage-access"},
		"missing":   {want: "unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := formatClientAccessPolicy(test.policy); got != test.want {
				t.Fatalf("policy = %q, want %q", got, test.want)
			}
		})
	}
}
