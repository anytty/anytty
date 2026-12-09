// This is a generated file - do not edit.
//
// Generated from remoteauthpb/remote_auth.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;

/// AuthErrorCode 是端到端授权失败时允许返回给对端的稳定分类。
/// detail 必须脱敏，不能暴露 grant 是否对应某个已存在 terminal。
class AuthErrorCode extends $pb.ProtobufEnum {
  static const AuthErrorCode AUTH_ERROR_CODE_UNSPECIFIED =
      AuthErrorCode._(0, _omitEnumNames ? '' : 'AUTH_ERROR_CODE_UNSPECIFIED');
  static const AuthErrorCode AUTH_ERROR_CODE_PROTOCOL =
      AuthErrorCode._(1, _omitEnumNames ? '' : 'AUTH_ERROR_CODE_PROTOCOL');
  static const AuthErrorCode AUTH_ERROR_CODE_DEVICE_IDENTITY_MISMATCH =
      AuthErrorCode._(
          2, _omitEnumNames ? '' : 'AUTH_ERROR_CODE_DEVICE_IDENTITY_MISMATCH');
  static const AuthErrorCode AUTH_ERROR_CODE_CAPABILITY_INVALID =
      AuthErrorCode._(
          3, _omitEnumNames ? '' : 'AUTH_ERROR_CODE_CAPABILITY_INVALID');
  static const AuthErrorCode AUTH_ERROR_CODE_CAPABILITY_EXPIRED =
      AuthErrorCode._(
          4, _omitEnumNames ? '' : 'AUTH_ERROR_CODE_CAPABILITY_EXPIRED');
  static const AuthErrorCode AUTH_ERROR_CODE_CAPABILITY_REVOKED =
      AuthErrorCode._(
          5, _omitEnumNames ? '' : 'AUTH_ERROR_CODE_CAPABILITY_REVOKED');
  static const AuthErrorCode AUTH_ERROR_CODE_CAPABILITY_PROOF_INVALID =
      AuthErrorCode._(
          6, _omitEnumNames ? '' : 'AUTH_ERROR_CODE_CAPABILITY_PROOF_INVALID');
  static const AuthErrorCode AUTH_ERROR_CODE_SCOPE_INVALID =
      AuthErrorCode._(7, _omitEnumNames ? '' : 'AUTH_ERROR_CODE_SCOPE_INVALID');
  static const AuthErrorCode AUTH_ERROR_CODE_REPLAYED =
      AuthErrorCode._(8, _omitEnumNames ? '' : 'AUTH_ERROR_CODE_REPLAYED');
  static const AuthErrorCode AUTH_ERROR_CODE_INTERNAL =
      AuthErrorCode._(9, _omitEnumNames ? '' : 'AUTH_ERROR_CODE_INTERNAL');
  static const AuthErrorCode AUTH_ERROR_CODE_SUBJECT_KEY_MISMATCH =
      AuthErrorCode._(
          10, _omitEnumNames ? '' : 'AUTH_ERROR_CODE_SUBJECT_KEY_MISMATCH');
  static const AuthErrorCode AUTH_ERROR_CODE_PAIRING_TICKET_INVALID =
      AuthErrorCode._(
          11, _omitEnumNames ? '' : 'AUTH_ERROR_CODE_PAIRING_TICKET_INVALID');
  static const AuthErrorCode AUTH_ERROR_CODE_PAIRING_TICKET_EXPIRED =
      AuthErrorCode._(
          12, _omitEnumNames ? '' : 'AUTH_ERROR_CODE_PAIRING_TICKET_EXPIRED');
  static const AuthErrorCode AUTH_ERROR_CODE_PAIRING_TICKET_CONSUMED =
      AuthErrorCode._(
          13, _omitEnumNames ? '' : 'AUTH_ERROR_CODE_PAIRING_TICKET_CONSUMED');
  static const AuthErrorCode AUTH_ERROR_CODE_ASSIST_CODE_INVALID =
      AuthErrorCode._(
          14, _omitEnumNames ? '' : 'AUTH_ERROR_CODE_ASSIST_CODE_INVALID');
  static const AuthErrorCode AUTH_ERROR_CODE_ASSIST_HOST_DENIED =
      AuthErrorCode._(
          15, _omitEnumNames ? '' : 'AUTH_ERROR_CODE_ASSIST_HOST_DENIED');
  static const AuthErrorCode AUTH_ERROR_CODE_ASSIST_CONSENT_TIMEOUT =
      AuthErrorCode._(
          16, _omitEnumNames ? '' : 'AUTH_ERROR_CODE_ASSIST_CONSENT_TIMEOUT');
  static const AuthErrorCode AUTH_ERROR_CODE_ACCOUNT_ATTESTATION_INVALID =
      AuthErrorCode._(17,
          _omitEnumNames ? '' : 'AUTH_ERROR_CODE_ACCOUNT_ATTESTATION_INVALID');
  static const AuthErrorCode AUTH_ERROR_CODE_ACCOUNT_MISMATCH = AuthErrorCode._(
      18, _omitEnumNames ? '' : 'AUTH_ERROR_CODE_ACCOUNT_MISMATCH');

