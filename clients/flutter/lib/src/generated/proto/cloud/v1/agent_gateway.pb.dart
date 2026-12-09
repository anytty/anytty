// This is a generated file - do not edit.
//
// Generated from cloud/v1/agent_gateway.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:async' as $async;
import 'dart:core' as $core;

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;
import 'package:protobuf/well_known_types/google/protobuf/timestamp.pb.dart'
    as $4;

import 'client_gateway.pb.dart' as $1;
import 'common.pb.dart' as $0;
import 'edge_control.pb.dart' as $5;
import 'enrollment.pb.dart' as $3;
import 'runtime.pbenum.dart' as $6;
import 'usage.pb.dart' as $2;

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

class AgentHello extends $pb.GeneratedMessage {
  factory AgentHello({
    $0.SignedEnvelope? daemonBinding,
    $core.List<$core.int>? deviceProof,
    $core.String? softwareVersion,
    $fixnum.Int64? attemptGeneration,
    $fixnum.Int64? appliedAccountRevocationSeq,
    $core.Iterable<$core.String>? supportedTransports,
  }) {
    final result = AgentHello._();
    if (daemonBinding != null) result.daemonBinding = daemonBinding;
    if (deviceProof != null) result.deviceProof = deviceProof;
    if (softwareVersion != null) result.softwareVersion = softwareVersion;
    if (attemptGeneration != null) result.attemptGeneration = attemptGeneration;
    if (appliedAccountRevocationSeq != null)
      result.appliedAccountRevocationSeq = appliedAccountRevocationSeq;
    if (supportedTransports != null)
      result.supportedTransports.addAll(supportedTransports);
    return result;
  }

  AgentHello._();

