
¾×
bindingpb/client_binding.protoanytty.client.binding.v1apipb/application.protoapipb/common.protoremoteauthpb/remote_auth.proto"Ñ

ConnectionSnapshot
route_id (	RrouteIdL

route_kind (2-.anytty.client.binding.v1.ConnectionRouteKindR	routeKindU
observed_path (20.anytty.client.binding.v1.ConnectionObservedPathRobservedPath)
selection_reason (	RselectionReason/
sampled_at_unix_nano (RsampledAtUnixNano(
round_trip_nanos (RroundTripNanosc
local_candidate_type (21.anytty.client.binding.v1.ConnectionCandidateTypeRlocalCandidateTypee
remote_candidate_type (21.anytty.client.binding.v1.ConnectionCandidateTypeRremoteCandidateTypeT
local_protocol	 (2-.anytty.client.binding.v1.ConnectionTransportRlocalProtocolV
remote_protocol
 (2-.anytty.client.binding.v1.ConnectionTransportRremoteProtocolV
relay_transport (2-.anytty.client.binding.v1.ConnectionTransportRrelayTransport#
network_class (	RnetworkClass

bytes_sent (R	bytesSent%
bytes_received (RbytesReceived!
packets_sent (RpacketsSent
loss_events (R
lossEvents
	connected (R	connected
local_ip (	RlocalIp
	remote_ip (	RremoteIp

local_port (R	localPort
remote_port (R
remotePort*
candidate_pair_id (	RcandidatePairId(
local_related_ip (	RlocalRelatedIp,
local_related_port (RlocalRelatedPort*
remote_related_ip (	RremoteRelatedIp.
remote_related_port (RremoteRelatedPort"“
ConnectionPolicyY
route_preference (2..anytty.remote.auth.v1.EndpointRoutePreferenceRroutePreferenceO
cloud_relay_mode (2%.anytty.remote.auth.v1.CloudRelayModeRcloudRelayModeS
relay_transport (2*.anytty.remote.auth.v1.CloudRelayTransportRrelayTransport"å
!ConnectionPolicyRouteAvailabilityL

route_kind (2-.anytty.client.binding.v1.ConnectionRouteKindR	routeKind
	available (R	availableT
reason (2<.anytty.client.binding.v1.ConnectionPolicyAvailabilityReasonRreason"°
ConnectionPolicyStateB
policy (2*.anytty.client.binding.v1.ConnectionPolicyRpolicyS
routes (2;.anytty.client.binding.v1.ConnectionPolicyRouteAvailabilityRroutes"\
ConnectionPolicyGetRequest

request_id (	R	requestId
endpoint_id (	R
endpointId"Û
ConnectionPolicyGetResult

request_id (	R	requestId)
operation_handle (RoperationHandleE
state (2/.anytty.client.binding.v1.ConnectionPolicyStateRstate-
error (2.anytty.api.v1.ApiErrorRerror"¢
ConnectionPolicyApplyRequest

request_id (	R	requestId
endpoint_id (	R
endpointIdB
policy (2*.anytty.client.binding.v1.ConnectionPolicyRpolicy"Ý
ConnectionPolicyApplyResult

request_id (	R	requestId)
operation_handle (RoperationHandleE
state (2/.anytty.client.binding.v1.ConnectionPolicyStateRstate-
error (2.anytty.api.v1.ApiErrorRerror"d
ConnectionSnapshotGetRequest

request_id (	R	requestId%
session_handle (RsessionHandle"‹
ConnectionSnapshotGetResult

request_id (	R	requestId)
operation_handle (RoperationHandle%
session_handle (RsessionHandleL

connection (2,.anytty.client.binding.v1.ConnectionSnapshotR
connection-
error (2.anytty.api.v1.ApiErrorRerror"`
SessionInvalidateRequest

request_id (	R	requestId%
session_handle (RsessionHandle"¹
SessionInvalidateResult

request_id (	R	requestId)
operation_handle (RoperationHandle%
session_handle (RsessionHandle-
error (2.anytty.api.v1.ApiErrorRerror"[
EndpointDisconnectRequest

request_id (	R	requestId
endpoint_id (	R
endpointId"´
EndpointDisconnectResult

request_id (	R	requestId)
operation_handle (RoperationHandle
endpoint_id (	R
endpointId-
error (2.anytty.api.v1.ApiErrorRerror"a
EndpointCloudPresenceGetRequest

request_id (	R	requestId
endpoint_id (	R
endpointId"Ñ
EndpointCloudPresenceGetResult

request_id (	R	requestId)
operation_handle (RoperationHandle
endpoint_id (	R
endpointId
online (Ronline-
error (2.anytty.api.v1.ApiErrorRerror
	device_id (	RdeviceId-
device_fingerprint (	RdeviceFingerprint
	daemon_id (	RdaemonId
edge_id	 (	RedgeId
	edge_name
 (	RedgeName
edge_region (	R
edgeRegion0
edge_public_endpoint (	RedgePublicEndpoint(
edge_server_name (	RedgeServerName%
locator_source (	RlocatorSource:
refreshed_from_controller (RrefreshedFromController"Â
OpenSessionRequest

request_id (	R	requestId
endpoint_id (	R
endpointId%
route_override (	RrouteOverride?
intent (2'.anytty.client.binding.v1.ConnectIntentRintentJ"’
ImportPairingRequest

request_id (	R	requestId)
portable_payload (	RportablePayload0
expected_endpoint_id (	RexpectedEndpointId"Õ
ImportPairingResult

request_id (	R	requestId)
operation_handle (RoperationHandleC
endpoint (2'.anytty.remote.auth.v1.EndpointConfigV1Rendpoint
	ticket_id (	RticketId4
client_key_fingerprint (	RclientKeyFingerprint/
expires_at_unix_nano (RexpiresAtUnixNano5
authorization_required (RauthorizationRequired-
error (2.anytty.api.v1.ApiErrorRerrorE
registry	 (2).anytty.remote.auth.v1.EndpointRegistryV1Rregistry"_
DeleteCredentialRequest

request_id (	R	requestId%
credential_ref (	RcredentialRef"‘
DeleteCredentialResult

request_id (	R	requestId)
operation_handle (RoperationHandle-
error (2.anytty.api.v1.ApiErrorRerror";
EndpointRegistryGetRequest

request_id (	R	requestId"Û
EndpointRegistryGetResult

request_id (	R	requestId)
operation_handle (RoperationHandleE
registry (2).anytty.remote.auth.v1.EndpointRegistryV1Rregistry-
error (2.anytty.api.v1.ApiErrorRerror"ž
EndpointUpsertRequest

request_id (	R	requestIdC
endpoint (2'.anytty.remote.auth.v1.EndpointConfigV1Rendpoint!
make_default (RmakeDefault"›
EndpointUpsertResult

request_id (	R	requestId)
operation_handle (RoperationHandleC
endpoint (2'.anytty.remote.auth.v1.EndpointConfigV1RendpointE
registry (2).anytty.remote.auth.v1.EndpointRegistryV1Rregistry-
error (2.anytty.api.v1.ApiErrorRerror"W
EndpointDeleteRequest

request_id (	R	requestId
endpoint_id (	R
endpointId"÷
EndpointDeleteResult

request_id (	R	requestId)
operation_handle (RoperationHandle
endpoint_id (	R
endpointIdE
registry (2).anytty.remote.auth.v1.EndpointRegistryV1Rregistry-
error (2.anytty.api.v1.ApiErrorRerror"z
SSHCredentialProvisionRequest

request_id (	R	requestId
endpoint_id (	R
endpointId
route_id (	RrouteId"š
SSHCredentialProvisionResult

request_id (	R	requestId)
operation_handle (RoperationHandleC
endpoint (2'.anytty.remote.auth.v1.EndpointConfigV1RendpointE
registry (2).anytty.remote.auth.v1.EndpointRegistryV1Rregistry%
credential_ref (	RcredentialRef%
authorized_key (	RauthorizedKey'
key_fingerprint (	RkeyFingerprint-
error (2.anytty.api.v1.ApiErrorRerror"‰
BrowserProxyListenRequest

request_id (	R	requestId%
session_handle (RsessionHandle
stop (Rstop
port (Rport"Î
BrowserProxyListenResult

request_id (	R	requestId)
operation_handle (RoperationHandle%
session_handle (RsessionHandle
port (Rport-
error (2.anytty.api.v1.ApiErrorRerror"=
CloudAccountStatusGetRequest

request_id (	R	requestId"—
CloudAccountStatusResult

request_id (	R	requestId)
operation_handle (RoperationHandle
	signed_in (RsignedIn

account_id (	R	accountId
email (	Remail!
display_name (	RdisplayName+
controller_origin (	RcontrollerOrigin.
synced_device_count (RsyncedDeviceCount0
offline_device_count	 (RofflineDeviceCount-
error
 (2.anytty.api.v1.ApiErrorRerror"Œ
CloudAccountLoginStartRequest

request_id (	R	requestId
device_name (	R
deviceName+
controller_origin (	RcontrollerOrigin"…
CloudAccountLoginStartResult

request_id (	R	requestId)
operation_handle (RoperationHandle
device_code (	R
deviceCode
	user_code (	RuserCode)
verification_uri (	RverificationUri+
expires_at_unix_ms (RexpiresAtUnixMs)
interval_seconds (RintervalSeconds+
controller_origin (	RcontrollerOrigin-
error	 (2.anytty.api.v1.ApiErrorRerror"‹
CloudAccountLoginPollRequest

request_id (	R	requestId
device_code (	R
deviceCode+
controller_origin (	RcontrollerOrigin"§
CloudAccountLoginPollResult

request_id (	R	requestId)
operation_handle (RoperationHandle
status (	Rstatus)
interval_seconds (RintervalSecondsL
account (22.anytty.client.binding.v1.CloudAccountStatusResultRaccount-
error (2.anytty.api.v1.ApiErrorRerror"]
CloudAccountLogoutRequest

request_id (	R	requestId!
all_sessions (RallSessions"˜
CloudAccountLogoutResult

request_id (	R	requestId)
operation_handle (RoperationHandle%
removed_routes (RremovedRoutes+
removed_endpoints (RremovedEndpoints/
removed_credentials (RremovedCredentials-
error (2.anytty.api.v1.ApiErrorRerror"¸
CloudAccountSyncedDevice
	daemon_id (	RdaemonId
endpoint_id (	R
endpointId!
display_name (	RdisplayName
status (	Rstatus#
error_message (	RerrorMessage"?
CloudAccountDevicesSyncRequest

request_id (	R	requestId"ƒ
CloudAccountDevicesSyncResult

request_id (	R	requestId)
operation_handle (RoperationHandle!
paired_count (RpairedCount0
already_synced_count (RalreadySyncedCount#
offline_count (RofflineCount!
failed_count (RfailedCountL
devices (22.anytty.client.binding.v1.CloudAccountSyncedDeviceRdevices-
error (2.anytty.api.v1.ApiErrorRerror" 
 CloudAccountPasswordLoginRequest

request_id (	R	requestId
login (	Rlogin
password (	Rpassword+
controller_origin (	RcontrollerOrigin"è
CloudAccountPasswordLoginResult

request_id (	R	requestId)
operation_handle (RoperationHandleL
account (22.anytty.client.binding.v1.CloudAccountStatusResultRaccount-
error (2.anytty.api.v1.ApiErrorRerror"t
 CloudAccountDeviceApproveRequest

request_id (	R	requestId
	user_code (	RuserCode
allow (Rallow"¶
CloudAccountDeviceApproveResult

request_id (	R	requestId)
operation_handle (RoperationHandle
approved (Rapproved-
error (2.anytty.api.v1.ApiErrorRerror"]
SelfRelayConfig
enabled (Renabled
endpoint (	Rendpoint
token (	Rtoken":
SelfRelayConfigGetRequest

request_id (	R	requestId"}
SelfRelayConfigSetRequest

request_id (	R	requestIdA
config (2).anytty.client.binding.v1.SelfRelayConfigRconfig"Ó
SelfRelayConfigResult

request_id (	R	requestId)
operation_handle (RoperationHandleA
config (2).anytty.client.binding.v1.SelfRelayConfigRconfig-
error (2.anytty.api.v1.ApiErrorRerror"€
EngineCommandW
import_pairing (2..anytty.client.binding.v1.ImportPairingRequestH RimportPairing`
delete_credential (21.anytty.client.binding.v1.DeleteCredentialRequestH RdeleteCredentialj
endpoint_registry_get (24.anytty.client.binding.v1.EndpointRegistryGetRequestH RendpointRegistryGetZ
endpoint_upsert (2/.anytty.client.binding.v1.EndpointUpsertRequestH RendpointUpsertZ
endpoint_delete (2/.anytty.client.binding.v1.EndpointDeleteRequestH RendpointDeletes
ssh_credential_provision (27.anytty.client.binding.v1.SSHCredentialProvisionRequestH RsshCredentialProvisionj
connection_policy_get	 (24.anytty.client.binding.v1.ConnectionPolicyGetRequestH RconnectionPolicyGetp
connection_policy_apply
 (26.anytty.client.binding.v1.ConnectionPolicyApplyRequestH RconnectionPolicyApplyp
connection_snapshot_get (26.anytty.client.binding.v1.ConnectionSnapshotGetRequestH RconnectionSnapshotGetc
session_invalidate (22.anytty.client.binding.v1.SessionInvalidateRequestH RsessionInvalidatef
endpoint_disconnect (23.anytty.client.binding.v1.EndpointDisconnectRequestH RendpointDisconnectz
endpoint_cloud_presence_get (29.anytty.client.binding.v1.EndpointCloudPresenceGetRequestH RendpointCloudPresenceGetg
browser_proxy_listen (23.anytty.client.binding.v1.BrowserProxyListenRequestH RbrowserProxyListenq
cloud_account_status_get (26.anytty.client.binding.v1.CloudAccountStatusGetRequestH RcloudAccountStatusGett
cloud_account_login_start (27.anytty.client.binding.v1.CloudAccountLoginStartRequestH RcloudAccountLoginStartq
cloud_account_login_poll (26.anytty.client.binding.v1.CloudAccountLoginPollRequestH RcloudAccountLoginPollg
cloud_account_logout (23.anytty.client.binding.v1.CloudAccountLogoutRequestH RcloudAccountLogoutw
cloud_account_devices_sync (28.anytty.client.binding.v1.CloudAccountDevicesSyncRequestH RcloudAccountDevicesSynch
self_relay_config_get (23.anytty.client.binding.v1.SelfRelayConfigGetRequestH RselfRelayConfigGeth
self_relay_config_set (23.anytty.client.binding.v1.SelfRelayConfigSetRequestH RselfRelayConfigSet}
cloud_account_password_login (2:.anytty.client.binding.v1.CloudAccountPasswordLoginRequestH RcloudAccountPasswordLogin}
cloud_account_device_approve (2:.anytty.client.binding.v1.CloudAccountDeviceApproveRequestH RcloudAccountDeviceApproveB	
command"À
OpenSessionResult

request_id (	R	requestId)
operation_handle (RoperationHandle%
session_handle (RsessionHandle=
session (2#.anytty.api.v1.EndpointSessionStampRsession-
error (2.anytty.api.v1.ApiErrorRerrorL

connection (2,.anytty.client.binding.v1.ConnectionSnapshotR
connection"Ç
ExecuteResult)
operation_handle (RoperationHandle%
session_handle (RsessionHandle5
result (2.anytty.api.v1.ResultEnvelopeRresult-
error (2.anytty.api.v1.ApiErrorRerror"m
ApplicationEvent%
session_handle (RsessionHandle2
event (2.anytty.api.v1.EventEnvelopeRevent"Š
OpenResourceStreamRequest9
resource (2.anytty.api.v1.ResourceHandleRresource2
initial_upload_offset (RinitialUploadOffset"›
ResourceStreamFrame#
stream_handle (RstreamHandleE
type (21.anytty.client.binding.v1.ResourceStreamFrameTypeRtype
payload (Rpayload"o
ResourceStreamClosedEvent#
stream_handle (RstreamHandle-
error (2.anytty.api.v1.ApiErrorRerror"©
SessionClosedEvent%
session_handle (RsessionHandle=
session (2#.anytty.api.v1.EndpointSessionStampRsession-
error (2.anytty.api.v1.ApiErrorRerror"Ô
EndpointConnectionEvent

request_id (	R	requestId)
operation_handle (RoperationHandle
endpoint_id (	R
endpointId=
session (2#.anytty.api.v1.EndpointSessionStampRsessionG
phase (21.anytty.client.binding.v1.EndpointConnectionPhaseRphaseU
observed_path (20.anytty.client.binding.v1.ConnectionObservedPathRobservedPath4
route_selection_reason (	RrouteSelectionReason-
error (2.anytty.api.v1.ApiErrorRerror_
attempted_route_kind	 (2-.anytty.client.binding.v1.ConnectionRouteKindRattemptedRouteKind)
connection_stage
 (	RconnectionStage"’
EventEnvelope
abi_version (R
abiVersion
sequence (RsequenceP
open_session
 (2+.anytty.client.binding.v1.OpenSessionResultH RopenSessionC
execute (2'.anytty.client.binding.v1.ExecuteResultH RexecuteN
application (2*.anytty.client.binding.v1.ApplicationEventH RapplicationU
session_closed (2,.anytty.client.binding.v1.SessionClosedEventH RsessionClosedV
import_pairing (2-.anytty.client.binding.v1.ImportPairingResultH RimportPairing_
delete_credential (20.anytty.client.binding.v1.DeleteCredentialResultH RdeleteCredentialc
resource_stream_frame (2-.anytty.client.binding.v1.ResourceStreamFrameH RresourceStreamFramek
resource_stream_closed (23.anytty.client.binding.v1.ResourceStreamClosedEventH RresourceStreamClosedi
endpoint_registry_get (23.anytty.client.binding.v1.EndpointRegistryGetResultH RendpointRegistryGetY
endpoint_upsert (2..anytty.client.binding.v1.EndpointUpsertResultH RendpointUpsertY
endpoint_delete (2..anytty.client.binding.v1.EndpointDeleteResultH RendpointDeleter
ssh_credential_provision (26.anytty.client.binding.v1.SSHCredentialProvisionResultH RsshCredentialProvisioni
connection_policy_get (23.anytty.client.binding.v1.ConnectionPolicyGetResultH RconnectionPolicyGeto
connection_policy_apply (25.anytty.client.binding.v1.ConnectionPolicyApplyResultH RconnectionPolicyApplyo
connection_snapshot_get (25.anytty.client.binding.v1.ConnectionSnapshotGetResultH RconnectionSnapshotGetb
session_invalidate (21.anytty.client.binding.v1.SessionInvalidateResultH RsessionInvalidated
endpoint_connection (21.anytty.client.binding.v1.EndpointConnectionEventH RendpointConnectione
endpoint_disconnect (22.anytty.client.binding.v1.EndpointDisconnectResultH RendpointDisconnecty
endpoint_cloud_presence_get (28.anytty.client.binding.v1.EndpointCloudPresenceGetResultH RendpointCloudPresenceGetf
browser_proxy_listen (22.anytty.client.binding.v1.BrowserProxyListenResultH RbrowserProxyListenm
cloud_account_status_get  (22.anytty.client.binding.v1.CloudAccountStatusResultH RcloudAccountStatusGets
cloud_account_login_start! (26.anytty.client.binding.v1.CloudAccountLoginStartResultH RcloudAccountLoginStartp
cloud_account_login_poll" (25.anytty.client.binding.v1.CloudAccountLoginPollResultH RcloudAccountLoginPollf
cloud_account_logout# (22.anytty.client.binding.v1.CloudAccountLogoutResultH RcloudAccountLogoutv
cloud_account_devices_sync$ (27.anytty.client.binding.v1.CloudAccountDevicesSyncResultH RcloudAccountDevicesSyncd
self_relay_config_get% (2/.anytty.client.binding.v1.SelfRelayConfigResultH RselfRelayConfigGetd
self_relay_config_set& (2/.anytty.client.binding.v1.SelfRelayConfigResultH RselfRelayConfigSet|
cloud_account_password_login' (29.anytty.client.binding.v1.CloudAccountPasswordLoginResultH RcloudAccountPasswordLogin|
cloud_account_device_approve( (29.anytty.client.binding.v1.CloudAccountDeviceApproveResultH RcloudAccountDeviceApproveB
event"b
CredentialResolveRequest
endpoint_id (	R
endpointId%
credential_ref (	RcredentialRef"b
CredentialPrepareRequest
endpoint_id (	R
endpointId%
credential_ref (	RcredentialRef"@
CredentialDeleteRequest%
credential_ref (	RcredentialRef"Æ
CredentialBindRequest
endpoint_id (	R
endpointId%
credential_ref (	RcredentialRef)
capability_grant (	RcapabilityGrant*
cloud_route_grant (RcloudRouteGrant,
cloud_edge_locator (RcloudEdgeLocator;
backup_cloud_edge_locators (RbackupCloudEdgeLocators#
account_route (RaccountRoute"®
CredentialRecord
endpoint_id (	R
endpointId%
credential_ref (	RcredentialRef

public_key (R	publicKey'
key_fingerprint (	RkeyFingerprint)
capability_grant (	RcapabilityGrant#
newly_created (RnewlyCreated*
cloud_route_grant (RcloudRouteGrant,
cloud_edge_locator (RcloudEdgeLocator;
backup_cloud_edge_locators	 (RbackupCloudEdgeLocators#
account_route
 (RaccountRoute"X
CredentialSignRequest%
credential_ref (	RcredentialRef
payload (Rpayload"6
CredentialSignResponse
	signature (R	signature"L
CloudProfileResolveRequest.
account_profile_ref (	RaccountProfileRef"Õ
CloudProfileRecord.
account_profile_ref (	RaccountProfileRef-
controller_address (	RcontrollerAddress4
controller_server_name (	RcontrollerServerName*
controller_ca_pem (RcontrollerCaPem"o
SSHCredentialLookupRequest%
credential_ref (	RcredentialRef*
create_if_missing (RcreateIfMissing"C
SSHCredentialDeleteRequest%
credential_ref (	RcredentialRef"‰
SSHCredentialRecord%
credential_ref (	RcredentialRef&
public_key_pkix (RpublicKeyPkix#
newly_created (RnewlyCreated"m
SSHCredentialSignRequest%
credential_ref (	RcredentialRef
digest (Rdigest
hash (	Rhash"9
SSHCredentialSignResponse
	signature (R	signature"
EndpointRegistryLoadRequest"{
EndpointRegistryStoreRequest%
registry_proto (RregistryProto4
delete_credential_refs (	RdeleteCredentialRefs"?
EndpointRegistryLoaded%
registry_proto (RregistryProto"i
LocalDiscoveryLookupRequest
	device_id (	RdeviceId-
device_fingerprint (	RdeviceFingerprint"Ê
LocalDiscoveryCandidate
address (	Raddress
port (Rport)
protocol_version (RprotocolVersion/
expires_at_unix_nano (RexpiresAtUnixNano%
network_handle (RnetworkHandle"o
LocalDiscoveryLookupResultQ

candidates (21.anytty.client.binding.v1.LocalDiscoveryCandidateR
candidates"'
AppStateLoadRequest
key (	Rkey"@
AppStateLoaded
payload (Rpayload
found (Rfound"Z
AppStateStoreRequest
key (	Rkey
payload (Rpayload
delete (Rdelete"
PlatformEventJ
"Ö
PlatformRequest

request_id (R	requestIdc
credential_resolve
 (22.anytty.client.binding.v1.CredentialResolveRequestH RcredentialResolvec
credential_prepare (22.anytty.client.binding.v1.CredentialPrepareRequestH RcredentialPrepare`
credential_delete (21.anytty.client.binding.v1.CredentialDeleteRequestH RcredentialDeleteZ
credential_sign (2/.anytty.client.binding.v1.CredentialSignRequestH RcredentialSignZ
credential_bind (2/.anytty.client.binding.v1.CredentialBindRequestH RcredentialBindm
endpoint_registry_load (25.anytty.client.binding.v1.EndpointRegistryLoadRequestH RendpointRegistryLoadp
endpoint_registry_store (26.anytty.client.binding.v1.EndpointRegistryStoreRequestH RendpointRegistryStorej
ssh_credential_lookup (24.anytty.client.binding.v1.SSHCredentialLookupRequestH RsshCredentialLookupd
ssh_credential_sign (22.anytty.client.binding.v1.SSHCredentialSignRequestH RsshCredentialSignj
ssh_credential_delete (24.anytty.client.binding.v1.SSHCredentialDeleteRequestH RsshCredentialDeletej
cloud_profile_resolve (24.anytty.client.binding.v1.CloudProfileResolveRequestH RcloudProfileResolvem
local_discovery_lookup (25.anytty.client.binding.v1.LocalDiscoveryLookupRequestH RlocalDiscoveryLookupU
app_state_load' (2-.anytty.client.binding.v1.AppStateLoadRequestH RappStateLoadX
app_state_store( (2..anytty.client.binding.v1.AppStateStoreRequestH RappStateStoreB	
requestJJ'"Â
PlatformResponse

request_id (R	requestId-
error (2.anytty.api.v1.ApiErrorRerrorL

credential
 (2*.anytty.client.binding.v1.CredentialRecordH R
credential[
credential_sign (20.anytty.client.binding.v1.CredentialSignResponseH RcredentialSign_
endpoint_registry (20.anytty.client.binding.v1.EndpointRegistryLoadedH RendpointRegistryV
ssh_credential (2-.anytty.client.binding.v1.SSHCredentialRecordH RsshCredentiale
ssh_credential_sign (23.anytty.client.binding.v1.SSHCredentialSignResponseH RsshCredentialSignS
cloud_profile (2,.anytty.client.binding.v1.CloudProfileRecordH RcloudProfile_
local_discovery (24.anytty.client.binding.v1.LocalDiscoveryLookupResultH RlocalDiscoveryG
	app_state' (2(.anytty.client.binding.v1.AppStateLoadedH RappStateB

responseJJ#"8
PTYStreamSyncLost#
dropped_bytes (RdroppedBytes".
PTYStreamClosed
	exit_code (RexitCode"
EndpointSupervisorDemand
endpoint_id (	R
endpointIdD
mode (20.anytty.client.binding.v1.EndpointSupervisorModeRmode"Â
 EndpointSupervisorDemandSnapshot#
attachment_id (	RattachmentId'
demand_revision (RdemandRevisionP
	endpoints (22.anytty.client.binding.v1.EndpointSupervisorDemandR	endpoints"
EndpointSupervisorHostSignal
revision (Rrevision
	connected (R	connected
reason (	Rreason

foreground (R
foreground"Â
EndpointSupervisorProjection
endpoint_id (	R
endpointIdD
mode (20.anytty.client.binding.v1.EndpointSupervisorModeRmode
phase (	Rphase)
control_revision (RcontrolRevision

attempt_id (R	attemptId=
session (2#.anytty.api.v1.EndpointSessionStampRsession

error_code (	R	errorCode
message (	Rmessage
probe_count	 (R
probeCount

dial_count
 (R	dialCount#
backoff_count (RbackoffCount"r
EndpointSupervisorSnapshotT
	endpoints (26.anytty.client.binding.v1.EndpointSupervisorProjectionR	endpoints*ˆ
ConnectIntent
CONNECT_INTENT_UNSPECIFIED 
CONNECT_INTENT_INTERACTIVE
CONNECT_INTENT_BACKGROUND
CONNECT_INTENT_PROBE*ˆ
ResourceStreamFrameType*
&RESOURCE_STREAM_FRAME_TYPE_UNSPECIFIED (
$RESOURCE_STREAM_FRAME_TYPE_FILE_DATA'
#RESOURCE_STREAM_FRAME_TYPE_FILE_ACK*
&RESOURCE_STREAM_FRAME_TYPE_FILE_FINISH*
&RESOURCE_STREAM_FRAME_TYPE_FILE_RESULT$
 RESOURCE_STREAM_FRAME_TYPE_ERROR/
+RESOURCE_STREAM_FRAME_TYPE_FILE_FINISH_AUTO)
%RESOURCE_STREAM_FRAME_TYPE_PTY_OUTPUT,
(RESOURCE_STREAM_FRAME_TYPE_PTY_SYNC_LOST)
%RESOURCE_STREAM_FRAME_TYPE_PTY_CLOSED	+
'RESOURCE_STREAM_FRAME_TYPE_BROWSER_DATA
-
)RESOURCE_STREAM_FRAME_TYPE_BROWSER_CLOSED%
!RESOURCE_STREAM_FRAME_TYPE_SCREEN,
(RESOURCE_STREAM_FRAME_TYPE_DESKTOP_VIDEO,
(RESOURCE_STREAM_FRAME_TYPE_DESKTOP_INPUT,
(RESOURCE_STREAM_FRAME_TYPE_DESKTOP_READY.
*RESOURCE_STREAM_FRAME_TYPE_DESKTOP_CONTROL*ê
ConnectionRouteKind%
!CONNECTION_ROUTE_KIND_UNSPECIFIED 
CONNECTION_ROUTE_KIND_LOCAL 
CONNECTION_ROUTE_KIND_DIRECT
CONNECTION_ROUTE_KIND_SSH
CONNECTION_ROUTE_KIND_CLOUD"*#CONNECTION_ROUTE_KIND_MANAGED_CLOUD*’
ConnectionObservedPath(
$CONNECTION_OBSERVED_PATH_UNSPECIFIED #
CONNECTION_OBSERVED_PATH_DIRECT)
%CONNECTION_OBSERVED_PATH_SINGLE_RELAY*ë
ConnectionCandidateType)
%CONNECTION_CANDIDATE_TYPE_UNSPECIFIED "
CONNECTION_CANDIDATE_TYPE_HOST.
*CONNECTION_CANDIDATE_TYPE_SERVER_REFLEXIVE,
(CONNECTION_CANDIDATE_TYPE_PEER_REFLEXIVE#
CONNECTION_CANDIDATE_TYPE_RELAY*w
ConnectionTransport$
 CONNECTION_TRANSPORT_UNSPECIFIED 
CONNECTION_TRANSPORT_UDP
CONNECTION_TRANSPORT_TCP*É
"ConnectionPolicyAvailabilityReason5
1CONNECTION_POLICY_AVAILABILITY_REASON_UNSPECIFIED 3
/CONNECTION_POLICY_AVAILABILITY_REASON_AVAILABLE>
:CONNECTION_POLICY_AVAILABILITY_REASON_ROUTE_NOT_CONFIGURED8
4CONNECTION_POLICY_AVAILABILITY_REASON_ROUTE_DISABLED>
:CONNECTION_POLICY_AVAILABILITY_REASON_PLATFORM_UNSUPPORTED@
<CONNECTION_POLICY_AVAILABILITY_REASON_CREDENTIAL_UNAVAILABLE;
7CONNECTION_POLICY_AVAILABILITY_REASON_CLOUD_UNAVAILABLE*ƒ
EndpointConnectionPhase)
%ENDPOINT_CONNECTION_PHASE_UNSPECIFIED "
ENDPOINT_CONNECTION_PHASE_IDLE&
"ENDPOINT_CONNECTION_PHASE_PLANNING'
#ENDPOINT_CONNECTION_PHASE_RESOLVING'
#ENDPOINT_CONNECTION_PHASE_SIGNALING(
$ENDPOINT_CONNECTION_PHASE_CONNECTING)
%ENDPOINT_CONNECTION_PHASE_AUTHORIZING#
ENDPOINT_CONNECTION_PHASE_READY%
!ENDPOINT_CONNECTION_PHASE_OFFLINE*Ž
EndpointSupervisorMode(
$ENDPOINT_SUPERVISOR_MODE_UNSPECIFIED #
ENDPOINT_SUPERVISOR_MODE_SHADOW%
!ENDPOINT_SUPERVISOR_MODE_TAKEOVERB1Z/github.com/anytty/anytty/proto/access/bindingpbbproto3