  static const $core.List<AuthErrorCode> values = <AuthErrorCode>[
    AUTH_ERROR_CODE_UNSPECIFIED,
    AUTH_ERROR_CODE_PROTOCOL,
    AUTH_ERROR_CODE_DEVICE_IDENTITY_MISMATCH,
    AUTH_ERROR_CODE_CAPABILITY_INVALID,
    AUTH_ERROR_CODE_CAPABILITY_EXPIRED,
    AUTH_ERROR_CODE_CAPABILITY_REVOKED,
    AUTH_ERROR_CODE_CAPABILITY_PROOF_INVALID,
    AUTH_ERROR_CODE_SCOPE_INVALID,
    AUTH_ERROR_CODE_REPLAYED,
    AUTH_ERROR_CODE_INTERNAL,
    AUTH_ERROR_CODE_SUBJECT_KEY_MISMATCH,
    AUTH_ERROR_CODE_PAIRING_TICKET_INVALID,
    AUTH_ERROR_CODE_PAIRING_TICKET_EXPIRED,
    AUTH_ERROR_CODE_PAIRING_TICKET_CONSUMED,
    AUTH_ERROR_CODE_ASSIST_CODE_INVALID,
    AUTH_ERROR_CODE_ASSIST_HOST_DENIED,
    AUTH_ERROR_CODE_ASSIST_CONSENT_TIMEOUT,
    AUTH_ERROR_CODE_ACCOUNT_ATTESTATION_INVALID,
    AUTH_ERROR_CODE_ACCOUNT_MISMATCH,
  ];

  static final $core.List<AuthErrorCode?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 18);
  static AuthErrorCode? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const AuthErrorCode._(super.value, super.name);
}

/// AccessLevel 是唯一有安全边界差异的两档权限。
class AccessLevel extends $pb.ProtobufEnum {
  static const AccessLevel ACCESS_LEVEL_UNSPECIFIED =
      AccessLevel._(0, _omitEnumNames ? '' : 'ACCESS_LEVEL_UNSPECIFIED');

  /// 完全访问：terminal / desktop / files / browser 统一放行。
  static const AccessLevel ACCESS_LEVEL_FULL =
      AccessLevel._(1, _omitEnumNames ? '' : 'ACCESS_LEVEL_FULL');

  /// 仅观看：只允许桌面只读观看，禁键鼠输入、禁终端、禁文件、禁 browser proxy。
  static const AccessLevel ACCESS_LEVEL_VIEW_ONLY =
      AccessLevel._(2, _omitEnumNames ? '' : 'ACCESS_LEVEL_VIEW_ONLY');

  static const $core.List<AccessLevel> values = <AccessLevel>[
    ACCESS_LEVEL_UNSPECIFIED,
    ACCESS_LEVEL_FULL,
    ACCESS_LEVEL_VIEW_ONLY,
  ];

  static final $core.List<AccessLevel?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 2);
  static AccessLevel? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const AccessLevel._(super.value, super.name);
}

/// GrantMode 描述授权生命周期。
class GrantMode extends $pb.ProtobufEnum {
  static const GrantMode GRANT_MODE_UNSPECIFIED =
      GrantMode._(0, _omitEnumNames ? '' : 'GRANT_MODE_UNSPECIFIED');