  factory AgentHello.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentHello()..mergeFromBuffer(data, registry);
  factory AgentHello.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentHello()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AgentHello',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: AgentHello.$_createMessage)
    ..aOM<$0.SignedEnvelope>(1, _omitFieldNames ? '' : 'daemonBinding',
        subBuilder: $0.SignedEnvelope.$_createMessage)
    ..a<$core.List<$core.int>>(
        2, _omitFieldNames ? '' : 'deviceProof', $pb.PbFieldType.OY)
    ..aOS(3, _omitFieldNames ? '' : 'softwareVersion')
    ..a<$fixnum.Int64>(
        4, _omitFieldNames ? '' : 'attemptGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(5, _omitFieldNames ? '' : 'appliedAccountRevocationSeq',
        $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..pPS(6, _omitFieldNames ? '' : 'supportedTransports')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentHello clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentHello copyWith(void Function(AgentHello) updates) =>
      super.copyWith((message) => updates(message as AgentHello)) as AgentHello;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use AgentHello() / AgentHello.new instead')
  static AgentHello create() => AgentHello._();
  static $pb.GeneratedMessage $_createMessage() => AgentHello._();
  @$core.override
  AgentHello createEmptyInstance() => AgentHello._();
  @$core.pragma('dart2js:noInline')
  static AgentHello getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AgentHello>(AgentHello.$_createMessage);
  static AgentHello? _defaultInstance;

  @$pb.TagNumber(1)
  $0.SignedEnvelope get daemonBinding => $_getN(0);
  @$pb.TagNumber(1)
  set daemonBinding($0.SignedEnvelope value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasDaemonBinding() => $_has(0);
  @$pb.TagNumber(1)
  void clearDaemonBinding() => $_clearField(1);
  @$pb.TagNumber(1)
  $0.SignedEnvelope ensureDaemonBinding() => $_ensure(0);

  @$pb.TagNumber(2)
  $core.List<$core.int> get deviceProof => $_getN(1);
  @$pb.TagNumber(2)
  set deviceProof($core.List<$core.int> value) => $_setBytes(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDeviceProof() => $_has(1);
  @$pb.TagNumber(2)
  void clearDeviceProof() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get softwareVersion => $_getSZ(2);
  @$pb.TagNumber(3)
  set softwareVersion($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasSoftwareVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearSoftwareVersion() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get attemptGeneration => $_getI64(3);
  @$pb.TagNumber(4)
  set attemptGeneration($fixnum.Int64 value) => $_setInt64(3, value);
  @$pb.TagNumber(4)
  $core.bool hasAttemptGeneration() => $_has(3);
  @$pb.TagNumber(4)
  void clearAttemptGeneration() => $_clearField(4);

  /// applied_account_revocation_seq is the durable daemon cursor, so a fresh or
  /// offline Edge knows which AccountSubjectRevocation entries to replay.
  @$pb.TagNumber(5)
  $fixnum.Int64 get appliedAccountRevocationSeq => $_getI64(4);
  @$pb.TagNumber(5)
  set appliedAccountRevocationSeq($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasAppliedAccountRevocationSeq() => $_has(4);
  @$pb.TagNumber(5)
  void clearAppliedAccountRevocationSeq() => $_clearField(5);

  /// supported_transports advertises optional P2P transport capabilities
  /// supported by this daemon (e.g. "quic-punch-v1", "quic-relay-v1").
  @$pb.TagNumber(6)
  $pb.PbList<$core.String> get supportedTransports => $_getList(5);
}

class AgentHeartbeat extends $pb.GeneratedMessage {
  factory AgentHeartbeat({
    $fixnum.Int64? generation,
  }) {
    final result = AgentHeartbeat._();
    if (generation != null) result.generation = generation;
    return result;
  }

  AgentHeartbeat._();

  factory AgentHeartbeat.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentHeartbeat()..mergeFromBuffer(data, registry);
  factory AgentHeartbeat.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentHeartbeat()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AgentHeartbeat',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: AgentHeartbeat.$_createMessage)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'generation', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentHeartbeat clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentHeartbeat copyWith(void Function(AgentHeartbeat) updates) =>
      super.copyWith((message) => updates(message as AgentHeartbeat))
          as AgentHeartbeat;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use AgentHeartbeat() / AgentHeartbeat.new instead')
  static AgentHeartbeat create() => AgentHeartbeat._();
  static $pb.GeneratedMessage $_createMessage() => AgentHeartbeat._();
  @$core.override
  AgentHeartbeat createEmptyInstance() => AgentHeartbeat._();
  @$core.pragma('dart2js:noInline')
  static AgentHeartbeat getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<AgentHeartbeat>(
          AgentHeartbeat.$_createMessage);
  static AgentHeartbeat? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get generation => $_getI64(0);
  @$pb.TagNumber(1)
  set generation($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasGeneration() => $_has(0);
  @$pb.TagNumber(1)
  void clearGeneration() => $_clearField(1);
}

class AgentOffer extends $pb.GeneratedMessage {
  factory AgentOffer({
    $core.String? correlationId,
    $core.String? sessionId,
    $fixnum.Int64? agentGeneration,
    $core.List<$core.int>? clientPublicKey,
    $core.String? offerSdp,
    $core.Iterable<$1.CloudICECandidate>? candidates,
    $2.RelayICEConfig? relay,
    $6.CloudClientAccessMode? accessMode,
    $core.List<$core.int>? pairingClaimSha256,
    $2.RelayTransport? relayTransport,
    $1.CloudPunchOffer? punchOffer,
    $1.CloudQUICRelayConfig? quicRelay,
  }) {
    final result = AgentOffer._();
    if (correlationId != null) result.correlationId = correlationId;
    if (sessionId != null) result.sessionId = sessionId;
    if (agentGeneration != null) result.agentGeneration = agentGeneration;
    if (clientPublicKey != null) result.clientPublicKey = clientPublicKey;
    if (offerSdp != null) result.offerSdp = offerSdp;
    if (candidates != null) result.candidates.addAll(candidates);
    if (relay != null) result.relay = relay;
    if (accessMode != null) result.accessMode = accessMode;
    if (pairingClaimSha256 != null)
      result.pairingClaimSha256 = pairingClaimSha256;
    if (relayTransport != null) result.relayTransport = relayTransport;
    if (punchOffer != null) result.punchOffer = punchOffer;
    if (quicRelay != null) result.quicRelay = quicRelay;
    return result;
  }

  AgentOffer._();

  factory AgentOffer.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentOffer()..mergeFromBuffer(data, registry);
  factory AgentOffer.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentOffer()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AgentOffer',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: AgentOffer.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'correlationId')
    ..aOS(2, _omitFieldNames ? '' : 'sessionId')
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'agentGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$core.List<$core.int>>(
        4, _omitFieldNames ? '' : 'clientPublicKey', $pb.PbFieldType.OY)
    ..aOS(5, _omitFieldNames ? '' : 'offerSdp')
    ..pPM<$1.CloudICECandidate>(6, _omitFieldNames ? '' : 'candidates',
        subBuilder: $1.CloudICECandidate.$_createMessage)
    ..aOM<$2.RelayICEConfig>(7, _omitFieldNames ? '' : 'relay',
        subBuilder: $2.RelayICEConfig.$_createMessage)
    ..aE<$6.CloudClientAccessMode>(8, _omitFieldNames ? '' : 'accessMode',
        enumValues: $6.CloudClientAccessMode.values)
    ..a<$core.List<$core.int>>(
        9, _omitFieldNames ? '' : 'pairingClaimSha256', $pb.PbFieldType.OY)
    ..aE<$2.RelayTransport>(10, _omitFieldNames ? '' : 'relayTransport',
        enumValues: $2.RelayTransport.values)
    ..aOM<$1.CloudPunchOffer>(11, _omitFieldNames ? '' : 'punchOffer',
        subBuilder: $1.CloudPunchOffer.$_createMessage)
    ..aOM<$1.CloudQUICRelayConfig>(12, _omitFieldNames ? '' : 'quicRelay',
        subBuilder: $1.CloudQUICRelayConfig.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentOffer clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentOffer copyWith(void Function(AgentOffer) updates) =>
      super.copyWith((message) => updates(message as AgentOffer)) as AgentOffer;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use AgentOffer() / AgentOffer.new instead')
  static AgentOffer create() => AgentOffer._();
  static $pb.GeneratedMessage $_createMessage() => AgentOffer._();
  @$core.override
  AgentOffer createEmptyInstance() => AgentOffer._();
  @$core.pragma('dart2js:noInline')
  static AgentOffer getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AgentOffer>(AgentOffer.$_createMessage);
  static AgentOffer? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get correlationId => $_getSZ(0);
  @$pb.TagNumber(1)
  set correlationId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCorrelationId() => $_has(0);
  @$pb.TagNumber(1)
  void clearCorrelationId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get sessionId => $_getSZ(1);
  @$pb.TagNumber(2)
  set sessionId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSessionId() => $_has(1);
  @$pb.TagNumber(2)
  void clearSessionId() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get agentGeneration => $_getI64(2);
  @$pb.TagNumber(3)
  set agentGeneration($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasAgentGeneration() => $_has(2);
  @$pb.TagNumber(3)
  void clearAgentGeneration() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.List<$core.int> get clientPublicKey => $_getN(3);
  @$pb.TagNumber(4)
  set clientPublicKey($core.List<$core.int> value) => $_setBytes(3, value);
  @$pb.TagNumber(4)
  $core.bool hasClientPublicKey() => $_has(3);
  @$pb.TagNumber(4)
  void clearClientPublicKey() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get offerSdp => $_getSZ(4);
  @$pb.TagNumber(5)
  set offerSdp($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasOfferSdp() => $_has(4);
  @$pb.TagNumber(5)
  void clearOfferSdp() => $_clearField(5);

  @$pb.TagNumber(6)
  $pb.PbList<$1.CloudICECandidate> get candidates => $_getList(5);

  @$pb.TagNumber(7)
  $2.RelayICEConfig get relay => $_getN(6);
  @$pb.TagNumber(7)
  set relay($2.RelayICEConfig value) => $_setField(7, value);
  @$pb.TagNumber(7)
  $core.bool hasRelay() => $_has(6);
  @$pb.TagNumber(7)
  void clearRelay() => $_clearField(7);
  @$pb.TagNumber(7)
  $2.RelayICEConfig ensureRelay() => $_ensure(6);

  @$pb.TagNumber(8)
  $6.CloudClientAccessMode get accessMode => $_getN(7);
  @$pb.TagNumber(8)
  set accessMode($6.CloudClientAccessMode value) => $_setField(8, value);
  @$pb.TagNumber(8)
  $core.bool hasAccessMode() => $_has(7);
  @$pb.TagNumber(8)
  void clearAccessMode() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.List<$core.int> get pairingClaimSha256 => $_getN(8);
  @$pb.TagNumber(9)
  set pairingClaimSha256($core.List<$core.int> value) => $_setBytes(8, value);
  @$pb.TagNumber(9)
  $core.bool hasPairingClaimSha256() => $_has(8);
  @$pb.TagNumber(9)
  void clearPairingClaimSha256() => $_clearField(9);

  /// Edge copies the client's requested TURN transport to the daemon.
  @$pb.TagNumber(10)
  $2.RelayTransport get relayTransport => $_getN(9);
  @$pb.TagNumber(10)
  set relayTransport($2.RelayTransport value) => $_setField(10, value);
  @$pb.TagNumber(10)
  $core.bool hasRelayTransport() => $_has(9);
  @$pb.TagNumber(10)
  void clearRelayTransport() => $_clearField(10);

  @$pb.TagNumber(11)
  $1.CloudPunchOffer get punchOffer => $_getN(10);
  @$pb.TagNumber(11)
  set punchOffer($1.CloudPunchOffer value) => $_setField(11, value);
  @$pb.TagNumber(11)
  $core.bool hasPunchOffer() => $_has(10);
  @$pb.TagNumber(11)
  void clearPunchOffer() => $_clearField(11);
  @$pb.TagNumber(11)
  $1.CloudPunchOffer ensurePunchOffer() => $_ensure(10);

  @$pb.TagNumber(12)
  $1.CloudQUICRelayConfig get quicRelay => $_getN(11);
  @$pb.TagNumber(12)
  set quicRelay($1.CloudQUICRelayConfig value) => $_setField(12, value);
  @$pb.TagNumber(12)
  $core.bool hasQuicRelay() => $_has(11);
  @$pb.TagNumber(12)
  void clearQuicRelay() => $_clearField(12);
  @$pb.TagNumber(12)
  $1.CloudQUICRelayConfig ensureQuicRelay() => $_ensure(11);
}

/// AgentAuthorize 要求 owning daemon 在产生 TURN credential 前按本地 AccessStore 预检客户端。
class AgentAuthorize extends $pb.GeneratedMessage {
  factory AgentAuthorize({
    $core.String? correlationId,
    $core.String? sessionId,
    $fixnum.Int64? agentGeneration,
    $core.List<$core.int>? clientPublicKey,
    $6.ClientProduct? product,
    $6.CloudClientAccessMode? accessMode,
    $core.List<$core.int>? pairingClaimSha256,
  }) {
    final result = AgentAuthorize._();
    if (correlationId != null) result.correlationId = correlationId;
    if (sessionId != null) result.sessionId = sessionId;
    if (agentGeneration != null) result.agentGeneration = agentGeneration;
    if (clientPublicKey != null) result.clientPublicKey = clientPublicKey;
    if (product != null) result.product = product;
    if (accessMode != null) result.accessMode = accessMode;
    if (pairingClaimSha256 != null)
      result.pairingClaimSha256 = pairingClaimSha256;
    return result;
  }

  AgentAuthorize._();

  factory AgentAuthorize.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentAuthorize()..mergeFromBuffer(data, registry);
  factory AgentAuthorize.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentAuthorize()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AgentAuthorize',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: AgentAuthorize.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'correlationId')
    ..aOS(2, _omitFieldNames ? '' : 'sessionId')
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'agentGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$core.List<$core.int>>(
        4, _omitFieldNames ? '' : 'clientPublicKey', $pb.PbFieldType.OY)
    ..aE<$6.ClientProduct>(5, _omitFieldNames ? '' : 'product',
        enumValues: $6.ClientProduct.values)
    ..aE<$6.CloudClientAccessMode>(6, _omitFieldNames ? '' : 'accessMode',
        enumValues: $6.CloudClientAccessMode.values)
    ..a<$core.List<$core.int>>(
        7, _omitFieldNames ? '' : 'pairingClaimSha256', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentAuthorize clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentAuthorize copyWith(void Function(AgentAuthorize) updates) =>
      super.copyWith((message) => updates(message as AgentAuthorize))
          as AgentAuthorize;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use AgentAuthorize() / AgentAuthorize.new instead')
  static AgentAuthorize create() => AgentAuthorize._();
  static $pb.GeneratedMessage $_createMessage() => AgentAuthorize._();
  @$core.override
  AgentAuthorize createEmptyInstance() => AgentAuthorize._();
  @$core.pragma('dart2js:noInline')
  static AgentAuthorize getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<AgentAuthorize>(
          AgentAuthorize.$_createMessage);
  static AgentAuthorize? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get correlationId => $_getSZ(0);
  @$pb.TagNumber(1)
  set correlationId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCorrelationId() => $_has(0);
  @$pb.TagNumber(1)
  void clearCorrelationId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get sessionId => $_getSZ(1);
  @$pb.TagNumber(2)
  set sessionId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSessionId() => $_has(1);
  @$pb.TagNumber(2)
  void clearSessionId() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get agentGeneration => $_getI64(2);
  @$pb.TagNumber(3)
  set agentGeneration($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasAgentGeneration() => $_has(2);
  @$pb.TagNumber(3)
  void clearAgentGeneration() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.List<$core.int> get clientPublicKey => $_getN(3);
  @$pb.TagNumber(4)
  set clientPublicKey($core.List<$core.int> value) => $_setBytes(3, value);
  @$pb.TagNumber(4)
  $core.bool hasClientPublicKey() => $_has(3);
  @$pb.TagNumber(4)
  void clearClientPublicKey() => $_clearField(4);

  @$pb.TagNumber(5)
  $6.ClientProduct get product => $_getN(4);
  @$pb.TagNumber(5)
  set product($6.ClientProduct value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasProduct() => $_has(4);
  @$pb.TagNumber(5)
  void clearProduct() => $_clearField(5);

  @$pb.TagNumber(6)
  $6.CloudClientAccessMode get accessMode => $_getN(5);
  @$pb.TagNumber(6)
  set accessMode($6.CloudClientAccessMode value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasAccessMode() => $_has(5);
  @$pb.TagNumber(6)
  void clearAccessMode() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.List<$core.int> get pairingClaimSha256 => $_getN(6);
  @$pb.TagNumber(7)
  set pairingClaimSha256($core.List<$core.int> value) => $_setBytes(6, value);
  @$pb.TagNumber(7)
  $core.bool hasPairingClaimSha256() => $_has(6);
  @$pb.TagNumber(7)
  void clearPairingClaimSha256() => $_clearField(7);
}

class AgentAuthorizationResult extends $pb.GeneratedMessage {
  factory AgentAuthorizationResult({
    $core.String? correlationId,
    $core.String? sessionId,
    $core.bool? authorized,
    $core.String? code,
    $core.String? message,
  }) {
    final result = AgentAuthorizationResult._();
    if (correlationId != null) result.correlationId = correlationId;
    if (sessionId != null) result.sessionId = sessionId;
    if (authorized != null) result.authorized = authorized;
    if (code != null) result.code = code;
    if (message != null) result.message = message;
    return result;
  }

  AgentAuthorizationResult._();

  factory AgentAuthorizationResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentAuthorizationResult()..mergeFromBuffer(data, registry);
  factory AgentAuthorizationResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentAuthorizationResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AgentAuthorizationResult',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: AgentAuthorizationResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'correlationId')
    ..aOS(2, _omitFieldNames ? '' : 'sessionId')
    ..aOB(3, _omitFieldNames ? '' : 'authorized')
    ..aOS(4, _omitFieldNames ? '' : 'code')
    ..aOS(5, _omitFieldNames ? '' : 'message')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentAuthorizationResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentAuthorizationResult copyWith(
          void Function(AgentAuthorizationResult) updates) =>
      super.copyWith((message) => updates(message as AgentAuthorizationResult))
          as AgentAuthorizationResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AgentAuthorizationResult() / AgentAuthorizationResult.new instead')
  static AgentAuthorizationResult create() => AgentAuthorizationResult._();
  static $pb.GeneratedMessage $_createMessage() => AgentAuthorizationResult._();
  @$core.override
  AgentAuthorizationResult createEmptyInstance() =>
      AgentAuthorizationResult._();
  @$core.pragma('dart2js:noInline')
  static AgentAuthorizationResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AgentAuthorizationResult>(
          AgentAuthorizationResult.$_createMessage);
  static AgentAuthorizationResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get correlationId => $_getSZ(0);
  @$pb.TagNumber(1)
  set correlationId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCorrelationId() => $_has(0);
  @$pb.TagNumber(1)
  void clearCorrelationId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get sessionId => $_getSZ(1);
  @$pb.TagNumber(2)
  set sessionId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSessionId() => $_has(1);
  @$pb.TagNumber(2)
  void clearSessionId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get authorized => $_getBF(2);
  @$pb.TagNumber(3)
  set authorized($core.bool value) => $_setBool(2, value);
  @$pb.TagNumber(3)
  $core.bool hasAuthorized() => $_has(2);
  @$pb.TagNumber(3)
  void clearAuthorized() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get code => $_getSZ(3);
  @$pb.TagNumber(4)
  set code($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasCode() => $_has(3);
  @$pb.TagNumber(4)
  void clearCode() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get message => $_getSZ(4);
  @$pb.TagNumber(5)
  set message($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasMessage() => $_has(4);
  @$pb.TagNumber(5)
  void clearMessage() => $_clearField(5);
}

class AgentAnswer extends $pb.GeneratedMessage {
  factory AgentAnswer({
    $core.String? correlationId,
    $core.String? sessionId,
    $core.String? answerSdp,
    $core.Iterable<$1.CloudICECandidate>? candidates,
    $1.CloudPunchAnswer? punchAnswer,
  }) {
    final result = AgentAnswer._();
    if (correlationId != null) result.correlationId = correlationId;
    if (sessionId != null) result.sessionId = sessionId;
    if (answerSdp != null) result.answerSdp = answerSdp;
    if (candidates != null) result.candidates.addAll(candidates);
    if (punchAnswer != null) result.punchAnswer = punchAnswer;
    return result;
  }

  AgentAnswer._();

  factory AgentAnswer.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentAnswer()..mergeFromBuffer(data, registry);
  factory AgentAnswer.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentAnswer()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AgentAnswer',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: AgentAnswer.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'correlationId')
    ..aOS(2, _omitFieldNames ? '' : 'sessionId')
    ..aOS(3, _omitFieldNames ? '' : 'answerSdp')
    ..pPM<$1.CloudICECandidate>(4, _omitFieldNames ? '' : 'candidates',
        subBuilder: $1.CloudICECandidate.$_createMessage)
    ..aOM<$1.CloudPunchAnswer>(5, _omitFieldNames ? '' : 'punchAnswer',
        subBuilder: $1.CloudPunchAnswer.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentAnswer clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentAnswer copyWith(void Function(AgentAnswer) updates) =>
      super.copyWith((message) => updates(message as AgentAnswer))
          as AgentAnswer;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use AgentAnswer() / AgentAnswer.new instead')
  static AgentAnswer create() => AgentAnswer._();
  static $pb.GeneratedMessage $_createMessage() => AgentAnswer._();
  @$core.override
  AgentAnswer createEmptyInstance() => AgentAnswer._();
  @$core.pragma('dart2js:noInline')
  static AgentAnswer getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<AgentAnswer>(
          AgentAnswer.$_createMessage);
  static AgentAnswer? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get correlationId => $_getSZ(0);
  @$pb.TagNumber(1)
  set correlationId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCorrelationId() => $_has(0);
  @$pb.TagNumber(1)
  void clearCorrelationId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get sessionId => $_getSZ(1);
  @$pb.TagNumber(2)
  set sessionId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSessionId() => $_has(1);
  @$pb.TagNumber(2)
  void clearSessionId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get answerSdp => $_getSZ(2);
  @$pb.TagNumber(3)
  set answerSdp($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasAnswerSdp() => $_has(2);
  @$pb.TagNumber(3)
  void clearAnswerSdp() => $_clearField(3);

  @$pb.TagNumber(4)
  $pb.PbList<$1.CloudICECandidate> get candidates => $_getList(3);

  @$pb.TagNumber(5)
  $1.CloudPunchAnswer get punchAnswer => $_getN(4);
  @$pb.TagNumber(5)
  set punchAnswer($1.CloudPunchAnswer value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasPunchAnswer() => $_has(4);
  @$pb.TagNumber(5)
  void clearPunchAnswer() => $_clearField(5);
  @$pb.TagNumber(5)
  $1.CloudPunchAnswer ensurePunchAnswer() => $_ensure(4);
}

class AgentSignalRejected extends $pb.GeneratedMessage {
  factory AgentSignalRejected({
    $core.String? correlationId,
    $core.String? sessionId,
    $core.String? code,
    $core.String? message,
  }) {
    final result = AgentSignalRejected._();
    if (correlationId != null) result.correlationId = correlationId;
    if (sessionId != null) result.sessionId = sessionId;
    if (code != null) result.code = code;
    if (message != null) result.message = message;
    return result;
  }

  AgentSignalRejected._();

  factory AgentSignalRejected.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentSignalRejected()..mergeFromBuffer(data, registry);
  factory AgentSignalRejected.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentSignalRejected()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AgentSignalRejected',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: AgentSignalRejected.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'correlationId')
    ..aOS(2, _omitFieldNames ? '' : 'sessionId')
    ..aOS(3, _omitFieldNames ? '' : 'code')
    ..aOS(4, _omitFieldNames ? '' : 'message')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentSignalRejected clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentSignalRejected copyWith(void Function(AgentSignalRejected) updates) =>
      super.copyWith((message) => updates(message as AgentSignalRejected))
          as AgentSignalRejected;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use AgentSignalRejected() / AgentSignalRejected.new instead')
  static AgentSignalRejected create() => AgentSignalRejected._();
  static $pb.GeneratedMessage $_createMessage() => AgentSignalRejected._();
  @$core.override
  AgentSignalRejected createEmptyInstance() => AgentSignalRejected._();
  @$core.pragma('dart2js:noInline')
  static AgentSignalRejected getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AgentSignalRejected>(
          AgentSignalRejected.$_createMessage);
  static AgentSignalRejected? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get correlationId => $_getSZ(0);
  @$pb.TagNumber(1)
  set correlationId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCorrelationId() => $_has(0);
  @$pb.TagNumber(1)
  void clearCorrelationId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get sessionId => $_getSZ(1);
  @$pb.TagNumber(2)
  set sessionId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSessionId() => $_has(1);
  @$pb.TagNumber(2)
  void clearSessionId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get code => $_getSZ(2);
  @$pb.TagNumber(3)
  set code($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasCode() => $_has(2);
  @$pb.TagNumber(3)
  void clearCode() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get message => $_getSZ(3);
  @$pb.TagNumber(4)
  set message($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasMessage() => $_has(3);
  @$pb.TagNumber(4)
  void clearMessage() => $_clearField(4);
}

class AgentReady extends $pb.GeneratedMessage {
  factory AgentReady({
    $fixnum.Int64? generation,
    $0.HeartbeatPolicy? heartbeat,
    $3.DaemonStateRecord? daemonState,
    $core.Iterable<$core.String>? edgePublicIps,
    $core.Iterable<$1.CloudNATProbeEndpoint>? natProbeEndpoints,
  }) {
    final result = AgentReady._();
    if (generation != null) result.generation = generation;
    if (heartbeat != null) result.heartbeat = heartbeat;
    if (daemonState != null) result.daemonState = daemonState;
    if (edgePublicIps != null) result.edgePublicIps.addAll(edgePublicIps);
    if (natProbeEndpoints != null)
      result.natProbeEndpoints.addAll(natProbeEndpoints);
    return result;
  }

  AgentReady._();

  factory AgentReady.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentReady()..mergeFromBuffer(data, registry);
  factory AgentReady.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentReady()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AgentReady',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: AgentReady.$_createMessage)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'generation', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<$0.HeartbeatPolicy>(2, _omitFieldNames ? '' : 'heartbeat',
        subBuilder: $0.HeartbeatPolicy.$_createMessage)
    ..aOM<$3.DaemonStateRecord>(3, _omitFieldNames ? '' : 'daemonState',
        subBuilder: $3.DaemonStateRecord.$_createMessage)
    ..pPS(4, _omitFieldNames ? '' : 'edgePublicIps')
    ..pPM<$1.CloudNATProbeEndpoint>(
        5, _omitFieldNames ? '' : 'natProbeEndpoints',
        subBuilder: $1.CloudNATProbeEndpoint.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentReady clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentReady copyWith(void Function(AgentReady) updates) =>
      super.copyWith((message) => updates(message as AgentReady)) as AgentReady;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use AgentReady() / AgentReady.new instead')
  static AgentReady create() => AgentReady._();
  static $pb.GeneratedMessage $_createMessage() => AgentReady._();
  @$core.override
  AgentReady createEmptyInstance() => AgentReady._();
  @$core.pragma('dart2js:noInline')
  static AgentReady getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AgentReady>(AgentReady.$_createMessage);
  static AgentReady? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get generation => $_getI64(0);
  @$pb.TagNumber(1)
  set generation($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasGeneration() => $_has(0);
  @$pb.TagNumber(1)
  void clearGeneration() => $_clearField(1);

  @$pb.TagNumber(2)
  $0.HeartbeatPolicy get heartbeat => $_getN(1);
  @$pb.TagNumber(2)
  set heartbeat($0.HeartbeatPolicy value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasHeartbeat() => $_has(1);
  @$pb.TagNumber(2)
  void clearHeartbeat() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.HeartbeatPolicy ensureHeartbeat() => $_ensure(1);

  @$pb.TagNumber(3)
  $3.DaemonStateRecord get daemonState => $_getN(2);
  @$pb.TagNumber(3)
  set daemonState($3.DaemonStateRecord value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasDaemonState() => $_has(2);
  @$pb.TagNumber(3)
  void clearDaemonState() => $_clearField(3);
  @$pb.TagNumber(3)
  $3.DaemonStateRecord ensureDaemonState() => $_ensure(2);

  @$pb.TagNumber(4)
  $pb.PbList<$core.String> get edgePublicIps => $_getList(3);

  @$pb.TagNumber(5)
  $pb.PbList<$1.CloudNATProbeEndpoint> get natProbeEndpoints => $_getList(4);
}

/// AgentAssistCodeRegister publishes one short-lived host assistance code on the
/// authenticated AgentGateway stream. The owning daemon is identified by the
/// AgentGateway binding, never by this payload.
class AgentAssistCodeRegister extends $pb.GeneratedMessage {
  factory AgentAssistCodeRegister({
    $core.String? correlationId,
    $core.String? assistCode,
    $4.Timestamp? expiresAt,
  }) {
    final result = AgentAssistCodeRegister._();
    if (correlationId != null) result.correlationId = correlationId;
    if (assistCode != null) result.assistCode = assistCode;
    if (expiresAt != null) result.expiresAt = expiresAt;
    return result;
  }

  AgentAssistCodeRegister._();

  factory AgentAssistCodeRegister.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentAssistCodeRegister()..mergeFromBuffer(data, registry);
  factory AgentAssistCodeRegister.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentAssistCodeRegister()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AgentAssistCodeRegister',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: AgentAssistCodeRegister.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'correlationId')
    ..aOS(2, _omitFieldNames ? '' : 'assistCode')
    ..aOM<$4.Timestamp>(3, _omitFieldNames ? '' : 'expiresAt',
        subBuilder: $4.Timestamp.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentAssistCodeRegister clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentAssistCodeRegister copyWith(
          void Function(AgentAssistCodeRegister) updates) =>
      super.copyWith((message) => updates(message as AgentAssistCodeRegister))
          as AgentAssistCodeRegister;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AgentAssistCodeRegister() / AgentAssistCodeRegister.new instead')
  static AgentAssistCodeRegister create() => AgentAssistCodeRegister._();
  static $pb.GeneratedMessage $_createMessage() => AgentAssistCodeRegister._();
  @$core.override
  AgentAssistCodeRegister createEmptyInstance() => AgentAssistCodeRegister._();
  @$core.pragma('dart2js:noInline')
  static AgentAssistCodeRegister getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AgentAssistCodeRegister>(
          AgentAssistCodeRegister.$_createMessage);
  static AgentAssistCodeRegister? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get correlationId => $_getSZ(0);
  @$pb.TagNumber(1)
  set correlationId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCorrelationId() => $_has(0);
  @$pb.TagNumber(1)
  void clearCorrelationId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get assistCode => $_getSZ(1);
  @$pb.TagNumber(2)
  set assistCode($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasAssistCode() => $_has(1);
  @$pb.TagNumber(2)
  void clearAssistCode() => $_clearField(2);

  @$pb.TagNumber(3)
  $4.Timestamp get expiresAt => $_getN(2);
  @$pb.TagNumber(3)
  set expiresAt($4.Timestamp value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasExpiresAt() => $_has(2);
  @$pb.TagNumber(3)
  void clearExpiresAt() => $_clearField(3);
  @$pb.TagNumber(3)
  $4.Timestamp ensureExpiresAt() => $_ensure(2);
}

/// AgentAssistCodeCancel removes one previously registered assistance code.
class AgentAssistCodeCancel extends $pb.GeneratedMessage {
  factory AgentAssistCodeCancel({
    $core.String? correlationId,
    $core.String? assistCode,
  }) {
    final result = AgentAssistCodeCancel._();
    if (correlationId != null) result.correlationId = correlationId;
    if (assistCode != null) result.assistCode = assistCode;
    return result;
  }

  AgentAssistCodeCancel._();

  factory AgentAssistCodeCancel.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentAssistCodeCancel()..mergeFromBuffer(data, registry);
  factory AgentAssistCodeCancel.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentAssistCodeCancel()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AgentAssistCodeCancel',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: AgentAssistCodeCancel.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'correlationId')
    ..aOS(2, _omitFieldNames ? '' : 'assistCode')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentAssistCodeCancel clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentAssistCodeCancel copyWith(
          void Function(AgentAssistCodeCancel) updates) =>
      super.copyWith((message) => updates(message as AgentAssistCodeCancel))
          as AgentAssistCodeCancel;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AgentAssistCodeCancel() / AgentAssistCodeCancel.new instead')
  static AgentAssistCodeCancel create() => AgentAssistCodeCancel._();
  static $pb.GeneratedMessage $_createMessage() => AgentAssistCodeCancel._();
  @$core.override
  AgentAssistCodeCancel createEmptyInstance() => AgentAssistCodeCancel._();
  @$core.pragma('dart2js:noInline')
  static AgentAssistCodeCancel getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AgentAssistCodeCancel>(
          AgentAssistCodeCancel.$_createMessage);
  static AgentAssistCodeCancel? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get correlationId => $_getSZ(0);
  @$pb.TagNumber(1)
  set correlationId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCorrelationId() => $_has(0);
  @$pb.TagNumber(1)
  void clearCorrelationId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get assistCode => $_getSZ(1);
  @$pb.TagNumber(2)
  set assistCode($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasAssistCode() => $_has(1);
  @$pb.TagNumber(2)
  void clearAssistCode() => $_clearField(2);
}

/// EdgeAssistCodeResult acknowledges one assist code registration or cancel.
class EdgeAssistCodeResult extends $pb.GeneratedMessage {
  factory EdgeAssistCodeResult({
    $core.String? correlationId,
    $core.bool? applied,
    $core.String? errorCode,
    $core.String? errorMessage,
    $3.EdgeLocator? edgeLocator,
  }) {
    final result = EdgeAssistCodeResult._();
    if (correlationId != null) result.correlationId = correlationId;
    if (applied != null) result.applied = applied;
    if (errorCode != null) result.errorCode = errorCode;
    if (errorMessage != null) result.errorMessage = errorMessage;
    if (edgeLocator != null) result.edgeLocator = edgeLocator;
    return result;
  }

  EdgeAssistCodeResult._();

  factory EdgeAssistCodeResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EdgeAssistCodeResult()..mergeFromBuffer(data, registry);
  factory EdgeAssistCodeResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EdgeAssistCodeResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EdgeAssistCodeResult',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: EdgeAssistCodeResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'correlationId')
    ..aOB(2, _omitFieldNames ? '' : 'applied')
    ..aOS(3, _omitFieldNames ? '' : 'errorCode')
    ..aOS(4, _omitFieldNames ? '' : 'errorMessage')
    ..aOM<$3.EdgeLocator>(5, _omitFieldNames ? '' : 'edgeLocator',
        subBuilder: $3.EdgeLocator.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EdgeAssistCodeResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EdgeAssistCodeResult copyWith(void Function(EdgeAssistCodeResult) updates) =>
      super.copyWith((message) => updates(message as EdgeAssistCodeResult))
          as EdgeAssistCodeResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EdgeAssistCodeResult() / EdgeAssistCodeResult.new instead')
  static EdgeAssistCodeResult create() => EdgeAssistCodeResult._();
  static $pb.GeneratedMessage $_createMessage() => EdgeAssistCodeResult._();
  @$core.override
  EdgeAssistCodeResult createEmptyInstance() => EdgeAssistCodeResult._();
  @$core.pragma('dart2js:noInline')
  static EdgeAssistCodeResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EdgeAssistCodeResult>(
          EdgeAssistCodeResult.$_createMessage);
  static EdgeAssistCodeResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get correlationId => $_getSZ(0);
  @$pb.TagNumber(1)
  set correlationId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCorrelationId() => $_has(0);
  @$pb.TagNumber(1)
  void clearCorrelationId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get applied => $_getBF(1);
  @$pb.TagNumber(2)
  set applied($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasApplied() => $_has(1);
  @$pb.TagNumber(2)
  void clearApplied() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get errorCode => $_getSZ(2);
  @$pb.TagNumber(3)
  set errorCode($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasErrorCode() => $_has(2);
  @$pb.TagNumber(3)
  void clearErrorCode() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get errorMessage => $_getSZ(3);
  @$pb.TagNumber(4)
  set errorMessage($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasErrorMessage() => $_has(3);
  @$pb.TagNumber(4)
  void clearErrorMessage() => $_clearField(4);

  @$pb.TagNumber(5)
  $3.EdgeLocator get edgeLocator => $_getN(4);
  @$pb.TagNumber(5)
  set edgeLocator($3.EdgeLocator value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasEdgeLocator() => $_has(4);
  @$pb.TagNumber(5)
  void clearEdgeLocator() => $_clearField(5);
  @$pb.TagNumber(5)
  $3.EdgeLocator ensureEdgeLocator() => $_ensure(4);
}

/// DaemonLifecycleCommand 要求当前 Agent generation 应用最新持久状态。
class DaemonLifecycleCommand extends $pb.GeneratedMessage {
  factory DaemonLifecycleCommand({
    $3.DaemonStateRecord? daemonState,
    $fixnum.Int64? agentGeneration,
  }) {
    final result = DaemonLifecycleCommand._();
    if (daemonState != null) result.daemonState = daemonState;
    if (agentGeneration != null) result.agentGeneration = agentGeneration;
    return result;
  }

  DaemonLifecycleCommand._();

  factory DaemonLifecycleCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DaemonLifecycleCommand()..mergeFromBuffer(data, registry);
  factory DaemonLifecycleCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DaemonLifecycleCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DaemonLifecycleCommand',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: DaemonLifecycleCommand.$_createMessage)
    ..aOM<$3.DaemonStateRecord>(1, _omitFieldNames ? '' : 'daemonState',
        subBuilder: $3.DaemonStateRecord.$_createMessage)
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'agentGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DaemonLifecycleCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DaemonLifecycleCommand copyWith(
          void Function(DaemonLifecycleCommand) updates) =>
      super.copyWith((message) => updates(message as DaemonLifecycleCommand))
          as DaemonLifecycleCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DaemonLifecycleCommand() / DaemonLifecycleCommand.new instead')
  static DaemonLifecycleCommand create() => DaemonLifecycleCommand._();
  static $pb.GeneratedMessage $_createMessage() => DaemonLifecycleCommand._();
  @$core.override
  DaemonLifecycleCommand createEmptyInstance() => DaemonLifecycleCommand._();
  @$core.pragma('dart2js:noInline')
  static DaemonLifecycleCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DaemonLifecycleCommand>(
          DaemonLifecycleCommand.$_createMessage);
  static DaemonLifecycleCommand? _defaultInstance;

  @$pb.TagNumber(1)
  $3.DaemonStateRecord get daemonState => $_getN(0);
  @$pb.TagNumber(1)
  set daemonState($3.DaemonStateRecord value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasDaemonState() => $_has(0);
  @$pb.TagNumber(1)
  void clearDaemonState() => $_clearField(1);
  @$pb.TagNumber(1)
  $3.DaemonStateRecord ensureDaemonState() => $_ensure(0);

  @$pb.TagNumber(2)
  $fixnum.Int64 get agentGeneration => $_getI64(1);
  @$pb.TagNumber(2)
  set agentGeneration($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasAgentGeneration() => $_has(1);
  @$pb.TagNumber(2)
  void clearAgentGeneration() => $_clearField(2);
}

/// DaemonLifecycleResult 在 Cloud peers 已按状态收敛后返回。
class DaemonLifecycleResult extends $pb.GeneratedMessage {
  factory DaemonLifecycleResult({
    $3.DaemonStateRecord? daemonState,
    $fixnum.Int64? agentGeneration,
    $core.bool? applied,
    $core.String? errorMessage,
  }) {
    final result = DaemonLifecycleResult._();
    if (daemonState != null) result.daemonState = daemonState;
    if (agentGeneration != null) result.agentGeneration = agentGeneration;
    if (applied != null) result.applied = applied;
    if (errorMessage != null) result.errorMessage = errorMessage;
    return result;
  }

  DaemonLifecycleResult._();

  factory DaemonLifecycleResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DaemonLifecycleResult()..mergeFromBuffer(data, registry);
  factory DaemonLifecycleResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DaemonLifecycleResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DaemonLifecycleResult',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: DaemonLifecycleResult.$_createMessage)
    ..aOM<$3.DaemonStateRecord>(1, _omitFieldNames ? '' : 'daemonState',
        subBuilder: $3.DaemonStateRecord.$_createMessage)
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'agentGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(3, _omitFieldNames ? '' : 'applied')
    ..aOS(4, _omitFieldNames ? '' : 'errorMessage')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DaemonLifecycleResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DaemonLifecycleResult copyWith(
          void Function(DaemonLifecycleResult) updates) =>
      super.copyWith((message) => updates(message as DaemonLifecycleResult))
          as DaemonLifecycleResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DaemonLifecycleResult() / DaemonLifecycleResult.new instead')
  static DaemonLifecycleResult create() => DaemonLifecycleResult._();
  static $pb.GeneratedMessage $_createMessage() => DaemonLifecycleResult._();
  @$core.override
  DaemonLifecycleResult createEmptyInstance() => DaemonLifecycleResult._();
  @$core.pragma('dart2js:noInline')
  static DaemonLifecycleResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DaemonLifecycleResult>(
          DaemonLifecycleResult.$_createMessage);
  static DaemonLifecycleResult? _defaultInstance;

  @$pb.TagNumber(1)
  $3.DaemonStateRecord get daemonState => $_getN(0);
  @$pb.TagNumber(1)
  set daemonState($3.DaemonStateRecord value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasDaemonState() => $_has(0);
  @$pb.TagNumber(1)
  void clearDaemonState() => $_clearField(1);
  @$pb.TagNumber(1)
  $3.DaemonStateRecord ensureDaemonState() => $_ensure(0);

  @$pb.TagNumber(2)
  $fixnum.Int64 get agentGeneration => $_getI64(1);
  @$pb.TagNumber(2)
  set agentGeneration($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasAgentGeneration() => $_has(1);
  @$pb.TagNumber(2)
  void clearAgentGeneration() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get applied => $_getBF(2);
  @$pb.TagNumber(3)
  set applied($core.bool value) => $_setBool(2, value);
  @$pb.TagNumber(3)
  $core.bool hasApplied() => $_has(2);
  @$pb.TagNumber(3)
  void clearApplied() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get errorMessage => $_getSZ(3);
  @$pb.TagNumber(4)
  set errorMessage($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasErrorMessage() => $_has(3);
  @$pb.TagNumber(4)
  void clearErrorMessage() => $_clearField(4);
}

/// DaemonEdgeReselectCommand 让 daemon 立即测速并刷新 binding；不会重启 daemon 进程。
class DaemonEdgeReselectCommand extends $pb.GeneratedMessage {
  factory DaemonEdgeReselectCommand({
    $fixnum.Int64? agentGeneration,
    $fixnum.Int64? preferenceRevision,
  }) {
    final result = DaemonEdgeReselectCommand._();
    if (agentGeneration != null) result.agentGeneration = agentGeneration;
    if (preferenceRevision != null)
      result.preferenceRevision = preferenceRevision;
    return result;
  }

  DaemonEdgeReselectCommand._();

  factory DaemonEdgeReselectCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DaemonEdgeReselectCommand()..mergeFromBuffer(data, registry);
  factory DaemonEdgeReselectCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DaemonEdgeReselectCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DaemonEdgeReselectCommand',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: DaemonEdgeReselectCommand.$_createMessage)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'agentGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'preferenceRevision', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DaemonEdgeReselectCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DaemonEdgeReselectCommand copyWith(
          void Function(DaemonEdgeReselectCommand) updates) =>
      super.copyWith((message) => updates(message as DaemonEdgeReselectCommand))
          as DaemonEdgeReselectCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DaemonEdgeReselectCommand() / DaemonEdgeReselectCommand.new instead')
  static DaemonEdgeReselectCommand create() => DaemonEdgeReselectCommand._();
  static $pb.GeneratedMessage $_createMessage() =>
      DaemonEdgeReselectCommand._();
  @$core.override
  DaemonEdgeReselectCommand createEmptyInstance() =>
      DaemonEdgeReselectCommand._();
  @$core.pragma('dart2js:noInline')
  static DaemonEdgeReselectCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DaemonEdgeReselectCommand>(
          DaemonEdgeReselectCommand.$_createMessage);
  static DaemonEdgeReselectCommand? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get agentGeneration => $_getI64(0);
  @$pb.TagNumber(1)
  set agentGeneration($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasAgentGeneration() => $_has(0);
  @$pb.TagNumber(1)
  void clearAgentGeneration() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get preferenceRevision => $_getI64(1);
  @$pb.TagNumber(2)
  set preferenceRevision($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPreferenceRevision() => $_has(1);
  @$pb.TagNumber(2)
  void clearPreferenceRevision() => $_clearField(2);
}

/// DaemonSubjectRevocationCommand carries durable account-subject revocations
/// from Edge to the owning daemon. The payload never contains account tokens.
class DaemonSubjectRevocationCommand extends $pb.GeneratedMessage {
  factory DaemonSubjectRevocationCommand({
    $fixnum.Int64? agentGeneration,
    $core.Iterable<$5.AccountSubjectRevocation>? revocations,
  }) {
    final result = DaemonSubjectRevocationCommand._();
    if (agentGeneration != null) result.agentGeneration = agentGeneration;
    if (revocations != null) result.revocations.addAll(revocations);
    return result;
  }

  DaemonSubjectRevocationCommand._();

  factory DaemonSubjectRevocationCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DaemonSubjectRevocationCommand()..mergeFromBuffer(data, registry);
  factory DaemonSubjectRevocationCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DaemonSubjectRevocationCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DaemonSubjectRevocationCommand',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: DaemonSubjectRevocationCommand.$_createMessage)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'agentGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..pPM<$5.AccountSubjectRevocation>(2, _omitFieldNames ? '' : 'revocations',
        subBuilder: $5.AccountSubjectRevocation.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DaemonSubjectRevocationCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DaemonSubjectRevocationCommand copyWith(
          void Function(DaemonSubjectRevocationCommand) updates) =>
      super.copyWith(
              (message) => updates(message as DaemonSubjectRevocationCommand))
          as DaemonSubjectRevocationCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DaemonSubjectRevocationCommand() / DaemonSubjectRevocationCommand.new instead')
  static DaemonSubjectRevocationCommand create() =>
      DaemonSubjectRevocationCommand._();
  static $pb.GeneratedMessage $_createMessage() =>
      DaemonSubjectRevocationCommand._();
  @$core.override
  DaemonSubjectRevocationCommand createEmptyInstance() =>
      DaemonSubjectRevocationCommand._();
  @$core.pragma('dart2js:noInline')
  static DaemonSubjectRevocationCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DaemonSubjectRevocationCommand>(
          DaemonSubjectRevocationCommand.$_createMessage);
  static DaemonSubjectRevocationCommand? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get agentGeneration => $_getI64(0);
  @$pb.TagNumber(1)
  set agentGeneration($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasAgentGeneration() => $_has(0);
  @$pb.TagNumber(1)
  void clearAgentGeneration() => $_clearField(1);

  @$pb.TagNumber(2)
  $pb.PbList<$5.AccountSubjectRevocation> get revocations => $_getList(1);
}

/// DaemonSubjectRevocationResult reports the daemon's durable cursor after a
/// best-effort batch. applied=false means no new cursor was persisted; Edge must
/// replay from the previous cursor, which is idempotent.
class DaemonSubjectRevocationResult extends $pb.GeneratedMessage {
  factory DaemonSubjectRevocationResult({
    $fixnum.Int64? agentGeneration,
    $fixnum.Int64? appliedRevocationSeq,
    $core.bool? applied,
    $core.String? errorMessage,
  }) {
    final result = DaemonSubjectRevocationResult._();
    if (agentGeneration != null) result.agentGeneration = agentGeneration;
    if (appliedRevocationSeq != null)
      result.appliedRevocationSeq = appliedRevocationSeq;
    if (applied != null) result.applied = applied;
    if (errorMessage != null) result.errorMessage = errorMessage;
    return result;
  }

  DaemonSubjectRevocationResult._();

  factory DaemonSubjectRevocationResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DaemonSubjectRevocationResult()..mergeFromBuffer(data, registry);
  factory DaemonSubjectRevocationResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DaemonSubjectRevocationResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DaemonSubjectRevocationResult',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: DaemonSubjectRevocationResult.$_createMessage)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'agentGeneration', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'appliedRevocationSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(3, _omitFieldNames ? '' : 'applied')
    ..aOS(4, _omitFieldNames ? '' : 'errorMessage')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DaemonSubjectRevocationResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DaemonSubjectRevocationResult copyWith(
          void Function(DaemonSubjectRevocationResult) updates) =>
      super.copyWith(
              (message) => updates(message as DaemonSubjectRevocationResult))
          as DaemonSubjectRevocationResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DaemonSubjectRevocationResult() / DaemonSubjectRevocationResult.new instead')
  static DaemonSubjectRevocationResult create() =>
      DaemonSubjectRevocationResult._();
  static $pb.GeneratedMessage $_createMessage() =>
      DaemonSubjectRevocationResult._();
  @$core.override
  DaemonSubjectRevocationResult createEmptyInstance() =>
      DaemonSubjectRevocationResult._();
  @$core.pragma('dart2js:noInline')
  static DaemonSubjectRevocationResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DaemonSubjectRevocationResult>(
          DaemonSubjectRevocationResult.$_createMessage);
  static DaemonSubjectRevocationResult? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get agentGeneration => $_getI64(0);
  @$pb.TagNumber(1)
  set agentGeneration($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasAgentGeneration() => $_has(0);
  @$pb.TagNumber(1)
  void clearAgentGeneration() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get appliedRevocationSeq => $_getI64(1);
  @$pb.TagNumber(2)
  set appliedRevocationSeq($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasAppliedRevocationSeq() => $_has(1);
  @$pb.TagNumber(2)
  void clearAppliedRevocationSeq() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get applied => $_getBF(2);
  @$pb.TagNumber(3)
  set applied($core.bool value) => $_setBool(2, value);
  @$pb.TagNumber(3)
  $core.bool hasApplied() => $_has(2);
  @$pb.TagNumber(3)
  void clearApplied() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get errorMessage => $_getSZ(3);
  @$pb.TagNumber(4)
  set errorMessage($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasErrorMessage() => $_has(3);
  @$pb.TagNumber(4)
  void clearErrorMessage() => $_clearField(4);
}

enum AgentEvent_Payload {
  hello,
  heartbeat,
  answer,
  rejected,
  authorization,
  lifecycleResult,
  assistCodeRegister,
  assistCodeCancel,
  daemonSubjectRevocationResult,
  notSet
}

class AgentEvent extends $pb.GeneratedMessage {
  factory AgentEvent({
    $core.int? protocolVersion,
    $core.String? messageId,
    $core.String? senderId,
    $core.String? bootId,
    $core.String? connectionId,
    $fixnum.Int64? streamSeq,
    $4.Timestamp? sentAt,
    AgentHello? hello,
    AgentHeartbeat? heartbeat,
    AgentAnswer? answer,
    AgentSignalRejected? rejected,
    AgentAuthorizationResult? authorization,
    DaemonLifecycleResult? lifecycleResult,
    AgentAssistCodeRegister? assistCodeRegister,
    AgentAssistCodeCancel? assistCodeCancel,
    DaemonSubjectRevocationResult? daemonSubjectRevocationResult,
  }) {
    final result = AgentEvent._();
    if (protocolVersion != null) result.protocolVersion = protocolVersion;
    if (messageId != null) result.messageId = messageId;
    if (senderId != null) result.senderId = senderId;
    if (bootId != null) result.bootId = bootId;
    if (connectionId != null) result.connectionId = connectionId;
    if (streamSeq != null) result.streamSeq = streamSeq;
    if (sentAt != null) result.sentAt = sentAt;
    if (hello != null) result.hello = hello;
    if (heartbeat != null) result.heartbeat = heartbeat;
    if (answer != null) result.answer = answer;
    if (rejected != null) result.rejected = rejected;
    if (authorization != null) result.authorization = authorization;
    if (lifecycleResult != null) result.lifecycleResult = lifecycleResult;
    if (assistCodeRegister != null)
      result.assistCodeRegister = assistCodeRegister;
    if (assistCodeCancel != null) result.assistCodeCancel = assistCodeCancel;
    if (daemonSubjectRevocationResult != null)
      result.daemonSubjectRevocationResult = daemonSubjectRevocationResult;
    return result;
  }

  AgentEvent._();

  factory AgentEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentEvent()..mergeFromBuffer(data, registry);
  factory AgentEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AgentEvent()..mergeFromJson(json, registry);

  static const $core.Map<$core.int, AgentEvent_Payload>
      _AgentEvent_PayloadByTag = {
    20: AgentEvent_Payload.hello,
    21: AgentEvent_Payload.heartbeat,
    22: AgentEvent_Payload.answer,
    23: AgentEvent_Payload.rejected,
    24: AgentEvent_Payload.authorization,
    25: AgentEvent_Payload.lifecycleResult,
    26: AgentEvent_Payload.assistCodeRegister,
    27: AgentEvent_Payload.assistCodeCancel,
    28: AgentEvent_Payload.daemonSubjectRevocationResult,
    0: AgentEvent_Payload.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AgentEvent',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: AgentEvent.$_createMessage)
    ..oo(0, [20, 21, 22, 23, 24, 25, 26, 27, 28])
    ..aI(1, _omitFieldNames ? '' : 'protocolVersion',
        fieldType: $pb.PbFieldType.OU3)
    ..aOS(2, _omitFieldNames ? '' : 'messageId')
    ..aOS(3, _omitFieldNames ? '' : 'senderId')
    ..aOS(4, _omitFieldNames ? '' : 'bootId')
    ..aOS(5, _omitFieldNames ? '' : 'connectionId')
    ..a<$fixnum.Int64>(
        6, _omitFieldNames ? '' : 'streamSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<$4.Timestamp>(7, _omitFieldNames ? '' : 'sentAt',
        subBuilder: $4.Timestamp.$_createMessage)
    ..aOM<AgentHello>(20, _omitFieldNames ? '' : 'hello',
        subBuilder: AgentHello.$_createMessage)
    ..aOM<AgentHeartbeat>(21, _omitFieldNames ? '' : 'heartbeat',
        subBuilder: AgentHeartbeat.$_createMessage)
    ..aOM<AgentAnswer>(22, _omitFieldNames ? '' : 'answer',
        subBuilder: AgentAnswer.$_createMessage)
    ..aOM<AgentSignalRejected>(23, _omitFieldNames ? '' : 'rejected',
        subBuilder: AgentSignalRejected.$_createMessage)
    ..aOM<AgentAuthorizationResult>(24, _omitFieldNames ? '' : 'authorization',
        subBuilder: AgentAuthorizationResult.$_createMessage)
    ..aOM<DaemonLifecycleResult>(25, _omitFieldNames ? '' : 'lifecycleResult',
        subBuilder: DaemonLifecycleResult.$_createMessage)
    ..aOM<AgentAssistCodeRegister>(
        26, _omitFieldNames ? '' : 'assistCodeRegister',
        subBuilder: AgentAssistCodeRegister.$_createMessage)
    ..aOM<AgentAssistCodeCancel>(27, _omitFieldNames ? '' : 'assistCodeCancel',
        subBuilder: AgentAssistCodeCancel.$_createMessage)
    ..aOM<DaemonSubjectRevocationResult>(
        28, _omitFieldNames ? '' : 'daemonSubjectRevocationResult',
        subBuilder: DaemonSubjectRevocationResult.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AgentEvent copyWith(void Function(AgentEvent) updates) =>
      super.copyWith((message) => updates(message as AgentEvent)) as AgentEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use AgentEvent() / AgentEvent.new instead')
  static AgentEvent create() => AgentEvent._();
  static $pb.GeneratedMessage $_createMessage() => AgentEvent._();
  @$core.override
  AgentEvent createEmptyInstance() => AgentEvent._();
  @$core.pragma('dart2js:noInline')
  static AgentEvent getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AgentEvent>(AgentEvent.$_createMessage);
  static AgentEvent? _defaultInstance;

  @$pb.TagNumber(20)
  @$pb.TagNumber(21)
  @$pb.TagNumber(22)
  @$pb.TagNumber(23)
  @$pb.TagNumber(24)
  @$pb.TagNumber(25)
  @$pb.TagNumber(26)
  @$pb.TagNumber(27)
  @$pb.TagNumber(28)
  AgentEvent_Payload whichPayload() =>
      _AgentEvent_PayloadByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(20)
  @$pb.TagNumber(21)
  @$pb.TagNumber(22)
  @$pb.TagNumber(23)
  @$pb.TagNumber(24)
  @$pb.TagNumber(25)
  @$pb.TagNumber(26)
  @$pb.TagNumber(27)
  @$pb.TagNumber(28)
  void clearPayload() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  $core.int get protocolVersion => $_getIZ(0);
  @$pb.TagNumber(1)
  set protocolVersion($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasProtocolVersion() => $_has(0);
  @$pb.TagNumber(1)
  void clearProtocolVersion() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get messageId => $_getSZ(1);
  @$pb.TagNumber(2)
  set messageId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasMessageId() => $_has(1);
  @$pb.TagNumber(2)
  void clearMessageId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get senderId => $_getSZ(2);
  @$pb.TagNumber(3)
  set senderId($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasSenderId() => $_has(2);
  @$pb.TagNumber(3)
  void clearSenderId() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get bootId => $_getSZ(3);
  @$pb.TagNumber(4)
  set bootId($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasBootId() => $_has(3);
  @$pb.TagNumber(4)
  void clearBootId() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get connectionId => $_getSZ(4);
  @$pb.TagNumber(5)
  set connectionId($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasConnectionId() => $_has(4);
  @$pb.TagNumber(5)
  void clearConnectionId() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get streamSeq => $_getI64(5);
  @$pb.TagNumber(6)
  set streamSeq($fixnum.Int64 value) => $_setInt64(5, value);
  @$pb.TagNumber(6)
  $core.bool hasStreamSeq() => $_has(5);
  @$pb.TagNumber(6)
  void clearStreamSeq() => $_clearField(6);

  @$pb.TagNumber(7)
  $4.Timestamp get sentAt => $_getN(6);
  @$pb.TagNumber(7)
  set sentAt($4.Timestamp value) => $_setField(7, value);
  @$pb.TagNumber(7)
  $core.bool hasSentAt() => $_has(6);
  @$pb.TagNumber(7)
  void clearSentAt() => $_clearField(7);
  @$pb.TagNumber(7)
  $4.Timestamp ensureSentAt() => $_ensure(6);

  @$pb.TagNumber(20)
  AgentHello get hello => $_getN(7);
  @$pb.TagNumber(20)
  set hello(AgentHello value) => $_setField(20, value);
  @$pb.TagNumber(20)
  $core.bool hasHello() => $_has(7);
  @$pb.TagNumber(20)
  void clearHello() => $_clearField(20);
  @$pb.TagNumber(20)
  AgentHello ensureHello() => $_ensure(7);

  @$pb.TagNumber(21)
  AgentHeartbeat get heartbeat => $_getN(8);
  @$pb.TagNumber(21)
  set heartbeat(AgentHeartbeat value) => $_setField(21, value);
  @$pb.TagNumber(21)
  $core.bool hasHeartbeat() => $_has(8);
  @$pb.TagNumber(21)
  void clearHeartbeat() => $_clearField(21);
  @$pb.TagNumber(21)
  AgentHeartbeat ensureHeartbeat() => $_ensure(8);

  @$pb.TagNumber(22)
  AgentAnswer get answer => $_getN(9);
  @$pb.TagNumber(22)
  set answer(AgentAnswer value) => $_setField(22, value);
  @$pb.TagNumber(22)
  $core.bool hasAnswer() => $_has(9);
  @$pb.TagNumber(22)
  void clearAnswer() => $_clearField(22);
  @$pb.TagNumber(22)
  AgentAnswer ensureAnswer() => $_ensure(9);

  @$pb.TagNumber(23)
  AgentSignalRejected get rejected => $_getN(10);
  @$pb.TagNumber(23)
  set rejected(AgentSignalRejected value) => $_setField(23, value);
  @$pb.TagNumber(23)
  $core.bool hasRejected() => $_has(10);
  @$pb.TagNumber(23)
  void clearRejected() => $_clearField(23);
  @$pb.TagNumber(23)
  AgentSignalRejected ensureRejected() => $_ensure(10);

  @$pb.TagNumber(24)
  AgentAuthorizationResult get authorization => $_getN(11);
  @$pb.TagNumber(24)
  set authorization(AgentAuthorizationResult value) => $_setField(24, value);
  @$pb.TagNumber(24)
  $core.bool hasAuthorization() => $_has(11);
  @$pb.TagNumber(24)
  void clearAuthorization() => $_clearField(24);
  @$pb.TagNumber(24)
  AgentAuthorizationResult ensureAuthorization() => $_ensure(11);

  @$pb.TagNumber(25)
  DaemonLifecycleResult get lifecycleResult => $_getN(12);
  @$pb.TagNumber(25)
  set lifecycleResult(DaemonLifecycleResult value) => $_setField(25, value);
  @$pb.TagNumber(25)
  $core.bool hasLifecycleResult() => $_has(12);
  @$pb.TagNumber(25)
  void clearLifecycleResult() => $_clearField(25);
  @$pb.TagNumber(25)
  DaemonLifecycleResult ensureLifecycleResult() => $_ensure(12);

  @$pb.TagNumber(26)
  AgentAssistCodeRegister get assistCodeRegister => $_getN(13);
  @$pb.TagNumber(26)
  set assistCodeRegister(AgentAssistCodeRegister value) =>
      $_setField(26, value);
  @$pb.TagNumber(26)
  $core.bool hasAssistCodeRegister() => $_has(13);
  @$pb.TagNumber(26)
  void clearAssistCodeRegister() => $_clearField(26);
  @$pb.TagNumber(26)
  AgentAssistCodeRegister ensureAssistCodeRegister() => $_ensure(13);

  @$pb.TagNumber(27)
  AgentAssistCodeCancel get assistCodeCancel => $_getN(14);
  @$pb.TagNumber(27)
  set assistCodeCancel(AgentAssistCodeCancel value) => $_setField(27, value);
  @$pb.TagNumber(27)
  $core.bool hasAssistCodeCancel() => $_has(14);
  @$pb.TagNumber(27)
  void clearAssistCodeCancel() => $_clearField(27);
  @$pb.TagNumber(27)
  AgentAssistCodeCancel ensureAssistCodeCancel() => $_ensure(14);

  @$pb.TagNumber(28)
  DaemonSubjectRevocationResult get daemonSubjectRevocationResult => $_getN(15);
  @$pb.TagNumber(28)
  set daemonSubjectRevocationResult(DaemonSubjectRevocationResult value) =>
      $_setField(28, value);
  @$pb.TagNumber(28)
  $core.bool hasDaemonSubjectRevocationResult() => $_has(15);
  @$pb.TagNumber(28)
  void clearDaemonSubjectRevocationResult() => $_clearField(28);
  @$pb.TagNumber(28)
  DaemonSubjectRevocationResult ensureDaemonSubjectRevocationResult() =>
      $_ensure(15);
}

enum EdgeCommand_Payload {
  ready,
  offer,
  authorize,
  challenge,
  lifecycle,
  edgeReselect,
  assistCodeResult,
  daemonSubjectRevocation,
  notSet
}

class EdgeCommand extends $pb.GeneratedMessage {
  factory EdgeCommand({
    $core.int? protocolVersion,
    $core.String? messageId,
    $core.String? senderId,
    $core.String? bootId,
    $core.String? connectionId,
    $fixnum.Int64? streamSeq,
    $4.Timestamp? sentAt,
    AgentReady? ready,
    AgentOffer? offer,
    AgentAuthorize? authorize,
    $0.EdgeChallenge? challenge,
    DaemonLifecycleCommand? lifecycle,
    DaemonEdgeReselectCommand? edgeReselect,
    EdgeAssistCodeResult? assistCodeResult,
    DaemonSubjectRevocationCommand? daemonSubjectRevocation,
  }) {
    final result = EdgeCommand._();
    if (protocolVersion != null) result.protocolVersion = protocolVersion;
    if (messageId != null) result.messageId = messageId;
    if (senderId != null) result.senderId = senderId;
    if (bootId != null) result.bootId = bootId;
    if (connectionId != null) result.connectionId = connectionId;
    if (streamSeq != null) result.streamSeq = streamSeq;
    if (sentAt != null) result.sentAt = sentAt;
    if (ready != null) result.ready = ready;
    if (offer != null) result.offer = offer;
    if (authorize != null) result.authorize = authorize;
    if (challenge != null) result.challenge = challenge;
    if (lifecycle != null) result.lifecycle = lifecycle;
    if (edgeReselect != null) result.edgeReselect = edgeReselect;
    if (assistCodeResult != null) result.assistCodeResult = assistCodeResult;
    if (daemonSubjectRevocation != null)
      result.daemonSubjectRevocation = daemonSubjectRevocation;
    return result;
  }

  EdgeCommand._();

  factory EdgeCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EdgeCommand()..mergeFromBuffer(data, registry);
  factory EdgeCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EdgeCommand()..mergeFromJson(json, registry);

  static const $core.Map<$core.int, EdgeCommand_Payload>
      _EdgeCommand_PayloadByTag = {
    20: EdgeCommand_Payload.ready,
    21: EdgeCommand_Payload.offer,
    22: EdgeCommand_Payload.authorize,
    23: EdgeCommand_Payload.challenge,
    24: EdgeCommand_Payload.lifecycle,
    25: EdgeCommand_Payload.edgeReselect,
    26: EdgeCommand_Payload.assistCodeResult,
    27: EdgeCommand_Payload.daemonSubjectRevocation,
    0: EdgeCommand_Payload.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EdgeCommand',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: EdgeCommand.$_createMessage)
    ..oo(0, [20, 21, 22, 23, 24, 25, 26, 27])
    ..aI(1, _omitFieldNames ? '' : 'protocolVersion',
        fieldType: $pb.PbFieldType.OU3)
    ..aOS(2, _omitFieldNames ? '' : 'messageId')
    ..aOS(3, _omitFieldNames ? '' : 'senderId')
    ..aOS(4, _omitFieldNames ? '' : 'bootId')
    ..aOS(5, _omitFieldNames ? '' : 'connectionId')
    ..a<$fixnum.Int64>(
        6, _omitFieldNames ? '' : 'streamSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<$4.Timestamp>(7, _omitFieldNames ? '' : 'sentAt',
        subBuilder: $4.Timestamp.$_createMessage)
    ..aOM<AgentReady>(20, _omitFieldNames ? '' : 'ready',
        subBuilder: AgentReady.$_createMessage)
    ..aOM<AgentOffer>(21, _omitFieldNames ? '' : 'offer',
        subBuilder: AgentOffer.$_createMessage)
    ..aOM<AgentAuthorize>(22, _omitFieldNames ? '' : 'authorize',
        subBuilder: AgentAuthorize.$_createMessage)
    ..aOM<$0.EdgeChallenge>(23, _omitFieldNames ? '' : 'challenge',
        subBuilder: $0.EdgeChallenge.$_createMessage)
    ..aOM<DaemonLifecycleCommand>(24, _omitFieldNames ? '' : 'lifecycle',
        subBuilder: DaemonLifecycleCommand.$_createMessage)
    ..aOM<DaemonEdgeReselectCommand>(25, _omitFieldNames ? '' : 'edgeReselect',
        subBuilder: DaemonEdgeReselectCommand.$_createMessage)
    ..aOM<EdgeAssistCodeResult>(26, _omitFieldNames ? '' : 'assistCodeResult',
        subBuilder: EdgeAssistCodeResult.$_createMessage)
    ..aOM<DaemonSubjectRevocationCommand>(
        27, _omitFieldNames ? '' : 'daemonSubjectRevocation',
        subBuilder: DaemonSubjectRevocationCommand.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EdgeCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EdgeCommand copyWith(void Function(EdgeCommand) updates) =>
      super.copyWith((message) => updates(message as EdgeCommand))
          as EdgeCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use EdgeCommand() / EdgeCommand.new instead')
  static EdgeCommand create() => EdgeCommand._();
  static $pb.GeneratedMessage $_createMessage() => EdgeCommand._();
  @$core.override
  EdgeCommand createEmptyInstance() => EdgeCommand._();
  @$core.pragma('dart2js:noInline')
  static EdgeCommand getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<EdgeCommand>(
          EdgeCommand.$_createMessage);
  static EdgeCommand? _defaultInstance;

  @$pb.TagNumber(20)
  @$pb.TagNumber(21)
  @$pb.TagNumber(22)
  @$pb.TagNumber(23)
  @$pb.TagNumber(24)
  @$pb.TagNumber(25)
  @$pb.TagNumber(26)
  @$pb.TagNumber(27)
  EdgeCommand_Payload whichPayload() =>
      _EdgeCommand_PayloadByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(20)
  @$pb.TagNumber(21)
  @$pb.TagNumber(22)
  @$pb.TagNumber(23)
  @$pb.TagNumber(24)
  @$pb.TagNumber(25)
  @$pb.TagNumber(26)
  @$pb.TagNumber(27)
  void clearPayload() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  $core.int get protocolVersion => $_getIZ(0);
  @$pb.TagNumber(1)
  set protocolVersion($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasProtocolVersion() => $_has(0);
  @$pb.TagNumber(1)
  void clearProtocolVersion() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get messageId => $_getSZ(1);
  @$pb.TagNumber(2)
  set messageId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasMessageId() => $_has(1);
  @$pb.TagNumber(2)
  void clearMessageId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get senderId => $_getSZ(2);
  @$pb.TagNumber(3)
  set senderId($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasSenderId() => $_has(2);
  @$pb.TagNumber(3)
  void clearSenderId() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get bootId => $_getSZ(3);
  @$pb.TagNumber(4)
  set bootId($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasBootId() => $_has(3);
  @$pb.TagNumber(4)
  void clearBootId() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get connectionId => $_getSZ(4);
  @$pb.TagNumber(5)
  set connectionId($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasConnectionId() => $_has(4);
  @$pb.TagNumber(5)
  void clearConnectionId() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get streamSeq => $_getI64(5);
  @$pb.TagNumber(6)
  set streamSeq($fixnum.Int64 value) => $_setInt64(5, value);
  @$pb.TagNumber(6)
  $core.bool hasStreamSeq() => $_has(5);
  @$pb.TagNumber(6)
  void clearStreamSeq() => $_clearField(6);

  @$pb.TagNumber(7)
  $4.Timestamp get sentAt => $_getN(6);
  @$pb.TagNumber(7)
  set sentAt($4.Timestamp value) => $_setField(7, value);
  @$pb.TagNumber(7)
  $core.bool hasSentAt() => $_has(6);
  @$pb.TagNumber(7)
  void clearSentAt() => $_clearField(7);
  @$pb.TagNumber(7)
  $4.Timestamp ensureSentAt() => $_ensure(6);

  @$pb.TagNumber(20)
  AgentReady get ready => $_getN(7);
  @$pb.TagNumber(20)
  set ready(AgentReady value) => $_setField(20, value);
  @$pb.TagNumber(20)
  $core.bool hasReady() => $_has(7);
  @$pb.TagNumber(20)
  void clearReady() => $_clearField(20);
  @$pb.TagNumber(20)
  AgentReady ensureReady() => $_ensure(7);

  @$pb.TagNumber(21)
  AgentOffer get offer => $_getN(8);
  @$pb.TagNumber(21)
  set offer(AgentOffer value) => $_setField(21, value);
  @$pb.TagNumber(21)
  $core.bool hasOffer() => $_has(8);
  @$pb.TagNumber(21)
  void clearOffer() => $_clearField(21);
  @$pb.TagNumber(21)
  AgentOffer ensureOffer() => $_ensure(8);

  @$pb.TagNumber(22)
  AgentAuthorize get authorize => $_getN(9);
  @$pb.TagNumber(22)
  set authorize(AgentAuthorize value) => $_setField(22, value);
  @$pb.TagNumber(22)
  $core.bool hasAuthorize() => $_has(9);
  @$pb.TagNumber(22)
  void clearAuthorize() => $_clearField(22);
  @$pb.TagNumber(22)
  AgentAuthorize ensureAuthorize() => $_ensure(9);

  @$pb.TagNumber(23)
  $0.EdgeChallenge get challenge => $_getN(10);
  @$pb.TagNumber(23)
  set challenge($0.EdgeChallenge value) => $_setField(23, value);
  @$pb.TagNumber(23)
  $core.bool hasChallenge() => $_has(10);
  @$pb.TagNumber(23)
  void clearChallenge() => $_clearField(23);
  @$pb.TagNumber(23)
  $0.EdgeChallenge ensureChallenge() => $_ensure(10);

  @$pb.TagNumber(24)
  DaemonLifecycleCommand get lifecycle => $_getN(11);
  @$pb.TagNumber(24)
  set lifecycle(DaemonLifecycleCommand value) => $_setField(24, value);
  @$pb.TagNumber(24)
  $core.bool hasLifecycle() => $_has(11);
  @$pb.TagNumber(24)
  void clearLifecycle() => $_clearField(24);
  @$pb.TagNumber(24)
  DaemonLifecycleCommand ensureLifecycle() => $_ensure(11);

  @$pb.TagNumber(25)
  DaemonEdgeReselectCommand get edgeReselect => $_getN(12);
  @$pb.TagNumber(25)
  set edgeReselect(DaemonEdgeReselectCommand value) => $_setField(25, value);
  @$pb.TagNumber(25)
  $core.bool hasEdgeReselect() => $_has(12);
  @$pb.TagNumber(25)
  void clearEdgeReselect() => $_clearField(25);
  @$pb.TagNumber(25)
  DaemonEdgeReselectCommand ensureEdgeReselect() => $_ensure(12);

  @$pb.TagNumber(26)
  EdgeAssistCodeResult get assistCodeResult => $_getN(13);
  @$pb.TagNumber(26)
  set assistCodeResult(EdgeAssistCodeResult value) => $_setField(26, value);
  @$pb.TagNumber(26)
  $core.bool hasAssistCodeResult() => $_has(13);
  @$pb.TagNumber(26)
  void clearAssistCodeResult() => $_clearField(26);
  @$pb.TagNumber(26)
  EdgeAssistCodeResult ensureAssistCodeResult() => $_ensure(13);

  @$pb.TagNumber(27)
  DaemonSubjectRevocationCommand get daemonSubjectRevocation => $_getN(14);
  @$pb.TagNumber(27)
  set daemonSubjectRevocation(DaemonSubjectRevocationCommand value) =>
      $_setField(27, value);
  @$pb.TagNumber(27)
  $core.bool hasDaemonSubjectRevocation() => $_has(14);
  @$pb.TagNumber(27)
  void clearDaemonSubjectRevocation() => $_clearField(27);
  @$pb.TagNumber(27)
  DaemonSubjectRevocationCommand ensureDaemonSubjectRevocation() =>
      $_ensure(14);
}

/// AgentGateway 是 daemon 到单个 Edge 的唯一长连接控制流。
class AgentGatewayApi {
  final $pb.RpcClient _client;

  AgentGatewayApi(this._client);

  $async.Future<EdgeCommand> connect(
          $pb.ClientContext? ctx, AgentEvent request) =>
      _client.invoke<EdgeCommand>(
          ctx, 'AgentGateway', 'Connect', request, EdgeCommand());
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
