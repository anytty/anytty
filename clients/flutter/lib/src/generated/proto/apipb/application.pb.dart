// This is a generated file - do not edit.
//
// Generated from apipb/application.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;

import 'access_remote.pb.dart' as $6;
import 'common.pb.dart' as $0;
import 'events.pb.dart' as $3;
import 'file.pb.dart' as $4;
import 'history.pb.dart' as $2;
import 'storage.pb.dart' as $5;
import 'terminal.pb.dart' as $1;

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

class CancelOperationCommand extends $pb.GeneratedMessage {
  factory CancelOperationCommand({
    $0.OperationStamp? operation,
  }) {
    final result = CancelOperationCommand._();
    if (operation != null) result.operation = operation;
    return result;
  }

  CancelOperationCommand._();

  factory CancelOperationCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CancelOperationCommand()..mergeFromBuffer(data, registry);
  factory CancelOperationCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CancelOperationCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CancelOperationCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: CancelOperationCommand.$_createMessage)
    ..aOM<$0.OperationStamp>(2, _omitFieldNames ? '' : 'operation',
        subBuilder: $0.OperationStamp.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CancelOperationCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CancelOperationCommand copyWith(
          void Function(CancelOperationCommand) updates) =>
      super.copyWith((message) => updates(message as CancelOperationCommand))
          as CancelOperationCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CancelOperationCommand() / CancelOperationCommand.new instead')
  static CancelOperationCommand create() => CancelOperationCommand._();
  static $pb.GeneratedMessage $_createMessage() => CancelOperationCommand._();
  @$core.override
  CancelOperationCommand createEmptyInstance() => CancelOperationCommand._();
  @$core.pragma('dart2js:noInline')
  static CancelOperationCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CancelOperationCommand>(
          CancelOperationCommand.$_createMessage);
  static CancelOperationCommand? _defaultInstance;

  @$pb.TagNumber(2)
  $0.OperationStamp get operation => $_getN(0);
  @$pb.TagNumber(2)
  set operation($0.OperationStamp value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasOperation() => $_has(0);
  @$pb.TagNumber(2)
  void clearOperation() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.OperationStamp ensureOperation() => $_ensure(0);
}

class ReleaseResourceCommand extends $pb.GeneratedMessage {
  factory ReleaseResourceCommand({
    $0.ResourceHandle? resource,
  }) {
    final result = ReleaseResourceCommand._();
    if (resource != null) result.resource = resource;
    return result;
  }

  ReleaseResourceCommand._();

  factory ReleaseResourceCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ReleaseResourceCommand()..mergeFromBuffer(data, registry);
  factory ReleaseResourceCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ReleaseResourceCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ReleaseResourceCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: ReleaseResourceCommand.$_createMessage)
    ..aOM<$0.ResourceHandle>(2, _omitFieldNames ? '' : 'resource',
        subBuilder: $0.ResourceHandle.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ReleaseResourceCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ReleaseResourceCommand copyWith(
          void Function(ReleaseResourceCommand) updates) =>
      super.copyWith((message) => updates(message as ReleaseResourceCommand))
          as ReleaseResourceCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ReleaseResourceCommand() / ReleaseResourceCommand.new instead')
  static ReleaseResourceCommand create() => ReleaseResourceCommand._();
  static $pb.GeneratedMessage $_createMessage() => ReleaseResourceCommand._();
  @$core.override
  ReleaseResourceCommand createEmptyInstance() => ReleaseResourceCommand._();
  @$core.pragma('dart2js:noInline')
  static ReleaseResourceCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ReleaseResourceCommand>(
          ReleaseResourceCommand.$_createMessage);
  static ReleaseResourceCommand? _defaultInstance;

  @$pb.TagNumber(2)
  $0.ResourceHandle get resource => $_getN(0);
  @$pb.TagNumber(2)
  set resource($0.ResourceHandle value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasResource() => $_has(0);
  @$pb.TagNumber(2)
  void clearResource() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.ResourceHandle ensureResource() => $_ensure(0);
}

/// BrowserProxyOpenCommand opens one daemon-side TCP connection. The returned
/// resource is a bidirectional byte stream owned by the current API session.
class BrowserProxyOpenCommand extends $pb.GeneratedMessage {
  factory BrowserProxyOpenCommand({
    $core.String? host,
    $core.int? port,
    $core.int? receiveWindowBytes,
    $core.int? sendWindowBytes,
  }) {
    final result = BrowserProxyOpenCommand._();
    if (host != null) result.host = host;
    if (port != null) result.port = port;
    if (receiveWindowBytes != null)
      result.receiveWindowBytes = receiveWindowBytes;
    if (sendWindowBytes != null) result.sendWindowBytes = sendWindowBytes;
    return result;
  }

  BrowserProxyOpenCommand._();

  factory BrowserProxyOpenCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BrowserProxyOpenCommand()..mergeFromBuffer(data, registry);
  factory BrowserProxyOpenCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BrowserProxyOpenCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BrowserProxyOpenCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: BrowserProxyOpenCommand.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'host')
    ..aI(2, _omitFieldNames ? '' : 'port', fieldType: $pb.PbFieldType.OU3)
    ..aI(3, _omitFieldNames ? '' : 'receiveWindowBytes',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(4, _omitFieldNames ? '' : 'sendWindowBytes',
        fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BrowserProxyOpenCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BrowserProxyOpenCommand copyWith(
          void Function(BrowserProxyOpenCommand) updates) =>
      super.copyWith((message) => updates(message as BrowserProxyOpenCommand))
          as BrowserProxyOpenCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use BrowserProxyOpenCommand() / BrowserProxyOpenCommand.new instead')
  static BrowserProxyOpenCommand create() => BrowserProxyOpenCommand._();
  static $pb.GeneratedMessage $_createMessage() => BrowserProxyOpenCommand._();
  @$core.override
  BrowserProxyOpenCommand createEmptyInstance() => BrowserProxyOpenCommand._();
  @$core.pragma('dart2js:noInline')
  static BrowserProxyOpenCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BrowserProxyOpenCommand>(
          BrowserProxyOpenCommand.$_createMessage);
  static BrowserProxyOpenCommand? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get host => $_getSZ(0);
  @$pb.TagNumber(1)
  set host($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasHost() => $_has(0);
  @$pb.TagNumber(1)
  void clearHost() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get port => $_getIZ(1);
  @$pb.TagNumber(2)
  set port($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPort() => $_has(1);
  @$pb.TagNumber(2)
  void clearPort() => $_clearField(2);

  /// Zero preserves legacy streaming; nonzero requests bounded receive credit.
  @$pb.TagNumber(3)
  $core.int get receiveWindowBytes => $_getIZ(2);
  @$pb.TagNumber(3)
  set receiveWindowBytes($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasReceiveWindowBytes() => $_has(2);
  @$pb.TagNumber(3)
  void clearReceiveWindowBytes() => $_clearField(3);

  /// Zero preserves legacy uploads; nonzero requests independent bounded writes.
  @$pb.TagNumber(4)
  $core.int get sendWindowBytes => $_getIZ(3);
  @$pb.TagNumber(4)
  set sendWindowBytes($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasSendWindowBytes() => $_has(3);
  @$pb.TagNumber(4)
  void clearSendWindowBytes() => $_clearField(4);
}

/// DesktopSessionOpenCommand starts an endpoint-owned Pion desktop peer and
/// returns its SDP offer over the authenticated access session.
class DesktopSessionOpenCommand extends $pb.GeneratedMessage {
  factory DesktopSessionOpenCommand({
    $core.bool? viewOnly,
    $core.int? width,
    $core.int? height,
    $core.int? fps,
    $core.int? bitrateKbps,
    $core.Iterable<$core.String>? codecs,
    $core.int? displayId,
  }) {
    final result = DesktopSessionOpenCommand._();
    if (viewOnly != null) result.viewOnly = viewOnly;
    if (width != null) result.width = width;
    if (height != null) result.height = height;
    if (fps != null) result.fps = fps;
    if (bitrateKbps != null) result.bitrateKbps = bitrateKbps;
    if (codecs != null) result.codecs.addAll(codecs);
    if (displayId != null) result.displayId = displayId;
    return result;
  }

  DesktopSessionOpenCommand._();

  factory DesktopSessionOpenCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DesktopSessionOpenCommand()..mergeFromBuffer(data, registry);
  factory DesktopSessionOpenCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DesktopSessionOpenCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DesktopSessionOpenCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: DesktopSessionOpenCommand.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'viewOnly')
    ..aI(2, _omitFieldNames ? '' : 'width', fieldType: $pb.PbFieldType.OU3)
    ..aI(3, _omitFieldNames ? '' : 'height', fieldType: $pb.PbFieldType.OU3)
    ..aI(4, _omitFieldNames ? '' : 'fps', fieldType: $pb.PbFieldType.OU3)
    ..aI(5, _omitFieldNames ? '' : 'bitrateKbps',
        fieldType: $pb.PbFieldType.OU3)
    ..pPS(6, _omitFieldNames ? '' : 'codecs')
    ..aI(7, _omitFieldNames ? '' : 'displayId', fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DesktopSessionOpenCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DesktopSessionOpenCommand copyWith(
          void Function(DesktopSessionOpenCommand) updates) =>
      super.copyWith((message) => updates(message as DesktopSessionOpenCommand))
          as DesktopSessionOpenCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DesktopSessionOpenCommand() / DesktopSessionOpenCommand.new instead')
  static DesktopSessionOpenCommand create() => DesktopSessionOpenCommand._();
  static $pb.GeneratedMessage $_createMessage() =>
      DesktopSessionOpenCommand._();
  @$core.override
  DesktopSessionOpenCommand createEmptyInstance() =>
      DesktopSessionOpenCommand._();
  @$core.pragma('dart2js:noInline')
  static DesktopSessionOpenCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DesktopSessionOpenCommand>(
          DesktopSessionOpenCommand.$_createMessage);
  static DesktopSessionOpenCommand? _defaultInstance;

  /// Client-requested initial mode. The endpoint may force view-only.
  @$pb.TagNumber(1)
  $core.bool get viewOnly => $_getBF(0);
  @$pb.TagNumber(1)
  set viewOnly($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasViewOnly() => $_has(0);
  @$pb.TagNumber(1)
  void clearViewOnly() => $_clearField(1);

  /// Optional per-session capture request. Zero means use the endpoint default.
  /// The endpoint clamps and preserves the screen aspect for screen sources.
  @$pb.TagNumber(2)
  $core.int get width => $_getIZ(1);
  @$pb.TagNumber(2)
  set width($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasWidth() => $_has(1);
  @$pb.TagNumber(2)
  void clearWidth() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get height => $_getIZ(2);
  @$pb.TagNumber(3)
  set height($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasHeight() => $_has(2);
  @$pb.TagNumber(3)
  void clearHeight() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get fps => $_getIZ(3);
  @$pb.TagNumber(4)
  set fps($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasFps() => $_has(3);
  @$pb.TagNumber(4)
  void clearFps() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.int get bitrateKbps => $_getIZ(4);
  @$pb.TagNumber(5)
  set bitrateKbps($core.int value) => $_setUnsignedInt32(4, value);
  @$pb.TagNumber(5)
  $core.bool hasBitrateKbps() => $_has(4);
  @$pb.TagNumber(5)
  void clearBitrateKbps() => $_clearField(5);

  /// Ordered client video-codec capabilities. Empty preserves the legacy
  /// H.264-only behavior; Auto clients send ["h265", "h264"].
  @$pb.TagNumber(6)
  $pb.PbList<$core.String> get codecs => $_getList(5);

  /// Host display to capture. Zero preserves legacy behavior (primary display).
  @$pb.TagNumber(7)
  $core.int get displayId => $_getIZ(6);
  @$pb.TagNumber(7)
  set displayId($core.int value) => $_setUnsignedInt32(6, value);
  @$pb.TagNumber(7)
  $core.bool hasDisplayId() => $_has(6);
  @$pb.TagNumber(7)
  void clearDisplayId() => $_clearField(7);
}

class DesktopSessionOpenResult extends $pb.GeneratedMessage {
  factory DesktopSessionOpenResult({
    $0.ResourceHandle? resource,
    $core.String? offer,
    $core.int? width,
    $core.int? height,
    $core.bool? viewOnly,
    $core.String? codec,
    $core.Iterable<DesktopDisplayInfo>? displays,
    $core.int? selectedDisplayId,
  }) {
    final result = DesktopSessionOpenResult._();
    if (resource != null) result.resource = resource;
    if (offer != null) result.offer = offer;
    if (width != null) result.width = width;
    if (height != null) result.height = height;
    if (viewOnly != null) result.viewOnly = viewOnly;
    if (codec != null) result.codec = codec;
    if (displays != null) result.displays.addAll(displays);
    if (selectedDisplayId != null) result.selectedDisplayId = selectedDisplayId;
    return result;
  }

  DesktopSessionOpenResult._();

  factory DesktopSessionOpenResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DesktopSessionOpenResult()..mergeFromBuffer(data, registry);
  factory DesktopSessionOpenResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DesktopSessionOpenResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DesktopSessionOpenResult',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: DesktopSessionOpenResult.$_createMessage)
    ..aOM<$0.ResourceHandle>(1, _omitFieldNames ? '' : 'resource',
        subBuilder: $0.ResourceHandle.$_createMessage)
    ..aOS(2, _omitFieldNames ? '' : 'offer')
    ..aI(3, _omitFieldNames ? '' : 'width', fieldType: $pb.PbFieldType.OU3)
    ..aI(4, _omitFieldNames ? '' : 'height', fieldType: $pb.PbFieldType.OU3)
    ..aOB(5, _omitFieldNames ? '' : 'viewOnly')
    ..aOS(6, _omitFieldNames ? '' : 'codec')
    ..pPM<DesktopDisplayInfo>(7, _omitFieldNames ? '' : 'displays',
        subBuilder: DesktopDisplayInfo.$_createMessage)
    ..aI(8, _omitFieldNames ? '' : 'selectedDisplayId',
        fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DesktopSessionOpenResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DesktopSessionOpenResult copyWith(
          void Function(DesktopSessionOpenResult) updates) =>
      super.copyWith((message) => updates(message as DesktopSessionOpenResult))
          as DesktopSessionOpenResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DesktopSessionOpenResult() / DesktopSessionOpenResult.new instead')
  static DesktopSessionOpenResult create() => DesktopSessionOpenResult._();
  static $pb.GeneratedMessage $_createMessage() => DesktopSessionOpenResult._();
  @$core.override
  DesktopSessionOpenResult createEmptyInstance() =>
      DesktopSessionOpenResult._();
  @$core.pragma('dart2js:noInline')
  static DesktopSessionOpenResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DesktopSessionOpenResult>(
          DesktopSessionOpenResult.$_createMessage);
  static DesktopSessionOpenResult? _defaultInstance;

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
  $core.String get offer => $_getSZ(1);
  @$pb.TagNumber(2)
  set offer($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasOffer() => $_has(1);
  @$pb.TagNumber(2)
  void clearOffer() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get width => $_getIZ(2);
  @$pb.TagNumber(3)
  set width($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasWidth() => $_has(2);
  @$pb.TagNumber(3)
  void clearWidth() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get height => $_getIZ(3);
  @$pb.TagNumber(4)
  set height($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasHeight() => $_has(3);
  @$pb.TagNumber(4)
  void clearHeight() => $_clearField(4);

  /// Effective endpoint mode after applying the host policy.
  @$pb.TagNumber(5)
  $core.bool get viewOnly => $_getBF(4);
  @$pb.TagNumber(5)
  set viewOnly($core.bool value) => $_setBool(4, value);
  @$pb.TagNumber(5)
  $core.bool hasViewOnly() => $_has(4);
  @$pb.TagNumber(5)
  void clearViewOnly() => $_clearField(5);

  /// Negotiated normalized video codec ("h265" or "h264").
  @$pb.TagNumber(6)
  $core.String get codec => $_getSZ(5);
  @$pb.TagNumber(6)
  set codec($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasCodec() => $_has(5);
  @$pb.TagNumber(6)
  void clearCodec() => $_clearField(6);

  /// Display catalog observed when this offer was created. Empty means the
  /// source has no display selection (test pattern/unsupported host).
  @$pb.TagNumber(7)
  $pb.PbList<DesktopDisplayInfo> get displays => $_getList(6);

  /// Display captured by this offer. Zero means legacy/platform default.
  @$pb.TagNumber(8)
  $core.int get selectedDisplayId => $_getIZ(7);
  @$pb.TagNumber(8)
  set selectedDisplayId($core.int value) => $_setUnsignedInt32(7, value);
  @$pb.TagNumber(8)
  $core.bool hasSelectedDisplayId() => $_has(7);
  @$pb.TagNumber(8)
  void clearSelectedDisplayId() => $_clearField(8);
}

/// DesktopSessionAnswerCommand applies the client answer to the endpoint offer.
class DesktopSessionAnswerCommand extends $pb.GeneratedMessage {
  factory DesktopSessionAnswerCommand({
    $0.ResourceHandle? resource,
    $core.String? answer,
  }) {
    final result = DesktopSessionAnswerCommand._();
    if (resource != null) result.resource = resource;
    if (answer != null) result.answer = answer;
    return result;
  }

  DesktopSessionAnswerCommand._();

  factory DesktopSessionAnswerCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DesktopSessionAnswerCommand()..mergeFromBuffer(data, registry);
  factory DesktopSessionAnswerCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DesktopSessionAnswerCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DesktopSessionAnswerCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: DesktopSessionAnswerCommand.$_createMessage)
    ..aOM<$0.ResourceHandle>(1, _omitFieldNames ? '' : 'resource',
        subBuilder: $0.ResourceHandle.$_createMessage)
    ..aOS(2, _omitFieldNames ? '' : 'answer')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DesktopSessionAnswerCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DesktopSessionAnswerCommand copyWith(
          void Function(DesktopSessionAnswerCommand) updates) =>
      super.copyWith(
              (message) => updates(message as DesktopSessionAnswerCommand))
          as DesktopSessionAnswerCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DesktopSessionAnswerCommand() / DesktopSessionAnswerCommand.new instead')
  static DesktopSessionAnswerCommand create() =>
      DesktopSessionAnswerCommand._();
  static $pb.GeneratedMessage $_createMessage() =>
      DesktopSessionAnswerCommand._();
  @$core.override
  DesktopSessionAnswerCommand createEmptyInstance() =>
      DesktopSessionAnswerCommand._();
  @$core.pragma('dart2js:noInline')
  static DesktopSessionAnswerCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DesktopSessionAnswerCommand>(
          DesktopSessionAnswerCommand.$_createMessage);
  static DesktopSessionAnswerCommand? _defaultInstance;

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
  $core.String get answer => $_getSZ(1);
  @$pb.TagNumber(2)
  set answer($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasAnswer() => $_has(1);
  @$pb.TagNumber(2)
  void clearAnswer() => $_clearField(2);
}

/// DesktopSessionControlCommand changes the endpoint-enforced input mode.
class DesktopSessionControlCommand extends $pb.GeneratedMessage {
  factory DesktopSessionControlCommand({
    $0.ResourceHandle? resource,
    $core.bool? viewOnly,
  }) {
    final result = DesktopSessionControlCommand._();
    if (resource != null) result.resource = resource;
    if (viewOnly != null) result.viewOnly = viewOnly;
    return result;
  }

  DesktopSessionControlCommand._();

  factory DesktopSessionControlCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DesktopSessionControlCommand()..mergeFromBuffer(data, registry);
  factory DesktopSessionControlCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DesktopSessionControlCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DesktopSessionControlCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: DesktopSessionControlCommand.$_createMessage)
    ..aOM<$0.ResourceHandle>(1, _omitFieldNames ? '' : 'resource',
        subBuilder: $0.ResourceHandle.$_createMessage)
    ..aOB(2, _omitFieldNames ? '' : 'viewOnly')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DesktopSessionControlCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DesktopSessionControlCommand copyWith(
          void Function(DesktopSessionControlCommand) updates) =>
      super.copyWith(
              (message) => updates(message as DesktopSessionControlCommand))
          as DesktopSessionControlCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DesktopSessionControlCommand() / DesktopSessionControlCommand.new instead')
  static DesktopSessionControlCommand create() =>
      DesktopSessionControlCommand._();
  static $pb.GeneratedMessage $_createMessage() =>
      DesktopSessionControlCommand._();
  @$core.override
  DesktopSessionControlCommand createEmptyInstance() =>
      DesktopSessionControlCommand._();
  @$core.pragma('dart2js:noInline')
  static DesktopSessionControlCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DesktopSessionControlCommand>(
          DesktopSessionControlCommand.$_createMessage);
  static DesktopSessionControlCommand? _defaultInstance;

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
  $core.bool get viewOnly => $_getBF(1);
  @$pb.TagNumber(2)
  set viewOnly($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasViewOnly() => $_has(1);
  @$pb.TagNumber(2)
  void clearViewOnly() => $_clearField(2);
}

/// DesktopSessionCloseCommand releases the desktop peer and its capture/input
/// adapter. Releasing the resource or ending the access session does the same.
class DesktopSessionCloseCommand extends $pb.GeneratedMessage {
  factory DesktopSessionCloseCommand({
    $0.ResourceHandle? resource,
  }) {
    final result = DesktopSessionCloseCommand._();
    if (resource != null) result.resource = resource;
    return result;
  }

  DesktopSessionCloseCommand._();

  factory DesktopSessionCloseCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DesktopSessionCloseCommand()..mergeFromBuffer(data, registry);
  factory DesktopSessionCloseCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DesktopSessionCloseCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DesktopSessionCloseCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: DesktopSessionCloseCommand.$_createMessage)
    ..aOM<$0.ResourceHandle>(1, _omitFieldNames ? '' : 'resource',
        subBuilder: $0.ResourceHandle.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DesktopSessionCloseCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DesktopSessionCloseCommand copyWith(
          void Function(DesktopSessionCloseCommand) updates) =>
      super.copyWith(
              (message) => updates(message as DesktopSessionCloseCommand))
          as DesktopSessionCloseCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DesktopSessionCloseCommand() / DesktopSessionCloseCommand.new instead')
  static DesktopSessionCloseCommand create() => DesktopSessionCloseCommand._();
  static $pb.GeneratedMessage $_createMessage() =>
      DesktopSessionCloseCommand._();
  @$core.override
  DesktopSessionCloseCommand createEmptyInstance() =>
      DesktopSessionCloseCommand._();
  @$core.pragma('dart2js:noInline')
  static DesktopSessionCloseCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DesktopSessionCloseCommand>(
          DesktopSessionCloseCommand.$_createMessage);
  static DesktopSessionCloseCommand? _defaultInstance;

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
}

enum CommandEnvelope_Command {
  cancelOperation,
  releaseResource,
  terminalDefaults,
  terminalCreate,
  terminalList,
  terminalGet,
  terminalRestart,
  terminalKill,
  terminalRemove,
  terminalSetMetadata,
  terminalSetTags,
  terminalAttach,
  terminalDetach,
  terminalInput,
  terminalResize,
  terminalResizeLock,
  pathListDirectories,
  historyWindow,
  historyCopy,
  historyRelease,
  historyBacklogStatus,
  liveScreenNext,
  historySearch,
  eventSubscribe,
  fileList,
  fileStat,
  filePreview,
  fileMkdir,
  fileRename,
  fileDelete,
  fileCopy,
  fileMove,
  fileDownloadOpen,
  fileUploadOpen,
  fileTransferCancel,
  storageGet,
  storagePut,
  storageDelete,
  storageList,
  clientAccessIdentity,
  clientAccessList,
  clientAccessTicketCreate,
  clientAccessRevoke,
  remoteStatus,
  remoteLocalEnable,
  remoteLocalStatus,
  remoteLocalDisable,
  remoteCloudEdges,
  remoteCloudPreferEdge,
  remoteCloudReselectEdge,
  remoteCloudStatus,
  remoteCloudEnable,
  remoteCloudDisable,
  browserProxyOpen,
  desktopSessionOpen,
  desktopSessionAnswer,
  desktopSessionControl,
  desktopSessionClose,
  activeSessionList,
  activeSessionSetViewOnly,
  activeSessionKick,
  assistCodeCreate,
  assistCodeCancel,
  assistConsentList,
  assistConsentDecide,
  notSet
}

class CommandEnvelope extends $pb.GeneratedMessage {
  factory CommandEnvelope({
    $0.RequestContext? context,
    CancelOperationCommand? cancelOperation,
    ReleaseResourceCommand? releaseResource,
    $1.TerminalDefaultsCommand? terminalDefaults,
    $1.TerminalCreateCommand? terminalCreate,
    $1.TerminalListCommand? terminalList,
    $1.TerminalGetCommand? terminalGet,
    $1.TerminalRestartCommand? terminalRestart,
    $1.TerminalKillCommand? terminalKill,
    $1.TerminalRemoveCommand? terminalRemove,
    $1.TerminalSetMetadataCommand? terminalSetMetadata,
    $1.TerminalSetTagsCommand? terminalSetTags,
    $1.TerminalAttachCommand? terminalAttach,
    $1.TerminalDetachCommand? terminalDetach,
    $1.TerminalInputCommand? terminalInput,
    $1.TerminalResizeCommand? terminalResize,
    $1.TerminalResizeLockCommand? terminalResizeLock,
    $1.PathListDirectoriesCommand? pathListDirectories,
    $2.HistoryWindowCommand? historyWindow,
    $2.HistoryCopyCommand? historyCopy,
    $2.HistoryReleaseCommand? historyRelease,
    $2.HistoryBacklogStatusCommand? historyBacklogStatus,
    $2.LiveScreenNextCommand? liveScreenNext,
    $2.HistorySearchCommand? historySearch,
    $3.EventSubscribeCommand? eventSubscribe,
    $4.FileListCommand? fileList,
    $4.FileStatCommand? fileStat,
    $4.FilePreviewCommand? filePreview,
    $4.FileMkdirCommand? fileMkdir,
    $4.FileRenameCommand? fileRename,
    $4.FileDeleteCommand? fileDelete,
    $4.FileCopyCommand? fileCopy,
    $4.FileMoveCommand? fileMove,
    $4.FileDownloadOpenCommand? fileDownloadOpen,
    $4.FileUploadOpenCommand? fileUploadOpen,
    $4.FileTransferCancelCommand? fileTransferCancel,
    $5.StorageGetCommand? storageGet,
    $5.StoragePutCommand? storagePut,
    $5.StorageDeleteCommand? storageDelete,
    $5.StorageListCommand? storageList,
    $6.ClientAccessIdentityCommand? clientAccessIdentity,
    $6.ClientAccessListCommand? clientAccessList,
    $6.ClientAccessTicketCreateCommand? clientAccessTicketCreate,
    $6.ClientAccessRevokeCommand? clientAccessRevoke,
    $6.RemoteStatusCommand? remoteStatus,
    $6.RemoteLocalEnableCommand? remoteLocalEnable,
    $6.RemoteLocalStatusCommand? remoteLocalStatus,
    $6.RemoteLocalDisableCommand? remoteLocalDisable,
    $6.RemoteCloudEdgesCommand? remoteCloudEdges,
    $6.RemoteCloudPreferEdgeCommand? remoteCloudPreferEdge,
    $6.RemoteCloudReselectEdgeCommand? remoteCloudReselectEdge,
    $6.RemoteCloudStatusCommand? remoteCloudStatus,
    $6.RemoteCloudEnableCommand? remoteCloudEnable,
    $6.RemoteCloudDisableCommand? remoteCloudDisable,
    BrowserProxyOpenCommand? browserProxyOpen,
    DesktopSessionOpenCommand? desktopSessionOpen,
    DesktopSessionAnswerCommand? desktopSessionAnswer,
    DesktopSessionControlCommand? desktopSessionControl,
    DesktopSessionCloseCommand? desktopSessionClose,
    $6.ActiveSessionListCommand? activeSessionList,
    $6.ActiveSessionSetViewOnlyCommand? activeSessionSetViewOnly,
    $6.ActiveSessionKickCommand? activeSessionKick,
    $6.AssistCodeCreateCommand? assistCodeCreate,
    $6.AssistCodeCancelCommand? assistCodeCancel,
    $6.AssistConsentListCommand? assistConsentList,
    $6.AssistConsentDecideCommand? assistConsentDecide,
  }) {
    final result = CommandEnvelope._();
    if (context != null) result.context = context;
    if (cancelOperation != null) result.cancelOperation = cancelOperation;
    if (releaseResource != null) result.releaseResource = releaseResource;
    if (terminalDefaults != null) result.terminalDefaults = terminalDefaults;
    if (terminalCreate != null) result.terminalCreate = terminalCreate;
    if (terminalList != null) result.terminalList = terminalList;
    if (terminalGet != null) result.terminalGet = terminalGet;
    if (terminalRestart != null) result.terminalRestart = terminalRestart;
    if (terminalKill != null) result.terminalKill = terminalKill;
    if (terminalRemove != null) result.terminalRemove = terminalRemove;
    if (terminalSetMetadata != null)
      result.terminalSetMetadata = terminalSetMetadata;
    if (terminalSetTags != null) result.terminalSetTags = terminalSetTags;
    if (terminalAttach != null) result.terminalAttach = terminalAttach;
    if (terminalDetach != null) result.terminalDetach = terminalDetach;
    if (terminalInput != null) result.terminalInput = terminalInput;
    if (terminalResize != null) result.terminalResize = terminalResize;
    if (terminalResizeLock != null)
      result.terminalResizeLock = terminalResizeLock;
    if (pathListDirectories != null)
      result.pathListDirectories = pathListDirectories;
    if (historyWindow != null) result.historyWindow = historyWindow;
    if (historyCopy != null) result.historyCopy = historyCopy;
    if (historyRelease != null) result.historyRelease = historyRelease;
    if (historyBacklogStatus != null)
      result.historyBacklogStatus = historyBacklogStatus;
    if (liveScreenNext != null) result.liveScreenNext = liveScreenNext;
    if (historySearch != null) result.historySearch = historySearch;
    if (eventSubscribe != null) result.eventSubscribe = eventSubscribe;
    if (fileList != null) result.fileList = fileList;
    if (fileStat != null) result.fileStat = fileStat;
    if (filePreview != null) result.filePreview = filePreview;
    if (fileMkdir != null) result.fileMkdir = fileMkdir;
    if (fileRename != null) result.fileRename = fileRename;
    if (fileDelete != null) result.fileDelete = fileDelete;
    if (fileCopy != null) result.fileCopy = fileCopy;
    if (fileMove != null) result.fileMove = fileMove;
    if (fileDownloadOpen != null) result.fileDownloadOpen = fileDownloadOpen;
    if (fileUploadOpen != null) result.fileUploadOpen = fileUploadOpen;
    if (fileTransferCancel != null)
      result.fileTransferCancel = fileTransferCancel;
    if (storageGet != null) result.storageGet = storageGet;
    if (storagePut != null) result.storagePut = storagePut;
    if (storageDelete != null) result.storageDelete = storageDelete;
    if (storageList != null) result.storageList = storageList;
    if (clientAccessIdentity != null)
      result.clientAccessIdentity = clientAccessIdentity;
    if (clientAccessList != null) result.clientAccessList = clientAccessList;
    if (clientAccessTicketCreate != null)
      result.clientAccessTicketCreate = clientAccessTicketCreate;
    if (clientAccessRevoke != null)
      result.clientAccessRevoke = clientAccessRevoke;
    if (remoteStatus != null) result.remoteStatus = remoteStatus;
    if (remoteLocalEnable != null) result.remoteLocalEnable = remoteLocalEnable;
    if (remoteLocalStatus != null) result.remoteLocalStatus = remoteLocalStatus;
    if (remoteLocalDisable != null)
      result.remoteLocalDisable = remoteLocalDisable;
    if (remoteCloudEdges != null) result.remoteCloudEdges = remoteCloudEdges;
    if (remoteCloudPreferEdge != null)
      result.remoteCloudPreferEdge = remoteCloudPreferEdge;
    if (remoteCloudReselectEdge != null)
      result.remoteCloudReselectEdge = remoteCloudReselectEdge;
    if (remoteCloudStatus != null) result.remoteCloudStatus = remoteCloudStatus;
    if (remoteCloudEnable != null) result.remoteCloudEnable = remoteCloudEnable;
    if (remoteCloudDisable != null)
      result.remoteCloudDisable = remoteCloudDisable;
    if (browserProxyOpen != null) result.browserProxyOpen = browserProxyOpen;
    if (desktopSessionOpen != null)
      result.desktopSessionOpen = desktopSessionOpen;
    if (desktopSessionAnswer != null)
      result.desktopSessionAnswer = desktopSessionAnswer;
    if (desktopSessionControl != null)
      result.desktopSessionControl = desktopSessionControl;
    if (desktopSessionClose != null)
      result.desktopSessionClose = desktopSessionClose;
    if (activeSessionList != null) result.activeSessionList = activeSessionList;
    if (activeSessionSetViewOnly != null)
      result.activeSessionSetViewOnly = activeSessionSetViewOnly;
    if (activeSessionKick != null) result.activeSessionKick = activeSessionKick;
    if (assistCodeCreate != null) result.assistCodeCreate = assistCodeCreate;
    if (assistCodeCancel != null) result.assistCodeCancel = assistCodeCancel;
    if (assistConsentList != null) result.assistConsentList = assistConsentList;
    if (assistConsentDecide != null)
      result.assistConsentDecide = assistConsentDecide;
    return result;
  }

  CommandEnvelope._();

  factory CommandEnvelope.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CommandEnvelope()..mergeFromBuffer(data, registry);
  factory CommandEnvelope.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CommandEnvelope()..mergeFromJson(json, registry);

  static const $core.Map<$core.int, CommandEnvelope_Command>
      _CommandEnvelope_CommandByTag = {
    10: CommandEnvelope_Command.cancelOperation,
    11: CommandEnvelope_Command.releaseResource,
    20: CommandEnvelope_Command.terminalDefaults,
    21: CommandEnvelope_Command.terminalCreate,
    22: CommandEnvelope_Command.terminalList,
    23: CommandEnvelope_Command.terminalGet,
    24: CommandEnvelope_Command.terminalRestart,
    25: CommandEnvelope_Command.terminalKill,
    26: CommandEnvelope_Command.terminalRemove,
    27: CommandEnvelope_Command.terminalSetMetadata,
    28: CommandEnvelope_Command.terminalSetTags,
    29: CommandEnvelope_Command.terminalAttach,
    30: CommandEnvelope_Command.terminalDetach,
    31: CommandEnvelope_Command.terminalInput,
    32: CommandEnvelope_Command.terminalResize,
    33: CommandEnvelope_Command.terminalResizeLock,
    34: CommandEnvelope_Command.pathListDirectories,
    40: CommandEnvelope_Command.historyWindow,
    41: CommandEnvelope_Command.historyCopy,
    42: CommandEnvelope_Command.historyRelease,
    43: CommandEnvelope_Command.historyBacklogStatus,
    44: CommandEnvelope_Command.liveScreenNext,
    45: CommandEnvelope_Command.historySearch,
    46: CommandEnvelope_Command.eventSubscribe,
    60: CommandEnvelope_Command.fileList,
    61: CommandEnvelope_Command.fileStat,
    62: CommandEnvelope_Command.filePreview,
    63: CommandEnvelope_Command.fileMkdir,
    64: CommandEnvelope_Command.fileRename,
    65: CommandEnvelope_Command.fileDelete,
    66: CommandEnvelope_Command.fileCopy,
    67: CommandEnvelope_Command.fileMove,
    68: CommandEnvelope_Command.fileDownloadOpen,
    69: CommandEnvelope_Command.fileUploadOpen,
    70: CommandEnvelope_Command.fileTransferCancel,
    80: CommandEnvelope_Command.storageGet,
    81: CommandEnvelope_Command.storagePut,
    82: CommandEnvelope_Command.storageDelete,
    83: CommandEnvelope_Command.storageList,
    100: CommandEnvelope_Command.clientAccessIdentity,
    101: CommandEnvelope_Command.clientAccessList,
    102: CommandEnvelope_Command.clientAccessTicketCreate,
    103: CommandEnvelope_Command.clientAccessRevoke,
    110: CommandEnvelope_Command.remoteStatus,
    112: CommandEnvelope_Command.remoteLocalEnable,
    113: CommandEnvelope_Command.remoteLocalStatus,
    114: CommandEnvelope_Command.remoteLocalDisable,
    115: CommandEnvelope_Command.remoteCloudEdges,
    116: CommandEnvelope_Command.remoteCloudPreferEdge,
    117: CommandEnvelope_Command.remoteCloudReselectEdge,
    118: CommandEnvelope_Command.remoteCloudStatus,
    119: CommandEnvelope_Command.remoteCloudEnable,
    120: CommandEnvelope_Command.remoteCloudDisable,
    121: CommandEnvelope_Command.browserProxyOpen,
    130: CommandEnvelope_Command.desktopSessionOpen,
    131: CommandEnvelope_Command.desktopSessionAnswer,
    132: CommandEnvelope_Command.desktopSessionControl,
    133: CommandEnvelope_Command.desktopSessionClose,
    140: CommandEnvelope_Command.activeSessionList,
    141: CommandEnvelope_Command.activeSessionSetViewOnly,
    142: CommandEnvelope_Command.activeSessionKick,
    150: CommandEnvelope_Command.assistCodeCreate,
    151: CommandEnvelope_Command.assistCodeCancel,
    152: CommandEnvelope_Command.assistConsentList,
    153: CommandEnvelope_Command.assistConsentDecide,
    0: CommandEnvelope_Command.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CommandEnvelope',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: CommandEnvelope.$_createMessage)
    ..oo(0, [
      10,
      11,
      20,
      21,
      22,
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
      40,
      41,
      42,
      43,
      44,
      45,
      46,
      60,
      61,
      62,
      63,
      64,
      65,
      66,
      67,
      68,
      69,
      70,
      80,
      81,
      82,
      83,
      100,
      101,
      102,
      103,
      110,
      112,
      113,
      114,
      115,
      116,
      117,
      118,
      119,
      120,
      121,
      130,
      131,
      132,
      133,
      140,
      141,
      142,
      150,
      151,
      152,
      153
    ])
    ..aOM<$0.RequestContext>(1, _omitFieldNames ? '' : 'context',
        subBuilder: $0.RequestContext.$_createMessage)
    ..aOM<CancelOperationCommand>(10, _omitFieldNames ? '' : 'cancelOperation',
        subBuilder: CancelOperationCommand.$_createMessage)
    ..aOM<ReleaseResourceCommand>(11, _omitFieldNames ? '' : 'releaseResource',
        subBuilder: ReleaseResourceCommand.$_createMessage)
    ..aOM<$1.TerminalDefaultsCommand>(
        20, _omitFieldNames ? '' : 'terminalDefaults',
        subBuilder: $1.TerminalDefaultsCommand.$_createMessage)
    ..aOM<$1.TerminalCreateCommand>(21, _omitFieldNames ? '' : 'terminalCreate',
        subBuilder: $1.TerminalCreateCommand.$_createMessage)
    ..aOM<$1.TerminalListCommand>(22, _omitFieldNames ? '' : 'terminalList',
        subBuilder: $1.TerminalListCommand.$_createMessage)
    ..aOM<$1.TerminalGetCommand>(23, _omitFieldNames ? '' : 'terminalGet',
        subBuilder: $1.TerminalGetCommand.$_createMessage)
    ..aOM<$1.TerminalRestartCommand>(
        24, _omitFieldNames ? '' : 'terminalRestart',
        subBuilder: $1.TerminalRestartCommand.$_createMessage)
    ..aOM<$1.TerminalKillCommand>(25, _omitFieldNames ? '' : 'terminalKill',
        subBuilder: $1.TerminalKillCommand.$_createMessage)
    ..aOM<$1.TerminalRemoveCommand>(26, _omitFieldNames ? '' : 'terminalRemove',
        subBuilder: $1.TerminalRemoveCommand.$_createMessage)
    ..aOM<$1.TerminalSetMetadataCommand>(
        27, _omitFieldNames ? '' : 'terminalSetMetadata',
        subBuilder: $1.TerminalSetMetadataCommand.$_createMessage)
    ..aOM<$1.TerminalSetTagsCommand>(
        28, _omitFieldNames ? '' : 'terminalSetTags',
        subBuilder: $1.TerminalSetTagsCommand.$_createMessage)
    ..aOM<$1.TerminalAttachCommand>(29, _omitFieldNames ? '' : 'terminalAttach',
        subBuilder: $1.TerminalAttachCommand.$_createMessage)
    ..aOM<$1.TerminalDetachCommand>(30, _omitFieldNames ? '' : 'terminalDetach',
        subBuilder: $1.TerminalDetachCommand.$_createMessage)
    ..aOM<$1.TerminalInputCommand>(31, _omitFieldNames ? '' : 'terminalInput',
        subBuilder: $1.TerminalInputCommand.$_createMessage)
    ..aOM<$1.TerminalResizeCommand>(32, _omitFieldNames ? '' : 'terminalResize',
        subBuilder: $1.TerminalResizeCommand.$_createMessage)
    ..aOM<$1.TerminalResizeLockCommand>(
        33, _omitFieldNames ? '' : 'terminalResizeLock',
        subBuilder: $1.TerminalResizeLockCommand.$_createMessage)
    ..aOM<$1.PathListDirectoriesCommand>(
        34, _omitFieldNames ? '' : 'pathListDirectories',
        subBuilder: $1.PathListDirectoriesCommand.$_createMessage)
    ..aOM<$2.HistoryWindowCommand>(40, _omitFieldNames ? '' : 'historyWindow',
        subBuilder: $2.HistoryWindowCommand.$_createMessage)
    ..aOM<$2.HistoryCopyCommand>(41, _omitFieldNames ? '' : 'historyCopy',
        subBuilder: $2.HistoryCopyCommand.$_createMessage)
    ..aOM<$2.HistoryReleaseCommand>(42, _omitFieldNames ? '' : 'historyRelease',
        subBuilder: $2.HistoryReleaseCommand.$_createMessage)
    ..aOM<$2.HistoryBacklogStatusCommand>(
        43, _omitFieldNames ? '' : 'historyBacklogStatus',
        subBuilder: $2.HistoryBacklogStatusCommand.$_createMessage)
    ..aOM<$2.LiveScreenNextCommand>(44, _omitFieldNames ? '' : 'liveScreenNext',
        subBuilder: $2.LiveScreenNextCommand.$_createMessage)
    ..aOM<$2.HistorySearchCommand>(45, _omitFieldNames ? '' : 'historySearch',
        subBuilder: $2.HistorySearchCommand.$_createMessage)
    ..aOM<$3.EventSubscribeCommand>(46, _omitFieldNames ? '' : 'eventSubscribe',
        subBuilder: $3.EventSubscribeCommand.$_createMessage)
    ..aOM<$4.FileListCommand>(60, _omitFieldNames ? '' : 'fileList',
        subBuilder: $4.FileListCommand.$_createMessage)
    ..aOM<$4.FileStatCommand>(61, _omitFieldNames ? '' : 'fileStat',
        subBuilder: $4.FileStatCommand.$_createMessage)
    ..aOM<$4.FilePreviewCommand>(62, _omitFieldNames ? '' : 'filePreview',
        subBuilder: $4.FilePreviewCommand.$_createMessage)
    ..aOM<$4.FileMkdirCommand>(63, _omitFieldNames ? '' : 'fileMkdir',
        subBuilder: $4.FileMkdirCommand.$_createMessage)
    ..aOM<$4.FileRenameCommand>(64, _omitFieldNames ? '' : 'fileRename',
        subBuilder: $4.FileRenameCommand.$_createMessage)
    ..aOM<$4.FileDeleteCommand>(65, _omitFieldNames ? '' : 'fileDelete',
        subBuilder: $4.FileDeleteCommand.$_createMessage)
    ..aOM<$4.FileCopyCommand>(66, _omitFieldNames ? '' : 'fileCopy',
        subBuilder: $4.FileCopyCommand.$_createMessage)
    ..aOM<$4.FileMoveCommand>(67, _omitFieldNames ? '' : 'fileMove',
        subBuilder: $4.FileMoveCommand.$_createMessage)
    ..aOM<$4.FileDownloadOpenCommand>(
        68, _omitFieldNames ? '' : 'fileDownloadOpen',
        subBuilder: $4.FileDownloadOpenCommand.$_createMessage)
    ..aOM<$4.FileUploadOpenCommand>(69, _omitFieldNames ? '' : 'fileUploadOpen',
        subBuilder: $4.FileUploadOpenCommand.$_createMessage)
    ..aOM<$4.FileTransferCancelCommand>(
        70, _omitFieldNames ? '' : 'fileTransferCancel',
        subBuilder: $4.FileTransferCancelCommand.$_createMessage)
    ..aOM<$5.StorageGetCommand>(80, _omitFieldNames ? '' : 'storageGet',
        subBuilder: $5.StorageGetCommand.$_createMessage)
    ..aOM<$5.StoragePutCommand>(81, _omitFieldNames ? '' : 'storagePut',
        subBuilder: $5.StoragePutCommand.$_createMessage)
    ..aOM<$5.StorageDeleteCommand>(82, _omitFieldNames ? '' : 'storageDelete',
        subBuilder: $5.StorageDeleteCommand.$_createMessage)
    ..aOM<$5.StorageListCommand>(83, _omitFieldNames ? '' : 'storageList',
        subBuilder: $5.StorageListCommand.$_createMessage)
    ..aOM<$6.ClientAccessIdentityCommand>(
        100, _omitFieldNames ? '' : 'clientAccessIdentity',
        subBuilder: $6.ClientAccessIdentityCommand.$_createMessage)
    ..aOM<$6.ClientAccessListCommand>(
        101, _omitFieldNames ? '' : 'clientAccessList',
        subBuilder: $6.ClientAccessListCommand.$_createMessage)
    ..aOM<$6.ClientAccessTicketCreateCommand>(
        102, _omitFieldNames ? '' : 'clientAccessTicketCreate',
        subBuilder: $6.ClientAccessTicketCreateCommand.$_createMessage)
    ..aOM<$6.ClientAccessRevokeCommand>(
        103, _omitFieldNames ? '' : 'clientAccessRevoke',
        subBuilder: $6.ClientAccessRevokeCommand.$_createMessage)
    ..aOM<$6.RemoteStatusCommand>(110, _omitFieldNames ? '' : 'remoteStatus',
        subBuilder: $6.RemoteStatusCommand.$_createMessage)
    ..aOM<$6.RemoteLocalEnableCommand>(
        112, _omitFieldNames ? '' : 'remoteLocalEnable',
        subBuilder: $6.RemoteLocalEnableCommand.$_createMessage)
    ..aOM<$6.RemoteLocalStatusCommand>(
        113, _omitFieldNames ? '' : 'remoteLocalStatus',
        subBuilder: $6.RemoteLocalStatusCommand.$_createMessage)
    ..aOM<$6.RemoteLocalDisableCommand>(
        114, _omitFieldNames ? '' : 'remoteLocalDisable',
        subBuilder: $6.RemoteLocalDisableCommand.$_createMessage)
    ..aOM<$6.RemoteCloudEdgesCommand>(
        115, _omitFieldNames ? '' : 'remoteCloudEdges',
        subBuilder: $6.RemoteCloudEdgesCommand.$_createMessage)
    ..aOM<$6.RemoteCloudPreferEdgeCommand>(
        116, _omitFieldNames ? '' : 'remoteCloudPreferEdge',
        subBuilder: $6.RemoteCloudPreferEdgeCommand.$_createMessage)
    ..aOM<$6.RemoteCloudReselectEdgeCommand>(
        117, _omitFieldNames ? '' : 'remoteCloudReselectEdge',
        subBuilder: $6.RemoteCloudReselectEdgeCommand.$_createMessage)
    ..aOM<$6.RemoteCloudStatusCommand>(
        118, _omitFieldNames ? '' : 'remoteCloudStatus',
        subBuilder: $6.RemoteCloudStatusCommand.$_createMessage)
    ..aOM<$6.RemoteCloudEnableCommand>(
        119, _omitFieldNames ? '' : 'remoteCloudEnable',
        subBuilder: $6.RemoteCloudEnableCommand.$_createMessage)
    ..aOM<$6.RemoteCloudDisableCommand>(
        120, _omitFieldNames ? '' : 'remoteCloudDisable',
        subBuilder: $6.RemoteCloudDisableCommand.$_createMessage)
    ..aOM<BrowserProxyOpenCommand>(
        121, _omitFieldNames ? '' : 'browserProxyOpen',
        subBuilder: BrowserProxyOpenCommand.$_createMessage)
    ..aOM<DesktopSessionOpenCommand>(
        130, _omitFieldNames ? '' : 'desktopSessionOpen',
        subBuilder: DesktopSessionOpenCommand.$_createMessage)
    ..aOM<DesktopSessionAnswerCommand>(
        131, _omitFieldNames ? '' : 'desktopSessionAnswer',
        subBuilder: DesktopSessionAnswerCommand.$_createMessage)
    ..aOM<DesktopSessionControlCommand>(
        132, _omitFieldNames ? '' : 'desktopSessionControl',
        subBuilder: DesktopSessionControlCommand.$_createMessage)
    ..aOM<DesktopSessionCloseCommand>(
        133, _omitFieldNames ? '' : 'desktopSessionClose',
        subBuilder: DesktopSessionCloseCommand.$_createMessage)
    ..aOM<$6.ActiveSessionListCommand>(
        140, _omitFieldNames ? '' : 'activeSessionList',
        subBuilder: $6.ActiveSessionListCommand.$_createMessage)
    ..aOM<$6.ActiveSessionSetViewOnlyCommand>(
        141, _omitFieldNames ? '' : 'activeSessionSetViewOnly',
        subBuilder: $6.ActiveSessionSetViewOnlyCommand.$_createMessage)
    ..aOM<$6.ActiveSessionKickCommand>(
        142, _omitFieldNames ? '' : 'activeSessionKick',
        subBuilder: $6.ActiveSessionKickCommand.$_createMessage)
    ..aOM<$6.AssistCodeCreateCommand>(
        150, _omitFieldNames ? '' : 'assistCodeCreate',
        subBuilder: $6.AssistCodeCreateCommand.$_createMessage)
    ..aOM<$6.AssistCodeCancelCommand>(
        151, _omitFieldNames ? '' : 'assistCodeCancel',
        subBuilder: $6.AssistCodeCancelCommand.$_createMessage)
    ..aOM<$6.AssistConsentListCommand>(
        152, _omitFieldNames ? '' : 'assistConsentList',
        subBuilder: $6.AssistConsentListCommand.$_createMessage)
    ..aOM<$6.AssistConsentDecideCommand>(
        153, _omitFieldNames ? '' : 'assistConsentDecide',
        subBuilder: $6.AssistConsentDecideCommand.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CommandEnvelope clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CommandEnvelope copyWith(void Function(CommandEnvelope) updates) =>
      super.copyWith((message) => updates(message as CommandEnvelope))
          as CommandEnvelope;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use CommandEnvelope() / CommandEnvelope.new instead')
  static CommandEnvelope create() => CommandEnvelope._();
  static $pb.GeneratedMessage $_createMessage() => CommandEnvelope._();
  @$core.override
  CommandEnvelope createEmptyInstance() => CommandEnvelope._();
  @$core.pragma('dart2js:noInline')
  static CommandEnvelope getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<CommandEnvelope>(
          CommandEnvelope.$_createMessage);
  static CommandEnvelope? _defaultInstance;

  @$pb.TagNumber(10)
  @$pb.TagNumber(11)
  @$pb.TagNumber(20)
  @$pb.TagNumber(21)
  @$pb.TagNumber(22)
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
  @$pb.TagNumber(40)
  @$pb.TagNumber(41)
  @$pb.TagNumber(42)
  @$pb.TagNumber(43)
  @$pb.TagNumber(44)
  @$pb.TagNumber(45)
  @$pb.TagNumber(46)
  @$pb.TagNumber(60)
  @$pb.TagNumber(61)
  @$pb.TagNumber(62)
  @$pb.TagNumber(63)
  @$pb.TagNumber(64)
  @$pb.TagNumber(65)
  @$pb.TagNumber(66)
  @$pb.TagNumber(67)
  @$pb.TagNumber(68)
  @$pb.TagNumber(69)
  @$pb.TagNumber(70)
  @$pb.TagNumber(80)
  @$pb.TagNumber(81)
  @$pb.TagNumber(82)
  @$pb.TagNumber(83)
  @$pb.TagNumber(100)
  @$pb.TagNumber(101)
  @$pb.TagNumber(102)
  @$pb.TagNumber(103)
  @$pb.TagNumber(110)
  @$pb.TagNumber(112)
  @$pb.TagNumber(113)
  @$pb.TagNumber(114)
  @$pb.TagNumber(115)
  @$pb.TagNumber(116)
  @$pb.TagNumber(117)
  @$pb.TagNumber(118)
  @$pb.TagNumber(119)
  @$pb.TagNumber(120)
  @$pb.TagNumber(121)
  @$pb.TagNumber(130)
  @$pb.TagNumber(131)
  @$pb.TagNumber(132)
  @$pb.TagNumber(133)
  @$pb.TagNumber(140)
  @$pb.TagNumber(141)
  @$pb.TagNumber(142)
  @$pb.TagNumber(150)
  @$pb.TagNumber(151)
  @$pb.TagNumber(152)
  @$pb.TagNumber(153)
  CommandEnvelope_Command whichCommand() =>
      _CommandEnvelope_CommandByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(10)
  @$pb.TagNumber(11)
  @$pb.TagNumber(20)
  @$pb.TagNumber(21)
  @$pb.TagNumber(22)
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
  @$pb.TagNumber(40)
  @$pb.TagNumber(41)
  @$pb.TagNumber(42)
  @$pb.TagNumber(43)
  @$pb.TagNumber(44)
  @$pb.TagNumber(45)
  @$pb.TagNumber(46)
  @$pb.TagNumber(60)
  @$pb.TagNumber(61)
  @$pb.TagNumber(62)
  @$pb.TagNumber(63)
  @$pb.TagNumber(64)
  @$pb.TagNumber(65)
  @$pb.TagNumber(66)
  @$pb.TagNumber(67)
  @$pb.TagNumber(68)
  @$pb.TagNumber(69)
  @$pb.TagNumber(70)
  @$pb.TagNumber(80)
  @$pb.TagNumber(81)
  @$pb.TagNumber(82)
  @$pb.TagNumber(83)
  @$pb.TagNumber(100)
  @$pb.TagNumber(101)
  @$pb.TagNumber(102)
  @$pb.TagNumber(103)
  @$pb.TagNumber(110)
  @$pb.TagNumber(112)
  @$pb.TagNumber(113)
  @$pb.TagNumber(114)
  @$pb.TagNumber(115)
  @$pb.TagNumber(116)
  @$pb.TagNumber(117)
  @$pb.TagNumber(118)
  @$pb.TagNumber(119)
  @$pb.TagNumber(120)
  @$pb.TagNumber(121)
  @$pb.TagNumber(130)
  @$pb.TagNumber(131)
  @$pb.TagNumber(132)
  @$pb.TagNumber(133)
  @$pb.TagNumber(140)
  @$pb.TagNumber(141)
  @$pb.TagNumber(142)
  @$pb.TagNumber(150)
  @$pb.TagNumber(151)
  @$pb.TagNumber(152)
  @$pb.TagNumber(153)
  void clearCommand() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  $0.RequestContext get context => $_getN(0);
  @$pb.TagNumber(1)
  set context($0.RequestContext value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasContext() => $_has(0);
  @$pb.TagNumber(1)
  void clearContext() => $_clearField(1);
  @$pb.TagNumber(1)
  $0.RequestContext ensureContext() => $_ensure(0);

  @$pb.TagNumber(10)
  CancelOperationCommand get cancelOperation => $_getN(1);
  @$pb.TagNumber(10)
  set cancelOperation(CancelOperationCommand value) => $_setField(10, value);
  @$pb.TagNumber(10)
  $core.bool hasCancelOperation() => $_has(1);
  @$pb.TagNumber(10)
  void clearCancelOperation() => $_clearField(10);
  @$pb.TagNumber(10)
  CancelOperationCommand ensureCancelOperation() => $_ensure(1);

  @$pb.TagNumber(11)
  ReleaseResourceCommand get releaseResource => $_getN(2);
  @$pb.TagNumber(11)
  set releaseResource(ReleaseResourceCommand value) => $_setField(11, value);
  @$pb.TagNumber(11)
  $core.bool hasReleaseResource() => $_has(2);
  @$pb.TagNumber(11)
  void clearReleaseResource() => $_clearField(11);
  @$pb.TagNumber(11)
  ReleaseResourceCommand ensureReleaseResource() => $_ensure(2);

  @$pb.TagNumber(20)
  $1.TerminalDefaultsCommand get terminalDefaults => $_getN(3);
  @$pb.TagNumber(20)
  set terminalDefaults($1.TerminalDefaultsCommand value) =>
      $_setField(20, value);
  @$pb.TagNumber(20)
  $core.bool hasTerminalDefaults() => $_has(3);
  @$pb.TagNumber(20)
  void clearTerminalDefaults() => $_clearField(20);
  @$pb.TagNumber(20)
  $1.TerminalDefaultsCommand ensureTerminalDefaults() => $_ensure(3);

  @$pb.TagNumber(21)
  $1.TerminalCreateCommand get terminalCreate => $_getN(4);
  @$pb.TagNumber(21)
  set terminalCreate($1.TerminalCreateCommand value) => $_setField(21, value);
  @$pb.TagNumber(21)
  $core.bool hasTerminalCreate() => $_has(4);
  @$pb.TagNumber(21)
  void clearTerminalCreate() => $_clearField(21);
  @$pb.TagNumber(21)
  $1.TerminalCreateCommand ensureTerminalCreate() => $_ensure(4);

  @$pb.TagNumber(22)
  $1.TerminalListCommand get terminalList => $_getN(5);
  @$pb.TagNumber(22)
  set terminalList($1.TerminalListCommand value) => $_setField(22, value);
  @$pb.TagNumber(22)
  $core.bool hasTerminalList() => $_has(5);
  @$pb.TagNumber(22)
  void clearTerminalList() => $_clearField(22);
  @$pb.TagNumber(22)
  $1.TerminalListCommand ensureTerminalList() => $_ensure(5);

  @$pb.TagNumber(23)
  $1.TerminalGetCommand get terminalGet => $_getN(6);
  @$pb.TagNumber(23)
  set terminalGet($1.TerminalGetCommand value) => $_setField(23, value);
  @$pb.TagNumber(23)
  $core.bool hasTerminalGet() => $_has(6);
  @$pb.TagNumber(23)
  void clearTerminalGet() => $_clearField(23);
  @$pb.TagNumber(23)
  $1.TerminalGetCommand ensureTerminalGet() => $_ensure(6);

  @$pb.TagNumber(24)
  $1.TerminalRestartCommand get terminalRestart => $_getN(7);
  @$pb.TagNumber(24)
  set terminalRestart($1.TerminalRestartCommand value) => $_setField(24, value);
  @$pb.TagNumber(24)
  $core.bool hasTerminalRestart() => $_has(7);
  @$pb.TagNumber(24)
  void clearTerminalRestart() => $_clearField(24);
  @$pb.TagNumber(24)
  $1.TerminalRestartCommand ensureTerminalRestart() => $_ensure(7);

  @$pb.TagNumber(25)
  $1.TerminalKillCommand get terminalKill => $_getN(8);
  @$pb.TagNumber(25)
  set terminalKill($1.TerminalKillCommand value) => $_setField(25, value);
  @$pb.TagNumber(25)
  $core.bool hasTerminalKill() => $_has(8);
  @$pb.TagNumber(25)
  void clearTerminalKill() => $_clearField(25);
  @$pb.TagNumber(25)
  $1.TerminalKillCommand ensureTerminalKill() => $_ensure(8);

  @$pb.TagNumber(26)
  $1.TerminalRemoveCommand get terminalRemove => $_getN(9);
  @$pb.TagNumber(26)
  set terminalRemove($1.TerminalRemoveCommand value) => $_setField(26, value);
  @$pb.TagNumber(26)
  $core.bool hasTerminalRemove() => $_has(9);
  @$pb.TagNumber(26)
  void clearTerminalRemove() => $_clearField(26);
  @$pb.TagNumber(26)
  $1.TerminalRemoveCommand ensureTerminalRemove() => $_ensure(9);

  @$pb.TagNumber(27)
  $1.TerminalSetMetadataCommand get terminalSetMetadata => $_getN(10);
  @$pb.TagNumber(27)
  set terminalSetMetadata($1.TerminalSetMetadataCommand value) =>
      $_setField(27, value);
  @$pb.TagNumber(27)
  $core.bool hasTerminalSetMetadata() => $_has(10);
  @$pb.TagNumber(27)
  void clearTerminalSetMetadata() => $_clearField(27);
  @$pb.TagNumber(27)
  $1.TerminalSetMetadataCommand ensureTerminalSetMetadata() => $_ensure(10);

  @$pb.TagNumber(28)
  $1.TerminalSetTagsCommand get terminalSetTags => $_getN(11);
  @$pb.TagNumber(28)
  set terminalSetTags($1.TerminalSetTagsCommand value) => $_setField(28, value);
  @$pb.TagNumber(28)
  $core.bool hasTerminalSetTags() => $_has(11);
  @$pb.TagNumber(28)
  void clearTerminalSetTags() => $_clearField(28);
  @$pb.TagNumber(28)
  $1.TerminalSetTagsCommand ensureTerminalSetTags() => $_ensure(11);

  @$pb.TagNumber(29)
  $1.TerminalAttachCommand get terminalAttach => $_getN(12);
  @$pb.TagNumber(29)
  set terminalAttach($1.TerminalAttachCommand value) => $_setField(29, value);
  @$pb.TagNumber(29)
  $core.bool hasTerminalAttach() => $_has(12);
  @$pb.TagNumber(29)
  void clearTerminalAttach() => $_clearField(29);
  @$pb.TagNumber(29)
  $1.TerminalAttachCommand ensureTerminalAttach() => $_ensure(12);

  @$pb.TagNumber(30)
  $1.TerminalDetachCommand get terminalDetach => $_getN(13);
  @$pb.TagNumber(30)
  set terminalDetach($1.TerminalDetachCommand value) => $_setField(30, value);
  @$pb.TagNumber(30)
  $core.bool hasTerminalDetach() => $_has(13);
  @$pb.TagNumber(30)
  void clearTerminalDetach() => $_clearField(30);
  @$pb.TagNumber(30)
  $1.TerminalDetachCommand ensureTerminalDetach() => $_ensure(13);

  @$pb.TagNumber(31)
  $1.TerminalInputCommand get terminalInput => $_getN(14);
  @$pb.TagNumber(31)
  set terminalInput($1.TerminalInputCommand value) => $_setField(31, value);
  @$pb.TagNumber(31)
  $core.bool hasTerminalInput() => $_has(14);
  @$pb.TagNumber(31)
  void clearTerminalInput() => $_clearField(31);
  @$pb.TagNumber(31)
  $1.TerminalInputCommand ensureTerminalInput() => $_ensure(14);

  @$pb.TagNumber(32)
  $1.TerminalResizeCommand get terminalResize => $_getN(15);
  @$pb.TagNumber(32)
  set terminalResize($1.TerminalResizeCommand value) => $_setField(32, value);
  @$pb.TagNumber(32)
  $core.bool hasTerminalResize() => $_has(15);
  @$pb.TagNumber(32)
  void clearTerminalResize() => $_clearField(32);
  @$pb.TagNumber(32)
  $1.TerminalResizeCommand ensureTerminalResize() => $_ensure(15);

  @$pb.TagNumber(33)
  $1.TerminalResizeLockCommand get terminalResizeLock => $_getN(16);
  @$pb.TagNumber(33)
  set terminalResizeLock($1.TerminalResizeLockCommand value) =>
      $_setField(33, value);
  @$pb.TagNumber(33)
  $core.bool hasTerminalResizeLock() => $_has(16);
  @$pb.TagNumber(33)
  void clearTerminalResizeLock() => $_clearField(33);
  @$pb.TagNumber(33)
  $1.TerminalResizeLockCommand ensureTerminalResizeLock() => $_ensure(16);

  @$pb.TagNumber(34)
  $1.PathListDirectoriesCommand get pathListDirectories => $_getN(17);
  @$pb.TagNumber(34)
  set pathListDirectories($1.PathListDirectoriesCommand value) =>
      $_setField(34, value);
  @$pb.TagNumber(34)
  $core.bool hasPathListDirectories() => $_has(17);
  @$pb.TagNumber(34)
  void clearPathListDirectories() => $_clearField(34);
  @$pb.TagNumber(34)
  $1.PathListDirectoriesCommand ensurePathListDirectories() => $_ensure(17);

  @$pb.TagNumber(40)
  $2.HistoryWindowCommand get historyWindow => $_getN(18);
  @$pb.TagNumber(40)
  set historyWindow($2.HistoryWindowCommand value) => $_setField(40, value);
  @$pb.TagNumber(40)
  $core.bool hasHistoryWindow() => $_has(18);
  @$pb.TagNumber(40)
  void clearHistoryWindow() => $_clearField(40);
  @$pb.TagNumber(40)
  $2.HistoryWindowCommand ensureHistoryWindow() => $_ensure(18);

  @$pb.TagNumber(41)
  $2.HistoryCopyCommand get historyCopy => $_getN(19);
  @$pb.TagNumber(41)
  set historyCopy($2.HistoryCopyCommand value) => $_setField(41, value);
  @$pb.TagNumber(41)
  $core.bool hasHistoryCopy() => $_has(19);
  @$pb.TagNumber(41)
  void clearHistoryCopy() => $_clearField(41);
  @$pb.TagNumber(41)
  $2.HistoryCopyCommand ensureHistoryCopy() => $_ensure(19);

  @$pb.TagNumber(42)
  $2.HistoryReleaseCommand get historyRelease => $_getN(20);
  @$pb.TagNumber(42)
  set historyRelease($2.HistoryReleaseCommand value) => $_setField(42, value);
  @$pb.TagNumber(42)
  $core.bool hasHistoryRelease() => $_has(20);
  @$pb.TagNumber(42)
  void clearHistoryRelease() => $_clearField(42);
  @$pb.TagNumber(42)
  $2.HistoryReleaseCommand ensureHistoryRelease() => $_ensure(20);

  @$pb.TagNumber(43)
  $2.HistoryBacklogStatusCommand get historyBacklogStatus => $_getN(21);
  @$pb.TagNumber(43)
  set historyBacklogStatus($2.HistoryBacklogStatusCommand value) =>
      $_setField(43, value);
  @$pb.TagNumber(43)
  $core.bool hasHistoryBacklogStatus() => $_has(21);
  @$pb.TagNumber(43)
  void clearHistoryBacklogStatus() => $_clearField(43);
  @$pb.TagNumber(43)
  $2.HistoryBacklogStatusCommand ensureHistoryBacklogStatus() => $_ensure(21);

  @$pb.TagNumber(44)
  $2.LiveScreenNextCommand get liveScreenNext => $_getN(22);
  @$pb.TagNumber(44)
  set liveScreenNext($2.LiveScreenNextCommand value) => $_setField(44, value);
  @$pb.TagNumber(44)
  $core.bool hasLiveScreenNext() => $_has(22);
  @$pb.TagNumber(44)
  void clearLiveScreenNext() => $_clearField(44);
  @$pb.TagNumber(44)
  $2.LiveScreenNextCommand ensureLiveScreenNext() => $_ensure(22);

  @$pb.TagNumber(45)
  $2.HistorySearchCommand get historySearch => $_getN(23);
  @$pb.TagNumber(45)
  set historySearch($2.HistorySearchCommand value) => $_setField(45, value);
  @$pb.TagNumber(45)
  $core.bool hasHistorySearch() => $_has(23);
  @$pb.TagNumber(45)
  void clearHistorySearch() => $_clearField(45);
  @$pb.TagNumber(45)
  $2.HistorySearchCommand ensureHistorySearch() => $_ensure(23);

  @$pb.TagNumber(46)
  $3.EventSubscribeCommand get eventSubscribe => $_getN(24);
  @$pb.TagNumber(46)
  set eventSubscribe($3.EventSubscribeCommand value) => $_setField(46, value);
  @$pb.TagNumber(46)
  $core.bool hasEventSubscribe() => $_has(24);
  @$pb.TagNumber(46)
  void clearEventSubscribe() => $_clearField(46);
  @$pb.TagNumber(46)
  $3.EventSubscribeCommand ensureEventSubscribe() => $_ensure(24);

  @$pb.TagNumber(60)
  $4.FileListCommand get fileList => $_getN(25);
  @$pb.TagNumber(60)
  set fileList($4.FileListCommand value) => $_setField(60, value);
  @$pb.TagNumber(60)
  $core.bool hasFileList() => $_has(25);
  @$pb.TagNumber(60)
  void clearFileList() => $_clearField(60);
  @$pb.TagNumber(60)
  $4.FileListCommand ensureFileList() => $_ensure(25);

  @$pb.TagNumber(61)
  $4.FileStatCommand get fileStat => $_getN(26);
  @$pb.TagNumber(61)
  set fileStat($4.FileStatCommand value) => $_setField(61, value);
  @$pb.TagNumber(61)
  $core.bool hasFileStat() => $_has(26);
  @$pb.TagNumber(61)
  void clearFileStat() => $_clearField(61);
  @$pb.TagNumber(61)
  $4.FileStatCommand ensureFileStat() => $_ensure(26);

  @$pb.TagNumber(62)
  $4.FilePreviewCommand get filePreview => $_getN(27);
  @$pb.TagNumber(62)
  set filePreview($4.FilePreviewCommand value) => $_setField(62, value);
  @$pb.TagNumber(62)
  $core.bool hasFilePreview() => $_has(27);
  @$pb.TagNumber(62)
  void clearFilePreview() => $_clearField(62);
  @$pb.TagNumber(62)
  $4.FilePreviewCommand ensureFilePreview() => $_ensure(27);

  @$pb.TagNumber(63)
  $4.FileMkdirCommand get fileMkdir => $_getN(28);
  @$pb.TagNumber(63)
  set fileMkdir($4.FileMkdirCommand value) => $_setField(63, value);
  @$pb.TagNumber(63)
  $core.bool hasFileMkdir() => $_has(28);
  @$pb.TagNumber(63)
  void clearFileMkdir() => $_clearField(63);
  @$pb.TagNumber(63)
  $4.FileMkdirCommand ensureFileMkdir() => $_ensure(28);

  @$pb.TagNumber(64)
  $4.FileRenameCommand get fileRename => $_getN(29);
  @$pb.TagNumber(64)
  set fileRename($4.FileRenameCommand value) => $_setField(64, value);
  @$pb.TagNumber(64)
  $core.bool hasFileRename() => $_has(29);
  @$pb.TagNumber(64)
  void clearFileRename() => $_clearField(64);
  @$pb.TagNumber(64)
  $4.FileRenameCommand ensureFileRename() => $_ensure(29);

  @$pb.TagNumber(65)
  $4.FileDeleteCommand get fileDelete => $_getN(30);
  @$pb.TagNumber(65)
  set fileDelete($4.FileDeleteCommand value) => $_setField(65, value);
  @$pb.TagNumber(65)
  $core.bool hasFileDelete() => $_has(30);
  @$pb.TagNumber(65)
  void clearFileDelete() => $_clearField(65);
  @$pb.TagNumber(65)
  $4.FileDeleteCommand ensureFileDelete() => $_ensure(30);

  @$pb.TagNumber(66)
  $4.FileCopyCommand get fileCopy => $_getN(31);
  @$pb.TagNumber(66)
  set fileCopy($4.FileCopyCommand value) => $_setField(66, value);
  @$pb.TagNumber(66)
  $core.bool hasFileCopy() => $_has(31);
  @$pb.TagNumber(66)
  void clearFileCopy() => $_clearField(66);
  @$pb.TagNumber(66)
  $4.FileCopyCommand ensureFileCopy() => $_ensure(31);

  @$pb.TagNumber(67)
  $4.FileMoveCommand get fileMove => $_getN(32);
  @$pb.TagNumber(67)
  set fileMove($4.FileMoveCommand value) => $_setField(67, value);
  @$pb.TagNumber(67)
  $core.bool hasFileMove() => $_has(32);
  @$pb.TagNumber(67)
  void clearFileMove() => $_clearField(67);
  @$pb.TagNumber(67)
  $4.FileMoveCommand ensureFileMove() => $_ensure(32);

  @$pb.TagNumber(68)
  $4.FileDownloadOpenCommand get fileDownloadOpen => $_getN(33);
  @$pb.TagNumber(68)
  set fileDownloadOpen($4.FileDownloadOpenCommand value) =>
      $_setField(68, value);
  @$pb.TagNumber(68)
  $core.bool hasFileDownloadOpen() => $_has(33);
  @$pb.TagNumber(68)
  void clearFileDownloadOpen() => $_clearField(68);
  @$pb.TagNumber(68)
  $4.FileDownloadOpenCommand ensureFileDownloadOpen() => $_ensure(33);

  @$pb.TagNumber(69)
  $4.FileUploadOpenCommand get fileUploadOpen => $_getN(34);
  @$pb.TagNumber(69)
  set fileUploadOpen($4.FileUploadOpenCommand value) => $_setField(69, value);
  @$pb.TagNumber(69)
  $core.bool hasFileUploadOpen() => $_has(34);
  @$pb.TagNumber(69)
  void clearFileUploadOpen() => $_clearField(69);
  @$pb.TagNumber(69)
  $4.FileUploadOpenCommand ensureFileUploadOpen() => $_ensure(34);

  @$pb.TagNumber(70)
  $4.FileTransferCancelCommand get fileTransferCancel => $_getN(35);
  @$pb.TagNumber(70)
  set fileTransferCancel($4.FileTransferCancelCommand value) =>
      $_setField(70, value);
  @$pb.TagNumber(70)
  $core.bool hasFileTransferCancel() => $_has(35);
  @$pb.TagNumber(70)
  void clearFileTransferCancel() => $_clearField(70);
  @$pb.TagNumber(70)
  $4.FileTransferCancelCommand ensureFileTransferCancel() => $_ensure(35);

  @$pb.TagNumber(80)
  $5.StorageGetCommand get storageGet => $_getN(36);
  @$pb.TagNumber(80)
  set storageGet($5.StorageGetCommand value) => $_setField(80, value);
  @$pb.TagNumber(80)
  $core.bool hasStorageGet() => $_has(36);
  @$pb.TagNumber(80)
  void clearStorageGet() => $_clearField(80);
  @$pb.TagNumber(80)
  $5.StorageGetCommand ensureStorageGet() => $_ensure(36);

  @$pb.TagNumber(81)
  $5.StoragePutCommand get storagePut => $_getN(37);
  @$pb.TagNumber(81)
  set storagePut($5.StoragePutCommand value) => $_setField(81, value);
  @$pb.TagNumber(81)
  $core.bool hasStoragePut() => $_has(37);
  @$pb.TagNumber(81)
  void clearStoragePut() => $_clearField(81);
  @$pb.TagNumber(81)
  $5.StoragePutCommand ensureStoragePut() => $_ensure(37);

  @$pb.TagNumber(82)
  $5.StorageDeleteCommand get storageDelete => $_getN(38);
  @$pb.TagNumber(82)
  set storageDelete($5.StorageDeleteCommand value) => $_setField(82, value);
  @$pb.TagNumber(82)
  $core.bool hasStorageDelete() => $_has(38);
  @$pb.TagNumber(82)
  void clearStorageDelete() => $_clearField(82);
  @$pb.TagNumber(82)
  $5.StorageDeleteCommand ensureStorageDelete() => $_ensure(38);

  @$pb.TagNumber(83)
  $5.StorageListCommand get storageList => $_getN(39);
  @$pb.TagNumber(83)
  set storageList($5.StorageListCommand value) => $_setField(83, value);
  @$pb.TagNumber(83)
  $core.bool hasStorageList() => $_has(39);
  @$pb.TagNumber(83)
  void clearStorageList() => $_clearField(83);
  @$pb.TagNumber(83)
  $5.StorageListCommand ensureStorageList() => $_ensure(39);

  @$pb.TagNumber(100)
  $6.ClientAccessIdentityCommand get clientAccessIdentity => $_getN(40);
  @$pb.TagNumber(100)
  set clientAccessIdentity($6.ClientAccessIdentityCommand value) =>
      $_setField(100, value);
  @$pb.TagNumber(100)
  $core.bool hasClientAccessIdentity() => $_has(40);
  @$pb.TagNumber(100)
  void clearClientAccessIdentity() => $_clearField(100);
  @$pb.TagNumber(100)
  $6.ClientAccessIdentityCommand ensureClientAccessIdentity() => $_ensure(40);

  @$pb.TagNumber(101)
  $6.ClientAccessListCommand get clientAccessList => $_getN(41);
  @$pb.TagNumber(101)
  set clientAccessList($6.ClientAccessListCommand value) =>
      $_setField(101, value);
  @$pb.TagNumber(101)
  $core.bool hasClientAccessList() => $_has(41);
  @$pb.TagNumber(101)
  void clearClientAccessList() => $_clearField(101);
  @$pb.TagNumber(101)
  $6.ClientAccessListCommand ensureClientAccessList() => $_ensure(41);

  @$pb.TagNumber(102)
  $6.ClientAccessTicketCreateCommand get clientAccessTicketCreate => $_getN(42);
  @$pb.TagNumber(102)
  set clientAccessTicketCreate($6.ClientAccessTicketCreateCommand value) =>
      $_setField(102, value);
  @$pb.TagNumber(102)
  $core.bool hasClientAccessTicketCreate() => $_has(42);
  @$pb.TagNumber(102)
  void clearClientAccessTicketCreate() => $_clearField(102);
  @$pb.TagNumber(102)
  $6.ClientAccessTicketCreateCommand ensureClientAccessTicketCreate() =>
      $_ensure(42);

  @$pb.TagNumber(103)
  $6.ClientAccessRevokeCommand get clientAccessRevoke => $_getN(43);
  @$pb.TagNumber(103)
  set clientAccessRevoke($6.ClientAccessRevokeCommand value) =>
      $_setField(103, value);
  @$pb.TagNumber(103)
  $core.bool hasClientAccessRevoke() => $_has(43);
  @$pb.TagNumber(103)
  void clearClientAccessRevoke() => $_clearField(103);
  @$pb.TagNumber(103)
  $6.ClientAccessRevokeCommand ensureClientAccessRevoke() => $_ensure(43);

  @$pb.TagNumber(110)
  $6.RemoteStatusCommand get remoteStatus => $_getN(44);
  @$pb.TagNumber(110)
  set remoteStatus($6.RemoteStatusCommand value) => $_setField(110, value);
  @$pb.TagNumber(110)
  $core.bool hasRemoteStatus() => $_has(44);
  @$pb.TagNumber(110)
  void clearRemoteStatus() => $_clearField(110);
  @$pb.TagNumber(110)
  $6.RemoteStatusCommand ensureRemoteStatus() => $_ensure(44);

  @$pb.TagNumber(112)
  $6.RemoteLocalEnableCommand get remoteLocalEnable => $_getN(45);
  @$pb.TagNumber(112)
  set remoteLocalEnable($6.RemoteLocalEnableCommand value) =>
      $_setField(112, value);
  @$pb.TagNumber(112)
  $core.bool hasRemoteLocalEnable() => $_has(45);
  @$pb.TagNumber(112)
  void clearRemoteLocalEnable() => $_clearField(112);
  @$pb.TagNumber(112)
  $6.RemoteLocalEnableCommand ensureRemoteLocalEnable() => $_ensure(45);

  @$pb.TagNumber(113)
  $6.RemoteLocalStatusCommand get remoteLocalStatus => $_getN(46);
  @$pb.TagNumber(113)
  set remoteLocalStatus($6.RemoteLocalStatusCommand value) =>
      $_setField(113, value);
  @$pb.TagNumber(113)
  $core.bool hasRemoteLocalStatus() => $_has(46);
  @$pb.TagNumber(113)
  void clearRemoteLocalStatus() => $_clearField(113);
  @$pb.TagNumber(113)
  $6.RemoteLocalStatusCommand ensureRemoteLocalStatus() => $_ensure(46);

  @$pb.TagNumber(114)
  $6.RemoteLocalDisableCommand get remoteLocalDisable => $_getN(47);
  @$pb.TagNumber(114)
  set remoteLocalDisable($6.RemoteLocalDisableCommand value) =>
      $_setField(114, value);
  @$pb.TagNumber(114)
  $core.bool hasRemoteLocalDisable() => $_has(47);
  @$pb.TagNumber(114)
  void clearRemoteLocalDisable() => $_clearField(114);
  @$pb.TagNumber(114)
  $6.RemoteLocalDisableCommand ensureRemoteLocalDisable() => $_ensure(47);

  @$pb.TagNumber(115)
  $6.RemoteCloudEdgesCommand get remoteCloudEdges => $_getN(48);
  @$pb.TagNumber(115)
  set remoteCloudEdges($6.RemoteCloudEdgesCommand value) =>
      $_setField(115, value);
  @$pb.TagNumber(115)
  $core.bool hasRemoteCloudEdges() => $_has(48);
  @$pb.TagNumber(115)
  void clearRemoteCloudEdges() => $_clearField(115);
  @$pb.TagNumber(115)
  $6.RemoteCloudEdgesCommand ensureRemoteCloudEdges() => $_ensure(48);

  @$pb.TagNumber(116)
  $6.RemoteCloudPreferEdgeCommand get remoteCloudPreferEdge => $_getN(49);
  @$pb.TagNumber(116)
  set remoteCloudPreferEdge($6.RemoteCloudPreferEdgeCommand value) =>
      $_setField(116, value);
  @$pb.TagNumber(116)
  $core.bool hasRemoteCloudPreferEdge() => $_has(49);
  @$pb.TagNumber(116)
  void clearRemoteCloudPreferEdge() => $_clearField(116);
  @$pb.TagNumber(116)
  $6.RemoteCloudPreferEdgeCommand ensureRemoteCloudPreferEdge() => $_ensure(49);

  @$pb.TagNumber(117)
  $6.RemoteCloudReselectEdgeCommand get remoteCloudReselectEdge => $_getN(50);
  @$pb.TagNumber(117)
  set remoteCloudReselectEdge($6.RemoteCloudReselectEdgeCommand value) =>
      $_setField(117, value);
  @$pb.TagNumber(117)
  $core.bool hasRemoteCloudReselectEdge() => $_has(50);
  @$pb.TagNumber(117)
  void clearRemoteCloudReselectEdge() => $_clearField(117);
  @$pb.TagNumber(117)
  $6.RemoteCloudReselectEdgeCommand ensureRemoteCloudReselectEdge() =>
      $_ensure(50);

  @$pb.TagNumber(118)
  $6.RemoteCloudStatusCommand get remoteCloudStatus => $_getN(51);
  @$pb.TagNumber(118)
  set remoteCloudStatus($6.RemoteCloudStatusCommand value) =>
      $_setField(118, value);
  @$pb.TagNumber(118)
  $core.bool hasRemoteCloudStatus() => $_has(51);
  @$pb.TagNumber(118)
  void clearRemoteCloudStatus() => $_clearField(118);
  @$pb.TagNumber(118)
  $6.RemoteCloudStatusCommand ensureRemoteCloudStatus() => $_ensure(51);

  @$pb.TagNumber(119)
  $6.RemoteCloudEnableCommand get remoteCloudEnable => $_getN(52);
  @$pb.TagNumber(119)
  set remoteCloudEnable($6.RemoteCloudEnableCommand value) =>
      $_setField(119, value);
  @$pb.TagNumber(119)
  $core.bool hasRemoteCloudEnable() => $_has(52);
  @$pb.TagNumber(119)
  void clearRemoteCloudEnable() => $_clearField(119);
  @$pb.TagNumber(119)
  $6.RemoteCloudEnableCommand ensureRemoteCloudEnable() => $_ensure(52);

  @$pb.TagNumber(120)
  $6.RemoteCloudDisableCommand get remoteCloudDisable => $_getN(53);
  @$pb.TagNumber(120)
  set remoteCloudDisable($6.RemoteCloudDisableCommand value) =>
      $_setField(120, value);
  @$pb.TagNumber(120)
  $core.bool hasRemoteCloudDisable() => $_has(53);
  @$pb.TagNumber(120)
  void clearRemoteCloudDisable() => $_clearField(120);
  @$pb.TagNumber(120)
  $6.RemoteCloudDisableCommand ensureRemoteCloudDisable() => $_ensure(53);

  @$pb.TagNumber(121)
  BrowserProxyOpenCommand get browserProxyOpen => $_getN(54);
  @$pb.TagNumber(121)
  set browserProxyOpen(BrowserProxyOpenCommand value) => $_setField(121, value);
  @$pb.TagNumber(121)
  $core.bool hasBrowserProxyOpen() => $_has(54);
  @$pb.TagNumber(121)
  void clearBrowserProxyOpen() => $_clearField(121);
  @$pb.TagNumber(121)
  BrowserProxyOpenCommand ensureBrowserProxyOpen() => $_ensure(54);

  @$pb.TagNumber(130)
  DesktopSessionOpenCommand get desktopSessionOpen => $_getN(55);
  @$pb.TagNumber(130)
  set desktopSessionOpen(DesktopSessionOpenCommand value) =>
      $_setField(130, value);
  @$pb.TagNumber(130)
  $core.bool hasDesktopSessionOpen() => $_has(55);
  @$pb.TagNumber(130)
  void clearDesktopSessionOpen() => $_clearField(130);
  @$pb.TagNumber(130)
  DesktopSessionOpenCommand ensureDesktopSessionOpen() => $_ensure(55);

  @$pb.TagNumber(131)
  DesktopSessionAnswerCommand get desktopSessionAnswer => $_getN(56);
  @$pb.TagNumber(131)
  set desktopSessionAnswer(DesktopSessionAnswerCommand value) =>
      $_setField(131, value);
  @$pb.TagNumber(131)
  $core.bool hasDesktopSessionAnswer() => $_has(56);
  @$pb.TagNumber(131)
  void clearDesktopSessionAnswer() => $_clearField(131);
  @$pb.TagNumber(131)
  DesktopSessionAnswerCommand ensureDesktopSessionAnswer() => $_ensure(56);

  @$pb.TagNumber(132)
  DesktopSessionControlCommand get desktopSessionControl => $_getN(57);
  @$pb.TagNumber(132)
  set desktopSessionControl(DesktopSessionControlCommand value) =>
      $_setField(132, value);
  @$pb.TagNumber(132)
  $core.bool hasDesktopSessionControl() => $_has(57);
  @$pb.TagNumber(132)
  void clearDesktopSessionControl() => $_clearField(132);
  @$pb.TagNumber(132)
  DesktopSessionControlCommand ensureDesktopSessionControl() => $_ensure(57);

  @$pb.TagNumber(133)
  DesktopSessionCloseCommand get desktopSessionClose => $_getN(58);
  @$pb.TagNumber(133)
  set desktopSessionClose(DesktopSessionCloseCommand value) =>
      $_setField(133, value);
  @$pb.TagNumber(133)
  $core.bool hasDesktopSessionClose() => $_has(58);
  @$pb.TagNumber(133)
  void clearDesktopSessionClose() => $_clearField(133);
  @$pb.TagNumber(133)
  DesktopSessionCloseCommand ensureDesktopSessionClose() => $_ensure(58);

  @$pb.TagNumber(140)
  $6.ActiveSessionListCommand get activeSessionList => $_getN(59);
  @$pb.TagNumber(140)
  set activeSessionList($6.ActiveSessionListCommand value) =>
      $_setField(140, value);
  @$pb.TagNumber(140)
  $core.bool hasActiveSessionList() => $_has(59);
  @$pb.TagNumber(140)
  void clearActiveSessionList() => $_clearField(140);
  @$pb.TagNumber(140)
  $6.ActiveSessionListCommand ensureActiveSessionList() => $_ensure(59);

  @$pb.TagNumber(141)
  $6.ActiveSessionSetViewOnlyCommand get activeSessionSetViewOnly => $_getN(60);
  @$pb.TagNumber(141)
  set activeSessionSetViewOnly($6.ActiveSessionSetViewOnlyCommand value) =>
      $_setField(141, value);
  @$pb.TagNumber(141)
  $core.bool hasActiveSessionSetViewOnly() => $_has(60);
  @$pb.TagNumber(141)
  void clearActiveSessionSetViewOnly() => $_clearField(141);
  @$pb.TagNumber(141)
  $6.ActiveSessionSetViewOnlyCommand ensureActiveSessionSetViewOnly() =>
      $_ensure(60);

  @$pb.TagNumber(142)
  $6.ActiveSessionKickCommand get activeSessionKick => $_getN(61);
  @$pb.TagNumber(142)
  set activeSessionKick($6.ActiveSessionKickCommand value) =>
      $_setField(142, value);
  @$pb.TagNumber(142)
  $core.bool hasActiveSessionKick() => $_has(61);
  @$pb.TagNumber(142)
  void clearActiveSessionKick() => $_clearField(142);
  @$pb.TagNumber(142)
  $6.ActiveSessionKickCommand ensureActiveSessionKick() => $_ensure(61);

  @$pb.TagNumber(150)
  $6.AssistCodeCreateCommand get assistCodeCreate => $_getN(62);
  @$pb.TagNumber(150)
  set assistCodeCreate($6.AssistCodeCreateCommand value) =>
      $_setField(150, value);
  @$pb.TagNumber(150)
  $core.bool hasAssistCodeCreate() => $_has(62);
  @$pb.TagNumber(150)
  void clearAssistCodeCreate() => $_clearField(150);
  @$pb.TagNumber(150)
  $6.AssistCodeCreateCommand ensureAssistCodeCreate() => $_ensure(62);

  @$pb.TagNumber(151)
  $6.AssistCodeCancelCommand get assistCodeCancel => $_getN(63);
  @$pb.TagNumber(151)
  set assistCodeCancel($6.AssistCodeCancelCommand value) =>
      $_setField(151, value);
  @$pb.TagNumber(151)
  $core.bool hasAssistCodeCancel() => $_has(63);
  @$pb.TagNumber(151)
  void clearAssistCodeCancel() => $_clearField(151);
  @$pb.TagNumber(151)
  $6.AssistCodeCancelCommand ensureAssistCodeCancel() => $_ensure(63);

  @$pb.TagNumber(152)
  $6.AssistConsentListCommand get assistConsentList => $_getN(64);
  @$pb.TagNumber(152)
  set assistConsentList($6.AssistConsentListCommand value) =>
      $_setField(152, value);
  @$pb.TagNumber(152)
  $core.bool hasAssistConsentList() => $_has(64);
  @$pb.TagNumber(152)
  void clearAssistConsentList() => $_clearField(152);
  @$pb.TagNumber(152)
  $6.AssistConsentListCommand ensureAssistConsentList() => $_ensure(64);

  @$pb.TagNumber(153)
  $6.AssistConsentDecideCommand get assistConsentDecide => $_getN(65);
  @$pb.TagNumber(153)
  set assistConsentDecide($6.AssistConsentDecideCommand value) =>
      $_setField(153, value);
  @$pb.TagNumber(153)
  $core.bool hasAssistConsentDecide() => $_has(65);
  @$pb.TagNumber(153)
  void clearAssistConsentDecide() => $_clearField(153);
  @$pb.TagNumber(153)
  $6.AssistConsentDecideCommand ensureAssistConsentDecide() => $_ensure(65);
}

class AcknowledgeResult extends $pb.GeneratedMessage {
  factory AcknowledgeResult() => AcknowledgeResult._();

  AcknowledgeResult._();

  factory AcknowledgeResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AcknowledgeResult()..mergeFromBuffer(data, registry);
  factory AcknowledgeResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AcknowledgeResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AcknowledgeResult',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: AcknowledgeResult.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AcknowledgeResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AcknowledgeResult copyWith(void Function(AcknowledgeResult) updates) =>
      super.copyWith((message) => updates(message as AcknowledgeResult))
          as AcknowledgeResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use AcknowledgeResult() / AcknowledgeResult.new instead')
  static AcknowledgeResult create() => AcknowledgeResult._();
  static $pb.GeneratedMessage $_createMessage() => AcknowledgeResult._();
  @$core.override
  AcknowledgeResult createEmptyInstance() => AcknowledgeResult._();
  @$core.pragma('dart2js:noInline')
  static AcknowledgeResult getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<AcknowledgeResult>(
          AcknowledgeResult.$_createMessage);
  static AcknowledgeResult? _defaultInstance;
}

enum ResultEnvelope_Result {
  acknowledge,
  error,
  terminalDefaults,
  terminalCreate,
  terminalList,
  terminalGet,
  terminalAttach,
  terminalResize,
  pathListDirectories,
  historyWindow,
  historyCopy,
  historyBacklogStatus,
  liveScreen,
  historySearch,
  eventSubscription,
  fileList,
  fileStat,
  filePreview,
  fileOperation,
  fileBatch,
  fileTransferOpen,
  fileTransferCancel,
  storageGet,
  storagePut,
  storageDelete,
  storageList,
  clientAccessIdentity,
  clientAccessList,
  clientAccessTicketCreate,
  clientAccessRevoke,
  remoteStatus,
  remoteLocalStatus,
  remoteCloudEdges,
  remoteCloudStatus,
  browserProxyOpen,
  desktopSessionOpen,
  activeSessionList,
  activeSessionSetViewOnly,
  activeSessionKick,
  assistCodeCreate,
  assistCodeCancel,
  assistConsentList,
  assistConsentDecide,
  notSet
}

class ResultEnvelope extends $pb.GeneratedMessage {
  factory ResultEnvelope({
    $core.String? requestId,
    $0.EndpointSessionStamp? originSession,
    AcknowledgeResult? acknowledge,
    $0.ApiError? error,
    $1.TerminalDefaultsResult? terminalDefaults,
    $1.TerminalCreateResult? terminalCreate,
    $1.TerminalListResult? terminalList,
    $1.TerminalGetResult? terminalGet,
    $1.TerminalAttachResult? terminalAttach,
    $1.TerminalResizeResult? terminalResize,
    $1.PathListDirectoriesResult? pathListDirectories,
    $2.HistoryWindowResult? historyWindow,
    $2.HistoryCopyResult? historyCopy,
    $2.HistoryBacklogStatusResult? historyBacklogStatus,
    $2.NativeScreenResult? liveScreen,
    $2.HistorySearchResult? historySearch,
    $3.EventSubscriptionResult? eventSubscription,
    $4.FileListResult? fileList,
    $4.FileStatResult? fileStat,
    $4.FilePreviewResult? filePreview,
    $4.FileOperationResult? fileOperation,
    $4.FileBatchResult? fileBatch,
    $4.FileTransferOpenResult? fileTransferOpen,
    $4.FileTransferCancelResult? fileTransferCancel,
    $5.StorageGetResult? storageGet,
    $5.StoragePutResult? storagePut,
    $5.StorageDeleteResult? storageDelete,
    $5.StorageListResult? storageList,
    $6.ClientAccessIdentityResult? clientAccessIdentity,
    $6.ClientAccessListResult? clientAccessList,
    $6.ClientAccessTicketCreateResult? clientAccessTicketCreate,
    $6.ClientAccessRevokeResult? clientAccessRevoke,
    $6.RemoteStatusResult? remoteStatus,
    $6.RemoteLocalStatusResult? remoteLocalStatus,
    $6.RemoteCloudEdgesResult? remoteCloudEdges,
    $6.RemoteCloudStatusResult? remoteCloudStatus,
    BrowserProxyOpenResult? browserProxyOpen,
    DesktopSessionOpenResult? desktopSessionOpen,
    $6.ActiveSessionListResult? activeSessionList,
    $6.ActiveSessionSetViewOnlyResult? activeSessionSetViewOnly,
    $6.ActiveSessionKickResult? activeSessionKick,
    $6.AssistCodeCreateResult? assistCodeCreate,
    $6.AssistCodeCancelResult? assistCodeCancel,
    $6.AssistConsentListResult? assistConsentList,
    $6.AssistConsentDecideResult? assistConsentDecide,
  }) {
    final result = ResultEnvelope._();
    if (requestId != null) result.requestId = requestId;
    if (originSession != null) result.originSession = originSession;
    if (acknowledge != null) result.acknowledge = acknowledge;
    if (error != null) result.error = error;
    if (terminalDefaults != null) result.terminalDefaults = terminalDefaults;
    if (terminalCreate != null) result.terminalCreate = terminalCreate;
    if (terminalList != null) result.terminalList = terminalList;
    if (terminalGet != null) result.terminalGet = terminalGet;
    if (terminalAttach != null) result.terminalAttach = terminalAttach;
    if (terminalResize != null) result.terminalResize = terminalResize;
    if (pathListDirectories != null)
      result.pathListDirectories = pathListDirectories;
    if (historyWindow != null) result.historyWindow = historyWindow;
    if (historyCopy != null) result.historyCopy = historyCopy;
    if (historyBacklogStatus != null)
      result.historyBacklogStatus = historyBacklogStatus;
    if (liveScreen != null) result.liveScreen = liveScreen;
    if (historySearch != null) result.historySearch = historySearch;
    if (eventSubscription != null) result.eventSubscription = eventSubscription;
    if (fileList != null) result.fileList = fileList;
    if (fileStat != null) result.fileStat = fileStat;
    if (filePreview != null) result.filePreview = filePreview;
    if (fileOperation != null) result.fileOperation = fileOperation;
    if (fileBatch != null) result.fileBatch = fileBatch;
    if (fileTransferOpen != null) result.fileTransferOpen = fileTransferOpen;
    if (fileTransferCancel != null)
      result.fileTransferCancel = fileTransferCancel;
    if (storageGet != null) result.storageGet = storageGet;
    if (storagePut != null) result.storagePut = storagePut;
    if (storageDelete != null) result.storageDelete = storageDelete;
    if (storageList != null) result.storageList = storageList;
    if (clientAccessIdentity != null)
      result.clientAccessIdentity = clientAccessIdentity;
    if (clientAccessList != null) result.clientAccessList = clientAccessList;
    if (clientAccessTicketCreate != null)
      result.clientAccessTicketCreate = clientAccessTicketCreate;
    if (clientAccessRevoke != null)
      result.clientAccessRevoke = clientAccessRevoke;
    if (remoteStatus != null) result.remoteStatus = remoteStatus;
    if (remoteLocalStatus != null) result.remoteLocalStatus = remoteLocalStatus;
    if (remoteCloudEdges != null) result.remoteCloudEdges = remoteCloudEdges;
    if (remoteCloudStatus != null) result.remoteCloudStatus = remoteCloudStatus;
    if (browserProxyOpen != null) result.browserProxyOpen = browserProxyOpen;
    if (desktopSessionOpen != null)
      result.desktopSessionOpen = desktopSessionOpen;
    if (activeSessionList != null) result.activeSessionList = activeSessionList;
    if (activeSessionSetViewOnly != null)
      result.activeSessionSetViewOnly = activeSessionSetViewOnly;
    if (activeSessionKick != null) result.activeSessionKick = activeSessionKick;
    if (assistCodeCreate != null) result.assistCodeCreate = assistCodeCreate;
    if (assistCodeCancel != null) result.assistCodeCancel = assistCodeCancel;
    if (assistConsentList != null) result.assistConsentList = assistConsentList;
    if (assistConsentDecide != null)
      result.assistConsentDecide = assistConsentDecide;
    return result;
  }

  ResultEnvelope._();

  factory ResultEnvelope.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResultEnvelope()..mergeFromBuffer(data, registry);
  factory ResultEnvelope.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResultEnvelope()..mergeFromJson(json, registry);

  static const $core.Map<$core.int, ResultEnvelope_Result>
      _ResultEnvelope_ResultByTag = {
    10: ResultEnvelope_Result.acknowledge,
    11: ResultEnvelope_Result.error,
    20: ResultEnvelope_Result.terminalDefaults,
    21: ResultEnvelope_Result.terminalCreate,
    22: ResultEnvelope_Result.terminalList,
    23: ResultEnvelope_Result.terminalGet,
    24: ResultEnvelope_Result.terminalAttach,
    25: ResultEnvelope_Result.terminalResize,
    26: ResultEnvelope_Result.pathListDirectories,
    40: ResultEnvelope_Result.historyWindow,
    41: ResultEnvelope_Result.historyCopy,
    42: ResultEnvelope_Result.historyBacklogStatus,
    43: ResultEnvelope_Result.liveScreen,
    44: ResultEnvelope_Result.historySearch,
    45: ResultEnvelope_Result.eventSubscription,
    60: ResultEnvelope_Result.fileList,
    61: ResultEnvelope_Result.fileStat,
    62: ResultEnvelope_Result.filePreview,
    63: ResultEnvelope_Result.fileOperation,
    64: ResultEnvelope_Result.fileBatch,
    65: ResultEnvelope_Result.fileTransferOpen,
    66: ResultEnvelope_Result.fileTransferCancel,
    80: ResultEnvelope_Result.storageGet,
    81: ResultEnvelope_Result.storagePut,
    82: ResultEnvelope_Result.storageDelete,
    83: ResultEnvelope_Result.storageList,
    100: ResultEnvelope_Result.clientAccessIdentity,
    101: ResultEnvelope_Result.clientAccessList,
    102: ResultEnvelope_Result.clientAccessTicketCreate,
    103: ResultEnvelope_Result.clientAccessRevoke,
    110: ResultEnvelope_Result.remoteStatus,
    112: ResultEnvelope_Result.remoteLocalStatus,
    113: ResultEnvelope_Result.remoteCloudEdges,
    114: ResultEnvelope_Result.remoteCloudStatus,
    115: ResultEnvelope_Result.browserProxyOpen,
    130: ResultEnvelope_Result.desktopSessionOpen,
    140: ResultEnvelope_Result.activeSessionList,
    141: ResultEnvelope_Result.activeSessionSetViewOnly,
    142: ResultEnvelope_Result.activeSessionKick,
    150: ResultEnvelope_Result.assistCodeCreate,
    151: ResultEnvelope_Result.assistCodeCancel,
    152: ResultEnvelope_Result.assistConsentList,
    153: ResultEnvelope_Result.assistConsentDecide,
    0: ResultEnvelope_Result.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ResultEnvelope',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: ResultEnvelope.$_createMessage)
    ..oo(0, [
      10,
      11,
      20,
      21,
      22,
      23,
      24,
      25,
      26,
      40,
      41,
      42,
      43,
      44,
      45,
      60,
      61,
      62,
      63,
      64,
      65,
      66,
      80,
      81,
      82,
      83,
      100,
      101,
      102,
      103,
      110,
      112,
      113,
      114,
      115,
      130,
      140,
      141,
      142,
      150,
      151,
      152,
      153
    ])
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOM<$0.EndpointSessionStamp>(2, _omitFieldNames ? '' : 'originSession',
        subBuilder: $0.EndpointSessionStamp.$_createMessage)
    ..aOM<AcknowledgeResult>(10, _omitFieldNames ? '' : 'acknowledge',
        subBuilder: AcknowledgeResult.$_createMessage)
    ..aOM<$0.ApiError>(11, _omitFieldNames ? '' : 'error',
        subBuilder: $0.ApiError.$_createMessage)
    ..aOM<$1.TerminalDefaultsResult>(
        20, _omitFieldNames ? '' : 'terminalDefaults',
        subBuilder: $1.TerminalDefaultsResult.$_createMessage)
    ..aOM<$1.TerminalCreateResult>(21, _omitFieldNames ? '' : 'terminalCreate',
        subBuilder: $1.TerminalCreateResult.$_createMessage)
    ..aOM<$1.TerminalListResult>(22, _omitFieldNames ? '' : 'terminalList',
        subBuilder: $1.TerminalListResult.$_createMessage)
    ..aOM<$1.TerminalGetResult>(23, _omitFieldNames ? '' : 'terminalGet',
        subBuilder: $1.TerminalGetResult.$_createMessage)
    ..aOM<$1.TerminalAttachResult>(24, _omitFieldNames ? '' : 'terminalAttach',
        subBuilder: $1.TerminalAttachResult.$_createMessage)
    ..aOM<$1.TerminalResizeResult>(25, _omitFieldNames ? '' : 'terminalResize',
        subBuilder: $1.TerminalResizeResult.$_createMessage)
    ..aOM<$1.PathListDirectoriesResult>(
        26, _omitFieldNames ? '' : 'pathListDirectories',
        subBuilder: $1.PathListDirectoriesResult.$_createMessage)
    ..aOM<$2.HistoryWindowResult>(40, _omitFieldNames ? '' : 'historyWindow',
        subBuilder: $2.HistoryWindowResult.$_createMessage)
    ..aOM<$2.HistoryCopyResult>(41, _omitFieldNames ? '' : 'historyCopy',
        subBuilder: $2.HistoryCopyResult.$_createMessage)
    ..aOM<$2.HistoryBacklogStatusResult>(
        42, _omitFieldNames ? '' : 'historyBacklogStatus',
        subBuilder: $2.HistoryBacklogStatusResult.$_createMessage)
    ..aOM<$2.NativeScreenResult>(43, _omitFieldNames ? '' : 'liveScreen',
        subBuilder: $2.NativeScreenResult.$_createMessage)
    ..aOM<$2.HistorySearchResult>(44, _omitFieldNames ? '' : 'historySearch',
        subBuilder: $2.HistorySearchResult.$_createMessage)
    ..aOM<$3.EventSubscriptionResult>(
        45, _omitFieldNames ? '' : 'eventSubscription',
        subBuilder: $3.EventSubscriptionResult.$_createMessage)
    ..aOM<$4.FileListResult>(60, _omitFieldNames ? '' : 'fileList',
        subBuilder: $4.FileListResult.$_createMessage)
    ..aOM<$4.FileStatResult>(61, _omitFieldNames ? '' : 'fileStat',
        subBuilder: $4.FileStatResult.$_createMessage)
    ..aOM<$4.FilePreviewResult>(62, _omitFieldNames ? '' : 'filePreview',
        subBuilder: $4.FilePreviewResult.$_createMessage)
    ..aOM<$4.FileOperationResult>(63, _omitFieldNames ? '' : 'fileOperation',
        subBuilder: $4.FileOperationResult.$_createMessage)
    ..aOM<$4.FileBatchResult>(64, _omitFieldNames ? '' : 'fileBatch',
        subBuilder: $4.FileBatchResult.$_createMessage)
    ..aOM<$4.FileTransferOpenResult>(
        65, _omitFieldNames ? '' : 'fileTransferOpen',
        subBuilder: $4.FileTransferOpenResult.$_createMessage)
    ..aOM<$4.FileTransferCancelResult>(
        66, _omitFieldNames ? '' : 'fileTransferCancel',
        subBuilder: $4.FileTransferCancelResult.$_createMessage)
    ..aOM<$5.StorageGetResult>(80, _omitFieldNames ? '' : 'storageGet',
        subBuilder: $5.StorageGetResult.$_createMessage)
    ..aOM<$5.StoragePutResult>(81, _omitFieldNames ? '' : 'storagePut',
        subBuilder: $5.StoragePutResult.$_createMessage)
    ..aOM<$5.StorageDeleteResult>(82, _omitFieldNames ? '' : 'storageDelete',
        subBuilder: $5.StorageDeleteResult.$_createMessage)
    ..aOM<$5.StorageListResult>(83, _omitFieldNames ? '' : 'storageList',
        subBuilder: $5.StorageListResult.$_createMessage)
    ..aOM<$6.ClientAccessIdentityResult>(
        100, _omitFieldNames ? '' : 'clientAccessIdentity',
        subBuilder: $6.ClientAccessIdentityResult.$_createMessage)
    ..aOM<$6.ClientAccessListResult>(
        101, _omitFieldNames ? '' : 'clientAccessList',
        subBuilder: $6.ClientAccessListResult.$_createMessage)
    ..aOM<$6.ClientAccessTicketCreateResult>(
        102, _omitFieldNames ? '' : 'clientAccessTicketCreate',
        subBuilder: $6.ClientAccessTicketCreateResult.$_createMessage)
    ..aOM<$6.ClientAccessRevokeResult>(
        103, _omitFieldNames ? '' : 'clientAccessRevoke',
        subBuilder: $6.ClientAccessRevokeResult.$_createMessage)
    ..aOM<$6.RemoteStatusResult>(110, _omitFieldNames ? '' : 'remoteStatus',
        subBuilder: $6.RemoteStatusResult.$_createMessage)
    ..aOM<$6.RemoteLocalStatusResult>(
        112, _omitFieldNames ? '' : 'remoteLocalStatus',
        subBuilder: $6.RemoteLocalStatusResult.$_createMessage)
    ..aOM<$6.RemoteCloudEdgesResult>(
        113, _omitFieldNames ? '' : 'remoteCloudEdges',
        subBuilder: $6.RemoteCloudEdgesResult.$_createMessage)
    ..aOM<$6.RemoteCloudStatusResult>(
        114, _omitFieldNames ? '' : 'remoteCloudStatus',
        subBuilder: $6.RemoteCloudStatusResult.$_createMessage)
    ..aOM<BrowserProxyOpenResult>(
        115, _omitFieldNames ? '' : 'browserProxyOpen',
        subBuilder: BrowserProxyOpenResult.$_createMessage)
    ..aOM<DesktopSessionOpenResult>(
        130, _omitFieldNames ? '' : 'desktopSessionOpen',
        subBuilder: DesktopSessionOpenResult.$_createMessage)
    ..aOM<$6.ActiveSessionListResult>(
        140, _omitFieldNames ? '' : 'activeSessionList',
        subBuilder: $6.ActiveSessionListResult.$_createMessage)
    ..aOM<$6.ActiveSessionSetViewOnlyResult>(
        141, _omitFieldNames ? '' : 'activeSessionSetViewOnly',
        subBuilder: $6.ActiveSessionSetViewOnlyResult.$_createMessage)
    ..aOM<$6.ActiveSessionKickResult>(
        142, _omitFieldNames ? '' : 'activeSessionKick',
        subBuilder: $6.ActiveSessionKickResult.$_createMessage)
    ..aOM<$6.AssistCodeCreateResult>(
        150, _omitFieldNames ? '' : 'assistCodeCreate',
        subBuilder: $6.AssistCodeCreateResult.$_createMessage)
    ..aOM<$6.AssistCodeCancelResult>(
        151, _omitFieldNames ? '' : 'assistCodeCancel',
        subBuilder: $6.AssistCodeCancelResult.$_createMessage)
    ..aOM<$6.AssistConsentListResult>(
        152, _omitFieldNames ? '' : 'assistConsentList',
        subBuilder: $6.AssistConsentListResult.$_createMessage)
    ..aOM<$6.AssistConsentDecideResult>(
        153, _omitFieldNames ? '' : 'assistConsentDecide',
        subBuilder: $6.AssistConsentDecideResult.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResultEnvelope clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResultEnvelope copyWith(void Function(ResultEnvelope) updates) =>
      super.copyWith((message) => updates(message as ResultEnvelope))
          as ResultEnvelope;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ResultEnvelope() / ResultEnvelope.new instead')
  static ResultEnvelope create() => ResultEnvelope._();
  static $pb.GeneratedMessage $_createMessage() => ResultEnvelope._();
  @$core.override
  ResultEnvelope createEmptyInstance() => ResultEnvelope._();
  @$core.pragma('dart2js:noInline')
  static ResultEnvelope getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ResultEnvelope>(
          ResultEnvelope.$_createMessage);
  static ResultEnvelope? _defaultInstance;

  @$pb.TagNumber(10)
  @$pb.TagNumber(11)
  @$pb.TagNumber(20)
  @$pb.TagNumber(21)
  @$pb.TagNumber(22)
  @$pb.TagNumber(23)
  @$pb.TagNumber(24)
  @$pb.TagNumber(25)
  @$pb.TagNumber(26)
  @$pb.TagNumber(40)
  @$pb.TagNumber(41)
  @$pb.TagNumber(42)
  @$pb.TagNumber(43)
  @$pb.TagNumber(44)
  @$pb.TagNumber(45)
  @$pb.TagNumber(60)
  @$pb.TagNumber(61)
  @$pb.TagNumber(62)
  @$pb.TagNumber(63)
  @$pb.TagNumber(64)
  @$pb.TagNumber(65)
  @$pb.TagNumber(66)
  @$pb.TagNumber(80)
  @$pb.TagNumber(81)
  @$pb.TagNumber(82)
  @$pb.TagNumber(83)
  @$pb.TagNumber(100)
  @$pb.TagNumber(101)
  @$pb.TagNumber(102)
  @$pb.TagNumber(103)
  @$pb.TagNumber(110)
  @$pb.TagNumber(112)
  @$pb.TagNumber(113)
  @$pb.TagNumber(114)
  @$pb.TagNumber(115)
  @$pb.TagNumber(130)
  @$pb.TagNumber(140)
  @$pb.TagNumber(141)
  @$pb.TagNumber(142)
  @$pb.TagNumber(150)
  @$pb.TagNumber(151)
  @$pb.TagNumber(152)
  @$pb.TagNumber(153)
  ResultEnvelope_Result whichResult() =>
      _ResultEnvelope_ResultByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(10)
  @$pb.TagNumber(11)
  @$pb.TagNumber(20)
  @$pb.TagNumber(21)
  @$pb.TagNumber(22)
  @$pb.TagNumber(23)
  @$pb.TagNumber(24)
  @$pb.TagNumber(25)
  @$pb.TagNumber(26)
  @$pb.TagNumber(40)
  @$pb.TagNumber(41)
  @$pb.TagNumber(42)
  @$pb.TagNumber(43)
  @$pb.TagNumber(44)
  @$pb.TagNumber(45)
  @$pb.TagNumber(60)
  @$pb.TagNumber(61)
  @$pb.TagNumber(62)
  @$pb.TagNumber(63)
  @$pb.TagNumber(64)
  @$pb.TagNumber(65)
  @$pb.TagNumber(66)
  @$pb.TagNumber(80)
  @$pb.TagNumber(81)
  @$pb.TagNumber(82)
  @$pb.TagNumber(83)
  @$pb.TagNumber(100)
  @$pb.TagNumber(101)
  @$pb.TagNumber(102)
  @$pb.TagNumber(103)
  @$pb.TagNumber(110)
  @$pb.TagNumber(112)
  @$pb.TagNumber(113)
  @$pb.TagNumber(114)
  @$pb.TagNumber(115)
  @$pb.TagNumber(130)
  @$pb.TagNumber(140)
  @$pb.TagNumber(141)
  @$pb.TagNumber(142)
  @$pb.TagNumber(150)
  @$pb.TagNumber(151)
  @$pb.TagNumber(152)
  @$pb.TagNumber(153)
  void clearResult() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $0.EndpointSessionStamp get originSession => $_getN(1);
  @$pb.TagNumber(2)
  set originSession($0.EndpointSessionStamp value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasOriginSession() => $_has(1);
  @$pb.TagNumber(2)
  void clearOriginSession() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.EndpointSessionStamp ensureOriginSession() => $_ensure(1);

  @$pb.TagNumber(10)
  AcknowledgeResult get acknowledge => $_getN(2);
  @$pb.TagNumber(10)
  set acknowledge(AcknowledgeResult value) => $_setField(10, value);
  @$pb.TagNumber(10)
  $core.bool hasAcknowledge() => $_has(2);
  @$pb.TagNumber(10)
  void clearAcknowledge() => $_clearField(10);
  @$pb.TagNumber(10)
  AcknowledgeResult ensureAcknowledge() => $_ensure(2);

  @$pb.TagNumber(11)
  $0.ApiError get error => $_getN(3);
  @$pb.TagNumber(11)
  set error($0.ApiError value) => $_setField(11, value);
  @$pb.TagNumber(11)
  $core.bool hasError() => $_has(3);
  @$pb.TagNumber(11)
  void clearError() => $_clearField(11);
  @$pb.TagNumber(11)
  $0.ApiError ensureError() => $_ensure(3);

  @$pb.TagNumber(20)
  $1.TerminalDefaultsResult get terminalDefaults => $_getN(4);
  @$pb.TagNumber(20)
  set terminalDefaults($1.TerminalDefaultsResult value) =>
      $_setField(20, value);
  @$pb.TagNumber(20)
  $core.bool hasTerminalDefaults() => $_has(4);
  @$pb.TagNumber(20)
  void clearTerminalDefaults() => $_clearField(20);
  @$pb.TagNumber(20)
  $1.TerminalDefaultsResult ensureTerminalDefaults() => $_ensure(4);

  @$pb.TagNumber(21)
  $1.TerminalCreateResult get terminalCreate => $_getN(5);
  @$pb.TagNumber(21)
  set terminalCreate($1.TerminalCreateResult value) => $_setField(21, value);
  @$pb.TagNumber(21)
  $core.bool hasTerminalCreate() => $_has(5);
  @$pb.TagNumber(21)
  void clearTerminalCreate() => $_clearField(21);
  @$pb.TagNumber(21)
  $1.TerminalCreateResult ensureTerminalCreate() => $_ensure(5);

  @$pb.TagNumber(22)
  $1.TerminalListResult get terminalList => $_getN(6);
  @$pb.TagNumber(22)
  set terminalList($1.TerminalListResult value) => $_setField(22, value);
  @$pb.TagNumber(22)
  $core.bool hasTerminalList() => $_has(6);
  @$pb.TagNumber(22)
  void clearTerminalList() => $_clearField(22);
  @$pb.TagNumber(22)
  $1.TerminalListResult ensureTerminalList() => $_ensure(6);

  @$pb.TagNumber(23)
  $1.TerminalGetResult get terminalGet => $_getN(7);
  @$pb.TagNumber(23)
  set terminalGet($1.TerminalGetResult value) => $_setField(23, value);
  @$pb.TagNumber(23)
  $core.bool hasTerminalGet() => $_has(7);
  @$pb.TagNumber(23)
  void clearTerminalGet() => $_clearField(23);
  @$pb.TagNumber(23)
  $1.TerminalGetResult ensureTerminalGet() => $_ensure(7);

  @$pb.TagNumber(24)
  $1.TerminalAttachResult get terminalAttach => $_getN(8);
  @$pb.TagNumber(24)
  set terminalAttach($1.TerminalAttachResult value) => $_setField(24, value);
  @$pb.TagNumber(24)
  $core.bool hasTerminalAttach() => $_has(8);
  @$pb.TagNumber(24)
  void clearTerminalAttach() => $_clearField(24);
  @$pb.TagNumber(24)
  $1.TerminalAttachResult ensureTerminalAttach() => $_ensure(8);

  @$pb.TagNumber(25)
  $1.TerminalResizeResult get terminalResize => $_getN(9);
  @$pb.TagNumber(25)
  set terminalResize($1.TerminalResizeResult value) => $_setField(25, value);
  @$pb.TagNumber(25)
  $core.bool hasTerminalResize() => $_has(9);
  @$pb.TagNumber(25)
  void clearTerminalResize() => $_clearField(25);
  @$pb.TagNumber(25)
  $1.TerminalResizeResult ensureTerminalResize() => $_ensure(9);

  @$pb.TagNumber(26)
  $1.PathListDirectoriesResult get pathListDirectories => $_getN(10);
  @$pb.TagNumber(26)
  set pathListDirectories($1.PathListDirectoriesResult value) =>
      $_setField(26, value);
  @$pb.TagNumber(26)
  $core.bool hasPathListDirectories() => $_has(10);
  @$pb.TagNumber(26)
  void clearPathListDirectories() => $_clearField(26);
  @$pb.TagNumber(26)
  $1.PathListDirectoriesResult ensurePathListDirectories() => $_ensure(10);

  @$pb.TagNumber(40)
  $2.HistoryWindowResult get historyWindow => $_getN(11);
  @$pb.TagNumber(40)
  set historyWindow($2.HistoryWindowResult value) => $_setField(40, value);
  @$pb.TagNumber(40)
  $core.bool hasHistoryWindow() => $_has(11);
  @$pb.TagNumber(40)
  void clearHistoryWindow() => $_clearField(40);
  @$pb.TagNumber(40)
  $2.HistoryWindowResult ensureHistoryWindow() => $_ensure(11);

  @$pb.TagNumber(41)
  $2.HistoryCopyResult get historyCopy => $_getN(12);
  @$pb.TagNumber(41)
  set historyCopy($2.HistoryCopyResult value) => $_setField(41, value);
  @$pb.TagNumber(41)
  $core.bool hasHistoryCopy() => $_has(12);
  @$pb.TagNumber(41)
  void clearHistoryCopy() => $_clearField(41);
  @$pb.TagNumber(41)
  $2.HistoryCopyResult ensureHistoryCopy() => $_ensure(12);

  @$pb.TagNumber(42)
  $2.HistoryBacklogStatusResult get historyBacklogStatus => $_getN(13);
  @$pb.TagNumber(42)
  set historyBacklogStatus($2.HistoryBacklogStatusResult value) =>
      $_setField(42, value);
  @$pb.TagNumber(42)
  $core.bool hasHistoryBacklogStatus() => $_has(13);
  @$pb.TagNumber(42)
  void clearHistoryBacklogStatus() => $_clearField(42);
  @$pb.TagNumber(42)
  $2.HistoryBacklogStatusResult ensureHistoryBacklogStatus() => $_ensure(13);

  @$pb.TagNumber(43)
  $2.NativeScreenResult get liveScreen => $_getN(14);
  @$pb.TagNumber(43)
  set liveScreen($2.NativeScreenResult value) => $_setField(43, value);
  @$pb.TagNumber(43)
  $core.bool hasLiveScreen() => $_has(14);
  @$pb.TagNumber(43)
  void clearLiveScreen() => $_clearField(43);
  @$pb.TagNumber(43)
  $2.NativeScreenResult ensureLiveScreen() => $_ensure(14);

  @$pb.TagNumber(44)
  $2.HistorySearchResult get historySearch => $_getN(15);
  @$pb.TagNumber(44)
  set historySearch($2.HistorySearchResult value) => $_setField(44, value);
  @$pb.TagNumber(44)
  $core.bool hasHistorySearch() => $_has(15);
  @$pb.TagNumber(44)
  void clearHistorySearch() => $_clearField(44);
  @$pb.TagNumber(44)
  $2.HistorySearchResult ensureHistorySearch() => $_ensure(15);

  @$pb.TagNumber(45)
  $3.EventSubscriptionResult get eventSubscription => $_getN(16);
  @$pb.TagNumber(45)
  set eventSubscription($3.EventSubscriptionResult value) =>
      $_setField(45, value);
  @$pb.TagNumber(45)
  $core.bool hasEventSubscription() => $_has(16);
  @$pb.TagNumber(45)
  void clearEventSubscription() => $_clearField(45);
  @$pb.TagNumber(45)
  $3.EventSubscriptionResult ensureEventSubscription() => $_ensure(16);

  @$pb.TagNumber(60)
  $4.FileListResult get fileList => $_getN(17);
  @$pb.TagNumber(60)
  set fileList($4.FileListResult value) => $_setField(60, value);
  @$pb.TagNumber(60)
  $core.bool hasFileList() => $_has(17);
  @$pb.TagNumber(60)
  void clearFileList() => $_clearField(60);
  @$pb.TagNumber(60)
  $4.FileListResult ensureFileList() => $_ensure(17);

  @$pb.TagNumber(61)
  $4.FileStatResult get fileStat => $_getN(18);
  @$pb.TagNumber(61)
  set fileStat($4.FileStatResult value) => $_setField(61, value);
  @$pb.TagNumber(61)
  $core.bool hasFileStat() => $_has(18);
  @$pb.TagNumber(61)
  void clearFileStat() => $_clearField(61);
  @$pb.TagNumber(61)
  $4.FileStatResult ensureFileStat() => $_ensure(18);

  @$pb.TagNumber(62)
  $4.FilePreviewResult get filePreview => $_getN(19);
  @$pb.TagNumber(62)
  set filePreview($4.FilePreviewResult value) => $_setField(62, value);
  @$pb.TagNumber(62)
  $core.bool hasFilePreview() => $_has(19);
  @$pb.TagNumber(62)
  void clearFilePreview() => $_clearField(62);
  @$pb.TagNumber(62)
  $4.FilePreviewResult ensureFilePreview() => $_ensure(19);

  @$pb.TagNumber(63)
  $4.FileOperationResult get fileOperation => $_getN(20);
  @$pb.TagNumber(63)
  set fileOperation($4.FileOperationResult value) => $_setField(63, value);
  @$pb.TagNumber(63)
  $core.bool hasFileOperation() => $_has(20);
  @$pb.TagNumber(63)
  void clearFileOperation() => $_clearField(63);
  @$pb.TagNumber(63)
  $4.FileOperationResult ensureFileOperation() => $_ensure(20);

  @$pb.TagNumber(64)
  $4.FileBatchResult get fileBatch => $_getN(21);
  @$pb.TagNumber(64)
  set fileBatch($4.FileBatchResult value) => $_setField(64, value);
  @$pb.TagNumber(64)
  $core.bool hasFileBatch() => $_has(21);
  @$pb.TagNumber(64)
  void clearFileBatch() => $_clearField(64);
  @$pb.TagNumber(64)
  $4.FileBatchResult ensureFileBatch() => $_ensure(21);

  @$pb.TagNumber(65)
  $4.FileTransferOpenResult get fileTransferOpen => $_getN(22);
  @$pb.TagNumber(65)
  set fileTransferOpen($4.FileTransferOpenResult value) =>
      $_setField(65, value);
  @$pb.TagNumber(65)
  $core.bool hasFileTransferOpen() => $_has(22);
  @$pb.TagNumber(65)
  void clearFileTransferOpen() => $_clearField(65);
  @$pb.TagNumber(65)
  $4.FileTransferOpenResult ensureFileTransferOpen() => $_ensure(22);

  @$pb.TagNumber(66)
  $4.FileTransferCancelResult get fileTransferCancel => $_getN(23);
  @$pb.TagNumber(66)
  set fileTransferCancel($4.FileTransferCancelResult value) =>
      $_setField(66, value);
  @$pb.TagNumber(66)
  $core.bool hasFileTransferCancel() => $_has(23);
  @$pb.TagNumber(66)
  void clearFileTransferCancel() => $_clearField(66);
  @$pb.TagNumber(66)
  $4.FileTransferCancelResult ensureFileTransferCancel() => $_ensure(23);

  @$pb.TagNumber(80)
  $5.StorageGetResult get storageGet => $_getN(24);
  @$pb.TagNumber(80)
  set storageGet($5.StorageGetResult value) => $_setField(80, value);
  @$pb.TagNumber(80)
  $core.bool hasStorageGet() => $_has(24);
  @$pb.TagNumber(80)
  void clearStorageGet() => $_clearField(80);
  @$pb.TagNumber(80)
  $5.StorageGetResult ensureStorageGet() => $_ensure(24);

  @$pb.TagNumber(81)
  $5.StoragePutResult get storagePut => $_getN(25);
  @$pb.TagNumber(81)
  set storagePut($5.StoragePutResult value) => $_setField(81, value);
  @$pb.TagNumber(81)
  $core.bool hasStoragePut() => $_has(25);
  @$pb.TagNumber(81)
  void clearStoragePut() => $_clearField(81);
  @$pb.TagNumber(81)
  $5.StoragePutResult ensureStoragePut() => $_ensure(25);

  @$pb.TagNumber(82)
  $5.StorageDeleteResult get storageDelete => $_getN(26);
  @$pb.TagNumber(82)
  set storageDelete($5.StorageDeleteResult value) => $_setField(82, value);
  @$pb.TagNumber(82)
  $core.bool hasStorageDelete() => $_has(26);
  @$pb.TagNumber(82)
  void clearStorageDelete() => $_clearField(82);
  @$pb.TagNumber(82)
  $5.StorageDeleteResult ensureStorageDelete() => $_ensure(26);

  @$pb.TagNumber(83)
  $5.StorageListResult get storageList => $_getN(27);
  @$pb.TagNumber(83)
  set storageList($5.StorageListResult value) => $_setField(83, value);
  @$pb.TagNumber(83)
  $core.bool hasStorageList() => $_has(27);
  @$pb.TagNumber(83)
  void clearStorageList() => $_clearField(83);
  @$pb.TagNumber(83)
  $5.StorageListResult ensureStorageList() => $_ensure(27);

  @$pb.TagNumber(100)
  $6.ClientAccessIdentityResult get clientAccessIdentity => $_getN(28);
  @$pb.TagNumber(100)
  set clientAccessIdentity($6.ClientAccessIdentityResult value) =>
      $_setField(100, value);
  @$pb.TagNumber(100)
  $core.bool hasClientAccessIdentity() => $_has(28);
  @$pb.TagNumber(100)
  void clearClientAccessIdentity() => $_clearField(100);
  @$pb.TagNumber(100)
  $6.ClientAccessIdentityResult ensureClientAccessIdentity() => $_ensure(28);

  @$pb.TagNumber(101)
  $6.ClientAccessListResult get clientAccessList => $_getN(29);
  @$pb.TagNumber(101)
  set clientAccessList($6.ClientAccessListResult value) =>
      $_setField(101, value);
  @$pb.TagNumber(101)
  $core.bool hasClientAccessList() => $_has(29);
  @$pb.TagNumber(101)
  void clearClientAccessList() => $_clearField(101);
  @$pb.TagNumber(101)
  $6.ClientAccessListResult ensureClientAccessList() => $_ensure(29);

  @$pb.TagNumber(102)
  $6.ClientAccessTicketCreateResult get clientAccessTicketCreate => $_getN(30);
  @$pb.TagNumber(102)
  set clientAccessTicketCreate($6.ClientAccessTicketCreateResult value) =>
      $_setField(102, value);
  @$pb.TagNumber(102)
  $core.bool hasClientAccessTicketCreate() => $_has(30);
  @$pb.TagNumber(102)
  void clearClientAccessTicketCreate() => $_clearField(102);
  @$pb.TagNumber(102)
  $6.ClientAccessTicketCreateResult ensureClientAccessTicketCreate() =>
      $_ensure(30);

  @$pb.TagNumber(103)
  $6.ClientAccessRevokeResult get clientAccessRevoke => $_getN(31);
  @$pb.TagNumber(103)
  set clientAccessRevoke($6.ClientAccessRevokeResult value) =>
      $_setField(103, value);
  @$pb.TagNumber(103)
  $core.bool hasClientAccessRevoke() => $_has(31);
  @$pb.TagNumber(103)
  void clearClientAccessRevoke() => $_clearField(103);
  @$pb.TagNumber(103)
  $6.ClientAccessRevokeResult ensureClientAccessRevoke() => $_ensure(31);

  @$pb.TagNumber(110)
  $6.RemoteStatusResult get remoteStatus => $_getN(32);
  @$pb.TagNumber(110)
  set remoteStatus($6.RemoteStatusResult value) => $_setField(110, value);
  @$pb.TagNumber(110)
  $core.bool hasRemoteStatus() => $_has(32);
  @$pb.TagNumber(110)
  void clearRemoteStatus() => $_clearField(110);
  @$pb.TagNumber(110)
  $6.RemoteStatusResult ensureRemoteStatus() => $_ensure(32);

  @$pb.TagNumber(112)
  $6.RemoteLocalStatusResult get remoteLocalStatus => $_getN(33);
  @$pb.TagNumber(112)
  set remoteLocalStatus($6.RemoteLocalStatusResult value) =>
      $_setField(112, value);
  @$pb.TagNumber(112)
  $core.bool hasRemoteLocalStatus() => $_has(33);
  @$pb.TagNumber(112)
  void clearRemoteLocalStatus() => $_clearField(112);
  @$pb.TagNumber(112)
  $6.RemoteLocalStatusResult ensureRemoteLocalStatus() => $_ensure(33);

  @$pb.TagNumber(113)
  $6.RemoteCloudEdgesResult get remoteCloudEdges => $_getN(34);
  @$pb.TagNumber(113)
  set remoteCloudEdges($6.RemoteCloudEdgesResult value) =>
      $_setField(113, value);
  @$pb.TagNumber(113)
  $core.bool hasRemoteCloudEdges() => $_has(34);
  @$pb.TagNumber(113)
  void clearRemoteCloudEdges() => $_clearField(113);
  @$pb.TagNumber(113)
  $6.RemoteCloudEdgesResult ensureRemoteCloudEdges() => $_ensure(34);

  @$pb.TagNumber(114)
  $6.RemoteCloudStatusResult get remoteCloudStatus => $_getN(35);
  @$pb.TagNumber(114)
  set remoteCloudStatus($6.RemoteCloudStatusResult value) =>
      $_setField(114, value);
  @$pb.TagNumber(114)
  $core.bool hasRemoteCloudStatus() => $_has(35);
  @$pb.TagNumber(114)
  void clearRemoteCloudStatus() => $_clearField(114);
  @$pb.TagNumber(114)
  $6.RemoteCloudStatusResult ensureRemoteCloudStatus() => $_ensure(35);

  @$pb.TagNumber(115)
  BrowserProxyOpenResult get browserProxyOpen => $_getN(36);
  @$pb.TagNumber(115)
  set browserProxyOpen(BrowserProxyOpenResult value) => $_setField(115, value);
  @$pb.TagNumber(115)
  $core.bool hasBrowserProxyOpen() => $_has(36);
  @$pb.TagNumber(115)
  void clearBrowserProxyOpen() => $_clearField(115);
  @$pb.TagNumber(115)
  BrowserProxyOpenResult ensureBrowserProxyOpen() => $_ensure(36);

  @$pb.TagNumber(130)
  DesktopSessionOpenResult get desktopSessionOpen => $_getN(37);
  @$pb.TagNumber(130)
  set desktopSessionOpen(DesktopSessionOpenResult value) =>
      $_setField(130, value);
  @$pb.TagNumber(130)
  $core.bool hasDesktopSessionOpen() => $_has(37);
  @$pb.TagNumber(130)
  void clearDesktopSessionOpen() => $_clearField(130);
  @$pb.TagNumber(130)
  DesktopSessionOpenResult ensureDesktopSessionOpen() => $_ensure(37);

  @$pb.TagNumber(140)
  $6.ActiveSessionListResult get activeSessionList => $_getN(38);
  @$pb.TagNumber(140)
  set activeSessionList($6.ActiveSessionListResult value) =>
      $_setField(140, value);
  @$pb.TagNumber(140)
  $core.bool hasActiveSessionList() => $_has(38);
  @$pb.TagNumber(140)
  void clearActiveSessionList() => $_clearField(140);
  @$pb.TagNumber(140)
  $6.ActiveSessionListResult ensureActiveSessionList() => $_ensure(38);

  @$pb.TagNumber(141)
  $6.ActiveSessionSetViewOnlyResult get activeSessionSetViewOnly => $_getN(39);
  @$pb.TagNumber(141)
  set activeSessionSetViewOnly($6.ActiveSessionSetViewOnlyResult value) =>
      $_setField(141, value);
  @$pb.TagNumber(141)
  $core.bool hasActiveSessionSetViewOnly() => $_has(39);
  @$pb.TagNumber(141)
  void clearActiveSessionSetViewOnly() => $_clearField(141);
  @$pb.TagNumber(141)
  $6.ActiveSessionSetViewOnlyResult ensureActiveSessionSetViewOnly() =>
      $_ensure(39);

  @$pb.TagNumber(142)
  $6.ActiveSessionKickResult get activeSessionKick => $_getN(40);
  @$pb.TagNumber(142)
  set activeSessionKick($6.ActiveSessionKickResult value) =>
      $_setField(142, value);
  @$pb.TagNumber(142)
  $core.bool hasActiveSessionKick() => $_has(40);
  @$pb.TagNumber(142)
  void clearActiveSessionKick() => $_clearField(142);
  @$pb.TagNumber(142)
  $6.ActiveSessionKickResult ensureActiveSessionKick() => $_ensure(40);

  @$pb.TagNumber(150)
  $6.AssistCodeCreateResult get assistCodeCreate => $_getN(41);
  @$pb.TagNumber(150)
  set assistCodeCreate($6.AssistCodeCreateResult value) =>
      $_setField(150, value);
  @$pb.TagNumber(150)
  $core.bool hasAssistCodeCreate() => $_has(41);
  @$pb.TagNumber(150)
  void clearAssistCodeCreate() => $_clearField(150);
  @$pb.TagNumber(150)
  $6.AssistCodeCreateResult ensureAssistCodeCreate() => $_ensure(41);

  @$pb.TagNumber(151)
  $6.AssistCodeCancelResult get assistCodeCancel => $_getN(42);
  @$pb.TagNumber(151)
  set assistCodeCancel($6.AssistCodeCancelResult value) =>
      $_setField(151, value);
  @$pb.TagNumber(151)
  $core.bool hasAssistCodeCancel() => $_has(42);
  @$pb.TagNumber(151)
  void clearAssistCodeCancel() => $_clearField(151);
  @$pb.TagNumber(151)
  $6.AssistCodeCancelResult ensureAssistCodeCancel() => $_ensure(42);

  @$pb.TagNumber(152)
  $6.AssistConsentListResult get assistConsentList => $_getN(43);
  @$pb.TagNumber(152)
  set assistConsentList($6.AssistConsentListResult value) =>
      $_setField(152, value);
  @$pb.TagNumber(152)
  $core.bool hasAssistConsentList() => $_has(43);
  @$pb.TagNumber(152)
  void clearAssistConsentList() => $_clearField(152);
  @$pb.TagNumber(152)
  $6.AssistConsentListResult ensureAssistConsentList() => $_ensure(43);

  @$pb.TagNumber(153)
  $6.AssistConsentDecideResult get assistConsentDecide => $_getN(44);
  @$pb.TagNumber(153)
  set assistConsentDecide($6.AssistConsentDecideResult value) =>
      $_setField(153, value);
  @$pb.TagNumber(153)
  $core.bool hasAssistConsentDecide() => $_has(44);
  @$pb.TagNumber(153)
  void clearAssistConsentDecide() => $_clearField(153);
  @$pb.TagNumber(153)
  $6.AssistConsentDecideResult ensureAssistConsentDecide() => $_ensure(44);
}

class BrowserProxyOpenResult extends $pb.GeneratedMessage {
  factory BrowserProxyOpenResult({
    $0.ResourceHandle? resource,
    $core.int? receiveWindowBytes,
    $core.int? sendWindowBytes,
  }) {
    final result = BrowserProxyOpenResult._();
    if (resource != null) result.resource = resource;
    if (receiveWindowBytes != null)
      result.receiveWindowBytes = receiveWindowBytes;
    if (sendWindowBytes != null) result.sendWindowBytes = sendWindowBytes;
    return result;
  }

  BrowserProxyOpenResult._();

  factory BrowserProxyOpenResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BrowserProxyOpenResult()..mergeFromBuffer(data, registry);
  factory BrowserProxyOpenResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BrowserProxyOpenResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BrowserProxyOpenResult',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: BrowserProxyOpenResult.$_createMessage)
    ..aOM<$0.ResourceHandle>(1, _omitFieldNames ? '' : 'resource',
        subBuilder: $0.ResourceHandle.$_createMessage)
    ..aI(2, _omitFieldNames ? '' : 'receiveWindowBytes',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(3, _omitFieldNames ? '' : 'sendWindowBytes',
        fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BrowserProxyOpenResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BrowserProxyOpenResult copyWith(
          void Function(BrowserProxyOpenResult) updates) =>
      super.copyWith((message) => updates(message as BrowserProxyOpenResult))
          as BrowserProxyOpenResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use BrowserProxyOpenResult() / BrowserProxyOpenResult.new instead')
  static BrowserProxyOpenResult create() => BrowserProxyOpenResult._();
  static $pb.GeneratedMessage $_createMessage() => BrowserProxyOpenResult._();
  @$core.override
  BrowserProxyOpenResult createEmptyInstance() => BrowserProxyOpenResult._();
  @$core.pragma('dart2js:noInline')
  static BrowserProxyOpenResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BrowserProxyOpenResult>(
          BrowserProxyOpenResult.$_createMessage);
  static BrowserProxyOpenResult? _defaultInstance;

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

  /// Echoed only when the daemon supports per-resource receive acknowledgements.
  @$pb.TagNumber(2)
  $core.int get receiveWindowBytes => $_getIZ(1);
  @$pb.TagNumber(2)
  set receiveWindowBytes($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasReceiveWindowBytes() => $_has(1);
  @$pb.TagNumber(2)
  void clearReceiveWindowBytes() => $_clearField(2);

  /// Upload credit returned only after bytes are written to the target socket.
  @$pb.TagNumber(3)
  $core.int get sendWindowBytes => $_getIZ(2);
  @$pb.TagNumber(3)
  set sendWindowBytes($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasSendWindowBytes() => $_has(2);
  @$pb.TagNumber(3)
  void clearSendWindowBytes() => $_clearField(3);
}

class OperationCancelledEvent extends $pb.GeneratedMessage {
  factory OperationCancelledEvent({
    $0.OperationStamp? operation,
  }) {
    final result = OperationCancelledEvent._();
    if (operation != null) result.operation = operation;
    return result;
  }

  OperationCancelledEvent._();

  factory OperationCancelledEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      OperationCancelledEvent()..mergeFromBuffer(data, registry);
  factory OperationCancelledEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      OperationCancelledEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'OperationCancelledEvent',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: OperationCancelledEvent.$_createMessage)
    ..aOM<$0.OperationStamp>(1, _omitFieldNames ? '' : 'operation',
        subBuilder: $0.OperationStamp.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  OperationCancelledEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  OperationCancelledEvent copyWith(
          void Function(OperationCancelledEvent) updates) =>
      super.copyWith((message) => updates(message as OperationCancelledEvent))
          as OperationCancelledEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use OperationCancelledEvent() / OperationCancelledEvent.new instead')
  static OperationCancelledEvent create() => OperationCancelledEvent._();
  static $pb.GeneratedMessage $_createMessage() => OperationCancelledEvent._();
  @$core.override
  OperationCancelledEvent createEmptyInstance() => OperationCancelledEvent._();
  @$core.pragma('dart2js:noInline')
  static OperationCancelledEvent getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<OperationCancelledEvent>(
          OperationCancelledEvent.$_createMessage);
  static OperationCancelledEvent? _defaultInstance;

  @$pb.TagNumber(1)
  $0.OperationStamp get operation => $_getN(0);
  @$pb.TagNumber(1)
  set operation($0.OperationStamp value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasOperation() => $_has(0);
  @$pb.TagNumber(1)
  void clearOperation() => $_clearField(1);
  @$pb.TagNumber(1)
  $0.OperationStamp ensureOperation() => $_ensure(0);
}

class ResourceReleasedEvent extends $pb.GeneratedMessage {
  factory ResourceReleasedEvent({
    $0.ResourceHandle? resource,
  }) {
    final result = ResourceReleasedEvent._();
    if (resource != null) result.resource = resource;
    return result;
  }

  ResourceReleasedEvent._();

  factory ResourceReleasedEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResourceReleasedEvent()..mergeFromBuffer(data, registry);
  factory ResourceReleasedEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ResourceReleasedEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ResourceReleasedEvent',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: ResourceReleasedEvent.$_createMessage)
    ..aOM<$0.ResourceHandle>(1, _omitFieldNames ? '' : 'resource',
        subBuilder: $0.ResourceHandle.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResourceReleasedEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ResourceReleasedEvent copyWith(
          void Function(ResourceReleasedEvent) updates) =>
      super.copyWith((message) => updates(message as ResourceReleasedEvent))
          as ResourceReleasedEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ResourceReleasedEvent() / ResourceReleasedEvent.new instead')
  static ResourceReleasedEvent create() => ResourceReleasedEvent._();
  static $pb.GeneratedMessage $_createMessage() => ResourceReleasedEvent._();
  @$core.override
  ResourceReleasedEvent createEmptyInstance() => ResourceReleasedEvent._();
  @$core.pragma('dart2js:noInline')
  static ResourceReleasedEvent getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ResourceReleasedEvent>(
          ResourceReleasedEvent.$_createMessage);
  static ResourceReleasedEvent? _defaultInstance;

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
}

enum EventEnvelope_Event {
  operationCancelled,
  resourceReleased,
  terminalLifecycle,
  storageChanged,
  fileTransferCompleted,
  notSet
}

class EventEnvelope extends $pb.GeneratedMessage {
  factory EventEnvelope({
    $core.String? eventId,
    $fixnum.Int64? timestampUnixNano,
    $0.ApiVersion? apiVersion,
    $0.EndpointSessionStamp? originSession,
    $0.ResourceHandle? subscription,
    OperationCancelledEvent? operationCancelled,
    ResourceReleasedEvent? resourceReleased,
    $1.TerminalLifecycleEvent? terminalLifecycle,
    $5.StorageChangedEvent? storageChanged,
    $4.FileTransferCompletedEvent? fileTransferCompleted,
  }) {
    final result = EventEnvelope._();
    if (eventId != null) result.eventId = eventId;
    if (timestampUnixNano != null) result.timestampUnixNano = timestampUnixNano;
    if (apiVersion != null) result.apiVersion = apiVersion;
    if (originSession != null) result.originSession = originSession;
    if (subscription != null) result.subscription = subscription;
    if (operationCancelled != null)
      result.operationCancelled = operationCancelled;
    if (resourceReleased != null) result.resourceReleased = resourceReleased;
    if (terminalLifecycle != null) result.terminalLifecycle = terminalLifecycle;
    if (storageChanged != null) result.storageChanged = storageChanged;
    if (fileTransferCompleted != null)
      result.fileTransferCompleted = fileTransferCompleted;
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
    10: EventEnvelope_Event.operationCancelled,
    11: EventEnvelope_Event.resourceReleased,
    20: EventEnvelope_Event.terminalLifecycle,
    30: EventEnvelope_Event.storageChanged,
    40: EventEnvelope_Event.fileTransferCompleted,
    0: EventEnvelope_Event.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EventEnvelope',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: EventEnvelope.$_createMessage)
    ..oo(0, [10, 11, 20, 30, 40])
    ..aOS(1, _omitFieldNames ? '' : 'eventId')
    ..aInt64(2, _omitFieldNames ? '' : 'timestampUnixNano')
    ..aOM<$0.ApiVersion>(3, _omitFieldNames ? '' : 'apiVersion',
        subBuilder: $0.ApiVersion.$_createMessage)
    ..aOM<$0.EndpointSessionStamp>(4, _omitFieldNames ? '' : 'originSession',
        subBuilder: $0.EndpointSessionStamp.$_createMessage)
    ..aOM<$0.ResourceHandle>(5, _omitFieldNames ? '' : 'subscription',
        subBuilder: $0.ResourceHandle.$_createMessage)
    ..aOM<OperationCancelledEvent>(
        10, _omitFieldNames ? '' : 'operationCancelled',
        subBuilder: OperationCancelledEvent.$_createMessage)
    ..aOM<ResourceReleasedEvent>(11, _omitFieldNames ? '' : 'resourceReleased',
        subBuilder: ResourceReleasedEvent.$_createMessage)
    ..aOM<$1.TerminalLifecycleEvent>(
        20, _omitFieldNames ? '' : 'terminalLifecycle',
        subBuilder: $1.TerminalLifecycleEvent.$_createMessage)
    ..aOM<$5.StorageChangedEvent>(30, _omitFieldNames ? '' : 'storageChanged',
        subBuilder: $5.StorageChangedEvent.$_createMessage)
    ..aOM<$4.FileTransferCompletedEvent>(
        40, _omitFieldNames ? '' : 'fileTransferCompleted',
        subBuilder: $4.FileTransferCompletedEvent.$_createMessage)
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
  @$pb.TagNumber(20)
  @$pb.TagNumber(30)
  @$pb.TagNumber(40)
  EventEnvelope_Event whichEvent() =>
      _EventEnvelope_EventByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(10)
  @$pb.TagNumber(11)
  @$pb.TagNumber(20)
  @$pb.TagNumber(30)
  @$pb.TagNumber(40)
  void clearEvent() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  $core.String get eventId => $_getSZ(0);
  @$pb.TagNumber(1)
  set eventId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasEventId() => $_has(0);
  @$pb.TagNumber(1)
  void clearEventId() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get timestampUnixNano => $_getI64(1);
  @$pb.TagNumber(2)
  set timestampUnixNano($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasTimestampUnixNano() => $_has(1);
  @$pb.TagNumber(2)
  void clearTimestampUnixNano() => $_clearField(2);

  @$pb.TagNumber(3)
  $0.ApiVersion get apiVersion => $_getN(2);
  @$pb.TagNumber(3)
  set apiVersion($0.ApiVersion value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasApiVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearApiVersion() => $_clearField(3);
  @$pb.TagNumber(3)
  $0.ApiVersion ensureApiVersion() => $_ensure(2);

  @$pb.TagNumber(4)
  $0.EndpointSessionStamp get originSession => $_getN(3);
  @$pb.TagNumber(4)
  set originSession($0.EndpointSessionStamp value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasOriginSession() => $_has(3);
  @$pb.TagNumber(4)
  void clearOriginSession() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.EndpointSessionStamp ensureOriginSession() => $_ensure(3);

  @$pb.TagNumber(5)
  $0.ResourceHandle get subscription => $_getN(4);
  @$pb.TagNumber(5)
  set subscription($0.ResourceHandle value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasSubscription() => $_has(4);
  @$pb.TagNumber(5)
  void clearSubscription() => $_clearField(5);
  @$pb.TagNumber(5)
  $0.ResourceHandle ensureSubscription() => $_ensure(4);

  @$pb.TagNumber(10)
  OperationCancelledEvent get operationCancelled => $_getN(5);
  @$pb.TagNumber(10)
  set operationCancelled(OperationCancelledEvent value) =>
      $_setField(10, value);
  @$pb.TagNumber(10)
  $core.bool hasOperationCancelled() => $_has(5);
  @$pb.TagNumber(10)
  void clearOperationCancelled() => $_clearField(10);
  @$pb.TagNumber(10)
  OperationCancelledEvent ensureOperationCancelled() => $_ensure(5);

  @$pb.TagNumber(11)
  ResourceReleasedEvent get resourceReleased => $_getN(6);
  @$pb.TagNumber(11)
  set resourceReleased(ResourceReleasedEvent value) => $_setField(11, value);
  @$pb.TagNumber(11)
  $core.bool hasResourceReleased() => $_has(6);
  @$pb.TagNumber(11)
  void clearResourceReleased() => $_clearField(11);
  @$pb.TagNumber(11)
  ResourceReleasedEvent ensureResourceReleased() => $_ensure(6);

  @$pb.TagNumber(20)
  $1.TerminalLifecycleEvent get terminalLifecycle => $_getN(7);
  @$pb.TagNumber(20)
  set terminalLifecycle($1.TerminalLifecycleEvent value) =>
      $_setField(20, value);
  @$pb.TagNumber(20)
  $core.bool hasTerminalLifecycle() => $_has(7);
  @$pb.TagNumber(20)
  void clearTerminalLifecycle() => $_clearField(20);
  @$pb.TagNumber(20)
  $1.TerminalLifecycleEvent ensureTerminalLifecycle() => $_ensure(7);

  @$pb.TagNumber(30)
  $5.StorageChangedEvent get storageChanged => $_getN(8);
  @$pb.TagNumber(30)
  set storageChanged($5.StorageChangedEvent value) => $_setField(30, value);
  @$pb.TagNumber(30)
  $core.bool hasStorageChanged() => $_has(8);
  @$pb.TagNumber(30)
  void clearStorageChanged() => $_clearField(30);
  @$pb.TagNumber(30)
  $5.StorageChangedEvent ensureStorageChanged() => $_ensure(8);

  @$pb.TagNumber(40)
  $4.FileTransferCompletedEvent get fileTransferCompleted => $_getN(9);
  @$pb.TagNumber(40)
  set fileTransferCompleted($4.FileTransferCompletedEvent value) =>
      $_setField(40, value);
  @$pb.TagNumber(40)
  $core.bool hasFileTransferCompleted() => $_has(9);
  @$pb.TagNumber(40)
  void clearFileTransferCompleted() => $_clearField(40);
  @$pb.TagNumber(40)
  $4.FileTransferCompletedEvent ensureFileTransferCompleted() => $_ensure(9);
}

/// DesktopDisplayInfo describes one display the endpoint can capture. Bounds
/// are host points (global CoreGraphics coordinates); pixel_* is the capture
/// aspect ratio. Clients use id in a later DesktopSessionOpenCommand.
class DesktopDisplayInfo extends $pb.GeneratedMessage {
  factory DesktopDisplayInfo({
    $core.int? id,
    $core.String? name,
    $core.int? x,
    $core.int? y,
    $core.int? width,
    $core.int? height,
    $core.int? pixelWidth,
    $core.int? pixelHeight,
    $core.bool? primary,
    $core.double? scale,
  }) {
    final result = DesktopDisplayInfo._();
    if (id != null) result.id = id;
    if (name != null) result.name = name;
    if (x != null) result.x = x;
    if (y != null) result.y = y;
    if (width != null) result.width = width;
    if (height != null) result.height = height;
    if (pixelWidth != null) result.pixelWidth = pixelWidth;
    if (pixelHeight != null) result.pixelHeight = pixelHeight;
    if (primary != null) result.primary = primary;
    if (scale != null) result.scale = scale;
    return result;
  }

  DesktopDisplayInfo._();

  factory DesktopDisplayInfo.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DesktopDisplayInfo()..mergeFromBuffer(data, registry);
  factory DesktopDisplayInfo.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DesktopDisplayInfo()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DesktopDisplayInfo',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: DesktopDisplayInfo.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'id', fieldType: $pb.PbFieldType.OU3)
    ..aOS(2, _omitFieldNames ? '' : 'name')
    ..aI(3, _omitFieldNames ? '' : 'x')
    ..aI(4, _omitFieldNames ? '' : 'y')
    ..aI(5, _omitFieldNames ? '' : 'width', fieldType: $pb.PbFieldType.OU3)
    ..aI(6, _omitFieldNames ? '' : 'height', fieldType: $pb.PbFieldType.OU3)
    ..aI(7, _omitFieldNames ? '' : 'pixelWidth', fieldType: $pb.PbFieldType.OU3)
    ..aI(8, _omitFieldNames ? '' : 'pixelHeight',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(9, _omitFieldNames ? '' : 'primary')
    ..aD(10, _omitFieldNames ? '' : 'scale')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DesktopDisplayInfo clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DesktopDisplayInfo copyWith(void Function(DesktopDisplayInfo) updates) =>
      super.copyWith((message) => updates(message as DesktopDisplayInfo))
          as DesktopDisplayInfo;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use DesktopDisplayInfo() / DesktopDisplayInfo.new instead')
  static DesktopDisplayInfo create() => DesktopDisplayInfo._();
  static $pb.GeneratedMessage $_createMessage() => DesktopDisplayInfo._();
  @$core.override
  DesktopDisplayInfo createEmptyInstance() => DesktopDisplayInfo._();
  @$core.pragma('dart2js:noInline')
  static DesktopDisplayInfo getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DesktopDisplayInfo>(
          DesktopDisplayInfo.$_createMessage);
  static DesktopDisplayInfo? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get id => $_getIZ(0);
  @$pb.TagNumber(1)
  set id($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get name => $_getSZ(1);
  @$pb.TagNumber(2)
  set name($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasName() => $_has(1);
  @$pb.TagNumber(2)
  void clearName() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get x => $_getIZ(2);
  @$pb.TagNumber(3)
  set x($core.int value) => $_setSignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasX() => $_has(2);
  @$pb.TagNumber(3)
  void clearX() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get y => $_getIZ(3);
  @$pb.TagNumber(4)
  set y($core.int value) => $_setSignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasY() => $_has(3);
  @$pb.TagNumber(4)
  void clearY() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.int get width => $_getIZ(4);
  @$pb.TagNumber(5)
  set width($core.int value) => $_setUnsignedInt32(4, value);
  @$pb.TagNumber(5)
  $core.bool hasWidth() => $_has(4);
  @$pb.TagNumber(5)
  void clearWidth() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.int get height => $_getIZ(5);
  @$pb.TagNumber(6)
  set height($core.int value) => $_setUnsignedInt32(5, value);
  @$pb.TagNumber(6)
  $core.bool hasHeight() => $_has(5);
  @$pb.TagNumber(6)
  void clearHeight() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.int get pixelWidth => $_getIZ(6);
  @$pb.TagNumber(7)
  set pixelWidth($core.int value) => $_setUnsignedInt32(6, value);
  @$pb.TagNumber(7)
  $core.bool hasPixelWidth() => $_has(6);
  @$pb.TagNumber(7)
  void clearPixelWidth() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.int get pixelHeight => $_getIZ(7);
  @$pb.TagNumber(8)
  set pixelHeight($core.int value) => $_setUnsignedInt32(7, value);
  @$pb.TagNumber(8)
  $core.bool hasPixelHeight() => $_has(7);
  @$pb.TagNumber(8)
  void clearPixelHeight() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.bool get primary => $_getBF(8);
  @$pb.TagNumber(9)
  set primary($core.bool value) => $_setBool(8, value);
  @$pb.TagNumber(9)
  $core.bool hasPrimary() => $_has(8);
  @$pb.TagNumber(9)
  void clearPrimary() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.double get scale => $_getN(9);
  @$pb.TagNumber(10)
  set scale($core.double value) => $_setDouble(9, value);
  @$pb.TagNumber(10)
  $core.bool hasScale() => $_has(9);
  @$pb.TagNumber(10)
  void clearScale() => $_clearField(10);
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
