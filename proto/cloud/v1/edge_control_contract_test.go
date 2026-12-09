package cloudv1

import (
	"os"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// TestCloudV1DescriptorBaseline 锁定当前 Cloud v1 跨进程契约；直接升级也必须显式更新并审查 baseline。
func TestCloudV1DescriptorBaseline(t *testing.T) {
	payload, err := os.ReadFile("testdata/cloud-v1.pb")
	if err != nil {
		t.Fatal(err)
	}
	baseline := &descriptorpb.FileDescriptorSet{}
	if err := proto.Unmarshal(payload, baseline); err != nil {
		t.Fatalf("decode Cloud descriptor baseline: %v", err)
	}
	current := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{
		protodesc.ToFileDescriptorProto(File_cloud_v1_common_proto),
		protodesc.ToFileDescriptorProto(File_cloud_v1_account_proto),
		protodesc.ToFileDescriptorProto(File_cloud_v1_commerce_proto),
		protodesc.ToFileDescriptorProto(File_cloud_v1_certificate_proto),
		protodesc.ToFileDescriptorProto(File_cloud_v1_edge_config_proto),
		protodesc.ToFileDescriptorProto(File_cloud_v1_runtime_proto),
		protodesc.ToFileDescriptorProto(File_cloud_v1_enrollment_proto),
		protodesc.ToFileDescriptorProto(File_cloud_v1_usage_proto),
		protodesc.ToFileDescriptorProto(File_cloud_v1_edge_control_proto),
		protodesc.ToFileDescriptorProto(File_cloud_v1_ticket_proto),
		protodesc.ToFileDescriptorProto(File_cloud_v1_directory_proto),
		protodesc.ToFileDescriptorProto(File_cloud_v1_client_gateway_proto),
		protodesc.ToFileDescriptorProto(File_cloud_v1_agent_gateway_proto),
		protodesc.ToFileDescriptorProto(File_cloud_v1_operator_proto),
	}}
	if os.Getenv("UPDATE_CLOUD_V1_DESCRIPTOR") == "1" {
		payload, err := proto.MarshalOptions{Deterministic: true}.Marshal(current)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("testdata/cloud-v1.pb", payload, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if !proto.Equal(baseline, current) {
		t.Fatal("Cloud v1 descriptor differs from testdata/cloud-v1.pb")
	}
}

func TestRelayUsageConcurrencySnapshotFields(t *testing.T) {
	descriptor := (&RelayUsageBatch{}).ProtoReflect().Descriptor()
	want := map[protoreflect.Name]protoreflect.FieldNumber{
		"concurrency_samples":             3,
		"concurrency_snapshot_complete":   4,
		"concurrency_sampled_at":          5,
		"relay_sessions":                  6,
		"relay_session_snapshot_complete": 7,
	}
	for name, number := range want {
		field := descriptor.Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("RelayUsageBatch.%s field=%v want=%d", name, field, number)
		}
	}
	sample := (&RelayConcurrencySample{}).ProtoReflect().Descriptor()
	if field := sample.Fields().ByName("active_relay_groups"); field == nil || field.Number() != 2 {
		t.Fatalf("RelayConcurrencySample.active_relay_groups field=%v want=2", field)
	}
	session := (&RelaySessionSample{}).ProtoReflect().Descriptor()
	if field := session.Fields().ByName("relay_allocation_count"); field == nil || field.Number() != 6 {
		t.Fatalf("RelaySessionSample.relay_allocation_count field=%v want=6", field)
	}
}

// TestS2GatewayContracts 锁定 challenge-first 双向流，且 envelope 不能退化成无 generation 的 unary API。
func TestS2GatewayContracts(t *testing.T) {
	for _, service := range []protoreflect.ServiceDescriptor{
		File_cloud_v1_agent_gateway_proto.Services().ByName("AgentGateway"),
		File_cloud_v1_client_gateway_proto.Services().ByName("ClientGateway"),
	} {
		if service == nil {
			t.Fatal("R5 gateway service is missing")
		}
		method := service.Methods().ByName("Connect")
		if method == nil || !method.IsStreamingClient() || !method.IsStreamingServer() {
			t.Fatalf("%s.Connect must be bidirectional streaming", service.FullName())
		}
	}
	assertEnvelopeFields(t, (&ClientSignal{}).ProtoReflect().Descriptor(), map[protoreflect.Name]protoreflect.FieldNumber{"hello": 20, "offer": 21, "path_decision": 22, "session_release": 23})
	assertEnvelopeFields(t, (&EdgeSignal{}).ProtoReflect().Descriptor(), map[protoreflect.Name]protoreflect.FieldNumber{"ready": 20, "answer": 21, "rejected": 22, "challenge": 23, "closed": 24, "presence": 25, "path_decision_ack": 26, "session_release_ack": 27})
	assertEnvelopeFields(t, (&AgentEvent{}).ProtoReflect().Descriptor(), map[protoreflect.Name]protoreflect.FieldNumber{"hello": 20, "heartbeat": 21, "answer": 22, "rejected": 23, "authorization": 24, "lifecycle_result": 25, "assist_code_register": 26, "assist_code_cancel": 27, "daemon_subject_revocation_result": 28})
	assertEnvelopeFields(t, (&EdgeCommand{}).ProtoReflect().Descriptor(), map[protoreflect.Name]protoreflect.FieldNumber{"ready": 20, "offer": 21, "authorize": 22, "challenge": 23, "lifecycle": 24, "edge_reselect": 25, "assist_code_result": 26, "daemon_subject_revocation": 27})
	challenge := (&EdgeChallenge{}).ProtoReflect().Descriptor()
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{"nonce": 1, "edge_id": 2, "edge_boot_id": 3, "stream_id": 4, "issued_at": 5, "expires_at": 6, "target": 7} {
		field := challenge.Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("EdgeChallenge.%s field=%v want=%d", name, field, number)
		}
	}
}