  /// 持久配对：落盘保存，直到手动撤销或到期。
  static const GrantMode GRANT_MODE_PERSISTENT =
      GrantMode._(1, _omitEnumNames ? '' : 'GRANT_MODE_PERSISTENT');

  /// 一次性远程协助：仅内存有效、绑定单次会话，断线/超时/重启即自动作废。
  static const GrantMode GRANT_MODE_EPHEMERAL =
      GrantMode._(2, _omitEnumNames ? '' : 'GRANT_MODE_EPHEMERAL');

  static const $core.List<GrantMode> values = <GrantMode>[
    GRANT_MODE_UNSPECIFIED,
    GRANT_MODE_PERSISTENT,
    GRANT_MODE_EPHEMERAL,
  ];

  static final $core.List<GrantMode?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 2);
  static GrantMode? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const GrantMode._(super.value, super.name);
}

/// GrantOrigin 用于审计与 UI 展示，不改变运行时校验规则。
class GrantOrigin extends $pb.ProtobufEnum {
  static const GrantOrigin GRANT_ORIGIN_UNSPECIFIED =
      GrantOrigin._(0, _omitEnumNames ? '' : 'GRANT_ORIGIN_UNSPECIFIED');
  static const GrantOrigin GRANT_ORIGIN_QR_CLAIM =
      GrantOrigin._(1, _omitEnumNames ? '' : 'GRANT_ORIGIN_QR_CLAIM');
  static const GrantOrigin GRANT_ORIGIN_ASSIST_CODE =
      GrantOrigin._(2, _omitEnumNames ? '' : 'GRANT_ORIGIN_ASSIST_CODE');
  static const GrantOrigin GRANT_ORIGIN_ACCOUNT_ATTESTED =
      GrantOrigin._(3, _omitEnumNames ? '' : 'GRANT_ORIGIN_ACCOUNT_ATTESTED');

  static const $core.List<GrantOrigin> values = <GrantOrigin>[
    GRANT_ORIGIN_UNSPECIFIED,
    GRANT_ORIGIN_QR_CLAIM,
    GRANT_ORIGIN_ASSIST_CODE,
    GRANT_ORIGIN_ACCOUNT_ATTESTED,
  ];

  static final $core.List<GrantOrigin?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 3);
  static GrantOrigin? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const GrantOrigin._(super.value, super.name);
}

/// SessionCloseReason 随 TypeSessionClose 或 Session.CloseWithReason 发送。
class SessionCloseReason extends $pb.ProtobufEnum {
  static const SessionCloseReason SESSION_CLOSE_REASON_UNSPECIFIED =
      SessionCloseReason._(
          0, _omitEnumNames ? '' : 'SESSION_CLOSE_REASON_UNSPECIFIED');
  static const SessionCloseReason SESSION_CLOSE_REASON_NORMAL =
      SessionCloseReason._(
          1, _omitEnumNames ? '' : 'SESSION_CLOSE_REASON_NORMAL');
  static const SessionCloseReason SESSION_CLOSE_REASON_AUTH_REVOKED =
      SessionCloseReason._(
          2, _omitEnumNames ? '' : 'SESSION_CLOSE_REASON_AUTH_REVOKED');
  static const SessionCloseReason SESSION_CLOSE_REASON_AUTH_EXPIRED =
      SessionCloseReason._(
          3, _omitEnumNames ? '' : 'SESSION_CLOSE_REASON_AUTH_EXPIRED');
  static const SessionCloseReason SESSION_CLOSE_REASON_EPHEMERAL_ENDED =
      SessionCloseReason._(
          4, _omitEnumNames ? '' : 'SESSION_CLOSE_REASON_EPHEMERAL_ENDED');
  static const SessionCloseReason SESSION_CLOSE_REASON_HOST_DENIED =
      SessionCloseReason._(
          5, _omitEnumNames ? '' : 'SESSION_CLOSE_REASON_HOST_DENIED');

