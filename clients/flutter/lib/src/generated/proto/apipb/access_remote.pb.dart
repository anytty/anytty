// This is a generated file - do not edit.
//
// Generated from apipb/access_remote.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;

import '../cloud/v1/enrollment.pb.dart' as $1;
import '../remoteauthpb/remote_auth.pb.dart' as $0;

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

class ClientAccessIdentityCommand extends $pb.GeneratedMessage {
  factory ClientAccessIdentityCommand({
    $core.List<$core.int>? challenge,
  }) {
    final result = ClientAccessIdentityCommand._();
    if (challenge != null) result.challenge = challenge;
    return result;
  }

  ClientAccessIdentityCommand._();

  factory ClientAccessIdentityCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClientAccessIdentityCommand()..mergeFromBuffer(data, registry);
  factory ClientAccessIdentityCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClientAccessIdentityCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ClientAccessIdentityCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: ClientAccessIdentityCommand.$_createMessage)
    ..a<$core.List<$core.int>>(
        2, _omitFieldNames ? '' : 'challenge', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClientAccessIdentityCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClientAccessIdentityCommand copyWith(
          void Function(ClientAccessIdentityCommand) updates) =>
      super.copyWith(
              (message) => updates(message as ClientAccessIdentityCommand))
          as ClientAccessIdentityCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ClientAccessIdentityCommand() / ClientAccessIdentityCommand.new instead')
  static ClientAccessIdentityCommand create() =>
      ClientAccessIdentityCommand._();
  static $pb.GeneratedMessage $_createMessage() =>
      ClientAccessIdentityCommand._();
  @$core.override
  ClientAccessIdentityCommand createEmptyInstance() =>
      ClientAccessIdentityCommand._();
  @$core.pragma('dart2js:noInline')
  static ClientAccessIdentityCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ClientAccessIdentityCommand>(
          ClientAccessIdentityCommand.$_createMessage);
  static ClientAccessIdentityCommand? _defaultInstance;

  @$pb.TagNumber(2)
  $core.List<$core.int> get challenge => $_getN(0);
  @$pb.TagNumber(2)
  set challenge($core.List<$core.int> value) => $_setBytes(0, value);
  @$pb.TagNumber(2)
  $core.bool hasChallenge() => $_has(0);
  @$pb.TagNumber(2)
  void clearChallenge() => $_clearField(2);
}

class ClientAccessListCommand extends $pb.GeneratedMessage {
  factory ClientAccessListCommand() => ClientAccessListCommand._();

  ClientAccessListCommand._();

  factory ClientAccessListCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClientAccessListCommand()..mergeFromBuffer(data, registry);
  factory ClientAccessListCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClientAccessListCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ClientAccessListCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: ClientAccessListCommand.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClientAccessListCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClientAccessListCommand copyWith(
          void Function(ClientAccessListCommand) updates) =>
      super.copyWith((message) => updates(message as ClientAccessListCommand))
          as ClientAccessListCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ClientAccessListCommand() / ClientAccessListCommand.new instead')
  static ClientAccessListCommand create() => ClientAccessListCommand._();
  static $pb.GeneratedMessage $_createMessage() => ClientAccessListCommand._();
  @$core.override
  ClientAccessListCommand createEmptyInstance() => ClientAccessListCommand._();
  @$core.pragma('dart2js:noInline')
  static ClientAccessListCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ClientAccessListCommand>(
          ClientAccessListCommand.$_createMessage);
  static ClientAccessListCommand? _defaultInstance;
}

class ClientAccessTicketCreateCommand extends $pb.GeneratedMessage {
  factory ClientAccessTicketCreateCommand({
    $0.ClientAccessTicketCreateRequest? request,
  }) {
    final result = ClientAccessTicketCreateCommand._();
    if (request != null) result.request = request;
    return result;
  }

  ClientAccessTicketCreateCommand._();

  factory ClientAccessTicketCreateCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClientAccessTicketCreateCommand()..mergeFromBuffer(data, registry);
  factory ClientAccessTicketCreateCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClientAccessTicketCreateCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ClientAccessTicketCreateCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: ClientAccessTicketCreateCommand.$_createMessage)
    ..aOM<$0.ClientAccessTicketCreateRequest>(
        2, _omitFieldNames ? '' : 'request',
        subBuilder: $0.ClientAccessTicketCreateRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClientAccessTicketCreateCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClientAccessTicketCreateCommand copyWith(
          void Function(ClientAccessTicketCreateCommand) updates) =>
      super.copyWith(
              (message) => updates(message as ClientAccessTicketCreateCommand))
          as ClientAccessTicketCreateCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ClientAccessTicketCreateCommand() / ClientAccessTicketCreateCommand.new instead')
  static ClientAccessTicketCreateCommand create() =>
      ClientAccessTicketCreateCommand._();
  static $pb.GeneratedMessage $_createMessage() =>
      ClientAccessTicketCreateCommand._();
  @$core.override
  ClientAccessTicketCreateCommand createEmptyInstance() =>
      ClientAccessTicketCreateCommand._();
  @$core.pragma('dart2js:noInline')
  static ClientAccessTicketCreateCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ClientAccessTicketCreateCommand>(
          ClientAccessTicketCreateCommand.$_createMessage);
  static ClientAccessTicketCreateCommand? _defaultInstance;

  @$pb.TagNumber(2)
  $0.ClientAccessTicketCreateRequest get request => $_getN(0);
  @$pb.TagNumber(2)
  set request($0.ClientAccessTicketCreateRequest value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasRequest() => $_has(0);
  @$pb.TagNumber(2)
  void clearRequest() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.ClientAccessTicketCreateRequest ensureRequest() => $_ensure(0);
}

class ClientAccessRevokeCommand extends $pb.GeneratedMessage {
  factory ClientAccessRevokeCommand({
    $0.ClientAccessRevokeRequest? request,
  }) {
    final result = ClientAccessRevokeCommand._();
    if (request != null) result.request = request;
    return result;
  }

  ClientAccessRevokeCommand._();

  factory ClientAccessRevokeCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClientAccessRevokeCommand()..mergeFromBuffer(data, registry);
  factory ClientAccessRevokeCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClientAccessRevokeCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ClientAccessRevokeCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: ClientAccessRevokeCommand.$_createMessage)
    ..aOM<$0.ClientAccessRevokeRequest>(2, _omitFieldNames ? '' : 'request',
        subBuilder: $0.ClientAccessRevokeRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClientAccessRevokeCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClientAccessRevokeCommand copyWith(
          void Function(ClientAccessRevokeCommand) updates) =>
      super.copyWith((message) => updates(message as ClientAccessRevokeCommand))
          as ClientAccessRevokeCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ClientAccessRevokeCommand() / ClientAccessRevokeCommand.new instead')
  static ClientAccessRevokeCommand create() => ClientAccessRevokeCommand._();
  static $pb.GeneratedMessage $_createMessage() =>
      ClientAccessRevokeCommand._();
  @$core.override
  ClientAccessRevokeCommand createEmptyInstance() =>
      ClientAccessRevokeCommand._();
  @$core.pragma('dart2js:noInline')
  static ClientAccessRevokeCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ClientAccessRevokeCommand>(
          ClientAccessRevokeCommand.$_createMessage);
  static ClientAccessRevokeCommand? _defaultInstance;

  @$pb.TagNumber(2)
  $0.ClientAccessRevokeRequest get request => $_getN(0);
  @$pb.TagNumber(2)
  set request($0.ClientAccessRevokeRequest value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasRequest() => $_has(0);
  @$pb.TagNumber(2)
  void clearRequest() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.ClientAccessRevokeRequest ensureRequest() => $_ensure(0);
}

class ClientAccessIdentityResult extends $pb.GeneratedMessage {
  factory ClientAccessIdentityResult({
    $0.ClientAccessIdentityResult? identity,
    $core.List<$core.int>? challenge,
    $core.List<$core.int>? proof,
  }) {
    final result = ClientAccessIdentityResult._();
    if (identity != null) result.identity = identity;
    if (challenge != null) result.challenge = challenge;
    if (proof != null) result.proof = proof;
    return result;
  }

  ClientAccessIdentityResult._();

  factory ClientAccessIdentityResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClientAccessIdentityResult()..mergeFromBuffer(data, registry);
  factory ClientAccessIdentityResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClientAccessIdentityResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ClientAccessIdentityResult',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: ClientAccessIdentityResult.$_createMessage)
    ..aOM<$0.ClientAccessIdentityResult>(1, _omitFieldNames ? '' : 'identity',
        subBuilder: $0.ClientAccessIdentityResult.$_createMessage)
    ..a<$core.List<$core.int>>(
        2, _omitFieldNames ? '' : 'challenge', $pb.PbFieldType.OY)
    ..a<$core.List<$core.int>>(
        3, _omitFieldNames ? '' : 'proof', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClientAccessIdentityResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClientAccessIdentityResult copyWith(
          void Function(ClientAccessIdentityResult) updates) =>
      super.copyWith(
              (message) => updates(message as ClientAccessIdentityResult))
          as ClientAccessIdentityResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ClientAccessIdentityResult() / ClientAccessIdentityResult.new instead')
  static ClientAccessIdentityResult create() => ClientAccessIdentityResult._();
  static $pb.GeneratedMessage $_createMessage() =>
      ClientAccessIdentityResult._();
  @$core.override
  ClientAccessIdentityResult createEmptyInstance() =>
      ClientAccessIdentityResult._();
  @$core.pragma('dart2js:noInline')
  static ClientAccessIdentityResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ClientAccessIdentityResult>(
          ClientAccessIdentityResult.$_createMessage);
  static ClientAccessIdentityResult? _defaultInstance;

  @$pb.TagNumber(1)
  $0.ClientAccessIdentityResult get identity => $_getN(0);
  @$pb.TagNumber(1)
  set identity($0.ClientAccessIdentityResult value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasIdentity() => $_has(0);
  @$pb.TagNumber(1)
  void clearIdentity() => $_clearField(1);
  @$pb.TagNumber(1)
  $0.ClientAccessIdentityResult ensureIdentity() => $_ensure(0);

  @$pb.TagNumber(2)
  $core.List<$core.int> get challenge => $_getN(1);
  @$pb.TagNumber(2)
  set challenge($core.List<$core.int> value) => $_setBytes(1, value);
  @$pb.TagNumber(2)
  $core.bool hasChallenge() => $_has(1);
  @$pb.TagNumber(2)
  void clearChallenge() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.List<$core.int> get proof => $_getN(2);
  @$pb.TagNumber(3)
  set proof($core.List<$core.int> value) => $_setBytes(2, value);
  @$pb.TagNumber(3)
  $core.bool hasProof() => $_has(2);
  @$pb.TagNumber(3)
  void clearProof() => $_clearField(3);
}

class ClientAccessListResult extends $pb.GeneratedMessage {
  factory ClientAccessListResult({
    $0.ClientAccessListResult? access,
  }) {
    final result = ClientAccessListResult._();
    if (access != null) result.access = access;
    return result;
  }

  ClientAccessListResult._();

  factory ClientAccessListResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClientAccessListResult()..mergeFromBuffer(data, registry);
  factory ClientAccessListResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClientAccessListResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ClientAccessListResult',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: ClientAccessListResult.$_createMessage)
    ..aOM<$0.ClientAccessListResult>(1, _omitFieldNames ? '' : 'access',
        subBuilder: $0.ClientAccessListResult.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClientAccessListResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClientAccessListResult copyWith(
          void Function(ClientAccessListResult) updates) =>
      super.copyWith((message) => updates(message as ClientAccessListResult))
          as ClientAccessListResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ClientAccessListResult() / ClientAccessListResult.new instead')
  static ClientAccessListResult create() => ClientAccessListResult._();
  static $pb.GeneratedMessage $_createMessage() => ClientAccessListResult._();
  @$core.override
  ClientAccessListResult createEmptyInstance() => ClientAccessListResult._();
  @$core.pragma('dart2js:noInline')
  static ClientAccessListResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ClientAccessListResult>(
          ClientAccessListResult.$_createMessage);
  static ClientAccessListResult? _defaultInstance;

  @$pb.TagNumber(1)
  $0.ClientAccessListResult get access => $_getN(0);
  @$pb.TagNumber(1)
  set access($0.ClientAccessListResult value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasAccess() => $_has(0);
  @$pb.TagNumber(1)
  void clearAccess() => $_clearField(1);
  @$pb.TagNumber(1)
  $0.ClientAccessListResult ensureAccess() => $_ensure(0);
}

class ClientAccessTicketCreateResult extends $pb.GeneratedMessage {
  factory ClientAccessTicketCreateResult({
    $0.ClientAccessTicketCreateResult? ticket,
  }) {
    final result = ClientAccessTicketCreateResult._();
    if (ticket != null) result.ticket = ticket;
    return result;
  }

  ClientAccessTicketCreateResult._();

  factory ClientAccessTicketCreateResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClientAccessTicketCreateResult()..mergeFromBuffer(data, registry);
  factory ClientAccessTicketCreateResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClientAccessTicketCreateResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ClientAccessTicketCreateResult',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: ClientAccessTicketCreateResult.$_createMessage)
    ..aOM<$0.ClientAccessTicketCreateResult>(1, _omitFieldNames ? '' : 'ticket',
        subBuilder: $0.ClientAccessTicketCreateResult.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClientAccessTicketCreateResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClientAccessTicketCreateResult copyWith(
          void Function(ClientAccessTicketCreateResult) updates) =>
      super.copyWith(
              (message) => updates(message as ClientAccessTicketCreateResult))
          as ClientAccessTicketCreateResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ClientAccessTicketCreateResult() / ClientAccessTicketCreateResult.new instead')
  static ClientAccessTicketCreateResult create() =>
      ClientAccessTicketCreateResult._();
  static $pb.GeneratedMessage $_createMessage() =>
      ClientAccessTicketCreateResult._();
  @$core.override
  ClientAccessTicketCreateResult createEmptyInstance() =>
      ClientAccessTicketCreateResult._();
  @$core.pragma('dart2js:noInline')
  static ClientAccessTicketCreateResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ClientAccessTicketCreateResult>(
          ClientAccessTicketCreateResult.$_createMessage);
  static ClientAccessTicketCreateResult? _defaultInstance;

  @$pb.TagNumber(1)
  $0.ClientAccessTicketCreateResult get ticket => $_getN(0);
  @$pb.TagNumber(1)
  set ticket($0.ClientAccessTicketCreateResult value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasTicket() => $_has(0);
  @$pb.TagNumber(1)
  void clearTicket() => $_clearField(1);
  @$pb.TagNumber(1)
  $0.ClientAccessTicketCreateResult ensureTicket() => $_ensure(0);
}

class ClientAccessRevokeResult extends $pb.GeneratedMessage {
  factory ClientAccessRevokeResult({
    $0.ClientAccessRecord? record,
  }) {
    final result = ClientAccessRevokeResult._();
    if (record != null) result.record = record;
    return result;
  }

  ClientAccessRevokeResult._();

  factory ClientAccessRevokeResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClientAccessRevokeResult()..mergeFromBuffer(data, registry);
  factory ClientAccessRevokeResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClientAccessRevokeResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ClientAccessRevokeResult',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: ClientAccessRevokeResult.$_createMessage)
    ..aOM<$0.ClientAccessRecord>(1, _omitFieldNames ? '' : 'record',
        subBuilder: $0.ClientAccessRecord.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClientAccessRevokeResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClientAccessRevokeResult copyWith(
          void Function(ClientAccessRevokeResult) updates) =>
      super.copyWith((message) => updates(message as ClientAccessRevokeResult))
          as ClientAccessRevokeResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ClientAccessRevokeResult() / ClientAccessRevokeResult.new instead')
  static ClientAccessRevokeResult create() => ClientAccessRevokeResult._();
  static $pb.GeneratedMessage $_createMessage() => ClientAccessRevokeResult._();
  @$core.override
  ClientAccessRevokeResult createEmptyInstance() =>
      ClientAccessRevokeResult._();
  @$core.pragma('dart2js:noInline')
  static ClientAccessRevokeResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ClientAccessRevokeResult>(
          ClientAccessRevokeResult.$_createMessage);
  static ClientAccessRevokeResult? _defaultInstance;

  @$pb.TagNumber(1)
  $0.ClientAccessRecord get record => $_getN(0);
  @$pb.TagNumber(1)
  set record($0.ClientAccessRecord value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasRecord() => $_has(0);
  @$pb.TagNumber(1)
  void clearRecord() => $_clearField(1);
  @$pb.TagNumber(1)
  $0.ClientAccessRecord ensureRecord() => $_ensure(0);
}

class RemoteStatusCommand extends $pb.GeneratedMessage {
  factory RemoteStatusCommand() => RemoteStatusCommand._();

  RemoteStatusCommand._();

  factory RemoteStatusCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteStatusCommand()..mergeFromBuffer(data, registry);
  factory RemoteStatusCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteStatusCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RemoteStatusCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: RemoteStatusCommand.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteStatusCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteStatusCommand copyWith(void Function(RemoteStatusCommand) updates) =>
      super.copyWith((message) => updates(message as RemoteStatusCommand))
          as RemoteStatusCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use RemoteStatusCommand() / RemoteStatusCommand.new instead')
  static RemoteStatusCommand create() => RemoteStatusCommand._();
  static $pb.GeneratedMessage $_createMessage() => RemoteStatusCommand._();
  @$core.override
  RemoteStatusCommand createEmptyInstance() => RemoteStatusCommand._();
  @$core.pragma('dart2js:noInline')
  static RemoteStatusCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RemoteStatusCommand>(
          RemoteStatusCommand.$_createMessage);
  static RemoteStatusCommand? _defaultInstance;
}

class RemoteLocalEnableCommand extends $pb.GeneratedMessage {
  factory RemoteLocalEnableCommand({
    $core.String? localWebAddress,
    $core.String? iceTcpAddress,
    $core.Iterable<$core.String>? hubUrls,
    $core.String? controlUrl,
    $core.String? accessToken,
    $core.String? region,
    $core.List<$core.int>? localWebPassword,
  }) {
    final result = RemoteLocalEnableCommand._();
    if (localWebAddress != null) result.localWebAddress = localWebAddress;
    if (iceTcpAddress != null) result.iceTcpAddress = iceTcpAddress;
    if (hubUrls != null) result.hubUrls.addAll(hubUrls);
    if (controlUrl != null) result.controlUrl = controlUrl;
    if (accessToken != null) result.accessToken = accessToken;
    if (region != null) result.region = region;
    if (localWebPassword != null) result.localWebPassword = localWebPassword;
    return result;
  }

  RemoteLocalEnableCommand._();

  factory RemoteLocalEnableCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteLocalEnableCommand()..mergeFromBuffer(data, registry);
  factory RemoteLocalEnableCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteLocalEnableCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RemoteLocalEnableCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: RemoteLocalEnableCommand.$_createMessage)
    ..aOS(2, _omitFieldNames ? '' : 'localWebAddress')
    ..aOS(3, _omitFieldNames ? '' : 'iceTcpAddress')
    ..pPS(4, _omitFieldNames ? '' : 'hubUrls')
    ..aOS(5, _omitFieldNames ? '' : 'controlUrl')
    ..aOS(6, _omitFieldNames ? '' : 'accessToken')
    ..aOS(7, _omitFieldNames ? '' : 'region')
    ..a<$core.List<$core.int>>(
        8, _omitFieldNames ? '' : 'localWebPassword', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteLocalEnableCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteLocalEnableCommand copyWith(
          void Function(RemoteLocalEnableCommand) updates) =>
      super.copyWith((message) => updates(message as RemoteLocalEnableCommand))
          as RemoteLocalEnableCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RemoteLocalEnableCommand() / RemoteLocalEnableCommand.new instead')
  static RemoteLocalEnableCommand create() => RemoteLocalEnableCommand._();
  static $pb.GeneratedMessage $_createMessage() => RemoteLocalEnableCommand._();
  @$core.override
  RemoteLocalEnableCommand createEmptyInstance() =>
      RemoteLocalEnableCommand._();
  @$core.pragma('dart2js:noInline')
  static RemoteLocalEnableCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RemoteLocalEnableCommand>(
          RemoteLocalEnableCommand.$_createMessage);
  static RemoteLocalEnableCommand? _defaultInstance;

  @$pb.TagNumber(2)
  $core.String get localWebAddress => $_getSZ(0);
  @$pb.TagNumber(2)
  set localWebAddress($core.String value) => $_setString(0, value);
  @$pb.TagNumber(2)
  $core.bool hasLocalWebAddress() => $_has(0);
  @$pb.TagNumber(2)
  void clearLocalWebAddress() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get iceTcpAddress => $_getSZ(1);
  @$pb.TagNumber(3)
  set iceTcpAddress($core.String value) => $_setString(1, value);
  @$pb.TagNumber(3)
  $core.bool hasIceTcpAddress() => $_has(1);
  @$pb.TagNumber(3)
  void clearIceTcpAddress() => $_clearField(3);

  @$pb.TagNumber(4)
  $pb.PbList<$core.String> get hubUrls => $_getList(2);

  @$pb.TagNumber(5)
  $core.String get controlUrl => $_getSZ(3);
  @$pb.TagNumber(5)
  set controlUrl($core.String value) => $_setString(3, value);
  @$pb.TagNumber(5)
  $core.bool hasControlUrl() => $_has(3);
  @$pb.TagNumber(5)
  void clearControlUrl() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get accessToken => $_getSZ(4);
  @$pb.TagNumber(6)
  set accessToken($core.String value) => $_setString(4, value);
  @$pb.TagNumber(6)
  $core.bool hasAccessToken() => $_has(4);
  @$pb.TagNumber(6)
  void clearAccessToken() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get region => $_getSZ(5);
  @$pb.TagNumber(7)
  set region($core.String value) => $_setString(5, value);
  @$pb.TagNumber(7)
  $core.bool hasRegion() => $_has(5);
  @$pb.TagNumber(7)
  void clearRegion() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.List<$core.int> get localWebPassword => $_getN(6);
  @$pb.TagNumber(8)
  set localWebPassword($core.List<$core.int> value) => $_setBytes(6, value);
  @$pb.TagNumber(8)
  $core.bool hasLocalWebPassword() => $_has(6);
  @$pb.TagNumber(8)
  void clearLocalWebPassword() => $_clearField(8);
}

class RemoteLocalStatusCommand extends $pb.GeneratedMessage {
  factory RemoteLocalStatusCommand() => RemoteLocalStatusCommand._();

  RemoteLocalStatusCommand._();

  factory RemoteLocalStatusCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteLocalStatusCommand()..mergeFromBuffer(data, registry);
  factory RemoteLocalStatusCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteLocalStatusCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RemoteLocalStatusCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: RemoteLocalStatusCommand.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteLocalStatusCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteLocalStatusCommand copyWith(
          void Function(RemoteLocalStatusCommand) updates) =>
      super.copyWith((message) => updates(message as RemoteLocalStatusCommand))
          as RemoteLocalStatusCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RemoteLocalStatusCommand() / RemoteLocalStatusCommand.new instead')
  static RemoteLocalStatusCommand create() => RemoteLocalStatusCommand._();
  static $pb.GeneratedMessage $_createMessage() => RemoteLocalStatusCommand._();
  @$core.override
  RemoteLocalStatusCommand createEmptyInstance() =>
      RemoteLocalStatusCommand._();
  @$core.pragma('dart2js:noInline')
  static RemoteLocalStatusCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RemoteLocalStatusCommand>(
          RemoteLocalStatusCommand.$_createMessage);
  static RemoteLocalStatusCommand? _defaultInstance;
}

class RemoteLocalDisableCommand extends $pb.GeneratedMessage {
  factory RemoteLocalDisableCommand() => RemoteLocalDisableCommand._();

  RemoteLocalDisableCommand._();

  factory RemoteLocalDisableCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteLocalDisableCommand()..mergeFromBuffer(data, registry);
  factory RemoteLocalDisableCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteLocalDisableCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RemoteLocalDisableCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: RemoteLocalDisableCommand.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteLocalDisableCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteLocalDisableCommand copyWith(
          void Function(RemoteLocalDisableCommand) updates) =>
      super.copyWith((message) => updates(message as RemoteLocalDisableCommand))
          as RemoteLocalDisableCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RemoteLocalDisableCommand() / RemoteLocalDisableCommand.new instead')
  static RemoteLocalDisableCommand create() => RemoteLocalDisableCommand._();
  static $pb.GeneratedMessage $_createMessage() =>
      RemoteLocalDisableCommand._();
  @$core.override
  RemoteLocalDisableCommand createEmptyInstance() =>
      RemoteLocalDisableCommand._();
  @$core.pragma('dart2js:noInline')
  static RemoteLocalDisableCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RemoteLocalDisableCommand>(
          RemoteLocalDisableCommand.$_createMessage);
  static RemoteLocalDisableCommand? _defaultInstance;
}

class RemoteCloudStatusCommand extends $pb.GeneratedMessage {
  factory RemoteCloudStatusCommand() => RemoteCloudStatusCommand._();

  RemoteCloudStatusCommand._();

  factory RemoteCloudStatusCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteCloudStatusCommand()..mergeFromBuffer(data, registry);
  factory RemoteCloudStatusCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteCloudStatusCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RemoteCloudStatusCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: RemoteCloudStatusCommand.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteCloudStatusCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteCloudStatusCommand copyWith(
          void Function(RemoteCloudStatusCommand) updates) =>
      super.copyWith((message) => updates(message as RemoteCloudStatusCommand))
          as RemoteCloudStatusCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RemoteCloudStatusCommand() / RemoteCloudStatusCommand.new instead')
  static RemoteCloudStatusCommand create() => RemoteCloudStatusCommand._();
  static $pb.GeneratedMessage $_createMessage() => RemoteCloudStatusCommand._();
  @$core.override
  RemoteCloudStatusCommand createEmptyInstance() =>
      RemoteCloudStatusCommand._();
  @$core.pragma('dart2js:noInline')
  static RemoteCloudStatusCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RemoteCloudStatusCommand>(
          RemoteCloudStatusCommand.$_createMessage);
  static RemoteCloudStatusCommand? _defaultInstance;
}

class RemoteCloudEnableCommand extends $pb.GeneratedMessage {
  factory RemoteCloudEnableCommand() => RemoteCloudEnableCommand._();

  RemoteCloudEnableCommand._();

  factory RemoteCloudEnableCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteCloudEnableCommand()..mergeFromBuffer(data, registry);
  factory RemoteCloudEnableCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteCloudEnableCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RemoteCloudEnableCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: RemoteCloudEnableCommand.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteCloudEnableCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteCloudEnableCommand copyWith(
          void Function(RemoteCloudEnableCommand) updates) =>
      super.copyWith((message) => updates(message as RemoteCloudEnableCommand))
          as RemoteCloudEnableCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RemoteCloudEnableCommand() / RemoteCloudEnableCommand.new instead')
  static RemoteCloudEnableCommand create() => RemoteCloudEnableCommand._();
  static $pb.GeneratedMessage $_createMessage() => RemoteCloudEnableCommand._();
  @$core.override
  RemoteCloudEnableCommand createEmptyInstance() =>
      RemoteCloudEnableCommand._();
  @$core.pragma('dart2js:noInline')
  static RemoteCloudEnableCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RemoteCloudEnableCommand>(
          RemoteCloudEnableCommand.$_createMessage);
  static RemoteCloudEnableCommand? _defaultInstance;
}

class RemoteCloudDisableCommand extends $pb.GeneratedMessage {
  factory RemoteCloudDisableCommand() => RemoteCloudDisableCommand._();

  RemoteCloudDisableCommand._();

  factory RemoteCloudDisableCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteCloudDisableCommand()..mergeFromBuffer(data, registry);
  factory RemoteCloudDisableCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteCloudDisableCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RemoteCloudDisableCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: RemoteCloudDisableCommand.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteCloudDisableCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteCloudDisableCommand copyWith(
          void Function(RemoteCloudDisableCommand) updates) =>
      super.copyWith((message) => updates(message as RemoteCloudDisableCommand))
          as RemoteCloudDisableCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RemoteCloudDisableCommand() / RemoteCloudDisableCommand.new instead')
  static RemoteCloudDisableCommand create() => RemoteCloudDisableCommand._();
  static $pb.GeneratedMessage $_createMessage() =>
      RemoteCloudDisableCommand._();
  @$core.override
  RemoteCloudDisableCommand createEmptyInstance() =>
      RemoteCloudDisableCommand._();
  @$core.pragma('dart2js:noInline')
  static RemoteCloudDisableCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RemoteCloudDisableCommand>(
          RemoteCloudDisableCommand.$_createMessage);
  static RemoteCloudDisableCommand? _defaultInstance;
}

class RemoteCloudEdgesCommand extends $pb.GeneratedMessage {
  factory RemoteCloudEdgesCommand() => RemoteCloudEdgesCommand._();

  RemoteCloudEdgesCommand._();

  factory RemoteCloudEdgesCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteCloudEdgesCommand()..mergeFromBuffer(data, registry);
  factory RemoteCloudEdgesCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteCloudEdgesCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RemoteCloudEdgesCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: RemoteCloudEdgesCommand.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteCloudEdgesCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteCloudEdgesCommand copyWith(
          void Function(RemoteCloudEdgesCommand) updates) =>
      super.copyWith((message) => updates(message as RemoteCloudEdgesCommand))
          as RemoteCloudEdgesCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RemoteCloudEdgesCommand() / RemoteCloudEdgesCommand.new instead')
  static RemoteCloudEdgesCommand create() => RemoteCloudEdgesCommand._();
  static $pb.GeneratedMessage $_createMessage() => RemoteCloudEdgesCommand._();
  @$core.override
  RemoteCloudEdgesCommand createEmptyInstance() => RemoteCloudEdgesCommand._();
  @$core.pragma('dart2js:noInline')
  static RemoteCloudEdgesCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RemoteCloudEdgesCommand>(
          RemoteCloudEdgesCommand.$_createMessage);
  static RemoteCloudEdgesCommand? _defaultInstance;
}

class RemoteCloudPreferEdgeCommand extends $pb.GeneratedMessage {
  factory RemoteCloudPreferEdgeCommand({
    $core.String? edgeId,
    $fixnum.Int64? expectedPreferenceRevision,
  }) {
    final result = RemoteCloudPreferEdgeCommand._();
    if (edgeId != null) result.edgeId = edgeId;
    if (expectedPreferenceRevision != null)
      result.expectedPreferenceRevision = expectedPreferenceRevision;
    return result;
  }

  RemoteCloudPreferEdgeCommand._();

  factory RemoteCloudPreferEdgeCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteCloudPreferEdgeCommand()..mergeFromBuffer(data, registry);
  factory RemoteCloudPreferEdgeCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteCloudPreferEdgeCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RemoteCloudPreferEdgeCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: RemoteCloudPreferEdgeCommand.$_createMessage)
    ..aOS(2, _omitFieldNames ? '' : 'edgeId')
    ..a<$fixnum.Int64>(3, _omitFieldNames ? '' : 'expectedPreferenceRevision',
        $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteCloudPreferEdgeCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteCloudPreferEdgeCommand copyWith(
          void Function(RemoteCloudPreferEdgeCommand) updates) =>
      super.copyWith(
              (message) => updates(message as RemoteCloudPreferEdgeCommand))
          as RemoteCloudPreferEdgeCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RemoteCloudPreferEdgeCommand() / RemoteCloudPreferEdgeCommand.new instead')
  static RemoteCloudPreferEdgeCommand create() =>
      RemoteCloudPreferEdgeCommand._();
  static $pb.GeneratedMessage $_createMessage() =>
      RemoteCloudPreferEdgeCommand._();
  @$core.override
  RemoteCloudPreferEdgeCommand createEmptyInstance() =>
      RemoteCloudPreferEdgeCommand._();
  @$core.pragma('dart2js:noInline')
  static RemoteCloudPreferEdgeCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RemoteCloudPreferEdgeCommand>(
          RemoteCloudPreferEdgeCommand.$_createMessage);
  static RemoteCloudPreferEdgeCommand? _defaultInstance;

  @$pb.TagNumber(2)
  $core.String get edgeId => $_getSZ(0);
  @$pb.TagNumber(2)
  set edgeId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(2)
  $core.bool hasEdgeId() => $_has(0);
  @$pb.TagNumber(2)
  void clearEdgeId() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get expectedPreferenceRevision => $_getI64(1);
  @$pb.TagNumber(3)
  set expectedPreferenceRevision($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(3)
  $core.bool hasExpectedPreferenceRevision() => $_has(1);
  @$pb.TagNumber(3)
  void clearExpectedPreferenceRevision() => $_clearField(3);
}

class RemoteCloudReselectEdgeCommand extends $pb.GeneratedMessage {
  factory RemoteCloudReselectEdgeCommand() =>
      RemoteCloudReselectEdgeCommand._();

  RemoteCloudReselectEdgeCommand._();

  factory RemoteCloudReselectEdgeCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteCloudReselectEdgeCommand()..mergeFromBuffer(data, registry);
  factory RemoteCloudReselectEdgeCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteCloudReselectEdgeCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RemoteCloudReselectEdgeCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: RemoteCloudReselectEdgeCommand.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteCloudReselectEdgeCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteCloudReselectEdgeCommand copyWith(
          void Function(RemoteCloudReselectEdgeCommand) updates) =>
      super.copyWith(
              (message) => updates(message as RemoteCloudReselectEdgeCommand))
          as RemoteCloudReselectEdgeCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RemoteCloudReselectEdgeCommand() / RemoteCloudReselectEdgeCommand.new instead')
  static RemoteCloudReselectEdgeCommand create() =>
      RemoteCloudReselectEdgeCommand._();
  static $pb.GeneratedMessage $_createMessage() =>
      RemoteCloudReselectEdgeCommand._();
  @$core.override
  RemoteCloudReselectEdgeCommand createEmptyInstance() =>
      RemoteCloudReselectEdgeCommand._();
  @$core.pragma('dart2js:noInline')
  static RemoteCloudReselectEdgeCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RemoteCloudReselectEdgeCommand>(
          RemoteCloudReselectEdgeCommand.$_createMessage);
  static RemoteCloudReselectEdgeCommand? _defaultInstance;
}

class RemoteStatusResult extends $pb.GeneratedMessage {
  factory RemoteStatusResult({
    $core.String? state,
    $core.String? detail,
    $core.String? deviceId,
    $core.String? deviceName,
    $core.String? controlUrl,
    $core.String? hubUrl,
    $core.Iterable<$core.String>? hubUrls,
    $core.String? dataDirectory,
    $core.String? mode,
    $core.bool? allowLan,
    $core.int? terminalCount,
    $fixnum.Int64? updatedAtUnixNano,
  }) {
    final result = RemoteStatusResult._();
    if (state != null) result.state = state;
    if (detail != null) result.detail = detail;
    if (deviceId != null) result.deviceId = deviceId;
    if (deviceName != null) result.deviceName = deviceName;
    if (controlUrl != null) result.controlUrl = controlUrl;
    if (hubUrl != null) result.hubUrl = hubUrl;
    if (hubUrls != null) result.hubUrls.addAll(hubUrls);
    if (dataDirectory != null) result.dataDirectory = dataDirectory;
    if (mode != null) result.mode = mode;
    if (allowLan != null) result.allowLan = allowLan;
    if (terminalCount != null) result.terminalCount = terminalCount;
    if (updatedAtUnixNano != null) result.updatedAtUnixNano = updatedAtUnixNano;
    return result;
  }

  RemoteStatusResult._();

  factory RemoteStatusResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteStatusResult()..mergeFromBuffer(data, registry);
  factory RemoteStatusResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteStatusResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RemoteStatusResult',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: RemoteStatusResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'state')
    ..aOS(2, _omitFieldNames ? '' : 'detail')
    ..aOS(3, _omitFieldNames ? '' : 'deviceId')
    ..aOS(4, _omitFieldNames ? '' : 'deviceName')
    ..aOS(5, _omitFieldNames ? '' : 'controlUrl')
    ..aOS(6, _omitFieldNames ? '' : 'hubUrl')
    ..pPS(7, _omitFieldNames ? '' : 'hubUrls')
    ..aOS(8, _omitFieldNames ? '' : 'dataDirectory')
    ..aOS(9, _omitFieldNames ? '' : 'mode')
    ..aOB(10, _omitFieldNames ? '' : 'allowLan')
    ..aI(11, _omitFieldNames ? '' : 'terminalCount')
    ..aInt64(12, _omitFieldNames ? '' : 'updatedAtUnixNano')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteStatusResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteStatusResult copyWith(void Function(RemoteStatusResult) updates) =>
      super.copyWith((message) => updates(message as RemoteStatusResult))
          as RemoteStatusResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use RemoteStatusResult() / RemoteStatusResult.new instead')
  static RemoteStatusResult create() => RemoteStatusResult._();
  static $pb.GeneratedMessage $_createMessage() => RemoteStatusResult._();
  @$core.override
  RemoteStatusResult createEmptyInstance() => RemoteStatusResult._();
  @$core.pragma('dart2js:noInline')
  static RemoteStatusResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RemoteStatusResult>(
          RemoteStatusResult.$_createMessage);
  static RemoteStatusResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get state => $_getSZ(0);
  @$pb.TagNumber(1)
  set state($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasState() => $_has(0);
  @$pb.TagNumber(1)
  void clearState() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get detail => $_getSZ(1);
  @$pb.TagNumber(2)
  set detail($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDetail() => $_has(1);
  @$pb.TagNumber(2)
  void clearDetail() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get deviceId => $_getSZ(2);
  @$pb.TagNumber(3)
  set deviceId($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasDeviceId() => $_has(2);
  @$pb.TagNumber(3)
  void clearDeviceId() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get deviceName => $_getSZ(3);
  @$pb.TagNumber(4)
  set deviceName($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasDeviceName() => $_has(3);
  @$pb.TagNumber(4)
  void clearDeviceName() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get controlUrl => $_getSZ(4);
  @$pb.TagNumber(5)
  set controlUrl($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasControlUrl() => $_has(4);
  @$pb.TagNumber(5)
  void clearControlUrl() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get hubUrl => $_getSZ(5);
  @$pb.TagNumber(6)
  set hubUrl($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasHubUrl() => $_has(5);
  @$pb.TagNumber(6)
  void clearHubUrl() => $_clearField(6);

  @$pb.TagNumber(7)
  $pb.PbList<$core.String> get hubUrls => $_getList(6);

  @$pb.TagNumber(8)
  $core.String get dataDirectory => $_getSZ(7);
  @$pb.TagNumber(8)
  set dataDirectory($core.String value) => $_setString(7, value);
  @$pb.TagNumber(8)
  $core.bool hasDataDirectory() => $_has(7);
  @$pb.TagNumber(8)
  void clearDataDirectory() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.String get mode => $_getSZ(8);
  @$pb.TagNumber(9)
  set mode($core.String value) => $_setString(8, value);
  @$pb.TagNumber(9)
  $core.bool hasMode() => $_has(8);
  @$pb.TagNumber(9)
  void clearMode() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.bool get allowLan => $_getBF(9);
  @$pb.TagNumber(10)
  set allowLan($core.bool value) => $_setBool(9, value);
  @$pb.TagNumber(10)
  $core.bool hasAllowLan() => $_has(9);
  @$pb.TagNumber(10)
  void clearAllowLan() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.int get terminalCount => $_getIZ(10);
  @$pb.TagNumber(11)
  set terminalCount($core.int value) => $_setSignedInt32(10, value);
  @$pb.TagNumber(11)
  $core.bool hasTerminalCount() => $_has(10);
  @$pb.TagNumber(11)
  void clearTerminalCount() => $_clearField(11);

  @$pb.TagNumber(12)
  $fixnum.Int64 get updatedAtUnixNano => $_getI64(11);
  @$pb.TagNumber(12)
  set updatedAtUnixNano($fixnum.Int64 value) => $_setInt64(11, value);
  @$pb.TagNumber(12)
  $core.bool hasUpdatedAtUnixNano() => $_has(11);
  @$pb.TagNumber(12)
  void clearUpdatedAtUnixNano() => $_clearField(12);
}

class RemoteLocalStatusResult extends $pb.GeneratedMessage {
  factory RemoteLocalStatusResult({
    $core.bool? enabled,
    $core.String? httpUrl,
    $core.String? localWebAddress,
    $core.String? localPairUrl,
    $core.bool? iceTcpEnabled,
    $core.String? iceTcpAddress,
    $core.int? iceTcpPort,
    $fixnum.Int64? updatedAtUnixNano,
    $core.bool? passwordProtected,
  }) {
    final result = RemoteLocalStatusResult._();
    if (enabled != null) result.enabled = enabled;
    if (httpUrl != null) result.httpUrl = httpUrl;
    if (localWebAddress != null) result.localWebAddress = localWebAddress;
    if (localPairUrl != null) result.localPairUrl = localPairUrl;
    if (iceTcpEnabled != null) result.iceTcpEnabled = iceTcpEnabled;
    if (iceTcpAddress != null) result.iceTcpAddress = iceTcpAddress;
    if (iceTcpPort != null) result.iceTcpPort = iceTcpPort;
    if (updatedAtUnixNano != null) result.updatedAtUnixNano = updatedAtUnixNano;
    if (passwordProtected != null) result.passwordProtected = passwordProtected;
    return result;
  }

  RemoteLocalStatusResult._();

  factory RemoteLocalStatusResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteLocalStatusResult()..mergeFromBuffer(data, registry);
  factory RemoteLocalStatusResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteLocalStatusResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RemoteLocalStatusResult',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: RemoteLocalStatusResult.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'enabled')
    ..aOS(2, _omitFieldNames ? '' : 'httpUrl')
    ..aOS(3, _omitFieldNames ? '' : 'localWebAddress')
    ..aOS(4, _omitFieldNames ? '' : 'localPairUrl')
    ..aOB(5, _omitFieldNames ? '' : 'iceTcpEnabled')
    ..aOS(6, _omitFieldNames ? '' : 'iceTcpAddress')
    ..aI(7, _omitFieldNames ? '' : 'iceTcpPort')
    ..aInt64(8, _omitFieldNames ? '' : 'updatedAtUnixNano')
    ..aOB(9, _omitFieldNames ? '' : 'passwordProtected')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteLocalStatusResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteLocalStatusResult copyWith(
          void Function(RemoteLocalStatusResult) updates) =>
      super.copyWith((message) => updates(message as RemoteLocalStatusResult))
          as RemoteLocalStatusResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RemoteLocalStatusResult() / RemoteLocalStatusResult.new instead')
  static RemoteLocalStatusResult create() => RemoteLocalStatusResult._();
  static $pb.GeneratedMessage $_createMessage() => RemoteLocalStatusResult._();
  @$core.override
  RemoteLocalStatusResult createEmptyInstance() => RemoteLocalStatusResult._();
  @$core.pragma('dart2js:noInline')
  static RemoteLocalStatusResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RemoteLocalStatusResult>(
          RemoteLocalStatusResult.$_createMessage);
  static RemoteLocalStatusResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get enabled => $_getBF(0);
  @$pb.TagNumber(1)
  set enabled($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasEnabled() => $_has(0);
  @$pb.TagNumber(1)
  void clearEnabled() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get httpUrl => $_getSZ(1);
  @$pb.TagNumber(2)
  set httpUrl($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasHttpUrl() => $_has(1);
  @$pb.TagNumber(2)
  void clearHttpUrl() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get localWebAddress => $_getSZ(2);
  @$pb.TagNumber(3)
  set localWebAddress($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasLocalWebAddress() => $_has(2);
  @$pb.TagNumber(3)
  void clearLocalWebAddress() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get localPairUrl => $_getSZ(3);
  @$pb.TagNumber(4)
  set localPairUrl($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasLocalPairUrl() => $_has(3);
  @$pb.TagNumber(4)
  void clearLocalPairUrl() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.bool get iceTcpEnabled => $_getBF(4);
  @$pb.TagNumber(5)
  set iceTcpEnabled($core.bool value) => $_setBool(4, value);
  @$pb.TagNumber(5)
  $core.bool hasIceTcpEnabled() => $_has(4);
  @$pb.TagNumber(5)
  void clearIceTcpEnabled() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get iceTcpAddress => $_getSZ(5);
  @$pb.TagNumber(6)
  set iceTcpAddress($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasIceTcpAddress() => $_has(5);
  @$pb.TagNumber(6)
  void clearIceTcpAddress() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.int get iceTcpPort => $_getIZ(6);
  @$pb.TagNumber(7)
  set iceTcpPort($core.int value) => $_setSignedInt32(6, value);
  @$pb.TagNumber(7)
  $core.bool hasIceTcpPort() => $_has(6);
  @$pb.TagNumber(7)
  void clearIceTcpPort() => $_clearField(7);

  @$pb.TagNumber(8)
  $fixnum.Int64 get updatedAtUnixNano => $_getI64(7);
  @$pb.TagNumber(8)
  set updatedAtUnixNano($fixnum.Int64 value) => $_setInt64(7, value);
  @$pb.TagNumber(8)
  $core.bool hasUpdatedAtUnixNano() => $_has(7);
  @$pb.TagNumber(8)
  void clearUpdatedAtUnixNano() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.bool get passwordProtected => $_getBF(8);
  @$pb.TagNumber(9)
  set passwordProtected($core.bool value) => $_setBool(8, value);
  @$pb.TagNumber(9)
  $core.bool hasPasswordProtected() => $_has(8);
  @$pb.TagNumber(9)
  void clearPasswordProtected() => $_clearField(9);
}

/// ActiveRemoteSession 是活动远程会话投影，供 CLI 与桌面端悬浮控制条展示。
class ActiveRemoteSession extends $pb.GeneratedMessage {
  factory ActiveRemoteSession({
    $core.String? sessionId,
    $core.String? grantId,
    $core.String? clientLabel,
    $core.String? accessLabel,
    $0.AccessLevel? effectiveLevel,
    $0.GrantMode? grantMode,
    $0.GrantOrigin? origin,
    $fixnum.Int64? connectedAtUnixNano,
    $fixnum.Int64? expiresAtUnixNano,
    $core.bool? desktopActive,
  }) {
    final result = ActiveRemoteSession._();
    if (sessionId != null) result.sessionId = sessionId;
    if (grantId != null) result.grantId = grantId;
    if (clientLabel != null) result.clientLabel = clientLabel;
    if (accessLabel != null) result.accessLabel = accessLabel;
    if (effectiveLevel != null) result.effectiveLevel = effectiveLevel;
    if (grantMode != null) result.grantMode = grantMode;
    if (origin != null) result.origin = origin;
    if (connectedAtUnixNano != null)
      result.connectedAtUnixNano = connectedAtUnixNano;
    if (expiresAtUnixNano != null) result.expiresAtUnixNano = expiresAtUnixNano;
    if (desktopActive != null) result.desktopActive = desktopActive;
    return result;
  }

  ActiveRemoteSession._();

  factory ActiveRemoteSession.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ActiveRemoteSession()..mergeFromBuffer(data, registry);
  factory ActiveRemoteSession.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ActiveRemoteSession()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ActiveRemoteSession',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: ActiveRemoteSession.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'sessionId')
    ..aOS(2, _omitFieldNames ? '' : 'grantId')
    ..aOS(3, _omitFieldNames ? '' : 'clientLabel')
    ..aOS(4, _omitFieldNames ? '' : 'accessLabel')
    ..aE<$0.AccessLevel>(5, _omitFieldNames ? '' : 'effectiveLevel',
        enumValues: $0.AccessLevel.values)
    ..aE<$0.GrantMode>(6, _omitFieldNames ? '' : 'grantMode',
        enumValues: $0.GrantMode.values)
    ..aE<$0.GrantOrigin>(7, _omitFieldNames ? '' : 'origin',
        enumValues: $0.GrantOrigin.values)
    ..aInt64(8, _omitFieldNames ? '' : 'connectedAtUnixNano')
    ..aInt64(9, _omitFieldNames ? '' : 'expiresAtUnixNano')
    ..aOB(10, _omitFieldNames ? '' : 'desktopActive')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ActiveRemoteSession clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ActiveRemoteSession copyWith(void Function(ActiveRemoteSession) updates) =>
      super.copyWith((message) => updates(message as ActiveRemoteSession))
          as ActiveRemoteSession;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use ActiveRemoteSession() / ActiveRemoteSession.new instead')
  static ActiveRemoteSession create() => ActiveRemoteSession._();
  static $pb.GeneratedMessage $_createMessage() => ActiveRemoteSession._();
  @$core.override
  ActiveRemoteSession createEmptyInstance() => ActiveRemoteSession._();
  @$core.pragma('dart2js:noInline')
  static ActiveRemoteSession getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ActiveRemoteSession>(
          ActiveRemoteSession.$_createMessage);
  static ActiveRemoteSession? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get sessionId => $_getSZ(0);
  @$pb.TagNumber(1)
  set sessionId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSessionId() => $_has(0);
  @$pb.TagNumber(1)
  void clearSessionId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get grantId => $_getSZ(1);
  @$pb.TagNumber(2)
  set grantId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasGrantId() => $_has(1);
  @$pb.TagNumber(2)
  void clearGrantId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get clientLabel => $_getSZ(2);
  @$pb.TagNumber(3)
  set clientLabel($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasClientLabel() => $_has(2);
  @$pb.TagNumber(3)
  void clearClientLabel() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get accessLabel => $_getSZ(3);
  @$pb.TagNumber(4)
  set accessLabel($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasAccessLabel() => $_has(3);
  @$pb.TagNumber(4)
  void clearAccessLabel() => $_clearField(4);

  @$pb.TagNumber(5)
  $0.AccessLevel get effectiveLevel => $_getN(4);
  @$pb.TagNumber(5)
  set effectiveLevel($0.AccessLevel value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasEffectiveLevel() => $_has(4);
  @$pb.TagNumber(5)
  void clearEffectiveLevel() => $_clearField(5);

  @$pb.TagNumber(6)
  $0.GrantMode get grantMode => $_getN(5);
  @$pb.TagNumber(6)
  set grantMode($0.GrantMode value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasGrantMode() => $_has(5);
  @$pb.TagNumber(6)
  void clearGrantMode() => $_clearField(6);

  @$pb.TagNumber(7)
  $0.GrantOrigin get origin => $_getN(6);
  @$pb.TagNumber(7)
  set origin($0.GrantOrigin value) => $_setField(7, value);
  @$pb.TagNumber(7)
  $core.bool hasOrigin() => $_has(6);
  @$pb.TagNumber(7)
  void clearOrigin() => $_clearField(7);

  @$pb.TagNumber(8)
  $fixnum.Int64 get connectedAtUnixNano => $_getI64(7);
  @$pb.TagNumber(8)
  set connectedAtUnixNano($fixnum.Int64 value) => $_setInt64(7, value);
  @$pb.TagNumber(8)
  $core.bool hasConnectedAtUnixNano() => $_has(7);
  @$pb.TagNumber(8)
  void clearConnectedAtUnixNano() => $_clearField(8);

  @$pb.TagNumber(9)
  $fixnum.Int64 get expiresAtUnixNano => $_getI64(8);
  @$pb.TagNumber(9)
  set expiresAtUnixNano($fixnum.Int64 value) => $_setInt64(8, value);
  @$pb.TagNumber(9)
  $core.bool hasExpiresAtUnixNano() => $_has(8);
  @$pb.TagNumber(9)
  void clearExpiresAtUnixNano() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.bool get desktopActive => $_getBF(9);
  @$pb.TagNumber(10)
  set desktopActive($core.bool value) => $_setBool(9, value);
  @$pb.TagNumber(10)
  $core.bool hasDesktopActive() => $_has(9);
  @$pb.TagNumber(10)
  void clearDesktopActive() => $_clearField(10);
}

class ActiveSessionListCommand extends $pb.GeneratedMessage {
  factory ActiveSessionListCommand() => ActiveSessionListCommand._();

  ActiveSessionListCommand._();

  factory ActiveSessionListCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ActiveSessionListCommand()..mergeFromBuffer(data, registry);
  factory ActiveSessionListCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ActiveSessionListCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ActiveSessionListCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: ActiveSessionListCommand.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ActiveSessionListCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ActiveSessionListCommand copyWith(
          void Function(ActiveSessionListCommand) updates) =>
      super.copyWith((message) => updates(message as ActiveSessionListCommand))
          as ActiveSessionListCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ActiveSessionListCommand() / ActiveSessionListCommand.new instead')
  static ActiveSessionListCommand create() => ActiveSessionListCommand._();
  static $pb.GeneratedMessage $_createMessage() => ActiveSessionListCommand._();
  @$core.override
  ActiveSessionListCommand createEmptyInstance() =>
      ActiveSessionListCommand._();
  @$core.pragma('dart2js:noInline')
  static ActiveSessionListCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ActiveSessionListCommand>(
          ActiveSessionListCommand.$_createMessage);
  static ActiveSessionListCommand? _defaultInstance;
}

class ActiveSessionListResult extends $pb.GeneratedMessage {
  factory ActiveSessionListResult({
    $core.Iterable<ActiveRemoteSession>? sessions,
  }) {
    final result = ActiveSessionListResult._();
    if (sessions != null) result.sessions.addAll(sessions);
    return result;
  }

  ActiveSessionListResult._();

  factory ActiveSessionListResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ActiveSessionListResult()..mergeFromBuffer(data, registry);
  factory ActiveSessionListResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ActiveSessionListResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ActiveSessionListResult',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: ActiveSessionListResult.$_createMessage)
    ..pPM<ActiveRemoteSession>(1, _omitFieldNames ? '' : 'sessions',
        subBuilder: ActiveRemoteSession.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ActiveSessionListResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ActiveSessionListResult copyWith(
          void Function(ActiveSessionListResult) updates) =>
      super.copyWith((message) => updates(message as ActiveSessionListResult))
          as ActiveSessionListResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ActiveSessionListResult() / ActiveSessionListResult.new instead')
  static ActiveSessionListResult create() => ActiveSessionListResult._();
  static $pb.GeneratedMessage $_createMessage() => ActiveSessionListResult._();
  @$core.override
  ActiveSessionListResult createEmptyInstance() => ActiveSessionListResult._();
  @$core.pragma('dart2js:noInline')
  static ActiveSessionListResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ActiveSessionListResult>(
          ActiveSessionListResult.$_createMessage);
  static ActiveSessionListResult? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<ActiveRemoteSession> get sessions => $_getList(0);
}

class ActiveSessionSetViewOnlyCommand extends $pb.GeneratedMessage {
  factory ActiveSessionSetViewOnlyCommand({
    $core.String? sessionId,
    $core.bool? viewOnly,
  }) {
    final result = ActiveSessionSetViewOnlyCommand._();
    if (sessionId != null) result.sessionId = sessionId;
    if (viewOnly != null) result.viewOnly = viewOnly;
    return result;
  }

  ActiveSessionSetViewOnlyCommand._();

  factory ActiveSessionSetViewOnlyCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ActiveSessionSetViewOnlyCommand()..mergeFromBuffer(data, registry);
  factory ActiveSessionSetViewOnlyCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ActiveSessionSetViewOnlyCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ActiveSessionSetViewOnlyCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: ActiveSessionSetViewOnlyCommand.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'sessionId')
    ..aOB(2, _omitFieldNames ? '' : 'viewOnly')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ActiveSessionSetViewOnlyCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ActiveSessionSetViewOnlyCommand copyWith(
          void Function(ActiveSessionSetViewOnlyCommand) updates) =>
      super.copyWith(
              (message) => updates(message as ActiveSessionSetViewOnlyCommand))
          as ActiveSessionSetViewOnlyCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ActiveSessionSetViewOnlyCommand() / ActiveSessionSetViewOnlyCommand.new instead')
  static ActiveSessionSetViewOnlyCommand create() =>
      ActiveSessionSetViewOnlyCommand._();
  static $pb.GeneratedMessage $_createMessage() =>
      ActiveSessionSetViewOnlyCommand._();
  @$core.override
  ActiveSessionSetViewOnlyCommand createEmptyInstance() =>
      ActiveSessionSetViewOnlyCommand._();
  @$core.pragma('dart2js:noInline')
  static ActiveSessionSetViewOnlyCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ActiveSessionSetViewOnlyCommand>(
          ActiveSessionSetViewOnlyCommand.$_createMessage);
  static ActiveSessionSetViewOnlyCommand? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get sessionId => $_getSZ(0);
  @$pb.TagNumber(1)
  set sessionId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSessionId() => $_has(0);
  @$pb.TagNumber(1)
  void clearSessionId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get viewOnly => $_getBF(1);
  @$pb.TagNumber(2)
  set viewOnly($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasViewOnly() => $_has(1);
  @$pb.TagNumber(2)
  void clearViewOnly() => $_clearField(2);
}

class ActiveSessionSetViewOnlyResult extends $pb.GeneratedMessage {
  factory ActiveSessionSetViewOnlyResult({
    ActiveRemoteSession? session,
  }) {
    final result = ActiveSessionSetViewOnlyResult._();
    if (session != null) result.session = session;
    return result;
  }

  ActiveSessionSetViewOnlyResult._();

  factory ActiveSessionSetViewOnlyResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ActiveSessionSetViewOnlyResult()..mergeFromBuffer(data, registry);
  factory ActiveSessionSetViewOnlyResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ActiveSessionSetViewOnlyResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ActiveSessionSetViewOnlyResult',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: ActiveSessionSetViewOnlyResult.$_createMessage)
    ..aOM<ActiveRemoteSession>(1, _omitFieldNames ? '' : 'session',
        subBuilder: ActiveRemoteSession.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ActiveSessionSetViewOnlyResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ActiveSessionSetViewOnlyResult copyWith(
          void Function(ActiveSessionSetViewOnlyResult) updates) =>
      super.copyWith(
              (message) => updates(message as ActiveSessionSetViewOnlyResult))
          as ActiveSessionSetViewOnlyResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ActiveSessionSetViewOnlyResult() / ActiveSessionSetViewOnlyResult.new instead')
  static ActiveSessionSetViewOnlyResult create() =>
      ActiveSessionSetViewOnlyResult._();
  static $pb.GeneratedMessage $_createMessage() =>
      ActiveSessionSetViewOnlyResult._();
  @$core.override
  ActiveSessionSetViewOnlyResult createEmptyInstance() =>
      ActiveSessionSetViewOnlyResult._();
  @$core.pragma('dart2js:noInline')
  static ActiveSessionSetViewOnlyResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ActiveSessionSetViewOnlyResult>(
          ActiveSessionSetViewOnlyResult.$_createMessage);
  static ActiveSessionSetViewOnlyResult? _defaultInstance;

  @$pb.TagNumber(1)
  ActiveRemoteSession get session => $_getN(0);
  @$pb.TagNumber(1)
  set session(ActiveRemoteSession value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasSession() => $_has(0);
  @$pb.TagNumber(1)
  void clearSession() => $_clearField(1);
  @$pb.TagNumber(1)
  ActiveRemoteSession ensureSession() => $_ensure(0);
}

class ActiveSessionKickCommand extends $pb.GeneratedMessage {
  factory ActiveSessionKickCommand({
    $core.String? sessionId,
    $core.bool? revokeGrant,
  }) {
    final result = ActiveSessionKickCommand._();
    if (sessionId != null) result.sessionId = sessionId;
    if (revokeGrant != null) result.revokeGrant = revokeGrant;
    return result;
  }

  ActiveSessionKickCommand._();

  factory ActiveSessionKickCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ActiveSessionKickCommand()..mergeFromBuffer(data, registry);
  factory ActiveSessionKickCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ActiveSessionKickCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ActiveSessionKickCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: ActiveSessionKickCommand.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'sessionId')
    ..aOB(2, _omitFieldNames ? '' : 'revokeGrant')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ActiveSessionKickCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ActiveSessionKickCommand copyWith(
          void Function(ActiveSessionKickCommand) updates) =>
      super.copyWith((message) => updates(message as ActiveSessionKickCommand))
          as ActiveSessionKickCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ActiveSessionKickCommand() / ActiveSessionKickCommand.new instead')
  static ActiveSessionKickCommand create() => ActiveSessionKickCommand._();
  static $pb.GeneratedMessage $_createMessage() => ActiveSessionKickCommand._();
  @$core.override
  ActiveSessionKickCommand createEmptyInstance() =>
      ActiveSessionKickCommand._();
  @$core.pragma('dart2js:noInline')
  static ActiveSessionKickCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ActiveSessionKickCommand>(
          ActiveSessionKickCommand.$_createMessage);
  static ActiveSessionKickCommand? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get sessionId => $_getSZ(0);
  @$pb.TagNumber(1)
  set sessionId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSessionId() => $_has(0);
  @$pb.TagNumber(1)
  void clearSessionId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get revokeGrant => $_getBF(1);
  @$pb.TagNumber(2)
  set revokeGrant($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasRevokeGrant() => $_has(1);
  @$pb.TagNumber(2)
  void clearRevokeGrant() => $_clearField(2);
}

class ActiveSessionKickResult extends $pb.GeneratedMessage {
  factory ActiveSessionKickResult({
    $core.bool? revoked,
  }) {
    final result = ActiveSessionKickResult._();
    if (revoked != null) result.revoked = revoked;
    return result;
  }

  ActiveSessionKickResult._();

  factory ActiveSessionKickResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ActiveSessionKickResult()..mergeFromBuffer(data, registry);
  factory ActiveSessionKickResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ActiveSessionKickResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ActiveSessionKickResult',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: ActiveSessionKickResult.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'revoked')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ActiveSessionKickResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ActiveSessionKickResult copyWith(
          void Function(ActiveSessionKickResult) updates) =>
      super.copyWith((message) => updates(message as ActiveSessionKickResult))
          as ActiveSessionKickResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ActiveSessionKickResult() / ActiveSessionKickResult.new instead')
  static ActiveSessionKickResult create() => ActiveSessionKickResult._();
  static $pb.GeneratedMessage $_createMessage() => ActiveSessionKickResult._();
  @$core.override
  ActiveSessionKickResult createEmptyInstance() => ActiveSessionKickResult._();
  @$core.pragma('dart2js:noInline')
  static ActiveSessionKickResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ActiveSessionKickResult>(
          ActiveSessionKickResult.$_createMessage);
  static ActiveSessionKickResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get revoked => $_getBF(0);
  @$pb.TagNumber(1)
  set revoked($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRevoked() => $_has(0);
  @$pb.TagNumber(1)
  void clearRevoked() => $_clearField(1);
}

class AssistCodeCreateCommand extends $pb.GeneratedMessage {
  factory AssistCodeCreateCommand({
    $fixnum.Int64? ttlSeconds,
    $0.AccessLevel? maxLevel,
  }) {
    final result = AssistCodeCreateCommand._();
    if (ttlSeconds != null) result.ttlSeconds = ttlSeconds;
    if (maxLevel != null) result.maxLevel = maxLevel;
    return result;
  }

  AssistCodeCreateCommand._();

  factory AssistCodeCreateCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AssistCodeCreateCommand()..mergeFromBuffer(data, registry);
  factory AssistCodeCreateCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AssistCodeCreateCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AssistCodeCreateCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: AssistCodeCreateCommand.$_createMessage)
    ..aInt64(1, _omitFieldNames ? '' : 'ttlSeconds')
    ..aE<$0.AccessLevel>(2, _omitFieldNames ? '' : 'maxLevel',
        enumValues: $0.AccessLevel.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AssistCodeCreateCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AssistCodeCreateCommand copyWith(
          void Function(AssistCodeCreateCommand) updates) =>
      super.copyWith((message) => updates(message as AssistCodeCreateCommand))
          as AssistCodeCreateCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AssistCodeCreateCommand() / AssistCodeCreateCommand.new instead')
  static AssistCodeCreateCommand create() => AssistCodeCreateCommand._();
  static $pb.GeneratedMessage $_createMessage() => AssistCodeCreateCommand._();
  @$core.override
  AssistCodeCreateCommand createEmptyInstance() => AssistCodeCreateCommand._();
  @$core.pragma('dart2js:noInline')
  static AssistCodeCreateCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AssistCodeCreateCommand>(
          AssistCodeCreateCommand.$_createMessage);
  static AssistCodeCreateCommand? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get ttlSeconds => $_getI64(0);
  @$pb.TagNumber(1)
  set ttlSeconds($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasTtlSeconds() => $_has(0);
  @$pb.TagNumber(1)
  void clearTtlSeconds() => $_clearField(1);

  @$pb.TagNumber(2)
  $0.AccessLevel get maxLevel => $_getN(1);
  @$pb.TagNumber(2)
  set maxLevel($0.AccessLevel value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasMaxLevel() => $_has(1);
  @$pb.TagNumber(2)
  void clearMaxLevel() => $_clearField(2);
}

class AssistCodeCreateResult extends $pb.GeneratedMessage {
  factory AssistCodeCreateResult({
    $core.String? assistCode,
    $fixnum.Int64? expiresAtUnixNano,
    $core.String? lanPin,
  }) {
    final result = AssistCodeCreateResult._();
    if (assistCode != null) result.assistCode = assistCode;
    if (expiresAtUnixNano != null) result.expiresAtUnixNano = expiresAtUnixNano;
    if (lanPin != null) result.lanPin = lanPin;
    return result;
  }

  AssistCodeCreateResult._();

  factory AssistCodeCreateResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AssistCodeCreateResult()..mergeFromBuffer(data, registry);
  factory AssistCodeCreateResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AssistCodeCreateResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AssistCodeCreateResult',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: AssistCodeCreateResult.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'assistCode')
    ..aInt64(2, _omitFieldNames ? '' : 'expiresAtUnixNano')
    ..aOS(3, _omitFieldNames ? '' : 'lanPin')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AssistCodeCreateResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AssistCodeCreateResult copyWith(
          void Function(AssistCodeCreateResult) updates) =>
      super.copyWith((message) => updates(message as AssistCodeCreateResult))
          as AssistCodeCreateResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AssistCodeCreateResult() / AssistCodeCreateResult.new instead')
  static AssistCodeCreateResult create() => AssistCodeCreateResult._();
  static $pb.GeneratedMessage $_createMessage() => AssistCodeCreateResult._();
  @$core.override
  AssistCodeCreateResult createEmptyInstance() => AssistCodeCreateResult._();
  @$core.pragma('dart2js:noInline')
  static AssistCodeCreateResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AssistCodeCreateResult>(
          AssistCodeCreateResult.$_createMessage);
  static AssistCodeCreateResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get assistCode => $_getSZ(0);
  @$pb.TagNumber(1)
  set assistCode($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasAssistCode() => $_has(0);
  @$pb.TagNumber(1)
  void clearAssistCode() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get expiresAtUnixNano => $_getI64(1);
  @$pb.TagNumber(2)
  set expiresAtUnixNano($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasExpiresAtUnixNano() => $_has(1);
  @$pb.TagNumber(2)
  void clearExpiresAtUnixNano() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get lanPin => $_getSZ(2);
  @$pb.TagNumber(3)
  set lanPin($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasLanPin() => $_has(2);
  @$pb.TagNumber(3)
  void clearLanPin() => $_clearField(3);
}

class AssistCodeCancelCommand extends $pb.GeneratedMessage {
  factory AssistCodeCancelCommand({
    $core.String? assistCode,
  }) {
    final result = AssistCodeCancelCommand._();
    if (assistCode != null) result.assistCode = assistCode;
    return result;
  }

  AssistCodeCancelCommand._();

  factory AssistCodeCancelCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AssistCodeCancelCommand()..mergeFromBuffer(data, registry);
  factory AssistCodeCancelCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AssistCodeCancelCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AssistCodeCancelCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: AssistCodeCancelCommand.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'assistCode')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AssistCodeCancelCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AssistCodeCancelCommand copyWith(
          void Function(AssistCodeCancelCommand) updates) =>
      super.copyWith((message) => updates(message as AssistCodeCancelCommand))
          as AssistCodeCancelCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AssistCodeCancelCommand() / AssistCodeCancelCommand.new instead')
  static AssistCodeCancelCommand create() => AssistCodeCancelCommand._();
  static $pb.GeneratedMessage $_createMessage() => AssistCodeCancelCommand._();
  @$core.override
  AssistCodeCancelCommand createEmptyInstance() => AssistCodeCancelCommand._();
  @$core.pragma('dart2js:noInline')
  static AssistCodeCancelCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AssistCodeCancelCommand>(
          AssistCodeCancelCommand.$_createMessage);
  static AssistCodeCancelCommand? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get assistCode => $_getSZ(0);
  @$pb.TagNumber(1)
  set assistCode($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasAssistCode() => $_has(0);
  @$pb.TagNumber(1)
  void clearAssistCode() => $_clearField(1);
}

class AssistCodeCancelResult extends $pb.GeneratedMessage {
  factory AssistCodeCancelResult() => AssistCodeCancelResult._();

  AssistCodeCancelResult._();

  factory AssistCodeCancelResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AssistCodeCancelResult()..mergeFromBuffer(data, registry);
  factory AssistCodeCancelResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AssistCodeCancelResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AssistCodeCancelResult',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: AssistCodeCancelResult.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AssistCodeCancelResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AssistCodeCancelResult copyWith(
          void Function(AssistCodeCancelResult) updates) =>
      super.copyWith((message) => updates(message as AssistCodeCancelResult))
          as AssistCodeCancelResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AssistCodeCancelResult() / AssistCodeCancelResult.new instead')
  static AssistCodeCancelResult create() => AssistCodeCancelResult._();
  static $pb.GeneratedMessage $_createMessage() => AssistCodeCancelResult._();
  @$core.override
  AssistCodeCancelResult createEmptyInstance() => AssistCodeCancelResult._();
  @$core.pragma('dart2js:noInline')
  static AssistCodeCancelResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AssistCodeCancelResult>(
          AssistCodeCancelResult.$_createMessage);
  static AssistCodeCancelResult? _defaultInstance;
}

class AssistConsentRequestView extends $pb.GeneratedMessage {
  factory AssistConsentRequestView({
    $core.String? requestId,
    $core.String? assistCode,
    $core.String? clientLabel,
    $core.String? subjectKeyFingerprint,
    $0.AccessLevel? requestedLevel,
    $fixnum.Int64? expiresAtUnixNano,
  }) {
    final result = AssistConsentRequestView._();
    if (requestId != null) result.requestId = requestId;
    if (assistCode != null) result.assistCode = assistCode;
    if (clientLabel != null) result.clientLabel = clientLabel;
    if (subjectKeyFingerprint != null)
      result.subjectKeyFingerprint = subjectKeyFingerprint;
    if (requestedLevel != null) result.requestedLevel = requestedLevel;
    if (expiresAtUnixNano != null) result.expiresAtUnixNano = expiresAtUnixNano;
    return result;
  }

  AssistConsentRequestView._();

  factory AssistConsentRequestView.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AssistConsentRequestView()..mergeFromBuffer(data, registry);
  factory AssistConsentRequestView.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AssistConsentRequestView()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AssistConsentRequestView',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: AssistConsentRequestView.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOS(2, _omitFieldNames ? '' : 'assistCode')
    ..aOS(3, _omitFieldNames ? '' : 'clientLabel')
    ..aOS(4, _omitFieldNames ? '' : 'subjectKeyFingerprint')
    ..aE<$0.AccessLevel>(5, _omitFieldNames ? '' : 'requestedLevel',
        enumValues: $0.AccessLevel.values)
    ..aInt64(6, _omitFieldNames ? '' : 'expiresAtUnixNano')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AssistConsentRequestView clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AssistConsentRequestView copyWith(
          void Function(AssistConsentRequestView) updates) =>
      super.copyWith((message) => updates(message as AssistConsentRequestView))
          as AssistConsentRequestView;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AssistConsentRequestView() / AssistConsentRequestView.new instead')
  static AssistConsentRequestView create() => AssistConsentRequestView._();
  static $pb.GeneratedMessage $_createMessage() => AssistConsentRequestView._();
  @$core.override
  AssistConsentRequestView createEmptyInstance() =>
      AssistConsentRequestView._();
  @$core.pragma('dart2js:noInline')
  static AssistConsentRequestView getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AssistConsentRequestView>(
          AssistConsentRequestView.$_createMessage);
  static AssistConsentRequestView? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get assistCode => $_getSZ(1);
  @$pb.TagNumber(2)
  set assistCode($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasAssistCode() => $_has(1);
  @$pb.TagNumber(2)
  void clearAssistCode() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get clientLabel => $_getSZ(2);
  @$pb.TagNumber(3)
  set clientLabel($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasClientLabel() => $_has(2);
  @$pb.TagNumber(3)
  void clearClientLabel() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get subjectKeyFingerprint => $_getSZ(3);
  @$pb.TagNumber(4)
  set subjectKeyFingerprint($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasSubjectKeyFingerprint() => $_has(3);
  @$pb.TagNumber(4)
  void clearSubjectKeyFingerprint() => $_clearField(4);

  @$pb.TagNumber(5)
  $0.AccessLevel get requestedLevel => $_getN(4);
  @$pb.TagNumber(5)
  set requestedLevel($0.AccessLevel value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasRequestedLevel() => $_has(4);
  @$pb.TagNumber(5)
  void clearRequestedLevel() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get expiresAtUnixNano => $_getI64(5);
  @$pb.TagNumber(6)
  set expiresAtUnixNano($fixnum.Int64 value) => $_setInt64(5, value);
  @$pb.TagNumber(6)
  $core.bool hasExpiresAtUnixNano() => $_has(5);
  @$pb.TagNumber(6)
  void clearExpiresAtUnixNano() => $_clearField(6);
}

class AssistConsentListCommand extends $pb.GeneratedMessage {
  factory AssistConsentListCommand() => AssistConsentListCommand._();

  AssistConsentListCommand._();

  factory AssistConsentListCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AssistConsentListCommand()..mergeFromBuffer(data, registry);
  factory AssistConsentListCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AssistConsentListCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AssistConsentListCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: AssistConsentListCommand.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AssistConsentListCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AssistConsentListCommand copyWith(
          void Function(AssistConsentListCommand) updates) =>
      super.copyWith((message) => updates(message as AssistConsentListCommand))
          as AssistConsentListCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AssistConsentListCommand() / AssistConsentListCommand.new instead')
  static AssistConsentListCommand create() => AssistConsentListCommand._();
  static $pb.GeneratedMessage $_createMessage() => AssistConsentListCommand._();
  @$core.override
  AssistConsentListCommand createEmptyInstance() =>
      AssistConsentListCommand._();
  @$core.pragma('dart2js:noInline')
  static AssistConsentListCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AssistConsentListCommand>(
          AssistConsentListCommand.$_createMessage);
  static AssistConsentListCommand? _defaultInstance;
}

class AssistConsentListResult extends $pb.GeneratedMessage {
  factory AssistConsentListResult({
    $core.Iterable<AssistConsentRequestView>? requests,
  }) {
    final result = AssistConsentListResult._();
    if (requests != null) result.requests.addAll(requests);
    return result;
  }

  AssistConsentListResult._();

  factory AssistConsentListResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AssistConsentListResult()..mergeFromBuffer(data, registry);
  factory AssistConsentListResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AssistConsentListResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AssistConsentListResult',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: AssistConsentListResult.$_createMessage)
    ..pPM<AssistConsentRequestView>(1, _omitFieldNames ? '' : 'requests',
        subBuilder: AssistConsentRequestView.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AssistConsentListResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AssistConsentListResult copyWith(
          void Function(AssistConsentListResult) updates) =>
      super.copyWith((message) => updates(message as AssistConsentListResult))
          as AssistConsentListResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AssistConsentListResult() / AssistConsentListResult.new instead')
  static AssistConsentListResult create() => AssistConsentListResult._();
  static $pb.GeneratedMessage $_createMessage() => AssistConsentListResult._();
  @$core.override
  AssistConsentListResult createEmptyInstance() => AssistConsentListResult._();
  @$core.pragma('dart2js:noInline')
  static AssistConsentListResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AssistConsentListResult>(
          AssistConsentListResult.$_createMessage);
  static AssistConsentListResult? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<AssistConsentRequestView> get requests => $_getList(0);
}

class AssistConsentDecideCommand extends $pb.GeneratedMessage {
  factory AssistConsentDecideCommand({
    $core.String? requestId,
    $core.bool? allow,
    $0.AccessLevel? grantedLevel,
  }) {
    final result = AssistConsentDecideCommand._();
    if (requestId != null) result.requestId = requestId;
    if (allow != null) result.allow = allow;
    if (grantedLevel != null) result.grantedLevel = grantedLevel;
    return result;
  }

  AssistConsentDecideCommand._();

  factory AssistConsentDecideCommand.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AssistConsentDecideCommand()..mergeFromBuffer(data, registry);
  factory AssistConsentDecideCommand.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AssistConsentDecideCommand()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AssistConsentDecideCommand',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: AssistConsentDecideCommand.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'requestId')
    ..aOB(2, _omitFieldNames ? '' : 'allow')
    ..aE<$0.AccessLevel>(3, _omitFieldNames ? '' : 'grantedLevel',
        enumValues: $0.AccessLevel.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AssistConsentDecideCommand clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AssistConsentDecideCommand copyWith(
          void Function(AssistConsentDecideCommand) updates) =>
      super.copyWith(
              (message) => updates(message as AssistConsentDecideCommand))
          as AssistConsentDecideCommand;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AssistConsentDecideCommand() / AssistConsentDecideCommand.new instead')
  static AssistConsentDecideCommand create() => AssistConsentDecideCommand._();
  static $pb.GeneratedMessage $_createMessage() =>
      AssistConsentDecideCommand._();
  @$core.override
  AssistConsentDecideCommand createEmptyInstance() =>
      AssistConsentDecideCommand._();
  @$core.pragma('dart2js:noInline')
  static AssistConsentDecideCommand getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AssistConsentDecideCommand>(
          AssistConsentDecideCommand.$_createMessage);
  static AssistConsentDecideCommand? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get requestId => $_getSZ(0);
  @$pb.TagNumber(1)
  set requestId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRequestId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRequestId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get allow => $_getBF(1);
  @$pb.TagNumber(2)
  set allow($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasAllow() => $_has(1);
  @$pb.TagNumber(2)
  void clearAllow() => $_clearField(2);

  @$pb.TagNumber(3)
  $0.AccessLevel get grantedLevel => $_getN(2);
  @$pb.TagNumber(3)
  set grantedLevel($0.AccessLevel value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasGrantedLevel() => $_has(2);
  @$pb.TagNumber(3)
  void clearGrantedLevel() => $_clearField(3);
}

class AssistConsentDecideResult extends $pb.GeneratedMessage {
  factory AssistConsentDecideResult({
    $core.bool? accepted,
  }) {
    final result = AssistConsentDecideResult._();
    if (accepted != null) result.accepted = accepted;
    return result;
  }

  AssistConsentDecideResult._();

  factory AssistConsentDecideResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AssistConsentDecideResult()..mergeFromBuffer(data, registry);
  factory AssistConsentDecideResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AssistConsentDecideResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AssistConsentDecideResult',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: AssistConsentDecideResult.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'accepted')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AssistConsentDecideResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AssistConsentDecideResult copyWith(
          void Function(AssistConsentDecideResult) updates) =>
      super.copyWith((message) => updates(message as AssistConsentDecideResult))
          as AssistConsentDecideResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AssistConsentDecideResult() / AssistConsentDecideResult.new instead')
  static AssistConsentDecideResult create() => AssistConsentDecideResult._();
  static $pb.GeneratedMessage $_createMessage() =>
      AssistConsentDecideResult._();
  @$core.override
  AssistConsentDecideResult createEmptyInstance() =>
      AssistConsentDecideResult._();
  @$core.pragma('dart2js:noInline')
  static AssistConsentDecideResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AssistConsentDecideResult>(
          AssistConsentDecideResult.$_createMessage);
  static AssistConsentDecideResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get accepted => $_getBF(0);
  @$pb.TagNumber(1)
  set accepted($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasAccepted() => $_has(0);
  @$pb.TagNumber(1)
  void clearAccepted() => $_clearField(1);
}

class RemoteCloudStatusResult extends $pb.GeneratedMessage {
  factory RemoteCloudStatusResult({
    $core.bool? enrolled,
    $core.bool? enabled,
    $core.bool? running,
    $core.String? state,
    $core.String? detail,
    $core.String? daemonId,
    $core.String? accountId,
    $core.String? edgeId,
    $core.String? edgeName,
    $core.String? edgeRegion,
    $core.String? publicEndpoint,
    $core.String? serverName,
    $core.String? lifecycleState,
    $fixnum.Int64? lifecycleRevision,
    $core.bool? ready,
    $core.int? activeSessions,
    $fixnum.Int64? enrolledAtUnixNano,
    $fixnum.Int64? updatedAtUnixNano,
    $core.String? recordPath,
    $core.String? disabledPath,
  }) {
    final result = RemoteCloudStatusResult._();
    if (enrolled != null) result.enrolled = enrolled;
    if (enabled != null) result.enabled = enabled;
    if (running != null) result.running = running;
    if (state != null) result.state = state;
    if (detail != null) result.detail = detail;
    if (daemonId != null) result.daemonId = daemonId;
    if (accountId != null) result.accountId = accountId;
    if (edgeId != null) result.edgeId = edgeId;
    if (edgeName != null) result.edgeName = edgeName;
    if (edgeRegion != null) result.edgeRegion = edgeRegion;
    if (publicEndpoint != null) result.publicEndpoint = publicEndpoint;
    if (serverName != null) result.serverName = serverName;
    if (lifecycleState != null) result.lifecycleState = lifecycleState;
    if (lifecycleRevision != null) result.lifecycleRevision = lifecycleRevision;
    if (ready != null) result.ready = ready;
    if (activeSessions != null) result.activeSessions = activeSessions;
    if (enrolledAtUnixNano != null)
      result.enrolledAtUnixNano = enrolledAtUnixNano;
    if (updatedAtUnixNano != null) result.updatedAtUnixNano = updatedAtUnixNano;
    if (recordPath != null) result.recordPath = recordPath;
    if (disabledPath != null) result.disabledPath = disabledPath;
    return result;
  }

  RemoteCloudStatusResult._();

  factory RemoteCloudStatusResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteCloudStatusResult()..mergeFromBuffer(data, registry);
  factory RemoteCloudStatusResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteCloudStatusResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RemoteCloudStatusResult',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: RemoteCloudStatusResult.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'enrolled')
    ..aOB(2, _omitFieldNames ? '' : 'enabled')
    ..aOB(3, _omitFieldNames ? '' : 'running')
    ..aOS(4, _omitFieldNames ? '' : 'state')
    ..aOS(5, _omitFieldNames ? '' : 'detail')
    ..aOS(6, _omitFieldNames ? '' : 'daemonId')
    ..aOS(7, _omitFieldNames ? '' : 'accountId')
    ..aOS(8, _omitFieldNames ? '' : 'edgeId')
    ..aOS(9, _omitFieldNames ? '' : 'edgeName')
    ..aOS(10, _omitFieldNames ? '' : 'edgeRegion')
    ..aOS(11, _omitFieldNames ? '' : 'publicEndpoint')
    ..aOS(12, _omitFieldNames ? '' : 'serverName')
    ..aOS(13, _omitFieldNames ? '' : 'lifecycleState')
    ..a<$fixnum.Int64>(
        14, _omitFieldNames ? '' : 'lifecycleRevision', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(15, _omitFieldNames ? '' : 'ready')
    ..aI(16, _omitFieldNames ? '' : 'activeSessions')
    ..aInt64(17, _omitFieldNames ? '' : 'enrolledAtUnixNano')
    ..aInt64(18, _omitFieldNames ? '' : 'updatedAtUnixNano')
    ..aOS(19, _omitFieldNames ? '' : 'recordPath')
    ..aOS(20, _omitFieldNames ? '' : 'disabledPath')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteCloudStatusResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteCloudStatusResult copyWith(
          void Function(RemoteCloudStatusResult) updates) =>
      super.copyWith((message) => updates(message as RemoteCloudStatusResult))
          as RemoteCloudStatusResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RemoteCloudStatusResult() / RemoteCloudStatusResult.new instead')
  static RemoteCloudStatusResult create() => RemoteCloudStatusResult._();
  static $pb.GeneratedMessage $_createMessage() => RemoteCloudStatusResult._();
  @$core.override
  RemoteCloudStatusResult createEmptyInstance() => RemoteCloudStatusResult._();
  @$core.pragma('dart2js:noInline')
  static RemoteCloudStatusResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RemoteCloudStatusResult>(
          RemoteCloudStatusResult.$_createMessage);
  static RemoteCloudStatusResult? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get enrolled => $_getBF(0);
  @$pb.TagNumber(1)
  set enrolled($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasEnrolled() => $_has(0);
  @$pb.TagNumber(1)
  void clearEnrolled() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get enabled => $_getBF(1);
  @$pb.TagNumber(2)
  set enabled($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasEnabled() => $_has(1);
  @$pb.TagNumber(2)
  void clearEnabled() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get running => $_getBF(2);
  @$pb.TagNumber(3)
  set running($core.bool value) => $_setBool(2, value);
  @$pb.TagNumber(3)
  $core.bool hasRunning() => $_has(2);
  @$pb.TagNumber(3)
  void clearRunning() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get state => $_getSZ(3);
  @$pb.TagNumber(4)
  set state($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasState() => $_has(3);
  @$pb.TagNumber(4)
  void clearState() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get detail => $_getSZ(4);
  @$pb.TagNumber(5)
  set detail($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasDetail() => $_has(4);
  @$pb.TagNumber(5)
  void clearDetail() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get daemonId => $_getSZ(5);
  @$pb.TagNumber(6)
  set daemonId($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasDaemonId() => $_has(5);
  @$pb.TagNumber(6)
  void clearDaemonId() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get accountId => $_getSZ(6);
  @$pb.TagNumber(7)
  set accountId($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasAccountId() => $_has(6);
  @$pb.TagNumber(7)
  void clearAccountId() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get edgeId => $_getSZ(7);
  @$pb.TagNumber(8)
  set edgeId($core.String value) => $_setString(7, value);
  @$pb.TagNumber(8)
  $core.bool hasEdgeId() => $_has(7);
  @$pb.TagNumber(8)
  void clearEdgeId() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.String get edgeName => $_getSZ(8);
  @$pb.TagNumber(9)
  set edgeName($core.String value) => $_setString(8, value);
  @$pb.TagNumber(9)
  $core.bool hasEdgeName() => $_has(8);
  @$pb.TagNumber(9)
  void clearEdgeName() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.String get edgeRegion => $_getSZ(9);
  @$pb.TagNumber(10)
  set edgeRegion($core.String value) => $_setString(9, value);
  @$pb.TagNumber(10)
  $core.bool hasEdgeRegion() => $_has(9);
  @$pb.TagNumber(10)
  void clearEdgeRegion() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.String get publicEndpoint => $_getSZ(10);
  @$pb.TagNumber(11)
  set publicEndpoint($core.String value) => $_setString(10, value);
  @$pb.TagNumber(11)
  $core.bool hasPublicEndpoint() => $_has(10);
  @$pb.TagNumber(11)
  void clearPublicEndpoint() => $_clearField(11);

  @$pb.TagNumber(12)
  $core.String get serverName => $_getSZ(11);
  @$pb.TagNumber(12)
  set serverName($core.String value) => $_setString(11, value);
  @$pb.TagNumber(12)
  $core.bool hasServerName() => $_has(11);
  @$pb.TagNumber(12)
  void clearServerName() => $_clearField(12);

  @$pb.TagNumber(13)
  $core.String get lifecycleState => $_getSZ(12);
  @$pb.TagNumber(13)
  set lifecycleState($core.String value) => $_setString(12, value);
  @$pb.TagNumber(13)
  $core.bool hasLifecycleState() => $_has(12);
  @$pb.TagNumber(13)
  void clearLifecycleState() => $_clearField(13);

  @$pb.TagNumber(14)
  $fixnum.Int64 get lifecycleRevision => $_getI64(13);
  @$pb.TagNumber(14)
  set lifecycleRevision($fixnum.Int64 value) => $_setInt64(13, value);
  @$pb.TagNumber(14)
  $core.bool hasLifecycleRevision() => $_has(13);
  @$pb.TagNumber(14)
  void clearLifecycleRevision() => $_clearField(14);

  @$pb.TagNumber(15)
  $core.bool get ready => $_getBF(14);
  @$pb.TagNumber(15)
  set ready($core.bool value) => $_setBool(14, value);
  @$pb.TagNumber(15)
  $core.bool hasReady() => $_has(14);
  @$pb.TagNumber(15)
  void clearReady() => $_clearField(15);

  @$pb.TagNumber(16)
  $core.int get activeSessions => $_getIZ(15);
  @$pb.TagNumber(16)
  set activeSessions($core.int value) => $_setSignedInt32(15, value);
  @$pb.TagNumber(16)
  $core.bool hasActiveSessions() => $_has(15);
  @$pb.TagNumber(16)
  void clearActiveSessions() => $_clearField(16);

  @$pb.TagNumber(17)
  $fixnum.Int64 get enrolledAtUnixNano => $_getI64(16);
  @$pb.TagNumber(17)
  set enrolledAtUnixNano($fixnum.Int64 value) => $_setInt64(16, value);
  @$pb.TagNumber(17)
  $core.bool hasEnrolledAtUnixNano() => $_has(16);
  @$pb.TagNumber(17)
  void clearEnrolledAtUnixNano() => $_clearField(17);

  @$pb.TagNumber(18)
  $fixnum.Int64 get updatedAtUnixNano => $_getI64(17);
  @$pb.TagNumber(18)
  set updatedAtUnixNano($fixnum.Int64 value) => $_setInt64(17, value);
  @$pb.TagNumber(18)
  $core.bool hasUpdatedAtUnixNano() => $_has(17);
  @$pb.TagNumber(18)
  void clearUpdatedAtUnixNano() => $_clearField(18);

  @$pb.TagNumber(19)
  $core.String get recordPath => $_getSZ(18);
  @$pb.TagNumber(19)
  set recordPath($core.String value) => $_setString(18, value);
  @$pb.TagNumber(19)
  $core.bool hasRecordPath() => $_has(18);
  @$pb.TagNumber(19)
  void clearRecordPath() => $_clearField(19);

  @$pb.TagNumber(20)
  $core.String get disabledPath => $_getSZ(19);
  @$pb.TagNumber(20)
  set disabledPath($core.String value) => $_setString(19, value);
  @$pb.TagNumber(20)
  $core.bool hasDisabledPath() => $_has(19);
  @$pb.TagNumber(20)
  void clearDisabledPath() => $_clearField(20);
}

class RemoteCloudEdgesResult extends $pb.GeneratedMessage {
  factory RemoteCloudEdgesResult({
    $1.DaemonEdgeSelection? selection,
  }) {
    final result = RemoteCloudEdgesResult._();
    if (selection != null) result.selection = selection;
    return result;
  }

  RemoteCloudEdgesResult._();

  factory RemoteCloudEdgesResult.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteCloudEdgesResult()..mergeFromBuffer(data, registry);
  factory RemoteCloudEdgesResult.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoteCloudEdgesResult()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RemoteCloudEdgesResult',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'anytty.api.v1'),
      createEmptyInstance: RemoteCloudEdgesResult.$_createMessage)
    ..aOM<$1.DaemonEdgeSelection>(1, _omitFieldNames ? '' : 'selection',
        subBuilder: $1.DaemonEdgeSelection.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteCloudEdgesResult clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoteCloudEdgesResult copyWith(
          void Function(RemoteCloudEdgesResult) updates) =>
      super.copyWith((message) => updates(message as RemoteCloudEdgesResult))
          as RemoteCloudEdgesResult;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RemoteCloudEdgesResult() / RemoteCloudEdgesResult.new instead')
  static RemoteCloudEdgesResult create() => RemoteCloudEdgesResult._();
  static $pb.GeneratedMessage $_createMessage() => RemoteCloudEdgesResult._();
  @$core.override
  RemoteCloudEdgesResult createEmptyInstance() => RemoteCloudEdgesResult._();
  @$core.pragma('dart2js:noInline')
  static RemoteCloudEdgesResult getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RemoteCloudEdgesResult>(
          RemoteCloudEdgesResult.$_createMessage);
  static RemoteCloudEdgesResult? _defaultInstance;

  @$pb.TagNumber(1)
  $1.DaemonEdgeSelection get selection => $_getN(0);
  @$pb.TagNumber(1)
  set selection($1.DaemonEdgeSelection value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasSelection() => $_has(0);
  @$pb.TagNumber(1)
  void clearSelection() => $_clearField(1);
  @$pb.TagNumber(1)
  $1.DaemonEdgeSelection ensureSelection() => $_ensure(0);
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