func TestAccountSubjectRevocationContracts(t *testing.T) {
	hello := (&AgentHello{}).ProtoReflect().Descriptor()
	if field := hello.Fields().ByName("applied_account_revocation_seq"); field == nil || field.Number() != 5 || field.Kind() != protoreflect.Uint64Kind {
		t.Fatalf("AgentHello.applied_account_revocation_seq = %v", field)
	}
	revocation := (&AccountSubjectRevocation{}).ProtoReflect().Descriptor()
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{
		"account_id": 1, "revocation_seq": 2, "subject_key_fingerprint": 3, "revoked_at": 4, "reason": 5,
	} {
		field := revocation.Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("AccountSubjectRevocation.%s = %v, want %d", name, field, number)
		}
	}
	if delta := (&AccountSubjectRevocationDelta{}).ProtoReflect().Descriptor().Fields().ByName("revocations"); delta == nil || delta.Number() != 1 || !delta.IsList() {
		t.Fatalf("AccountSubjectRevocationDelta.revocations = %v", delta)
	}
	syncRequest := (&AccountRevocationSyncRequest{}).ProtoReflect().Descriptor()
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{"request_id": 1, "account_id": 2, "daemon_id": 3, "after_seq": 4} {
		field := syncRequest.Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("AccountRevocationSyncRequest.%s = %v, want %d", name, field, number)
		}
	}
	syncResponse := (&AccountRevocationSyncResponse{}).ProtoReflect().Descriptor()
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{"request_id": 1, "revocations": 2, "latest_seq": 3} {
		field := syncResponse.Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("AccountRevocationSyncResponse.%s = %v, want %d", name, field, number)
		}
	}
	command := (&DaemonSubjectRevocationCommand{}).ProtoReflect().Descriptor()
	if field := command.Fields().ByName("agent_generation"); field == nil || field.Number() != 1 {
		t.Fatalf("DaemonSubjectRevocationCommand.agent_generation = %v", field)
	}
	if field := command.Fields().ByName("revocations"); field == nil || field.Number() != 2 || !field.IsList() {
		t.Fatalf("DaemonSubjectRevocationCommand.revocations = %v", field)
	}
	result := (&DaemonSubjectRevocationResult{}).ProtoReflect().Descriptor()
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{"agent_generation": 1, "applied_revocation_seq": 2, "applied": 3, "error_message": 4} {
		field := result.Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("DaemonSubjectRevocationResult.%s = %v, want %d", name, field, number)
		}
	}
}