  static const $core.List<SessionCloseReason> values = <SessionCloseReason>[
    SESSION_CLOSE_REASON_UNSPECIFIED,
    SESSION_CLOSE_REASON_NORMAL,
    SESSION_CLOSE_REASON_AUTH_REVOKED,
    SESSION_CLOSE_REASON_AUTH_EXPIRED,
    SESSION_CLOSE_REASON_EPHEMERAL_ENDED,
    SESSION_CLOSE_REASON_HOST_DENIED,
  ];

  static final $core.List<SessionCloseReason?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 5);
  static SessionCloseReason? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const SessionCloseReason._(super.value, super.name);
}

/// ChannelBindingKind 区分实际 transport 提供的安全 channel 证明来源。
/// direct TLS、QUIC 与 local Unix 共用同一 canonical 结构，但不能互相替换 kind 后重放 proof。
class ChannelBindingKind extends $pb.ProtobufEnum {
  static const ChannelBindingKind CHANNEL_BINDING_KIND_UNSPECIFIED =
      ChannelBindingKind._(
          0, _omitEnumNames ? '' : 'CHANNEL_BINDING_KIND_UNSPECIFIED');
  static const ChannelBindingKind CHANNEL_BINDING_KIND_DIRECT_TLS =
      ChannelBindingKind._(
          1, _omitEnumNames ? '' : 'CHANNEL_BINDING_KIND_DIRECT_TLS');
  static const ChannelBindingKind CHANNEL_BINDING_KIND_DTLS =
      ChannelBindingKind._(
          2, _omitEnumNames ? '' : 'CHANNEL_BINDING_KIND_DTLS');
  static const ChannelBindingKind CHANNEL_BINDING_KIND_LOCAL_UNIX =
      ChannelBindingKind._(
          3, _omitEnumNames ? '' : 'CHANNEL_BINDING_KIND_LOCAL_UNIX');
  static const ChannelBindingKind CHANNEL_BINDING_KIND_QUIC_TLS_EXPORTER =
      ChannelBindingKind._(
          4, _omitEnumNames ? '' : 'CHANNEL_BINDING_KIND_QUIC_TLS_EXPORTER');
  static const ChannelBindingKind CHANNEL_BINDING_KIND_SSH_HOST_KEY =
      ChannelBindingKind._(
          5, _omitEnumNames ? '' : 'CHANNEL_BINDING_KIND_SSH_HOST_KEY');

  static const $core.List<ChannelBindingKind> values = <ChannelBindingKind>[
    CHANNEL_BINDING_KIND_UNSPECIFIED,
    CHANNEL_BINDING_KIND_DIRECT_TLS,
    CHANNEL_BINDING_KIND_DTLS,
    CHANNEL_BINDING_KIND_LOCAL_UNIX,
    CHANNEL_BINDING_KIND_QUIC_TLS_EXPORTER,
    CHANNEL_BINDING_KIND_SSH_HOST_KEY,
  ];

  static final $core.List<ChannelBindingKind?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 5);
  static ChannelBindingKind? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const ChannelBindingKind._(super.value, super.name);
}

/// AuthOpenKind 为客户端签名输入提供明确 domain separation。
class AuthOpenKind extends $pb.ProtobufEnum {
  static const AuthOpenKind AUTH_OPEN_KIND_UNSPECIFIED =
      AuthOpenKind._(0, _omitEnumNames ? '' : 'AUTH_OPEN_KIND_UNSPECIFIED');
  static const AuthOpenKind AUTH_OPEN_KIND_CAPABILITY =
      AuthOpenKind._(1, _omitEnumNames ? '' : 'AUTH_OPEN_KIND_CAPABILITY');
  static const AuthOpenKind AUTH_OPEN_KIND_PAIRING =
      AuthOpenKind._(2, _omitEnumNames ? '' : 'AUTH_OPEN_KIND_PAIRING');
  static const AuthOpenKind AUTH_OPEN_KIND_ASSIST =
      AuthOpenKind._(3, _omitEnumNames ? '' : 'AUTH_OPEN_KIND_ASSIST');
  static const AuthOpenKind AUTH_OPEN_KIND_ACCOUNT =
      AuthOpenKind._(4, _omitEnumNames ? '' : 'AUTH_OPEN_KIND_ACCOUNT');

