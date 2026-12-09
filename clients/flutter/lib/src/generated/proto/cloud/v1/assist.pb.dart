// This is a generated file - do not edit.
//
// Generated from cloud/v1/assist.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:async' as $async;
import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;
import 'package:protobuf/well_known_types/google/protobuf/timestamp.pb.dart'
    as $0;

import 'enrollment.pb.dart' as $1;

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

class RegisterAssistCodeRequest extends $pb.GeneratedMessage {
  factory RegisterAssistCodeRequest({
    $core.String? assistCode,
    $core.String? deviceId,
    $core.List<$core.int>? devicePublicKey,
    $0.Timestamp? expiresAt,
  }) {
    final result = RegisterAssistCodeRequest._();
    if (assistCode != null) result.assistCode = assistCode;
    if (deviceId != null) result.deviceId = deviceId;
    if (devicePublicKey != null) result.devicePublicKey = devicePublicKey;
    if (expiresAt != null) result.expiresAt = expiresAt;
    return result;
  }

  RegisterAssistCodeRequest._();

  factory RegisterAssistCodeRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RegisterAssistCodeRequest()..mergeFromBuffer(data, registry);
  factory RegisterAssistCodeRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RegisterAssistCodeRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RegisterAssistCodeRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: RegisterAssistCodeRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'assistCode')
    ..aOS(2, _omitFieldNames ? '' : 'deviceId')
    ..a<$core.List<$core.int>>(
        3, _omitFieldNames ? '' : 'devicePublicKey', $pb.PbFieldType.OY)
    ..aOM<$0.Timestamp>(4, _omitFieldNames ? '' : 'expiresAt',
        subBuilder: $0.Timestamp.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RegisterAssistCodeRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RegisterAssistCodeRequest copyWith(
          void Function(RegisterAssistCodeRequest) updates) =>
      super.copyWith((message) => updates(message as RegisterAssistCodeRequest))
          as RegisterAssistCodeRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RegisterAssistCodeRequest() / RegisterAssistCodeRequest.new instead')
  static RegisterAssistCodeRequest create() => RegisterAssistCodeRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      RegisterAssistCodeRequest._();
  @$core.override
  RegisterAssistCodeRequest createEmptyInstance() =>
      RegisterAssistCodeRequest._();
  @$core.pragma('dart2js:noInline')
  static RegisterAssistCodeRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RegisterAssistCodeRequest>(
          RegisterAssistCodeRequest.$_createMessage);
  static RegisterAssistCodeRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get assistCode => $_getSZ(0);
  @$pb.TagNumber(1)
  set assistCode($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasAssistCode() => $_has(0);
  @$pb.TagNumber(1)
  void clearAssistCode() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get deviceId => $_getSZ(1);
  @$pb.TagNumber(2)
  set deviceId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDeviceId() => $_has(1);
  @$pb.TagNumber(2)
  void clearDeviceId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.List<$core.int> get devicePublicKey => $_getN(2);
  @$pb.TagNumber(3)
  set devicePublicKey($core.List<$core.int> value) => $_setBytes(2, value);
  @$pb.TagNumber(3)
  $core.bool hasDevicePublicKey() => $_has(2);
  @$pb.TagNumber(3)
  void clearDevicePublicKey() => $_clearField(3);

  @$pb.TagNumber(4)
  $0.Timestamp get expiresAt => $_getN(3);
  @$pb.TagNumber(4)
  set expiresAt($0.Timestamp value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasExpiresAt() => $_has(3);
  @$pb.TagNumber(4)
  void clearExpiresAt() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.Timestamp ensureExpiresAt() => $_ensure(3);
}

class RegisterAssistCodeResponse extends $pb.GeneratedMessage {
  factory RegisterAssistCodeResponse({
    $1.EdgeLocator? edgeLocator,
  }) {
    final result = RegisterAssistCodeResponse._();
    if (edgeLocator != null) result.edgeLocator = edgeLocator;
    return result;
  }

  RegisterAssistCodeResponse._();

  factory RegisterAssistCodeResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RegisterAssistCodeResponse()..mergeFromBuffer(data, registry);
  factory RegisterAssistCodeResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RegisterAssistCodeResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RegisterAssistCodeResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: RegisterAssistCodeResponse.$_createMessage)
    ..aOM<$1.EdgeLocator>(1, _omitFieldNames ? '' : 'edgeLocator',
        subBuilder: $1.EdgeLocator.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RegisterAssistCodeResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RegisterAssistCodeResponse copyWith(
          void Function(RegisterAssistCodeResponse) updates) =>
      super.copyWith(
              (message) => updates(message as RegisterAssistCodeResponse))
          as RegisterAssistCodeResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RegisterAssistCodeResponse() / RegisterAssistCodeResponse.new instead')
  static RegisterAssistCodeResponse create() => RegisterAssistCodeResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      RegisterAssistCodeResponse._();
  @$core.override
  RegisterAssistCodeResponse createEmptyInstance() =>
      RegisterAssistCodeResponse._();
  @$core.pragma('dart2js:noInline')
  static RegisterAssistCodeResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RegisterAssistCodeResponse>(
          RegisterAssistCodeResponse.$_createMessage);
  static RegisterAssistCodeResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $1.EdgeLocator get edgeLocator => $_getN(0);
  @$pb.TagNumber(1)
  set edgeLocator($1.EdgeLocator value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasEdgeLocator() => $_has(0);
  @$pb.TagNumber(1)
  void clearEdgeLocator() => $_clearField(1);
  @$pb.TagNumber(1)
  $1.EdgeLocator ensureEdgeLocator() => $_ensure(0);
}

class CancelAssistCodeRequest extends $pb.GeneratedMessage {
  factory CancelAssistCodeRequest({
    $core.String? assistCode,
  }) {
    final result = CancelAssistCodeRequest._();
    if (assistCode != null) result.assistCode = assistCode;
    return result;
  }

  CancelAssistCodeRequest._();

  factory CancelAssistCodeRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CancelAssistCodeRequest()..mergeFromBuffer(data, registry);
  factory CancelAssistCodeRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CancelAssistCodeRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CancelAssistCodeRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: CancelAssistCodeRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'assistCode')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CancelAssistCodeRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CancelAssistCodeRequest copyWith(
          void Function(CancelAssistCodeRequest) updates) =>
      super.copyWith((message) => updates(message as CancelAssistCodeRequest))
          as CancelAssistCodeRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CancelAssistCodeRequest() / CancelAssistCodeRequest.new instead')
  static CancelAssistCodeRequest create() => CancelAssistCodeRequest._();
  static $pb.GeneratedMessage $_createMessage() => CancelAssistCodeRequest._();
  @$core.override
  CancelAssistCodeRequest createEmptyInstance() => CancelAssistCodeRequest._();
  @$core.pragma('dart2js:noInline')
  static CancelAssistCodeRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CancelAssistCodeRequest>(
          CancelAssistCodeRequest.$_createMessage);
  static CancelAssistCodeRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get assistCode => $_getSZ(0);
  @$pb.TagNumber(1)
  set assistCode($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasAssistCode() => $_has(0);
  @$pb.TagNumber(1)
  void clearAssistCode() => $_clearField(1);
}

class CancelAssistCodeResponse extends $pb.GeneratedMessage {
  factory CancelAssistCodeResponse() => CancelAssistCodeResponse._();

  CancelAssistCodeResponse._();

  factory CancelAssistCodeResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CancelAssistCodeResponse()..mergeFromBuffer(data, registry);
  factory CancelAssistCodeResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CancelAssistCodeResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CancelAssistCodeResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: CancelAssistCodeResponse.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CancelAssistCodeResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CancelAssistCodeResponse copyWith(
          void Function(CancelAssistCodeResponse) updates) =>
      super.copyWith((message) => updates(message as CancelAssistCodeResponse))
          as CancelAssistCodeResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CancelAssistCodeResponse() / CancelAssistCodeResponse.new instead')
  static CancelAssistCodeResponse create() => CancelAssistCodeResponse._();
  static $pb.GeneratedMessage $_createMessage() => CancelAssistCodeResponse._();
  @$core.override
  CancelAssistCodeResponse createEmptyInstance() =>
      CancelAssistCodeResponse._();
  @$core.pragma('dart2js:noInline')
  static CancelAssistCodeResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CancelAssistCodeResponse>(
          CancelAssistCodeResponse.$_createMessage);
  static CancelAssistCodeResponse? _defaultInstance;
}

class ResolveAssistCodeRequest extends $pb.GeneratedMessage {
  factory ResolveAssistCodeRequest({
    $core.String? assistCode,
  }) {
    final result = ResolveAssistCodeRequest._();
    if (assistCode != null) result.assistCode = assistCode;
    return result;
  }

  ResolveAssistCodeRequest._();

  factory ResolveAssistCodeRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResolveAssistCodeRequest()..mergeFromBuffer(data, registry);
  factory ResolveAssistCodeRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResolveAssistCodeRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ResolveAssistCodeRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: ResolveAssistCodeRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'assistCode')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResolveAssistCodeRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResolveAssistCodeRequest copyWith(
          void Function(ResolveAssistCodeRequest) updates) =>
      super.copyWith((message) => updates(message as ResolveAssistCodeRequest))
          as ResolveAssistCodeRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ResolveAssistCodeRequest() / ResolveAssistCodeRequest.new instead')
  static ResolveAssistCodeRequest create() => ResolveAssistCodeRequest._();
  static $pb.GeneratedMessage $_createMessage() => ResolveAssistCodeRequest._();
  @$core.override
  ResolveAssistCodeRequest createEmptyInstance() =>
      ResolveAssistCodeRequest._();
  @$core.pragma('dart2js:noInline')
  static ResolveAssistCodeRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ResolveAssistCodeRequest>(
          ResolveAssistCodeRequest.$_createMessage);
  static ResolveAssistCodeRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get assistCode => $_getSZ(0);
  @$pb.TagNumber(1)
  set assistCode($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasAssistCode() => $_has(0);
  @$pb.TagNumber(1)
  void clearAssistCode() => $_clearField(1);
}

class ResolveAssistCodeResponse extends $pb.GeneratedMessage {
  factory ResolveAssistCodeResponse({
    $core.String? deviceId,
    $core.List<$core.int>? devicePublicKey,
    $core.String? deviceFingerprint,
    $1.EdgeLocator? edgeLocator,
    $0.Timestamp? expiresAt,
  }) {
    final result = ResolveAssistCodeResponse._();
    if (deviceId != null) result.deviceId = deviceId;
    if (devicePublicKey != null) result.devicePublicKey = devicePublicKey;
    if (deviceFingerprint != null) result.deviceFingerprint = deviceFingerprint;
    if (edgeLocator != null) result.edgeLocator = edgeLocator;
    if (expiresAt != null) result.expiresAt = expiresAt;
    return result;
  }

  ResolveAssistCodeResponse._();

  factory ResolveAssistCodeResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResolveAssistCodeResponse()..mergeFromBuffer(data, registry);
  factory ResolveAssistCodeResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResolveAssistCodeResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ResolveAssistCodeResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: ResolveAssistCodeResponse.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'deviceId')
    ..a<$core.List<$core.int>>(
        2, _omitFieldNames ? '' : 'devicePublicKey', $pb.PbFieldType.OY)
    ..aOS(3, _omitFieldNames ? '' : 'deviceFingerprint')
    ..aOM<$1.EdgeLocator>(4, _omitFieldNames ? '' : 'edgeLocator',
        subBuilder: $1.EdgeLocator.$_createMessage)
    ..aOM<$0.Timestamp>(5, _omitFieldNames ? '' : 'expiresAt',
        subBuilder: $0.Timestamp.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResolveAssistCodeResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResolveAssistCodeResponse copyWith(
          void Function(ResolveAssistCodeResponse) updates) =>
      super.copyWith((message) => updates(message as ResolveAssistCodeResponse))
          as ResolveAssistCodeResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ResolveAssistCodeResponse() / ResolveAssistCodeResponse.new instead')
  static ResolveAssistCodeResponse create() => ResolveAssistCodeResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      ResolveAssistCodeResponse._();
  @$core.override
  ResolveAssistCodeResponse createEmptyInstance() =>
      ResolveAssistCodeResponse._();
  @$core.pragma('dart2js:noInline')
  static ResolveAssistCodeResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ResolveAssistCodeResponse>(
          ResolveAssistCodeResponse.$_createMessage);
  static ResolveAssistCodeResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get deviceId => $_getSZ(0);
  @$pb.TagNumber(1)
  set deviceId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasDeviceId() => $_has(0);
  @$pb.TagNumber(1)
  void clearDeviceId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.List<$core.int> get devicePublicKey => $_getN(1);
  @$pb.TagNumber(2)
  set devicePublicKey($core.List<$core.int> value) => $_setBytes(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDevicePublicKey() => $_has(1);
  @$pb.TagNumber(2)
  void clearDevicePublicKey() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get deviceFingerprint => $_getSZ(2);
  @$pb.TagNumber(3)
  set deviceFingerprint($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasDeviceFingerprint() => $_has(2);
  @$pb.TagNumber(3)
  void clearDeviceFingerprint() => $_clearField(3);

  @$pb.TagNumber(4)
  $1.EdgeLocator get edgeLocator => $_getN(3);
  @$pb.TagNumber(4)
  set edgeLocator($1.EdgeLocator value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasEdgeLocator() => $_has(3);
  @$pb.TagNumber(4)
  void clearEdgeLocator() => $_clearField(4);
  @$pb.TagNumber(4)
  $1.EdgeLocator ensureEdgeLocator() => $_ensure(3);

  @$pb.TagNumber(5)
  $0.Timestamp get expiresAt => $_getN(4);
  @$pb.TagNumber(5)
  set expiresAt($0.Timestamp value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasExpiresAt() => $_has(4);
  @$pb.TagNumber(5)
  void clearExpiresAt() => $_clearField(5);
  @$pb.TagNumber(5)
  $0.Timestamp ensureExpiresAt() => $_ensure(4);
}

class AssistDirectoryServiceApi {
  final $pb.RpcClient _client;

  AssistDirectoryServiceApi(this._client);

  $async.Future<RegisterAssistCodeResponse> registerAssistCode(
          $pb.ClientContext? ctx, RegisterAssistCodeRequest request) =>
      _client.invoke<RegisterAssistCodeResponse>(ctx, 'AssistDirectoryService',
          'RegisterAssistCode', request, RegisterAssistCodeResponse());
  $async.Future<CancelAssistCodeResponse> cancelAssistCode(
          $pb.ClientContext? ctx, CancelAssistCodeRequest request) =>
      _client.invoke<CancelAssistCodeResponse>(ctx, 'AssistDirectoryService',
          'CancelAssistCode', request, CancelAssistCodeResponse());
  $async.Future<ResolveAssistCodeResponse> resolveAssistCode(
          $pb.ClientContext? ctx, ResolveAssistCodeRequest request) =>
      _client.invoke<ResolveAssistCodeResponse>(ctx, 'AssistDirectoryService',
          'ResolveAssistCode', request, ResolveAssistCodeResponse());
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