func TestS2B3BindingKeyBundleContract(t *testing.T) {
	bundle := (&KeyBundle{}).ProtoReflect().Descriptor()
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{"revision": 1, "issued_at": 2, "expires_at": 3, "keys": 4} {
		field := bundle.Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("KeyBundle.%s field=%v want=%d", name, field, number)
		}
	}
	welcome := (&EdgeWelcome{}).ProtoReflect().Descriptor()
	field := welcome.Fields().ByName("binding_key_bundle")
	if field == nil || field.Number() != 3 || field.Message() != bundle {
		t.Fatalf("EdgeWelcome.binding_key_bundle=%v", field)
	}
	if welcome.Fields().ByName("binding_verification_keys") != nil {
		t.Fatal("legacy naked binding_verification_keys remains in EdgeWelcome")
	}
	command := (&ControllerCommand{}).ProtoReflect().Descriptor()
	update := command.Fields().ByName("binding_key_bundle")
	if update == nil || update.Number() != 24 || update.Message() != bundle {
		t.Fatalf("ControllerCommand.binding_key_bundle=%v", update)
	}
}

func TestClientHelloSeparatesCapabilityPairingAndAccountAdmission(t *testing.T) {
	hello := (&ClientHello{}).ProtoReflect().Descriptor()
	authorization := hello.Oneofs().ByName("authorization")
	if authorization == nil || authorization.Fields().Len() != 3 {
		t.Fatalf("ClientHello.authorization = %v, want exactly three variants", authorization)
	}
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{"cloud_route_grant": 10, "pairing_admission": 11, "account_admission": 12} {
		field := authorization.Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("ClientHello.authorization.%s field = %v, want number %d", name, field, number)
		}
	}
	if hello.Fields().ByName("route_grant") != nil || hello.Fields().ByName("access_mode") != nil {
		t.Fatal("ClientHello must not restore generic route_grant or caller-selected access_mode")
	}
	if File_cloud_v1_ticket_proto.Messages().ByName("PairingRouteGrantClaims") != nil {
		t.Fatal("PairingRouteGrantClaims must not remain in the Cloud protocol")
	}
}

// TestEdgeControlIsBidirectionalStreaming 保证 Edge 连接数不会回退为轮询或一元 RPC。
func TestEdgeControlIsBidirectionalStreaming(t *testing.T) {
	service := File_cloud_v1_edge_control_proto.Services().ByName("EdgeControl")
	if service == nil {
		t.Fatal("EdgeControl service is missing")
	}
	method := service.Methods().ByName("Connect")
	if method == nil || !method.IsStreamingClient() || !method.IsStreamingServer() {
		t.Fatalf("EdgeControl.Connect must be bidirectional streaming: %#v", method)
	}
	assertEnvelopeFields(t, (&EdgeEvent{}).ProtoReflect().Descriptor(), map[protoreflect.Name]protoreflect.FieldNumber{
		"hello": 20, "snapshot_begin": 21, "snapshot_chunk": 22, "snapshot_end": 23, "runtime_delta": 24, "heartbeat": 25, "config_applied": 26, "relay_reserve": 28, "command_result": 29, "public_certificate_applied": 30, "relay_renew": 31, "relay_settle": 32, "relay_query": 33, "daemon_state_query": 34, "identity_renew": 35, "identity_applied": 36, "daemon_connection_admission": 37, "relay_authorize": 38, "relay_usage_batch": 39, "daemon_state_sync": 40, "public_certificate_renew": 41, "account_revocation_sync": 42,
	})
	assertEnvelopeFields(t, (&ControllerCommand{}).ProtoReflect().Descriptor(), map[protoreflect.Name]protoreflect.FieldNumber{
		"welcome": 20, "snapshot_accepted": 21, "resync_required": 22, "desired_config": 23, "binding_key_bundle": 24, "relay_reserve": 25, "close_daemon": 26, "close_session": 27, "public_certificate_renew": 28, "relay_renew": 29, "relay_settle": 30, "relay_query": 31, "daemon_state_delta": 32, "daemon_state_query_result": 33, "reselect_daemon_edge": 34, "identity_renew": 35, "daemon_connection_admission": 36, "relay_authorize": 37, "relay_usage_ack": 38, "relay_account_action": 39, "daemon_state_sync_chunk": 40, "daemon_state_sync_end": 41, "account_subject_revocation_delta": 42, "account_revocation_sync": 43,
	})
}