  static const $core.List<AuthOpenKind> values = <AuthOpenKind>[
    AUTH_OPEN_KIND_UNSPECIFIED,
    AUTH_OPEN_KIND_CAPABILITY,
    AUTH_OPEN_KIND_PAIRING,
    AUTH_OPEN_KIND_ASSIST,
    AUTH_OPEN_KIND_ACCOUNT,
  ];

  static final $core.List<AuthOpenKind?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 4);
  static AuthOpenKind? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const AuthOpenKind._(super.value, super.name);
}

/// DirectSignalingErrorCode 是 daemon embedded signaling 在建立直连会话前返回的稳定失败分类。
/// 该错误只描述信令 admission，不替代传输通道内的 DeviceIdentity 与 CapabilityGrant 校验。
class DirectSignalingErrorCode extends $pb.ProtobufEnum {
  static const DirectSignalingErrorCode
      DIRECT_SIGNALING_ERROR_CODE_UNSPECIFIED = DirectSignalingErrorCode._(
          0, _omitEnumNames ? '' : 'DIRECT_SIGNALING_ERROR_CODE_UNSPECIFIED');
  static const DirectSignalingErrorCode DIRECT_SIGNALING_ERROR_CODE_PROTOCOL =
      DirectSignalingErrorCode._(
          1, _omitEnumNames ? '' : 'DIRECT_SIGNALING_ERROR_CODE_PROTOCOL');
  static const DirectSignalingErrorCode DIRECT_SIGNALING_ERROR_CODE_EXPIRED =
      DirectSignalingErrorCode._(
          2, _omitEnumNames ? '' : 'DIRECT_SIGNALING_ERROR_CODE_EXPIRED');
  static const DirectSignalingErrorCode DIRECT_SIGNALING_ERROR_CODE_REPLAYED =
      DirectSignalingErrorCode._(
          3, _omitEnumNames ? '' : 'DIRECT_SIGNALING_ERROR_CODE_REPLAYED');
  static const DirectSignalingErrorCode
      DIRECT_SIGNALING_ERROR_CODE_IDENTITY_MISMATCH =
      DirectSignalingErrorCode._(
          4,
          _omitEnumNames
              ? ''
              : 'DIRECT_SIGNALING_ERROR_CODE_IDENTITY_MISMATCH');
  static const DirectSignalingErrorCode DIRECT_SIGNALING_ERROR_CODE_INTERNAL =
      DirectSignalingErrorCode._(
          5, _omitEnumNames ? '' : 'DIRECT_SIGNALING_ERROR_CODE_INTERNAL');
  static const DirectSignalingErrorCode DIRECT_SIGNALING_ERROR_CODE_OVERLOADED =
      DirectSignalingErrorCode._(
          6, _omitEnumNames ? '' : 'DIRECT_SIGNALING_ERROR_CODE_OVERLOADED');
  static const DirectSignalingErrorCode
      DIRECT_SIGNALING_ERROR_CODE_AUTHORIZATION = DirectSignalingErrorCode._(
          7, _omitEnumNames ? '' : 'DIRECT_SIGNALING_ERROR_CODE_AUTHORIZATION');

  static const $core.List<DirectSignalingErrorCode> values =
      <DirectSignalingErrorCode>[
    DIRECT_SIGNALING_ERROR_CODE_UNSPECIFIED,
    DIRECT_SIGNALING_ERROR_CODE_PROTOCOL,
    DIRECT_SIGNALING_ERROR_CODE_EXPIRED,
    DIRECT_SIGNALING_ERROR_CODE_REPLAYED,
    DIRECT_SIGNALING_ERROR_CODE_IDENTITY_MISMATCH,
    DIRECT_SIGNALING_ERROR_CODE_INTERNAL,
    DIRECT_SIGNALING_ERROR_CODE_OVERLOADED,
    DIRECT_SIGNALING_ERROR_CODE_AUTHORIZATION,
  ];

  static final $core.List<DirectSignalingErrorCode?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 7);
  static DirectSignalingErrorCode? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const DirectSignalingErrorCode._(super.value, super.name);
}

