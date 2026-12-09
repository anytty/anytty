// This is a generated file - do not edit.
//
// Generated from bindingpb/client_binding.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;

import '../apipb/application.pb.dart' as $2;
import '../apipb/common.pb.dart' as $0;
import '../remoteauthpb/remote_auth.pb.dart' as $1;
import 'client_binding.pbenum.dart';

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

export 'client_binding.pbenum.dart';

/// ConnectionSnapshot 是同一个 Go-owned ReadySession 的只读诊断投影。
/// 它只携带 selected candidate pair 的 IP/port，禁止携带 SDP、credential、账号或 terminal 数据。
class ConnectionSnapshot extends $pb.GeneratedMessage {
  factory ConnectionSnapshot({
    $core.String? routeId,
    ConnectionRouteKind? routeKind,
    ConnectionObservedPath? observedPath,
    $core.String? selectionReason,
    $fixnum.Int64? sampledAtUnixNano,
    $fixnum.Int64? roundTripNanos,
    ConnectionCandidateType? localCandidateType,
    ConnectionCandidateType? remoteCandidateType,
    ConnectionTransport? localProtocol,
    ConnectionTransport? remoteProtocol,
    ConnectionTransport? relayTransport,
    $core.String? networkClass,
    $fixnum.Int64? bytesSent,
    $fixnum.Int64? bytesReceived,
    $fixnum.Int64? packetsSent,
    $fixnum.Int64? lossEvents,
    $core.bool? connected,
    $core.String? localIp,
    $core.String? remoteIp,
    $core.int? localPort,
    $core.int? remotePort,
    $core.String? candidatePairId,
    $core.String? localRelatedIp,
    $core.int? localRelatedPort,
    $core.String? remoteRelatedIp,
    $core.int? remoteRelatedPort,
  }) {
    final result = ConnectionSnapshot._();
    if (routeId != null) result.routeId = routeId;
    if (routeKind != null) result.routeKind = routeKind;
    if (observedPath != null) result.observedPath = observedPath;
    if (selectionReason != null) result.selectionReason = selectionReason;
    if (sampledAtUnixNano != null) result.sampledAtUnixNano = sampledAtUnixNano;
    if (roundTripNanos != null) result.roundTripNanos = roundTripNanos;
    if (localCandidateType != null)
      result.localCandidateType = localCandidateType;
    if (remoteCandidateType != null)
      result.remoteCandidateType = remoteCandidateType;
    if (localProtocol != null) result.localProtocol = localProtocol;
    if (remoteProtocol != null) result.remoteProtocol = remoteProtocol;
    if (relayTransport != null) result.relayTransport = relayTransport;
    if (networkClass != null) result.networkClass = networkClass;
    if (bytesSent != null) result.bytesSent = bytesSent;
    if (bytesReceived != null) result.bytesReceived = bytesReceived;
    if (packetsSent != null) result.packetsSent = packetsSent;
    if (lossEvents != null) result.lossEvents = lossEvents;
    if (connected != null) result.connected = connected;
    if (localIp != null) result.localIp = localIp;
    if (remoteIp != null) result.remoteIp = remoteIp;
    if (localPort != null) result.localPort = localPort;
    if (remotePort != null) result.remotePort = remotePort;
    if (candidatePairId != null) result.candidatePairId = candidatePairId;
    if (localRelatedIp != null) result.localRelatedIp = localRelatedIp;
    if (localRelatedPort != null) result.localRelatedPort = localRelatedPort;
    if (remoteRelatedIp != null) result.remoteRelatedIp = remoteRelatedIp;
    if (remoteRelatedPort != null) result.remoteRelatedPort = remoteRelatedPort;
    return result;
  }

  ConnectionSnapshot._();

  factory ConnectionSnapshot.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionSnapshot()..mergeFromBuffer(data, registry);
  factory ConnectionSnapshot.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionSnapshot()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ConnectionSnapshot',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: ConnectionSnapshot.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'routeId')
    ..aE<ConnectionRouteKind>(2, _omitFieldNames ? '' : 'routeKind',
        enumValues: ConnectionRouteKind.values)
    ..aE<ConnectionObservedPath>(3, _omitFieldNames ? '' : 'observedPath',
        enumValues: ConnectionObservedPath.values)
    ..aOS(4, _omitFieldNames ? '' : 'selectionReason')
    ..aInt64(5, _omitFieldNames ? '' : 'sampledAtUnixNano')
    ..aInt64(6, _omitFieldNames ? '' : 'roundTripNanos')
    ..aE<ConnectionCandidateType>(
        7, _omitFieldNames ? '' : 'localCandidateType',
        enumValues: ConnectionCandidateType.values)
    ..aE<ConnectionCandidateType>(
        8, _omitFieldNames ? '' : 'remoteCandidateType',
        enumValues: ConnectionCandidateType.values)
    ..aE<ConnectionTransport>(9, _omitFieldNames ? '' : 'localProtocol',
        enumValues: ConnectionTransport.values)
    ..aE<ConnectionTransport>(10, _omitFieldNames ? '' : 'remoteProtocol',
        enumValues: ConnectionTransport.values)
    ..aE<ConnectionTransport>(11, _omitFieldNames ? '' : 'relayTransport',
        enumValues: ConnectionTransport.values)
    ..aOS(12, _omitFieldNames ? '' : 'networkClass')
    ..a<$fixnum.Int64>(
        13, _omitFieldNames ? '' : 'bytesSent', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        14, _omitFieldNames ? '' : 'bytesReceived', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        15, _omitFieldNames ? '' : 'packetsSent', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        16, _omitFieldNames ? '' : 'lossEvents', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(17, _omitFieldNames ? '' : 'connected')
    ..aOS(18, _omitFieldNames ? '' : 'localIp')
    ..aOS(19, _omitFieldNames ? '' : 'remoteIp')
    ..aI(20, _omitFieldNames ? '' : 'localPort', fieldType: $pb.PbFieldType.OU3)
    ..aI(21, _omitFieldNames ? '' : 'remotePort',
        fieldType: $pb.PbFieldType.OU3)
    ..aOS(22, _omitFieldNames ? '' : 'candidatePairId')
    ..aOS(23, _omitFieldNames ? '' : 'localRelatedIp')
    ..aI(24, _omitFieldNames ? '' : 'localRelatedPort',
        fieldType: $pb.PbFieldType.OU3)
    ..aOS(25, _omitFieldNames ? '' : 'remoteRelatedIp')
    ..aI(26, _omitFieldNames ? '' : 'remoteRelatedPort',
        fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionSnapshot clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionSnapshot copyWith(void Function(ConnectionSnapshot) updates) =>
      super.copyWith((message) => updates(message as ConnectionSnapshot))
          as ConnectionSnapshot;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ConnectionSnapshot() / ConnectionSnapshot.new instead')
  static ConnectionSnapshot create() => ConnectionSnapshot._();
  static $pb.GeneratedMessage $_createMessage() => ConnectionSnapshot._();
  @$core.override
  ConnectionSnapshot createEmptyInstance() => ConnectionSnapshot._();
  @$core.pragma('dart2js:noInline')
  static ConnectionSnapshot getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ConnectionSnapshot>(
          ConnectionSnapshot.$_createMessage);
  static ConnectionSnapshot? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get routeId => $_getSZ(0);
  @$pb.TagNumber(1)
  set routeId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRouteId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRouteId() => $_clearField(1);

  @$pb.TagNumber(2)
  ConnectionRouteKind get routeKind => $_getN(1);
  @$pb.TagNumber(2)
  set routeKind(ConnectionRouteKind value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasRouteKind() => $_has(1);
  @$pb.TagNumber(2)
  void clearRouteKind() => $_clearField(2);

  @$pb.TagNumber(3)
  ConnectionObservedPath get observedPath => $_getN(2);
  @$pb.TagNumber(3)
  set observedPath(ConnectionObservedPath value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasObservedPath() => $_has(2);
  @$pb.TagNumber(3)
  void clearObservedPath() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get selectionReason => $_getSZ(3);
  @$pb.TagNumber(4)
  set selectionReason($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasSelectionReason() => $_has(3);
  @$pb.TagNumber(4)
  void clearSelectionReason() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get sampledAtUnixNano => $_getI64(4);
  @$pb.TagNumber(5)
  set sampledAtUnixNano($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasSampledAtUnixNano() => $_has(4);
  @$pb.TagNumber(5)
  void clearSampledAtUnixNano() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get roundTripNanos => $_getI64(5);
  @$pb.TagNumber(6)
  set roundTripNanos($fixnum.Int64 value) => $_setInt64(5, value);
  @$pb.TagNumber(6)
  $core.bool hasRoundTripNanos() => $_has(5);
  @$pb.TagNumber(6)
  void clearRoundTripNanos() => $_clearField(6);

  @$pb.TagNumber(7)
  ConnectionCandidateType get localCandidateType => $_getN(6);
  @$pb.TagNumber(7)
  set localCandidateType(ConnectionCandidateType value) => $_setField(7, value);
  @$pb.TagNumber(7)
  $core.bool hasLocalCandidateType() => $_has(6);
  @$pb.TagNumber(7)
  void clearLocalCandidateType() => $_clearField(7);

  @$pb.TagNumber(8)
  ConnectionCandidateType get remoteCandidateType => $_getN(7);
  @$pb.TagNumber(8)
  set remoteCandidateType(ConnectionCandidateType value) =>
      $_setField(8, value);
  @$pb.TagNumber(8)
  $core.bool hasRemoteCandidateType() => $_has(7);
  @$pb.TagNumber(8)
  void clearRemoteCandidateType() => $_clearField(8);

  @$pb.TagNumber(9)
  ConnectionTransport get localProtocol => $_getN(8);
  @$pb.TagNumber(9)
  set localProtocol(ConnectionTransport value) => $_setField(9, value);
  @$pb.TagNumber(9)
  $core.bool hasLocalProtocol() => $_has(8);
  @$pb.TagNumber(9)
  void clearLocalProtocol() => $_clearField(9);

  @$pb.TagNumber(10)
  ConnectionTransport get remoteProtocol => $_getN(9);
  @$pb.TagNumber(10)
  set remoteProtocol(ConnectionTransport value) => $_setField(10, value);
  @$pb.TagNumber(10)
  $core.bool hasRemoteProtocol() => $_has(9);
  @$pb.TagNumber(10)
  void clearRemoteProtocol() => $_clearField(10);

  @$pb.TagNumber(11)
  ConnectionTransport get relayTransport => $_getN(10);
  @$pb.TagNumber(11)
  set relayTransport(ConnectionTransport value) => $_setField(11, value);
  @$pb.TagNumber(11)
  $core.bool hasRelayTransport() => $_has(10);
  @$pb.TagNumber(11)
  void clearRelayTransport() => $_clearField(11);

  @$pb.TagNumber(12)
  $core.String get networkClass => $_getSZ(11);
  @$pb.TagNumber(12)
  set networkClass($core.String value) => $_setString(11, value);
  @$pb.TagNumber(12)
  $core.bool hasNetworkClass() => $_has(11);
  @$pb.TagNumber(12)
  void clearNetworkClass() => $_clearField(12);

  @$pb.TagNumber(13)
  $fixnum.Int64 get bytesSent => $_getI64(12);
  @$pb.TagNumber(13)
  set bytesSent($fixnum.Int64 value) => $_setInt64(12, value);
  @$pb.TagNumber(13)
  $core.bool hasBytesSent() => $_has(12);
  @$pb.TagNumber(13)
  void clearBytesSent() => $_clearField(13);

  @$pb.TagNumber(14)
  $fixnum.Int64 get bytesReceived => $_getI64(13);
  @$pb.TagNumber(14)
  set bytesReceived($fixnum.Int64 value) => $_setInt64(13, value);
  @$pb.TagNumber(14)
  $core.bool hasBytesReceived() => $_has(13);
  @$pb.TagNumber(14)
  void clearBytesReceived() => $_clearField(14);

  @$pb.TagNumber(15)
  $fixnum.Int64 get packetsSent => $_getI64(14);
  @$pb.TagNumber(15)
  set packetsSent($fixnum.Int64 value) => $_setInt64(14, value);
  @$pb.TagNumber(15)
  $core.bool hasPacketsSent() => $_has(14);
  @$pb.TagNumber(15)
  void clearPacketsSent() => $_clearField(15);

  @$pb.TagNumber(16)
  $fixnum.Int64 get lossEvents => $_getI64(15);
  @$pb.TagNumber(16)
  set lossEvents($fixnum.Int64 value) => $_setInt64(15, value);
  @$pb.TagNumber(16)
  $core.bool hasLossEvents() => $_has(15);
  @$pb.TagNumber(16)
  void clearLossEvents() => $_clearField(16);

  @$pb.TagNumber(17)
  $core.bool get connected => $_getBF(16);
  @$pb.TagNumber(17)
  set connected($core.bool value) => $_setBool(16, value);
  @$pb.TagNumber(17)
  $core.bool hasConnected() => $_has(16);
  @$pb.TagNumber(17)
  void clearConnected() => $_clearField(17);

  @$pb.TagNumber(18)
  $core.String get localIp => $_getSZ(17);
  @$pb.TagNumber(18)
  set localIp($core.String value) => $_setString(17, value);
  @$pb.TagNumber(18)
  $core.bool hasLocalIp() => $_has(17);
  @$pb.TagNumber(18)
  void clearLocalIp() => $_clearField(18);

  @$pb.TagNumber(19)
  $core.String get remoteIp => $_getSZ(18);
  @$pb.TagNumber(19)
  set remoteIp($core.String value) => $_setString(18, value);
  @$pb.TagNumber(19)
  $core.bool hasRemoteIp() => $_has(18);
  @$pb.TagNumber(19)
  void clearRemoteIp() => $_clearField(19);

  @$pb.TagNumber(20)
  $core.int get localPort => $_getIZ(19);
  @$pb.TagNumber(20)
  set localPort($core.int value) => $_setUnsignedInt32(19, value);
  @$pb.TagNumber(20)
  $core.bool hasLocalPort() => $_has(19);
  @$pb.TagNumber(20)
  void clearLocalPort() => $_clearField(20);

  @$pb.TagNumber(21)
  $core.int get remotePort => $_getIZ(20);
  @$pb.TagNumber(21)
  set remotePort($core.int value) => $_setUnsignedInt32(20, value);
  @$pb.TagNumber(21)
  $core.bool hasRemotePort() => $_has(20);
  @$pb.TagNumber(21)
  void clearRemotePort() => $_clearField(21);

  @$pb.TagNumber(22)
  $core.String get candidatePairId => $_getSZ(21);
  @$pb.TagNumber(22)
  set candidatePairId($core.String value) => $_setString(21, value);
  @$pb.TagNumber(22)
  $core.bool hasCandidatePairId() => $_has(21);
  @$pb.TagNumber(22)
  void clearCandidatePairId() => $_clearField(22);

  @$pb.TagNumber(23)
  $core.String get localRelatedIp => $_getSZ(22);
  @$pb.TagNumber(23)
  set localRelatedIp($core.String value) => $_setString(22, value);
  @$pb.TagNumber(23)
  $core.bool hasLocalRelatedIp() => $_has(22);
  @$pb.TagNumber(23)
  void clearLocalRelatedIp() => $_clearField(23);

  @$pb.TagNumber(24)
  $core.int get localRelatedPort => $_getIZ(23);
  @$pb.TagNumber(24)
  set localRelatedPort($core.int value) => $_setUnsignedInt32(23, value);
  @$pb.TagNumber(24)
  $core.bool hasLocalRelatedPort() => $_has(23);
  @$pb.TagNumber(24)
  void clearLocalRelatedPort() => $_clearField(24);

  @$pb.TagNumber(25)
  $core.String get remoteRelatedIp => $_getSZ(24);
  @$pb.TagNumber(25)
  set remoteRelatedIp($core.String value) => $_setString(24, value);
  @$pb.TagNumber(25)
  $core.bool hasRemoteRelatedIp() => $_has(24);
  @$pb.TagNumber(25)
  void clearRemoteRelatedIp() => $_clearField(25);

  @$pb.TagNumber(26)
  $core.int get remoteRelatedPort => $_getIZ(25);
  @$pb.TagNumber(26)
  set remoteRelatedPort($core.int value) => $_setUnsignedInt32(25, value);
  @$pb.TagNumber(26)
  $core.bool hasRemoteRelatedPort() => $_has(25);
  @$pb.TagNumber(26)
  void clearRemoteRelatedPort() => $_clearField(26);
}

/// ConnectionPolicy 是 Endpoint selection policy 中允许用户调整的稳定子集。
/// 持久化和 planner validation 都由 Go Client Engine 持有，平台 UI 只能提交用户意图。
class ConnectionPolicy extends $pb.GeneratedMessage {
  factory ConnectionPolicy({
    $1.EndpointRoutePreference? routePreference,
    $1.CloudRelayMode? cloudRelayMode,
    $1.CloudRelayTransport? relayTransport,
  }) {
    final result = ConnectionPolicy._();
    if (routePreference != null) result.routePreference = routePreference;
    if (cloudRelayMode != null) result.cloudRelayMode = cloudRelayMode;
    if (relayTransport != null) result.relayTransport = relayTransport;
    return result;
  }

  ConnectionPolicy._();

  factory ConnectionPolicy.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionPolicy()..mergeFromBuffer(data, registry);
  factory ConnectionPolicy.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionPolicy()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ConnectionPolicy',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: ConnectionPolicy.$_createMessage)
    ..aE<$1.EndpointRoutePreference>(
        1, _omitFieldNames ? '' : 'routePreference',
        enumValues: $1.EndpointRoutePreference.values)
    ..aE<$1.CloudRelayMode>(2, _omitFieldNames ? '' : 'cloudRelayMode',
        enumValues: $1.CloudRelayMode.values)
    ..aE<$1.CloudRelayTransport>(3, _omitFieldNames ? '' : 'relayTransport',
        enumValues: $1.CloudRelayTransport.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionPolicy clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionPolicy copyWith(void Function(ConnectionPolicy) updates) =>
      super.copyWith((message) => updates(message as ConnectionPolicy))
          as ConnectionPolicy;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ConnectionPolicy() / ConnectionPolicy.new instead')
  static ConnectionPolicy create() => ConnectionPolicy._();
  static $pb.GeneratedMessage $_createMessage() => ConnectionPolicy._();
  @$core.override
  ConnectionPolicy createEmptyInstance() => ConnectionPolicy._();
  @$core.pragma('dart2js:noInline')
  static ConnectionPolicy getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ConnectionPolicy>(
          ConnectionPolicy.$_createMessage);
  static ConnectionPolicy? _defaultInstance;

  @$pb.TagNumber(1)
  $1.EndpointRoutePreference get routePreference => $_getN(0);
  @$pb.TagNumber(1)
  set routePreference($1.EndpointRoutePreference value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasRoutePreference() => $_has(0);
  @$pb.TagNumber(1)
  void clearRoutePreference() => $_clearField(1);

  /// cloud_relay_mode 约束 Cloud QUIC Route 使用直连、中继或自动选择；持久真值在 Go Endpoint registry。
  @$pb.TagNumber(2)
  $1.CloudRelayMode get cloudRelayMode => $_getN(1);
  @$pb.TagNumber(2)
  set cloudRelayMode($1.CloudRelayMode value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasCloudRelayMode() => $_has(1);
  @$pb.TagNumber(2)
  void clearCloudRelayMode() => $_clearField(2);

  /// relay_transport 只在 Cloud Relay 可用时收缩中继传输协议（UDP/TCP）；UI 不得把它保存成第二份连接状态。
  @$pb.TagNumber(3)
  $1.CloudRelayTransport get relayTransport => $_getN(2);
  @$pb.TagNumber(3)
  set relayTransport($1.CloudRelayTransport value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasRelayTransport() => $_has(2);
  @$pb.TagNumber(3)
  void clearRelayTransport() => $_clearField(3);
}

class ConnectionPolicyRouteAvailability extends $pb.GeneratedMessage {
  factory ConnectionPolicyRouteAvailability({
    ConnectionRouteKind? routeKind,
    $core.bool? available,
    ConnectionPolicyAvailabilityReason? reason,
  }) {
    final result = ConnectionPolicyRouteAvailability._();
    if (routeKind != null) result.routeKind = routeKind;
    if (available != null) result.available = available;
    if (reason != null) result.reason = reason;
    return result;
  }

  ConnectionPolicyRouteAvailability._();

  factory ConnectionPolicyRouteAvailability.fromBuffer(
          $core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionPolicyRouteAvailability()..mergeFromBuffer(data, registry);
  factory ConnectionPolicyRouteAvailability.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionPolicyRouteAvailability()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ConnectionPolicyRouteAvailability',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: ConnectionPolicyRouteAvailability.$_createMessage)
    ..aE<ConnectionRouteKind>(1, _omitFieldNames ? '' : 'routeKind',
        enumValues: ConnectionRouteKind.values)
    ..aOB(2, _omitFieldNames ? '' : 'available')
    ..aE<ConnectionPolicyAvailabilityReason>(3, _omitFieldNames ? '' : 'reason',
        enumValues: ConnectionPolicyAvailabilityReason.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionPolicyRouteAvailability clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionPolicyRouteAvailability copyWith(
          void Function(ConnectionPolicyRouteAvailability) updates) =>
      super.copyWith((message) =>
              updates(message as ConnectionPolicyRouteAvailability))
          as ConnectionPolicyRouteAvailability;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ConnectionPolicyRouteAvailability() / ConnectionPolicyRouteAvailability.new instead')
  static ConnectionPolicyRouteAvailability create() =>
      ConnectionPolicyRouteAvailability._();
  static $pb.GeneratedMessage $_createMessage() =>
      ConnectionPolicyRouteAvailability._();
  @$core.override
  ConnectionPolicyRouteAvailability createEmptyInstance() =>
      ConnectionPolicyRouteAvailability._();
  @$core.pragma('dart2js:noInline')
  static ConnectionPolicyRouteAvailability getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ConnectionPolicyRouteAvailability>(
          ConnectionPolicyRouteAvailability.$_createMessage);
  static ConnectionPolicyRouteAvailability? _defaultInstance;

  @$pb.TagNumber(1)
  ConnectionRouteKind get routeKind => $_getN(0);
  @$pb.TagNumber(1)
  set routeKind(ConnectionRouteKind value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasRouteKind() => $_has(0);
  @$pb.TagNumber(1)
  void clearRouteKind() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get available => $_getBF(1);
  @$pb.TagNumber(2)
  set available($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasAvailable() => $_has(1);
  @$pb.TagNumber(2)
  void clearAvailable() => $_clearField(2);

  @$pb.TagNumber(3)
  ConnectionPolicyAvailabilityReason get reason => $_getN(2);
  @$pb.TagNumber(3)
  set reason(ConnectionPolicyAvailabilityReason value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasReason() => $_has(2);
  @$pb.TagNumber(3)
  void clearReason() => $_clearField(3);
}

class ConnectionPolicyState extends $pb.GeneratedMessage {
  factory ConnectionPolicyState({
    ConnectionPolicy? policy,
    $core.Iterable<ConnectionPolicyRouteAvailability>? routes,
  }) {
    final result = ConnectionPolicyState._();
    if (policy != null) result.policy = policy;
    if (routes != null) result.routes.addAll(routes);
    return result;
  }

  ConnectionPolicyState._();

  factory ConnectionPolicyState.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionPolicyState()..mergeFromBuffer(data, registry);
  factory ConnectionPolicyState.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionPolicyState()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ConnectionPolicyState',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: ConnectionPolicyState.$_createMessage)
    ..aOM<ConnectionPolicy>(1, _omitFieldNames ? '' : 'policy',
        subBuilder: ConnectionPolicy.$_createMessage)
    ..pPM<ConnectionPolicyRouteAvailability>(2, _omitFieldNames ? '' : 'routes',
        subBuilder: ConnectionPolicyRouteAvailability.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionPolicyState clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionPolicyState copyWith(
          void Function(ConnectionPolicyState) updates) =>
      super.copyWith((message) => updates(message as ConnectionPolicyState))
          as ConnectionPolicyState;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ConnectionPolicyState() / ConnectionPolicyState.new instead')
  static ConnectionPolicyState create() => ConnectionPolicyState._();
  static $pb.GeneratedMessage $_createMessage() => ConnectionPolicyState._();
  @$core.override
  ConnectionPolicyState createEmptyInstance() => ConnectionPolicyState._();
  @$core.pragma('dart2js:noInline')
  static ConnectionPolicyState getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ConnectionPolicyState>(
          ConnectionPolicyState.$_createMessage);
  static ConnectionPolicyState? _defaultInstance;

  @$pb.TagNumber(1)
  ConnectionPolicy get policy => $_getN(0);
  @$pb.TagNumber(1)
  set policy(ConnectionPolicy value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasPolicy() => $_has(0);
  @$pb.TagNumber(1)
  void clearPolicy() => $_clearField(1);
  @$pb.TagNumber(1)
  ConnectionPolicy ensurePolicy() => $_ensure(0);

  @$pb.TagNumber(2)
  $pb.PbList<ConnectionPolicyRouteAvailability> get routes => $_getList(1);
}

class ConnectionPolicyGetRequest extends $pb.GeneratedMessage {
  factory ConnectionPolicyGetRequest({
    $core.String? requestId,
    $core.String? endpointId,
  }) {
    final result = ConnectionPolicyGetRequest._();
    if (requestId != null) result.requestId = requestId;
    if (endpointId != null) result.endpointId = endpointId;
    return result;
  }

  ConnectionPolicyGetRequest._();

  factory ConnectionPolicyGetRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionPolicyGetRequest()..mergeFromBuffer(data, registry);
  factory ConnectionPolicyGetRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionPolicyGetRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ConnectionPolicyGetRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: ConnectionPolicyGetRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOS(2, _omitFieldNames ? '' : 'endpointId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionPolicyGetRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionPolicyGetRequest copyWith(
          void Function(ConnectionPolicyGetRequest) updates) =>
      super.copyWith(
              (message) => updates(message as ConnectionPolicyGetRequest))
          as ConnectionPolicyGetRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ConnectionPolicyGetRequest() / ConnectionPolicyGetRequest.new instead')
  static ConnectionPolicyGetRequest create() => ConnectionPolicyGetRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      ConnectionPolicyGetRequest._();
  @$core.override
  ConnectionPolicyGetRequest createEmptyInstance() =>
      ConnectionPolicyGetRequest._();
  @$core.pragma('dart2js:noInline')
  static ConnectionPolicyGetRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ConnectionPolicyGetRequest>(
          ConnectionPolicyGetRequest.$_createMessage);
  static ConnectionPolicyGetRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get endpointId => $_getSZ(1);
  @$pb.TagNumber(2)
  set endpointId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasEndpointId() => $_has(1);
  @$pb.TagNumber(2)
  void clearEndpointId() => $_clearField(2);
}

class ConnectionPolicyGetResult extends $pb.GeneratedMessage {
  factory ConnectionPolicyGetResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    ConnectionPolicyState? state,
    $0.ApiError? error,
  }) {
    final result = ConnectionPolicyGetResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (state != null) result.state = state;
    if (error != null) result.error = error;
    return result;
  }

  ConnectionPolicyGetResult._();

  factory ConnectionPolicyGetResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionPolicyGetResult()..mergeFromBuffer(data, registry);
  factory ConnectionPolicyGetResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionPolicyGetResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ConnectionPolicyGetResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: ConnectionPolicyGetResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<ConnectionPolicyState>(3, _omitFieldNames ? '' : 'state',
        subBuilder: ConnectionPolicyState.$_createMessage)
    ..aOM<$0.ApiError>(4, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionPolicyGetResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionPolicyGetResult copyWith(
          void Function(ConnectionPolicyGetResult) updates) =>
      super.copyWith((message) => updates(message as ConnectionPolicyGetResult))
          as ConnectionPolicyGetResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ConnectionPolicyGetResult() / ConnectionPolicyGetResult.new instead')
  static ConnectionPolicyGetResult create() => ConnectionPolicyGetResult._();
  static $pb.GeneratedMessage $_createMessage() =>
      ConnectionPolicyGetResult._();
  @$core.override
  ConnectionPolicyGetResult createEmptyInstance() =>
      ConnectionPolicyGetResult._();
  @$core.pragma('dart2js:noInline')
  static ConnectionPolicyGetResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ConnectionPolicyGetResult>(
          ConnectionPolicyGetResult.$_createMessage);
  static ConnectionPolicyGetResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  ConnectionPolicyState get state => $_getN(2);
  @$pb.TagNumber(3)
  set state(ConnectionPolicyState value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasState() => $_has(2);
  @$pb.TagNumber(3)
  void clearState() => $_clearField(3);
  @$pb.TagNumber(3)
  ConnectionPolicyState ensureState() => $_ensure(2);

  @$pb.TagNumber(4)
  $0.ApiError get error => $_getN(3);
  @$pb.TagNumber(4)
  set error($0.ApiError value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasError() => $_has(3);
  @$pb.TagNumber(4)
  void clearError() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.ApiError ensureError() => $_ensure(3);
}

class ConnectionPolicyApplyRequest extends $pb.GeneratedMessage {
  factory ConnectionPolicyApplyRequest({
    $core.String? requestId,
    $core.String? endpointId,
    ConnectionPolicy? policy,
  }) {
    final result = ConnectionPolicyApplyRequest._();
    if (requestId != null) result.requestId = requestId;
    if (endpointId != null) result.endpointId = endpointId;
    if (policy != null) result.policy = policy;
    return result;
  }

  ConnectionPolicyApplyRequest._();

  factory ConnectionPolicyApplyRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionPolicyApplyRequest()..mergeFromBuffer(data, registry);
  factory ConnectionPolicyApplyRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionPolicyApplyRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ConnectionPolicyApplyRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: ConnectionPolicyApplyRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOS(2, _omitFieldNames ? '' : 'endpointId')
    ..aOM<ConnectionPolicy>(3, _omitFieldNames ? '' : 'policy',
        subBuilder: ConnectionPolicy.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionPolicyApplyRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionPolicyApplyRequest copyWith(
          void Function(ConnectionPolicyApplyRequest) updates) =>
      super.copyWith(
              (message) => updates(message as ConnectionPolicyApplyRequest))
          as ConnectionPolicyApplyRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ConnectionPolicyApplyRequest() / ConnectionPolicyApplyRequest.new instead')
  static ConnectionPolicyApplyRequest create() =>
      ConnectionPolicyApplyRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      ConnectionPolicyApplyRequest._();
  @$core.override
  ConnectionPolicyApplyRequest createEmptyInstance() =>
      ConnectionPolicyApplyRequest._();
  @$core.pragma('dart2js:noInline')
  static ConnectionPolicyApplyRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ConnectionPolicyApplyRequest>(
          ConnectionPolicyApplyRequest.$_createMessage);
  static ConnectionPolicyApplyRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get endpointId => $_getSZ(1);
  @$pb.TagNumber(2)
  set endpointId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasEndpointId() => $_has(1);
  @$pb.TagNumber(2)
  void clearEndpointId() => $_clearField(2);

  @$pb.TagNumber(3)
  ConnectionPolicy get policy => $_getN(2);
  @$pb.TagNumber(3)
  set policy(ConnectionPolicy value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasPolicy() => $_has(2);
  @$pb.TagNumber(3)
  void clearPolicy() => $_clearField(3);
  @$pb.TagNumber(3)
  ConnectionPolicy ensurePolicy() => $_ensure(2);
}

class ConnectionPolicyApplyResult extends $pb.GeneratedMessage {
  factory ConnectionPolicyApplyResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    ConnectionPolicyState? state,
    $0.ApiError? error,
  }) {
    final result = ConnectionPolicyApplyResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (state != null) result.state = state;
    if (error != null) result.error = error;
    return result;
  }

  ConnectionPolicyApplyResult._();

  factory ConnectionPolicyApplyResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionPolicyApplyResult()..mergeFromBuffer(data, registry);
  factory ConnectionPolicyApplyResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionPolicyApplyResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ConnectionPolicyApplyResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: ConnectionPolicyApplyResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<ConnectionPolicyState>(3, _omitFieldNames ? '' : 'state',
        subBuilder: ConnectionPolicyState.$_createMessage)
    ..aOM<$0.ApiError>(4, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionPolicyApplyResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionPolicyApplyResult copyWith(
          void Function(ConnectionPolicyApplyResult) updates) =>
      super.copyWith(
              (message) => updates(message as ConnectionPolicyApplyResult))
          as ConnectionPolicyApplyResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ConnectionPolicyApplyResult() / ConnectionPolicyApplyResult.new instead')
  static ConnectionPolicyApplyResult create() =>
      ConnectionPolicyApplyResult._();
  static $pb.GeneratedMessage $_createMessage() =>
      ConnectionPolicyApplyResult._();
  @$core.override
  ConnectionPolicyApplyResult createEmptyInstance() =>
      ConnectionPolicyApplyResult._();
  @$core.pragma('dart2js:noInline')
  static ConnectionPolicyApplyResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ConnectionPolicyApplyResult>(
          ConnectionPolicyApplyResult.$_createMessage);
  static ConnectionPolicyApplyResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  ConnectionPolicyState get state => $_getN(2);
  @$pb.TagNumber(3)
  set state(ConnectionPolicyState value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasState() => $_has(2);
  @$pb.TagNumber(3)
  void clearState() => $_clearField(3);
  @$pb.TagNumber(3)
  ConnectionPolicyState ensureState() => $_ensure(2);

  @$pb.TagNumber(4)
  $0.ApiError get error => $_getN(3);
  @$pb.TagNumber(4)
  set error($0.ApiError value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasError() => $_has(3);
  @$pb.TagNumber(4)
  void clearError() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.ApiError ensureError() => $_ensure(3);
}

/// ConnectionSnapshotGetRequest 重新采样当前 session handle 的实际 transport 状态。
/// session_handle 属于同一 Engine generation；stale 或 closing handle 必须显式失败。
class ConnectionSnapshotGetRequest extends $pb.GeneratedMessage {
  factory ConnectionSnapshotGetRequest({
    $core.String? requestId,
    $fixnum.Int64? sessionHandle,
  }) {
    final result = ConnectionSnapshotGetRequest._();
    if (requestId != null) result.requestId = requestId;
    if (sessionHandle != null) result.sessionHandle = sessionHandle;
    return result;
  }

  ConnectionSnapshotGetRequest._();

  factory ConnectionSnapshotGetRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionSnapshotGetRequest()..mergeFromBuffer(data, registry);
  factory ConnectionSnapshotGetRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionSnapshotGetRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ConnectionSnapshotGetRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: ConnectionSnapshotGetRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'sessionHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionSnapshotGetRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionSnapshotGetRequest copyWith(
          void Function(ConnectionSnapshotGetRequest) updates) =>
      super.copyWith(
              (message) => updates(message as ConnectionSnapshotGetRequest))
          as ConnectionSnapshotGetRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ConnectionSnapshotGetRequest() / ConnectionSnapshotGetRequest.new instead')
  static ConnectionSnapshotGetRequest create() =>
      ConnectionSnapshotGetRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      ConnectionSnapshotGetRequest._();
  @$core.override
  ConnectionSnapshotGetRequest createEmptyInstance() =>
      ConnectionSnapshotGetRequest._();
  @$core.pragma('dart2js:noInline')
  static ConnectionSnapshotGetRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ConnectionSnapshotGetRequest>(
          ConnectionSnapshotGetRequest.$_createMessage);
  static ConnectionSnapshotGetRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get sessionHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set sessionHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSessionHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearSessionHandle() => $_clearField(2);
}

class ConnectionSnapshotGetResult extends $pb.GeneratedMessage {
  factory ConnectionSnapshotGetResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    $fixnum.Int64? sessionHandle,
    ConnectionSnapshot? connection,
    $0.ApiError? error,
  }) {
    final result = ConnectionSnapshotGetResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (sessionHandle != null) result.sessionHandle = sessionHandle;
    if (connection != null) result.connection = connection;
    if (error != null) result.error = error;
    return result;
  }

  ConnectionSnapshotGetResult._();

  factory ConnectionSnapshotGetResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionSnapshotGetResult()..mergeFromBuffer(data, registry);
  factory ConnectionSnapshotGetResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConnectionSnapshotGetResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ConnectionSnapshotGetResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: ConnectionSnapshotGetResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'sessionHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<ConnectionSnapshot>(4, _omitFieldNames ? '' : 'connection',
        subBuilder: ConnectionSnapshot.$_createMessage)
    ..aOM<$0.ApiError>(5, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionSnapshotGetResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConnectionSnapshotGetResult copyWith(
          void Function(ConnectionSnapshotGetResult) updates) =>
      super.copyWith(
              (message) => updates(message as ConnectionSnapshotGetResult))
          as ConnectionSnapshotGetResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ConnectionSnapshotGetResult() / ConnectionSnapshotGetResult.new instead')
  static ConnectionSnapshotGetResult create() =>
      ConnectionSnapshotGetResult._();
  static $pb.GeneratedMessage $_createMessage() =>
      ConnectionSnapshotGetResult._();
  @$core.override
  ConnectionSnapshotGetResult createEmptyInstance() =>
      ConnectionSnapshotGetResult._();
  @$core.pragma('dart2js:noInline')
  static ConnectionSnapshotGetResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ConnectionSnapshotGetResult>(
          ConnectionSnapshotGetResult.$_createMessage);
  static ConnectionSnapshotGetResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get sessionHandle => $_getI64(2);
  @$pb.TagNumber(3)
  set sessionHandle($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasSessionHandle() => $_has(2);
  @$pb.TagNumber(3)
  void clearSessionHandle() => $_clearField(3);

  @$pb.TagNumber(4)
  ConnectionSnapshot get connection => $_getN(3);
  @$pb.TagNumber(4)
  set connection(ConnectionSnapshot value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasConnection() => $_has(3);
  @$pb.TagNumber(4)
  void clearConnection() => $_clearField(4);
  @$pb.TagNumber(4)
  ConnectionSnapshot ensureConnection() => $_ensure(3);

  @$pb.TagNumber(5)
  $0.ApiError get error => $_getN(4);
  @$pb.TagNumber(5)
  set error($0.ApiError value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasError() => $_has(4);
  @$pb.TagNumber(5)
  void clearError() => $_clearField(5);
  @$pb.TagNumber(5)
  $0.ApiError ensureError() => $_ensure(4);
}

/// SessionInvalidateRequest removes the exact Go-owned endpoint generation behind
/// a binding session. It is reserved for confirmed platform network changes; a
/// normal CloseSession still releases only the caller's consumer lease.
class SessionInvalidateRequest extends $pb.GeneratedMessage {
  factory SessionInvalidateRequest({
    $core.String? requestId,
    $fixnum.Int64? sessionHandle,
  }) {
    final result = SessionInvalidateRequest._();
    if (requestId != null) result.requestId = requestId;
    if (sessionHandle != null) result.sessionHandle = sessionHandle;
    return result;
  }

  SessionInvalidateRequest._();

  factory SessionInvalidateRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SessionInvalidateRequest()..mergeFromBuffer(data, registry);
  factory SessionInvalidateRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SessionInvalidateRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SessionInvalidateRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: SessionInvalidateRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'sessionHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SessionInvalidateRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SessionInvalidateRequest copyWith(
          void Function(SessionInvalidateRequest) updates) =>
      super.copyWith((message) => updates(message as SessionInvalidateRequest))
          as SessionInvalidateRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SessionInvalidateRequest() / SessionInvalidateRequest.new instead')
  static SessionInvalidateRequest create() => SessionInvalidateRequest._();
  static $pb.GeneratedMessage $_createMessage() => SessionInvalidateRequest._();
  @$core.override
  SessionInvalidateRequest createEmptyInstance() =>
      SessionInvalidateRequest._();
  @$core.pragma('dart2js:noInline')
  static SessionInvalidateRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SessionInvalidateRequest>(
          SessionInvalidateRequest.$_createMessage);
  static SessionInvalidateRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get sessionHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set sessionHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSessionHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearSessionHandle() => $_clearField(2);
}

class SessionInvalidateResult extends $pb.GeneratedMessage {
  factory SessionInvalidateResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    $fixnum.Int64? sessionHandle,
    $0.ApiError? error,
  }) {
    final result = SessionInvalidateResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (sessionHandle != null) result.sessionHandle = sessionHandle;
    if (error != null) result.error = error;
    return result;
  }

  SessionInvalidateResult._();

  factory SessionInvalidateResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SessionInvalidateResult()..mergeFromBuffer(data, registry);
  factory SessionInvalidateResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SessionInvalidateResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SessionInvalidateResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: SessionInvalidateResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'sessionHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<$0.ApiError>(4, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SessionInvalidateResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SessionInvalidateResult copyWith(
          void Function(SessionInvalidateResult) updates) =>
      super.copyWith((message) => updates(message as SessionInvalidateResult))
          as SessionInvalidateResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SessionInvalidateResult() / SessionInvalidateResult.new instead')
  static SessionInvalidateResult create() => SessionInvalidateResult._();
  static $pb.GeneratedMessage $_createMessage() => SessionInvalidateResult._();
  @$core.override
  SessionInvalidateResult createEmptyInstance() => SessionInvalidateResult._();
  @$core.pragma('dart2js:noInline')
  static SessionInvalidateResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SessionInvalidateResult>(
          SessionInvalidateResult.$_createMessage);
  static SessionInvalidateResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get sessionHandle => $_getI64(2);
  @$pb.TagNumber(3)
  set sessionHandle($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasSessionHandle() => $_has(2);
  @$pb.TagNumber(3)
  void clearSessionHandle() => $_clearField(3);

  @$pb.TagNumber(4)
  $0.ApiError get error => $_getN(3);
  @$pb.TagNumber(4)
  set error($0.ApiError value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasError() => $_has(3);
  @$pb.TagNumber(4)
  void clearError() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.ApiError ensureError() => $_ensure(3);
}

/// EndpointDisconnectRequest is the explicit user disconnect operation. Unlike
/// cancelling OpenSession, it waits behind any in-flight endpoint acquisition,
/// fences that generation, and closes the pooled physical session.
class EndpointDisconnectRequest extends $pb.GeneratedMessage {
  factory EndpointDisconnectRequest({
    $core.String? requestId,
    $core.String? endpointId,
  }) {
    final result = EndpointDisconnectRequest._();
    if (requestId != null) result.requestId = requestId;
    if (endpointId != null) result.endpointId = endpointId;
    return result;
  }

  EndpointDisconnectRequest._();

  factory EndpointDisconnectRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointDisconnectRequest()..mergeFromBuffer(data, registry);
  factory EndpointDisconnectRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointDisconnectRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EndpointDisconnectRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EndpointDisconnectRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOS(2, _omitFieldNames ? '' : 'endpointId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointDisconnectRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointDisconnectRequest copyWith(
          void Function(EndpointDisconnectRequest) updates) =>
      super.copyWith((message) => updates(message as EndpointDisconnectRequest))
          as EndpointDisconnectRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EndpointDisconnectRequest() / EndpointDisconnectRequest.new instead')
  static EndpointDisconnectRequest create() => EndpointDisconnectRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      EndpointDisconnectRequest._();
  @$core.override
  EndpointDisconnectRequest createEmptyInstance() =>
      EndpointDisconnectRequest._();
  @$core.pragma('dart2js:noInline')
  static EndpointDisconnectRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EndpointDisconnectRequest>(
          EndpointDisconnectRequest.$_createMessage);
  static EndpointDisconnectRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get endpointId => $_getSZ(1);
  @$pb.TagNumber(2)
  set endpointId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasEndpointId() => $_has(1);
  @$pb.TagNumber(2)
  void clearEndpointId() => $_clearField(2);
}

class EndpointDisconnectResult extends $pb.GeneratedMessage {
  factory EndpointDisconnectResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    $core.String? endpointId,
    $0.ApiError? error,
  }) {
    final result = EndpointDisconnectResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (endpointId != null) result.endpointId = endpointId;
    if (error != null) result.error = error;
    return result;
  }

  EndpointDisconnectResult._();

  factory EndpointDisconnectResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointDisconnectResult()..mergeFromBuffer(data, registry);
  factory EndpointDisconnectResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointDisconnectResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EndpointDisconnectResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EndpointDisconnectResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(3, _omitFieldNames ? '' : 'endpointId')
    ..aOM<$0.ApiError>(4, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointDisconnectResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointDisconnectResult copyWith(
          void Function(EndpointDisconnectResult) updates) =>
      super.copyWith((message) => updates(message as EndpointDisconnectResult))
          as EndpointDisconnectResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EndpointDisconnectResult() / EndpointDisconnectResult.new instead')
  static EndpointDisconnectResult create() => EndpointDisconnectResult._();
  static $pb.GeneratedMessage $_createMessage() => EndpointDisconnectResult._();
  @$core.override
  EndpointDisconnectResult createEmptyInstance() =>
      EndpointDisconnectResult._();
  @$core.pragma('dart2js:noInline')
  static EndpointDisconnectResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EndpointDisconnectResult>(
          EndpointDisconnectResult.$_createMessage);
  static EndpointDisconnectResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get endpointId => $_getSZ(2);
  @$pb.TagNumber(3)
  set endpointId($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasEndpointId() => $_has(2);
  @$pb.TagNumber(3)
  void clearEndpointId() => $_clearField(3);

  @$pb.TagNumber(4)
  $0.ApiError get error => $_getN(3);
  @$pb.TagNumber(4)
  set error($0.ApiError value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasError() => $_has(3);
  @$pb.TagNumber(4)
  void clearError() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.ApiError ensureError() => $_ensure(3);
}

/// EndpointCloudPresenceGet asks the endpoint's cached Edge directly whether
/// the paired daemon currently owns an authenticated AgentGateway connection.
class EndpointCloudPresenceGetRequest extends $pb.GeneratedMessage {
  factory EndpointCloudPresenceGetRequest({
    $core.String? requestId,
    $core.String? endpointId,
  }) {
    final result = EndpointCloudPresenceGetRequest._();
    if (requestId != null) result.requestId = requestId;
    if (endpointId != null) result.endpointId = endpointId;
    return result;
  }

  EndpointCloudPresenceGetRequest._();

  factory EndpointCloudPresenceGetRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointCloudPresenceGetRequest()..mergeFromBuffer(data, registry);
  factory EndpointCloudPresenceGetRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointCloudPresenceGetRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EndpointCloudPresenceGetRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EndpointCloudPresenceGetRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOS(2, _omitFieldNames ? '' : 'endpointId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointCloudPresenceGetRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointCloudPresenceGetRequest copyWith(
          void Function(EndpointCloudPresenceGetRequest) updates) =>
      super.copyWith(
              (message) => updates(message as EndpointCloudPresenceGetRequest))
          as EndpointCloudPresenceGetRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EndpointCloudPresenceGetRequest() / EndpointCloudPresenceGetRequest.new instead')
  static EndpointCloudPresenceGetRequest create() =>
      EndpointCloudPresenceGetRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      EndpointCloudPresenceGetRequest._();
  @$core.override
  EndpointCloudPresenceGetRequest createEmptyInstance() =>
      EndpointCloudPresenceGetRequest._();
  @$core.pragma('dart2js:noInline')
  static EndpointCloudPresenceGetRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EndpointCloudPresenceGetRequest>(
          EndpointCloudPresenceGetRequest.$_createMessage);
  static EndpointCloudPresenceGetRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get endpointId => $_getSZ(1);
  @$pb.TagNumber(2)
  set endpointId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasEndpointId() => $_has(1);
  @$pb.TagNumber(2)
  void clearEndpointId() => $_clearField(2);
}

class EndpointCloudPresenceGetResult extends $pb.GeneratedMessage {
  factory EndpointCloudPresenceGetResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    $core.String? endpointId,
    $core.bool? online,
    $0.ApiError? error,
    $core.String? deviceId,
    $core.String? deviceFingerprint,
    $core.String? daemonId,
    $core.String? edgeId,
    $core.String? edgeName,
    $core.String? edgeRegion,
    $core.String? edgePublicEndpoint,
    $core.String? edgeServerName,
    $core.String? locatorSource,
    $core.bool? refreshedFromController,
  }) {
    final result = EndpointCloudPresenceGetResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (endpointId != null) result.endpointId = endpointId;
    if (online != null) result.online = online;
    if (error != null) result.error = error;
    if (deviceId != null) result.deviceId = deviceId;
    if (deviceFingerprint != null) result.deviceFingerprint = deviceFingerprint;
    if (daemonId != null) result.daemonId = daemonId;
    if (edgeId != null) result.edgeId = edgeId;
    if (edgeName != null) result.edgeName = edgeName;
    if (edgeRegion != null) result.edgeRegion = edgeRegion;
    if (edgePublicEndpoint != null)
      result.edgePublicEndpoint = edgePublicEndpoint;
    if (edgeServerName != null) result.edgeServerName = edgeServerName;
    if (locatorSource != null) result.locatorSource = locatorSource;
    if (refreshedFromController != null)
      result.refreshedFromController = refreshedFromController;
    return result;
  }

  EndpointCloudPresenceGetResult._();

  factory EndpointCloudPresenceGetResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointCloudPresenceGetResult()..mergeFromBuffer(data, registry);
  factory EndpointCloudPresenceGetResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointCloudPresenceGetResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EndpointCloudPresenceGetResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EndpointCloudPresenceGetResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(3, _omitFieldNames ? '' : 'endpointId')
    ..aOB(4, _omitFieldNames ? '' : 'online')
    ..aOM<$0.ApiError>(5, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..aOS(6, _omitFieldNames ? '' : 'deviceId')
    ..aOS(7, _omitFieldNames ? '' : 'deviceFingerprint')
    ..aOS(8, _omitFieldNames ? '' : 'daemonId')
    ..aOS(9, _omitFieldNames ? '' : 'edgeId')
    ..aOS(10, _omitFieldNames ? '' : 'edgeName')
    ..aOS(11, _omitFieldNames ? '' : 'edgeRegion')
    ..aOS(12, _omitFieldNames ? '' : 'edgePublicEndpoint')
    ..aOS(13, _omitFieldNames ? '' : 'edgeServerName')
    ..aOS(14, _omitFieldNames ? '' : 'locatorSource')
    ..aOB(15, _omitFieldNames ? '' : 'refreshedFromController')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointCloudPresenceGetResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointCloudPresenceGetResult copyWith(
          void Function(EndpointCloudPresenceGetResult) updates) =>
      super.copyWith(
              (message) => updates(message as EndpointCloudPresenceGetResult))
          as EndpointCloudPresenceGetResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EndpointCloudPresenceGetResult() / EndpointCloudPresenceGetResult.new instead')
  static EndpointCloudPresenceGetResult create() =>
      EndpointCloudPresenceGetResult._();
  static $pb.GeneratedMessage $_createMessage() =>
      EndpointCloudPresenceGetResult._();
  @$core.override
  EndpointCloudPresenceGetResult createEmptyInstance() =>
      EndpointCloudPresenceGetResult._();
  @$core.pragma('dart2js:noInline')
  static EndpointCloudPresenceGetResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EndpointCloudPresenceGetResult>(
          EndpointCloudPresenceGetResult.$_createMessage);
  static EndpointCloudPresenceGetResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get endpointId => $_getSZ(2);
  @$pb.TagNumber(3)
  set endpointId($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasEndpointId() => $_has(2);
  @$pb.TagNumber(3)
  void clearEndpointId() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get online => $_getBF(3);
  @$pb.TagNumber(4)
  set online($core.bool value) => $_setBool(3, value);
  @$pb.TagNumber(4)
  $core.bool hasOnline() => $_has(3);
  @$pb.TagNumber(4)
  void clearOnline() => $_clearField(4);

  @$pb.TagNumber(5)
  $0.ApiError get error => $_getN(4);
  @$pb.TagNumber(5)
  set error($0.ApiError value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasError() => $_has(4);
  @$pb.TagNumber(5)
  void clearError() => $_clearField(5);
  @$pb.TagNumber(5)
  $0.ApiError ensureError() => $_ensure(4);

  @$pb.TagNumber(6)
  $core.String get deviceId => $_getSZ(5);
  @$pb.TagNumber(6)
  set deviceId($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasDeviceId() => $_has(5);
  @$pb.TagNumber(6)
  void clearDeviceId() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get deviceFingerprint => $_getSZ(6);
  @$pb.TagNumber(7)
  set deviceFingerprint($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasDeviceFingerprint() => $_has(6);
  @$pb.TagNumber(7)
  void clearDeviceFingerprint() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get daemonId => $_getSZ(7);
  @$pb.TagNumber(8)
  set daemonId($core.String value) => $_setString(7, value);
  @$pb.TagNumber(8)
  $core.bool hasDaemonId() => $_has(7);
  @$pb.TagNumber(8)
  void clearDaemonId() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.String get edgeId => $_getSZ(8);
  @$pb.TagNumber(9)
  set edgeId($core.String value) => $_setString(8, value);
  @$pb.TagNumber(9)
  $core.bool hasEdgeId() => $_has(8);
  @$pb.TagNumber(9)
  void clearEdgeId() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.String get edgeName => $_getSZ(9);
  @$pb.TagNumber(10)
  set edgeName($core.String value) => $_setString(9, value);
  @$pb.TagNumber(10)
  $core.bool hasEdgeName() => $_has(9);
  @$pb.TagNumber(10)
  void clearEdgeName() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.String get edgeRegion => $_getSZ(10);
  @$pb.TagNumber(11)
  set edgeRegion($core.String value) => $_setString(10, value);
  @$pb.TagNumber(11)
  $core.bool hasEdgeRegion() => $_has(10);
  @$pb.TagNumber(11)
  void clearEdgeRegion() => $_clearField(11);

  @$pb.TagNumber(12)
  $core.String get edgePublicEndpoint => $_getSZ(11);
  @$pb.TagNumber(12)
  set edgePublicEndpoint($core.String value) => $_setString(11, value);
  @$pb.TagNumber(12)
  $core.bool hasEdgePublicEndpoint() => $_has(11);
  @$pb.TagNumber(12)
  void clearEdgePublicEndpoint() => $_clearField(12);

  @$pb.TagNumber(13)
  $core.String get edgeServerName => $_getSZ(12);
  @$pb.TagNumber(13)
  set edgeServerName($core.String value) => $_setString(12, value);
  @$pb.TagNumber(13)
  $core.bool hasEdgeServerName() => $_has(12);
  @$pb.TagNumber(13)
  void clearEdgeServerName() => $_clearField(13);

  @$pb.TagNumber(14)
  $core.String get locatorSource => $_getSZ(13);
  @$pb.TagNumber(14)
  set locatorSource($core.String value) => $_setString(13, value);
  @$pb.TagNumber(14)
  $core.bool hasLocatorSource() => $_has(13);
  @$pb.TagNumber(14)
  void clearLocatorSource() => $_clearField(14);

  @$pb.TagNumber(15)
  $core.bool get refreshedFromController => $_getBF(14);
  @$pb.TagNumber(15)
  set refreshedFromController($core.bool value) => $_setBool(14, value);
  @$pb.TagNumber(15)
  $core.bool hasRefreshedFromController() => $_has(14);
  @$pb.TagNumber(15)
  void clearRefreshedFromController() => $_clearField(15);
}

class OpenSessionRequest extends $pb.GeneratedMessage {
  factory OpenSessionRequest({
    $core.String? requestId,
    $core.String? endpointId,
    $core.String? routeOverride,
    ConnectIntent? intent,
  }) {
    final result = OpenSessionRequest._();
    if (requestId != null) result.requestId = requestId;
    if (endpointId != null) result.endpointId = endpointId;
    if (routeOverride != null) result.routeOverride = routeOverride;
    if (intent != null) result.intent = intent;
    return result;
  }

  OpenSessionRequest._();

  factory OpenSessionRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      OpenSessionRequest()..mergeFromBuffer(data, registry);
  factory OpenSessionRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      OpenSessionRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'OpenSessionRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: OpenSessionRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOS(2, _omitFieldNames ? '' : 'endpointId')
    ..aOS(3, _omitFieldNames ? '' : 'routeOverride')
    ..aE<ConnectIntent>(4, _omitFieldNames ? '' : 'intent',
        enumValues: ConnectIntent.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  OpenSessionRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  OpenSessionRequest copyWith(void Function(OpenSessionRequest) updates) =>
      super.copyWith((message) => updates(message as OpenSessionRequest))
          as OpenSessionRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use OpenSessionRequest() / OpenSessionRequest.new instead')
  static OpenSessionRequest create() => OpenSessionRequest._();
  static $pb.GeneratedMessage $_createMessage() => OpenSessionRequest._();
  @$core.override
  OpenSessionRequest createEmptyInstance() => OpenSessionRequest._();
  @$core.pragma('dart2js:noInline')
  static OpenSessionRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<OpenSessionRequest>(
          OpenSessionRequest.$_createMessage);
  static OpenSessionRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get endpointId => $_getSZ(1);
  @$pb.TagNumber(2)
  set endpointId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasEndpointId() => $_has(1);
  @$pb.TagNumber(2)
  void clearEndpointId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get routeOverride => $_getSZ(2);
  @$pb.TagNumber(3)
  set routeOverride($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasRouteOverride() => $_has(2);
  @$pb.TagNumber(3)
  void clearRouteOverride() => $_clearField(3);

  @$pb.TagNumber(4)
  ConnectIntent get intent => $_getN(3);
  @$pb.TagNumber(4)
  set intent(ConnectIntent value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasIntent() => $_has(3);
  @$pb.TagNumber(4)
  void clearIntent() => $_clearField(4);
}

class ImportPairingRequest extends $pb.GeneratedMessage {
  factory ImportPairingRequest({
    $core.String? requestId,
    $core.String? portablePayload,
    $core.String? expectedEndpointId,
  }) {
    final result = ImportPairingRequest._();
    if (requestId != null) result.requestId = requestId;
    if (portablePayload != null) result.portablePayload = portablePayload;
    if (expectedEndpointId != null)
      result.expectedEndpointId = expectedEndpointId;
    return result;
  }

  ImportPairingRequest._();

  factory ImportPairingRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ImportPairingRequest()..mergeFromBuffer(data, registry);
  factory ImportPairingRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ImportPairingRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ImportPairingRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: ImportPairingRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOS(2, _omitFieldNames ? '' : 'portablePayload')
    ..aOS(3, _omitFieldNames ? '' : 'expectedEndpointId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ImportPairingRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ImportPairingRequest copyWith(void Function(ImportPairingRequest) updates) =>
      super.copyWith((message) => updates(message as ImportPairingRequest))
          as ImportPairingRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ImportPairingRequest() / ImportPairingRequest.new instead')
  static ImportPairingRequest create() => ImportPairingRequest._();
  static $pb.GeneratedMessage $_createMessage() => ImportPairingRequest._();
  @$core.override
  ImportPairingRequest createEmptyInstance() => ImportPairingRequest._();
  @$core.pragma('dart2js:noInline')
  static ImportPairingRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ImportPairingRequest>(
          ImportPairingRequest.$_createMessage);
  static ImportPairingRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get portablePayload => $_getSZ(1);
  @$pb.TagNumber(2)
  set portablePayload($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPortablePayload() => $_has(1);
  @$pb.TagNumber(2)
  void clearPortablePayload() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get expectedEndpointId => $_getSZ(2);
  @$pb.TagNumber(3)
  set expectedEndpointId($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasExpectedEndpointId() => $_has(2);
  @$pb.TagNumber(3)
  void clearExpectedEndpointId() => $_clearField(3);
}

class ImportPairingResult extends $pb.GeneratedMessage {
  factory ImportPairingResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    $1.EndpointConfigV1? endpoint,
    $core.String? ticketId,
    $core.String? clientKeyFingerprint,
    $fixnum.Int64? expiresAtUnixNano,
    $core.bool? authorizationRequired,
    $0.ApiError? error,
    $1.EndpointRegistryV1? registry,
  }) {
    final result = ImportPairingResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (endpoint != null) result.endpoint = endpoint;
    if (ticketId != null) result.ticketId = ticketId;
    if (clientKeyFingerprint != null)
      result.clientKeyFingerprint = clientKeyFingerprint;
    if (expiresAtUnixNano != null) result.expiresAtUnixNano = expiresAtUnixNano;
    if (authorizationRequired != null)
      result.authorizationRequired = authorizationRequired;
    if (error != null) result.error = error;
    if (registry != null) result.registry = registry;
    return result;
  }

  ImportPairingResult._();

  factory ImportPairingResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ImportPairingResult()..mergeFromBuffer(data, registry);
  factory ImportPairingResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ImportPairingResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ImportPairingResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: ImportPairingResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<$1.EndpointConfigV1>(3, _omitFieldNames ? '' : 'endpoint',
        subBuilder: $1.EndpointConfigV1.$_createMessage)
    ..aOS(4, _omitFieldNames ? '' : 'ticketId')
    ..aOS(5, _omitFieldNames ? '' : 'clientKeyFingerprint')
    ..aInt64(6, _omitFieldNames ? '' : 'expiresAtUnixNano')
    ..aOB(7, _omitFieldNames ? '' : 'authorizationRequired')
    ..aOM<$0.ApiError>(8, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..aOM<$1.EndpointRegistryV1>(9, _omitFieldNames ? '' : 'registry',
        subBuilder: $1.EndpointRegistryV1.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ImportPairingResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ImportPairingResult copyWith(void Function(ImportPairingResult) updates) =>
      super.copyWith((message) => updates(message as ImportPairingResult))
          as ImportPairingResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use ImportPairingResult() / ImportPairingResult.new instead')
  static ImportPairingResult create() => ImportPairingResult._();
  static $pb.GeneratedMessage $_createMessage() => ImportPairingResult._();
  @$core.override
  ImportPairingResult createEmptyInstance() => ImportPairingResult._();
  @$core.pragma('dart2js:noInline')
  static ImportPairingResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ImportPairingResult>(
          ImportPairingResult.$_createMessage);
  static ImportPairingResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $1.EndpointConfigV1 get endpoint => $_getN(2);
  @$pb.TagNumber(3)
  set endpoint($1.EndpointConfigV1 value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasEndpoint() => $_has(2);
  @$pb.TagNumber(3)
  void clearEndpoint() => $_clearField(3);
  @$pb.TagNumber(3)
  $1.EndpointConfigV1 ensureEndpoint() => $_ensure(2);

  @$pb.TagNumber(4)
  $core.String get ticketId => $_getSZ(3);
  @$pb.TagNumber(4)
  set ticketId($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasTicketId() => $_has(3);
  @$pb.TagNumber(4)
  void clearTicketId() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get clientKeyFingerprint => $_getSZ(4);
  @$pb.TagNumber(5)
  set clientKeyFingerprint($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasClientKeyFingerprint() => $_has(4);
  @$pb.TagNumber(5)
  void clearClientKeyFingerprint() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get expiresAtUnixNano => $_getI64(5);
  @$pb.TagNumber(6)
  set expiresAtUnixNano($fixnum.Int64 value) => $_setInt64(5, value);
  @$pb.TagNumber(6)
  $core.bool hasExpiresAtUnixNano() => $_has(5);
  @$pb.TagNumber(6)
  void clearExpiresAtUnixNano() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.bool get authorizationRequired => $_getBF(6);
  @$pb.TagNumber(7)
  set authorizationRequired($core.bool value) => $_setBool(6, value);
  @$pb.TagNumber(7)
  $core.bool hasAuthorizationRequired() => $_has(6);
  @$pb.TagNumber(7)
  void clearAuthorizationRequired() => $_clearField(7);

  @$pb.TagNumber(8)
  $0.ApiError get error => $_getN(7);
  @$pb.TagNumber(8)
  set error($0.ApiError value) => $_setField(8, value);
  @$pb.TagNumber(8)
  $core.bool hasError() => $_has(7);
  @$pb.TagNumber(8)
  void clearError() => $_clearField(8);
  @$pb.TagNumber(8)
  $0.ApiError ensureError() => $_ensure(7);

  @$pb.TagNumber(9)
  $1.EndpointRegistryV1 get registry => $_getN(8);
  @$pb.TagNumber(9)
  set registry($1.EndpointRegistryV1 value) => $_setField(9, value);
  @$pb.TagNumber(9)
  $core.bool hasRegistry() => $_has(8);
  @$pb.TagNumber(9)
  void clearRegistry() => $_clearField(9);
  @$pb.TagNumber(9)
  $1.EndpointRegistryV1 ensureRegistry() => $_ensure(8);
}

class DeleteCredentialRequest extends $pb.GeneratedMessage {
  factory DeleteCredentialRequest({
    $core.String? requestId,
    $core.String? credentialRef,
  }) {
    final result = DeleteCredentialRequest._();
    if (requestId != null) result.requestId = requestId;
    if (credentialRef != null) result.credentialRef = credentialRef;
    return result;
  }

  DeleteCredentialRequest._();

  factory DeleteCredentialRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteCredentialRequest()..mergeFromBuffer(data, registry);
  factory DeleteCredentialRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteCredentialRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DeleteCredentialRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: DeleteCredentialRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOS(2, _omitFieldNames ? '' : 'credentialRef')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteCredentialRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteCredentialRequest copyWith(
          void Function(DeleteCredentialRequest) updates) =>
      super.copyWith((message) => updates(message as DeleteCredentialRequest))
          as DeleteCredentialRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DeleteCredentialRequest() / DeleteCredentialRequest.new instead')
  static DeleteCredentialRequest create() => DeleteCredentialRequest._();
  static $pb.GeneratedMessage $_createMessage() => DeleteCredentialRequest._();
  @$core.override
  DeleteCredentialRequest createEmptyInstance() => DeleteCredentialRequest._();
  @$core.pragma('dart2js:noInline')
  static DeleteCredentialRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DeleteCredentialRequest>(
          DeleteCredentialRequest.$_createMessage);
  static DeleteCredentialRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get credentialRef => $_getSZ(1);
  @$pb.TagNumber(2)
  set credentialRef($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasCredentialRef() => $_has(1);
  @$pb.TagNumber(2)
  void clearCredentialRef() => $_clearField(2);
}

class DeleteCredentialResult extends $pb.GeneratedMessage {
  factory DeleteCredentialResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    $0.ApiError? error,
  }) {
    final result = DeleteCredentialResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (error != null) result.error = error;
    return result;
  }

  DeleteCredentialResult._();

  factory DeleteCredentialResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteCredentialResult()..mergeFromBuffer(data, registry);
  factory DeleteCredentialResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteCredentialResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DeleteCredentialResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: DeleteCredentialResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<$0.ApiError>(3, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteCredentialResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteCredentialResult copyWith(
          void Function(DeleteCredentialResult) updates) =>
      super.copyWith((message) => updates(message as DeleteCredentialResult))
          as DeleteCredentialResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DeleteCredentialResult() / DeleteCredentialResult.new instead')
  static DeleteCredentialResult create() => DeleteCredentialResult._();
  static $pb.GeneratedMessage $_createMessage() => DeleteCredentialResult._();
  @$core.override
  DeleteCredentialResult createEmptyInstance() => DeleteCredentialResult._();
  @$core.pragma('dart2js:noInline')
  static DeleteCredentialResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DeleteCredentialResult>(
          DeleteCredentialResult.$_createMessage);
  static DeleteCredentialResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $0.ApiError get error => $_getN(2);
  @$pb.TagNumber(3)
  set error($0.ApiError value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasError() => $_has(2);
  @$pb.TagNumber(3)
  void clearError() => $_clearField(3);
  @$pb.TagNumber(3)
  $0.ApiError ensureError() => $_ensure(2);
}

class EndpointRegistryGetRequest extends $pb.GeneratedMessage {
  factory EndpointRegistryGetRequest({
    $core.String? requestId,
  }) {
    final result = EndpointRegistryGetRequest._();
    if (requestId != null) result.requestId = requestId;
    return result;
  }

  EndpointRegistryGetRequest._();

  factory EndpointRegistryGetRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointRegistryGetRequest()..mergeFromBuffer(data, registry);
  factory EndpointRegistryGetRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointRegistryGetRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EndpointRegistryGetRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EndpointRegistryGetRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointRegistryGetRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointRegistryGetRequest copyWith(
          void Function(EndpointRegistryGetRequest) updates) =>
      super.copyWith(
              (message) => updates(message as EndpointRegistryGetRequest))
          as EndpointRegistryGetRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EndpointRegistryGetRequest() / EndpointRegistryGetRequest.new instead')
  static EndpointRegistryGetRequest create() => EndpointRegistryGetRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      EndpointRegistryGetRequest._();
  @$core.override
  EndpointRegistryGetRequest createEmptyInstance() =>
      EndpointRegistryGetRequest._();
  @$core.pragma('dart2js:noInline')
  static EndpointRegistryGetRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EndpointRegistryGetRequest>(
          EndpointRegistryGetRequest.$_createMessage);
  static EndpointRegistryGetRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);
}

class EndpointRegistryGetResult extends $pb.GeneratedMessage {
  factory EndpointRegistryGetResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    $1.EndpointRegistryV1? registry,
    $0.ApiError? error,
  }) {
    final result = EndpointRegistryGetResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (registry != null) result.registry = registry;
    if (error != null) result.error = error;
    return result;
  }

  EndpointRegistryGetResult._();

  factory EndpointRegistryGetResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointRegistryGetResult()..mergeFromBuffer(data, registry);
  factory EndpointRegistryGetResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointRegistryGetResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EndpointRegistryGetResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EndpointRegistryGetResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<$1.EndpointRegistryV1>(3, _omitFieldNames ? '' : 'registry',
        subBuilder: $1.EndpointRegistryV1.$_createMessage)
    ..aOM<$0.ApiError>(4, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointRegistryGetResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointRegistryGetResult copyWith(
          void Function(EndpointRegistryGetResult) updates) =>
      super.copyWith((message) => updates(message as EndpointRegistryGetResult))
          as EndpointRegistryGetResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EndpointRegistryGetResult() / EndpointRegistryGetResult.new instead')
  static EndpointRegistryGetResult create() => EndpointRegistryGetResult._();
  static $pb.GeneratedMessage $_createMessage() =>
      EndpointRegistryGetResult._();
  @$core.override
  EndpointRegistryGetResult createEmptyInstance() =>
      EndpointRegistryGetResult._();
  @$core.pragma('dart2js:noInline')
  static EndpointRegistryGetResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EndpointRegistryGetResult>(
          EndpointRegistryGetResult.$_createMessage);
  static EndpointRegistryGetResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $1.EndpointRegistryV1 get registry => $_getN(2);
  @$pb.TagNumber(3)
  set registry($1.EndpointRegistryV1 value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasRegistry() => $_has(2);
  @$pb.TagNumber(3)
  void clearRegistry() => $_clearField(3);
  @$pb.TagNumber(3)
  $1.EndpointRegistryV1 ensureRegistry() => $_ensure(2);

  @$pb.TagNumber(4)
  $0.ApiError get error => $_getN(3);
  @$pb.TagNumber(4)
  set error($0.ApiError value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasError() => $_has(3);
  @$pb.TagNumber(4)
  void clearError() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.ApiError ensureError() => $_ensure(3);
}

class EndpointUpsertRequest extends $pb.GeneratedMessage {
  factory EndpointUpsertRequest({
    $core.String? requestId,
    $1.EndpointConfigV1? endpoint,
    $core.bool? makeDefault,
  }) {
    final result = EndpointUpsertRequest._();
    if (requestId != null) result.requestId = requestId;
    if (endpoint != null) result.endpoint = endpoint;
    if (makeDefault != null) result.makeDefault = makeDefault;
    return result;
  }

  EndpointUpsertRequest._();

  factory EndpointUpsertRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointUpsertRequest()..mergeFromBuffer(data, registry);
  factory EndpointUpsertRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointUpsertRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EndpointUpsertRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EndpointUpsertRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOM<$1.EndpointConfigV1>(2, _omitFieldNames ? '' : 'endpoint',
        subBuilder: $1.EndpointConfigV1.$_createMessage)
    ..aOB(3, _omitFieldNames ? '' : 'makeDefault')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointUpsertRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointUpsertRequest copyWith(
          void Function(EndpointUpsertRequest) updates) =>
      super.copyWith((message) => updates(message as EndpointUpsertRequest))
          as EndpointUpsertRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EndpointUpsertRequest() / EndpointUpsertRequest.new instead')
  static EndpointUpsertRequest create() => EndpointUpsertRequest._();
  static $pb.GeneratedMessage $_createMessage() => EndpointUpsertRequest._();
  @$core.override
  EndpointUpsertRequest createEmptyInstance() => EndpointUpsertRequest._();
  @$core.pragma('dart2js:noInline')
  static EndpointUpsertRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EndpointUpsertRequest>(
          EndpointUpsertRequest.$_createMessage);
  static EndpointUpsertRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $1.EndpointConfigV1 get endpoint => $_getN(1);
  @$pb.TagNumber(2)
  set endpoint($1.EndpointConfigV1 value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasEndpoint() => $_has(1);
  @$pb.TagNumber(2)
  void clearEndpoint() => $_clearField(2);
  @$pb.TagNumber(2)
  $1.EndpointConfigV1 ensureEndpoint() => $_ensure(1);

  @$pb.TagNumber(3)
  $core.bool get makeDefault => $_getBF(2);
  @$pb.TagNumber(3)
  set makeDefault($core.bool value) => $_setBool(2, value);
  @$pb.TagNumber(3)
  $core.bool hasMakeDefault() => $_has(2);
  @$pb.TagNumber(3)
  void clearMakeDefault() => $_clearField(3);
}

class EndpointUpsertResult extends $pb.GeneratedMessage {
  factory EndpointUpsertResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    $1.EndpointConfigV1? endpoint,
    $1.EndpointRegistryV1? registry,
    $0.ApiError? error,
  }) {
    final result = EndpointUpsertResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (endpoint != null) result.endpoint = endpoint;
    if (registry != null) result.registry = registry;
    if (error != null) result.error = error;
    return result;
  }

  EndpointUpsertResult._();

  factory EndpointUpsertResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointUpsertResult()..mergeFromBuffer(data, registry);
  factory EndpointUpsertResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointUpsertResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EndpointUpsertResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EndpointUpsertResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<$1.EndpointConfigV1>(3, _omitFieldNames ? '' : 'endpoint',
        subBuilder: $1.EndpointConfigV1.$_createMessage)
    ..aOM<$1.EndpointRegistryV1>(4, _omitFieldNames ? '' : 'registry',
        subBuilder: $1.EndpointRegistryV1.$_createMessage)
    ..aOM<$0.ApiError>(5, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointUpsertResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointUpsertResult copyWith(void Function(EndpointUpsertResult) updates) =>
      super.copyWith((message) => updates(message as EndpointUpsertResult))
          as EndpointUpsertResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EndpointUpsertResult() / EndpointUpsertResult.new instead')
  static EndpointUpsertResult create() => EndpointUpsertResult._();
  static $pb.GeneratedMessage $_createMessage() => EndpointUpsertResult._();
  @$core.override
  EndpointUpsertResult createEmptyInstance() => EndpointUpsertResult._();
  @$core.pragma('dart2js:noInline')
  static EndpointUpsertResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EndpointUpsertResult>(
          EndpointUpsertResult.$_createMessage);
  static EndpointUpsertResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $1.EndpointConfigV1 get endpoint => $_getN(2);
  @$pb.TagNumber(3)
  set endpoint($1.EndpointConfigV1 value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasEndpoint() => $_has(2);
  @$pb.TagNumber(3)
  void clearEndpoint() => $_clearField(3);
  @$pb.TagNumber(3)
  $1.EndpointConfigV1 ensureEndpoint() => $_ensure(2);

  @$pb.TagNumber(4)
  $1.EndpointRegistryV1 get registry => $_getN(3);
  @$pb.TagNumber(4)
  set registry($1.EndpointRegistryV1 value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasRegistry() => $_has(3);
  @$pb.TagNumber(4)
  void clearRegistry() => $_clearField(4);
  @$pb.TagNumber(4)
  $1.EndpointRegistryV1 ensureRegistry() => $_ensure(3);

  @$pb.TagNumber(5)
  $0.ApiError get error => $_getN(4);
  @$pb.TagNumber(5)
  set error($0.ApiError value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasError() => $_has(4);
  @$pb.TagNumber(5)
  void clearError() => $_clearField(5);
  @$pb.TagNumber(5)
  $0.ApiError ensureError() => $_ensure(4);
}

class EndpointDeleteRequest extends $pb.GeneratedMessage {
  factory EndpointDeleteRequest({
    $core.String? requestId,
    $core.String? endpointId,
  }) {
    final result = EndpointDeleteRequest._();
    if (requestId != null) result.requestId = requestId;
    if (endpointId != null) result.endpointId = endpointId;
    return result;
  }

  EndpointDeleteRequest._();

  factory EndpointDeleteRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointDeleteRequest()..mergeFromBuffer(data, registry);
  factory EndpointDeleteRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointDeleteRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EndpointDeleteRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EndpointDeleteRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOS(2, _omitFieldNames ? '' : 'endpointId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointDeleteRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointDeleteRequest copyWith(
          void Function(EndpointDeleteRequest) updates) =>
      super.copyWith((message) => updates(message as EndpointDeleteRequest))
          as EndpointDeleteRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EndpointDeleteRequest() / EndpointDeleteRequest.new instead')
  static EndpointDeleteRequest create() => EndpointDeleteRequest._();
  static $pb.GeneratedMessage $_createMessage() => EndpointDeleteRequest._();
  @$core.override
  EndpointDeleteRequest createEmptyInstance() => EndpointDeleteRequest._();
  @$core.pragma('dart2js:noInline')
  static EndpointDeleteRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EndpointDeleteRequest>(
          EndpointDeleteRequest.$_createMessage);
  static EndpointDeleteRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get endpointId => $_getSZ(1);
  @$pb.TagNumber(2)
  set endpointId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasEndpointId() => $_has(1);
  @$pb.TagNumber(2)
  void clearEndpointId() => $_clearField(2);
}

class EndpointDeleteResult extends $pb.GeneratedMessage {
  factory EndpointDeleteResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    $core.String? endpointId,
    $1.EndpointRegistryV1? registry,
    $0.ApiError? error,
  }) {
    final result = EndpointDeleteResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (endpointId != null) result.endpointId = endpointId;
    if (registry != null) result.registry = registry;
    if (error != null) result.error = error;
    return result;
  }

  EndpointDeleteResult._();

  factory EndpointDeleteResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointDeleteResult()..mergeFromBuffer(data, registry);
  factory EndpointDeleteResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointDeleteResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EndpointDeleteResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EndpointDeleteResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(3, _omitFieldNames ? '' : 'endpointId')
    ..aOM<$1.EndpointRegistryV1>(4, _omitFieldNames ? '' : 'registry',
        subBuilder: $1.EndpointRegistryV1.$_createMessage)
    ..aOM<$0.ApiError>(5, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointDeleteResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointDeleteResult copyWith(void Function(EndpointDeleteResult) updates) =>
      super.copyWith((message) => updates(message as EndpointDeleteResult))
          as EndpointDeleteResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EndpointDeleteResult() / EndpointDeleteResult.new instead')
  static EndpointDeleteResult create() => EndpointDeleteResult._();
  static $pb.GeneratedMessage $_createMessage() => EndpointDeleteResult._();
  @$core.override
  EndpointDeleteResult createEmptyInstance() => EndpointDeleteResult._();
  @$core.pragma('dart2js:noInline')
  static EndpointDeleteResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EndpointDeleteResult>(
          EndpointDeleteResult.$_createMessage);
  static EndpointDeleteResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get endpointId => $_getSZ(2);
  @$pb.TagNumber(3)
  set endpointId($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasEndpointId() => $_has(2);
  @$pb.TagNumber(3)
  void clearEndpointId() => $_clearField(3);

  @$pb.TagNumber(4)
  $1.EndpointRegistryV1 get registry => $_getN(3);
  @$pb.TagNumber(4)
  set registry($1.EndpointRegistryV1 value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasRegistry() => $_has(3);
  @$pb.TagNumber(4)
  void clearRegistry() => $_clearField(4);
  @$pb.TagNumber(4)
  $1.EndpointRegistryV1 ensureRegistry() => $_ensure(3);

  @$pb.TagNumber(5)
  $0.ApiError get error => $_getN(4);
  @$pb.TagNumber(5)
  set error($0.ApiError value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasError() => $_has(4);
  @$pb.TagNumber(5)
  void clearError() => $_clearField(5);
  @$pb.TagNumber(5)
  $0.ApiError ensureError() => $_ensure(4);
}

/// SSHCredentialProvisionRequest 让 Go Client Engine 为已存在的 SSH Route 准备目标平台 signer。
/// endpoint_id/route_id 只定位 Go registry 中的 Route；平台不会收到或解析 Endpoint 配置。
class SSHCredentialProvisionRequest extends $pb.GeneratedMessage {
  factory SSHCredentialProvisionRequest({
    $core.String? requestId,
    $core.String? endpointId,
    $core.String? routeId,
  }) {
    final result = SSHCredentialProvisionRequest._();
    if (requestId != null) result.requestId = requestId;
    if (endpointId != null) result.endpointId = endpointId;
    if (routeId != null) result.routeId = routeId;
    return result;
  }

  SSHCredentialProvisionRequest._();

  factory SSHCredentialProvisionRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SSHCredentialProvisionRequest()..mergeFromBuffer(data, registry);
  factory SSHCredentialProvisionRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SSHCredentialProvisionRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SSHCredentialProvisionRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: SSHCredentialProvisionRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOS(2, _omitFieldNames ? '' : 'endpointId')
    ..aOS(3, _omitFieldNames ? '' : 'routeId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SSHCredentialProvisionRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SSHCredentialProvisionRequest copyWith(
          void Function(SSHCredentialProvisionRequest) updates) =>
      super.copyWith(
              (message) => updates(message as SSHCredentialProvisionRequest))
          as SSHCredentialProvisionRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SSHCredentialProvisionRequest() / SSHCredentialProvisionRequest.new instead')
  static SSHCredentialProvisionRequest create() =>
      SSHCredentialProvisionRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      SSHCredentialProvisionRequest._();
  @$core.override
  SSHCredentialProvisionRequest createEmptyInstance() =>
      SSHCredentialProvisionRequest._();
  @$core.pragma('dart2js:noInline')
  static SSHCredentialProvisionRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SSHCredentialProvisionRequest>(
          SSHCredentialProvisionRequest.$_createMessage);
  static SSHCredentialProvisionRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get endpointId => $_getSZ(1);
  @$pb.TagNumber(2)
  set endpointId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasEndpointId() => $_has(1);
  @$pb.TagNumber(2)
  void clearEndpointId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get routeId => $_getSZ(2);
  @$pb.TagNumber(3)
  set routeId($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasRouteId() => $_has(2);
  @$pb.TagNumber(3)
  void clearRouteId() => $_clearField(3);
}

/// SSHCredentialProvisionResult 返回更新后的 Go registry projection 和可安装到 SSH server 的公钥。
/// private key 始终留在平台 secure signer 中，不进入 Proto payload。
class SSHCredentialProvisionResult extends $pb.GeneratedMessage {
  factory SSHCredentialProvisionResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    $1.EndpointConfigV1? endpoint,
    $1.EndpointRegistryV1? registry,
    $core.String? credentialRef,
    $core.String? authorizedKey,
    $core.String? keyFingerprint,
    $0.ApiError? error,
  }) {
    final result = SSHCredentialProvisionResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (endpoint != null) result.endpoint = endpoint;
    if (registry != null) result.registry = registry;
    if (credentialRef != null) result.credentialRef = credentialRef;
    if (authorizedKey != null) result.authorizedKey = authorizedKey;
    if (keyFingerprint != null) result.keyFingerprint = keyFingerprint;
    if (error != null) result.error = error;
    return result;
  }

  SSHCredentialProvisionResult._();

  factory SSHCredentialProvisionResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SSHCredentialProvisionResult()..mergeFromBuffer(data, registry);
  factory SSHCredentialProvisionResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SSHCredentialProvisionResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SSHCredentialProvisionResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: SSHCredentialProvisionResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<$1.EndpointConfigV1>(3, _omitFieldNames ? '' : 'endpoint',
        subBuilder: $1.EndpointConfigV1.$_createMessage)
    ..aOM<$1.EndpointRegistryV1>(4, _omitFieldNames ? '' : 'registry',
        subBuilder: $1.EndpointRegistryV1.$_createMessage)
    ..aOS(5, _omitFieldNames ? '' : 'credentialRef')
    ..aOS(6, _omitFieldNames ? '' : 'authorizedKey')
    ..aOS(7, _omitFieldNames ? '' : 'keyFingerprint')
    ..aOM<$0.ApiError>(8, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SSHCredentialProvisionResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SSHCredentialProvisionResult copyWith(
          void Function(SSHCredentialProvisionResult) updates) =>
      super.copyWith(
              (message) => updates(message as SSHCredentialProvisionResult))
          as SSHCredentialProvisionResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SSHCredentialProvisionResult() / SSHCredentialProvisionResult.new instead')
  static SSHCredentialProvisionResult create() =>
      SSHCredentialProvisionResult._();
  static $pb.GeneratedMessage $_createMessage() =>
      SSHCredentialProvisionResult._();
  @$core.override
  SSHCredentialProvisionResult createEmptyInstance() =>
      SSHCredentialProvisionResult._();
  @$core.pragma('dart2js:noInline')
  static SSHCredentialProvisionResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SSHCredentialProvisionResult>(
          SSHCredentialProvisionResult.$_createMessage);
  static SSHCredentialProvisionResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $1.EndpointConfigV1 get endpoint => $_getN(2);
  @$pb.TagNumber(3)
  set endpoint($1.EndpointConfigV1 value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasEndpoint() => $_has(2);
  @$pb.TagNumber(3)
  void clearEndpoint() => $_clearField(3);
  @$pb.TagNumber(3)
  $1.EndpointConfigV1 ensureEndpoint() => $_ensure(2);

  @$pb.TagNumber(4)
  $1.EndpointRegistryV1 get registry => $_getN(3);
  @$pb.TagNumber(4)
  set registry($1.EndpointRegistryV1 value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasRegistry() => $_has(3);
  @$pb.TagNumber(4)
  void clearRegistry() => $_clearField(4);
  @$pb.TagNumber(4)
  $1.EndpointRegistryV1 ensureRegistry() => $_ensure(3);

  @$pb.TagNumber(5)
  $core.String get credentialRef => $_getSZ(4);
  @$pb.TagNumber(5)
  set credentialRef($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasCredentialRef() => $_has(4);
  @$pb.TagNumber(5)
  void clearCredentialRef() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get authorizedKey => $_getSZ(5);
  @$pb.TagNumber(6)
  set authorizedKey($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasAuthorizedKey() => $_has(5);
  @$pb.TagNumber(6)
  void clearAuthorizedKey() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get keyFingerprint => $_getSZ(6);
  @$pb.TagNumber(7)
  set keyFingerprint($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasKeyFingerprint() => $_has(6);
  @$pb.TagNumber(7)
  void clearKeyFingerprint() => $_clearField(7);

  @$pb.TagNumber(8)
  $0.ApiError get error => $_getN(7);
  @$pb.TagNumber(8)
  set error($0.ApiError value) => $_setField(8, value);
  @$pb.TagNumber(8)
  $core.bool hasError() => $_has(7);
  @$pb.TagNumber(8)
  void clearError() => $_clearField(8);
  @$pb.TagNumber(8)
  $0.ApiError ensureError() => $_ensure(7);
}

/// One listener per session. Stop carries its port to fence stale UI cleanup.
class BrowserProxyListenRequest extends $pb.GeneratedMessage {
  factory BrowserProxyListenRequest({
    $core.String? requestId,
    $fixnum.Int64? sessionHandle,
    $core.bool? stop,
    $core.int? port,
  }) {
    final result = BrowserProxyListenRequest._();
    if (requestId != null) result.requestId = requestId;
    if (sessionHandle != null) result.sessionHandle = sessionHandle;
    if (stop != null) result.stop = stop;
    if (port != null) result.port = port;
    return result;
  }

  BrowserProxyListenRequest._();

  factory BrowserProxyListenRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BrowserProxyListenRequest()..mergeFromBuffer(data, registry);
  factory BrowserProxyListenRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BrowserProxyListenRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BrowserProxyListenRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: BrowserProxyListenRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'sessionHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(3, _omitFieldNames ? '' : 'stop')
    ..aI(4, _omitFieldNames ? '' : 'port', fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BrowserProxyListenRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BrowserProxyListenRequest copyWith(
          void Function(BrowserProxyListenRequest) updates) =>
      super.copyWith((message) => updates(message as BrowserProxyListenRequest))
          as BrowserProxyListenRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use BrowserProxyListenRequest() / BrowserProxyListenRequest.new instead')
  static BrowserProxyListenRequest create() => BrowserProxyListenRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      BrowserProxyListenRequest._();
  @$core.override
  BrowserProxyListenRequest createEmptyInstance() =>
      BrowserProxyListenRequest._();
  @$core.pragma('dart2js:noInline')
  static BrowserProxyListenRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BrowserProxyListenRequest>(
          BrowserProxyListenRequest.$_createMessage);
  static BrowserProxyListenRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get sessionHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set sessionHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSessionHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearSessionHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get stop => $_getBF(2);
  @$pb.TagNumber(3)
  set stop($core.bool value) => $_setBool(2, value);
  @$pb.TagNumber(3)
  $core.bool hasStop() => $_has(2);
  @$pb.TagNumber(3)
  void clearStop() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get port => $_getIZ(3);
  @$pb.TagNumber(4)
  set port($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasPort() => $_has(3);
  @$pb.TagNumber(4)
  void clearPort() => $_clearField(4);
}

class BrowserProxyListenResult extends $pb.GeneratedMessage {
  factory BrowserProxyListenResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    $fixnum.Int64? sessionHandle,
    $core.int? port,
    $0.ApiError? error,
  }) {
    final result = BrowserProxyListenResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (sessionHandle != null) result.sessionHandle = sessionHandle;
    if (port != null) result.port = port;
    if (error != null) result.error = error;
    return result;
  }

  BrowserProxyListenResult._();

  factory BrowserProxyListenResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BrowserProxyListenResult()..mergeFromBuffer(data, registry);
  factory BrowserProxyListenResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BrowserProxyListenResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BrowserProxyListenResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: BrowserProxyListenResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'sessionHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aI(4, _omitFieldNames ? '' : 'port', fieldType: $pb.PbFieldType.OU3)
    ..aOM<$0.ApiError>(5, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BrowserProxyListenResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BrowserProxyListenResult copyWith(
          void Function(BrowserProxyListenResult) updates) =>
      super.copyWith((message) => updates(message as BrowserProxyListenResult))
          as BrowserProxyListenResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use BrowserProxyListenResult() / BrowserProxyListenResult.new instead')
  static BrowserProxyListenResult create() => BrowserProxyListenResult._();
  static $pb.GeneratedMessage $_createMessage() => BrowserProxyListenResult._();
  @$core.override
  BrowserProxyListenResult createEmptyInstance() =>
      BrowserProxyListenResult._();
  @$core.pragma('dart2js:noInline')
  static BrowserProxyListenResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BrowserProxyListenResult>(
          BrowserProxyListenResult.$_createMessage);
  static BrowserProxyListenResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get sessionHandle => $_getI64(2);
  @$pb.TagNumber(3)
  set sessionHandle($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasSessionHandle() => $_has(2);
  @$pb.TagNumber(3)
  void clearSessionHandle() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get port => $_getIZ(3);
  @$pb.TagNumber(4)
  set port($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasPort() => $_has(3);
  @$pb.TagNumber(4)
  void clearPort() => $_clearField(4);

  @$pb.TagNumber(5)
  $0.ApiError get error => $_getN(4);
  @$pb.TagNumber(5)
  set error($0.ApiError value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasError() => $_has(4);
  @$pb.TagNumber(5)
  void clearError() => $_clearField(5);
  @$pb.TagNumber(5)
  $0.ApiError ensureError() => $_ensure(4);
}

class CloudAccountStatusGetRequest extends $pb.GeneratedMessage {
  factory CloudAccountStatusGetRequest({
    $core.String? requestId,
  }) {
    final result = CloudAccountStatusGetRequest._();
    if (requestId != null) result.requestId = requestId;
    return result;
  }

  CloudAccountStatusGetRequest._();

  factory CloudAccountStatusGetRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountStatusGetRequest()..mergeFromBuffer(data, registry);
  factory CloudAccountStatusGetRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountStatusGetRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloudAccountStatusGetRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CloudAccountStatusGetRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountStatusGetRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountStatusGetRequest copyWith(
          void Function(CloudAccountStatusGetRequest) updates) =>
      super.copyWith(
              (message) => updates(message as CloudAccountStatusGetRequest))
          as CloudAccountStatusGetRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CloudAccountStatusGetRequest() / CloudAccountStatusGetRequest.new instead')
  static CloudAccountStatusGetRequest create() =>
      CloudAccountStatusGetRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      CloudAccountStatusGetRequest._();
  @$core.override
  CloudAccountStatusGetRequest createEmptyInstance() =>
      CloudAccountStatusGetRequest._();
  @$core.pragma('dart2js:noInline')
  static CloudAccountStatusGetRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloudAccountStatusGetRequest>(
          CloudAccountStatusGetRequest.$_createMessage);
  static CloudAccountStatusGetRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);
}

class CloudAccountStatusResult extends $pb.GeneratedMessage {
  factory CloudAccountStatusResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    $core.bool? signedIn,
    $core.String? accountId,
    $core.String? email,
    $core.String? displayName,
    $core.String? controllerOrigin,
    $core.int? syncedDeviceCount,
    $core.int? offlineDeviceCount,
    $0.ApiError? error,
  }) {
    final result = CloudAccountStatusResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (signedIn != null) result.signedIn = signedIn;
    if (accountId != null) result.accountId = accountId;
    if (email != null) result.email = email;
    if (displayName != null) result.displayName = displayName;
    if (controllerOrigin != null) result.controllerOrigin = controllerOrigin;
    if (syncedDeviceCount != null) result.syncedDeviceCount = syncedDeviceCount;
    if (offlineDeviceCount != null)
      result.offlineDeviceCount = offlineDeviceCount;
    if (error != null) result.error = error;
    return result;
  }

  CloudAccountStatusResult._();

  factory CloudAccountStatusResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountStatusResult()..mergeFromBuffer(data, registry);
  factory CloudAccountStatusResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountStatusResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloudAccountStatusResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CloudAccountStatusResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(3, _omitFieldNames ? '' : 'signedIn')
    ..aOS(4, _omitFieldNames ? '' : 'accountId')
    ..aOS(5, _omitFieldNames ? '' : 'email')
    ..aOS(6, _omitFieldNames ? '' : 'displayName')
    ..aOS(7, _omitFieldNames ? '' : 'controllerOrigin')
    ..aI(8, _omitFieldNames ? '' : 'syncedDeviceCount',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(9, _omitFieldNames ? '' : 'offlineDeviceCount',
        fieldType: $pb.PbFieldType.OU3)
    ..aOM<$0.ApiError>(10, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountStatusResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountStatusResult copyWith(
          void Function(CloudAccountStatusResult) updates) =>
      super.copyWith((message) => updates(message as CloudAccountStatusResult))
          as CloudAccountStatusResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CloudAccountStatusResult() / CloudAccountStatusResult.new instead')
  static CloudAccountStatusResult create() => CloudAccountStatusResult._();
  static $pb.GeneratedMessage $_createMessage() => CloudAccountStatusResult._();
  @$core.override
  CloudAccountStatusResult createEmptyInstance() =>
      CloudAccountStatusResult._();
  @$core.pragma('dart2js:noInline')
  static CloudAccountStatusResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloudAccountStatusResult>(
          CloudAccountStatusResult.$_createMessage);
  static CloudAccountStatusResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get signedIn => $_getBF(2);
  @$pb.TagNumber(3)
  set signedIn($core.bool value) => $_setBool(2, value);
  @$pb.TagNumber(3)
  $core.bool hasSignedIn() => $_has(2);
  @$pb.TagNumber(3)
  void clearSignedIn() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get accountId => $_getSZ(3);
  @$pb.TagNumber(4)
  set accountId($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasAccountId() => $_has(3);
  @$pb.TagNumber(4)
  void clearAccountId() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get email => $_getSZ(4);
  @$pb.TagNumber(5)
  set email($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasEmail() => $_has(4);
  @$pb.TagNumber(5)
  void clearEmail() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get displayName => $_getSZ(5);
  @$pb.TagNumber(6)
  set displayName($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasDisplayName() => $_has(5);
  @$pb.TagNumber(6)
  void clearDisplayName() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get controllerOrigin => $_getSZ(6);
  @$pb.TagNumber(7)
  set controllerOrigin($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasControllerOrigin() => $_has(6);
  @$pb.TagNumber(7)
  void clearControllerOrigin() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.int get syncedDeviceCount => $_getIZ(7);
  @$pb.TagNumber(8)
  set syncedDeviceCount($core.int value) => $_setUnsignedInt32(7, value);
  @$pb.TagNumber(8)
  $core.bool hasSyncedDeviceCount() => $_has(7);
  @$pb.TagNumber(8)
  void clearSyncedDeviceCount() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.int get offlineDeviceCount => $_getIZ(8);
  @$pb.TagNumber(9)
  set offlineDeviceCount($core.int value) => $_setUnsignedInt32(8, value);
  @$pb.TagNumber(9)
  $core.bool hasOfflineDeviceCount() => $_has(8);
  @$pb.TagNumber(9)
  void clearOfflineDeviceCount() => $_clearField(9);

  @$pb.TagNumber(10)
  $0.ApiError get error => $_getN(9);
  @$pb.TagNumber(10)
  set error($0.ApiError value) => $_setField(10, value);
  @$pb.TagNumber(10)
  $core.bool hasError() => $_has(9);
  @$pb.TagNumber(10)
  void clearError() => $_clearField(10);
  @$pb.TagNumber(10)
  $0.ApiError ensureError() => $_ensure(9);
}

class CloudAccountLoginStartRequest extends $pb.GeneratedMessage {
  factory CloudAccountLoginStartRequest({
    $core.String? requestId,
    $core.String? deviceName,
    $core.String? controllerOrigin,
  }) {
    final result = CloudAccountLoginStartRequest._();
    if (requestId != null) result.requestId = requestId;
    if (deviceName != null) result.deviceName = deviceName;
    if (controllerOrigin != null) result.controllerOrigin = controllerOrigin;
    return result;
  }

  CloudAccountLoginStartRequest._();

  factory CloudAccountLoginStartRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountLoginStartRequest()..mergeFromBuffer(data, registry);
  factory CloudAccountLoginStartRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountLoginStartRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloudAccountLoginStartRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CloudAccountLoginStartRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOS(2, _omitFieldNames ? '' : 'deviceName')
    ..aOS(3, _omitFieldNames ? '' : 'controllerOrigin')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountLoginStartRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountLoginStartRequest copyWith(
          void Function(CloudAccountLoginStartRequest) updates) =>
      super.copyWith(
              (message) => updates(message as CloudAccountLoginStartRequest))
          as CloudAccountLoginStartRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CloudAccountLoginStartRequest() / CloudAccountLoginStartRequest.new instead')
  static CloudAccountLoginStartRequest create() =>
      CloudAccountLoginStartRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      CloudAccountLoginStartRequest._();
  @$core.override
  CloudAccountLoginStartRequest createEmptyInstance() =>
      CloudAccountLoginStartRequest._();
  @$core.pragma('dart2js:noInline')
  static CloudAccountLoginStartRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloudAccountLoginStartRequest>(
          CloudAccountLoginStartRequest.$_createMessage);
  static CloudAccountLoginStartRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get deviceName => $_getSZ(1);
  @$pb.TagNumber(2)
  set deviceName($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDeviceName() => $_has(1);
  @$pb.TagNumber(2)
  void clearDeviceName() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get controllerOrigin => $_getSZ(2);
  @$pb.TagNumber(3)
  set controllerOrigin($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasControllerOrigin() => $_has(2);
  @$pb.TagNumber(3)
  void clearControllerOrigin() => $_clearField(3);
}

class CloudAccountLoginStartResult extends $pb.GeneratedMessage {
  factory CloudAccountLoginStartResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    $core.String? deviceCode,
    $core.String? userCode,
    $core.String? verificationUri,
    $fixnum.Int64? expiresAtUnixMs,
    $core.int? intervalSeconds,
    $core.String? controllerOrigin,
    $0.ApiError? error,
  }) {
    final result = CloudAccountLoginStartResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (deviceCode != null) result.deviceCode = deviceCode;
    if (userCode != null) result.userCode = userCode;
    if (verificationUri != null) result.verificationUri = verificationUri;
    if (expiresAtUnixMs != null) result.expiresAtUnixMs = expiresAtUnixMs;
    if (intervalSeconds != null) result.intervalSeconds = intervalSeconds;
    if (controllerOrigin != null) result.controllerOrigin = controllerOrigin;
    if (error != null) result.error = error;
    return result;
  }

  CloudAccountLoginStartResult._();

  factory CloudAccountLoginStartResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountLoginStartResult()..mergeFromBuffer(data, registry);
  factory CloudAccountLoginStartResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountLoginStartResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloudAccountLoginStartResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CloudAccountLoginStartResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(3, _omitFieldNames ? '' : 'deviceCode')
    ..aOS(4, _omitFieldNames ? '' : 'userCode')
    ..aOS(5, _omitFieldNames ? '' : 'verificationUri')
    ..aInt64(6, _omitFieldNames ? '' : 'expiresAtUnixMs')
    ..aI(7, _omitFieldNames ? '' : 'intervalSeconds',
        fieldType: $pb.PbFieldType.OU3)
    ..aOS(8, _omitFieldNames ? '' : 'controllerOrigin')
    ..aOM<$0.ApiError>(9, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountLoginStartResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountLoginStartResult copyWith(
          void Function(CloudAccountLoginStartResult) updates) =>
      super.copyWith(
              (message) => updates(message as CloudAccountLoginStartResult))
          as CloudAccountLoginStartResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CloudAccountLoginStartResult() / CloudAccountLoginStartResult.new instead')
  static CloudAccountLoginStartResult create() =>
      CloudAccountLoginStartResult._();
  static $pb.GeneratedMessage $_createMessage() =>
      CloudAccountLoginStartResult._();
  @$core.override
  CloudAccountLoginStartResult createEmptyInstance() =>
      CloudAccountLoginStartResult._();
  @$core.pragma('dart2js:noInline')
  static CloudAccountLoginStartResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloudAccountLoginStartResult>(
          CloudAccountLoginStartResult.$_createMessage);
  static CloudAccountLoginStartResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get deviceCode => $_getSZ(2);
  @$pb.TagNumber(3)
  set deviceCode($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasDeviceCode() => $_has(2);
  @$pb.TagNumber(3)
  void clearDeviceCode() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get userCode => $_getSZ(3);
  @$pb.TagNumber(4)
  set userCode($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasUserCode() => $_has(3);
  @$pb.TagNumber(4)
  void clearUserCode() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get verificationUri => $_getSZ(4);
  @$pb.TagNumber(5)
  set verificationUri($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasVerificationUri() => $_has(4);
  @$pb.TagNumber(5)
  void clearVerificationUri() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get expiresAtUnixMs => $_getI64(5);
  @$pb.TagNumber(6)
  set expiresAtUnixMs($fixnum.Int64 value) => $_setInt64(5, value);
  @$pb.TagNumber(6)
  $core.bool hasExpiresAtUnixMs() => $_has(5);
  @$pb.TagNumber(6)
  void clearExpiresAtUnixMs() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.int get intervalSeconds => $_getIZ(6);
  @$pb.TagNumber(7)
  set intervalSeconds($core.int value) => $_setUnsignedInt32(6, value);
  @$pb.TagNumber(7)
  $core.bool hasIntervalSeconds() => $_has(6);
  @$pb.TagNumber(7)
  void clearIntervalSeconds() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get controllerOrigin => $_getSZ(7);
  @$pb.TagNumber(8)
  set controllerOrigin($core.String value) => $_setString(7, value);
  @$pb.TagNumber(8)
  $core.bool hasControllerOrigin() => $_has(7);
  @$pb.TagNumber(8)
  void clearControllerOrigin() => $_clearField(8);

  @$pb.TagNumber(9)
  $0.ApiError get error => $_getN(8);
  @$pb.TagNumber(9)
  set error($0.ApiError value) => $_setField(9, value);
  @$pb.TagNumber(9)
  $core.bool hasError() => $_has(8);
  @$pb.TagNumber(9)
  void clearError() => $_clearField(9);
  @$pb.TagNumber(9)
  $0.ApiError ensureError() => $_ensure(8);
}

class CloudAccountLoginPollRequest extends $pb.GeneratedMessage {
  factory CloudAccountLoginPollRequest({
    $core.String? requestId,
    $core.String? deviceCode,
    $core.String? controllerOrigin,
  }) {
    final result = CloudAccountLoginPollRequest._();
    if (requestId != null) result.requestId = requestId;
    if (deviceCode != null) result.deviceCode = deviceCode;
    if (controllerOrigin != null) result.controllerOrigin = controllerOrigin;
    return result;
  }

  CloudAccountLoginPollRequest._();

  factory CloudAccountLoginPollRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountLoginPollRequest()..mergeFromBuffer(data, registry);
  factory CloudAccountLoginPollRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountLoginPollRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloudAccountLoginPollRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CloudAccountLoginPollRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOS(2, _omitFieldNames ? '' : 'deviceCode')
    ..aOS(3, _omitFieldNames ? '' : 'controllerOrigin')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountLoginPollRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountLoginPollRequest copyWith(
          void Function(CloudAccountLoginPollRequest) updates) =>
      super.copyWith(
              (message) => updates(message as CloudAccountLoginPollRequest))
          as CloudAccountLoginPollRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CloudAccountLoginPollRequest() / CloudAccountLoginPollRequest.new instead')
  static CloudAccountLoginPollRequest create() =>
      CloudAccountLoginPollRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      CloudAccountLoginPollRequest._();
  @$core.override
  CloudAccountLoginPollRequest createEmptyInstance() =>
      CloudAccountLoginPollRequest._();
  @$core.pragma('dart2js:noInline')
  static CloudAccountLoginPollRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloudAccountLoginPollRequest>(
          CloudAccountLoginPollRequest.$_createMessage);
  static CloudAccountLoginPollRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get deviceCode => $_getSZ(1);
  @$pb.TagNumber(2)
  set deviceCode($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDeviceCode() => $_has(1);
  @$pb.TagNumber(2)
  void clearDeviceCode() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get controllerOrigin => $_getSZ(2);
  @$pb.TagNumber(3)
  set controllerOrigin($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasControllerOrigin() => $_has(2);
  @$pb.TagNumber(3)
  void clearControllerOrigin() => $_clearField(3);
}

class CloudAccountLoginPollResult extends $pb.GeneratedMessage {
  factory CloudAccountLoginPollResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    $core.String? status,
    $core.int? intervalSeconds,
    CloudAccountStatusResult? account,
    $0.ApiError? error,
  }) {
    final result = CloudAccountLoginPollResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (status != null) result.status = status;
    if (intervalSeconds != null) result.intervalSeconds = intervalSeconds;
    if (account != null) result.account = account;
    if (error != null) result.error = error;
    return result;
  }

  CloudAccountLoginPollResult._();

  factory CloudAccountLoginPollResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountLoginPollResult()..mergeFromBuffer(data, registry);
  factory CloudAccountLoginPollResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountLoginPollResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloudAccountLoginPollResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CloudAccountLoginPollResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(3, _omitFieldNames ? '' : 'status')
    ..aI(4, _omitFieldNames ? '' : 'intervalSeconds',
        fieldType: $pb.PbFieldType.OU3)
    ..aOM<CloudAccountStatusResult>(5, _omitFieldNames ? '' : 'account',
        subBuilder: CloudAccountStatusResult.$_createMessage)
    ..aOM<$0.ApiError>(6, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountLoginPollResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountLoginPollResult copyWith(
          void Function(CloudAccountLoginPollResult) updates) =>
      super.copyWith(
              (message) => updates(message as CloudAccountLoginPollResult))
          as CloudAccountLoginPollResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CloudAccountLoginPollResult() / CloudAccountLoginPollResult.new instead')
  static CloudAccountLoginPollResult create() =>
      CloudAccountLoginPollResult._();
  static $pb.GeneratedMessage $_createMessage() =>
      CloudAccountLoginPollResult._();
  @$core.override
  CloudAccountLoginPollResult createEmptyInstance() =>
      CloudAccountLoginPollResult._();
  @$core.pragma('dart2js:noInline')
  static CloudAccountLoginPollResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloudAccountLoginPollResult>(
          CloudAccountLoginPollResult.$_createMessage);
  static CloudAccountLoginPollResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  /// "pending", "slow_down", "approved", "denied", "expired"
  @$pb.TagNumber(3)
  $core.String get status => $_getSZ(2);
  @$pb.TagNumber(3)
  set status($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasStatus() => $_has(2);
  @$pb.TagNumber(3)
  void clearStatus() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get intervalSeconds => $_getIZ(3);
  @$pb.TagNumber(4)
  set intervalSeconds($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasIntervalSeconds() => $_has(3);
  @$pb.TagNumber(4)
  void clearIntervalSeconds() => $_clearField(4);

  @$pb.TagNumber(5)
  CloudAccountStatusResult get account => $_getN(4);
  @$pb.TagNumber(5)
  set account(CloudAccountStatusResult value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasAccount() => $_has(4);
  @$pb.TagNumber(5)
  void clearAccount() => $_clearField(5);
  @$pb.TagNumber(5)
  CloudAccountStatusResult ensureAccount() => $_ensure(4);

  @$pb.TagNumber(6)
  $0.ApiError get error => $_getN(5);
  @$pb.TagNumber(6)
  set error($0.ApiError value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasError() => $_has(5);
  @$pb.TagNumber(6)
  void clearError() => $_clearField(6);
  @$pb.TagNumber(6)
  $0.ApiError ensureError() => $_ensure(5);
}

class CloudAccountLogoutRequest extends $pb.GeneratedMessage {
  factory CloudAccountLogoutRequest({
    $core.String? requestId,
    $core.bool? allSessions,
  }) {
    final result = CloudAccountLogoutRequest._();
    if (requestId != null) result.requestId = requestId;
    if (allSessions != null) result.allSessions = allSessions;
    return result;
  }

  CloudAccountLogoutRequest._();

  factory CloudAccountLogoutRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountLogoutRequest()..mergeFromBuffer(data, registry);
  factory CloudAccountLogoutRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountLogoutRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloudAccountLogoutRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CloudAccountLogoutRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOB(2, _omitFieldNames ? '' : 'allSessions')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountLogoutRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountLogoutRequest copyWith(
          void Function(CloudAccountLogoutRequest) updates) =>
      super.copyWith((message) => updates(message as CloudAccountLogoutRequest))
          as CloudAccountLogoutRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CloudAccountLogoutRequest() / CloudAccountLogoutRequest.new instead')
  static CloudAccountLogoutRequest create() => CloudAccountLogoutRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      CloudAccountLogoutRequest._();
  @$core.override
  CloudAccountLogoutRequest createEmptyInstance() =>
      CloudAccountLogoutRequest._();
  @$core.pragma('dart2js:noInline')
  static CloudAccountLogoutRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloudAccountLogoutRequest>(
          CloudAccountLogoutRequest.$_createMessage);
  static CloudAccountLogoutRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get allSessions => $_getBF(1);
  @$pb.TagNumber(2)
  set allSessions($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasAllSessions() => $_has(1);
  @$pb.TagNumber(2)
  void clearAllSessions() => $_clearField(2);
}

class CloudAccountLogoutResult extends $pb.GeneratedMessage {
  factory CloudAccountLogoutResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    $core.int? removedRoutes,
    $core.int? removedEndpoints,
    $core.int? removedCredentials,
    $0.ApiError? error,
  }) {
    final result = CloudAccountLogoutResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (removedRoutes != null) result.removedRoutes = removedRoutes;
    if (removedEndpoints != null) result.removedEndpoints = removedEndpoints;
    if (removedCredentials != null)
      result.removedCredentials = removedCredentials;
    if (error != null) result.error = error;
    return result;
  }

  CloudAccountLogoutResult._();

  factory CloudAccountLogoutResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountLogoutResult()..mergeFromBuffer(data, registry);
  factory CloudAccountLogoutResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountLogoutResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloudAccountLogoutResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CloudAccountLogoutResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aI(3, _omitFieldNames ? '' : 'removedRoutes',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(4, _omitFieldNames ? '' : 'removedEndpoints',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(5, _omitFieldNames ? '' : 'removedCredentials',
        fieldType: $pb.PbFieldType.OU3)
    ..aOM<$0.ApiError>(6, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountLogoutResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountLogoutResult copyWith(
          void Function(CloudAccountLogoutResult) updates) =>
      super.copyWith((message) => updates(message as CloudAccountLogoutResult))
          as CloudAccountLogoutResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CloudAccountLogoutResult() / CloudAccountLogoutResult.new instead')
  static CloudAccountLogoutResult create() => CloudAccountLogoutResult._();
  static $pb.GeneratedMessage $_createMessage() => CloudAccountLogoutResult._();
  @$core.override
  CloudAccountLogoutResult createEmptyInstance() =>
      CloudAccountLogoutResult._();
  @$core.pragma('dart2js:noInline')
  static CloudAccountLogoutResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloudAccountLogoutResult>(
          CloudAccountLogoutResult.$_createMessage);
  static CloudAccountLogoutResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get removedRoutes => $_getIZ(2);
  @$pb.TagNumber(3)
  set removedRoutes($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasRemovedRoutes() => $_has(2);
  @$pb.TagNumber(3)
  void clearRemovedRoutes() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get removedEndpoints => $_getIZ(3);
  @$pb.TagNumber(4)
  set removedEndpoints($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasRemovedEndpoints() => $_has(3);
  @$pb.TagNumber(4)
  void clearRemovedEndpoints() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.int get removedCredentials => $_getIZ(4);
  @$pb.TagNumber(5)
  set removedCredentials($core.int value) => $_setUnsignedInt32(4, value);
  @$pb.TagNumber(5)
  $core.bool hasRemovedCredentials() => $_has(4);
  @$pb.TagNumber(5)
  void clearRemovedCredentials() => $_clearField(5);

  @$pb.TagNumber(6)
  $0.ApiError get error => $_getN(5);
  @$pb.TagNumber(6)
  set error($0.ApiError value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasError() => $_has(5);
  @$pb.TagNumber(6)
  void clearError() => $_clearField(6);
  @$pb.TagNumber(6)
  $0.ApiError ensureError() => $_ensure(5);
}

class CloudAccountSyncedDevice extends $pb.GeneratedMessage {
  factory CloudAccountSyncedDevice({
    $core.String? daemonId,
    $core.String? endpointId,
    $core.String? displayName,
    $core.String? status,
    $core.String? errorMessage,
  }) {
    final result = CloudAccountSyncedDevice._();
    if (daemonId != null) result.daemonId = daemonId;
    if (endpointId != null) result.endpointId = endpointId;
    if (displayName != null) result.displayName = displayName;
    if (status != null) result.status = status;
    if (errorMessage != null) result.errorMessage = errorMessage;
    return result;
  }

  CloudAccountSyncedDevice._();

  factory CloudAccountSyncedDevice.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountSyncedDevice()..mergeFromBuffer(data, registry);
  factory CloudAccountSyncedDevice.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountSyncedDevice()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloudAccountSyncedDevice',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CloudAccountSyncedDevice.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'daemonId')
    ..aOS(2, _omitFieldNames ? '' : 'endpointId')
    ..aOS(3, _omitFieldNames ? '' : 'displayName')
    ..aOS(4, _omitFieldNames ? '' : 'status')
    ..aOS(5, _omitFieldNames ? '' : 'errorMessage')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountSyncedDevice clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountSyncedDevice copyWith(
          void Function(CloudAccountSyncedDevice) updates) =>
      super.copyWith((message) => updates(message as CloudAccountSyncedDevice))
          as CloudAccountSyncedDevice;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CloudAccountSyncedDevice() / CloudAccountSyncedDevice.new instead')
  static CloudAccountSyncedDevice create() => CloudAccountSyncedDevice._();
  static $pb.GeneratedMessage $_createMessage() => CloudAccountSyncedDevice._();
  @$core.override
  CloudAccountSyncedDevice createEmptyInstance() =>
      CloudAccountSyncedDevice._();
  @$core.pragma('dart2js:noInline')
  static CloudAccountSyncedDevice getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloudAccountSyncedDevice>(
          CloudAccountSyncedDevice.$_createMessage);
  static CloudAccountSyncedDevice? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get daemonId => $_getSZ(0);
  @$pb.TagNumber(1)
  set daemonId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasDaemonId() => $_has(0);
  @$pb.TagNumber(1)
  void clearDaemonId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get endpointId => $_getSZ(1);
  @$pb.TagNumber(2)
  set endpointId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasEndpointId() => $_has(1);
  @$pb.TagNumber(2)
  void clearEndpointId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get displayName => $_getSZ(2);
  @$pb.TagNumber(3)
  set displayName($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasDisplayName() => $_has(2);
  @$pb.TagNumber(3)
  void clearDisplayName() => $_clearField(3);

  /// "paired", "already_synced", "offline", "skipped", "failed"
  @$pb.TagNumber(4)
  $core.String get status => $_getSZ(3);
  @$pb.TagNumber(4)
  set status($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasStatus() => $_has(3);
  @$pb.TagNumber(4)
  void clearStatus() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get errorMessage => $_getSZ(4);
  @$pb.TagNumber(5)
  set errorMessage($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasErrorMessage() => $_has(4);
  @$pb.TagNumber(5)
  void clearErrorMessage() => $_clearField(5);
}

class CloudAccountDevicesSyncRequest extends $pb.GeneratedMessage {
  factory CloudAccountDevicesSyncRequest({
    $core.String? requestId,
  }) {
    final result = CloudAccountDevicesSyncRequest._();
    if (requestId != null) result.requestId = requestId;
    return result;
  }

  CloudAccountDevicesSyncRequest._();

  factory CloudAccountDevicesSyncRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountDevicesSyncRequest()..mergeFromBuffer(data, registry);
  factory CloudAccountDevicesSyncRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountDevicesSyncRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloudAccountDevicesSyncRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CloudAccountDevicesSyncRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountDevicesSyncRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountDevicesSyncRequest copyWith(
          void Function(CloudAccountDevicesSyncRequest) updates) =>
      super.copyWith(
              (message) => updates(message as CloudAccountDevicesSyncRequest))
          as CloudAccountDevicesSyncRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CloudAccountDevicesSyncRequest() / CloudAccountDevicesSyncRequest.new instead')
  static CloudAccountDevicesSyncRequest create() =>
      CloudAccountDevicesSyncRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      CloudAccountDevicesSyncRequest._();
  @$core.override
  CloudAccountDevicesSyncRequest createEmptyInstance() =>
      CloudAccountDevicesSyncRequest._();
  @$core.pragma('dart2js:noInline')
  static CloudAccountDevicesSyncRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloudAccountDevicesSyncRequest>(
          CloudAccountDevicesSyncRequest.$_createMessage);
  static CloudAccountDevicesSyncRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);
}

class CloudAccountDevicesSyncResult extends $pb.GeneratedMessage {
  factory CloudAccountDevicesSyncResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    $core.int? pairedCount,
    $core.int? alreadySyncedCount,
    $core.int? offlineCount,
    $core.int? failedCount,
    $core.Iterable<CloudAccountSyncedDevice>? devices,
    $0.ApiError? error,
  }) {
    final result = CloudAccountDevicesSyncResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (pairedCount != null) result.pairedCount = pairedCount;
    if (alreadySyncedCount != null)
      result.alreadySyncedCount = alreadySyncedCount;
    if (offlineCount != null) result.offlineCount = offlineCount;
    if (failedCount != null) result.failedCount = failedCount;
    if (devices != null) result.devices.addAll(devices);
    if (error != null) result.error = error;
    return result;
  }

  CloudAccountDevicesSyncResult._();

  factory CloudAccountDevicesSyncResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountDevicesSyncResult()..mergeFromBuffer(data, registry);
  factory CloudAccountDevicesSyncResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountDevicesSyncResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloudAccountDevicesSyncResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CloudAccountDevicesSyncResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aI(3, _omitFieldNames ? '' : 'pairedCount',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(4, _omitFieldNames ? '' : 'alreadySyncedCount',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(5, _omitFieldNames ? '' : 'offlineCount',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(6, _omitFieldNames ? '' : 'failedCount',
        fieldType: $pb.PbFieldType.OU3)
    ..pPM<CloudAccountSyncedDevice>(7, _omitFieldNames ? '' : 'devices',
        subBuilder: CloudAccountSyncedDevice.$_createMessage)
    ..aOM<$0.ApiError>(8, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountDevicesSyncResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountDevicesSyncResult copyWith(
          void Function(CloudAccountDevicesSyncResult) updates) =>
      super.copyWith(
              (message) => updates(message as CloudAccountDevicesSyncResult))
          as CloudAccountDevicesSyncResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CloudAccountDevicesSyncResult() / CloudAccountDevicesSyncResult.new instead')
  static CloudAccountDevicesSyncResult create() =>
      CloudAccountDevicesSyncResult._();
  static $pb.GeneratedMessage $_createMessage() =>
      CloudAccountDevicesSyncResult._();
  @$core.override
  CloudAccountDevicesSyncResult createEmptyInstance() =>
      CloudAccountDevicesSyncResult._();
  @$core.pragma('dart2js:noInline')
  static CloudAccountDevicesSyncResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloudAccountDevicesSyncResult>(
          CloudAccountDevicesSyncResult.$_createMessage);
  static CloudAccountDevicesSyncResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get pairedCount => $_getIZ(2);
  @$pb.TagNumber(3)
  set pairedCount($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasPairedCount() => $_has(2);
  @$pb.TagNumber(3)
  void clearPairedCount() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get alreadySyncedCount => $_getIZ(3);
  @$pb.TagNumber(4)
  set alreadySyncedCount($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasAlreadySyncedCount() => $_has(3);
  @$pb.TagNumber(4)
  void clearAlreadySyncedCount() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.int get offlineCount => $_getIZ(4);
  @$pb.TagNumber(5)
  set offlineCount($core.int value) => $_setUnsignedInt32(4, value);
  @$pb.TagNumber(5)
  $core.bool hasOfflineCount() => $_has(4);
  @$pb.TagNumber(5)
  void clearOfflineCount() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.int get failedCount => $_getIZ(5);
  @$pb.TagNumber(6)
  set failedCount($core.int value) => $_setUnsignedInt32(5, value);
  @$pb.TagNumber(6)
  $core.bool hasFailedCount() => $_has(5);
  @$pb.TagNumber(6)
  void clearFailedCount() => $_clearField(6);

  @$pb.TagNumber(7)
  $pb.PbList<CloudAccountSyncedDevice> get devices => $_getList(6);

  @$pb.TagNumber(8)
  $0.ApiError get error => $_getN(7);
  @$pb.TagNumber(8)
  set error($0.ApiError value) => $_setField(8, value);
  @$pb.TagNumber(8)
  $core.bool hasError() => $_has(7);
  @$pb.TagNumber(8)
  void clearError() => $_clearField(8);
  @$pb.TagNumber(8)
  $0.ApiError ensureError() => $_ensure(7);
}

class CloudAccountPasswordLoginRequest extends $pb.GeneratedMessage {
  factory CloudAccountPasswordLoginRequest({
    $core.String? requestId,
    $core.String? login,
    $core.String? password,
    $core.String? controllerOrigin,
  }) {
    final result = CloudAccountPasswordLoginRequest._();
    if (requestId != null) result.requestId = requestId;
    if (login != null) result.login = login;
    if (password != null) result.password = password;
    if (controllerOrigin != null) result.controllerOrigin = controllerOrigin;
    return result;
  }

  CloudAccountPasswordLoginRequest._();

  factory CloudAccountPasswordLoginRequest.fromBuffer(
          $core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountPasswordLoginRequest()..mergeFromBuffer(data, registry);
  factory CloudAccountPasswordLoginRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountPasswordLoginRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloudAccountPasswordLoginRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CloudAccountPasswordLoginRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOS(2, _omitFieldNames ? '' : 'login')
    ..aOS(3, _omitFieldNames ? '' : 'password')
    ..aOS(4, _omitFieldNames ? '' : 'controllerOrigin')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountPasswordLoginRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountPasswordLoginRequest copyWith(
          void Function(CloudAccountPasswordLoginRequest) updates) =>
      super.copyWith(
              (message) => updates(message as CloudAccountPasswordLoginRequest))
          as CloudAccountPasswordLoginRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CloudAccountPasswordLoginRequest() / CloudAccountPasswordLoginRequest.new instead')
  static CloudAccountPasswordLoginRequest create() =>
      CloudAccountPasswordLoginRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      CloudAccountPasswordLoginRequest._();
  @$core.override
  CloudAccountPasswordLoginRequest createEmptyInstance() =>
      CloudAccountPasswordLoginRequest._();
  @$core.pragma('dart2js:noInline')
  static CloudAccountPasswordLoginRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloudAccountPasswordLoginRequest>(
          CloudAccountPasswordLoginRequest.$_createMessage);
  static CloudAccountPasswordLoginRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get login => $_getSZ(1);
  @$pb.TagNumber(2)
  set login($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasLogin() => $_has(1);
  @$pb.TagNumber(2)
  void clearLogin() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get password => $_getSZ(2);
  @$pb.TagNumber(3)
  set password($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasPassword() => $_has(2);
  @$pb.TagNumber(3)
  void clearPassword() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get controllerOrigin => $_getSZ(3);
  @$pb.TagNumber(4)
  set controllerOrigin($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasControllerOrigin() => $_has(3);
  @$pb.TagNumber(4)
  void clearControllerOrigin() => $_clearField(4);
}

class CloudAccountPasswordLoginResult extends $pb.GeneratedMessage {
  factory CloudAccountPasswordLoginResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    CloudAccountStatusResult? account,
    $0.ApiError? error,
  }) {
    final result = CloudAccountPasswordLoginResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (account != null) result.account = account;
    if (error != null) result.error = error;
    return result;
  }

  CloudAccountPasswordLoginResult._();

  factory CloudAccountPasswordLoginResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountPasswordLoginResult()..mergeFromBuffer(data, registry);
  factory CloudAccountPasswordLoginResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountPasswordLoginResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloudAccountPasswordLoginResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CloudAccountPasswordLoginResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<CloudAccountStatusResult>(3, _omitFieldNames ? '' : 'account',
        subBuilder: CloudAccountStatusResult.$_createMessage)
    ..aOM<$0.ApiError>(4, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountPasswordLoginResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountPasswordLoginResult copyWith(
          void Function(CloudAccountPasswordLoginResult) updates) =>
      super.copyWith(
              (message) => updates(message as CloudAccountPasswordLoginResult))
          as CloudAccountPasswordLoginResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CloudAccountPasswordLoginResult() / CloudAccountPasswordLoginResult.new instead')
  static CloudAccountPasswordLoginResult create() =>
      CloudAccountPasswordLoginResult._();
  static $pb.GeneratedMessage $_createMessage() =>
      CloudAccountPasswordLoginResult._();
  @$core.override
  CloudAccountPasswordLoginResult createEmptyInstance() =>
      CloudAccountPasswordLoginResult._();
  @$core.pragma('dart2js:noInline')
  static CloudAccountPasswordLoginResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloudAccountPasswordLoginResult>(
          CloudAccountPasswordLoginResult.$_createMessage);
  static CloudAccountPasswordLoginResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  CloudAccountStatusResult get account => $_getN(2);
  @$pb.TagNumber(3)
  set account(CloudAccountStatusResult value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasAccount() => $_has(2);
  @$pb.TagNumber(3)
  void clearAccount() => $_clearField(3);
  @$pb.TagNumber(3)
  CloudAccountStatusResult ensureAccount() => $_ensure(2);

  @$pb.TagNumber(4)
  $0.ApiError get error => $_getN(3);
  @$pb.TagNumber(4)
  set error($0.ApiError value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasError() => $_has(3);
  @$pb.TagNumber(4)
  void clearError() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.ApiError ensureError() => $_ensure(3);
}

class CloudAccountDeviceApproveRequest extends $pb.GeneratedMessage {
  factory CloudAccountDeviceApproveRequest({
    $core.String? requestId,
    $core.String? userCode,
    $core.bool? allow,
  }) {
    final result = CloudAccountDeviceApproveRequest._();
    if (requestId != null) result.requestId = requestId;
    if (userCode != null) result.userCode = userCode;
    if (allow != null) result.allow = allow;
    return result;
  }

  CloudAccountDeviceApproveRequest._();

  factory CloudAccountDeviceApproveRequest.fromBuffer(
          $core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountDeviceApproveRequest()..mergeFromBuffer(data, registry);
  factory CloudAccountDeviceApproveRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountDeviceApproveRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloudAccountDeviceApproveRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CloudAccountDeviceApproveRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOS(2, _omitFieldNames ? '' : 'userCode')
    ..aOB(3, _omitFieldNames ? '' : 'allow')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountDeviceApproveRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountDeviceApproveRequest copyWith(
          void Function(CloudAccountDeviceApproveRequest) updates) =>
      super.copyWith(
              (message) => updates(message as CloudAccountDeviceApproveRequest))
          as CloudAccountDeviceApproveRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CloudAccountDeviceApproveRequest() / CloudAccountDeviceApproveRequest.new instead')
  static CloudAccountDeviceApproveRequest create() =>
      CloudAccountDeviceApproveRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      CloudAccountDeviceApproveRequest._();
  @$core.override
  CloudAccountDeviceApproveRequest createEmptyInstance() =>
      CloudAccountDeviceApproveRequest._();
  @$core.pragma('dart2js:noInline')
  static CloudAccountDeviceApproveRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloudAccountDeviceApproveRequest>(
          CloudAccountDeviceApproveRequest.$_createMessage);
  static CloudAccountDeviceApproveRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get userCode => $_getSZ(1);
  @$pb.TagNumber(2)
  set userCode($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasUserCode() => $_has(1);
  @$pb.TagNumber(2)
  void clearUserCode() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get allow => $_getBF(2);
  @$pb.TagNumber(3)
  set allow($core.bool value) => $_setBool(2, value);
  @$pb.TagNumber(3)
  $core.bool hasAllow() => $_has(2);
  @$pb.TagNumber(3)
  void clearAllow() => $_clearField(3);
}

class CloudAccountDeviceApproveResult extends $pb.GeneratedMessage {
  factory CloudAccountDeviceApproveResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    $core.bool? approved,
    $0.ApiError? error,
  }) {
    final result = CloudAccountDeviceApproveResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (approved != null) result.approved = approved;
    if (error != null) result.error = error;
    return result;
  }

  CloudAccountDeviceApproveResult._();

  factory CloudAccountDeviceApproveResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountDeviceApproveResult()..mergeFromBuffer(data, registry);
  factory CloudAccountDeviceApproveResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudAccountDeviceApproveResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloudAccountDeviceApproveResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CloudAccountDeviceApproveResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(3, _omitFieldNames ? '' : 'approved')
    ..aOM<$0.ApiError>(4, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountDeviceApproveResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudAccountDeviceApproveResult copyWith(
          void Function(CloudAccountDeviceApproveResult) updates) =>
      super.copyWith(
              (message) => updates(message as CloudAccountDeviceApproveResult))
          as CloudAccountDeviceApproveResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CloudAccountDeviceApproveResult() / CloudAccountDeviceApproveResult.new instead')
  static CloudAccountDeviceApproveResult create() =>
      CloudAccountDeviceApproveResult._();
  static $pb.GeneratedMessage $_createMessage() =>
      CloudAccountDeviceApproveResult._();
  @$core.override
  CloudAccountDeviceApproveResult createEmptyInstance() =>
      CloudAccountDeviceApproveResult._();
  @$core.pragma('dart2js:noInline')
  static CloudAccountDeviceApproveResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloudAccountDeviceApproveResult>(
          CloudAccountDeviceApproveResult.$_createMessage);
  static CloudAccountDeviceApproveResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get approved => $_getBF(2);
  @$pb.TagNumber(3)
  set approved($core.bool value) => $_setBool(2, value);
  @$pb.TagNumber(3)
  $core.bool hasApproved() => $_has(2);
  @$pb.TagNumber(3)
  void clearApproved() => $_clearField(3);

  @$pb.TagNumber(4)
  $0.ApiError get error => $_getN(3);
  @$pb.TagNumber(4)
  set error($0.ApiError value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasError() => $_has(3);
  @$pb.TagNumber(4)
  void clearError() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.ApiError ensureError() => $_ensure(3);
}

/// SelfRelayConfig configures a single optional self-hosted relay endpoint.
class SelfRelayConfig extends $pb.GeneratedMessage {
  factory SelfRelayConfig({
    $core.bool? enabled,
    $core.String? endpoint,
    $core.String? token,
  }) {
    final result = SelfRelayConfig._();
    if (enabled != null) result.enabled = enabled;
    if (endpoint != null) result.endpoint = endpoint;
    if (token != null) result.token = token;
    return result;
  }

  SelfRelayConfig._();

  factory SelfRelayConfig.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SelfRelayConfig()..mergeFromBuffer(data, registry);
  factory SelfRelayConfig.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SelfRelayConfig()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SelfRelayConfig',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: SelfRelayConfig.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'enabled')
    ..aOS(2, _omitFieldNames ? '' : 'endpoint')
    ..aOS(3, _omitFieldNames ? '' : 'token')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SelfRelayConfig clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SelfRelayConfig copyWith(void Function(SelfRelayConfig) updates) =>
      super.copyWith((message) => updates(message as SelfRelayConfig))
          as SelfRelayConfig;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SelfRelayConfig() / SelfRelayConfig.new instead')
  static SelfRelayConfig create() => SelfRelayConfig._();
  static $pb.GeneratedMessage $_createMessage() => SelfRelayConfig._();
  @$core.override
  SelfRelayConfig createEmptyInstance() => SelfRelayConfig._();
  @$core.pragma('dart2js:noInline')
  static SelfRelayConfig getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<SelfRelayConfig>(
          SelfRelayConfig.$_createMessage);
  static SelfRelayConfig? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get enabled => $_getBF(0);
  @$pb.TagNumber(1)
  set enabled($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasEnabled() => $_has(0);
  @$pb.TagNumber(1)
  void clearEnabled() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get endpoint => $_getSZ(1);
  @$pb.TagNumber(2)
  set endpoint($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasEndpoint() => $_has(1);
  @$pb.TagNumber(2)
  void clearEndpoint() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get token => $_getSZ(2);
  @$pb.TagNumber(3)
  set token($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasToken() => $_has(2);
  @$pb.TagNumber(3)
  void clearToken() => $_clearField(3);
}

class SelfRelayConfigGetRequest extends $pb.GeneratedMessage {
  factory SelfRelayConfigGetRequest({
    $core.String? requestId,
  }) {
    final result = SelfRelayConfigGetRequest._();
    if (requestId != null) result.requestId = requestId;
    return result;
  }

  SelfRelayConfigGetRequest._();

  factory SelfRelayConfigGetRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SelfRelayConfigGetRequest()..mergeFromBuffer(data, registry);
  factory SelfRelayConfigGetRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SelfRelayConfigGetRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SelfRelayConfigGetRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: SelfRelayConfigGetRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SelfRelayConfigGetRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SelfRelayConfigGetRequest copyWith(
          void Function(SelfRelayConfigGetRequest) updates) =>
      super.copyWith((message) => updates(message as SelfRelayConfigGetRequest))
          as SelfRelayConfigGetRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SelfRelayConfigGetRequest() / SelfRelayConfigGetRequest.new instead')
  static SelfRelayConfigGetRequest create() => SelfRelayConfigGetRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      SelfRelayConfigGetRequest._();
  @$core.override
  SelfRelayConfigGetRequest createEmptyInstance() =>
      SelfRelayConfigGetRequest._();
  @$core.pragma('dart2js:noInline')
  static SelfRelayConfigGetRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SelfRelayConfigGetRequest>(
          SelfRelayConfigGetRequest.$_createMessage);
  static SelfRelayConfigGetRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);
}

class SelfRelayConfigSetRequest extends $pb.GeneratedMessage {
  factory SelfRelayConfigSetRequest({
    $core.String? requestId,
    SelfRelayConfig? config,
  }) {
    final result = SelfRelayConfigSetRequest._();
    if (requestId != null) result.requestId = requestId;
    if (config != null) result.config = config;
    return result;
  }

  SelfRelayConfigSetRequest._();

  factory SelfRelayConfigSetRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SelfRelayConfigSetRequest()..mergeFromBuffer(data, registry);
  factory SelfRelayConfigSetRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SelfRelayConfigSetRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SelfRelayConfigSetRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: SelfRelayConfigSetRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOM<SelfRelayConfig>(2, _omitFieldNames ? '' : 'config',
        subBuilder: SelfRelayConfig.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SelfRelayConfigSetRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SelfRelayConfigSetRequest copyWith(
          void Function(SelfRelayConfigSetRequest) updates) =>
      super.copyWith((message) => updates(message as SelfRelayConfigSetRequest))
          as SelfRelayConfigSetRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SelfRelayConfigSetRequest() / SelfRelayConfigSetRequest.new instead')
  static SelfRelayConfigSetRequest create() => SelfRelayConfigSetRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      SelfRelayConfigSetRequest._();
  @$core.override
  SelfRelayConfigSetRequest createEmptyInstance() =>
      SelfRelayConfigSetRequest._();
  @$core.pragma('dart2js:noInline')
  static SelfRelayConfigSetRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SelfRelayConfigSetRequest>(
          SelfRelayConfigSetRequest.$_createMessage);
  static SelfRelayConfigSetRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  SelfRelayConfig get config => $_getN(1);
  @$pb.TagNumber(2)
  set config(SelfRelayConfig value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasConfig() => $_has(1);
  @$pb.TagNumber(2)
  void clearConfig() => $_clearField(2);
  @$pb.TagNumber(2)
  SelfRelayConfig ensureConfig() => $_ensure(1);
}

class SelfRelayConfigResult extends $pb.GeneratedMessage {
  factory SelfRelayConfigResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    SelfRelayConfig? config,
    $0.ApiError? error,
  }) {
    final result = SelfRelayConfigResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (config != null) result.config = config;
    if (error != null) result.error = error;
    return result;
  }

  SelfRelayConfigResult._();

  factory SelfRelayConfigResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SelfRelayConfigResult()..mergeFromBuffer(data, registry);
  factory SelfRelayConfigResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SelfRelayConfigResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SelfRelayConfigResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: SelfRelayConfigResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<SelfRelayConfig>(3, _omitFieldNames ? '' : 'config',
        subBuilder: SelfRelayConfig.$_createMessage)
    ..aOM<$0.ApiError>(4, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SelfRelayConfigResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SelfRelayConfigResult copyWith(
          void Function(SelfRelayConfigResult) updates) =>
      super.copyWith((message) => updates(message as SelfRelayConfigResult))
          as SelfRelayConfigResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SelfRelayConfigResult() / SelfRelayConfigResult.new instead')
  static SelfRelayConfigResult create() => SelfRelayConfigResult._();
  static $pb.GeneratedMessage $_createMessage() => SelfRelayConfigResult._();
  @$core.override
  SelfRelayConfigResult createEmptyInstance() => SelfRelayConfigResult._();
  @$core.pragma('dart2js:noInline')
  static SelfRelayConfigResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SelfRelayConfigResult>(
          SelfRelayConfigResult.$_createMessage);
  static SelfRelayConfigResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  SelfRelayConfig get config => $_getN(2);
  @$pb.TagNumber(3)
  set config(SelfRelayConfig value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasConfig() => $_has(2);
  @$pb.TagNumber(3)
  void clearConfig() => $_clearField(3);
  @$pb.TagNumber(3)
  SelfRelayConfig ensureConfig() => $_ensure(2);

  @$pb.TagNumber(4)
  $0.ApiError get error => $_getN(3);
  @$pb.TagNumber(4)
  set error($0.ApiError value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasError() => $_has(3);
  @$pb.TagNumber(4)
  void clearError() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.ApiError ensureError() => $_ensure(3);
}

enum EngineCommand_Command {
  importPairing,
  deleteCredential,
  endpointRegistryGet,
  endpointUpsert,
  endpointDelete,
  sshCredentialProvision,
  connectionPolicyGet,
  connectionPolicyApply,
  connectionSnapshotGet,
  sessionInvalidate,
  endpointDisconnect,
  endpointCloudPresenceGet,
  browserProxyListen,
  cloudAccountStatusGet,
  cloudAccountLoginStart,
  cloudAccountLoginPoll,
  cloudAccountLogout,
  cloudAccountDevicesSync,
  selfRelayConfigGet,
  selfRelayConfigSet,
  cloudAccountPasswordLogin,
  cloudAccountDeviceApprove,
  notSet
}

class EngineCommand extends $pb.GeneratedMessage {
  factory EngineCommand({
    ImportPairingRequest? importPairing,
    DeleteCredentialRequest? deleteCredential,
    EndpointRegistryGetRequest? endpointRegistryGet,
    EndpointUpsertRequest? endpointUpsert,
    EndpointDeleteRequest? endpointDelete,
    SSHCredentialProvisionRequest? sshCredentialProvision,
    ConnectionPolicyGetRequest? connectionPolicyGet,
    ConnectionPolicyApplyRequest? connectionPolicyApply,
    ConnectionSnapshotGetRequest? connectionSnapshotGet,
    SessionInvalidateRequest? sessionInvalidate,
    EndpointDisconnectRequest? endpointDisconnect,
    EndpointCloudPresenceGetRequest? endpointCloudPresenceGet,
    BrowserProxyListenRequest? browserProxyListen,
    CloudAccountStatusGetRequest? cloudAccountStatusGet,
    CloudAccountLoginStartRequest? cloudAccountLoginStart,
    CloudAccountLoginPollRequest? cloudAccountLoginPoll,
    CloudAccountLogoutRequest? cloudAccountLogout,
    CloudAccountDevicesSyncRequest? cloudAccountDevicesSync,
    SelfRelayConfigGetRequest? selfRelayConfigGet,
    SelfRelayConfigSetRequest? selfRelayConfigSet,
    CloudAccountPasswordLoginRequest? cloudAccountPasswordLogin,
    CloudAccountDeviceApproveRequest? cloudAccountDeviceApprove,
  }) {
    final result = EngineCommand._();
    if (importPairing != null) result.importPairing = importPairing;
    if (deleteCredential != null) result.deleteCredential = deleteCredential;
    if (endpointRegistryGet != null)
      result.endpointRegistryGet = endpointRegistryGet;
    if (endpointUpsert != null) result.endpointUpsert = endpointUpsert;
    if (endpointDelete != null) result.endpointDelete = endpointDelete;
    if (sshCredentialProvision != null)
      result.sshCredentialProvision = sshCredentialProvision;
    if (connectionPolicyGet != null)
      result.connectionPolicyGet = connectionPolicyGet;
    if (connectionPolicyApply != null)
      result.connectionPolicyApply = connectionPolicyApply;
    if (connectionSnapshotGet != null)
      result.connectionSnapshotGet = connectionSnapshotGet;
    if (sessionInvalidate != null) result.sessionInvalidate = sessionInvalidate;
    if (endpointDisconnect != null)
      result.endpointDisconnect = endpointDisconnect;
    if (endpointCloudPresenceGet != null)
      result.endpointCloudPresenceGet = endpointCloudPresenceGet;
    if (browserProxyListen != null)
      result.browserProxyListen = browserProxyListen;
    if (cloudAccountStatusGet != null)
      result.cloudAccountStatusGet = cloudAccountStatusGet;
    if (cloudAccountLoginStart != null)
      result.cloudAccountLoginStart = cloudAccountLoginStart;
    if (cloudAccountLoginPoll != null)
      result.cloudAccountLoginPoll = cloudAccountLoginPoll;
    if (cloudAccountLogout != null)
      result.cloudAccountLogout = cloudAccountLogout;
    if (cloudAccountDevicesSync != null)
      result.cloudAccountDevicesSync = cloudAccountDevicesSync;
    if (selfRelayConfigGet != null)
      result.selfRelayConfigGet = selfRelayConfigGet;
    if (selfRelayConfigSet != null)
      result.selfRelayConfigSet = selfRelayConfigSet;
    if (cloudAccountPasswordLogin != null)
      result.cloudAccountPasswordLogin = cloudAccountPasswordLogin;
    if (cloudAccountDeviceApprove != null)
      result.cloudAccountDeviceApprove = cloudAccountDeviceApprove;
    return result;
  }

  EngineCommand._();

  factory EngineCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EngineCommand()..mergeFromBuffer(data, registry);
  factory EngineCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EngineCommand()..mergeFromJson(json, registry);

  static const $core.Map<$core.int, EngineCommand_Command>
      _EngineCommand_CommandByTag = {
    1: EngineCommand_Command.importPairing,
    2: EngineCommand_Command.deleteCredential,
    3: EngineCommand_Command.endpointRegistryGet,
    4: EngineCommand_Command.endpointUpsert,
    5: EngineCommand_Command.endpointDelete,
    8: EngineCommand_Command.sshCredentialProvision,
    9: EngineCommand_Command.connectionPolicyGet,
    10: EngineCommand_Command.connectionPolicyApply,
    11: EngineCommand_Command.connectionSnapshotGet,
    12: EngineCommand_Command.sessionInvalidate,
    13: EngineCommand_Command.endpointDisconnect,
    14: EngineCommand_Command.endpointCloudPresenceGet,
    15: EngineCommand_Command.browserProxyListen,
    16: EngineCommand_Command.cloudAccountStatusGet,
    17: EngineCommand_Command.cloudAccountLoginStart,
    18: EngineCommand_Command.cloudAccountLoginPoll,
    19: EngineCommand_Command.cloudAccountLogout,
    20: EngineCommand_Command.cloudAccountDevicesSync,
    21: EngineCommand_Command.selfRelayConfigGet,
    22: EngineCommand_Command.selfRelayConfigSet,
    23: EngineCommand_Command.cloudAccountPasswordLogin,
    24: EngineCommand_Command.cloudAccountDeviceApprove,
    0: EngineCommand_Command.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EngineCommand',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EngineCommand.$_createMessage)
    ..oo(0, [
      1,
      2,
      3,
      4,
      5,
      8,
      9,
      10,
      11,
      12,
      13,
      14,
      15,
      16,
      17,
      18,
      19,
      20,
      21,
      22,
      23,
      24
    ])
    ..aOM<ImportPairingRequest>(1, _omitFieldNames ? '' : 'importPairing',
        subBuilder: ImportPairingRequest.$_createMessage)
    ..aOM<DeleteCredentialRequest>(2, _omitFieldNames ? '' : 'deleteCredential',
        subBuilder: DeleteCredentialRequest.$_createMessage)
    ..aOM<EndpointRegistryGetRequest>(
        3, _omitFieldNames ? '' : 'endpointRegistryGet',
        subBuilder: EndpointRegistryGetRequest.$_createMessage)
    ..aOM<EndpointUpsertRequest>(4, _omitFieldNames ? '' : 'endpointUpsert',
        subBuilder: EndpointUpsertRequest.$_createMessage)
    ..aOM<EndpointDeleteRequest>(5, _omitFieldNames ? '' : 'endpointDelete',
        subBuilder: EndpointDeleteRequest.$_createMessage)
    ..aOM<SSHCredentialProvisionRequest>(
        8, _omitFieldNames ? '' : 'sshCredentialProvision',
        subBuilder: SSHCredentialProvisionRequest.$_createMessage)
    ..aOM<ConnectionPolicyGetRequest>(
        9, _omitFieldNames ? '' : 'connectionPolicyGet',
        subBuilder: ConnectionPolicyGetRequest.$_createMessage)
    ..aOM<ConnectionPolicyApplyRequest>(
        10, _omitFieldNames ? '' : 'connectionPolicyApply',
        subBuilder: ConnectionPolicyApplyRequest.$_createMessage)
    ..aOM<ConnectionSnapshotGetRequest>(
        11, _omitFieldNames ? '' : 'connectionSnapshotGet',
        subBuilder: ConnectionSnapshotGetRequest.$_createMessage)
    ..aOM<SessionInvalidateRequest>(
        12, _omitFieldNames ? '' : 'sessionInvalidate',
        subBuilder: SessionInvalidateRequest.$_createMessage)
    ..aOM<EndpointDisconnectRequest>(
        13, _omitFieldNames ? '' : 'endpointDisconnect',
        subBuilder: EndpointDisconnectRequest.$_createMessage)
    ..aOM<EndpointCloudPresenceGetRequest>(
        14, _omitFieldNames ? '' : 'endpointCloudPresenceGet',
        subBuilder: EndpointCloudPresenceGetRequest.$_createMessage)
    ..aOM<BrowserProxyListenRequest>(
        15, _omitFieldNames ? '' : 'browserProxyListen',
        subBuilder: BrowserProxyListenRequest.$_createMessage)
    ..aOM<CloudAccountStatusGetRequest>(
        16, _omitFieldNames ? '' : 'cloudAccountStatusGet',
        subBuilder: CloudAccountStatusGetRequest.$_createMessage)
    ..aOM<CloudAccountLoginStartRequest>(
        17, _omitFieldNames ? '' : 'cloudAccountLoginStart',
        subBuilder: CloudAccountLoginStartRequest.$_createMessage)
    ..aOM<CloudAccountLoginPollRequest>(
        18, _omitFieldNames ? '' : 'cloudAccountLoginPoll',
        subBuilder: CloudAccountLoginPollRequest.$_createMessage)
    ..aOM<CloudAccountLogoutRequest>(
        19, _omitFieldNames ? '' : 'cloudAccountLogout',
        subBuilder: CloudAccountLogoutRequest.$_createMessage)
    ..aOM<CloudAccountDevicesSyncRequest>(
        20, _omitFieldNames ? '' : 'cloudAccountDevicesSync',
        subBuilder: CloudAccountDevicesSyncRequest.$_createMessage)
    ..aOM<SelfRelayConfigGetRequest>(
        21, _omitFieldNames ? '' : 'selfRelayConfigGet',
        subBuilder: SelfRelayConfigGetRequest.$_createMessage)
    ..aOM<SelfRelayConfigSetRequest>(
        22, _omitFieldNames ? '' : 'selfRelayConfigSet',
        subBuilder: SelfRelayConfigSetRequest.$_createMessage)
    ..aOM<CloudAccountPasswordLoginRequest>(
        23, _omitFieldNames ? '' : 'cloudAccountPasswordLogin',
        subBuilder: CloudAccountPasswordLoginRequest.$_createMessage)
    ..aOM<CloudAccountDeviceApproveRequest>(
        24, _omitFieldNames ? '' : 'cloudAccountDeviceApprove',
        subBuilder: CloudAccountDeviceApproveRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EngineCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EngineCommand copyWith(void Function(EngineCommand) updates) =>
      super.copyWith((message) => updates(message as EngineCommand))
          as EngineCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use EngineCommand() / EngineCommand.new instead')
  static EngineCommand create() => EngineCommand._();
  static $pb.GeneratedMessage $_createMessage() => EngineCommand._();
  @$core.override
  EngineCommand createEmptyInstance() => EngineCommand._();
  @$core.pragma('dart2js:noInline')
  static EngineCommand getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<EngineCommand>(
          EngineCommand.$_createMessage);
  static EngineCommand? _defaultInstance;

  @$pb.TagNumber(1)
  @$pb.TagNumber(2)
  @$pb.TagNumber(3)
  @$pb.TagNumber(4)
  @$pb.TagNumber(5)
  @$pb.TagNumber(8)
  @$pb.TagNumber(9)
  @$pb.TagNumber(10)
  @$pb.TagNumber(11)
  @$pb.TagNumber(12)
  @$pb.TagNumber(13)
  @$pb.TagNumber(14)
  @$pb.TagNumber(15)
  @$pb.TagNumber(16)
  @$pb.TagNumber(17)
  @$pb.TagNumber(18)
  @$pb.TagNumber(19)
  @$pb.TagNumber(20)
  @$pb.TagNumber(21)
  @$pb.TagNumber(22)
  @$pb.TagNumber(23)
  @$pb.TagNumber(24)
  EngineCommand_Command whichCommand() =>
      _EngineCommand_CommandByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(1)
  @$pb.TagNumber(2)
  @$pb.TagNumber(3)
  @$pb.TagNumber(4)
  @$pb.TagNumber(5)
  @$pb.TagNumber(8)
  @$pb.TagNumber(9)
  @$pb.TagNumber(10)
  @$pb.TagNumber(11)
  @$pb.TagNumber(12)
  @$pb.TagNumber(13)
  @$pb.TagNumber(14)
  @$pb.TagNumber(15)
  @$pb.TagNumber(16)
  @$pb.TagNumber(17)
  @$pb.TagNumber(18)
  @$pb.TagNumber(19)
  @$pb.TagNumber(20)
  @$pb.TagNumber(21)
  @$pb.TagNumber(22)
  @$pb.TagNumber(23)
  @$pb.TagNumber(24)
  void clearCommand() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  ImportPairingRequest get importPairing => $_getN(0);
  @$pb.TagNumber(1)
  set importPairing(ImportPairingRequest value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasImportPairing() => $_has(0);
  @$pb.TagNumber(1)
  void clearImportPairing() => $_clearField(1);
  @$pb.TagNumber(1)
  ImportPairingRequest ensureImportPairing() => $_ensure(0);

  @$pb.TagNumber(2)
  DeleteCredentialRequest get deleteCredential => $_getN(1);
  @$pb.TagNumber(2)
  set deleteCredential(DeleteCredentialRequest value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasDeleteCredential() => $_has(1);
  @$pb.TagNumber(2)
  void clearDeleteCredential() => $_clearField(2);
  @$pb.TagNumber(2)
  DeleteCredentialRequest ensureDeleteCredential() => $_ensure(1);

  @$pb.TagNumber(3)
  EndpointRegistryGetRequest get endpointRegistryGet => $_getN(2);
  @$pb.TagNumber(3)
  set endpointRegistryGet(EndpointRegistryGetRequest value) =>
      $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasEndpointRegistryGet() => $_has(2);
  @$pb.TagNumber(3)
  void clearEndpointRegistryGet() => $_clearField(3);
  @$pb.TagNumber(3)
  EndpointRegistryGetRequest ensureEndpointRegistryGet() => $_ensure(2);

  @$pb.TagNumber(4)
  EndpointUpsertRequest get endpointUpsert => $_getN(3);
  @$pb.TagNumber(4)
  set endpointUpsert(EndpointUpsertRequest value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasEndpointUpsert() => $_has(3);
  @$pb.TagNumber(4)
  void clearEndpointUpsert() => $_clearField(4);
  @$pb.TagNumber(4)
  EndpointUpsertRequest ensureEndpointUpsert() => $_ensure(3);

  @$pb.TagNumber(5)
  EndpointDeleteRequest get endpointDelete => $_getN(4);
  @$pb.TagNumber(5)
  set endpointDelete(EndpointDeleteRequest value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasEndpointDelete() => $_has(4);
  @$pb.TagNumber(5)
  void clearEndpointDelete() => $_clearField(5);
  @$pb.TagNumber(5)
  EndpointDeleteRequest ensureEndpointDelete() => $_ensure(4);

  @$pb.TagNumber(8)
  SSHCredentialProvisionRequest get sshCredentialProvision => $_getN(5);
  @$pb.TagNumber(8)
  set sshCredentialProvision(SSHCredentialProvisionRequest value) =>
      $_setField(8, value);
  @$pb.TagNumber(8)
  $core.bool hasSshCredentialProvision() => $_has(5);
  @$pb.TagNumber(8)
  void clearSshCredentialProvision() => $_clearField(8);
  @$pb.TagNumber(8)
  SSHCredentialProvisionRequest ensureSshCredentialProvision() => $_ensure(5);

  @$pb.TagNumber(9)
  ConnectionPolicyGetRequest get connectionPolicyGet => $_getN(6);
  @$pb.TagNumber(9)
  set connectionPolicyGet(ConnectionPolicyGetRequest value) =>
      $_setField(9, value);
  @$pb.TagNumber(9)
  $core.bool hasConnectionPolicyGet() => $_has(6);
  @$pb.TagNumber(9)
  void clearConnectionPolicyGet() => $_clearField(9);
  @$pb.TagNumber(9)
  ConnectionPolicyGetRequest ensureConnectionPolicyGet() => $_ensure(6);

  @$pb.TagNumber(10)
  ConnectionPolicyApplyRequest get connectionPolicyApply => $_getN(7);
  @$pb.TagNumber(10)
  set connectionPolicyApply(ConnectionPolicyApplyRequest value) =>
      $_setField(10, value);
  @$pb.TagNumber(10)
  $core.bool hasConnectionPolicyApply() => $_has(7);
  @$pb.TagNumber(10)
  void clearConnectionPolicyApply() => $_clearField(10);
  @$pb.TagNumber(10)
  ConnectionPolicyApplyRequest ensureConnectionPolicyApply() => $_ensure(7);

  @$pb.TagNumber(11)
  ConnectionSnapshotGetRequest get connectionSnapshotGet => $_getN(8);
  @$pb.TagNumber(11)
  set connectionSnapshotGet(ConnectionSnapshotGetRequest value) =>
      $_setField(11, value);
  @$pb.TagNumber(11)
  $core.bool hasConnectionSnapshotGet() => $_has(8);
  @$pb.TagNumber(11)
  void clearConnectionSnapshotGet() => $_clearField(11);
  @$pb.TagNumber(11)
  ConnectionSnapshotGetRequest ensureConnectionSnapshotGet() => $_ensure(8);

  @$pb.TagNumber(12)
  SessionInvalidateRequest get sessionInvalidate => $_getN(9);
  @$pb.TagNumber(12)
  set sessionInvalidate(SessionInvalidateRequest value) =>
      $_setField(12, value);
  @$pb.TagNumber(12)
  $core.bool hasSessionInvalidate() => $_has(9);
  @$pb.TagNumber(12)
  void clearSessionInvalidate() => $_clearField(12);
  @$pb.TagNumber(12)
  SessionInvalidateRequest ensureSessionInvalidate() => $_ensure(9);

  @$pb.TagNumber(13)
  EndpointDisconnectRequest get endpointDisconnect => $_getN(10);
  @$pb.TagNumber(13)
  set endpointDisconnect(EndpointDisconnectRequest value) =>
      $_setField(13, value);
  @$pb.TagNumber(13)
  $core.bool hasEndpointDisconnect() => $_has(10);
  @$pb.TagNumber(13)
  void clearEndpointDisconnect() => $_clearField(13);
  @$pb.TagNumber(13)
  EndpointDisconnectRequest ensureEndpointDisconnect() => $_ensure(10);

  @$pb.TagNumber(14)
  EndpointCloudPresenceGetRequest get endpointCloudPresenceGet => $_getN(11);
  @$pb.TagNumber(14)
  set endpointCloudPresenceGet(EndpointCloudPresenceGetRequest value) =>
      $_setField(14, value);
  @$pb.TagNumber(14)
  $core.bool hasEndpointCloudPresenceGet() => $_has(11);
  @$pb.TagNumber(14)
  void clearEndpointCloudPresenceGet() => $_clearField(14);
  @$pb.TagNumber(14)
  EndpointCloudPresenceGetRequest ensureEndpointCloudPresenceGet() =>
      $_ensure(11);

  @$pb.TagNumber(15)
  BrowserProxyListenRequest get browserProxyListen => $_getN(12);
  @$pb.TagNumber(15)
  set browserProxyListen(BrowserProxyListenRequest value) =>
      $_setField(15, value);
  @$pb.TagNumber(15)
  $core.bool hasBrowserProxyListen() => $_has(12);
  @$pb.TagNumber(15)
  void clearBrowserProxyListen() => $_clearField(15);
  @$pb.TagNumber(15)
  BrowserProxyListenRequest ensureBrowserProxyListen() => $_ensure(12);

  @$pb.TagNumber(16)
  CloudAccountStatusGetRequest get cloudAccountStatusGet => $_getN(13);
  @$pb.TagNumber(16)
  set cloudAccountStatusGet(CloudAccountStatusGetRequest value) =>
      $_setField(16, value);
  @$pb.TagNumber(16)
  $core.bool hasCloudAccountStatusGet() => $_has(13);
  @$pb.TagNumber(16)
  void clearCloudAccountStatusGet() => $_clearField(16);
  @$pb.TagNumber(16)
  CloudAccountStatusGetRequest ensureCloudAccountStatusGet() => $_ensure(13);

  @$pb.TagNumber(17)
  CloudAccountLoginStartRequest get cloudAccountLoginStart => $_getN(14);
  @$pb.TagNumber(17)
  set cloudAccountLoginStart(CloudAccountLoginStartRequest value) =>
      $_setField(17, value);
  @$pb.TagNumber(17)
  $core.bool hasCloudAccountLoginStart() => $_has(14);
  @$pb.TagNumber(17)
  void clearCloudAccountLoginStart() => $_clearField(17);
  @$pb.TagNumber(17)
  CloudAccountLoginStartRequest ensureCloudAccountLoginStart() => $_ensure(14);

  @$pb.TagNumber(18)
  CloudAccountLoginPollRequest get cloudAccountLoginPoll => $_getN(15);
  @$pb.TagNumber(18)
  set cloudAccountLoginPoll(CloudAccountLoginPollRequest value) =>
      $_setField(18, value);
  @$pb.TagNumber(18)
  $core.bool hasCloudAccountLoginPoll() => $_has(15);
  @$pb.TagNumber(18)
  void clearCloudAccountLoginPoll() => $_clearField(18);
  @$pb.TagNumber(18)
  CloudAccountLoginPollRequest ensureCloudAccountLoginPoll() => $_ensure(15);

  @$pb.TagNumber(19)
  CloudAccountLogoutRequest get cloudAccountLogout => $_getN(16);
  @$pb.TagNumber(19)
  set cloudAccountLogout(CloudAccountLogoutRequest value) =>
      $_setField(19, value);
  @$pb.TagNumber(19)
  $core.bool hasCloudAccountLogout() => $_has(16);
  @$pb.TagNumber(19)
  void clearCloudAccountLogout() => $_clearField(19);
  @$pb.TagNumber(19)
  CloudAccountLogoutRequest ensureCloudAccountLogout() => $_ensure(16);

  @$pb.TagNumber(20)
  CloudAccountDevicesSyncRequest get cloudAccountDevicesSync => $_getN(17);
  @$pb.TagNumber(20)
  set cloudAccountDevicesSync(CloudAccountDevicesSyncRequest value) =>
      $_setField(20, value);
  @$pb.TagNumber(20)
  $core.bool hasCloudAccountDevicesSync() => $_has(17);
  @$pb.TagNumber(20)
  void clearCloudAccountDevicesSync() => $_clearField(20);
  @$pb.TagNumber(20)
  CloudAccountDevicesSyncRequest ensureCloudAccountDevicesSync() =>
      $_ensure(17);

  @$pb.TagNumber(21)
  SelfRelayConfigGetRequest get selfRelayConfigGet => $_getN(18);
  @$pb.TagNumber(21)
  set selfRelayConfigGet(SelfRelayConfigGetRequest value) =>
      $_setField(21, value);
  @$pb.TagNumber(21)
  $core.bool hasSelfRelayConfigGet() => $_has(18);
  @$pb.TagNumber(21)
  void clearSelfRelayConfigGet() => $_clearField(21);
  @$pb.TagNumber(21)
  SelfRelayConfigGetRequest ensureSelfRelayConfigGet() => $_ensure(18);

  @$pb.TagNumber(22)
  SelfRelayConfigSetRequest get selfRelayConfigSet => $_getN(19);
  @$pb.TagNumber(22)
  set selfRelayConfigSet(SelfRelayConfigSetRequest value) =>
      $_setField(22, value);
  @$pb.TagNumber(22)
  $core.bool hasSelfRelayConfigSet() => $_has(19);
  @$pb.TagNumber(22)
  void clearSelfRelayConfigSet() => $_clearField(22);
  @$pb.TagNumber(22)
  SelfRelayConfigSetRequest ensureSelfRelayConfigSet() => $_ensure(19);

  @$pb.TagNumber(23)
  CloudAccountPasswordLoginRequest get cloudAccountPasswordLogin => $_getN(20);
  @$pb.TagNumber(23)
  set cloudAccountPasswordLogin(CloudAccountPasswordLoginRequest value) =>
      $_setField(23, value);
  @$pb.TagNumber(23)
  $core.bool hasCloudAccountPasswordLogin() => $_has(20);
  @$pb.TagNumber(23)
  void clearCloudAccountPasswordLogin() => $_clearField(23);
  @$pb.TagNumber(23)
  CloudAccountPasswordLoginRequest ensureCloudAccountPasswordLogin() =>
      $_ensure(20);

  @$pb.TagNumber(24)
  CloudAccountDeviceApproveRequest get cloudAccountDeviceApprove => $_getN(21);
  @$pb.TagNumber(24)
  set cloudAccountDeviceApprove(CloudAccountDeviceApproveRequest value) =>
      $_setField(24, value);
  @$pb.TagNumber(24)
  $core.bool hasCloudAccountDeviceApprove() => $_has(21);
  @$pb.TagNumber(24)
  void clearCloudAccountDeviceApprove() => $_clearField(24);
  @$pb.TagNumber(24)
  CloudAccountDeviceApproveRequest ensureCloudAccountDeviceApprove() =>
      $_ensure(21);
}

class OpenSessionResult extends $pb.GeneratedMessage {
  factory OpenSessionResult({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    $fixnum.Int64? sessionHandle,
    $0.EndpointSessionStamp? session,
    $0.ApiError? error,
    ConnectionSnapshot? connection,
  }) {
    final result = OpenSessionResult._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (sessionHandle != null) result.sessionHandle = sessionHandle;
    if (session != null) result.session = session;
    if (error != null) result.error = error;
    if (connection != null) result.connection = connection;
    return result;
  }

  OpenSessionResult._();

  factory OpenSessionResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      OpenSessionResult()..mergeFromBuffer(data, registry);
  factory OpenSessionResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      OpenSessionResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'OpenSessionResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: OpenSessionResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'sessionHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<$0.EndpointSessionStamp>(4, _omitFieldNames ? '' : 'session',
        subBuilder: $0.EndpointSessionStamp.$_createMessage)
    ..aOM<$0.ApiError>(5, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..aOM<ConnectionSnapshot>(6, _omitFieldNames ? '' : 'connection',
        subBuilder: ConnectionSnapshot.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  OpenSessionResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  OpenSessionResult copyWith(void Function(OpenSessionResult) updates) =>
      super.copyWith((message) => updates(message as OpenSessionResult))
          as OpenSessionResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use OpenSessionResult() / OpenSessionResult.new instead')
  static OpenSessionResult create() => OpenSessionResult._();
  static $pb.GeneratedMessage $_createMessage() => OpenSessionResult._();
  @$core.override
  OpenSessionResult createEmptyInstance() => OpenSessionResult._();
  @$core.pragma('dart2js:noInline')
  static OpenSessionResult getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<OpenSessionResult>(
          OpenSessionResult.$_createMessage);
  static OpenSessionResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get sessionHandle => $_getI64(2);
  @$pb.TagNumber(3)
  set sessionHandle($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasSessionHandle() => $_has(2);
  @$pb.TagNumber(3)
  void clearSessionHandle() => $_clearField(3);

  @$pb.TagNumber(4)
  $0.EndpointSessionStamp get session => $_getN(3);
  @$pb.TagNumber(4)
  set session($0.EndpointSessionStamp value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasSession() => $_has(3);
  @$pb.TagNumber(4)
  void clearSession() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.EndpointSessionStamp ensureSession() => $_ensure(3);

  @$pb.TagNumber(5)
  $0.ApiError get error => $_getN(4);
  @$pb.TagNumber(5)
  set error($0.ApiError value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasError() => $_has(4);
  @$pb.TagNumber(5)
  void clearError() => $_clearField(5);
  @$pb.TagNumber(5)
  $0.ApiError ensureError() => $_ensure(4);

  @$pb.TagNumber(6)
  ConnectionSnapshot get connection => $_getN(5);
  @$pb.TagNumber(6)
  set connection(ConnectionSnapshot value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasConnection() => $_has(5);
  @$pb.TagNumber(6)
  void clearConnection() => $_clearField(6);
  @$pb.TagNumber(6)
  ConnectionSnapshot ensureConnection() => $_ensure(5);
}

class ExecuteResult extends $pb.GeneratedMessage {
  factory ExecuteResult({
    $fixnum.Int64? operationHandle,
    $fixnum.Int64? sessionHandle,
    $2.ResultEnvelope? result,
    $0.ApiError? error,
  }) {
    final result$ = ExecuteResult._();
    if (operationHandle != null) result$.operationHandle = operationHandle;
    if (sessionHandle != null) result$.sessionHandle = sessionHandle;
    if (result != null) result$.result = result;
    if (error != null) result$.error = error;
    return result$;
  }

  ExecuteResult._();

  factory ExecuteResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ExecuteResult()..mergeFromBuffer(data, registry);
  factory ExecuteResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ExecuteResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ExecuteResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: ExecuteResult.$_createMessage)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'sessionHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<$2.ResultEnvelope>(3, _omitFieldNames ? '' : 'result',
        subBuilder: $2.ResultEnvelope.$_createMessage)
    ..aOM<$0.ApiError>(4, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ExecuteResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ExecuteResult copyWith(void Function(ExecuteResult) updates) =>
      super.copyWith((message) => updates(message as ExecuteResult))
          as ExecuteResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ExecuteResult() / ExecuteResult.new instead')
  static ExecuteResult create() => ExecuteResult._();
  static $pb.GeneratedMessage $_createMessage() => ExecuteResult._();
  @$core.override
  ExecuteResult createEmptyInstance() => ExecuteResult._();
  @$core.pragma('dart2js:noInline')
  static ExecuteResult getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ExecuteResult>(
          ExecuteResult.$_createMessage);
  static ExecuteResult? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get operationHandle => $_getI64(0);
  @$pb.TagNumber(1)
  set operationHandle($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasOperationHandle() => $_has(0);
  @$pb.TagNumber(1)
  void clearOperationHandle() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get sessionHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set sessionHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSessionHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearSessionHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $2.ResultEnvelope get result => $_getN(2);
  @$pb.TagNumber(3)
  set result($2.ResultEnvelope value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasResult() => $_has(2);
  @$pb.TagNumber(3)
  void clearResult() => $_clearField(3);
  @$pb.TagNumber(3)
  $2.ResultEnvelope ensureResult() => $_ensure(2);

  @$pb.TagNumber(4)
  $0.ApiError get error => $_getN(3);
  @$pb.TagNumber(4)
  set error($0.ApiError value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasError() => $_has(3);
  @$pb.TagNumber(4)
  void clearError() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.ApiError ensureError() => $_ensure(3);
}

class ApplicationEvent extends $pb.GeneratedMessage {
  factory ApplicationEvent({
    $fixnum.Int64? sessionHandle,
    $2.EventEnvelope? event,
  }) {
    final result = ApplicationEvent._();
    if (sessionHandle != null) result.sessionHandle = sessionHandle;
    if (event != null) result.event = event;
    return result;
  }

  ApplicationEvent._();

  factory ApplicationEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ApplicationEvent()..mergeFromBuffer(data, registry);
  factory ApplicationEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ApplicationEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ApplicationEvent',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: ApplicationEvent.$_createMessage)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'sessionHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<$2.EventEnvelope>(2, _omitFieldNames ? '' : 'event',
        subBuilder: $2.EventEnvelope.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ApplicationEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ApplicationEvent copyWith(void Function(ApplicationEvent) updates) =>
      super.copyWith((message) => updates(message as ApplicationEvent))
          as ApplicationEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ApplicationEvent() / ApplicationEvent.new instead')
  static ApplicationEvent create() => ApplicationEvent._();
  static $pb.GeneratedMessage $_createMessage() => ApplicationEvent._();
  @$core.override
  ApplicationEvent createEmptyInstance() => ApplicationEvent._();
  @$core.pragma('dart2js:noInline')
  static ApplicationEvent getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ApplicationEvent>(
          ApplicationEvent.$_createMessage);
  static ApplicationEvent? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get sessionHandle => $_getI64(0);
  @$pb.TagNumber(1)
  set sessionHandle($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSessionHandle() => $_has(0);
  @$pb.TagNumber(1)
  void clearSessionHandle() => $_clearField(1);

  @$pb.TagNumber(2)
  $2.EventEnvelope get event => $_getN(1);
  @$pb.TagNumber(2)
  set event($2.EventEnvelope value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasEvent() => $_has(1);
  @$pb.TagNumber(2)
  void clearEvent() => $_clearField(2);
  @$pb.TagNumber(2)
  $2.EventEnvelope ensureEvent() => $_ensure(1);
}

class OpenResourceStreamRequest extends $pb.GeneratedMessage {
  factory OpenResourceStreamRequest({
    $0.ResourceHandle? resource,
    $fixnum.Int64? initialUploadOffset,
  }) {
    final result = OpenResourceStreamRequest._();
    if (resource != null) result.resource = resource;
    if (initialUploadOffset != null)
      result.initialUploadOffset = initialUploadOffset;
    return result;
  }

  OpenResourceStreamRequest._();

  factory OpenResourceStreamRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      OpenResourceStreamRequest()..mergeFromBuffer(data, registry);
  factory OpenResourceStreamRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      OpenResourceStreamRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'OpenResourceStreamRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: OpenResourceStreamRequest.$_createMessage)
    ..aOM<$0.ResourceHandle>(1, _omitFieldNames ? '' : 'resource',
        subBuilder: $0.ResourceHandle.$_createMessage)
    ..aInt64(2, _omitFieldNames ? '' : 'initialUploadOffset')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  OpenResourceStreamRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  OpenResourceStreamRequest copyWith(
          void Function(OpenResourceStreamRequest) updates) =>
      super.copyWith((message) => updates(message as OpenResourceStreamRequest))
          as OpenResourceStreamRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use OpenResourceStreamRequest() / OpenResourceStreamRequest.new instead')
  static OpenResourceStreamRequest create() => OpenResourceStreamRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      OpenResourceStreamRequest._();
  @$core.override
  OpenResourceStreamRequest createEmptyInstance() =>
      OpenResourceStreamRequest._();
  @$core.pragma('dart2js:noInline')
  static OpenResourceStreamRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<OpenResourceStreamRequest>(
          OpenResourceStreamRequest.$_createMessage);
  static OpenResourceStreamRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $0.ResourceHandle get resource => $_getN(0);
  @$pb.TagNumber(1)
  set resource($0.ResourceHandle value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasResource() => $_has(0);
  @$pb.TagNumber(1)
  void clearResource() => $_clearField(1);
  @$pb.TagNumber(1)
  $0.ResourceHandle ensureResource() => $_ensure(0);

  @$pb.TagNumber(2)
  $fixnum.Int64 get initialUploadOffset => $_getI64(1);
  @$pb.TagNumber(2)
  set initialUploadOffset($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasInitialUploadOffset() => $_has(1);
  @$pb.TagNumber(2)
  void clearInitialUploadOffset() => $_clearField(2);
}

class ResourceStreamFrame extends $pb.GeneratedMessage {
  factory ResourceStreamFrame({
    $fixnum.Int64? streamHandle,
    ResourceStreamFrameType? type,
    $core.List<$core.int>? payload,
  }) {
    final result = ResourceStreamFrame._();
    if (streamHandle != null) result.streamHandle = streamHandle;
    if (type != null) result.type = type;
    if (payload != null) result.payload = payload;
    return result;
  }

  ResourceStreamFrame._();

  factory ResourceStreamFrame.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResourceStreamFrame()..mergeFromBuffer(data, registry);
  factory ResourceStreamFrame.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResourceStreamFrame()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ResourceStreamFrame',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: ResourceStreamFrame.$_createMessage)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'streamHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aE<ResourceStreamFrameType>(2, _omitFieldNames ? '' : 'type',
        enumValues: ResourceStreamFrameType.values)
    ..a<$core.List<$core.int>>(
        3, _omitFieldNames ? '' : 'payload', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResourceStreamFrame clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResourceStreamFrame copyWith(void Function(ResourceStreamFrame) updates) =>
      super.copyWith((message) => updates(message as ResourceStreamFrame))
          as ResourceStreamFrame;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use ResourceStreamFrame() / ResourceStreamFrame.new instead')
  static ResourceStreamFrame create() => ResourceStreamFrame._();
  static $pb.GeneratedMessage $_createMessage() => ResourceStreamFrame._();
  @$core.override
  ResourceStreamFrame createEmptyInstance() => ResourceStreamFrame._();
  @$core.pragma('dart2js:noInline')
  static ResourceStreamFrame getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ResourceStreamFrame>(
          ResourceStreamFrame.$_createMessage);
  static ResourceStreamFrame? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get streamHandle => $_getI64(0);
  @$pb.TagNumber(1)
  set streamHandle($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasStreamHandle() => $_has(0);
  @$pb.TagNumber(1)
  void clearStreamHandle() => $_clearField(1);

  @$pb.TagNumber(2)
  ResourceStreamFrameType get type => $_getN(1);
  @$pb.TagNumber(2)
  set type(ResourceStreamFrameType value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasType() => $_has(1);
  @$pb.TagNumber(2)
  void clearType() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.List<$core.int> get payload => $_getN(2);
  @$pb.TagNumber(3)
  set payload($core.List<$core.int> value) => $_setBytes(2, value);
  @$pb.TagNumber(3)
  $core.bool hasPayload() => $_has(2);
  @$pb.TagNumber(3)
  void clearPayload() => $_clearField(3);
}

class ResourceStreamClosedEvent extends $pb.GeneratedMessage {
  factory ResourceStreamClosedEvent({
    $fixnum.Int64? streamHandle,
    $0.ApiError? error,
  }) {
    final result = ResourceStreamClosedEvent._();
    if (streamHandle != null) result.streamHandle = streamHandle;
    if (error != null) result.error = error;
    return result;
  }

  ResourceStreamClosedEvent._();

  factory ResourceStreamClosedEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResourceStreamClosedEvent()..mergeFromBuffer(data, registry);
  factory ResourceStreamClosedEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResourceStreamClosedEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ResourceStreamClosedEvent',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: ResourceStreamClosedEvent.$_createMessage)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'streamHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<$0.ApiError>(2, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResourceStreamClosedEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResourceStreamClosedEvent copyWith(
          void Function(ResourceStreamClosedEvent) updates) =>
      super.copyWith((message) => updates(message as ResourceStreamClosedEvent))
          as ResourceStreamClosedEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ResourceStreamClosedEvent() / ResourceStreamClosedEvent.new instead')
  static ResourceStreamClosedEvent create() => ResourceStreamClosedEvent._();
  static $pb.GeneratedMessage $_createMessage() =>
      ResourceStreamClosedEvent._();
  @$core.override
  ResourceStreamClosedEvent createEmptyInstance() =>
      ResourceStreamClosedEvent._();
  @$core.pragma('dart2js:noInline')
  static ResourceStreamClosedEvent getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ResourceStreamClosedEvent>(
          ResourceStreamClosedEvent.$_createMessage);
  static ResourceStreamClosedEvent? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get streamHandle => $_getI64(0);
  @$pb.TagNumber(1)
  set streamHandle($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasStreamHandle() => $_has(0);
  @$pb.TagNumber(1)
  void clearStreamHandle() => $_clearField(1);

  @$pb.TagNumber(2)
  $0.ApiError get error => $_getN(1);
  @$pb.TagNumber(2)
  set error($0.ApiError value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasError() => $_has(1);
  @$pb.TagNumber(2)
  void clearError() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.ApiError ensureError() => $_ensure(1);
}

class SessionClosedEvent extends $pb.GeneratedMessage {
  factory SessionClosedEvent({
    $fixnum.Int64? sessionHandle,
    $0.EndpointSessionStamp? session,
    $0.ApiError? error,
  }) {
    final result = SessionClosedEvent._();
    if (sessionHandle != null) result.sessionHandle = sessionHandle;
    if (session != null) result.session = session;
    if (error != null) result.error = error;
    return result;
  }

  SessionClosedEvent._();

  factory SessionClosedEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SessionClosedEvent()..mergeFromBuffer(data, registry);
  factory SessionClosedEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SessionClosedEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SessionClosedEvent',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: SessionClosedEvent.$_createMessage)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'sessionHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<$0.EndpointSessionStamp>(2, _omitFieldNames ? '' : 'session',
        subBuilder: $0.EndpointSessionStamp.$_createMessage)
    ..aOM<$0.ApiError>(3, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SessionClosedEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SessionClosedEvent copyWith(void Function(SessionClosedEvent) updates) =>
      super.copyWith((message) => updates(message as SessionClosedEvent))
          as SessionClosedEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SessionClosedEvent() / SessionClosedEvent.new instead')
  static SessionClosedEvent create() => SessionClosedEvent._();
  static $pb.GeneratedMessage $_createMessage() => SessionClosedEvent._();
  @$core.override
  SessionClosedEvent createEmptyInstance() => SessionClosedEvent._();
  @$core.pragma('dart2js:noInline')
  static SessionClosedEvent getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SessionClosedEvent>(
          SessionClosedEvent.$_createMessage);
  static SessionClosedEvent? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get sessionHandle => $_getI64(0);
  @$pb.TagNumber(1)
  set sessionHandle($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSessionHandle() => $_has(0);
  @$pb.TagNumber(1)
  void clearSessionHandle() => $_clearField(1);

  @$pb.TagNumber(2)
  $0.EndpointSessionStamp get session => $_getN(1);
  @$pb.TagNumber(2)
  set session($0.EndpointSessionStamp value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasSession() => $_has(1);
  @$pb.TagNumber(2)
  void clearSession() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.EndpointSessionStamp ensureSession() => $_ensure(1);

  @$pb.TagNumber(3)
  $0.ApiError get error => $_getN(2);
  @$pb.TagNumber(3)
  set error($0.ApiError value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasError() => $_has(2);
  @$pb.TagNumber(3)
  void clearError() => $_clearField(3);
  @$pb.TagNumber(3)
  $0.ApiError ensureError() => $_ensure(2);
}

/// EndpointConnectionEvent forwards the Go-owned lifecycle for one OpenSession
/// operation. Policy intent is deliberately absent; observed_path is populated
/// only when the runtime has selected a ready transport.
class EndpointConnectionEvent extends $pb.GeneratedMessage {
  factory EndpointConnectionEvent({
    $core.String? requestId,
    $fixnum.Int64? operationHandle,
    $core.String? endpointId,
    $0.EndpointSessionStamp? session,
    EndpointConnectionPhase? phase,
    ConnectionObservedPath? observedPath,
    $core.String? routeSelectionReason,
    $0.ApiError? error,
    ConnectionRouteKind? attemptedRouteKind,
    $core.String? connectionStage,
  }) {
    final result = EndpointConnectionEvent._();
    if (requestId != null) result.requestId = requestId;
    if (operationHandle != null) result.operationHandle = operationHandle;
    if (endpointId != null) result.endpointId = endpointId;
    if (session != null) result.session = session;
    if (phase != null) result.phase = phase;
    if (observedPath != null) result.observedPath = observedPath;
    if (routeSelectionReason != null)
      result.routeSelectionReason = routeSelectionReason;
    if (error != null) result.error = error;
    if (attemptedRouteKind != null)
      result.attemptedRouteKind = attemptedRouteKind;
    if (connectionStage != null) result.connectionStage = connectionStage;
    return result;
  }

  EndpointConnectionEvent._();

  factory EndpointConnectionEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointConnectionEvent()..mergeFromBuffer(data, registry);
  factory EndpointConnectionEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointConnectionEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EndpointConnectionEvent',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EndpointConnectionEvent.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'operationHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(3, _omitFieldNames ? '' : 'endpointId')
    ..aOM<$0.EndpointSessionStamp>(4, _omitFieldNames ? '' : 'session',
        subBuilder: $0.EndpointSessionStamp.$_createMessage)
    ..aE<EndpointConnectionPhase>(5, _omitFieldNames ? '' : 'phase',
        enumValues: EndpointConnectionPhase.values)
    ..aE<ConnectionObservedPath>(6, _omitFieldNames ? '' : 'observedPath',
        enumValues: ConnectionObservedPath.values)
    ..aOS(7, _omitFieldNames ? '' : 'routeSelectionReason')
    ..aOM<$0.ApiError>(8, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..aE<ConnectionRouteKind>(9, _omitFieldNames ? '' : 'attemptedRouteKind',
        enumValues: ConnectionRouteKind.values)
    ..aOS(10, _omitFieldNames ? '' : 'connectionStage')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointConnectionEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointConnectionEvent copyWith(
          void Function(EndpointConnectionEvent) updates) =>
      super.copyWith((message) => updates(message as EndpointConnectionEvent))
          as EndpointConnectionEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EndpointConnectionEvent() / EndpointConnectionEvent.new instead')
  static EndpointConnectionEvent create() => EndpointConnectionEvent._();
  static $pb.GeneratedMessage $_createMessage() => EndpointConnectionEvent._();
  @$core.override
  EndpointConnectionEvent createEmptyInstance() => EndpointConnectionEvent._();
  @$core.pragma('dart2js:noInline')
  static EndpointConnectionEvent getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EndpointConnectionEvent>(
          EndpointConnectionEvent.$_createMessage);
  static EndpointConnectionEvent? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get operationHandle => $_getI64(1);
  @$pb.TagNumber(2)
  set operationHandle($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOperationHandle() => $_has(1);
  @$pb.TagNumber(2)
  void clearOperationHandle() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get endpointId => $_getSZ(2);
  @$pb.TagNumber(3)
  set endpointId($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasEndpointId() => $_has(2);
  @$pb.TagNumber(3)
  void clearEndpointId() => $_clearField(3);

  @$pb.TagNumber(4)
  $0.EndpointSessionStamp get session => $_getN(3);
  @$pb.TagNumber(4)
  set session($0.EndpointSessionStamp value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasSession() => $_has(3);
  @$pb.TagNumber(4)
  void clearSession() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.EndpointSessionStamp ensureSession() => $_ensure(3);

  @$pb.TagNumber(5)
  EndpointConnectionPhase get phase => $_getN(4);
  @$pb.TagNumber(5)
  set phase(EndpointConnectionPhase value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasPhase() => $_has(4);
  @$pb.TagNumber(5)
  void clearPhase() => $_clearField(5);

  @$pb.TagNumber(6)
  ConnectionObservedPath get observedPath => $_getN(5);
  @$pb.TagNumber(6)
  set observedPath(ConnectionObservedPath value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasObservedPath() => $_has(5);
  @$pb.TagNumber(6)
  void clearObservedPath() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get routeSelectionReason => $_getSZ(6);
  @$pb.TagNumber(7)
  set routeSelectionReason($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasRouteSelectionReason() => $_has(6);
  @$pb.TagNumber(7)
  void clearRouteSelectionReason() => $_clearField(7);

  @$pb.TagNumber(8)
  $0.ApiError get error => $_getN(7);
  @$pb.TagNumber(8)
  set error($0.ApiError value) => $_setField(8, value);
  @$pb.TagNumber(8)
  $core.bool hasError() => $_has(7);
  @$pb.TagNumber(8)
  void clearError() => $_clearField(8);
  @$pb.TagNumber(8)
  $0.ApiError ensureError() => $_ensure(7);

  /// attempted_route_kind identifies the concrete route whose live stage is
  /// being reported. It may differ between adjacent events in an AUTO race.
  @$pb.TagNumber(9)
  ConnectionRouteKind get attemptedRouteKind => $_getN(8);
  @$pb.TagNumber(9)
  set attemptedRouteKind(ConnectionRouteKind value) => $_setField(9, value);
  @$pb.TagNumber(9)
  $core.bool hasAttemptedRouteKind() => $_has(8);
  @$pb.TagNumber(9)
  void clearAttemptedRouteKind() => $_clearField(9);

  /// connection_stage is a stable runtime stage identifier. Display text and
  /// localization remain owned by the client UI.
  @$pb.TagNumber(10)
  $core.String get connectionStage => $_getSZ(9);
  @$pb.TagNumber(10)
  set connectionStage($core.String value) => $_setString(9, value);
  @$pb.TagNumber(10)
  $core.bool hasConnectionStage() => $_has(9);
  @$pb.TagNumber(10)
  void clearConnectionStage() => $_clearField(10);
}

enum EventEnvelope_Event {
  openSession,
  execute,
  application,
  sessionClosed,
  importPairing,
  deleteCredential,
  resourceStreamFrame,
  resourceStreamClosed,
  endpointRegistryGet,
  endpointUpsert,
  endpointDelete,
  sshCredentialProvision,
  connectionPolicyGet,
  connectionPolicyApply,
  connectionSnapshotGet,
  sessionInvalidate,
  endpointConnection,
  endpointDisconnect,
  endpointCloudPresenceGet,
  browserProxyListen,
  cloudAccountStatusGet,
  cloudAccountLoginStart,
  cloudAccountLoginPoll,
  cloudAccountLogout,
  cloudAccountDevicesSync,
  selfRelayConfigGet,
  selfRelayConfigSet,
  cloudAccountPasswordLogin,
  cloudAccountDeviceApprove,
  notSet
}

class EventEnvelope extends $pb.GeneratedMessage {
  factory EventEnvelope({
    $core.int? abiVersion,
    $fixnum.Int64? sequence,
    OpenSessionResult? openSession,
    ExecuteResult? execute,
    ApplicationEvent? application,
    SessionClosedEvent? sessionClosed,
    ImportPairingResult? importPairing,
    DeleteCredentialResult? deleteCredential,
    ResourceStreamFrame? resourceStreamFrame,
    ResourceStreamClosedEvent? resourceStreamClosed,
    EndpointRegistryGetResult? endpointRegistryGet,
    EndpointUpsertResult? endpointUpsert,
    EndpointDeleteResult? endpointDelete,
    SSHCredentialProvisionResult? sshCredentialProvision,
    ConnectionPolicyGetResult? connectionPolicyGet,
    ConnectionPolicyApplyResult? connectionPolicyApply,
    ConnectionSnapshotGetResult? connectionSnapshotGet,
    SessionInvalidateResult? sessionInvalidate,
    EndpointConnectionEvent? endpointConnection,
    EndpointDisconnectResult? endpointDisconnect,
    EndpointCloudPresenceGetResult? endpointCloudPresenceGet,
    BrowserProxyListenResult? browserProxyListen,
    CloudAccountStatusResult? cloudAccountStatusGet,
    CloudAccountLoginStartResult? cloudAccountLoginStart,
    CloudAccountLoginPollResult? cloudAccountLoginPoll,
    CloudAccountLogoutResult? cloudAccountLogout,
    CloudAccountDevicesSyncResult? cloudAccountDevicesSync,
    SelfRelayConfigResult? selfRelayConfigGet,
    SelfRelayConfigResult? selfRelayConfigSet,
    CloudAccountPasswordLoginResult? cloudAccountPasswordLogin,
    CloudAccountDeviceApproveResult? cloudAccountDeviceApprove,
  }) {
    final result = EventEnvelope._();
    if (abiVersion != null) result.abiVersion = abiVersion;
    if (sequence != null) result.sequence = sequence;
    if (openSession != null) result.openSession = openSession;
    if (execute != null) result.execute = execute;
    if (application != null) result.application = application;
    if (sessionClosed != null) result.sessionClosed = sessionClosed;
    if (importPairing != null) result.importPairing = importPairing;
    if (deleteCredential != null) result.deleteCredential = deleteCredential;
    if (resourceStreamFrame != null)
      result.resourceStreamFrame = resourceStreamFrame;
    if (resourceStreamClosed != null)
      result.resourceStreamClosed = resourceStreamClosed;
    if (endpointRegistryGet != null)
      result.endpointRegistryGet = endpointRegistryGet;
    if (endpointUpsert != null) result.endpointUpsert = endpointUpsert;
    if (endpointDelete != null) result.endpointDelete = endpointDelete;
    if (sshCredentialProvision != null)
      result.sshCredentialProvision = sshCredentialProvision;
    if (connectionPolicyGet != null)
      result.connectionPolicyGet = connectionPolicyGet;
    if (connectionPolicyApply != null)
      result.connectionPolicyApply = connectionPolicyApply;
    if (connectionSnapshotGet != null)
      result.connectionSnapshotGet = connectionSnapshotGet;
    if (sessionInvalidate != null) result.sessionInvalidate = sessionInvalidate;
    if (endpointConnection != null)
      result.endpointConnection = endpointConnection;
    if (endpointDisconnect != null)
      result.endpointDisconnect = endpointDisconnect;
    if (endpointCloudPresenceGet != null)
      result.endpointCloudPresenceGet = endpointCloudPresenceGet;
    if (browserProxyListen != null)
      result.browserProxyListen = browserProxyListen;
    if (cloudAccountStatusGet != null)
      result.cloudAccountStatusGet = cloudAccountStatusGet;
    if (cloudAccountLoginStart != null)
      result.cloudAccountLoginStart = cloudAccountLoginStart;
    if (cloudAccountLoginPoll != null)
      result.cloudAccountLoginPoll = cloudAccountLoginPoll;
    if (cloudAccountLogout != null)
      result.cloudAccountLogout = cloudAccountLogout;
    if (cloudAccountDevicesSync != null)
      result.cloudAccountDevicesSync = cloudAccountDevicesSync;
    if (selfRelayConfigGet != null)
      result.selfRelayConfigGet = selfRelayConfigGet;
    if (selfRelayConfigSet != null)
      result.selfRelayConfigSet = selfRelayConfigSet;
    if (cloudAccountPasswordLogin != null)
      result.cloudAccountPasswordLogin = cloudAccountPasswordLogin;
    if (cloudAccountDeviceApprove != null)
      result.cloudAccountDeviceApprove = cloudAccountDeviceApprove;
    return result;
  }

  EventEnvelope._();

  factory EventEnvelope.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EventEnvelope()..mergeFromBuffer(data, registry);
  factory EventEnvelope.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EventEnvelope()..mergeFromJson(json, registry);

  static const $core.Map<$core.int, EventEnvelope_Event>
      _EventEnvelope_EventByTag = {
    10: EventEnvelope_Event.openSession,
    11: EventEnvelope_Event.execute,
    12: EventEnvelope_Event.application,
    13: EventEnvelope_Event.sessionClosed,
    14: EventEnvelope_Event.importPairing,
    15: EventEnvelope_Event.deleteCredential,
    16: EventEnvelope_Event.resourceStreamFrame,
    17: EventEnvelope_Event.resourceStreamClosed,
    18: EventEnvelope_Event.endpointRegistryGet,
    19: EventEnvelope_Event.endpointUpsert,
    20: EventEnvelope_Event.endpointDelete,
    23: EventEnvelope_Event.sshCredentialProvision,
    24: EventEnvelope_Event.connectionPolicyGet,
    25: EventEnvelope_Event.connectionPolicyApply,
    26: EventEnvelope_Event.connectionSnapshotGet,
    27: EventEnvelope_Event.sessionInvalidate,
    28: EventEnvelope_Event.endpointConnection,
    29: EventEnvelope_Event.endpointDisconnect,
    30: EventEnvelope_Event.endpointCloudPresenceGet,
    31: EventEnvelope_Event.browserProxyListen,
    32: EventEnvelope_Event.cloudAccountStatusGet,
    33: EventEnvelope_Event.cloudAccountLoginStart,
    34: EventEnvelope_Event.cloudAccountLoginPoll,
    35: EventEnvelope_Event.cloudAccountLogout,
    36: EventEnvelope_Event.cloudAccountDevicesSync,
    37: EventEnvelope_Event.selfRelayConfigGet,
    38: EventEnvelope_Event.selfRelayConfigSet,
    39: EventEnvelope_Event.cloudAccountPasswordLogin,
    40: EventEnvelope_Event.cloudAccountDeviceApprove,
    0: EventEnvelope_Event.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EventEnvelope',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EventEnvelope.$_createMessage)
    ..oo(0, [
      10,
      11,
      12,
      13,
      14,
      15,
      16,
      17,
      18,
      19,
      20,
      23,
      24,
      25,
      26,
      27,
      28,
      29,
      30,
      31,
      32,
      33,
      34,
      35,
      36,
      37,
      38,
      39,
      40
    ])
    ..aI(1, _omitFieldNames ? '' : 'abiVersion', fieldType: $pb.PbFieldType.OU3)
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'sequence', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<OpenSessionResult>(10, _omitFieldNames ? '' : 'openSession',
        subBuilder: OpenSessionResult.$_createMessage)
    ..aOM<ExecuteResult>(11, _omitFieldNames ? '' : 'execute',
        subBuilder: ExecuteResult.$_createMessage)
    ..aOM<ApplicationEvent>(12, _omitFieldNames ? '' : 'application',
        subBuilder: ApplicationEvent.$_createMessage)
    ..aOM<SessionClosedEvent>(13, _omitFieldNames ? '' : 'sessionClosed',
        subBuilder: SessionClosedEvent.$_createMessage)
    ..aOM<ImportPairingResult>(14, _omitFieldNames ? '' : 'importPairing',
        subBuilder: ImportPairingResult.$_createMessage)
    ..aOM<DeleteCredentialResult>(15, _omitFieldNames ? '' : 'deleteCredential',
        subBuilder: DeleteCredentialResult.$_createMessage)
    ..aOM<ResourceStreamFrame>(16, _omitFieldNames ? '' : 'resourceStreamFrame',
        subBuilder: ResourceStreamFrame.$_createMessage)
    ..aOM<ResourceStreamClosedEvent>(
        17, _omitFieldNames ? '' : 'resourceStreamClosed',
        subBuilder: ResourceStreamClosedEvent.$_createMessage)
    ..aOM<EndpointRegistryGetResult>(
        18, _omitFieldNames ? '' : 'endpointRegistryGet',
        subBuilder: EndpointRegistryGetResult.$_createMessage)
    ..aOM<EndpointUpsertResult>(19, _omitFieldNames ? '' : 'endpointUpsert',
        subBuilder: EndpointUpsertResult.$_createMessage)
    ..aOM<EndpointDeleteResult>(20, _omitFieldNames ? '' : 'endpointDelete',
        subBuilder: EndpointDeleteResult.$_createMessage)
    ..aOM<SSHCredentialProvisionResult>(
        23, _omitFieldNames ? '' : 'sshCredentialProvision',
        subBuilder: SSHCredentialProvisionResult.$_createMessage)
    ..aOM<ConnectionPolicyGetResult>(
        24, _omitFieldNames ? '' : 'connectionPolicyGet',
        subBuilder: ConnectionPolicyGetResult.$_createMessage)
    ..aOM<ConnectionPolicyApplyResult>(
        25, _omitFieldNames ? '' : 'connectionPolicyApply',
        subBuilder: ConnectionPolicyApplyResult.$_createMessage)
    ..aOM<ConnectionSnapshotGetResult>(
        26, _omitFieldNames ? '' : 'connectionSnapshotGet',
        subBuilder: ConnectionSnapshotGetResult.$_createMessage)
    ..aOM<SessionInvalidateResult>(
        27, _omitFieldNames ? '' : 'sessionInvalidate',
        subBuilder: SessionInvalidateResult.$_createMessage)
    ..aOM<EndpointConnectionEvent>(
        28, _omitFieldNames ? '' : 'endpointConnection',
        subBuilder: EndpointConnectionEvent.$_createMessage)
    ..aOM<EndpointDisconnectResult>(
        29, _omitFieldNames ? '' : 'endpointDisconnect',
        subBuilder: EndpointDisconnectResult.$_createMessage)
    ..aOM<EndpointCloudPresenceGetResult>(
        30, _omitFieldNames ? '' : 'endpointCloudPresenceGet',
        subBuilder: EndpointCloudPresenceGetResult.$_createMessage)
    ..aOM<BrowserProxyListenResult>(
        31, _omitFieldNames ? '' : 'browserProxyListen',
        subBuilder: BrowserProxyListenResult.$_createMessage)
    ..aOM<CloudAccountStatusResult>(
        32, _omitFieldNames ? '' : 'cloudAccountStatusGet',
        subBuilder: CloudAccountStatusResult.$_createMessage)
    ..aOM<CloudAccountLoginStartResult>(
        33, _omitFieldNames ? '' : 'cloudAccountLoginStart',
        subBuilder: CloudAccountLoginStartResult.$_createMessage)
    ..aOM<CloudAccountLoginPollResult>(
        34, _omitFieldNames ? '' : 'cloudAccountLoginPoll',
        subBuilder: CloudAccountLoginPollResult.$_createMessage)
    ..aOM<CloudAccountLogoutResult>(
        35, _omitFieldNames ? '' : 'cloudAccountLogout',
        subBuilder: CloudAccountLogoutResult.$_createMessage)
    ..aOM<CloudAccountDevicesSyncResult>(
        36, _omitFieldNames ? '' : 'cloudAccountDevicesSync',
        subBuilder: CloudAccountDevicesSyncResult.$_createMessage)
    ..aOM<SelfRelayConfigResult>(
        37, _omitFieldNames ? '' : 'selfRelayConfigGet',
        subBuilder: SelfRelayConfigResult.$_createMessage)
    ..aOM<SelfRelayConfigResult>(
        38, _omitFieldNames ? '' : 'selfRelayConfigSet',
        subBuilder: SelfRelayConfigResult.$_createMessage)
    ..aOM<CloudAccountPasswordLoginResult>(
        39, _omitFieldNames ? '' : 'cloudAccountPasswordLogin',
        subBuilder: CloudAccountPasswordLoginResult.$_createMessage)
    ..aOM<CloudAccountDeviceApproveResult>(
        40, _omitFieldNames ? '' : 'cloudAccountDeviceApprove',
        subBuilder: CloudAccountDeviceApproveResult.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EventEnvelope clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EventEnvelope copyWith(void Function(EventEnvelope) updates) =>
      super.copyWith((message) => updates(message as EventEnvelope))
          as EventEnvelope;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use EventEnvelope() / EventEnvelope.new instead')
  static EventEnvelope create() => EventEnvelope._();
  static $pb.GeneratedMessage $_createMessage() => EventEnvelope._();
  @$core.override
  EventEnvelope createEmptyInstance() => EventEnvelope._();
  @$core.pragma('dart2js:noInline')
  static EventEnvelope getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<EventEnvelope>(
          EventEnvelope.$_createMessage);
  static EventEnvelope? _defaultInstance;

  @$pb.TagNumber(10)
  @$pb.TagNumber(11)
  @$pb.TagNumber(12)
  @$pb.TagNumber(13)
  @$pb.TagNumber(14)
  @$pb.TagNumber(15)
  @$pb.TagNumber(16)
  @$pb.TagNumber(17)
  @$pb.TagNumber(18)
  @$pb.TagNumber(19)
  @$pb.TagNumber(20)
  @$pb.TagNumber(23)
  @$pb.TagNumber(24)
  @$pb.TagNumber(25)
  @$pb.TagNumber(26)
  @$pb.TagNumber(27)
  @$pb.TagNumber(28)
  @$pb.TagNumber(29)
  @$pb.TagNumber(30)
  @$pb.TagNumber(31)
  @$pb.TagNumber(32)
  @$pb.TagNumber(33)
  @$pb.TagNumber(34)
  @$pb.TagNumber(35)
  @$pb.TagNumber(36)
  @$pb.TagNumber(37)
  @$pb.TagNumber(38)
  @$pb.TagNumber(39)
  @$pb.TagNumber(40)
  EventEnvelope_Event whichEvent() =>
      _EventEnvelope_EventByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(10)
  @$pb.TagNumber(11)
  @$pb.TagNumber(12)
  @$pb.TagNumber(13)
  @$pb.TagNumber(14)
  @$pb.TagNumber(15)
  @$pb.TagNumber(16)
  @$pb.TagNumber(17)
  @$pb.TagNumber(18)
  @$pb.TagNumber(19)
  @$pb.TagNumber(20)
  @$pb.TagNumber(23)
  @$pb.TagNumber(24)
  @$pb.TagNumber(25)
  @$pb.TagNumber(26)
  @$pb.TagNumber(27)
  @$pb.TagNumber(28)
  @$pb.TagNumber(29)
  @$pb.TagNumber(30)
  @$pb.TagNumber(31)
  @$pb.TagNumber(32)
  @$pb.TagNumber(33)
  @$pb.TagNumber(34)
  @$pb.TagNumber(35)
  @$pb.TagNumber(36)
  @$pb.TagNumber(37)
  @$pb.TagNumber(38)
  @$pb.TagNumber(39)
  @$pb.TagNumber(40)
  void clearEvent() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  $core.int get abiVersion => $_getIZ(0);
  @$pb.TagNumber(1)
  set abiVersion($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasAbiVersion() => $_has(0);
  @$pb.TagNumber(1)
  void clearAbiVersion() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get sequence => $_getI64(1);
  @$pb.TagNumber(2)
  set sequence($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSequence() => $_has(1);
  @$pb.TagNumber(2)
  void clearSequence() => $_clearField(2);

  @$pb.TagNumber(10)
  OpenSessionResult get openSession => $_getN(2);
  @$pb.TagNumber(10)
  set openSession(OpenSessionResult value) => $_setField(10, value);
  @$pb.TagNumber(10)
  $core.bool hasOpenSession() => $_has(2);
  @$pb.TagNumber(10)
  void clearOpenSession() => $_clearField(10);
  @$pb.TagNumber(10)
  OpenSessionResult ensureOpenSession() => $_ensure(2);

  @$pb.TagNumber(11)
  ExecuteResult get execute => $_getN(3);
  @$pb.TagNumber(11)
  set execute(ExecuteResult value) => $_setField(11, value);
  @$pb.TagNumber(11)
  $core.bool hasExecute() => $_has(3);
  @$pb.TagNumber(11)
  void clearExecute() => $_clearField(11);
  @$pb.TagNumber(11)
  ExecuteResult ensureExecute() => $_ensure(3);

  @$pb.TagNumber(12)
  ApplicationEvent get application => $_getN(4);
  @$pb.TagNumber(12)
  set application(ApplicationEvent value) => $_setField(12, value);
  @$pb.TagNumber(12)
  $core.bool hasApplication() => $_has(4);
  @$pb.TagNumber(12)
  void clearApplication() => $_clearField(12);
  @$pb.TagNumber(12)
  ApplicationEvent ensureApplication() => $_ensure(4);

  @$pb.TagNumber(13)
  SessionClosedEvent get sessionClosed => $_getN(5);
  @$pb.TagNumber(13)
  set sessionClosed(SessionClosedEvent value) => $_setField(13, value);
  @$pb.TagNumber(13)
  $core.bool hasSessionClosed() => $_has(5);
  @$pb.TagNumber(13)
  void clearSessionClosed() => $_clearField(13);
  @$pb.TagNumber(13)
  SessionClosedEvent ensureSessionClosed() => $_ensure(5);

  @$pb.TagNumber(14)
  ImportPairingResult get importPairing => $_getN(6);
  @$pb.TagNumber(14)
  set importPairing(ImportPairingResult value) => $_setField(14, value);
  @$pb.TagNumber(14)
  $core.bool hasImportPairing() => $_has(6);
  @$pb.TagNumber(14)
  void clearImportPairing() => $_clearField(14);
  @$pb.TagNumber(14)
  ImportPairingResult ensureImportPairing() => $_ensure(6);

  @$pb.TagNumber(15)
  DeleteCredentialResult get deleteCredential => $_getN(7);
  @$pb.TagNumber(15)
  set deleteCredential(DeleteCredentialResult value) => $_setField(15, value);
  @$pb.TagNumber(15)
  $core.bool hasDeleteCredential() => $_has(7);
  @$pb.TagNumber(15)
  void clearDeleteCredential() => $_clearField(15);
  @$pb.TagNumber(15)
  DeleteCredentialResult ensureDeleteCredential() => $_ensure(7);

  @$pb.TagNumber(16)
  ResourceStreamFrame get resourceStreamFrame => $_getN(8);
  @$pb.TagNumber(16)
  set resourceStreamFrame(ResourceStreamFrame value) => $_setField(16, value);
  @$pb.TagNumber(16)
  $core.bool hasResourceStreamFrame() => $_has(8);
  @$pb.TagNumber(16)
  void clearResourceStreamFrame() => $_clearField(16);
  @$pb.TagNumber(16)
  ResourceStreamFrame ensureResourceStreamFrame() => $_ensure(8);

  @$pb.TagNumber(17)
  ResourceStreamClosedEvent get resourceStreamClosed => $_getN(9);
  @$pb.TagNumber(17)
  set resourceStreamClosed(ResourceStreamClosedEvent value) =>
      $_setField(17, value);
  @$pb.TagNumber(17)
  $core.bool hasResourceStreamClosed() => $_has(9);
  @$pb.TagNumber(17)
  void clearResourceStreamClosed() => $_clearField(17);
  @$pb.TagNumber(17)
  ResourceStreamClosedEvent ensureResourceStreamClosed() => $_ensure(9);

  @$pb.TagNumber(18)
  EndpointRegistryGetResult get endpointRegistryGet => $_getN(10);
  @$pb.TagNumber(18)
  set endpointRegistryGet(EndpointRegistryGetResult value) =>
      $_setField(18, value);
  @$pb.TagNumber(18)
  $core.bool hasEndpointRegistryGet() => $_has(10);
  @$pb.TagNumber(18)
  void clearEndpointRegistryGet() => $_clearField(18);
  @$pb.TagNumber(18)
  EndpointRegistryGetResult ensureEndpointRegistryGet() => $_ensure(10);

  @$pb.TagNumber(19)
  EndpointUpsertResult get endpointUpsert => $_getN(11);
  @$pb.TagNumber(19)
  set endpointUpsert(EndpointUpsertResult value) => $_setField(19, value);
  @$pb.TagNumber(19)
  $core.bool hasEndpointUpsert() => $_has(11);
  @$pb.TagNumber(19)
  void clearEndpointUpsert() => $_clearField(19);
  @$pb.TagNumber(19)
  EndpointUpsertResult ensureEndpointUpsert() => $_ensure(11);

  @$pb.TagNumber(20)
  EndpointDeleteResult get endpointDelete => $_getN(12);
  @$pb.TagNumber(20)
  set endpointDelete(EndpointDeleteResult value) => $_setField(20, value);
  @$pb.TagNumber(20)
  $core.bool hasEndpointDelete() => $_has(12);
  @$pb.TagNumber(20)
  void clearEndpointDelete() => $_clearField(20);
  @$pb.TagNumber(20)
  EndpointDeleteResult ensureEndpointDelete() => $_ensure(12);

  @$pb.TagNumber(23)
  SSHCredentialProvisionResult get sshCredentialProvision => $_getN(13);
  @$pb.TagNumber(23)
  set sshCredentialProvision(SSHCredentialProvisionResult value) =>
      $_setField(23, value);
  @$pb.TagNumber(23)
  $core.bool hasSshCredentialProvision() => $_has(13);
  @$pb.TagNumber(23)
  void clearSshCredentialProvision() => $_clearField(23);
  @$pb.TagNumber(23)
  SSHCredentialProvisionResult ensureSshCredentialProvision() => $_ensure(13);

  @$pb.TagNumber(24)
  ConnectionPolicyGetResult get connectionPolicyGet => $_getN(14);
  @$pb.TagNumber(24)
  set connectionPolicyGet(ConnectionPolicyGetResult value) =>
      $_setField(24, value);
  @$pb.TagNumber(24)
  $core.bool hasConnectionPolicyGet() => $_has(14);
  @$pb.TagNumber(24)
  void clearConnectionPolicyGet() => $_clearField(24);
  @$pb.TagNumber(24)
  ConnectionPolicyGetResult ensureConnectionPolicyGet() => $_ensure(14);

  @$pb.TagNumber(25)
  ConnectionPolicyApplyResult get connectionPolicyApply => $_getN(15);
  @$pb.TagNumber(25)
  set connectionPolicyApply(ConnectionPolicyApplyResult value) =>
      $_setField(25, value);
  @$pb.TagNumber(25)
  $core.bool hasConnectionPolicyApply() => $_has(15);
  @$pb.TagNumber(25)
  void clearConnectionPolicyApply() => $_clearField(25);
  @$pb.TagNumber(25)
  ConnectionPolicyApplyResult ensureConnectionPolicyApply() => $_ensure(15);

  @$pb.TagNumber(26)
  ConnectionSnapshotGetResult get connectionSnapshotGet => $_getN(16);
  @$pb.TagNumber(26)
  set connectionSnapshotGet(ConnectionSnapshotGetResult value) =>
      $_setField(26, value);
  @$pb.TagNumber(26)
  $core.bool hasConnectionSnapshotGet() => $_has(16);
  @$pb.TagNumber(26)
  void clearConnectionSnapshotGet() => $_clearField(26);
  @$pb.TagNumber(26)
  ConnectionSnapshotGetResult ensureConnectionSnapshotGet() => $_ensure(16);

  @$pb.TagNumber(27)
  SessionInvalidateResult get sessionInvalidate => $_getN(17);
  @$pb.TagNumber(27)
  set sessionInvalidate(SessionInvalidateResult value) => $_setField(27, value);
  @$pb.TagNumber(27)
  $core.bool hasSessionInvalidate() => $_has(17);
  @$pb.TagNumber(27)
  void clearSessionInvalidate() => $_clearField(27);
  @$pb.TagNumber(27)
  SessionInvalidateResult ensureSessionInvalidate() => $_ensure(17);

  @$pb.TagNumber(28)
  EndpointConnectionEvent get endpointConnection => $_getN(18);
  @$pb.TagNumber(28)
  set endpointConnection(EndpointConnectionEvent value) =>
      $_setField(28, value);
  @$pb.TagNumber(28)
  $core.bool hasEndpointConnection() => $_has(18);
  @$pb.TagNumber(28)
  void clearEndpointConnection() => $_clearField(28);
  @$pb.TagNumber(28)
  EndpointConnectionEvent ensureEndpointConnection() => $_ensure(18);

  @$pb.TagNumber(29)
  EndpointDisconnectResult get endpointDisconnect => $_getN(19);
  @$pb.TagNumber(29)
  set endpointDisconnect(EndpointDisconnectResult value) =>
      $_setField(29, value);
  @$pb.TagNumber(29)
  $core.bool hasEndpointDisconnect() => $_has(19);
  @$pb.TagNumber(29)
  void clearEndpointDisconnect() => $_clearField(29);
  @$pb.TagNumber(29)
  EndpointDisconnectResult ensureEndpointDisconnect() => $_ensure(19);

  @$pb.TagNumber(30)
  EndpointCloudPresenceGetResult get endpointCloudPresenceGet => $_getN(20);
  @$pb.TagNumber(30)
  set endpointCloudPresenceGet(EndpointCloudPresenceGetResult value) =>
      $_setField(30, value);
  @$pb.TagNumber(30)
  $core.bool hasEndpointCloudPresenceGet() => $_has(20);
  @$pb.TagNumber(30)
  void clearEndpointCloudPresenceGet() => $_clearField(30);
  @$pb.TagNumber(30)
  EndpointCloudPresenceGetResult ensureEndpointCloudPresenceGet() =>
      $_ensure(20);

  @$pb.TagNumber(31)
  BrowserProxyListenResult get browserProxyListen => $_getN(21);
  @$pb.TagNumber(31)
  set browserProxyListen(BrowserProxyListenResult value) =>
      $_setField(31, value);
  @$pb.TagNumber(31)
  $core.bool hasBrowserProxyListen() => $_has(21);
  @$pb.TagNumber(31)
  void clearBrowserProxyListen() => $_clearField(31);
  @$pb.TagNumber(31)
  BrowserProxyListenResult ensureBrowserProxyListen() => $_ensure(21);

  @$pb.TagNumber(32)
  CloudAccountStatusResult get cloudAccountStatusGet => $_getN(22);
  @$pb.TagNumber(32)
  set cloudAccountStatusGet(CloudAccountStatusResult value) =>
      $_setField(32, value);
  @$pb.TagNumber(32)
  $core.bool hasCloudAccountStatusGet() => $_has(22);
  @$pb.TagNumber(32)
  void clearCloudAccountStatusGet() => $_clearField(32);
  @$pb.TagNumber(32)
  CloudAccountStatusResult ensureCloudAccountStatusGet() => $_ensure(22);

  @$pb.TagNumber(33)
  CloudAccountLoginStartResult get cloudAccountLoginStart => $_getN(23);
  @$pb.TagNumber(33)
  set cloudAccountLoginStart(CloudAccountLoginStartResult value) =>
      $_setField(33, value);
  @$pb.TagNumber(33)
  $core.bool hasCloudAccountLoginStart() => $_has(23);
  @$pb.TagNumber(33)
  void clearCloudAccountLoginStart() => $_clearField(33);
  @$pb.TagNumber(33)
  CloudAccountLoginStartResult ensureCloudAccountLoginStart() => $_ensure(23);

  @$pb.TagNumber(34)
  CloudAccountLoginPollResult get cloudAccountLoginPoll => $_getN(24);
  @$pb.TagNumber(34)
  set cloudAccountLoginPoll(CloudAccountLoginPollResult value) =>
      $_setField(34, value);
  @$pb.TagNumber(34)
  $core.bool hasCloudAccountLoginPoll() => $_has(24);
  @$pb.TagNumber(34)
  void clearCloudAccountLoginPoll() => $_clearField(34);
  @$pb.TagNumber(34)
  CloudAccountLoginPollResult ensureCloudAccountLoginPoll() => $_ensure(24);

  @$pb.TagNumber(35)
  CloudAccountLogoutResult get cloudAccountLogout => $_getN(25);
  @$pb.TagNumber(35)
  set cloudAccountLogout(CloudAccountLogoutResult value) =>
      $_setField(35, value);
  @$pb.TagNumber(35)
  $core.bool hasCloudAccountLogout() => $_has(25);
  @$pb.TagNumber(35)
  void clearCloudAccountLogout() => $_clearField(35);
  @$pb.TagNumber(35)
  CloudAccountLogoutResult ensureCloudAccountLogout() => $_ensure(25);

  @$pb.TagNumber(36)
  CloudAccountDevicesSyncResult get cloudAccountDevicesSync => $_getN(26);
  @$pb.TagNumber(36)
  set cloudAccountDevicesSync(CloudAccountDevicesSyncResult value) =>
      $_setField(36, value);
  @$pb.TagNumber(36)
  $core.bool hasCloudAccountDevicesSync() => $_has(26);
  @$pb.TagNumber(36)
  void clearCloudAccountDevicesSync() => $_clearField(36);
  @$pb.TagNumber(36)
  CloudAccountDevicesSyncResult ensureCloudAccountDevicesSync() => $_ensure(26);

  @$pb.TagNumber(37)
  SelfRelayConfigResult get selfRelayConfigGet => $_getN(27);
  @$pb.TagNumber(37)
  set selfRelayConfigGet(SelfRelayConfigResult value) => $_setField(37, value);
  @$pb.TagNumber(37)
  $core.bool hasSelfRelayConfigGet() => $_has(27);
  @$pb.TagNumber(37)
  void clearSelfRelayConfigGet() => $_clearField(37);
  @$pb.TagNumber(37)
  SelfRelayConfigResult ensureSelfRelayConfigGet() => $_ensure(27);

  @$pb.TagNumber(38)
  SelfRelayConfigResult get selfRelayConfigSet => $_getN(28);
  @$pb.TagNumber(38)
  set selfRelayConfigSet(SelfRelayConfigResult value) => $_setField(38, value);
  @$pb.TagNumber(38)
  $core.bool hasSelfRelayConfigSet() => $_has(28);
  @$pb.TagNumber(38)
  void clearSelfRelayConfigSet() => $_clearField(38);
  @$pb.TagNumber(38)
  SelfRelayConfigResult ensureSelfRelayConfigSet() => $_ensure(28);

  @$pb.TagNumber(39)
  CloudAccountPasswordLoginResult get cloudAccountPasswordLogin => $_getN(29);
  @$pb.TagNumber(39)
  set cloudAccountPasswordLogin(CloudAccountPasswordLoginResult value) =>
      $_setField(39, value);
  @$pb.TagNumber(39)
  $core.bool hasCloudAccountPasswordLogin() => $_has(29);
  @$pb.TagNumber(39)
  void clearCloudAccountPasswordLogin() => $_clearField(39);
  @$pb.TagNumber(39)
  CloudAccountPasswordLoginResult ensureCloudAccountPasswordLogin() =>
      $_ensure(29);

  @$pb.TagNumber(40)
  CloudAccountDeviceApproveResult get cloudAccountDeviceApprove => $_getN(30);
  @$pb.TagNumber(40)
  set cloudAccountDeviceApprove(CloudAccountDeviceApproveResult value) =>
      $_setField(40, value);
  @$pb.TagNumber(40)
  $core.bool hasCloudAccountDeviceApprove() => $_has(30);
  @$pb.TagNumber(40)
  void clearCloudAccountDeviceApprove() => $_clearField(40);
  @$pb.TagNumber(40)
  CloudAccountDeviceApproveResult ensureCloudAccountDeviceApprove() =>
      $_ensure(30);
}

class CredentialResolveRequest extends $pb.GeneratedMessage {
  factory CredentialResolveRequest({
    $core.String? endpointId,
    $core.String? credentialRef,
  }) {
    final result = CredentialResolveRequest._();
    if (endpointId != null) result.endpointId = endpointId;
    if (credentialRef != null) result.credentialRef = credentialRef;
    return result;
  }

  CredentialResolveRequest._();

  factory CredentialResolveRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CredentialResolveRequest()..mergeFromBuffer(data, registry);
  factory CredentialResolveRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CredentialResolveRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CredentialResolveRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CredentialResolveRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'endpointId')
    ..aOS(2, _omitFieldNames ? '' : 'credentialRef')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CredentialResolveRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CredentialResolveRequest copyWith(
          void Function(CredentialResolveRequest) updates) =>
      super.copyWith((message) => updates(message as CredentialResolveRequest))
          as CredentialResolveRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CredentialResolveRequest() / CredentialResolveRequest.new instead')
  static CredentialResolveRequest create() => CredentialResolveRequest._();
  static $pb.GeneratedMessage $_createMessage() => CredentialResolveRequest._();
  @$core.override
  CredentialResolveRequest createEmptyInstance() =>
      CredentialResolveRequest._();
  @$core.pragma('dart2js:noInline')
  static CredentialResolveRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CredentialResolveRequest>(
          CredentialResolveRequest.$_createMessage);
  static CredentialResolveRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get endpointId => $_getSZ(0);
  @$pb.TagNumber(1)
  set endpointId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasEndpointId() => $_has(0);
  @$pb.TagNumber(1)
  void clearEndpointId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get credentialRef => $_getSZ(1);
  @$pb.TagNumber(2)
  set credentialRef($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasCredentialRef() => $_has(1);
  @$pb.TagNumber(2)
  void clearCredentialRef() => $_clearField(2);
}

class CredentialPrepareRequest extends $pb.GeneratedMessage {
  factory CredentialPrepareRequest({
    $core.String? endpointId,
    $core.String? credentialRef,
  }) {
    final result = CredentialPrepareRequest._();
    if (endpointId != null) result.endpointId = endpointId;
    if (credentialRef != null) result.credentialRef = credentialRef;
    return result;
  }

  CredentialPrepareRequest._();

  factory CredentialPrepareRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CredentialPrepareRequest()..mergeFromBuffer(data, registry);
  factory CredentialPrepareRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CredentialPrepareRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CredentialPrepareRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CredentialPrepareRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'endpointId')
    ..aOS(2, _omitFieldNames ? '' : 'credentialRef')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CredentialPrepareRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CredentialPrepareRequest copyWith(
          void Function(CredentialPrepareRequest) updates) =>
      super.copyWith((message) => updates(message as CredentialPrepareRequest))
          as CredentialPrepareRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CredentialPrepareRequest() / CredentialPrepareRequest.new instead')
  static CredentialPrepareRequest create() => CredentialPrepareRequest._();
  static $pb.GeneratedMessage $_createMessage() => CredentialPrepareRequest._();
  @$core.override
  CredentialPrepareRequest createEmptyInstance() =>
      CredentialPrepareRequest._();
  @$core.pragma('dart2js:noInline')
  static CredentialPrepareRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CredentialPrepareRequest>(
          CredentialPrepareRequest.$_createMessage);
  static CredentialPrepareRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get endpointId => $_getSZ(0);
  @$pb.TagNumber(1)
  set endpointId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasEndpointId() => $_has(0);
  @$pb.TagNumber(1)
  void clearEndpointId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get credentialRef => $_getSZ(1);
  @$pb.TagNumber(2)
  set credentialRef($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasCredentialRef() => $_has(1);
  @$pb.TagNumber(2)
  void clearCredentialRef() => $_clearField(2);
}

class CredentialDeleteRequest extends $pb.GeneratedMessage {
  factory CredentialDeleteRequest({
    $core.String? credentialRef,
  }) {
    final result = CredentialDeleteRequest._();
    if (credentialRef != null) result.credentialRef = credentialRef;
    return result;
  }

  CredentialDeleteRequest._();

  factory CredentialDeleteRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CredentialDeleteRequest()..mergeFromBuffer(data, registry);
  factory CredentialDeleteRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CredentialDeleteRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CredentialDeleteRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CredentialDeleteRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'credentialRef')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CredentialDeleteRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CredentialDeleteRequest copyWith(
          void Function(CredentialDeleteRequest) updates) =>
      super.copyWith((message) => updates(message as CredentialDeleteRequest))
          as CredentialDeleteRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CredentialDeleteRequest() / CredentialDeleteRequest.new instead')
  static CredentialDeleteRequest create() => CredentialDeleteRequest._();
  static $pb.GeneratedMessage $_createMessage() => CredentialDeleteRequest._();
  @$core.override
  CredentialDeleteRequest createEmptyInstance() => CredentialDeleteRequest._();
  @$core.pragma('dart2js:noInline')
  static CredentialDeleteRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CredentialDeleteRequest>(
          CredentialDeleteRequest.$_createMessage);
  static CredentialDeleteRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get credentialRef => $_getSZ(0);
  @$pb.TagNumber(1)
  set credentialRef($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCredentialRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearCredentialRef() => $_clearField(1);
}

class CredentialBindRequest extends $pb.GeneratedMessage {
  factory CredentialBindRequest({
    $core.String? endpointId,
    $core.String? credentialRef,
    $core.String? capabilityGrant,
    $core.List<$core.int>? cloudRouteGrant,
    $core.List<$core.int>? cloudEdgeLocator,
    $core.Iterable<$core.List<$core.int>>? backupCloudEdgeLocators,
    $core.List<$core.int>? accountRoute,
  }) {
    final result = CredentialBindRequest._();
    if (endpointId != null) result.endpointId = endpointId;
    if (credentialRef != null) result.credentialRef = credentialRef;
    if (capabilityGrant != null) result.capabilityGrant = capabilityGrant;
    if (cloudRouteGrant != null) result.cloudRouteGrant = cloudRouteGrant;
    if (cloudEdgeLocator != null) result.cloudEdgeLocator = cloudEdgeLocator;
    if (backupCloudEdgeLocators != null)
      result.backupCloudEdgeLocators.addAll(backupCloudEdgeLocators);
    if (accountRoute != null) result.accountRoute = accountRoute;
    return result;
  }

  CredentialBindRequest._();

  factory CredentialBindRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CredentialBindRequest()..mergeFromBuffer(data, registry);
  factory CredentialBindRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CredentialBindRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CredentialBindRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CredentialBindRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'endpointId')
    ..aOS(2, _omitFieldNames ? '' : 'credentialRef')
    ..aOS(3, _omitFieldNames ? '' : 'capabilityGrant')
    ..a<$core.List<$core.int>>(
        4, _omitFieldNames ? '' : 'cloudRouteGrant', $pb.PbFieldType.OY)
    ..a<$core.List<$core.int>>(
        5, _omitFieldNames ? '' : 'cloudEdgeLocator', $pb.PbFieldType.OY)
    ..p<$core.List<$core.int>>(
        6, _omitFieldNames ? '' : 'backupCloudEdgeLocators', $pb.PbFieldType.PY)
    ..a<$core.List<$core.int>>(
        7, _omitFieldNames ? '' : 'accountRoute', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CredentialBindRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CredentialBindRequest copyWith(
          void Function(CredentialBindRequest) updates) =>
      super.copyWith((message) => updates(message as CredentialBindRequest))
          as CredentialBindRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CredentialBindRequest() / CredentialBindRequest.new instead')
  static CredentialBindRequest create() => CredentialBindRequest._();
  static $pb.GeneratedMessage $_createMessage() => CredentialBindRequest._();
  @$core.override
  CredentialBindRequest createEmptyInstance() => CredentialBindRequest._();
  @$core.pragma('dart2js:noInline')
  static CredentialBindRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CredentialBindRequest>(
          CredentialBindRequest.$_createMessage);
  static CredentialBindRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get endpointId => $_getSZ(0);
  @$pb.TagNumber(1)
  set endpointId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasEndpointId() => $_has(0);
  @$pb.TagNumber(1)
  void clearEndpointId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get credentialRef => $_getSZ(1);
  @$pb.TagNumber(2)
  set credentialRef($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasCredentialRef() => $_has(1);
  @$pb.TagNumber(2)
  void clearCredentialRef() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get capabilityGrant => $_getSZ(2);
  @$pb.TagNumber(3)
  set capabilityGrant($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasCapabilityGrant() => $_has(2);
  @$pb.TagNumber(3)
  void clearCapabilityGrant() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.List<$core.int> get cloudRouteGrant => $_getN(3);
  @$pb.TagNumber(4)
  set cloudRouteGrant($core.List<$core.int> value) => $_setBytes(3, value);
  @$pb.TagNumber(4)
  $core.bool hasCloudRouteGrant() => $_has(3);
  @$pb.TagNumber(4)
  void clearCloudRouteGrant() => $_clearField(4);

  /// cloud_edge_locator 是 enrollment、配对或 Controller 纠偏返回的 EdgeLocator protobuf；不是授权真值。
  @$pb.TagNumber(5)
  $core.List<$core.int> get cloudEdgeLocator => $_getN(4);
  @$pb.TagNumber(5)
  set cloudEdgeLocator($core.List<$core.int> value) => $_setBytes(4, value);
  @$pb.TagNumber(5)
  $core.bool hasCloudEdgeLocator() => $_has(4);
  @$pb.TagNumber(5)
  void clearCloudEdgeLocator() => $_clearField(5);

  @$pb.TagNumber(6)
  $pb.PbList<$core.List<$core.int>> get backupCloudEdgeLocators => $_getList(5);

  @$pb.TagNumber(7)
  $core.List<$core.int> get accountRoute => $_getN(6);
  @$pb.TagNumber(7)
  set accountRoute($core.List<$core.int> value) => $_setBytes(6, value);
  @$pb.TagNumber(7)
  $core.bool hasAccountRoute() => $_has(6);
  @$pb.TagNumber(7)
  void clearAccountRoute() => $_clearField(7);
}

class CredentialRecord extends $pb.GeneratedMessage {
  factory CredentialRecord({
    $core.String? endpointId,
    $core.String? credentialRef,
    $core.List<$core.int>? publicKey,
    $core.String? keyFingerprint,
    $core.String? capabilityGrant,
    $core.bool? newlyCreated,
    $core.List<$core.int>? cloudRouteGrant,
    $core.List<$core.int>? cloudEdgeLocator,
    $core.Iterable<$core.List<$core.int>>? backupCloudEdgeLocators,
    $core.List<$core.int>? accountRoute,
  }) {
    final result = CredentialRecord._();
    if (endpointId != null) result.endpointId = endpointId;
    if (credentialRef != null) result.credentialRef = credentialRef;
    if (publicKey != null) result.publicKey = publicKey;
    if (keyFingerprint != null) result.keyFingerprint = keyFingerprint;
    if (capabilityGrant != null) result.capabilityGrant = capabilityGrant;
    if (newlyCreated != null) result.newlyCreated = newlyCreated;
    if (cloudRouteGrant != null) result.cloudRouteGrant = cloudRouteGrant;
    if (cloudEdgeLocator != null) result.cloudEdgeLocator = cloudEdgeLocator;
    if (backupCloudEdgeLocators != null)
      result.backupCloudEdgeLocators.addAll(backupCloudEdgeLocators);
    if (accountRoute != null) result.accountRoute = accountRoute;
    return result;
  }

  CredentialRecord._();

  factory CredentialRecord.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CredentialRecord()..mergeFromBuffer(data, registry);
  factory CredentialRecord.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CredentialRecord()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CredentialRecord',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CredentialRecord.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'endpointId')
    ..aOS(2, _omitFieldNames ? '' : 'credentialRef')
    ..a<$core.List<$core.int>>(
        3, _omitFieldNames ? '' : 'publicKey', $pb.PbFieldType.OY)
    ..aOS(4, _omitFieldNames ? '' : 'keyFingerprint')
    ..aOS(5, _omitFieldNames ? '' : 'capabilityGrant')
    ..aOB(6, _omitFieldNames ? '' : 'newlyCreated')
    ..a<$core.List<$core.int>>(
        7, _omitFieldNames ? '' : 'cloudRouteGrant', $pb.PbFieldType.OY)
    ..a<$core.List<$core.int>>(
        8, _omitFieldNames ? '' : 'cloudEdgeLocator', $pb.PbFieldType.OY)
    ..p<$core.List<$core.int>>(
        9, _omitFieldNames ? '' : 'backupCloudEdgeLocators', $pb.PbFieldType.PY)
    ..a<$core.List<$core.int>>(
        10, _omitFieldNames ? '' : 'accountRoute', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CredentialRecord clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CredentialRecord copyWith(void Function(CredentialRecord) updates) =>
      super.copyWith((message) => updates(message as CredentialRecord))
          as CredentialRecord;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use CredentialRecord() / CredentialRecord.new instead')
  static CredentialRecord create() => CredentialRecord._();
  static $pb.GeneratedMessage $_createMessage() => CredentialRecord._();
  @$core.override
  CredentialRecord createEmptyInstance() => CredentialRecord._();
  @$core.pragma('dart2js:noInline')
  static CredentialRecord getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<CredentialRecord>(
          CredentialRecord.$_createMessage);
  static CredentialRecord? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get endpointId => $_getSZ(0);
  @$pb.TagNumber(1)
  set endpointId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasEndpointId() => $_has(0);
  @$pb.TagNumber(1)
  void clearEndpointId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get credentialRef => $_getSZ(1);
  @$pb.TagNumber(2)
  set credentialRef($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasCredentialRef() => $_has(1);
  @$pb.TagNumber(2)
  void clearCredentialRef() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.List<$core.int> get publicKey => $_getN(2);
  @$pb.TagNumber(3)
  set publicKey($core.List<$core.int> value) => $_setBytes(2, value);
  @$pb.TagNumber(3)
  $core.bool hasPublicKey() => $_has(2);
  @$pb.TagNumber(3)
  void clearPublicKey() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get keyFingerprint => $_getSZ(3);
  @$pb.TagNumber(4)
  set keyFingerprint($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasKeyFingerprint() => $_has(3);
  @$pb.TagNumber(4)
  void clearKeyFingerprint() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get capabilityGrant => $_getSZ(4);
  @$pb.TagNumber(5)
  set capabilityGrant($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasCapabilityGrant() => $_has(4);
  @$pb.TagNumber(5)
  void clearCapabilityGrant() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.bool get newlyCreated => $_getBF(5);
  @$pb.TagNumber(6)
  set newlyCreated($core.bool value) => $_setBool(5, value);
  @$pb.TagNumber(6)
  $core.bool hasNewlyCreated() => $_has(5);
  @$pb.TagNumber(6)
  void clearNewlyCreated() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.List<$core.int> get cloudRouteGrant => $_getN(6);
  @$pb.TagNumber(7)
  set cloudRouteGrant($core.List<$core.int> value) => $_setBytes(6, value);
  @$pb.TagNumber(7)
  $core.bool hasCloudRouteGrant() => $_has(6);
  @$pb.TagNumber(7)
  void clearCloudRouteGrant() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.List<$core.int> get cloudEdgeLocator => $_getN(7);
  @$pb.TagNumber(8)
  set cloudEdgeLocator($core.List<$core.int> value) => $_setBytes(7, value);
  @$pb.TagNumber(8)
  $core.bool hasCloudEdgeLocator() => $_has(7);
  @$pb.TagNumber(8)
  void clearCloudEdgeLocator() => $_clearField(8);

  @$pb.TagNumber(9)
  $pb.PbList<$core.List<$core.int>> get backupCloudEdgeLocators => $_getList(8);

  @$pb.TagNumber(10)
  $core.List<$core.int> get accountRoute => $_getN(9);
  @$pb.TagNumber(10)
  set accountRoute($core.List<$core.int> value) => $_setBytes(9, value);
  @$pb.TagNumber(10)
  $core.bool hasAccountRoute() => $_has(9);
  @$pb.TagNumber(10)
  void clearAccountRoute() => $_clearField(10);
}

class CredentialSignRequest extends $pb.GeneratedMessage {
  factory CredentialSignRequest({
    $core.String? credentialRef,
    $core.List<$core.int>? payload,
  }) {
    final result = CredentialSignRequest._();
    if (credentialRef != null) result.credentialRef = credentialRef;
    if (payload != null) result.payload = payload;
    return result;
  }

  CredentialSignRequest._();

  factory CredentialSignRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CredentialSignRequest()..mergeFromBuffer(data, registry);
  factory CredentialSignRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CredentialSignRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CredentialSignRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CredentialSignRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'credentialRef')
    ..a<$core.List<$core.int>>(
        2, _omitFieldNames ? '' : 'payload', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CredentialSignRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CredentialSignRequest copyWith(
          void Function(CredentialSignRequest) updates) =>
      super.copyWith((message) => updates(message as CredentialSignRequest))
          as CredentialSignRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CredentialSignRequest() / CredentialSignRequest.new instead')
  static CredentialSignRequest create() => CredentialSignRequest._();
  static $pb.GeneratedMessage $_createMessage() => CredentialSignRequest._();
  @$core.override
  CredentialSignRequest createEmptyInstance() => CredentialSignRequest._();
  @$core.pragma('dart2js:noInline')
  static CredentialSignRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CredentialSignRequest>(
          CredentialSignRequest.$_createMessage);
  static CredentialSignRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get credentialRef => $_getSZ(0);
  @$pb.TagNumber(1)
  set credentialRef($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCredentialRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearCredentialRef() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.List<$core.int> get payload => $_getN(1);
  @$pb.TagNumber(2)
  set payload($core.List<$core.int> value) => $_setBytes(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPayload() => $_has(1);
  @$pb.TagNumber(2)
  void clearPayload() => $_clearField(2);
}

class CredentialSignResponse extends $pb.GeneratedMessage {
  factory CredentialSignResponse({
    $core.List<$core.int>? signature,
  }) {
    final result = CredentialSignResponse._();
    if (signature != null) result.signature = signature;
    return result;
  }

  CredentialSignResponse._();

  factory CredentialSignResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CredentialSignResponse()..mergeFromBuffer(data, registry);
  factory CredentialSignResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CredentialSignResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CredentialSignResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CredentialSignResponse.$_createMessage)
    ..a<$core.List<$core.int>>(
        1, _omitFieldNames ? '' : 'signature', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CredentialSignResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CredentialSignResponse copyWith(
          void Function(CredentialSignResponse) updates) =>
      super.copyWith((message) => updates(message as CredentialSignResponse))
          as CredentialSignResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CredentialSignResponse() / CredentialSignResponse.new instead')
  static CredentialSignResponse create() => CredentialSignResponse._();
  static $pb.GeneratedMessage $_createMessage() => CredentialSignResponse._();
  @$core.override
  CredentialSignResponse createEmptyInstance() => CredentialSignResponse._();
  @$core.pragma('dart2js:noInline')
  static CredentialSignResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CredentialSignResponse>(
          CredentialSignResponse.$_createMessage);
  static CredentialSignResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.List<$core.int> get signature => $_getN(0);
  @$pb.TagNumber(1)
  set signature($core.List<$core.int> value) => $_setBytes(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSignature() => $_has(0);
  @$pb.TagNumber(1)
  void clearSignature() => $_clearField(1);
}

/// CloudProfileResolveRequest 只解析本机账号/构建配置中的 Controller TLS locator。
/// 平台不得在该请求内执行 Directory、ClientGateway、传输建连或认证逻辑。
class CloudProfileResolveRequest extends $pb.GeneratedMessage {
  factory CloudProfileResolveRequest({
    $core.String? accountProfileRef,
  }) {
    final result = CloudProfileResolveRequest._();
    if (accountProfileRef != null) result.accountProfileRef = accountProfileRef;
    return result;
  }

  CloudProfileResolveRequest._();

  factory CloudProfileResolveRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudProfileResolveRequest()..mergeFromBuffer(data, registry);
  factory CloudProfileResolveRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudProfileResolveRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloudProfileResolveRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CloudProfileResolveRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'accountProfileRef')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudProfileResolveRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudProfileResolveRequest copyWith(
          void Function(CloudProfileResolveRequest) updates) =>
      super.copyWith(
              (message) => updates(message as CloudProfileResolveRequest))
          as CloudProfileResolveRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CloudProfileResolveRequest() / CloudProfileResolveRequest.new instead')
  static CloudProfileResolveRequest create() => CloudProfileResolveRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      CloudProfileResolveRequest._();
  @$core.override
  CloudProfileResolveRequest createEmptyInstance() =>
      CloudProfileResolveRequest._();
  @$core.pragma('dart2js:noInline')
  static CloudProfileResolveRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloudProfileResolveRequest>(
          CloudProfileResolveRequest.$_createMessage);
  static CloudProfileResolveRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get accountProfileRef => $_getSZ(0);
  @$pb.TagNumber(1)
  set accountProfileRef($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasAccountProfileRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearAccountProfileRef() => $_clearField(1);
}

class CloudProfileRecord extends $pb.GeneratedMessage {
  factory CloudProfileRecord({
    $core.String? accountProfileRef,
    $core.String? controllerAddress,
    $core.String? controllerServerName,
    $core.List<$core.int>? controllerCaPem,
  }) {
    final result = CloudProfileRecord._();
    if (accountProfileRef != null) result.accountProfileRef = accountProfileRef;
    if (controllerAddress != null) result.controllerAddress = controllerAddress;
    if (controllerServerName != null)
      result.controllerServerName = controllerServerName;
    if (controllerCaPem != null) result.controllerCaPem = controllerCaPem;
    return result;
  }

  CloudProfileRecord._();

  factory CloudProfileRecord.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudProfileRecord()..mergeFromBuffer(data, registry);
  factory CloudProfileRecord.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CloudProfileRecord()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CloudProfileRecord',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: CloudProfileRecord.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'accountProfileRef')
    ..aOS(2, _omitFieldNames ? '' : 'controllerAddress')
    ..aOS(3, _omitFieldNames ? '' : 'controllerServerName')
    ..a<$core.List<$core.int>>(
        4, _omitFieldNames ? '' : 'controllerCaPem', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudProfileRecord clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CloudProfileRecord copyWith(void Function(CloudProfileRecord) updates) =>
      super.copyWith((message) => updates(message as CloudProfileRecord))
          as CloudProfileRecord;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use CloudProfileRecord() / CloudProfileRecord.new instead')
  static CloudProfileRecord create() => CloudProfileRecord._();
  static $pb.GeneratedMessage $_createMessage() => CloudProfileRecord._();
  @$core.override
  CloudProfileRecord createEmptyInstance() => CloudProfileRecord._();
  @$core.pragma('dart2js:noInline')
  static CloudProfileRecord getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CloudProfileRecord>(
          CloudProfileRecord.$_createMessage);
  static CloudProfileRecord? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get accountProfileRef => $_getSZ(0);
  @$pb.TagNumber(1)
  set accountProfileRef($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasAccountProfileRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearAccountProfileRef() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get controllerAddress => $_getSZ(1);
  @$pb.TagNumber(2)
  set controllerAddress($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasControllerAddress() => $_has(1);
  @$pb.TagNumber(2)
  void clearControllerAddress() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get controllerServerName => $_getSZ(2);
  @$pb.TagNumber(3)
  set controllerServerName($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasControllerServerName() => $_has(2);
  @$pb.TagNumber(3)
  void clearControllerServerName() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.List<$core.int> get controllerCaPem => $_getN(3);
  @$pb.TagNumber(4)
  set controllerCaPem($core.List<$core.int> value) => $_setBytes(3, value);
  @$pb.TagNumber(4)
  $core.bool hasControllerCaPem() => $_has(3);
  @$pb.TagNumber(4)
  void clearControllerCaPem() => $_clearField(4);
}

/// SSHCredentialLookupRequest 查询或显式创建一个平台不可导出的 SSH signer。
/// create_if_missing=false 只能查询，planner 不得因为能力探测而创建新 key。
class SSHCredentialLookupRequest extends $pb.GeneratedMessage {
  factory SSHCredentialLookupRequest({
    $core.String? credentialRef,
    $core.bool? createIfMissing,
  }) {
    final result = SSHCredentialLookupRequest._();
    if (credentialRef != null) result.credentialRef = credentialRef;
    if (createIfMissing != null) result.createIfMissing = createIfMissing;
    return result;
  }

  SSHCredentialLookupRequest._();

  factory SSHCredentialLookupRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SSHCredentialLookupRequest()..mergeFromBuffer(data, registry);
  factory SSHCredentialLookupRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SSHCredentialLookupRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SSHCredentialLookupRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: SSHCredentialLookupRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'credentialRef')
    ..aOB(2, _omitFieldNames ? '' : 'createIfMissing')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SSHCredentialLookupRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SSHCredentialLookupRequest copyWith(
          void Function(SSHCredentialLookupRequest) updates) =>
      super.copyWith(
              (message) => updates(message as SSHCredentialLookupRequest))
          as SSHCredentialLookupRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SSHCredentialLookupRequest() / SSHCredentialLookupRequest.new instead')
  static SSHCredentialLookupRequest create() => SSHCredentialLookupRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      SSHCredentialLookupRequest._();
  @$core.override
  SSHCredentialLookupRequest createEmptyInstance() =>
      SSHCredentialLookupRequest._();
  @$core.pragma('dart2js:noInline')
  static SSHCredentialLookupRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SSHCredentialLookupRequest>(
          SSHCredentialLookupRequest.$_createMessage);
  static SSHCredentialLookupRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get credentialRef => $_getSZ(0);
  @$pb.TagNumber(1)
  set credentialRef($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCredentialRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearCredentialRef() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get createIfMissing => $_getBF(1);
  @$pb.TagNumber(2)
  set createIfMissing($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasCreateIfMissing() => $_has(1);
  @$pb.TagNumber(2)
  void clearCreateIfMissing() => $_clearField(2);
}

class SSHCredentialDeleteRequest extends $pb.GeneratedMessage {
  factory SSHCredentialDeleteRequest({
    $core.String? credentialRef,
  }) {
    final result = SSHCredentialDeleteRequest._();
    if (credentialRef != null) result.credentialRef = credentialRef;
    return result;
  }

  SSHCredentialDeleteRequest._();

  factory SSHCredentialDeleteRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SSHCredentialDeleteRequest()..mergeFromBuffer(data, registry);
  factory SSHCredentialDeleteRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SSHCredentialDeleteRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SSHCredentialDeleteRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: SSHCredentialDeleteRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'credentialRef')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SSHCredentialDeleteRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SSHCredentialDeleteRequest copyWith(
          void Function(SSHCredentialDeleteRequest) updates) =>
      super.copyWith(
              (message) => updates(message as SSHCredentialDeleteRequest))
          as SSHCredentialDeleteRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SSHCredentialDeleteRequest() / SSHCredentialDeleteRequest.new instead')
  static SSHCredentialDeleteRequest create() => SSHCredentialDeleteRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      SSHCredentialDeleteRequest._();
  @$core.override
  SSHCredentialDeleteRequest createEmptyInstance() =>
      SSHCredentialDeleteRequest._();
  @$core.pragma('dart2js:noInline')
  static SSHCredentialDeleteRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SSHCredentialDeleteRequest>(
          SSHCredentialDeleteRequest.$_createMessage);
  static SSHCredentialDeleteRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get credentialRef => $_getSZ(0);
  @$pb.TagNumber(1)
  set credentialRef($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCredentialRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearCredentialRef() => $_clearField(1);
}

/// SSHCredentialRecord 只返回 PKIX 公钥；private key handle 和 key body 不跨平台边界。
class SSHCredentialRecord extends $pb.GeneratedMessage {
  factory SSHCredentialRecord({
    $core.String? credentialRef,
    $core.List<$core.int>? publicKeyPkix,
    $core.bool? newlyCreated,
  }) {
    final result = SSHCredentialRecord._();
    if (credentialRef != null) result.credentialRef = credentialRef;
    if (publicKeyPkix != null) result.publicKeyPkix = publicKeyPkix;
    if (newlyCreated != null) result.newlyCreated = newlyCreated;
    return result;
  }

  SSHCredentialRecord._();

  factory SSHCredentialRecord.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SSHCredentialRecord()..mergeFromBuffer(data, registry);
  factory SSHCredentialRecord.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SSHCredentialRecord()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SSHCredentialRecord',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: SSHCredentialRecord.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'credentialRef')
    ..a<$core.List<$core.int>>(
        2, _omitFieldNames ? '' : 'publicKeyPkix', $pb.PbFieldType.OY)
    ..aOB(3, _omitFieldNames ? '' : 'newlyCreated')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SSHCredentialRecord clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SSHCredentialRecord copyWith(void Function(SSHCredentialRecord) updates) =>
      super.copyWith((message) => updates(message as SSHCredentialRecord))
          as SSHCredentialRecord;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use SSHCredentialRecord() / SSHCredentialRecord.new instead')
  static SSHCredentialRecord create() => SSHCredentialRecord._();
  static $pb.GeneratedMessage $_createMessage() => SSHCredentialRecord._();
  @$core.override
  SSHCredentialRecord createEmptyInstance() => SSHCredentialRecord._();
  @$core.pragma('dart2js:noInline')
  static SSHCredentialRecord getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SSHCredentialRecord>(
          SSHCredentialRecord.$_createMessage);
  static SSHCredentialRecord? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get credentialRef => $_getSZ(0);
  @$pb.TagNumber(1)
  set credentialRef($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCredentialRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearCredentialRef() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.List<$core.int> get publicKeyPkix => $_getN(1);
  @$pb.TagNumber(2)
  set publicKeyPkix($core.List<$core.int> value) => $_setBytes(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPublicKeyPkix() => $_has(1);
  @$pb.TagNumber(2)
  void clearPublicKeyPkix() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get newlyCreated => $_getBF(2);
  @$pb.TagNumber(3)
  set newlyCreated($core.bool value) => $_setBool(2, value);
  @$pb.TagNumber(3)
  $core.bool hasNewlyCreated() => $_has(2);
  @$pb.TagNumber(3)
  void clearNewlyCreated() => $_clearField(3);
}

/// SSHCredentialSignRequest 让平台 signer 对 Go SSH 实现已计算的 digest 签名。
/// 当前 Android contract 只允许 ECDSA P-256 + SHA-256。
class SSHCredentialSignRequest extends $pb.GeneratedMessage {
  factory SSHCredentialSignRequest({
    $core.String? credentialRef,
    $core.List<$core.int>? digest,
    $core.String? hash,
  }) {
    final result = SSHCredentialSignRequest._();
    if (credentialRef != null) result.credentialRef = credentialRef;
    if (digest != null) result.digest = digest;
    if (hash != null) result.hash = hash;
    return result;
  }

  SSHCredentialSignRequest._();

  factory SSHCredentialSignRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SSHCredentialSignRequest()..mergeFromBuffer(data, registry);
  factory SSHCredentialSignRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SSHCredentialSignRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SSHCredentialSignRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: SSHCredentialSignRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'credentialRef')
    ..a<$core.List<$core.int>>(
        2, _omitFieldNames ? '' : 'digest', $pb.PbFieldType.OY)
    ..aOS(3, _omitFieldNames ? '' : 'hash')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SSHCredentialSignRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SSHCredentialSignRequest copyWith(
          void Function(SSHCredentialSignRequest) updates) =>
      super.copyWith((message) => updates(message as SSHCredentialSignRequest))
          as SSHCredentialSignRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SSHCredentialSignRequest() / SSHCredentialSignRequest.new instead')
  static SSHCredentialSignRequest create() => SSHCredentialSignRequest._();
  static $pb.GeneratedMessage $_createMessage() => SSHCredentialSignRequest._();
  @$core.override
  SSHCredentialSignRequest createEmptyInstance() =>
      SSHCredentialSignRequest._();
  @$core.pragma('dart2js:noInline')
  static SSHCredentialSignRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SSHCredentialSignRequest>(
          SSHCredentialSignRequest.$_createMessage);
  static SSHCredentialSignRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get credentialRef => $_getSZ(0);
  @$pb.TagNumber(1)
  set credentialRef($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCredentialRef() => $_has(0);
  @$pb.TagNumber(1)
  void clearCredentialRef() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.List<$core.int> get digest => $_getN(1);
  @$pb.TagNumber(2)
  set digest($core.List<$core.int> value) => $_setBytes(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDigest() => $_has(1);
  @$pb.TagNumber(2)
  void clearDigest() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get hash => $_getSZ(2);
  @$pb.TagNumber(3)
  set hash($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasHash() => $_has(2);
  @$pb.TagNumber(3)
  void clearHash() => $_clearField(3);
}

class SSHCredentialSignResponse extends $pb.GeneratedMessage {
  factory SSHCredentialSignResponse({
    $core.List<$core.int>? signature,
  }) {
    final result = SSHCredentialSignResponse._();
    if (signature != null) result.signature = signature;
    return result;
  }

  SSHCredentialSignResponse._();

  factory SSHCredentialSignResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SSHCredentialSignResponse()..mergeFromBuffer(data, registry);
  factory SSHCredentialSignResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SSHCredentialSignResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SSHCredentialSignResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: SSHCredentialSignResponse.$_createMessage)
    ..a<$core.List<$core.int>>(
        1, _omitFieldNames ? '' : 'signature', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SSHCredentialSignResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SSHCredentialSignResponse copyWith(
          void Function(SSHCredentialSignResponse) updates) =>
      super.copyWith((message) => updates(message as SSHCredentialSignResponse))
          as SSHCredentialSignResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SSHCredentialSignResponse() / SSHCredentialSignResponse.new instead')
  static SSHCredentialSignResponse create() => SSHCredentialSignResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      SSHCredentialSignResponse._();
  @$core.override
  SSHCredentialSignResponse createEmptyInstance() =>
      SSHCredentialSignResponse._();
  @$core.pragma('dart2js:noInline')
  static SSHCredentialSignResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SSHCredentialSignResponse>(
          SSHCredentialSignResponse.$_createMessage);
  static SSHCredentialSignResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.List<$core.int> get signature => $_getN(0);
  @$pb.TagNumber(1)
  set signature($core.List<$core.int> value) => $_setBytes(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSignature() => $_has(0);
  @$pb.TagNumber(1)
  void clearSignature() => $_clearField(1);
}

/// EndpointRegistryLoad/Store 是平台 opaque blob primitive；平台不得解析 registry 字段或建立第二份索引。
class EndpointRegistryLoadRequest extends $pb.GeneratedMessage {
  factory EndpointRegistryLoadRequest() => EndpointRegistryLoadRequest._();

  EndpointRegistryLoadRequest._();

  factory EndpointRegistryLoadRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointRegistryLoadRequest()..mergeFromBuffer(data, registry);
  factory EndpointRegistryLoadRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointRegistryLoadRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EndpointRegistryLoadRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EndpointRegistryLoadRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointRegistryLoadRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointRegistryLoadRequest copyWith(
          void Function(EndpointRegistryLoadRequest) updates) =>
      super.copyWith(
              (message) => updates(message as EndpointRegistryLoadRequest))
          as EndpointRegistryLoadRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EndpointRegistryLoadRequest() / EndpointRegistryLoadRequest.new instead')
  static EndpointRegistryLoadRequest create() =>
      EndpointRegistryLoadRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      EndpointRegistryLoadRequest._();
  @$core.override
  EndpointRegistryLoadRequest createEmptyInstance() =>
      EndpointRegistryLoadRequest._();
  @$core.pragma('dart2js:noInline')
  static EndpointRegistryLoadRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EndpointRegistryLoadRequest>(
          EndpointRegistryLoadRequest.$_createMessage);
  static EndpointRegistryLoadRequest? _defaultInstance;
}

class EndpointRegistryStoreRequest extends $pb.GeneratedMessage {
  factory EndpointRegistryStoreRequest({
    $core.List<$core.int>? registryProto,
    $core.Iterable<$core.String>? deleteCredentialRefs,
  }) {
    final result = EndpointRegistryStoreRequest._();
    if (registryProto != null) result.registryProto = registryProto;
    if (deleteCredentialRefs != null)
      result.deleteCredentialRefs.addAll(deleteCredentialRefs);
    return result;
  }

  EndpointRegistryStoreRequest._();

  factory EndpointRegistryStoreRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointRegistryStoreRequest()..mergeFromBuffer(data, registry);
  factory EndpointRegistryStoreRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointRegistryStoreRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EndpointRegistryStoreRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EndpointRegistryStoreRequest.$_createMessage)
    ..a<$core.List<$core.int>>(
        1, _omitFieldNames ? '' : 'registryProto', $pb.PbFieldType.OY)
    ..pPS(2, _omitFieldNames ? '' : 'deleteCredentialRefs')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointRegistryStoreRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointRegistryStoreRequest copyWith(
          void Function(EndpointRegistryStoreRequest) updates) =>
      super.copyWith(
              (message) => updates(message as EndpointRegistryStoreRequest))
          as EndpointRegistryStoreRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EndpointRegistryStoreRequest() / EndpointRegistryStoreRequest.new instead')
  static EndpointRegistryStoreRequest create() =>
      EndpointRegistryStoreRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      EndpointRegistryStoreRequest._();
  @$core.override
  EndpointRegistryStoreRequest createEmptyInstance() =>
      EndpointRegistryStoreRequest._();
  @$core.pragma('dart2js:noInline')
  static EndpointRegistryStoreRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EndpointRegistryStoreRequest>(
          EndpointRegistryStoreRequest.$_createMessage);
  static EndpointRegistryStoreRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.List<$core.int> get registryProto => $_getN(0);
  @$pb.TagNumber(1)
  set registryProto($core.List<$core.int> value) => $_setBytes(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRegistryProto() => $_has(0);
  @$pb.TagNumber(1)
  void clearRegistryProto() => $_clearField(1);

  @$pb.TagNumber(2)
  $pb.PbList<$core.String> get deleteCredentialRefs => $_getList(1);
}

class EndpointRegistryLoaded extends $pb.GeneratedMessage {
  factory EndpointRegistryLoaded({
    $core.List<$core.int>? registryProto,
  }) {
    final result = EndpointRegistryLoaded._();
    if (registryProto != null) result.registryProto = registryProto;
    return result;
  }

  EndpointRegistryLoaded._();

  factory EndpointRegistryLoaded.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointRegistryLoaded()..mergeFromBuffer(data, registry);
  factory EndpointRegistryLoaded.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointRegistryLoaded()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EndpointRegistryLoaded',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EndpointRegistryLoaded.$_createMessage)
    ..a<$core.List<$core.int>>(
        1, _omitFieldNames ? '' : 'registryProto', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointRegistryLoaded clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointRegistryLoaded copyWith(
          void Function(EndpointRegistryLoaded) updates) =>
      super.copyWith((message) => updates(message as EndpointRegistryLoaded))
          as EndpointRegistryLoaded;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EndpointRegistryLoaded() / EndpointRegistryLoaded.new instead')
  static EndpointRegistryLoaded create() => EndpointRegistryLoaded._();
  static $pb.GeneratedMessage $_createMessage() => EndpointRegistryLoaded._();
  @$core.override
  EndpointRegistryLoaded createEmptyInstance() => EndpointRegistryLoaded._();
  @$core.pragma('dart2js:noInline')
  static EndpointRegistryLoaded getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EndpointRegistryLoaded>(
          EndpointRegistryLoaded.$_createMessage);
  static EndpointRegistryLoaded? _defaultInstance;

  @$pb.TagNumber(1)
  $core.List<$core.int> get registryProto => $_getN(0);
  @$pb.TagNumber(1)
  set registryProto($core.List<$core.int> value) => $_setBytes(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRegistryProto() => $_has(0);
  @$pb.TagNumber(1)
  void clearRegistryProto() => $_clearField(1);
}

/// LocalDiscoveryLookupRequest asks the platform-owned DNS-SD cache for
/// short-lived locators matching an already pinned daemon identity.
class LocalDiscoveryLookupRequest extends $pb.GeneratedMessage {
  factory LocalDiscoveryLookupRequest({
    $core.String? deviceId,
    $core.String? deviceFingerprint,
  }) {
    final result = LocalDiscoveryLookupRequest._();
    if (deviceId != null) result.deviceId = deviceId;
    if (deviceFingerprint != null) result.deviceFingerprint = deviceFingerprint;
    return result;
  }

  LocalDiscoveryLookupRequest._();

  factory LocalDiscoveryLookupRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LocalDiscoveryLookupRequest()..mergeFromBuffer(data, registry);
  factory LocalDiscoveryLookupRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LocalDiscoveryLookupRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'LocalDiscoveryLookupRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: LocalDiscoveryLookupRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'deviceId')
    ..aOS(2, _omitFieldNames ? '' : 'deviceFingerprint')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LocalDiscoveryLookupRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LocalDiscoveryLookupRequest copyWith(
          void Function(LocalDiscoveryLookupRequest) updates) =>
      super.copyWith(
              (message) => updates(message as LocalDiscoveryLookupRequest))
          as LocalDiscoveryLookupRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use LocalDiscoveryLookupRequest() / LocalDiscoveryLookupRequest.new instead')
  static LocalDiscoveryLookupRequest create() =>
      LocalDiscoveryLookupRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      LocalDiscoveryLookupRequest._();
  @$core.override
  LocalDiscoveryLookupRequest createEmptyInstance() =>
      LocalDiscoveryLookupRequest._();
  @$core.pragma('dart2js:noInline')
  static LocalDiscoveryLookupRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<LocalDiscoveryLookupRequest>(
          LocalDiscoveryLookupRequest.$_createMessage);
  static LocalDiscoveryLookupRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get deviceId => $_getSZ(0);
  @$pb.TagNumber(1)
  set deviceId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasDeviceId() => $_has(0);
  @$pb.TagNumber(1)
  void clearDeviceId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get deviceFingerprint => $_getSZ(1);
  @$pb.TagNumber(2)
  set deviceFingerprint($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDeviceFingerprint() => $_has(1);
  @$pb.TagNumber(2)
  void clearDeviceFingerprint() => $_clearField(2);
}

class LocalDiscoveryCandidate extends $pb.GeneratedMessage {
  factory LocalDiscoveryCandidate({
    $core.String? address,
    $core.int? port,
    $core.int? protocolVersion,
    $fixnum.Int64? expiresAtUnixNano,
    $fixnum.Int64? networkHandle,
  }) {
    final result = LocalDiscoveryCandidate._();
    if (address != null) result.address = address;
    if (port != null) result.port = port;
    if (protocolVersion != null) result.protocolVersion = protocolVersion;
    if (expiresAtUnixNano != null) result.expiresAtUnixNano = expiresAtUnixNano;
    if (networkHandle != null) result.networkHandle = networkHandle;
    return result;
  }

  LocalDiscoveryCandidate._();

  factory LocalDiscoveryCandidate.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LocalDiscoveryCandidate()..mergeFromBuffer(data, registry);
  factory LocalDiscoveryCandidate.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LocalDiscoveryCandidate()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'LocalDiscoveryCandidate',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: LocalDiscoveryCandidate.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'address')
    ..aI(2, _omitFieldNames ? '' : 'port', fieldType: $pb.PbFieldType.OU3)
    ..aI(3, _omitFieldNames ? '' : 'protocolVersion',
        fieldType: $pb.PbFieldType.OU3)
    ..aInt64(4, _omitFieldNames ? '' : 'expiresAtUnixNano')
    ..a<$fixnum.Int64>(
        5, _omitFieldNames ? '' : 'networkHandle', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LocalDiscoveryCandidate clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LocalDiscoveryCandidate copyWith(
          void Function(LocalDiscoveryCandidate) updates) =>
      super.copyWith((message) => updates(message as LocalDiscoveryCandidate))
          as LocalDiscoveryCandidate;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use LocalDiscoveryCandidate() / LocalDiscoveryCandidate.new instead')
  static LocalDiscoveryCandidate create() => LocalDiscoveryCandidate._();
  static $pb.GeneratedMessage $_createMessage() => LocalDiscoveryCandidate._();
  @$core.override
  LocalDiscoveryCandidate createEmptyInstance() => LocalDiscoveryCandidate._();
  @$core.pragma('dart2js:noInline')
  static LocalDiscoveryCandidate getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<LocalDiscoveryCandidate>(
          LocalDiscoveryCandidate.$_createMessage);
  static LocalDiscoveryCandidate? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get address => $_getSZ(0);
  @$pb.TagNumber(1)
  set address($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasAddress() => $_has(0);
  @$pb.TagNumber(1)
  void clearAddress() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get port => $_getIZ(1);
  @$pb.TagNumber(2)
  set port($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPort() => $_has(1);
  @$pb.TagNumber(2)
  void clearPort() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get protocolVersion => $_getIZ(2);
  @$pb.TagNumber(3)
  set protocolVersion($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasProtocolVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearProtocolVersion() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get expiresAtUnixNano => $_getI64(3);
  @$pb.TagNumber(4)
  set expiresAtUnixNano($fixnum.Int64 value) => $_setInt64(3, value);
  @$pb.TagNumber(4)
  $core.bool hasExpiresAtUnixNano() => $_has(3);
  @$pb.TagNumber(4)
  void clearExpiresAtUnixNano() => $_clearField(4);

  /// network_handle identifies the Android Network that delivered this mDNS
  /// candidate. It is transient routing metadata, never endpoint identity.
  @$pb.TagNumber(5)
  $fixnum.Int64 get networkHandle => $_getI64(4);
  @$pb.TagNumber(5)
  set networkHandle($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasNetworkHandle() => $_has(4);
  @$pb.TagNumber(5)
  void clearNetworkHandle() => $_clearField(5);
}

class LocalDiscoveryLookupResult extends $pb.GeneratedMessage {
  factory LocalDiscoveryLookupResult({
    $core.Iterable<LocalDiscoveryCandidate>? candidates,
  }) {
    final result = LocalDiscoveryLookupResult._();
    if (candidates != null) result.candidates.addAll(candidates);
    return result;
  }

  LocalDiscoveryLookupResult._();

  factory LocalDiscoveryLookupResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LocalDiscoveryLookupResult()..mergeFromBuffer(data, registry);
  factory LocalDiscoveryLookupResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LocalDiscoveryLookupResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'LocalDiscoveryLookupResult',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: LocalDiscoveryLookupResult.$_createMessage)
    ..pPM<LocalDiscoveryCandidate>(1, _omitFieldNames ? '' : 'candidates',
        subBuilder: LocalDiscoveryCandidate.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LocalDiscoveryLookupResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LocalDiscoveryLookupResult copyWith(
          void Function(LocalDiscoveryLookupResult) updates) =>
      super.copyWith(
              (message) => updates(message as LocalDiscoveryLookupResult))
          as LocalDiscoveryLookupResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use LocalDiscoveryLookupResult() / LocalDiscoveryLookupResult.new instead')
  static LocalDiscoveryLookupResult create() => LocalDiscoveryLookupResult._();
  static $pb.GeneratedMessage $_createMessage() =>
      LocalDiscoveryLookupResult._();
  @$core.override
  LocalDiscoveryLookupResult createEmptyInstance() =>
      LocalDiscoveryLookupResult._();
  @$core.pragma('dart2js:noInline')
  static LocalDiscoveryLookupResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<LocalDiscoveryLookupResult>(
          LocalDiscoveryLookupResult.$_createMessage);
  static LocalDiscoveryLookupResult? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<LocalDiscoveryCandidate> get candidates => $_getList(0);
}

/// AppStateLoadRequest / AppStateStoreRequest provide opaque, Go-owned small
/// state blobs persisted in the platform's secure key-value store.
class AppStateLoadRequest extends $pb.GeneratedMessage {
  factory AppStateLoadRequest({
    $core.String? key,
  }) {
    final result = AppStateLoadRequest._();
    if (key != null) result.key = key;
    return result;
  }

  AppStateLoadRequest._();

  factory AppStateLoadRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AppStateLoadRequest()..mergeFromBuffer(data, registry);
  factory AppStateLoadRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AppStateLoadRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AppStateLoadRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: AppStateLoadRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'key')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AppStateLoadRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AppStateLoadRequest copyWith(void Function(AppStateLoadRequest) updates) =>
      super.copyWith((message) => updates(message as AppStateLoadRequest))
          as AppStateLoadRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use AppStateLoadRequest() / AppStateLoadRequest.new instead')
  static AppStateLoadRequest create() => AppStateLoadRequest._();
  static $pb.GeneratedMessage $_createMessage() => AppStateLoadRequest._();
  @$core.override
  AppStateLoadRequest createEmptyInstance() => AppStateLoadRequest._();
  @$core.pragma('dart2js:noInline')
  static AppStateLoadRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AppStateLoadRequest>(
          AppStateLoadRequest.$_createMessage);
  static AppStateLoadRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get key => $_getSZ(0);
  @$pb.TagNumber(1)
  set key($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasKey() => $_has(0);
  @$pb.TagNumber(1)
  void clearKey() => $_clearField(1);
}

class AppStateLoaded extends $pb.GeneratedMessage {
  factory AppStateLoaded({
    $core.List<$core.int>? payload,
    $core.bool? found,
  }) {
    final result = AppStateLoaded._();
    if (payload != null) result.payload = payload;
    if (found != null) result.found = found;
    return result;
  }

  AppStateLoaded._();

  factory AppStateLoaded.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AppStateLoaded()..mergeFromBuffer(data, registry);
  factory AppStateLoaded.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AppStateLoaded()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AppStateLoaded',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: AppStateLoaded.$_createMessage)
    ..a<$core.List<$core.int>>(
        1, _omitFieldNames ? '' : 'payload', $pb.PbFieldType.OY)
    ..aOB(2, _omitFieldNames ? '' : 'found')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AppStateLoaded clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AppStateLoaded copyWith(void Function(AppStateLoaded) updates) =>
      super.copyWith((message) => updates(message as AppStateLoaded))
          as AppStateLoaded;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use AppStateLoaded() / AppStateLoaded.new instead')
  static AppStateLoaded create() => AppStateLoaded._();
  static $pb.GeneratedMessage $_createMessage() => AppStateLoaded._();
  @$core.override
  AppStateLoaded createEmptyInstance() => AppStateLoaded._();
  @$core.pragma('dart2js:noInline')
  static AppStateLoaded getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<AppStateLoaded>(
          AppStateLoaded.$_createMessage);
  static AppStateLoaded? _defaultInstance;

  @$pb.TagNumber(1)
  $core.List<$core.int> get payload => $_getN(0);
  @$pb.TagNumber(1)
  set payload($core.List<$core.int> value) => $_setBytes(0, value);
  @$pb.TagNumber(1)
  $core.bool hasPayload() => $_has(0);
  @$pb.TagNumber(1)
  void clearPayload() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get found => $_getBF(1);
  @$pb.TagNumber(2)
  set found($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasFound() => $_has(1);
  @$pb.TagNumber(2)
  void clearFound() => $_clearField(2);
}

class AppStateStoreRequest extends $pb.GeneratedMessage {
  factory AppStateStoreRequest({
    $core.String? key,
    $core.List<$core.int>? payload,
    $core.bool? delete,
  }) {
    final result = AppStateStoreRequest._();
    if (key != null) result.key = key;
    if (payload != null) result.payload = payload;
    if (delete != null) result.delete = delete;
    return result;
  }

  AppStateStoreRequest._();

  factory AppStateStoreRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AppStateStoreRequest()..mergeFromBuffer(data, registry);
  factory AppStateStoreRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AppStateStoreRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AppStateStoreRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: AppStateStoreRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'key')
    ..a<$core.List<$core.int>>(
        2, _omitFieldNames ? '' : 'payload', $pb.PbFieldType.OY)
    ..aOB(3, _omitFieldNames ? '' : 'delete')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AppStateStoreRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AppStateStoreRequest copyWith(void Function(AppStateStoreRequest) updates) =>
      super.copyWith((message) => updates(message as AppStateStoreRequest))
          as AppStateStoreRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AppStateStoreRequest() / AppStateStoreRequest.new instead')
  static AppStateStoreRequest create() => AppStateStoreRequest._();
  static $pb.GeneratedMessage $_createMessage() => AppStateStoreRequest._();
  @$core.override
  AppStateStoreRequest createEmptyInstance() => AppStateStoreRequest._();
  @$core.pragma('dart2js:noInline')
  static AppStateStoreRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AppStateStoreRequest>(
          AppStateStoreRequest.$_createMessage);
  static AppStateStoreRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get key => $_getSZ(0);
  @$pb.TagNumber(1)
  set key($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasKey() => $_has(0);
  @$pb.TagNumber(1)
  void clearKey() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.List<$core.int> get payload => $_getN(1);
  @$pb.TagNumber(2)
  set payload($core.List<$core.int> value) => $_setBytes(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPayload() => $_has(1);
  @$pb.TagNumber(2)
  void clearPayload() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get delete => $_getBF(2);
  @$pb.TagNumber(3)
  set delete($core.bool value) => $_setBool(2, value);
  @$pb.TagNumber(3)
  $core.bool hasDelete() => $_has(2);
  @$pb.TagNumber(3)
  void clearDelete() => $_clearField(3);
}

/// PlatformEvent 保留窄 binding 的异步平台入口。
/// 旧 Cloud 浏览器 primitive 已删除，后续能力必须由新 Proto 重新分配字段。
class PlatformEvent extends $pb.GeneratedMessage {
  factory PlatformEvent() => PlatformEvent._();

  PlatformEvent._();

  factory PlatformEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PlatformEvent()..mergeFromBuffer(data, registry);
  factory PlatformEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PlatformEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PlatformEvent',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: PlatformEvent.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PlatformEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PlatformEvent copyWith(void Function(PlatformEvent) updates) =>
      super.copyWith((message) => updates(message as PlatformEvent))
          as PlatformEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use PlatformEvent() / PlatformEvent.new instead')
  static PlatformEvent create() => PlatformEvent._();
  static $pb.GeneratedMessage $_createMessage() => PlatformEvent._();
  @$core.override
  PlatformEvent createEmptyInstance() => PlatformEvent._();
  @$core.pragma('dart2js:noInline')
  static PlatformEvent getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<PlatformEvent>(
          PlatformEvent.$_createMessage);
  static PlatformEvent? _defaultInstance;
}

enum PlatformRequest_Request {
  credentialResolve,
  credentialPrepare,
  credentialDelete,
  credentialSign,
  credentialBind,
  endpointRegistryLoad,
  endpointRegistryStore,
  sshCredentialLookup,
  sshCredentialSign,
  sshCredentialDelete,
  cloudProfileResolve,
  localDiscoveryLookup,
  appStateLoad,
  appStateStore,
  notSet
}

class PlatformRequest extends $pb.GeneratedMessage {
  factory PlatformRequest({
    $fixnum.Int64? requestId,
    CredentialResolveRequest? credentialResolve,
    CredentialPrepareRequest? credentialPrepare,
    CredentialDeleteRequest? credentialDelete,
    CredentialSignRequest? credentialSign,
    CredentialBindRequest? credentialBind,
    EndpointRegistryLoadRequest? endpointRegistryLoad,
    EndpointRegistryStoreRequest? endpointRegistryStore,
    SSHCredentialLookupRequest? sshCredentialLookup,
    SSHCredentialSignRequest? sshCredentialSign,
    SSHCredentialDeleteRequest? sshCredentialDelete,
    CloudProfileResolveRequest? cloudProfileResolve,
    LocalDiscoveryLookupRequest? localDiscoveryLookup,
    AppStateLoadRequest? appStateLoad,
    AppStateStoreRequest? appStateStore,
  }) {
    final result = PlatformRequest._();
    if (requestId != null) result.requestId = requestId;
    if (credentialResolve != null) result.credentialResolve = credentialResolve;
    if (credentialPrepare != null) result.credentialPrepare = credentialPrepare;
    if (credentialDelete != null) result.credentialDelete = credentialDelete;
    if (credentialSign != null) result.credentialSign = credentialSign;
    if (credentialBind != null) result.credentialBind = credentialBind;
    if (endpointRegistryLoad != null)
      result.endpointRegistryLoad = endpointRegistryLoad;
    if (endpointRegistryStore != null)
      result.endpointRegistryStore = endpointRegistryStore;
    if (sshCredentialLookup != null)
      result.sshCredentialLookup = sshCredentialLookup;
    if (sshCredentialSign != null) result.sshCredentialSign = sshCredentialSign;
    if (sshCredentialDelete != null)
      result.sshCredentialDelete = sshCredentialDelete;
    if (cloudProfileResolve != null)
      result.cloudProfileResolve = cloudProfileResolve;
    if (localDiscoveryLookup != null)
      result.localDiscoveryLookup = localDiscoveryLookup;
    if (appStateLoad != null) result.appStateLoad = appStateLoad;
    if (appStateStore != null) result.appStateStore = appStateStore;
    return result;
  }

  PlatformRequest._();

  factory PlatformRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PlatformRequest()..mergeFromBuffer(data, registry);
  factory PlatformRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PlatformRequest()..mergeFromJson(json, registry);

  static const $core.Map<$core.int, PlatformRequest_Request>
      _PlatformRequest_RequestByTag = {
    10: PlatformRequest_Request.credentialResolve,
    11: PlatformRequest_Request.credentialPrepare,
    12: PlatformRequest_Request.credentialDelete,
    13: PlatformRequest_Request.credentialSign,
    14: PlatformRequest_Request.credentialBind,
    15: PlatformRequest_Request.endpointRegistryLoad,
    16: PlatformRequest_Request.endpointRegistryStore,
    17: PlatformRequest_Request.sshCredentialLookup,
    18: PlatformRequest_Request.sshCredentialSign,
    19: PlatformRequest_Request.sshCredentialDelete,
    20: PlatformRequest_Request.cloudProfileResolve,
    21: PlatformRequest_Request.localDiscoveryLookup,
    39: PlatformRequest_Request.appStateLoad,
    40: PlatformRequest_Request.appStateStore,
    0: PlatformRequest_Request.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PlatformRequest',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: PlatformRequest.$_createMessage)
    ..oo(0, [10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 39, 40])
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'requestId', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<CredentialResolveRequest>(
        10, _omitFieldNames ? '' : 'credentialResolve',
        subBuilder: CredentialResolveRequest.$_createMessage)
    ..aOM<CredentialPrepareRequest>(
        11, _omitFieldNames ? '' : 'credentialPrepare',
        subBuilder: CredentialPrepareRequest.$_createMessage)
    ..aOM<CredentialDeleteRequest>(
        12, _omitFieldNames ? '' : 'credentialDelete',
        subBuilder: CredentialDeleteRequest.$_createMessage)
    ..aOM<CredentialSignRequest>(13, _omitFieldNames ? '' : 'credentialSign',
        subBuilder: CredentialSignRequest.$_createMessage)
    ..aOM<CredentialBindRequest>(14, _omitFieldNames ? '' : 'credentialBind',
        subBuilder: CredentialBindRequest.$_createMessage)
    ..aOM<EndpointRegistryLoadRequest>(
        15, _omitFieldNames ? '' : 'endpointRegistryLoad',
        subBuilder: EndpointRegistryLoadRequest.$_createMessage)
    ..aOM<EndpointRegistryStoreRequest>(
        16, _omitFieldNames ? '' : 'endpointRegistryStore',
        subBuilder: EndpointRegistryStoreRequest.$_createMessage)
    ..aOM<SSHCredentialLookupRequest>(
        17, _omitFieldNames ? '' : 'sshCredentialLookup',
        subBuilder: SSHCredentialLookupRequest.$_createMessage)
    ..aOM<SSHCredentialSignRequest>(
        18, _omitFieldNames ? '' : 'sshCredentialSign',
        subBuilder: SSHCredentialSignRequest.$_createMessage)
    ..aOM<SSHCredentialDeleteRequest>(
        19, _omitFieldNames ? '' : 'sshCredentialDelete',
        subBuilder: SSHCredentialDeleteRequest.$_createMessage)
    ..aOM<CloudProfileResolveRequest>(
        20, _omitFieldNames ? '' : 'cloudProfileResolve',
        subBuilder: CloudProfileResolveRequest.$_createMessage)
    ..aOM<LocalDiscoveryLookupRequest>(
        21, _omitFieldNames ? '' : 'localDiscoveryLookup',
        subBuilder: LocalDiscoveryLookupRequest.$_createMessage)
    ..aOM<AppStateLoadRequest>(39, _omitFieldNames ? '' : 'appStateLoad',
        subBuilder: AppStateLoadRequest.$_createMessage)
    ..aOM<AppStateStoreRequest>(40, _omitFieldNames ? '' : 'appStateStore',
        subBuilder: AppStateStoreRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PlatformRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PlatformRequest copyWith(void Function(PlatformRequest) updates) =>
      super.copyWith((message) => updates(message as PlatformRequest))
          as PlatformRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use PlatformRequest() / PlatformRequest.new instead')
  static PlatformRequest create() => PlatformRequest._();
  static $pb.GeneratedMessage $_createMessage() => PlatformRequest._();
  @$core.override
  PlatformRequest createEmptyInstance() => PlatformRequest._();
  @$core.pragma('dart2js:noInline')
  static PlatformRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<PlatformRequest>(
          PlatformRequest.$_createMessage);
  static PlatformRequest? _defaultInstance;

  @$pb.TagNumber(10)
  @$pb.TagNumber(11)
  @$pb.TagNumber(12)
  @$pb.TagNumber(13)
  @$pb.TagNumber(14)
  @$pb.TagNumber(15)
  @$pb.TagNumber(16)
  @$pb.TagNumber(17)
  @$pb.TagNumber(18)
  @$pb.TagNumber(19)
  @$pb.TagNumber(20)
  @$pb.TagNumber(21)
  @$pb.TagNumber(39)
  @$pb.TagNumber(40)
  PlatformRequest_Request whichRequest() =>
      _PlatformRequest_RequestByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(10)
  @$pb.TagNumber(11)
  @$pb.TagNumber(12)
  @$pb.TagNumber(13)
  @$pb.TagNumber(14)
  @$pb.TagNumber(15)
  @$pb.TagNumber(16)
  @$pb.TagNumber(17)
  @$pb.TagNumber(18)
  @$pb.TagNumber(19)
  @$pb.TagNumber(20)
  @$pb.TagNumber(21)
  @$pb.TagNumber(39)
  @$pb.TagNumber(40)
  void clearRequest() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  $fixnum.Int64 get requestId => $_getI64(0);
  @$pb.TagNumber(1)
  set requestId($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(10)
  CredentialResolveRequest get credentialResolve => $_getN(1);
  @$pb.TagNumber(10)
  set credentialResolve(CredentialResolveRequest value) =>
      $_setField(10, value);
  @$pb.TagNumber(10)
  $core.bool hasCredentialResolve() => $_has(1);
  @$pb.TagNumber(10)
  void clearCredentialResolve() => $_clearField(10);
  @$pb.TagNumber(10)
  CredentialResolveRequest ensureCredentialResolve() => $_ensure(1);

  @$pb.TagNumber(11)
  CredentialPrepareRequest get credentialPrepare => $_getN(2);
  @$pb.TagNumber(11)
  set credentialPrepare(CredentialPrepareRequest value) =>
      $_setField(11, value);
  @$pb.TagNumber(11)
  $core.bool hasCredentialPrepare() => $_has(2);
  @$pb.TagNumber(11)
  void clearCredentialPrepare() => $_clearField(11);
  @$pb.TagNumber(11)
  CredentialPrepareRequest ensureCredentialPrepare() => $_ensure(2);

  @$pb.TagNumber(12)
  CredentialDeleteRequest get credentialDelete => $_getN(3);
  @$pb.TagNumber(12)
  set credentialDelete(CredentialDeleteRequest value) => $_setField(12, value);
  @$pb.TagNumber(12)
  $core.bool hasCredentialDelete() => $_has(3);
  @$pb.TagNumber(12)
  void clearCredentialDelete() => $_clearField(12);
  @$pb.TagNumber(12)
  CredentialDeleteRequest ensureCredentialDelete() => $_ensure(3);

  @$pb.TagNumber(13)
  CredentialSignRequest get credentialSign => $_getN(4);
  @$pb.TagNumber(13)
  set credentialSign(CredentialSignRequest value) => $_setField(13, value);
  @$pb.TagNumber(13)
  $core.bool hasCredentialSign() => $_has(4);
  @$pb.TagNumber(13)
  void clearCredentialSign() => $_clearField(13);
  @$pb.TagNumber(13)
  CredentialSignRequest ensureCredentialSign() => $_ensure(4);

  @$pb.TagNumber(14)
  CredentialBindRequest get credentialBind => $_getN(5);
  @$pb.TagNumber(14)
  set credentialBind(CredentialBindRequest value) => $_setField(14, value);
  @$pb.TagNumber(14)
  $core.bool hasCredentialBind() => $_has(5);
  @$pb.TagNumber(14)
  void clearCredentialBind() => $_clearField(14);
  @$pb.TagNumber(14)
  CredentialBindRequest ensureCredentialBind() => $_ensure(5);

  @$pb.TagNumber(15)
  EndpointRegistryLoadRequest get endpointRegistryLoad => $_getN(6);
  @$pb.TagNumber(15)
  set endpointRegistryLoad(EndpointRegistryLoadRequest value) =>
      $_setField(15, value);
  @$pb.TagNumber(15)
  $core.bool hasEndpointRegistryLoad() => $_has(6);
  @$pb.TagNumber(15)
  void clearEndpointRegistryLoad() => $_clearField(15);
  @$pb.TagNumber(15)
  EndpointRegistryLoadRequest ensureEndpointRegistryLoad() => $_ensure(6);

  @$pb.TagNumber(16)
  EndpointRegistryStoreRequest get endpointRegistryStore => $_getN(7);
  @$pb.TagNumber(16)
  set endpointRegistryStore(EndpointRegistryStoreRequest value) =>
      $_setField(16, value);
  @$pb.TagNumber(16)
  $core.bool hasEndpointRegistryStore() => $_has(7);
  @$pb.TagNumber(16)
  void clearEndpointRegistryStore() => $_clearField(16);
  @$pb.TagNumber(16)
  EndpointRegistryStoreRequest ensureEndpointRegistryStore() => $_ensure(7);

  @$pb.TagNumber(17)
  SSHCredentialLookupRequest get sshCredentialLookup => $_getN(8);
  @$pb.TagNumber(17)
  set sshCredentialLookup(SSHCredentialLookupRequest value) =>
      $_setField(17, value);
  @$pb.TagNumber(17)
  $core.bool hasSshCredentialLookup() => $_has(8);
  @$pb.TagNumber(17)
  void clearSshCredentialLookup() => $_clearField(17);
  @$pb.TagNumber(17)
  SSHCredentialLookupRequest ensureSshCredentialLookup() => $_ensure(8);

  @$pb.TagNumber(18)
  SSHCredentialSignRequest get sshCredentialSign => $_getN(9);
  @$pb.TagNumber(18)
  set sshCredentialSign(SSHCredentialSignRequest value) =>
      $_setField(18, value);
  @$pb.TagNumber(18)
  $core.bool hasSshCredentialSign() => $_has(9);
  @$pb.TagNumber(18)
  void clearSshCredentialSign() => $_clearField(18);
  @$pb.TagNumber(18)
  SSHCredentialSignRequest ensureSshCredentialSign() => $_ensure(9);

  @$pb.TagNumber(19)
  SSHCredentialDeleteRequest get sshCredentialDelete => $_getN(10);
  @$pb.TagNumber(19)
  set sshCredentialDelete(SSHCredentialDeleteRequest value) =>
      $_setField(19, value);
  @$pb.TagNumber(19)
  $core.bool hasSshCredentialDelete() => $_has(10);
  @$pb.TagNumber(19)
  void clearSshCredentialDelete() => $_clearField(19);
  @$pb.TagNumber(19)
  SSHCredentialDeleteRequest ensureSshCredentialDelete() => $_ensure(10);

  @$pb.TagNumber(20)
  CloudProfileResolveRequest get cloudProfileResolve => $_getN(11);
  @$pb.TagNumber(20)
  set cloudProfileResolve(CloudProfileResolveRequest value) =>
      $_setField(20, value);
  @$pb.TagNumber(20)
  $core.bool hasCloudProfileResolve() => $_has(11);
  @$pb.TagNumber(20)
  void clearCloudProfileResolve() => $_clearField(20);
  @$pb.TagNumber(20)
  CloudProfileResolveRequest ensureCloudProfileResolve() => $_ensure(11);

  @$pb.TagNumber(21)
  LocalDiscoveryLookupRequest get localDiscoveryLookup => $_getN(12);
  @$pb.TagNumber(21)
  set localDiscoveryLookup(LocalDiscoveryLookupRequest value) =>
      $_setField(21, value);
  @$pb.TagNumber(21)
  $core.bool hasLocalDiscoveryLookup() => $_has(12);
  @$pb.TagNumber(21)
  void clearLocalDiscoveryLookup() => $_clearField(21);
  @$pb.TagNumber(21)
  LocalDiscoveryLookupRequest ensureLocalDiscoveryLookup() => $_ensure(12);

  @$pb.TagNumber(39)
  AppStateLoadRequest get appStateLoad => $_getN(13);
  @$pb.TagNumber(39)
  set appStateLoad(AppStateLoadRequest value) => $_setField(39, value);
  @$pb.TagNumber(39)
  $core.bool hasAppStateLoad() => $_has(13);
  @$pb.TagNumber(39)
  void clearAppStateLoad() => $_clearField(39);
  @$pb.TagNumber(39)
  AppStateLoadRequest ensureAppStateLoad() => $_ensure(13);

  @$pb.TagNumber(40)
  AppStateStoreRequest get appStateStore => $_getN(14);
  @$pb.TagNumber(40)
  set appStateStore(AppStateStoreRequest value) => $_setField(40, value);
  @$pb.TagNumber(40)
  $core.bool hasAppStateStore() => $_has(14);
  @$pb.TagNumber(40)
  void clearAppStateStore() => $_clearField(40);
  @$pb.TagNumber(40)
  AppStateStoreRequest ensureAppStateStore() => $_ensure(14);
}

enum PlatformResponse_Response {
  credential,
  credentialSign,
  endpointRegistry,
  sshCredential,
  sshCredentialSign,
  cloudProfile,
  localDiscovery,
  appState,
  notSet
}

class PlatformResponse extends $pb.GeneratedMessage {
  factory PlatformResponse({
    $fixnum.Int64? requestId,
    $0.ApiError? error,
    CredentialRecord? credential,
    CredentialSignResponse? credentialSign,
    EndpointRegistryLoaded? endpointRegistry,
    SSHCredentialRecord? sshCredential,
    SSHCredentialSignResponse? sshCredentialSign,
    CloudProfileRecord? cloudProfile,
    LocalDiscoveryLookupResult? localDiscovery,
    AppStateLoaded? appState,
  }) {
    final result = PlatformResponse._();
    if (requestId != null) result.requestId = requestId;
    if (error != null) result.error = error;
    if (credential != null) result.credential = credential;
    if (credentialSign != null) result.credentialSign = credentialSign;
    if (endpointRegistry != null) result.endpointRegistry = endpointRegistry;
    if (sshCredential != null) result.sshCredential = sshCredential;
    if (sshCredentialSign != null) result.sshCredentialSign = sshCredentialSign;
    if (cloudProfile != null) result.cloudProfile = cloudProfile;
    if (localDiscovery != null) result.localDiscovery = localDiscovery;
    if (appState != null) result.appState = appState;
    return result;
  }

  PlatformResponse._();

  factory PlatformResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PlatformResponse()..mergeFromBuffer(data, registry);
  factory PlatformResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PlatformResponse()..mergeFromJson(json, registry);

  static const $core.Map<$core.int, PlatformResponse_Response>
      _PlatformResponse_ResponseByTag = {
    10: PlatformResponse_Response.credential,
    11: PlatformResponse_Response.credentialSign,
    12: PlatformResponse_Response.endpointRegistry,
    13: PlatformResponse_Response.sshCredential,
    14: PlatformResponse_Response.sshCredentialSign,
    15: PlatformResponse_Response.cloudProfile,
    16: PlatformResponse_Response.localDiscovery,
    39: PlatformResponse_Response.appState,
    0: PlatformResponse_Response.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PlatformResponse',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: PlatformResponse.$_createMessage)
    ..oo(0, [10, 11, 12, 13, 14, 15, 16, 39])
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'requestId', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<$0.ApiError>(2, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..aOM<CredentialRecord>(10, _omitFieldNames ? '' : 'credential',
        subBuilder: CredentialRecord.$_createMessage)
    ..aOM<CredentialSignResponse>(11, _omitFieldNames ? '' : 'credentialSign',
        subBuilder: CredentialSignResponse.$_createMessage)
    ..aOM<EndpointRegistryLoaded>(12, _omitFieldNames ? '' : 'endpointRegistry',
        subBuilder: EndpointRegistryLoaded.$_createMessage)
    ..aOM<SSHCredentialRecord>(13, _omitFieldNames ? '' : 'sshCredential',
        subBuilder: SSHCredentialRecord.$_createMessage)
    ..aOM<SSHCredentialSignResponse>(
        14, _omitFieldNames ? '' : 'sshCredentialSign',
        subBuilder: SSHCredentialSignResponse.$_createMessage)
    ..aOM<CloudProfileRecord>(15, _omitFieldNames ? '' : 'cloudProfile',
        subBuilder: CloudProfileRecord.$_createMessage)
    ..aOM<LocalDiscoveryLookupResult>(
        16, _omitFieldNames ? '' : 'localDiscovery',
        subBuilder: LocalDiscoveryLookupResult.$_createMessage)
    ..aOM<AppStateLoaded>(39, _omitFieldNames ? '' : 'appState',
        subBuilder: AppStateLoaded.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PlatformResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PlatformResponse copyWith(void Function(PlatformResponse) updates) =>
      super.copyWith((message) => updates(message as PlatformResponse))
          as PlatformResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use PlatformResponse() / PlatformResponse.new instead')
  static PlatformResponse create() => PlatformResponse._();
  static $pb.GeneratedMessage $_createMessage() => PlatformResponse._();
  @$core.override
  PlatformResponse createEmptyInstance() => PlatformResponse._();
  @$core.pragma('dart2js:noInline')
  static PlatformResponse getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<PlatformResponse>(
          PlatformResponse.$_createMessage);
  static PlatformResponse? _defaultInstance;

  @$pb.TagNumber(10)
  @$pb.TagNumber(11)
  @$pb.TagNumber(12)
  @$pb.TagNumber(13)
  @$pb.TagNumber(14)
  @$pb.TagNumber(15)
  @$pb.TagNumber(16)
  @$pb.TagNumber(39)
  PlatformResponse_Response whichResponse() =>
      _PlatformResponse_ResponseByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(10)
  @$pb.TagNumber(11)
  @$pb.TagNumber(12)
  @$pb.TagNumber(13)
  @$pb.TagNumber(14)
  @$pb.TagNumber(15)
  @$pb.TagNumber(16)
  @$pb.TagNumber(39)
  void clearResponse() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  $fixnum.Int64 get requestId => $_getI64(0);
  @$pb.TagNumber(1)
  set requestId($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $0.ApiError get error => $_getN(1);
  @$pb.TagNumber(2)
  set error($0.ApiError value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasError() => $_has(1);
  @$pb.TagNumber(2)
  void clearError() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.ApiError ensureError() => $_ensure(1);

  @$pb.TagNumber(10)
  CredentialRecord get credential => $_getN(2);
  @$pb.TagNumber(10)
  set credential(CredentialRecord value) => $_setField(10, value);
  @$pb.TagNumber(10)
  $core.bool hasCredential() => $_has(2);
  @$pb.TagNumber(10)
  void clearCredential() => $_clearField(10);
  @$pb.TagNumber(10)
  CredentialRecord ensureCredential() => $_ensure(2);

  @$pb.TagNumber(11)
  CredentialSignResponse get credentialSign => $_getN(3);
  @$pb.TagNumber(11)
  set credentialSign(CredentialSignResponse value) => $_setField(11, value);
  @$pb.TagNumber(11)
  $core.bool hasCredentialSign() => $_has(3);
  @$pb.TagNumber(11)
  void clearCredentialSign() => $_clearField(11);
  @$pb.TagNumber(11)
  CredentialSignResponse ensureCredentialSign() => $_ensure(3);

  @$pb.TagNumber(12)
  EndpointRegistryLoaded get endpointRegistry => $_getN(4);
  @$pb.TagNumber(12)
  set endpointRegistry(EndpointRegistryLoaded value) => $_setField(12, value);
  @$pb.TagNumber(12)
  $core.bool hasEndpointRegistry() => $_has(4);
  @$pb.TagNumber(12)
  void clearEndpointRegistry() => $_clearField(12);
  @$pb.TagNumber(12)
  EndpointRegistryLoaded ensureEndpointRegistry() => $_ensure(4);

  @$pb.TagNumber(13)
  SSHCredentialRecord get sshCredential => $_getN(5);
  @$pb.TagNumber(13)
  set sshCredential(SSHCredentialRecord value) => $_setField(13, value);
  @$pb.TagNumber(13)
  $core.bool hasSshCredential() => $_has(5);
  @$pb.TagNumber(13)
  void clearSshCredential() => $_clearField(13);
  @$pb.TagNumber(13)
  SSHCredentialRecord ensureSshCredential() => $_ensure(5);

  @$pb.TagNumber(14)
  SSHCredentialSignResponse get sshCredentialSign => $_getN(6);
  @$pb.TagNumber(14)
  set sshCredentialSign(SSHCredentialSignResponse value) =>
      $_setField(14, value);
  @$pb.TagNumber(14)
  $core.bool hasSshCredentialSign() => $_has(6);
  @$pb.TagNumber(14)
  void clearSshCredentialSign() => $_clearField(14);
  @$pb.TagNumber(14)
  SSHCredentialSignResponse ensureSshCredentialSign() => $_ensure(6);

  @$pb.TagNumber(15)
  CloudProfileRecord get cloudProfile => $_getN(7);
  @$pb.TagNumber(15)
  set cloudProfile(CloudProfileRecord value) => $_setField(15, value);
  @$pb.TagNumber(15)
  $core.bool hasCloudProfile() => $_has(7);
  @$pb.TagNumber(15)
  void clearCloudProfile() => $_clearField(15);
  @$pb.TagNumber(15)
  CloudProfileRecord ensureCloudProfile() => $_ensure(7);

  @$pb.TagNumber(16)
  LocalDiscoveryLookupResult get localDiscovery => $_getN(8);
  @$pb.TagNumber(16)
  set localDiscovery(LocalDiscoveryLookupResult value) => $_setField(16, value);
  @$pb.TagNumber(16)
  $core.bool hasLocalDiscovery() => $_has(8);
  @$pb.TagNumber(16)
  void clearLocalDiscovery() => $_clearField(16);
  @$pb.TagNumber(16)
  LocalDiscoveryLookupResult ensureLocalDiscovery() => $_ensure(8);

  @$pb.TagNumber(39)
  AppStateLoaded get appState => $_getN(9);
  @$pb.TagNumber(39)
  set appState(AppStateLoaded value) => $_setField(39, value);
  @$pb.TagNumber(39)
  $core.bool hasAppState() => $_has(9);
  @$pb.TagNumber(39)
  void clearAppState() => $_clearField(39);
  @$pb.TagNumber(39)
  AppStateLoaded ensureAppState() => $_ensure(9);
}

class PTYStreamSyncLost extends $pb.GeneratedMessage {
  factory PTYStreamSyncLost({
    $fixnum.Int64? droppedBytes,
  }) {
    final result = PTYStreamSyncLost._();
    if (droppedBytes != null) result.droppedBytes = droppedBytes;
    return result;
  }

  PTYStreamSyncLost._();

  factory PTYStreamSyncLost.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PTYStreamSyncLost()..mergeFromBuffer(data, registry);
  factory PTYStreamSyncLost.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PTYStreamSyncLost()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PTYStreamSyncLost',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: PTYStreamSyncLost.$_createMessage)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'droppedBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PTYStreamSyncLost clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PTYStreamSyncLost copyWith(void Function(PTYStreamSyncLost) updates) =>
      super.copyWith((message) => updates(message as PTYStreamSyncLost))
          as PTYStreamSyncLost;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use PTYStreamSyncLost() / PTYStreamSyncLost.new instead')
  static PTYStreamSyncLost create() => PTYStreamSyncLost._();
  static $pb.GeneratedMessage $_createMessage() => PTYStreamSyncLost._();
  @$core.override
  PTYStreamSyncLost createEmptyInstance() => PTYStreamSyncLost._();
  @$core.pragma('dart2js:noInline')
  static PTYStreamSyncLost getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<PTYStreamSyncLost>(
          PTYStreamSyncLost.$_createMessage);
  static PTYStreamSyncLost? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get droppedBytes => $_getI64(0);
  @$pb.TagNumber(1)
  set droppedBytes($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasDroppedBytes() => $_has(0);
  @$pb.TagNumber(1)
  void clearDroppedBytes() => $_clearField(1);
}

class PTYStreamClosed extends $pb.GeneratedMessage {
  factory PTYStreamClosed({
    $core.int? exitCode,
  }) {
    final result = PTYStreamClosed._();
    if (exitCode != null) result.exitCode = exitCode;
    return result;
  }

  PTYStreamClosed._();

  factory PTYStreamClosed.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PTYStreamClosed()..mergeFromBuffer(data, registry);
  factory PTYStreamClosed.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PTYStreamClosed()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PTYStreamClosed',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: PTYStreamClosed.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'exitCode')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PTYStreamClosed clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PTYStreamClosed copyWith(void Function(PTYStreamClosed) updates) =>
      super.copyWith((message) => updates(message as PTYStreamClosed))
          as PTYStreamClosed;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use PTYStreamClosed() / PTYStreamClosed.new instead')
  static PTYStreamClosed create() => PTYStreamClosed._();
  static $pb.GeneratedMessage $_createMessage() => PTYStreamClosed._();
  @$core.override
  PTYStreamClosed createEmptyInstance() => PTYStreamClosed._();
  @$core.pragma('dart2js:noInline')
  static PTYStreamClosed getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<PTYStreamClosed>(
          PTYStreamClosed.$_createMessage);
  static PTYStreamClosed? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get exitCode => $_getIZ(0);
  @$pb.TagNumber(1)
  set exitCode($core.int value) => $_setSignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasExitCode() => $_has(0);
  @$pb.TagNumber(1)
  void clearExitCode() => $_clearField(1);
}

class EndpointSupervisorDemand extends $pb.GeneratedMessage {
  factory EndpointSupervisorDemand({
    $core.String? endpointId,
    EndpointSupervisorMode? mode,
  }) {
    final result = EndpointSupervisorDemand._();
    if (endpointId != null) result.endpointId = endpointId;
    if (mode != null) result.mode = mode;
    return result;
  }

  EndpointSupervisorDemand._();

  factory EndpointSupervisorDemand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointSupervisorDemand()..mergeFromBuffer(data, registry);
  factory EndpointSupervisorDemand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointSupervisorDemand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EndpointSupervisorDemand',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EndpointSupervisorDemand.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'endpointId')
    ..aE<EndpointSupervisorMode>(2, _omitFieldNames ? '' : 'mode',
        enumValues: EndpointSupervisorMode.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointSupervisorDemand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointSupervisorDemand copyWith(
          void Function(EndpointSupervisorDemand) updates) =>
      super.copyWith((message) => updates(message as EndpointSupervisorDemand))
          as EndpointSupervisorDemand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EndpointSupervisorDemand() / EndpointSupervisorDemand.new instead')
  static EndpointSupervisorDemand create() => EndpointSupervisorDemand._();
  static $pb.GeneratedMessage $_createMessage() => EndpointSupervisorDemand._();
  @$core.override
  EndpointSupervisorDemand createEmptyInstance() =>
      EndpointSupervisorDemand._();
  @$core.pragma('dart2js:noInline')
  static EndpointSupervisorDemand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EndpointSupervisorDemand>(
          EndpointSupervisorDemand.$_createMessage);
  static EndpointSupervisorDemand? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get endpointId => $_getSZ(0);
  @$pb.TagNumber(1)
  set endpointId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasEndpointId() => $_has(0);
  @$pb.TagNumber(1)
  void clearEndpointId() => $_clearField(1);

  @$pb.TagNumber(2)
  EndpointSupervisorMode get mode => $_getN(1);
  @$pb.TagNumber(2)
  set mode(EndpointSupervisorMode value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasMode() => $_has(1);
  @$pb.TagNumber(2)
  void clearMode() => $_clearField(2);
}

class EndpointSupervisorDemandSnapshot extends $pb.GeneratedMessage {
  factory EndpointSupervisorDemandSnapshot({
    $core.String? attachmentId,
    $fixnum.Int64? demandRevision,
    $core.Iterable<EndpointSupervisorDemand>? endpoints,
  }) {
    final result = EndpointSupervisorDemandSnapshot._();
    if (attachmentId != null) result.attachmentId = attachmentId;
    if (demandRevision != null) result.demandRevision = demandRevision;
    if (endpoints != null) result.endpoints.addAll(endpoints);
    return result;
  }

  EndpointSupervisorDemandSnapshot._();

  factory EndpointSupervisorDemandSnapshot.fromBuffer(
          $core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointSupervisorDemandSnapshot()..mergeFromBuffer(data, registry);
  factory EndpointSupervisorDemandSnapshot.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointSupervisorDemandSnapshot()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EndpointSupervisorDemandSnapshot',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EndpointSupervisorDemandSnapshot.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'attachmentId')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'demandRevision', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..pPM<EndpointSupervisorDemand>(3, _omitFieldNames ? '' : 'endpoints',
        subBuilder: EndpointSupervisorDemand.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointSupervisorDemandSnapshot clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointSupervisorDemandSnapshot copyWith(
          void Function(EndpointSupervisorDemandSnapshot) updates) =>
      super.copyWith(
              (message) => updates(message as EndpointSupervisorDemandSnapshot))
          as EndpointSupervisorDemandSnapshot;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EndpointSupervisorDemandSnapshot() / EndpointSupervisorDemandSnapshot.new instead')
  static EndpointSupervisorDemandSnapshot create() =>
      EndpointSupervisorDemandSnapshot._();
  static $pb.GeneratedMessage $_createMessage() =>
      EndpointSupervisorDemandSnapshot._();
  @$core.override
  EndpointSupervisorDemandSnapshot createEmptyInstance() =>
      EndpointSupervisorDemandSnapshot._();
  @$core.pragma('dart2js:noInline')
  static EndpointSupervisorDemandSnapshot getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EndpointSupervisorDemandSnapshot>(
          EndpointSupervisorDemandSnapshot.$_createMessage);
  static EndpointSupervisorDemandSnapshot? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get attachmentId => $_getSZ(0);
  @$pb.TagNumber(1)
  set attachmentId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasAttachmentId() => $_has(0);
  @$pb.TagNumber(1)
  void clearAttachmentId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get demandRevision => $_getI64(1);
  @$pb.TagNumber(2)
  set demandRevision($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDemandRevision() => $_has(1);
  @$pb.TagNumber(2)
  void clearDemandRevision() => $_clearField(2);

  @$pb.TagNumber(3)
  $pb.PbList<EndpointSupervisorDemand> get endpoints => $_getList(2);
}

/// Network metadata is only a wake-up hint. connected=false pauses dialing but
/// does not itself invalidate a retained physical winner.
class EndpointSupervisorHostSignal extends $pb.GeneratedMessage {
  factory EndpointSupervisorHostSignal({
    $fixnum.Int64? revision,
    $core.bool? connected,
    $core.String? reason,
    $core.bool? foreground,
  }) {
    final result = EndpointSupervisorHostSignal._();
    if (revision != null) result.revision = revision;
    if (connected != null) result.connected = connected;
    if (reason != null) result.reason = reason;
    if (foreground != null) result.foreground = foreground;
    return result;
  }

  EndpointSupervisorHostSignal._();

  factory EndpointSupervisorHostSignal.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointSupervisorHostSignal()..mergeFromBuffer(data, registry);
  factory EndpointSupervisorHostSignal.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointSupervisorHostSignal()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EndpointSupervisorHostSignal',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EndpointSupervisorHostSignal.$_createMessage)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'revision', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(2, _omitFieldNames ? '' : 'connected')
    ..aOS(3, _omitFieldNames ? '' : 'reason')
    ..aOB(4, _omitFieldNames ? '' : 'foreground')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointSupervisorHostSignal clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointSupervisorHostSignal copyWith(
          void Function(EndpointSupervisorHostSignal) updates) =>
      super.copyWith(
              (message) => updates(message as EndpointSupervisorHostSignal))
          as EndpointSupervisorHostSignal;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EndpointSupervisorHostSignal() / EndpointSupervisorHostSignal.new instead')
  static EndpointSupervisorHostSignal create() =>
      EndpointSupervisorHostSignal._();
  static $pb.GeneratedMessage $_createMessage() =>
      EndpointSupervisorHostSignal._();
  @$core.override
  EndpointSupervisorHostSignal createEmptyInstance() =>
      EndpointSupervisorHostSignal._();
  @$core.pragma('dart2js:noInline')
  static EndpointSupervisorHostSignal getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EndpointSupervisorHostSignal>(
          EndpointSupervisorHostSignal.$_createMessage);
  static EndpointSupervisorHostSignal? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get revision => $_getI64(0);
  @$pb.TagNumber(1)
  set revision($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRevision() => $_has(0);
  @$pb.TagNumber(1)
  void clearRevision() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get connected => $_getBF(1);
  @$pb.TagNumber(2)
  set connected($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasConnected() => $_has(1);
  @$pb.TagNumber(2)
  void clearConnected() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get reason => $_getSZ(2);
  @$pb.TagNumber(3)
  set reason($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasReason() => $_has(2);
  @$pb.TagNumber(3)
  void clearReason() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get foreground => $_getBF(3);
  @$pb.TagNumber(4)
  set foreground($core.bool value) => $_setBool(3, value);
  @$pb.TagNumber(4)
  $core.bool hasForeground() => $_has(3);
  @$pb.TagNumber(4)
  void clearForeground() => $_clearField(4);
}

class EndpointSupervisorProjection extends $pb.GeneratedMessage {
  factory EndpointSupervisorProjection({
    $core.String? endpointId,
    EndpointSupervisorMode? mode,
    $core.String? phase,
    $fixnum.Int64? controlRevision,
    $fixnum.Int64? attemptId,
    $0.EndpointSessionStamp? session,
    $core.String? errorCode,
    $core.String? message,
    $fixnum.Int64? probeCount,
    $fixnum.Int64? dialCount,
    $fixnum.Int64? backoffCount,
  }) {
    final result = EndpointSupervisorProjection._();
    if (endpointId != null) result.endpointId = endpointId;
    if (mode != null) result.mode = mode;
    if (phase != null) result.phase = phase;
    if (controlRevision != null) result.controlRevision = controlRevision;
    if (attemptId != null) result.attemptId = attemptId;
    if (session != null) result.session = session;
    if (errorCode != null) result.errorCode = errorCode;
    if (message != null) result.message = message;
    if (probeCount != null) result.probeCount = probeCount;
    if (dialCount != null) result.dialCount = dialCount;
    if (backoffCount != null) result.backoffCount = backoffCount;
    return result;
  }

  EndpointSupervisorProjection._();

  factory EndpointSupervisorProjection.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointSupervisorProjection()..mergeFromBuffer(data, registry);
  factory EndpointSupervisorProjection.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointSupervisorProjection()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EndpointSupervisorProjection',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EndpointSupervisorProjection.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'endpointId')
    ..aE<EndpointSupervisorMode>(2, _omitFieldNames ? '' : 'mode',
        enumValues: EndpointSupervisorMode.values)
    ..aOS(3, _omitFieldNames ? '' : 'phase')
    ..a<$fixnum.Int64>(
        4, _omitFieldNames ? '' : 'controlRevision', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        5, _omitFieldNames ? '' : 'attemptId', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<$0.EndpointSessionStamp>(6, _omitFieldNames ? '' : 'session',
        subBuilder: $0.EndpointSessionStamp.$_createMessage)
    ..aOS(7, _omitFieldNames ? '' : 'errorCode')
    ..aOS(8, _omitFieldNames ? '' : 'message')
    ..a<$fixnum.Int64>(
        9, _omitFieldNames ? '' : 'probeCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        10, _omitFieldNames ? '' : 'dialCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        11, _omitFieldNames ? '' : 'backoffCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointSupervisorProjection clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointSupervisorProjection copyWith(
          void Function(EndpointSupervisorProjection) updates) =>
      super.copyWith(
              (message) => updates(message as EndpointSupervisorProjection))
          as EndpointSupervisorProjection;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EndpointSupervisorProjection() / EndpointSupervisorProjection.new instead')
  static EndpointSupervisorProjection create() =>
      EndpointSupervisorProjection._();
  static $pb.GeneratedMessage $_createMessage() =>
      EndpointSupervisorProjection._();
  @$core.override
  EndpointSupervisorProjection createEmptyInstance() =>
      EndpointSupervisorProjection._();
  @$core.pragma('dart2js:noInline')
  static EndpointSupervisorProjection getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EndpointSupervisorProjection>(
          EndpointSupervisorProjection.$_createMessage);
  static EndpointSupervisorProjection? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get endpointId => $_getSZ(0);
  @$pb.TagNumber(1)
  set endpointId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasEndpointId() => $_has(0);
  @$pb.TagNumber(1)
  void clearEndpointId() => $_clearField(1);

  @$pb.TagNumber(2)
  EndpointSupervisorMode get mode => $_getN(1);
  @$pb.TagNumber(2)
  set mode(EndpointSupervisorMode value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasMode() => $_has(1);
  @$pb.TagNumber(2)
  void clearMode() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get phase => $_getSZ(2);
  @$pb.TagNumber(3)
  set phase($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasPhase() => $_has(2);
  @$pb.TagNumber(3)
  void clearPhase() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get controlRevision => $_getI64(3);
  @$pb.TagNumber(4)
  set controlRevision($fixnum.Int64 value) => $_setInt64(3, value);
  @$pb.TagNumber(4)
  $core.bool hasControlRevision() => $_has(3);
  @$pb.TagNumber(4)
  void clearControlRevision() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get attemptId => $_getI64(4);
  @$pb.TagNumber(5)
  set attemptId($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasAttemptId() => $_has(4);
  @$pb.TagNumber(5)
  void clearAttemptId() => $_clearField(5);

  @$pb.TagNumber(6)
  $0.EndpointSessionStamp get session => $_getN(5);
  @$pb.TagNumber(6)
  set session($0.EndpointSessionStamp value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasSession() => $_has(5);
  @$pb.TagNumber(6)
  void clearSession() => $_clearField(6);
  @$pb.TagNumber(6)
  $0.EndpointSessionStamp ensureSession() => $_ensure(5);

  @$pb.TagNumber(7)
  $core.String get errorCode => $_getSZ(6);
  @$pb.TagNumber(7)
  set errorCode($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasErrorCode() => $_has(6);
  @$pb.TagNumber(7)
  void clearErrorCode() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get message => $_getSZ(7);
  @$pb.TagNumber(8)
  set message($core.String value) => $_setString(7, value);
  @$pb.TagNumber(8)
  $core.bool hasMessage() => $_has(7);
  @$pb.TagNumber(8)
  void clearMessage() => $_clearField(8);

  @$pb.TagNumber(9)
  $fixnum.Int64 get probeCount => $_getI64(8);
  @$pb.TagNumber(9)
  set probeCount($fixnum.Int64 value) => $_setInt64(8, value);
  @$pb.TagNumber(9)
  $core.bool hasProbeCount() => $_has(8);
  @$pb.TagNumber(9)
  void clearProbeCount() => $_clearField(9);

  @$pb.TagNumber(10)
  $fixnum.Int64 get dialCount => $_getI64(9);
  @$pb.TagNumber(10)
  set dialCount($fixnum.Int64 value) => $_setInt64(9, value);
  @$pb.TagNumber(10)
  $core.bool hasDialCount() => $_has(9);
  @$pb.TagNumber(10)
  void clearDialCount() => $_clearField(10);

  @$pb.TagNumber(11)
  $fixnum.Int64 get backoffCount => $_getI64(10);
  @$pb.TagNumber(11)
  set backoffCount($fixnum.Int64 value) => $_setInt64(10, value);
  @$pb.TagNumber(11)
  $core.bool hasBackoffCount() => $_has(10);
  @$pb.TagNumber(11)
  void clearBackoffCount() => $_clearField(11);
}

class EndpointSupervisorSnapshot extends $pb.GeneratedMessage {
  factory EndpointSupervisorSnapshot({
    $core.Iterable<EndpointSupervisorProjection>? endpoints,
  }) {
    final result = EndpointSupervisorSnapshot._();
    if (endpoints != null) result.endpoints.addAll(endpoints);
    return result;
  }

  EndpointSupervisorSnapshot._();

  factory EndpointSupervisorSnapshot.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointSupervisorSnapshot()..mergeFromBuffer(data, registry);
  factory EndpointSupervisorSnapshot.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EndpointSupervisorSnapshot()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EndpointSupervisorSnapshot',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'anytty.client.binding.v1'),
      createEmptyInstance: EndpointSupervisorSnapshot.$_createMessage)
    ..pPM<EndpointSupervisorProjection>(1, _omitFieldNames ? '' : 'endpoints',
        subBuilder: EndpointSupervisorProjection.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointSupervisorSnapshot clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EndpointSupervisorSnapshot copyWith(
          void Function(EndpointSupervisorSnapshot) updates) =>
      super.copyWith(
              (message) => updates(message as EndpointSupervisorSnapshot))
          as EndpointSupervisorSnapshot;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EndpointSupervisorSnapshot() / EndpointSupervisorSnapshot.new instead')
  static EndpointSupervisorSnapshot create() => EndpointSupervisorSnapshot._();
  static $pb.GeneratedMessage $_createMessage() =>
      EndpointSupervisorSnapshot._();
  @$core.override
  EndpointSupervisorSnapshot createEmptyInstance() =>
      EndpointSupervisorSnapshot._();
  @$core.pragma('dart2js:noInline')
  static EndpointSupervisorSnapshot getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EndpointSupervisorSnapshot>(
          EndpointSupervisorSnapshot.$_createMessage);
  static EndpointSupervisorSnapshot? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<EndpointSupervisorProjection> get endpoints => $_getList(0);
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