func TestDaemonLifecycleProtocol(t *testing.T) {
	state := File_cloud_v1_enrollment_proto.Enums().ByName("DaemonState")
	if state == nil || state.Values().Len() != 4 {
		t.Fatalf("DaemonState = %v", state)
	}
	for name, number := range map[protoreflect.Name]protoreflect.EnumNumber{
		"DAEMON_STATE_UNSPECIFIED": 0,
		"DAEMON_STATE_ACTIVE":      1,
		"DAEMON_STATE_BLOCKED":     2,
		"DAEMON_STATE_DELETED":     3,
	} {
		value := state.Values().ByName(name)
		if value == nil || value.Number() != number {
			t.Fatalf("DaemonState.%s = %v, want %d", name, value, number)
		}
	}
	record := (&DaemonRecord{}).ProtoReflect().Descriptor()
	if record.Fields().ByName("revoked") != nil || record.Fields().ByName("revision") != nil {
		t.Fatal("DaemonRecord must not retain revoked or a shared revision")
	}
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{"state": 7, "state_revision": 8} {
		field := record.Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("DaemonRecord.%s = %v, want %d", name, field, number)
		}
	}
	management := File_cloud_v1_enrollment_proto.Services().ByName("DaemonManagementService")
	if management == nil || management.Methods().Len() != 6 || management.Methods().ByName("ChangeMyDaemonState") == nil || management.Methods().ByName("ListMyDaemonEdges") == nil || management.Methods().ByName("ChangeMyDaemonEdgePreference") == nil || management.Methods().ByName("ReselectMyDaemonEdge") == nil || management.Methods().ByName("RevokeMyDaemon") != nil {
		t.Fatalf("DaemonManagementService methods = %v", management)
	}
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{"preferred_edge_id": 11, "edge_preference_revision": 12, "edge_preference_updated_at": 13} {
		field := record.Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("DaemonRecord.%s = %v, want %d", name, field, number)
		}
	}
	claims := (&DaemonBindingClaims{}).ProtoReflect().Descriptor()
	if claims.Fields().ByName("edge_id") == nil || claims.Fields().ByName("revision") != nil || claims.Fields().ByName("state_revision") != nil {
		t.Fatal("DaemonBindingClaims must retain its target Edge without lifecycle revisions")
	}
	for _, name := range []protoreflect.Name{"binding_id", "edge_id"} {
		if claims.Fields().ByName(name) == nil {
			t.Fatalf("DaemonBindingClaims.%s is missing", name)
		}
	}
	command := (&DaemonLifecycleCommand{}).ProtoReflect().Descriptor()
	if command.Fields().ByName("daemon_state") == nil || command.Fields().ByName("agent_generation") == nil {
		t.Fatal("DaemonLifecycleCommand must target one state and Agent generation")
	}
	snapshot := (&DaemonStateSnapshot{}).ProtoReflect().Descriptor()
	if field := snapshot.Fields().ByName("daemons"); field == nil || field.Number() != 1 {
		t.Fatalf("DaemonStateSnapshot.daemons = %v", field)
	}
	welcome := (&EdgeWelcome{}).ProtoReflect().Descriptor()
	if welcome.Fields().ByName("daemon_states") != nil {
		t.Fatal("EdgeWelcome must not contain a global daemon state snapshot")
	}
	response := (&ChangeMyDaemonStateResponse{}).ProtoReflect().Descriptor()
	if response.Fields().Len() != 1 || response.Fields().ByName("daemon") == nil {
		t.Fatal("state mutation response must return only committed daemon state")
	}
}

// TestEdgePublicCertificateContracts locks automatic CSR-based renewal. Private
// keys must never appear in the public protocol or Controller projections.
func TestEdgePublicCertificateContracts(t *testing.T) {
	request := (&EdgePublicCertificateRenewRequest{}).ProtoReflect().Descriptor()
	if request.Fields().ByName("csr_pem") == nil || request.Fields().ByName("private_key_pem") != nil {
		t.Fatal("Edge public certificate renewal must send only a CSR")
	}
	response := (&EdgePublicCertificateRenewResponse{}).ProtoReflect().Descriptor()
	if response.Fields().ByName("certificate_pem") == nil || response.Fields().ByName("private_key_pem") != nil {
		t.Fatal("Controller renewal response must contain a certificate without private key material")
	}
	hello := (&EdgeHello{}).ProtoReflect().Descriptor()
	if field := hello.Fields().ByName("public_certificate"); field == nil || field.Message() != (&EdgePublicCertificateStatus{}).ProtoReflect().Descriptor() {
		t.Fatalf("EdgeHello.public_certificate = %v", field)
	}
	managed := (&ManagedEdge{}).ProtoReflect().Descriptor()
	if field := managed.Fields().ByName("public_certificate"); field == nil || field.Message() != (&EdgePublicCertificateStatus{}).ProtoReflect().Descriptor() {
		t.Fatalf("ManagedEdge.public_certificate = %v", field)
	}
}