/// EndpointConnectMode 描述客户端何时可以自动建立 Endpoint session。
class EndpointConnectMode extends $pb.ProtobufEnum {
  static const EndpointConnectMode ENDPOINT_CONNECT_MODE_UNSPECIFIED =
      EndpointConnectMode._(
          0, _omitEnumNames ? '' : 'ENDPOINT_CONNECT_MODE_UNSPECIFIED');
  static const EndpointConnectMode ENDPOINT_CONNECT_MODE_AUTO =
      EndpointConnectMode._(
          1, _omitEnumNames ? '' : 'ENDPOINT_CONNECT_MODE_AUTO');
  static const EndpointConnectMode ENDPOINT_CONNECT_MODE_ON_DEMAND =
      EndpointConnectMode._(
          2, _omitEnumNames ? '' : 'ENDPOINT_CONNECT_MODE_ON_DEMAND');
  static const EndpointConnectMode ENDPOINT_CONNECT_MODE_MANUAL =
      EndpointConnectMode._(
          3, _omitEnumNames ? '' : 'ENDPOINT_CONNECT_MODE_MANUAL');

  static const $core.List<EndpointConnectMode> values = <EndpointConnectMode>[
    ENDPOINT_CONNECT_MODE_UNSPECIFIED,
    ENDPOINT_CONNECT_MODE_AUTO,
    ENDPOINT_CONNECT_MODE_ON_DEMAND,
    ENDPOINT_CONNECT_MODE_MANUAL,
  ];

  static final $core.List<EndpointConnectMode?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 3);
  static EndpointConnectMode? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const EndpointConnectMode._(super.value, super.name);
}

/// CloudRelayMode 描述 AnyTTY Cloud QUIC route 内部允许的直连/中继策略。
class CloudRelayMode extends $pb.ProtobufEnum {
  static const CloudRelayMode CLOUD_RELAY_MODE_UNSPECIFIED =
      CloudRelayMode._(0, _omitEnumNames ? '' : 'CLOUD_RELAY_MODE_UNSPECIFIED');
  static const CloudRelayMode CLOUD_RELAY_MODE_AUTO =
      CloudRelayMode._(1, _omitEnumNames ? '' : 'CLOUD_RELAY_MODE_AUTO');
  static const CloudRelayMode CLOUD_RELAY_MODE_DIRECT =
      CloudRelayMode._(2, _omitEnumNames ? '' : 'CLOUD_RELAY_MODE_DIRECT');
  static const CloudRelayMode CLOUD_RELAY_MODE_RELAY_ONLY =
      CloudRelayMode._(3, _omitEnumNames ? '' : 'CLOUD_RELAY_MODE_RELAY_ONLY');
  static const CloudRelayMode CLOUD_RELAY_MODE_SMART_ROUTE =
      CloudRelayMode._(4, _omitEnumNames ? '' : 'CLOUD_RELAY_MODE_SMART_ROUTE');

  static const $core.List<CloudRelayMode> values = <CloudRelayMode>[
    CLOUD_RELAY_MODE_UNSPECIFIED,
    CLOUD_RELAY_MODE_AUTO,
    CLOUD_RELAY_MODE_DIRECT,
    CLOUD_RELAY_MODE_RELAY_ONLY,
    CLOUD_RELAY_MODE_SMART_ROUTE,
  ];

  static final $core.List<CloudRelayMode?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 4);
  static CloudRelayMode? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const CloudRelayMode._(super.value, super.name);
}

/// EndpointRoutePreference 是用户对 Endpoint planner 的顶层 Route 约束。
/// 未指定和 AUTO 都允许 planner 按当前 route/priority 竞速；强制模式不可静默回退到其它 kind。
class EndpointRoutePreference extends $pb.ProtobufEnum {
  static const EndpointRoutePreference ENDPOINT_ROUTE_PREFERENCE_UNSPECIFIED =
      EndpointRoutePreference._(
          0, _omitEnumNames ? '' : 'ENDPOINT_ROUTE_PREFERENCE_UNSPECIFIED');
  static const EndpointRoutePreference ENDPOINT_ROUTE_PREFERENCE_AUTO =
      EndpointRoutePreference._(
          1, _omitEnumNames ? '' : 'ENDPOINT_ROUTE_PREFERENCE_AUTO');
  static const EndpointRoutePreference ENDPOINT_ROUTE_PREFERENCE_DIRECT =
      EndpointRoutePreference._(
          2, _omitEnumNames ? '' : 'ENDPOINT_ROUTE_PREFERENCE_DIRECT');
  static const EndpointRoutePreference ENDPOINT_ROUTE_PREFERENCE_SSH =
      EndpointRoutePreference._(
          3, _omitEnumNames ? '' : 'ENDPOINT_ROUTE_PREFERENCE_SSH');
  static const EndpointRoutePreference ENDPOINT_ROUTE_PREFERENCE_MANAGED_CLOUD =
      EndpointRoutePreference._(
          4, _omitEnumNames ? '' : 'ENDPOINT_ROUTE_PREFERENCE_MANAGED_CLOUD');