// TestDurableRelayReservationContracts locks the request/grant/settlement identity and journal stages.
func TestDurableRelayReservationContracts(t *testing.T) {
	request := (&RelayReserveRequest{}).ProtoReflect().Descriptor()
	if field := request.Fields().ByName("reservation_id"); field == nil || field.Number() != 1 {
		t.Fatalf("RelayReserveRequest.reservation_id field=%v", field)
	}
	for _, descriptor := range []protoreflect.MessageDescriptor{
		(&RelayGrant{}).ProtoReflect().Descriptor(), (&RelayRenewRequest{}).ProtoReflect().Descriptor(),
		(&RelaySettlement{}).ProtoReflect().Descriptor(), (&RelaySettlementAck{}).ProtoReflect().Descriptor(),
	} {
		if descriptor.Fields().ByName("reservation_id").Number() != 1 {
			t.Fatalf("%s does not use reservation_id at field 1", descriptor.FullName())
		}
	}
	journal := (&RelayJournalRecord{}).ProtoReflect().Descriptor()
	if journal.Fields().ByName("stage") == nil || journal.Fields().ByName("reserve_request") == nil || journal.Fields().ByName("settlement") == nil {
		t.Fatal("RelayJournalRecord is missing durable lifecycle fields")
	}
	if File_cloud_v1_runtime_proto.Messages().ByName("RelayAllocationSummary") != nil ||
		(&RuntimeSnapshot{}).ProtoReflect().Descriptor().Fields().ByName("allocations") != nil ||
		(&SnapshotChunk{}).ProtoReflect().Descriptor().Fields().ByName("allocations") != nil {
		t.Fatal("physical Relay allocations must remain Edge-local")
	}
}

func TestEnrollmentAndDirectoryExcludeRemovedHotPathRPCs(t *testing.T) {
	enrollment := File_cloud_v1_enrollment_proto.Services().ByName("EnrollmentService")
	if enrollment == nil || enrollment.Methods().Len() != 4 ||
		enrollment.Methods().ByName("BeginDaemonEnrollment") == nil || enrollment.Methods().ByName("CompleteDaemonEnrollment") == nil ||
		enrollment.Methods().ByName("BeginDaemonBindingRefresh") == nil || enrollment.Methods().ByName("CompleteDaemonBindingRefresh") == nil {
		t.Fatalf("EnrollmentService methods = %v", enrollment)
	}
	begin := enrollment.Methods().ByName("BeginDaemonEnrollment")
	challenge := (&DaemonEnrollmentChallenge{}).ProtoReflect().Descriptor()
	if begin.Output() != challenge || challenge.Fields().ByName("identity_challenge") == nil || challenge.Fields().ByName("edge_candidates") == nil {
		t.Fatalf("BeginDaemonEnrollment output = %v", begin.Output())
	}
	complete := enrollment.Methods().ByName("CompleteDaemonEnrollment")
	if field := complete.Input().Fields().ByName("edge_measurements"); field == nil || field.Number() != 3 || !field.IsList() {
		t.Fatalf("CompleteDaemonEnrollment.edge_measurements = %v", field)
	}
	if field := complete.Output().Fields().ByName("edge_selection"); field == nil || field.Number() != 6 || field.Message() != (&DaemonEdgeSelection{}).ProtoReflect().Descriptor() {
		t.Fatalf("CompleteDaemonEnrollment.edge_selection = %v", field)
	}
	candidate := (&DaemonEdgeCandidate{}).ProtoReflect().Descriptor()
	if candidate.Fields().ByName("agent_count") != nil || candidate.Fields().ByName("capacity") != nil {
		t.Fatal("daemon owner Edge candidates expose private load or capacity")
	}
	directory := File_cloud_v1_directory_proto.Services().ByName("DirectoryService")
	if directory == nil || directory.Methods().Len() != 2 || directory.Methods().ByName("BeginClientRoute") == nil || directory.Methods().ByName("ResolveClientRoute") == nil {
		t.Fatalf("DirectoryService methods = %v", directory)
	}
}

func TestAccountClientSubjectAPIAndRevocationContracts(t *testing.T) {
	projection := (&AccountClientSubjectProjection{}).ProtoReflect().Descriptor()
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{
		"subject_key_fingerprint": 1, "last_daemon_id": 2, "revoked": 3, "first_seen_at": 4,
		"last_seen_at": 5, "revoked_at": 6, "revocation_seq": 7, "reason": 8,
	} {
		field := projection.Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("AccountClientSubjectProjection.%s = %v, want %d", name, field, number)
		}
	}
	for _, forbidden := range []protoreflect.Name{"private_key", "grant", "access_token", "refresh_token"} {
		if projection.Fields().ByName(forbidden) != nil {
			t.Fatalf("AccountClientSubjectProjection exposes %s", forbidden)
		}
	}
	revoke := (&RevokeAccountClientSubjectRequest{}).ProtoReflect().Descriptor()
	if field := revoke.Fields().ByName("subject_key_fingerprint"); field == nil || field.Number() != 1 {
		t.Fatalf("RevokeAccountClientSubjectRequest.subject_key_fingerprint = %v", field)
	}
	if field := revoke.Fields().ByName("reason"); field == nil || field.Number() != 2 {
		t.Fatalf("RevokeAccountClientSubjectRequest.reason = %v", field)
	}
	for _, forbidden := range []protoreflect.Name{"account_id", "refresh_id"} {
		if revoke.Fields().ByName(forbidden) != nil {
			t.Fatalf("RevokeAccountClientSubjectRequest accepts caller-supplied %s", forbidden)
		}
	}
	service := File_cloud_v1_account_proto.Services().ByName("AccountService")
	if service == nil || service.Methods().ByName("ListClientSubjects") == nil || service.Methods().ByName("RevokeClientSubject") == nil {
		t.Fatalf("AccountService subject methods = %v", service)
	}
}

func TestCloudPunchSignalingContracts(t *testing.T) {
	// ClientHello must remain strictly unchanged so Ed25519 v1 proof bytes
	// stay compatible across mixed Client/Edge versions.
	clientHello := (&ClientHello{}).ProtoReflect().Descriptor()
	if clientHello.Fields().Len() != 11 {
		t.Fatalf("ClientHello field count = %d, want 11 (must not add fields to ClientHello)", clientHello.Fields().Len())
	}

	probe := (&CloudNATProbeEndpoint{}).ProtoReflect().Descriptor()
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{"ip": 1, "primary_port": 2, "alt_port": 3} {
		field := probe.Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("CloudNATProbeEndpoint.%s = %v, want %d", name, field, number)
		}
	}

	candidate := (&CloudPunchCandidate{}).ProtoReflect().Descriptor()
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{"ip": 1, "port": 2, "is_lan": 3, "is_ipv6": 4, "kind": 5} {
		field := candidate.Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("CloudPunchCandidate.%s = %v, want %d", name, field, number)
		}
	}

	natProfile := (&CloudNATProfileHint{}).ProtoReflect().Descriptor()
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{"nat_class": 1, "has_global_ipv6": 2, "ipv6_verified": 3} {
		field := natProfile.Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("CloudNATProfileHint.%s = %v, want %d", name, field, number)
		}
	}

	punchOffer := (&CloudPunchOffer{}).ProtoReflect().Descriptor()
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{
		"transport": 1, "client_to_daemon_token": 2, "daemon_to_client_token": 3, "candidates": 4, "nat_profile": 5,
	} {
		field := punchOffer.Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("CloudPunchOffer.%s = %v, want %d", name, field, number)
		}
	}

	punchAnswer := (&CloudPunchAnswer{}).ProtoReflect().Descriptor()
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{"transport": 1, "candidates": 2, "nat_profile": 3} {
		field := punchAnswer.Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("CloudPunchAnswer.%s = %v, want %d", name, field, number)
		}
	}

	clientReady := (&ClientReady{}).ProtoReflect().Descriptor()
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{
		"edge_capabilities": 5, "daemon_capabilities": 6, "edge_public_ips": 7, "nat_probe_endpoints": 8,
	} {
		field := clientReady.Fields().ByName(name)
		if field == nil || field.Number() != number || !field.IsList() {
			t.Fatalf("ClientReady.%s = %v, want repeated field %d", name, field, number)
		}
	}

	if field := (&ClientOffer{}).ProtoReflect().Descriptor().Fields().ByName("punch_offer"); field == nil || field.Number() != 4 || field.Message() != punchOffer {
		t.Fatalf("ClientOffer.punch_offer = %v", field)
	}
	if field := (&EdgeAnswer{}).ProtoReflect().Descriptor().Fields().ByName("punch_answer"); field == nil || field.Number() != 4 || field.Message() != punchAnswer {
		t.Fatalf("EdgeAnswer.punch_answer = %v", field)
	}
	if field := (&AgentHello{}).ProtoReflect().Descriptor().Fields().ByName("supported_transports"); field == nil || field.Number() != 6 || !field.IsList() {
		t.Fatalf("AgentHello.supported_transports = %v", field)
	}
	if field := (&AgentOffer{}).ProtoReflect().Descriptor().Fields().ByName("punch_offer"); field == nil || field.Number() != 11 || field.Message() != punchOffer {
		t.Fatalf("AgentOffer.punch_offer = %v", field)
	}
	if field := (&AgentAnswer{}).ProtoReflect().Descriptor().Fields().ByName("punch_answer"); field == nil || field.Number() != 5 || field.Message() != punchAnswer {
		t.Fatalf("AgentAnswer.punch_answer = %v", field)
	}
	agentReady := (&AgentReady{}).ProtoReflect().Descriptor()
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{
		"edge_public_ips": 4, "nat_probe_endpoints": 5,
	} {
		field := agentReady.Fields().ByName(name)
		if field == nil || field.Number() != number || !field.IsList() {
			t.Fatalf("AgentReady.%s = %v, want repeated field %d", name, field, number)
		}
	}
}