  static const $core.List<EndpointRoutePreference> values =
      <EndpointRoutePreference>[
    ENDPOINT_ROUTE_PREFERENCE_UNSPECIFIED,
    ENDPOINT_ROUTE_PREFERENCE_AUTO,
    ENDPOINT_ROUTE_PREFERENCE_DIRECT,
    ENDPOINT_ROUTE_PREFERENCE_SSH,
    ENDPOINT_ROUTE_PREFERENCE_MANAGED_CLOUD,
  ];

  static final $core.List<EndpointRoutePreference?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 4);
  static EndpointRoutePreference? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const EndpointRoutePreference._(super.value, super.name);
}

/// CloudRelayTransport 约束 Cloud QUIC Route 可使用的中继传输协议。
/// 它不表达系统 Wi-Fi、移动网络或 VPN，也不推断实际选中的路径。
class CloudRelayTransport extends $pb.ProtobufEnum {
  static const CloudRelayTransport CLOUD_RELAY_TRANSPORT_UNSPECIFIED =
      CloudRelayTransport._(
          0, _omitEnumNames ? '' : 'CLOUD_RELAY_TRANSPORT_UNSPECIFIED');
  static const CloudRelayTransport CLOUD_RELAY_TRANSPORT_AUTO =
      CloudRelayTransport._(
          1, _omitEnumNames ? '' : 'CLOUD_RELAY_TRANSPORT_AUTO');
  static const CloudRelayTransport CLOUD_RELAY_TRANSPORT_UDP =
      CloudRelayTransport._(
          2, _omitEnumNames ? '' : 'CLOUD_RELAY_TRANSPORT_UDP');
  static const CloudRelayTransport CLOUD_RELAY_TRANSPORT_TCP =
      CloudRelayTransport._(
          3, _omitEnumNames ? '' : 'CLOUD_RELAY_TRANSPORT_TCP');

  static const $core.List<CloudRelayTransport> values = <CloudRelayTransport>[
    CLOUD_RELAY_TRANSPORT_UNSPECIFIED,
    CLOUD_RELAY_TRANSPORT_AUTO,
    CLOUD_RELAY_TRANSPORT_UDP,
    CLOUD_RELAY_TRANSPORT_TCP,
  ];

  static final $core.List<CloudRelayTransport?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 3);
  static CloudRelayTransport? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const CloudRelayTransport._(super.value, super.name);
}

/// EndpointSource 记录 route 或用户策略的来源，供确定性 assembler 保留更高权重的已确认信息。
class EndpointSource extends $pb.ProtobufEnum {
  static const EndpointSource ENDPOINT_SOURCE_UNSPECIFIED =
      EndpointSource._(0, _omitEnumNames ? '' : 'ENDPOINT_SOURCE_UNSPECIFIED');
  static const EndpointSource ENDPOINT_SOURCE_LAN =
      EndpointSource._(1, _omitEnumNames ? '' : 'ENDPOINT_SOURCE_LAN');
  static const EndpointSource ENDPOINT_SOURCE_CLOUD =
      EndpointSource._(2, _omitEnumNames ? '' : 'ENDPOINT_SOURCE_CLOUD');
  static const EndpointSource ENDPOINT_SOURCE_BOOTSTRAP =
      EndpointSource._(3, _omitEnumNames ? '' : 'ENDPOINT_SOURCE_BOOTSTRAP');
  static const EndpointSource ENDPOINT_SOURCE_LOCAL =
      EndpointSource._(4, _omitEnumNames ? '' : 'ENDPOINT_SOURCE_LOCAL');
  static const EndpointSource ENDPOINT_SOURCE_MANUAL =
      EndpointSource._(5, _omitEnumNames ? '' : 'ENDPOINT_SOURCE_MANUAL');
  static const EndpointSource ENDPOINT_SOURCE_SHARE =
      EndpointSource._(6, _omitEnumNames ? '' : 'ENDPOINT_SOURCE_SHARE');
  static const EndpointSource ENDPOINT_SOURCE_USER =
      EndpointSource._(7, _omitEnumNames ? '' : 'ENDPOINT_SOURCE_USER');