func TestCloudQUICRelaySignalingContracts(t *testing.T) {
	relayCfg := (&CloudQUICRelayConfig{}).ProtoReflect().Descriptor()
	wantFields := map[protoreflect.Name]struct {
		number protoreflect.FieldNumber
		kind   protoreflect.Kind
	}{
		"endpoint":             {1, protoreflect.StringKind},
		"client_token":         {2, protoreflect.BytesKind},
		"daemon_token":         {3, protoreflect.BytesKind},
		"expires_at_unix_nano": {4, protoreflect.Int64Kind},
		"max_rate_bps":         {5, protoreflect.Uint64Kind},
		"allow_desktop":        {6, protoreflect.BoolKind},
		"allow_file_transfer":  {7, protoreflect.BoolKind},
	}
	if relayCfg.Fields().Len() != len(wantFields) {
		t.Fatalf("CloudQUICRelayConfig field count = %d, want %d", relayCfg.Fields().Len(), len(wantFields))
	}
	for name, want := range wantFields {
		field := relayCfg.Fields().ByName(name)
		if field == nil || field.Number() != want.number || field.Kind() != want.kind {
			t.Fatalf("CloudQUICRelayConfig.%s = %v, want number=%d kind=%v", name, field, want.number, want.kind)
		}
	}

	if field := (&ClientReady{}).ProtoReflect().Descriptor().Fields().ByName("quic_relay"); field == nil || field.Number() != 9 || field.Message() != relayCfg {
		t.Fatalf("ClientReady.quic_relay = %v, want field 9 of CloudQUICRelayConfig", field)
	}
	if field := (&AgentOffer{}).ProtoReflect().Descriptor().Fields().ByName("quic_relay"); field == nil || field.Number() != 12 || field.Message() != relayCfg {
		t.Fatalf("AgentOffer.quic_relay = %v, want field 12 of CloudQUICRelayConfig", field)
	}
}

func assertEnvelopeFields(t *testing.T, descriptor protoreflect.MessageDescriptor, wantPayload map[protoreflect.Name]protoreflect.FieldNumber) {
	t.Helper()
	want := map[protoreflect.Name]protoreflect.FieldNumber{
		"protocol_version": 1,
		"message_id":       2,
		"sender_id":        3,
		"boot_id":          4,
		"connection_id":    5,
		"stream_seq":       6,
		"sent_at":          7,
	}
	for name, number := range want {
		field := descriptor.Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("%s.%s field number=%v want=%d", descriptor.FullName(), name, field, number)
		}
	}
	payload := descriptor.Oneofs().ByName("payload")
	if payload == nil || payload.Fields().Len() != len(wantPayload) {
		t.Fatalf("%s payload field count=%d want=%d", descriptor.FullName(), payload.Fields().Len(), len(wantPayload))
	}
	for name, number := range wantPayload {
		field := payload.Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("%s payload %s field number=%v want=%d", descriptor.FullName(), name, field, number)
		}
	}
}