  static const $core.List<EndpointSource> values = <EndpointSource>[
    ENDPOINT_SOURCE_UNSPECIFIED,
    ENDPOINT_SOURCE_LAN,
    ENDPOINT_SOURCE_CLOUD,
    ENDPOINT_SOURCE_BOOTSTRAP,
    ENDPOINT_SOURCE_LOCAL,
    ENDPOINT_SOURCE_MANUAL,
    ENDPOINT_SOURCE_SHARE,
    ENDPOINT_SOURCE_USER,
  ];

  static final $core.List<EndpointSource?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 7);
  static EndpointSource? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const EndpointSource._(super.value, super.name);
}

/// EndpointCredentialKind 只描述目标平台 secure store 中凭据的类别；wire contract 永远不携带凭据 body。
class EndpointCredentialKind extends $pb.ProtobufEnum {
  static const EndpointCredentialKind ENDPOINT_CREDENTIAL_KIND_UNSPECIFIED =
      EndpointCredentialKind._(
          0, _omitEnumNames ? '' : 'ENDPOINT_CREDENTIAL_KIND_UNSPECIFIED');
  static const EndpointCredentialKind ENDPOINT_CREDENTIAL_KIND_SSH_AGENT =
      EndpointCredentialKind._(
          1, _omitEnumNames ? '' : 'ENDPOINT_CREDENTIAL_KIND_SSH_AGENT');
  static const EndpointCredentialKind ENDPOINT_CREDENTIAL_KIND_SSH_PRIVATE_KEY =
      EndpointCredentialKind._(
          2, _omitEnumNames ? '' : 'ENDPOINT_CREDENTIAL_KIND_SSH_PRIVATE_KEY');
  static const EndpointCredentialKind ENDPOINT_CREDENTIAL_KIND_SSH_PASSWORD =
      EndpointCredentialKind._(
          3, _omitEnumNames ? '' : 'ENDPOINT_CREDENTIAL_KIND_SSH_PASSWORD');
  static const EndpointCredentialKind
      ENDPOINT_CREDENTIAL_KIND_CAPABILITY_GRANT = EndpointCredentialKind._(
          4, _omitEnumNames ? '' : 'ENDPOINT_CREDENTIAL_KIND_CAPABILITY_GRANT');
  static const EndpointCredentialKind ENDPOINT_CREDENTIAL_KIND_CLOUD_PROFILE =
      EndpointCredentialKind._(
          5, _omitEnumNames ? '' : 'ENDPOINT_CREDENTIAL_KIND_CLOUD_PROFILE');

  static const $core.List<EndpointCredentialKind> values =
      <EndpointCredentialKind>[
    ENDPOINT_CREDENTIAL_KIND_UNSPECIFIED,
    ENDPOINT_CREDENTIAL_KIND_SSH_AGENT,
    ENDPOINT_CREDENTIAL_KIND_SSH_PRIVATE_KEY,
    ENDPOINT_CREDENTIAL_KIND_SSH_PASSWORD,
    ENDPOINT_CREDENTIAL_KIND_CAPABILITY_GRANT,
    ENDPOINT_CREDENTIAL_KIND_CLOUD_PROFILE,
  ];

  static final $core.List<EndpointCredentialKind?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 5);
  static EndpointCredentialKind? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const EndpointCredentialKind._(super.value, super.name);
}

const $core.bool _omitEnumNames =
    $core.bool.fromEnvironment('protobuf.omit_enum_names');
