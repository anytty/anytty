// This is a generated file - do not edit.
//
// Generated from cloud/v1/account.proto.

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
    as $0;

import 'account.pbenum.dart';

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

export 'account.pbenum.dart';

/// AccountProfile 是账号持久投影，不包含密码 verifier 或 token secret。
class AccountProfile extends $pb.GeneratedMessage {
  factory AccountProfile({
    $core.String? accountId,
    $core.String? email,
    $core.String? displayName,
    AccountState? state,
    $fixnum.Int64? revision,
    $0.Timestamp? createdAt,
    $0.Timestamp? updatedAt,
    $core.bool? emailVerified,
  }) {
    final result = AccountProfile._();
    if (accountId != null) result.accountId = accountId;
    if (email != null) result.email = email;
    if (displayName != null) result.displayName = displayName;
    if (state != null) result.state = state;
    if (revision != null) result.revision = revision;
    if (createdAt != null) result.createdAt = createdAt;
    if (updatedAt != null) result.updatedAt = updatedAt;
    if (emailVerified != null) result.emailVerified = emailVerified;
    return result;
  }

  AccountProfile._();

  factory AccountProfile.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AccountProfile()..mergeFromBuffer(data, registry);
  factory AccountProfile.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AccountProfile()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AccountProfile',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: AccountProfile.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'accountId')
    ..aOS(2, _omitFieldNames ? '' : 'email')
    ..aOS(3, _omitFieldNames ? '' : 'displayName')
    ..aE<AccountState>(4, _omitFieldNames ? '' : 'state',
        enumValues: AccountState.values)
    ..a<$fixnum.Int64>(
        5, _omitFieldNames ? '' : 'revision', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<$0.Timestamp>(6, _omitFieldNames ? '' : 'createdAt',
        subBuilder: $0.Timestamp.$_createMessage)
    ..aOM<$0.Timestamp>(7, _omitFieldNames ? '' : 'updatedAt',
        subBuilder: $0.Timestamp.$_createMessage)
    ..aOB(8, _omitFieldNames ? '' : 'emailVerified')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AccountProfile clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AccountProfile copyWith(void Function(AccountProfile) updates) =>
      super.copyWith((message) => updates(message as AccountProfile))
          as AccountProfile;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use AccountProfile() / AccountProfile.new instead')
  static AccountProfile create() => AccountProfile._();
  static $pb.GeneratedMessage $_createMessage() => AccountProfile._();
  @$core.override
  AccountProfile createEmptyInstance() => AccountProfile._();
  @$core.pragma('dart2js:noInline')
  static AccountProfile getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<AccountProfile>(
          AccountProfile.$_createMessage);
  static AccountProfile? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get accountId => $_getSZ(0);
  @$pb.TagNumber(1)
  set accountId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasAccountId() => $_has(0);
  @$pb.TagNumber(1)
  void clearAccountId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get email => $_getSZ(1);
  @$pb.TagNumber(2)
  set email($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasEmail() => $_has(1);
  @$pb.TagNumber(2)
  void clearEmail() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get displayName => $_getSZ(2);
  @$pb.TagNumber(3)
  set displayName($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasDisplayName() => $_has(2);
  @$pb.TagNumber(3)
  void clearDisplayName() => $_clearField(3);

  @$pb.TagNumber(4)
  AccountState get state => $_getN(3);
  @$pb.TagNumber(4)
  set state(AccountState value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasState() => $_has(3);
  @$pb.TagNumber(4)
  void clearState() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get revision => $_getI64(4);
  @$pb.TagNumber(5)
  set revision($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasRevision() => $_has(4);
  @$pb.TagNumber(5)
  void clearRevision() => $_clearField(5);

  @$pb.TagNumber(6)
  $0.Timestamp get createdAt => $_getN(5);
  @$pb.TagNumber(6)
  set createdAt($0.Timestamp value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasCreatedAt() => $_has(5);
  @$pb.TagNumber(6)
  void clearCreatedAt() => $_clearField(6);
  @$pb.TagNumber(6)
  $0.Timestamp ensureCreatedAt() => $_ensure(5);

  @$pb.TagNumber(7)
  $0.Timestamp get updatedAt => $_getN(6);
  @$pb.TagNumber(7)
  set updatedAt($0.Timestamp value) => $_setField(7, value);
  @$pb.TagNumber(7)
  $core.bool hasUpdatedAt() => $_has(6);
  @$pb.TagNumber(7)
  void clearUpdatedAt() => $_clearField(7);
  @$pb.TagNumber(7)
  $0.Timestamp ensureUpdatedAt() => $_ensure(6);

  @$pb.TagNumber(8)
  $core.bool get emailVerified => $_getBF(7);
  @$pb.TagNumber(8)
  set emailVerified($core.bool value) => $_setBool(7, value);
  @$pb.TagNumber(8)
  $core.bool hasEmailVerified() => $_has(7);
  @$pb.TagNumber(8)
  void clearEmailVerified() => $_clearField(8);
}

/// AccountTokenCredential 只在登录或轮换 refresh token 时返回原始 token。
class AccountTokenCredential extends $pb.GeneratedMessage {
  factory AccountTokenCredential({
    $core.String? refreshId,
    $core.String? accessToken,
    $core.List<$core.int>? refreshToken,
    $0.Timestamp? accessExpiresAt,
    $0.Timestamp? refreshExpiresAt,
    $core.List<$core.int>? csrfToken,
  }) {
    final result = AccountTokenCredential._();
    if (refreshId != null) result.refreshId = refreshId;
    if (accessToken != null) result.accessToken = accessToken;
    if (refreshToken != null) result.refreshToken = refreshToken;
    if (accessExpiresAt != null) result.accessExpiresAt = accessExpiresAt;
    if (refreshExpiresAt != null) result.refreshExpiresAt = refreshExpiresAt;
    if (csrfToken != null) result.csrfToken = csrfToken;
    return result;
  }

  AccountTokenCredential._();

  factory AccountTokenCredential.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AccountTokenCredential()..mergeFromBuffer(data, registry);
  factory AccountTokenCredential.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AccountTokenCredential()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AccountTokenCredential',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: AccountTokenCredential.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'refreshId')
    ..aOS(2, _omitFieldNames ? '' : 'accessToken')
    ..a<$core.List<$core.int>>(
        3, _omitFieldNames ? '' : 'refreshToken', $pb.PbFieldType.OY)
    ..aOM<$0.Timestamp>(4, _omitFieldNames ? '' : 'accessExpiresAt',
        subBuilder: $0.Timestamp.$_createMessage)
    ..aOM<$0.Timestamp>(5, _omitFieldNames ? '' : 'refreshExpiresAt',
        subBuilder: $0.Timestamp.$_createMessage)
    ..a<$core.List<$core.int>>(
        6, _omitFieldNames ? '' : 'csrfToken', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AccountTokenCredential clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AccountTokenCredential copyWith(
          void Function(AccountTokenCredential) updates) =>
      super.copyWith((message) => updates(message as AccountTokenCredential))
          as AccountTokenCredential;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AccountTokenCredential() / AccountTokenCredential.new instead')
  static AccountTokenCredential create() => AccountTokenCredential._();
  static $pb.GeneratedMessage $_createMessage() => AccountTokenCredential._();
  @$core.override
  AccountTokenCredential createEmptyInstance() => AccountTokenCredential._();
  @$core.pragma('dart2js:noInline')
  static AccountTokenCredential getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AccountTokenCredential>(
          AccountTokenCredential.$_createMessage);
  static AccountTokenCredential? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get refreshId => $_getSZ(0);
  @$pb.TagNumber(1)
  set refreshId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRefreshId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRefreshId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get accessToken => $_getSZ(1);
  @$pb.TagNumber(2)
  set accessToken($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasAccessToken() => $_has(1);
  @$pb.TagNumber(2)
  void clearAccessToken() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.List<$core.int> get refreshToken => $_getN(2);
  @$pb.TagNumber(3)
  set refreshToken($core.List<$core.int> value) => $_setBytes(2, value);
  @$pb.TagNumber(3)
  $core.bool hasRefreshToken() => $_has(2);
  @$pb.TagNumber(3)
  void clearRefreshToken() => $_clearField(3);

  @$pb.TagNumber(4)
  $0.Timestamp get accessExpiresAt => $_getN(3);
  @$pb.TagNumber(4)
  set accessExpiresAt($0.Timestamp value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasAccessExpiresAt() => $_has(3);
  @$pb.TagNumber(4)
  void clearAccessExpiresAt() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.Timestamp ensureAccessExpiresAt() => $_ensure(3);

  @$pb.TagNumber(5)
  $0.Timestamp get refreshExpiresAt => $_getN(4);
  @$pb.TagNumber(5)
  set refreshExpiresAt($0.Timestamp value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasRefreshExpiresAt() => $_has(4);
  @$pb.TagNumber(5)
  void clearRefreshExpiresAt() => $_clearField(5);
  @$pb.TagNumber(5)
  $0.Timestamp ensureRefreshExpiresAt() => $_ensure(4);

  @$pb.TagNumber(6)
  $core.List<$core.int> get csrfToken => $_getN(5);
  @$pb.TagNumber(6)
  set csrfToken($core.List<$core.int> value) => $_setBytes(5, value);
  @$pb.TagNumber(6)
  $core.bool hasCsrfToken() => $_has(5);
  @$pb.TagNumber(6)
  void clearCsrfToken() => $_clearField(6);
}

class LoginAccountRequest extends $pb.GeneratedMessage {
  factory LoginAccountRequest({
    $core.String? login,
    $core.String? password,
  }) {
    final result = LoginAccountRequest._();
    if (login != null) result.login = login;
    if (password != null) result.password = password;
    return result;
  }

  LoginAccountRequest._();

  factory LoginAccountRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LoginAccountRequest()..mergeFromBuffer(data, registry);
  factory LoginAccountRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LoginAccountRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'LoginAccountRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: LoginAccountRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'login')
    ..aOS(2, _omitFieldNames ? '' : 'password')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LoginAccountRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LoginAccountRequest copyWith(void Function(LoginAccountRequest) updates) =>
      super.copyWith((message) => updates(message as LoginAccountRequest))
          as LoginAccountRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use LoginAccountRequest() / LoginAccountRequest.new instead')
  static LoginAccountRequest create() => LoginAccountRequest._();
  static $pb.GeneratedMessage $_createMessage() => LoginAccountRequest._();
  @$core.override
  LoginAccountRequest createEmptyInstance() => LoginAccountRequest._();
  @$core.pragma('dart2js:noInline')
  static LoginAccountRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<LoginAccountRequest>(
          LoginAccountRequest.$_createMessage);
  static LoginAccountRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get login => $_getSZ(0);
  @$pb.TagNumber(1)
  set login($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasLogin() => $_has(0);
  @$pb.TagNumber(1)
  void clearLogin() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get password => $_getSZ(1);
  @$pb.TagNumber(2)
  set password($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPassword() => $_has(1);
  @$pb.TagNumber(2)
  void clearPassword() => $_clearField(2);
}

class LoginAccountResponse extends $pb.GeneratedMessage {
  factory LoginAccountResponse({
    AccountProfile? account,
    $core.Iterable<AccountRole>? roles,
    AccountTokenCredential? credential,
  }) {
    final result = LoginAccountResponse._();
    if (account != null) result.account = account;
    if (roles != null) result.roles.addAll(roles);
    if (credential != null) result.credential = credential;
    return result;
  }

  LoginAccountResponse._();

  factory LoginAccountResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LoginAccountResponse()..mergeFromBuffer(data, registry);
  factory LoginAccountResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LoginAccountResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'LoginAccountResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: LoginAccountResponse.$_createMessage)
    ..aOM<AccountProfile>(1, _omitFieldNames ? '' : 'account',
        subBuilder: AccountProfile.$_createMessage)
    ..pc<AccountRole>(2, _omitFieldNames ? '' : 'roles', $pb.PbFieldType.KE,
        valueOf: AccountRole.valueOf,
        enumValues: AccountRole.values,
        defaultEnumValue: AccountRole.ACCOUNT_ROLE_UNSPECIFIED)
    ..aOM<AccountTokenCredential>(3, _omitFieldNames ? '' : 'credential',
        subBuilder: AccountTokenCredential.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LoginAccountResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LoginAccountResponse copyWith(void Function(LoginAccountResponse) updates) =>
      super.copyWith((message) => updates(message as LoginAccountResponse))
          as LoginAccountResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use LoginAccountResponse() / LoginAccountResponse.new instead')
  static LoginAccountResponse create() => LoginAccountResponse._();
  static $pb.GeneratedMessage $_createMessage() => LoginAccountResponse._();
  @$core.override
  LoginAccountResponse createEmptyInstance() => LoginAccountResponse._();
  @$core.pragma('dart2js:noInline')
  static LoginAccountResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<LoginAccountResponse>(
          LoginAccountResponse.$_createMessage);
  static LoginAccountResponse? _defaultInstance;

  @$pb.TagNumber(1)
  AccountProfile get account => $_getN(0);
  @$pb.TagNumber(1)
  set account(AccountProfile value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasAccount() => $_has(0);
  @$pb.TagNumber(1)
  void clearAccount() => $_clearField(1);
  @$pb.TagNumber(1)
  AccountProfile ensureAccount() => $_ensure(0);

  @$pb.TagNumber(2)
  $pb.PbList<AccountRole> get roles => $_getList(1);

  @$pb.TagNumber(3)
  AccountTokenCredential get credential => $_getN(2);
  @$pb.TagNumber(3)
  set credential(AccountTokenCredential value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasCredential() => $_has(2);
  @$pb.TagNumber(3)
  void clearCredential() => $_clearField(3);
  @$pb.TagNumber(3)
  AccountTokenCredential ensureCredential() => $_ensure(2);
}

class RefreshAccountTokenRequest extends $pb.GeneratedMessage {
  factory RefreshAccountTokenRequest({
    $core.List<$core.int>? refreshToken,
  }) {
    final result = RefreshAccountTokenRequest._();
    if (refreshToken != null) result.refreshToken = refreshToken;
    return result;
  }

  RefreshAccountTokenRequest._();

  factory RefreshAccountTokenRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RefreshAccountTokenRequest()..mergeFromBuffer(data, registry);
  factory RefreshAccountTokenRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RefreshAccountTokenRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RefreshAccountTokenRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: RefreshAccountTokenRequest.$_createMessage)
    ..a<$core.List<$core.int>>(
        1, _omitFieldNames ? '' : 'refreshToken', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RefreshAccountTokenRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RefreshAccountTokenRequest copyWith(
          void Function(RefreshAccountTokenRequest) updates) =>
      super.copyWith(
              (message) => updates(message as RefreshAccountTokenRequest))
          as RefreshAccountTokenRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RefreshAccountTokenRequest() / RefreshAccountTokenRequest.new instead')
  static RefreshAccountTokenRequest create() => RefreshAccountTokenRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      RefreshAccountTokenRequest._();
  @$core.override
  RefreshAccountTokenRequest createEmptyInstance() =>
      RefreshAccountTokenRequest._();
  @$core.pragma('dart2js:noInline')
  static RefreshAccountTokenRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RefreshAccountTokenRequest>(
          RefreshAccountTokenRequest.$_createMessage);
  static RefreshAccountTokenRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.List<$core.int> get refreshToken => $_getN(0);
  @$pb.TagNumber(1)
  set refreshToken($core.List<$core.int> value) => $_setBytes(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRefreshToken() => $_has(0);
  @$pb.TagNumber(1)
  void clearRefreshToken() => $_clearField(1);
}

class RefreshAccountTokenResponse extends $pb.GeneratedMessage {
  factory RefreshAccountTokenResponse({
    AccountProfile? account,
    $core.Iterable<AccountRole>? roles,
    AccountTokenCredential? credential,
  }) {
    final result = RefreshAccountTokenResponse._();
    if (account != null) result.account = account;
    if (roles != null) result.roles.addAll(roles);
    if (credential != null) result.credential = credential;
    return result;
  }

  RefreshAccountTokenResponse._();

  factory RefreshAccountTokenResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RefreshAccountTokenResponse()..mergeFromBuffer(data, registry);
  factory RefreshAccountTokenResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RefreshAccountTokenResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RefreshAccountTokenResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: RefreshAccountTokenResponse.$_createMessage)
    ..aOM<AccountProfile>(1, _omitFieldNames ? '' : 'account',
        subBuilder: AccountProfile.$_createMessage)
    ..pc<AccountRole>(2, _omitFieldNames ? '' : 'roles', $pb.PbFieldType.KE,
        valueOf: AccountRole.valueOf,
        enumValues: AccountRole.values,
        defaultEnumValue: AccountRole.ACCOUNT_ROLE_UNSPECIFIED)
    ..aOM<AccountTokenCredential>(3, _omitFieldNames ? '' : 'credential',
        subBuilder: AccountTokenCredential.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RefreshAccountTokenResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RefreshAccountTokenResponse copyWith(
          void Function(RefreshAccountTokenResponse) updates) =>
      super.copyWith(
              (message) => updates(message as RefreshAccountTokenResponse))
          as RefreshAccountTokenResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RefreshAccountTokenResponse() / RefreshAccountTokenResponse.new instead')
  static RefreshAccountTokenResponse create() =>
      RefreshAccountTokenResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      RefreshAccountTokenResponse._();
  @$core.override
  RefreshAccountTokenResponse createEmptyInstance() =>
      RefreshAccountTokenResponse._();
  @$core.pragma('dart2js:noInline')
  static RefreshAccountTokenResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RefreshAccountTokenResponse>(
          RefreshAccountTokenResponse.$_createMessage);
  static RefreshAccountTokenResponse? _defaultInstance;

  @$pb.TagNumber(1)
  AccountProfile get account => $_getN(0);
  @$pb.TagNumber(1)
  set account(AccountProfile value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasAccount() => $_has(0);
  @$pb.TagNumber(1)
  void clearAccount() => $_clearField(1);
  @$pb.TagNumber(1)
  AccountProfile ensureAccount() => $_ensure(0);

  @$pb.TagNumber(2)
  $pb.PbList<AccountRole> get roles => $_getList(1);

  @$pb.TagNumber(3)
  AccountTokenCredential get credential => $_getN(2);
  @$pb.TagNumber(3)
  set credential(AccountTokenCredential value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasCredential() => $_has(2);
  @$pb.TagNumber(3)
  void clearCredential() => $_clearField(3);
  @$pb.TagNumber(3)
  AccountTokenCredential ensureCredential() => $_ensure(2);
}

class LogoutAccountRequest extends $pb.GeneratedMessage {
  factory LogoutAccountRequest({
    $core.bool? allRefreshTokens,
  }) {
    final result = LogoutAccountRequest._();
    if (allRefreshTokens != null) result.allRefreshTokens = allRefreshTokens;
    return result;
  }

  LogoutAccountRequest._();

  factory LogoutAccountRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LogoutAccountRequest()..mergeFromBuffer(data, registry);
  factory LogoutAccountRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LogoutAccountRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'LogoutAccountRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: LogoutAccountRequest.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'allRefreshTokens')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LogoutAccountRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LogoutAccountRequest copyWith(void Function(LogoutAccountRequest) updates) =>
      super.copyWith((message) => updates(message as LogoutAccountRequest))
          as LogoutAccountRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use LogoutAccountRequest() / LogoutAccountRequest.new instead')
  static LogoutAccountRequest create() => LogoutAccountRequest._();
  static $pb.GeneratedMessage $_createMessage() => LogoutAccountRequest._();
  @$core.override
  LogoutAccountRequest createEmptyInstance() => LogoutAccountRequest._();
  @$core.pragma('dart2js:noInline')
  static LogoutAccountRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<LogoutAccountRequest>(
          LogoutAccountRequest.$_createMessage);
  static LogoutAccountRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get allRefreshTokens => $_getBF(0);
  @$pb.TagNumber(1)
  set allRefreshTokens($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasAllRefreshTokens() => $_has(0);
  @$pb.TagNumber(1)
  void clearAllRefreshTokens() => $_clearField(1);
}

class LogoutAccountResponse extends $pb.GeneratedMessage {
  factory LogoutAccountResponse() => LogoutAccountResponse._();

  LogoutAccountResponse._();

  factory LogoutAccountResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LogoutAccountResponse()..mergeFromBuffer(data, registry);
  factory LogoutAccountResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LogoutAccountResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'LogoutAccountResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: LogoutAccountResponse.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LogoutAccountResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LogoutAccountResponse copyWith(
          void Function(LogoutAccountResponse) updates) =>
      super.copyWith((message) => updates(message as LogoutAccountResponse))
          as LogoutAccountResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use LogoutAccountResponse() / LogoutAccountResponse.new instead')
  static LogoutAccountResponse create() => LogoutAccountResponse._();
  static $pb.GeneratedMessage $_createMessage() => LogoutAccountResponse._();
  @$core.override
  LogoutAccountResponse createEmptyInstance() => LogoutAccountResponse._();
  @$core.pragma('dart2js:noInline')
  static LogoutAccountResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<LogoutAccountResponse>(
          LogoutAccountResponse.$_createMessage);
  static LogoutAccountResponse? _defaultInstance;
}

class GetCurrentAccountRequest extends $pb.GeneratedMessage {
  factory GetCurrentAccountRequest() => GetCurrentAccountRequest._();

  GetCurrentAccountRequest._();

  factory GetCurrentAccountRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetCurrentAccountRequest()..mergeFromBuffer(data, registry);
  factory GetCurrentAccountRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetCurrentAccountRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetCurrentAccountRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: GetCurrentAccountRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetCurrentAccountRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetCurrentAccountRequest copyWith(
          void Function(GetCurrentAccountRequest) updates) =>
      super.copyWith((message) => updates(message as GetCurrentAccountRequest))
          as GetCurrentAccountRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetCurrentAccountRequest() / GetCurrentAccountRequest.new instead')
  static GetCurrentAccountRequest create() => GetCurrentAccountRequest._();
  static $pb.GeneratedMessage $_createMessage() => GetCurrentAccountRequest._();
  @$core.override
  GetCurrentAccountRequest createEmptyInstance() =>
      GetCurrentAccountRequest._();
  @$core.pragma('dart2js:noInline')
  static GetCurrentAccountRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetCurrentAccountRequest>(
          GetCurrentAccountRequest.$_createMessage);
  static GetCurrentAccountRequest? _defaultInstance;
}

class GetCurrentAccountResponse extends $pb.GeneratedMessage {
  factory GetCurrentAccountResponse({
    AccountProfile? account,
    $core.Iterable<AccountRole>? roles,
  }) {
    final result = GetCurrentAccountResponse._();
    if (account != null) result.account = account;
    if (roles != null) result.roles.addAll(roles);
    return result;
  }

  GetCurrentAccountResponse._();

  factory GetCurrentAccountResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetCurrentAccountResponse()..mergeFromBuffer(data, registry);
  factory GetCurrentAccountResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetCurrentAccountResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetCurrentAccountResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: GetCurrentAccountResponse.$_createMessage)
    ..aOM<AccountProfile>(1, _omitFieldNames ? '' : 'account',
        subBuilder: AccountProfile.$_createMessage)
    ..pc<AccountRole>(2, _omitFieldNames ? '' : 'roles', $pb.PbFieldType.KE,
        valueOf: AccountRole.valueOf,
        enumValues: AccountRole.values,
        defaultEnumValue: AccountRole.ACCOUNT_ROLE_UNSPECIFIED)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetCurrentAccountResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetCurrentAccountResponse copyWith(
          void Function(GetCurrentAccountResponse) updates) =>
      super.copyWith((message) => updates(message as GetCurrentAccountResponse))
          as GetCurrentAccountResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use GetCurrentAccountResponse() / GetCurrentAccountResponse.new instead')
  static GetCurrentAccountResponse create() => GetCurrentAccountResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      GetCurrentAccountResponse._();
  @$core.override
  GetCurrentAccountResponse createEmptyInstance() =>
      GetCurrentAccountResponse._();
  @$core.pragma('dart2js:noInline')
  static GetCurrentAccountResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetCurrentAccountResponse>(
          GetCurrentAccountResponse.$_createMessage);
  static GetCurrentAccountResponse? _defaultInstance;

  @$pb.TagNumber(1)
  AccountProfile get account => $_getN(0);
  @$pb.TagNumber(1)
  set account(AccountProfile value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasAccount() => $_has(0);
  @$pb.TagNumber(1)
  void clearAccount() => $_clearField(1);
  @$pb.TagNumber(1)
  AccountProfile ensureAccount() => $_ensure(0);

  @$pb.TagNumber(2)
  $pb.PbList<AccountRole> get roles => $_getList(1);
}

/// AccountRefreshTokenProjection 是用户可见的持久登录凭据元数据，不包含 token 摘要或原始值。
class AccountRefreshTokenProjection extends $pb.GeneratedMessage {
  factory AccountRefreshTokenProjection({
    $core.String? refreshId,
    $core.bool? current,
    $0.Timestamp? createdAt,
    $0.Timestamp? expiresAt,
    $fixnum.Int64? revision,
  }) {
    final result = AccountRefreshTokenProjection._();
    if (refreshId != null) result.refreshId = refreshId;
    if (current != null) result.current = current;
    if (createdAt != null) result.createdAt = createdAt;
    if (expiresAt != null) result.expiresAt = expiresAt;
    if (revision != null) result.revision = revision;
    return result;
  }

  AccountRefreshTokenProjection._();

  factory AccountRefreshTokenProjection.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AccountRefreshTokenProjection()..mergeFromBuffer(data, registry);
  factory AccountRefreshTokenProjection.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AccountRefreshTokenProjection()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AccountRefreshTokenProjection',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: AccountRefreshTokenProjection.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'refreshId')
    ..aOB(2, _omitFieldNames ? '' : 'current')
    ..aOM<$0.Timestamp>(3, _omitFieldNames ? '' : 'createdAt',
        subBuilder: $0.Timestamp.$_createMessage)
    ..aOM<$0.Timestamp>(4, _omitFieldNames ? '' : 'expiresAt',
        subBuilder: $0.Timestamp.$_createMessage)
    ..a<$fixnum.Int64>(
        6, _omitFieldNames ? '' : 'revision', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AccountRefreshTokenProjection clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AccountRefreshTokenProjection copyWith(
          void Function(AccountRefreshTokenProjection) updates) =>
      super.copyWith(
              (message) => updates(message as AccountRefreshTokenProjection))
          as AccountRefreshTokenProjection;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AccountRefreshTokenProjection() / AccountRefreshTokenProjection.new instead')
  static AccountRefreshTokenProjection create() =>
      AccountRefreshTokenProjection._();
  static $pb.GeneratedMessage $_createMessage() =>
      AccountRefreshTokenProjection._();
  @$core.override
  AccountRefreshTokenProjection createEmptyInstance() =>
      AccountRefreshTokenProjection._();
  @$core.pragma('dart2js:noInline')
  static AccountRefreshTokenProjection getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AccountRefreshTokenProjection>(
          AccountRefreshTokenProjection.$_createMessage);
  static AccountRefreshTokenProjection? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get refreshId => $_getSZ(0);
  @$pb.TagNumber(1)
  set refreshId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRefreshId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRefreshId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get current => $_getBF(1);
  @$pb.TagNumber(2)
  set current($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasCurrent() => $_has(1);
  @$pb.TagNumber(2)
  void clearCurrent() => $_clearField(2);

  @$pb.TagNumber(3)
  $0.Timestamp get createdAt => $_getN(2);
  @$pb.TagNumber(3)
  set createdAt($0.Timestamp value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasCreatedAt() => $_has(2);
  @$pb.TagNumber(3)
  void clearCreatedAt() => $_clearField(3);
  @$pb.TagNumber(3)
  $0.Timestamp ensureCreatedAt() => $_ensure(2);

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

  @$pb.TagNumber(6)
  $fixnum.Int64 get revision => $_getI64(4);
  @$pb.TagNumber(6)
  set revision($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(6)
  $core.bool hasRevision() => $_has(4);
  @$pb.TagNumber(6)
  void clearRevision() => $_clearField(6);
}

class ListAccountRefreshTokensRequest extends $pb.GeneratedMessage {
  factory ListAccountRefreshTokensRequest() =>
      ListAccountRefreshTokensRequest._();

  ListAccountRefreshTokensRequest._();

  factory ListAccountRefreshTokensRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListAccountRefreshTokensRequest()..mergeFromBuffer(data, registry);
  factory ListAccountRefreshTokensRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListAccountRefreshTokensRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListAccountRefreshTokensRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: ListAccountRefreshTokensRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListAccountRefreshTokensRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListAccountRefreshTokensRequest copyWith(
          void Function(ListAccountRefreshTokensRequest) updates) =>
      super.copyWith(
              (message) => updates(message as ListAccountRefreshTokensRequest))
          as ListAccountRefreshTokensRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ListAccountRefreshTokensRequest() / ListAccountRefreshTokensRequest.new instead')
  static ListAccountRefreshTokensRequest create() =>
      ListAccountRefreshTokensRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      ListAccountRefreshTokensRequest._();
  @$core.override
  ListAccountRefreshTokensRequest createEmptyInstance() =>
      ListAccountRefreshTokensRequest._();
  @$core.pragma('dart2js:noInline')
  static ListAccountRefreshTokensRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListAccountRefreshTokensRequest>(
          ListAccountRefreshTokensRequest.$_createMessage);
  static ListAccountRefreshTokensRequest? _defaultInstance;
}

class ListAccountRefreshTokensResponse extends $pb.GeneratedMessage {
  factory ListAccountRefreshTokensResponse({
    $core.Iterable<AccountRefreshTokenProjection>? refreshTokens,
  }) {
    final result = ListAccountRefreshTokensResponse._();
    if (refreshTokens != null) result.refreshTokens.addAll(refreshTokens);
    return result;
  }

  ListAccountRefreshTokensResponse._();

  factory ListAccountRefreshTokensResponse.fromBuffer(
          $core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListAccountRefreshTokensResponse()..mergeFromBuffer(data, registry);
  factory ListAccountRefreshTokensResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListAccountRefreshTokensResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListAccountRefreshTokensResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: ListAccountRefreshTokensResponse.$_createMessage)
    ..pPM<AccountRefreshTokenProjection>(
        1, _omitFieldNames ? '' : 'refreshTokens',
        subBuilder: AccountRefreshTokenProjection.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListAccountRefreshTokensResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListAccountRefreshTokensResponse copyWith(
          void Function(ListAccountRefreshTokensResponse) updates) =>
      super.copyWith(
              (message) => updates(message as ListAccountRefreshTokensResponse))
          as ListAccountRefreshTokensResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ListAccountRefreshTokensResponse() / ListAccountRefreshTokensResponse.new instead')
  static ListAccountRefreshTokensResponse create() =>
      ListAccountRefreshTokensResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      ListAccountRefreshTokensResponse._();
  @$core.override
  ListAccountRefreshTokensResponse createEmptyInstance() =>
      ListAccountRefreshTokensResponse._();
  @$core.pragma('dart2js:noInline')
  static ListAccountRefreshTokensResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListAccountRefreshTokensResponse>(
          ListAccountRefreshTokensResponse.$_createMessage);
  static ListAccountRefreshTokensResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<AccountRefreshTokenProjection> get refreshTokens => $_getList(0);
}

class ChangeAccountPasswordRequest extends $pb.GeneratedMessage {
  factory ChangeAccountPasswordRequest({
    $core.String? newPassword,
  }) {
    final result = ChangeAccountPasswordRequest._();
    if (newPassword != null) result.newPassword = newPassword;
    return result;
  }

  ChangeAccountPasswordRequest._();

  factory ChangeAccountPasswordRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ChangeAccountPasswordRequest()..mergeFromBuffer(data, registry);
  factory ChangeAccountPasswordRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ChangeAccountPasswordRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ChangeAccountPasswordRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: ChangeAccountPasswordRequest.$_createMessage)
    ..aOS(2, _omitFieldNames ? '' : 'newPassword')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChangeAccountPasswordRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChangeAccountPasswordRequest copyWith(
          void Function(ChangeAccountPasswordRequest) updates) =>
      super.copyWith(
              (message) => updates(message as ChangeAccountPasswordRequest))
          as ChangeAccountPasswordRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ChangeAccountPasswordRequest() / ChangeAccountPasswordRequest.new instead')
  static ChangeAccountPasswordRequest create() =>
      ChangeAccountPasswordRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      ChangeAccountPasswordRequest._();
  @$core.override
  ChangeAccountPasswordRequest createEmptyInstance() =>
      ChangeAccountPasswordRequest._();
  @$core.pragma('dart2js:noInline')
  static ChangeAccountPasswordRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ChangeAccountPasswordRequest>(
          ChangeAccountPasswordRequest.$_createMessage);
  static ChangeAccountPasswordRequest? _defaultInstance;

  @$pb.TagNumber(2)
  $core.String get newPassword => $_getSZ(0);
  @$pb.TagNumber(2)
  set newPassword($core.String value) => $_setString(0, value);
  @$pb.TagNumber(2)
  $core.bool hasNewPassword() => $_has(0);
  @$pb.TagNumber(2)
  void clearNewPassword() => $_clearField(2);
}

class ChangeAccountPasswordResponse extends $pb.GeneratedMessage {
  factory ChangeAccountPasswordResponse({
    AccountProfile? account,
  }) {
    final result = ChangeAccountPasswordResponse._();
    if (account != null) result.account = account;
    return result;
  }

  ChangeAccountPasswordResponse._();

  factory ChangeAccountPasswordResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ChangeAccountPasswordResponse()..mergeFromBuffer(data, registry);
  factory ChangeAccountPasswordResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ChangeAccountPasswordResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ChangeAccountPasswordResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: ChangeAccountPasswordResponse.$_createMessage)
    ..aOM<AccountProfile>(1, _omitFieldNames ? '' : 'account',
        subBuilder: AccountProfile.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChangeAccountPasswordResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChangeAccountPasswordResponse copyWith(
          void Function(ChangeAccountPasswordResponse) updates) =>
      super.copyWith(
              (message) => updates(message as ChangeAccountPasswordResponse))
          as ChangeAccountPasswordResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ChangeAccountPasswordResponse() / ChangeAccountPasswordResponse.new instead')
  static ChangeAccountPasswordResponse create() =>
      ChangeAccountPasswordResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      ChangeAccountPasswordResponse._();
  @$core.override
  ChangeAccountPasswordResponse createEmptyInstance() =>
      ChangeAccountPasswordResponse._();
  @$core.pragma('dart2js:noInline')
  static ChangeAccountPasswordResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ChangeAccountPasswordResponse>(
          ChangeAccountPasswordResponse.$_createMessage);
  static ChangeAccountPasswordResponse? _defaultInstance;

  @$pb.TagNumber(1)
  AccountProfile get account => $_getN(0);
  @$pb.TagNumber(1)
  set account(AccountProfile value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasAccount() => $_has(0);
  @$pb.TagNumber(1)
  void clearAccount() => $_clearField(1);
  @$pb.TagNumber(1)
  AccountProfile ensureAccount() => $_ensure(0);
}

class RedeemAccountSetupRequest extends $pb.GeneratedMessage {
  factory RedeemAccountSetupRequest({
    $core.String? setupCredential,
    $core.String? newPassword,
  }) {
    final result = RedeemAccountSetupRequest._();
    if (setupCredential != null) result.setupCredential = setupCredential;
    if (newPassword != null) result.newPassword = newPassword;
    return result;
  }

  RedeemAccountSetupRequest._();

  factory RedeemAccountSetupRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RedeemAccountSetupRequest()..mergeFromBuffer(data, registry);
  factory RedeemAccountSetupRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RedeemAccountSetupRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RedeemAccountSetupRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: RedeemAccountSetupRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'setupCredential')
    ..aOS(2, _omitFieldNames ? '' : 'newPassword')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RedeemAccountSetupRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RedeemAccountSetupRequest copyWith(
          void Function(RedeemAccountSetupRequest) updates) =>
      super.copyWith((message) => updates(message as RedeemAccountSetupRequest))
          as RedeemAccountSetupRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RedeemAccountSetupRequest() / RedeemAccountSetupRequest.new instead')
  static RedeemAccountSetupRequest create() => RedeemAccountSetupRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      RedeemAccountSetupRequest._();
  @$core.override
  RedeemAccountSetupRequest createEmptyInstance() =>
      RedeemAccountSetupRequest._();
  @$core.pragma('dart2js:noInline')
  static RedeemAccountSetupRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RedeemAccountSetupRequest>(
          RedeemAccountSetupRequest.$_createMessage);
  static RedeemAccountSetupRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get setupCredential => $_getSZ(0);
  @$pb.TagNumber(1)
  set setupCredential($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSetupCredential() => $_has(0);
  @$pb.TagNumber(1)
  void clearSetupCredential() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get newPassword => $_getSZ(1);
  @$pb.TagNumber(2)
  set newPassword($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasNewPassword() => $_has(1);
  @$pb.TagNumber(2)
  void clearNewPassword() => $_clearField(2);
}

class RedeemAccountSetupResponse extends $pb.GeneratedMessage {
  factory RedeemAccountSetupResponse({
    AccountProfile? account,
    $core.Iterable<AccountRole>? roles,
    AccountTokenCredential? credential,
  }) {
    final result = RedeemAccountSetupResponse._();
    if (account != null) result.account = account;
    if (roles != null) result.roles.addAll(roles);
    if (credential != null) result.credential = credential;
    return result;
  }

  RedeemAccountSetupResponse._();

  factory RedeemAccountSetupResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RedeemAccountSetupResponse()..mergeFromBuffer(data, registry);
  factory RedeemAccountSetupResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RedeemAccountSetupResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RedeemAccountSetupResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: RedeemAccountSetupResponse.$_createMessage)
    ..aOM<AccountProfile>(1, _omitFieldNames ? '' : 'account',
        subBuilder: AccountProfile.$_createMessage)
    ..pc<AccountRole>(2, _omitFieldNames ? '' : 'roles', $pb.PbFieldType.KE,
        valueOf: AccountRole.valueOf,
        enumValues: AccountRole.values,
        defaultEnumValue: AccountRole.ACCOUNT_ROLE_UNSPECIFIED)
    ..aOM<AccountTokenCredential>(3, _omitFieldNames ? '' : 'credential',
        subBuilder: AccountTokenCredential.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RedeemAccountSetupResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RedeemAccountSetupResponse copyWith(
          void Function(RedeemAccountSetupResponse) updates) =>
      super.copyWith(
              (message) => updates(message as RedeemAccountSetupResponse))
          as RedeemAccountSetupResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RedeemAccountSetupResponse() / RedeemAccountSetupResponse.new instead')
  static RedeemAccountSetupResponse create() => RedeemAccountSetupResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      RedeemAccountSetupResponse._();
  @$core.override
  RedeemAccountSetupResponse createEmptyInstance() =>
      RedeemAccountSetupResponse._();
  @$core.pragma('dart2js:noInline')
  static RedeemAccountSetupResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RedeemAccountSetupResponse>(
          RedeemAccountSetupResponse.$_createMessage);
  static RedeemAccountSetupResponse? _defaultInstance;

  @$pb.TagNumber(1)
  AccountProfile get account => $_getN(0);
  @$pb.TagNumber(1)
  set account(AccountProfile value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasAccount() => $_has(0);
  @$pb.TagNumber(1)
  void clearAccount() => $_clearField(1);
  @$pb.TagNumber(1)
  AccountProfile ensureAccount() => $_ensure(0);

  @$pb.TagNumber(2)
  $pb.PbList<AccountRole> get roles => $_getList(1);

  @$pb.TagNumber(3)
  AccountTokenCredential get credential => $_getN(2);
  @$pb.TagNumber(3)
  set credential(AccountTokenCredential value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasCredential() => $_has(2);
  @$pb.TagNumber(3)
  void clearCredential() => $_clearField(3);
  @$pb.TagNumber(3)
  AccountTokenCredential ensureCredential() => $_ensure(2);
}

class RevokeAccountRefreshTokenRequest extends $pb.GeneratedMessage {
  factory RevokeAccountRefreshTokenRequest({
    $core.String? refreshId,
  }) {
    final result = RevokeAccountRefreshTokenRequest._();
    if (refreshId != null) result.refreshId = refreshId;
    return result;
  }

  RevokeAccountRefreshTokenRequest._();

  factory RevokeAccountRefreshTokenRequest.fromBuffer(
          $core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RevokeAccountRefreshTokenRequest()..mergeFromBuffer(data, registry);
  factory RevokeAccountRefreshTokenRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RevokeAccountRefreshTokenRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RevokeAccountRefreshTokenRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: RevokeAccountRefreshTokenRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'refreshId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RevokeAccountRefreshTokenRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RevokeAccountRefreshTokenRequest copyWith(
          void Function(RevokeAccountRefreshTokenRequest) updates) =>
      super.copyWith(
              (message) => updates(message as RevokeAccountRefreshTokenRequest))
          as RevokeAccountRefreshTokenRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RevokeAccountRefreshTokenRequest() / RevokeAccountRefreshTokenRequest.new instead')
  static RevokeAccountRefreshTokenRequest create() =>
      RevokeAccountRefreshTokenRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      RevokeAccountRefreshTokenRequest._();
  @$core.override
  RevokeAccountRefreshTokenRequest createEmptyInstance() =>
      RevokeAccountRefreshTokenRequest._();
  @$core.pragma('dart2js:noInline')
  static RevokeAccountRefreshTokenRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RevokeAccountRefreshTokenRequest>(
          RevokeAccountRefreshTokenRequest.$_createMessage);
  static RevokeAccountRefreshTokenRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get refreshId => $_getSZ(0);
  @$pb.TagNumber(1)
  set refreshId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRefreshId() => $_has(0);
  @$pb.TagNumber(1)
  void clearRefreshId() => $_clearField(1);
}

class RevokeAccountRefreshTokenResponse extends $pb.GeneratedMessage {
  factory RevokeAccountRefreshTokenResponse() =>
      RevokeAccountRefreshTokenResponse._();

  RevokeAccountRefreshTokenResponse._();

  factory RevokeAccountRefreshTokenResponse.fromBuffer(
          $core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RevokeAccountRefreshTokenResponse()..mergeFromBuffer(data, registry);
  factory RevokeAccountRefreshTokenResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RevokeAccountRefreshTokenResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RevokeAccountRefreshTokenResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: RevokeAccountRefreshTokenResponse.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RevokeAccountRefreshTokenResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RevokeAccountRefreshTokenResponse copyWith(
          void Function(RevokeAccountRefreshTokenResponse) updates) =>
      super.copyWith((message) =>
              updates(message as RevokeAccountRefreshTokenResponse))
          as RevokeAccountRefreshTokenResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RevokeAccountRefreshTokenResponse() / RevokeAccountRefreshTokenResponse.new instead')
  static RevokeAccountRefreshTokenResponse create() =>
      RevokeAccountRefreshTokenResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      RevokeAccountRefreshTokenResponse._();
  @$core.override
  RevokeAccountRefreshTokenResponse createEmptyInstance() =>
      RevokeAccountRefreshTokenResponse._();
  @$core.pragma('dart2js:noInline')
  static RevokeAccountRefreshTokenResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RevokeAccountRefreshTokenResponse>(
          RevokeAccountRefreshTokenResponse.$_createMessage);
  static RevokeAccountRefreshTokenResponse? _defaultInstance;
}

/// AccountClientSubjectProjection 是账号所有者的客户端 subject key 撤销台账投影。
/// 它只暴露撤销元数据，不包含客户端私钥、Grant 或账号 token。
class AccountClientSubjectProjection extends $pb.GeneratedMessage {
  factory AccountClientSubjectProjection({
    $core.String? subjectKeyFingerprint,
    $core.String? lastDaemonId,
    $core.bool? revoked,
    $0.Timestamp? firstSeenAt,
    $0.Timestamp? lastSeenAt,
    $0.Timestamp? revokedAt,
    $fixnum.Int64? revocationSeq,
    $core.String? reason,
  }) {
    final result = AccountClientSubjectProjection._();
    if (subjectKeyFingerprint != null)
      result.subjectKeyFingerprint = subjectKeyFingerprint;
    if (lastDaemonId != null) result.lastDaemonId = lastDaemonId;
    if (revoked != null) result.revoked = revoked;
    if (firstSeenAt != null) result.firstSeenAt = firstSeenAt;
    if (lastSeenAt != null) result.lastSeenAt = lastSeenAt;
    if (revokedAt != null) result.revokedAt = revokedAt;
    if (revocationSeq != null) result.revocationSeq = revocationSeq;
    if (reason != null) result.reason = reason;
    return result;
  }

  AccountClientSubjectProjection._();

  factory AccountClientSubjectProjection.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AccountClientSubjectProjection()..mergeFromBuffer(data, registry);
  factory AccountClientSubjectProjection.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AccountClientSubjectProjection()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AccountClientSubjectProjection',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: AccountClientSubjectProjection.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'subjectKeyFingerprint')
    ..aOS(2, _omitFieldNames ? '' : 'lastDaemonId')
    ..aOB(3, _omitFieldNames ? '' : 'revoked')
    ..aOM<$0.Timestamp>(4, _omitFieldNames ? '' : 'firstSeenAt',
        subBuilder: $0.Timestamp.$_createMessage)
    ..aOM<$0.Timestamp>(5, _omitFieldNames ? '' : 'lastSeenAt',
        subBuilder: $0.Timestamp.$_createMessage)
    ..aOM<$0.Timestamp>(6, _omitFieldNames ? '' : 'revokedAt',
        subBuilder: $0.Timestamp.$_createMessage)
    ..a<$fixnum.Int64>(
        7, _omitFieldNames ? '' : 'revocationSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(8, _omitFieldNames ? '' : 'reason')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AccountClientSubjectProjection clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AccountClientSubjectProjection copyWith(
          void Function(AccountClientSubjectProjection) updates) =>
      super.copyWith(
              (message) => updates(message as AccountClientSubjectProjection))
          as AccountClientSubjectProjection;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AccountClientSubjectProjection() / AccountClientSubjectProjection.new instead')
  static AccountClientSubjectProjection create() =>
      AccountClientSubjectProjection._();
  static $pb.GeneratedMessage $_createMessage() =>
      AccountClientSubjectProjection._();
  @$core.override
  AccountClientSubjectProjection createEmptyInstance() =>
      AccountClientSubjectProjection._();
  @$core.pragma('dart2js:noInline')
  static AccountClientSubjectProjection getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AccountClientSubjectProjection>(
          AccountClientSubjectProjection.$_createMessage);
  static AccountClientSubjectProjection? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get subjectKeyFingerprint => $_getSZ(0);
  @$pb.TagNumber(1)
  set subjectKeyFingerprint($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSubjectKeyFingerprint() => $_has(0);
  @$pb.TagNumber(1)
  void clearSubjectKeyFingerprint() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get lastDaemonId => $_getSZ(1);
  @$pb.TagNumber(2)
  set lastDaemonId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasLastDaemonId() => $_has(1);
  @$pb.TagNumber(2)
  void clearLastDaemonId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get revoked => $_getBF(2);
  @$pb.TagNumber(3)
  set revoked($core.bool value) => $_setBool(2, value);
  @$pb.TagNumber(3)
  $core.bool hasRevoked() => $_has(2);
  @$pb.TagNumber(3)
  void clearRevoked() => $_clearField(3);

  @$pb.TagNumber(4)
  $0.Timestamp get firstSeenAt => $_getN(3);
  @$pb.TagNumber(4)
  set firstSeenAt($0.Timestamp value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasFirstSeenAt() => $_has(3);
  @$pb.TagNumber(4)
  void clearFirstSeenAt() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.Timestamp ensureFirstSeenAt() => $_ensure(3);

  @$pb.TagNumber(5)
  $0.Timestamp get lastSeenAt => $_getN(4);
  @$pb.TagNumber(5)
  set lastSeenAt($0.Timestamp value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasLastSeenAt() => $_has(4);
  @$pb.TagNumber(5)
  void clearLastSeenAt() => $_clearField(5);
  @$pb.TagNumber(5)
  $0.Timestamp ensureLastSeenAt() => $_ensure(4);

  @$pb.TagNumber(6)
  $0.Timestamp get revokedAt => $_getN(5);
  @$pb.TagNumber(6)
  set revokedAt($0.Timestamp value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasRevokedAt() => $_has(5);
  @$pb.TagNumber(6)
  void clearRevokedAt() => $_clearField(6);
  @$pb.TagNumber(6)
  $0.Timestamp ensureRevokedAt() => $_ensure(5);

  @$pb.TagNumber(7)
  $fixnum.Int64 get revocationSeq => $_getI64(6);
  @$pb.TagNumber(7)
  set revocationSeq($fixnum.Int64 value) => $_setInt64(6, value);
  @$pb.TagNumber(7)
  $core.bool hasRevocationSeq() => $_has(6);
  @$pb.TagNumber(7)
  void clearRevocationSeq() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get reason => $_getSZ(7);
  @$pb.TagNumber(8)
  set reason($core.String value) => $_setString(7, value);
  @$pb.TagNumber(8)
  $core.bool hasReason() => $_has(7);
  @$pb.TagNumber(8)
  void clearReason() => $_clearField(8);
}

class ListAccountClientSubjectsRequest extends $pb.GeneratedMessage {
  factory ListAccountClientSubjectsRequest() =>
      ListAccountClientSubjectsRequest._();

  ListAccountClientSubjectsRequest._();

  factory ListAccountClientSubjectsRequest.fromBuffer(
          $core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListAccountClientSubjectsRequest()..mergeFromBuffer(data, registry);
  factory ListAccountClientSubjectsRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListAccountClientSubjectsRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListAccountClientSubjectsRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: ListAccountClientSubjectsRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListAccountClientSubjectsRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListAccountClientSubjectsRequest copyWith(
          void Function(ListAccountClientSubjectsRequest) updates) =>
      super.copyWith(
              (message) => updates(message as ListAccountClientSubjectsRequest))
          as ListAccountClientSubjectsRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ListAccountClientSubjectsRequest() / ListAccountClientSubjectsRequest.new instead')
  static ListAccountClientSubjectsRequest create() =>
      ListAccountClientSubjectsRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      ListAccountClientSubjectsRequest._();
  @$core.override
  ListAccountClientSubjectsRequest createEmptyInstance() =>
      ListAccountClientSubjectsRequest._();
  @$core.pragma('dart2js:noInline')
  static ListAccountClientSubjectsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListAccountClientSubjectsRequest>(
          ListAccountClientSubjectsRequest.$_createMessage);
  static ListAccountClientSubjectsRequest? _defaultInstance;
}

class ListAccountClientSubjectsResponse extends $pb.GeneratedMessage {
  factory ListAccountClientSubjectsResponse({
    $core.Iterable<AccountClientSubjectProjection>? subjects,
  }) {
    final result = ListAccountClientSubjectsResponse._();
    if (subjects != null) result.subjects.addAll(subjects);
    return result;
  }

  ListAccountClientSubjectsResponse._();

  factory ListAccountClientSubjectsResponse.fromBuffer(
          $core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListAccountClientSubjectsResponse()..mergeFromBuffer(data, registry);
  factory ListAccountClientSubjectsResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListAccountClientSubjectsResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListAccountClientSubjectsResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: ListAccountClientSubjectsResponse.$_createMessage)
    ..pPM<AccountClientSubjectProjection>(1, _omitFieldNames ? '' : 'subjects',
        subBuilder: AccountClientSubjectProjection.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListAccountClientSubjectsResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListAccountClientSubjectsResponse copyWith(
          void Function(ListAccountClientSubjectsResponse) updates) =>
      super.copyWith((message) =>
              updates(message as ListAccountClientSubjectsResponse))
          as ListAccountClientSubjectsResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ListAccountClientSubjectsResponse() / ListAccountClientSubjectsResponse.new instead')
  static ListAccountClientSubjectsResponse create() =>
      ListAccountClientSubjectsResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      ListAccountClientSubjectsResponse._();
  @$core.override
  ListAccountClientSubjectsResponse createEmptyInstance() =>
      ListAccountClientSubjectsResponse._();
  @$core.pragma('dart2js:noInline')
  static ListAccountClientSubjectsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListAccountClientSubjectsResponse>(
          ListAccountClientSubjectsResponse.$_createMessage);
  static ListAccountClientSubjectsResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<AccountClientSubjectProjection> get subjects => $_getList(0);
}

/// RevokeAccountClientSubjectRequest 只按当前认证账号的 subject fingerprint 撤销，
/// 账号身份永远来自会话，不能由请求体指定。
class RevokeAccountClientSubjectRequest extends $pb.GeneratedMessage {
  factory RevokeAccountClientSubjectRequest({
    $core.String? subjectKeyFingerprint,
    $core.String? reason,
  }) {
    final result = RevokeAccountClientSubjectRequest._();
    if (subjectKeyFingerprint != null)
      result.subjectKeyFingerprint = subjectKeyFingerprint;
    if (reason != null) result.reason = reason;
    return result;
  }

  RevokeAccountClientSubjectRequest._();

  factory RevokeAccountClientSubjectRequest.fromBuffer(
          $core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RevokeAccountClientSubjectRequest()..mergeFromBuffer(data, registry);
  factory RevokeAccountClientSubjectRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RevokeAccountClientSubjectRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RevokeAccountClientSubjectRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: RevokeAccountClientSubjectRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'subjectKeyFingerprint')
    ..aOS(2, _omitFieldNames ? '' : 'reason')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RevokeAccountClientSubjectRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RevokeAccountClientSubjectRequest copyWith(
          void Function(RevokeAccountClientSubjectRequest) updates) =>
      super.copyWith((message) =>
              updates(message as RevokeAccountClientSubjectRequest))
          as RevokeAccountClientSubjectRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RevokeAccountClientSubjectRequest() / RevokeAccountClientSubjectRequest.new instead')
  static RevokeAccountClientSubjectRequest create() =>
      RevokeAccountClientSubjectRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      RevokeAccountClientSubjectRequest._();
  @$core.override
  RevokeAccountClientSubjectRequest createEmptyInstance() =>
      RevokeAccountClientSubjectRequest._();
  @$core.pragma('dart2js:noInline')
  static RevokeAccountClientSubjectRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RevokeAccountClientSubjectRequest>(
          RevokeAccountClientSubjectRequest.$_createMessage);
  static RevokeAccountClientSubjectRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get subjectKeyFingerprint => $_getSZ(0);
  @$pb.TagNumber(1)
  set subjectKeyFingerprint($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSubjectKeyFingerprint() => $_has(0);
  @$pb.TagNumber(1)
  void clearSubjectKeyFingerprint() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get reason => $_getSZ(1);
  @$pb.TagNumber(2)
  set reason($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasReason() => $_has(1);
  @$pb.TagNumber(2)
  void clearReason() => $_clearField(2);
}

class RevokeAccountClientSubjectResponse extends $pb.GeneratedMessage {
  factory RevokeAccountClientSubjectResponse({
    AccountClientSubjectProjection? subject,
  }) {
    final result = RevokeAccountClientSubjectResponse._();
    if (subject != null) result.subject = subject;
    return result;
  }

  RevokeAccountClientSubjectResponse._();

  factory RevokeAccountClientSubjectResponse.fromBuffer(
          $core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RevokeAccountClientSubjectResponse()..mergeFromBuffer(data, registry);
  factory RevokeAccountClientSubjectResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RevokeAccountClientSubjectResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RevokeAccountClientSubjectResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: RevokeAccountClientSubjectResponse.$_createMessage)
    ..aOM<AccountClientSubjectProjection>(1, _omitFieldNames ? '' : 'subject',
        subBuilder: AccountClientSubjectProjection.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RevokeAccountClientSubjectResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RevokeAccountClientSubjectResponse copyWith(
          void Function(RevokeAccountClientSubjectResponse) updates) =>
      super.copyWith((message) =>
              updates(message as RevokeAccountClientSubjectResponse))
          as RevokeAccountClientSubjectResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use RevokeAccountClientSubjectResponse() / RevokeAccountClientSubjectResponse.new instead')
  static RevokeAccountClientSubjectResponse create() =>
      RevokeAccountClientSubjectResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      RevokeAccountClientSubjectResponse._();
  @$core.override
  RevokeAccountClientSubjectResponse createEmptyInstance() =>
      RevokeAccountClientSubjectResponse._();
  @$core.pragma('dart2js:noInline')
  static RevokeAccountClientSubjectResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RevokeAccountClientSubjectResponse>(
          RevokeAccountClientSubjectResponse.$_createMessage);
  static RevokeAccountClientSubjectResponse? _defaultInstance;

  @$pb.TagNumber(1)
  AccountClientSubjectProjection get subject => $_getN(0);
  @$pb.TagNumber(1)
  set subject(AccountClientSubjectProjection value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasSubject() => $_has(0);
  @$pb.TagNumber(1)
  void clearSubject() => $_clearField(1);
  @$pb.TagNumber(1)
  AccountClientSubjectProjection ensureSubject() => $_ensure(0);
}

/// DeleteAccountRequest 由已登录账号所有者提交，永久删除账号及其个人数据（GDPR）。
class DeleteAccountRequest extends $pb.GeneratedMessage {
  factory DeleteAccountRequest() => DeleteAccountRequest._();

  DeleteAccountRequest._();

  factory DeleteAccountRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteAccountRequest()..mergeFromBuffer(data, registry);
  factory DeleteAccountRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteAccountRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DeleteAccountRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: DeleteAccountRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteAccountRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteAccountRequest copyWith(void Function(DeleteAccountRequest) updates) =>
      super.copyWith((message) => updates(message as DeleteAccountRequest))
          as DeleteAccountRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DeleteAccountRequest() / DeleteAccountRequest.new instead')
  static DeleteAccountRequest create() => DeleteAccountRequest._();
  static $pb.GeneratedMessage $_createMessage() => DeleteAccountRequest._();
  @$core.override
  DeleteAccountRequest createEmptyInstance() => DeleteAccountRequest._();
  @$core.pragma('dart2js:noInline')
  static DeleteAccountRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DeleteAccountRequest>(
          DeleteAccountRequest.$_createMessage);
  static DeleteAccountRequest? _defaultInstance;
}

class DeleteAccountResponse extends $pb.GeneratedMessage {
  factory DeleteAccountResponse() => DeleteAccountResponse._();

  DeleteAccountResponse._();

  factory DeleteAccountResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteAccountResponse()..mergeFromBuffer(data, registry);
  factory DeleteAccountResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteAccountResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DeleteAccountResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: DeleteAccountResponse.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteAccountResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteAccountResponse copyWith(
          void Function(DeleteAccountResponse) updates) =>
      super.copyWith((message) => updates(message as DeleteAccountResponse))
          as DeleteAccountResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use DeleteAccountResponse() / DeleteAccountResponse.new instead')
  static DeleteAccountResponse create() => DeleteAccountResponse._();
  static $pb.GeneratedMessage $_createMessage() => DeleteAccountResponse._();
  @$core.override
  DeleteAccountResponse createEmptyInstance() => DeleteAccountResponse._();
  @$core.pragma('dart2js:noInline')
  static DeleteAccountResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<DeleteAccountResponse>(
          DeleteAccountResponse.$_createMessage);
  static DeleteAccountResponse? _defaultInstance;
}

/// BeginDeviceLoginRequest 由无登录墙的 CLI/TUI 发起；device_name 只用于浏览器确认页展示。
class BeginDeviceLoginRequest extends $pb.GeneratedMessage {
  factory BeginDeviceLoginRequest({
    $core.String? deviceName,
    $core.String? clientVersion,
  }) {
    final result = BeginDeviceLoginRequest._();
    if (deviceName != null) result.deviceName = deviceName;
    if (clientVersion != null) result.clientVersion = clientVersion;
    return result;
  }

  BeginDeviceLoginRequest._();

  factory BeginDeviceLoginRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BeginDeviceLoginRequest()..mergeFromBuffer(data, registry);
  factory BeginDeviceLoginRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BeginDeviceLoginRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BeginDeviceLoginRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: BeginDeviceLoginRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'deviceName')
    ..aOS(2, _omitFieldNames ? '' : 'clientVersion')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BeginDeviceLoginRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BeginDeviceLoginRequest copyWith(
          void Function(BeginDeviceLoginRequest) updates) =>
      super.copyWith((message) => updates(message as BeginDeviceLoginRequest))
          as BeginDeviceLoginRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use BeginDeviceLoginRequest() / BeginDeviceLoginRequest.new instead')
  static BeginDeviceLoginRequest create() => BeginDeviceLoginRequest._();
  static $pb.GeneratedMessage $_createMessage() => BeginDeviceLoginRequest._();
  @$core.override
  BeginDeviceLoginRequest createEmptyInstance() => BeginDeviceLoginRequest._();
  @$core.pragma('dart2js:noInline')
  static BeginDeviceLoginRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BeginDeviceLoginRequest>(
          BeginDeviceLoginRequest.$_createMessage);
  static BeginDeviceLoginRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get deviceName => $_getSZ(0);
  @$pb.TagNumber(1)
  set deviceName($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasDeviceName() => $_has(0);
  @$pb.TagNumber(1)
  void clearDeviceName() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get clientVersion => $_getSZ(1);
  @$pb.TagNumber(2)
  set clientVersion($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasClientVersion() => $_has(1);
  @$pb.TagNumber(2)
  void clearClientVersion() => $_clearField(2);
}

class BeginDeviceLoginResponse extends $pb.GeneratedMessage {
  factory BeginDeviceLoginResponse({
    $core.String? deviceCode,
    $core.String? userCode,
    $core.String? verificationUri,
    $0.Timestamp? expiresAt,
    $fixnum.Int64? intervalSeconds,
  }) {
    final result = BeginDeviceLoginResponse._();
    if (deviceCode != null) result.deviceCode = deviceCode;
    if (userCode != null) result.userCode = userCode;
    if (verificationUri != null) result.verificationUri = verificationUri;
    if (expiresAt != null) result.expiresAt = expiresAt;
    if (intervalSeconds != null) result.intervalSeconds = intervalSeconds;
    return result;
  }

  BeginDeviceLoginResponse._();

  factory BeginDeviceLoginResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BeginDeviceLoginResponse()..mergeFromBuffer(data, registry);
  factory BeginDeviceLoginResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BeginDeviceLoginResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BeginDeviceLoginResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: BeginDeviceLoginResponse.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'deviceCode')
    ..aOS(2, _omitFieldNames ? '' : 'userCode')
    ..aOS(3, _omitFieldNames ? '' : 'verificationUri')
    ..aOM<$0.Timestamp>(4, _omitFieldNames ? '' : 'expiresAt',
        subBuilder: $0.Timestamp.$_createMessage)
    ..aInt64(5, _omitFieldNames ? '' : 'intervalSeconds')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BeginDeviceLoginResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BeginDeviceLoginResponse copyWith(
          void Function(BeginDeviceLoginResponse) updates) =>
      super.copyWith((message) => updates(message as BeginDeviceLoginResponse))
          as BeginDeviceLoginResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use BeginDeviceLoginResponse() / BeginDeviceLoginResponse.new instead')
  static BeginDeviceLoginResponse create() => BeginDeviceLoginResponse._();
  static $pb.GeneratedMessage $_createMessage() => BeginDeviceLoginResponse._();
  @$core.override
  BeginDeviceLoginResponse createEmptyInstance() =>
      BeginDeviceLoginResponse._();
  @$core.pragma('dart2js:noInline')
  static BeginDeviceLoginResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BeginDeviceLoginResponse>(
          BeginDeviceLoginResponse.$_createMessage);
  static BeginDeviceLoginResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get deviceCode => $_getSZ(0);
  @$pb.TagNumber(1)
  set deviceCode($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasDeviceCode() => $_has(0);
  @$pb.TagNumber(1)
  void clearDeviceCode() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get userCode => $_getSZ(1);
  @$pb.TagNumber(2)
  set userCode($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasUserCode() => $_has(1);
  @$pb.TagNumber(2)
  void clearUserCode() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get verificationUri => $_getSZ(2);
  @$pb.TagNumber(3)
  set verificationUri($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasVerificationUri() => $_has(2);
  @$pb.TagNumber(3)
  void clearVerificationUri() => $_clearField(3);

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

  @$pb.TagNumber(5)
  $fixnum.Int64 get intervalSeconds => $_getI64(4);
  @$pb.TagNumber(5)
  set intervalSeconds($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasIntervalSeconds() => $_has(4);
  @$pb.TagNumber(5)
  void clearIntervalSeconds() => $_clearField(5);
}

class PollDeviceLoginRequest extends $pb.GeneratedMessage {
  factory PollDeviceLoginRequest({
    $core.String? deviceCode,
  }) {
    final result = PollDeviceLoginRequest._();
    if (deviceCode != null) result.deviceCode = deviceCode;
    return result;
  }

  PollDeviceLoginRequest._();

  factory PollDeviceLoginRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PollDeviceLoginRequest()..mergeFromBuffer(data, registry);
  factory PollDeviceLoginRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PollDeviceLoginRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PollDeviceLoginRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: PollDeviceLoginRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'deviceCode')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PollDeviceLoginRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PollDeviceLoginRequest copyWith(
          void Function(PollDeviceLoginRequest) updates) =>
      super.copyWith((message) => updates(message as PollDeviceLoginRequest))
          as PollDeviceLoginRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use PollDeviceLoginRequest() / PollDeviceLoginRequest.new instead')
  static PollDeviceLoginRequest create() => PollDeviceLoginRequest._();
  static $pb.GeneratedMessage $_createMessage() => PollDeviceLoginRequest._();
  @$core.override
  PollDeviceLoginRequest createEmptyInstance() => PollDeviceLoginRequest._();
  @$core.pragma('dart2js:noInline')
  static PollDeviceLoginRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PollDeviceLoginRequest>(
          PollDeviceLoginRequest.$_createMessage);
  static PollDeviceLoginRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get deviceCode => $_getSZ(0);
  @$pb.TagNumber(1)
  set deviceCode($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasDeviceCode() => $_has(0);
  @$pb.TagNumber(1)
  void clearDeviceCode() => $_clearField(1);
}

class PollDeviceLoginResponse extends $pb.GeneratedMessage {
  factory PollDeviceLoginResponse({
    DeviceLoginStatus? status,
    AccountProfile? account,
    $core.Iterable<AccountRole>? roles,
    AccountTokenCredential? credential,
    $fixnum.Int64? intervalSeconds,
  }) {
    final result = PollDeviceLoginResponse._();
    if (status != null) result.status = status;
    if (account != null) result.account = account;
    if (roles != null) result.roles.addAll(roles);
    if (credential != null) result.credential = credential;
    if (intervalSeconds != null) result.intervalSeconds = intervalSeconds;
    return result;
  }

  PollDeviceLoginResponse._();

  factory PollDeviceLoginResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PollDeviceLoginResponse()..mergeFromBuffer(data, registry);
  factory PollDeviceLoginResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PollDeviceLoginResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PollDeviceLoginResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: PollDeviceLoginResponse.$_createMessage)
    ..aE<DeviceLoginStatus>(1, _omitFieldNames ? '' : 'status',
        enumValues: DeviceLoginStatus.values)
    ..aOM<AccountProfile>(2, _omitFieldNames ? '' : 'account',
        subBuilder: AccountProfile.$_createMessage)
    ..pc<AccountRole>(3, _omitFieldNames ? '' : 'roles', $pb.PbFieldType.KE,
        valueOf: AccountRole.valueOf,
        enumValues: AccountRole.values,
        defaultEnumValue: AccountRole.ACCOUNT_ROLE_UNSPECIFIED)
    ..aOM<AccountTokenCredential>(4, _omitFieldNames ? '' : 'credential',
        subBuilder: AccountTokenCredential.$_createMessage)
    ..aInt64(5, _omitFieldNames ? '' : 'intervalSeconds')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PollDeviceLoginResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PollDeviceLoginResponse copyWith(
          void Function(PollDeviceLoginResponse) updates) =>
      super.copyWith((message) => updates(message as PollDeviceLoginResponse))
          as PollDeviceLoginResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use PollDeviceLoginResponse() / PollDeviceLoginResponse.new instead')
  static PollDeviceLoginResponse create() => PollDeviceLoginResponse._();
  static $pb.GeneratedMessage $_createMessage() => PollDeviceLoginResponse._();
  @$core.override
  PollDeviceLoginResponse createEmptyInstance() => PollDeviceLoginResponse._();
  @$core.pragma('dart2js:noInline')
  static PollDeviceLoginResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PollDeviceLoginResponse>(
          PollDeviceLoginResponse.$_createMessage);
  static PollDeviceLoginResponse? _defaultInstance;

  @$pb.TagNumber(1)
  DeviceLoginStatus get status => $_getN(0);
  @$pb.TagNumber(1)
  set status(DeviceLoginStatus value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasStatus() => $_has(0);
  @$pb.TagNumber(1)
  void clearStatus() => $_clearField(1);

  @$pb.TagNumber(2)
  AccountProfile get account => $_getN(1);
  @$pb.TagNumber(2)
  set account(AccountProfile value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasAccount() => $_has(1);
  @$pb.TagNumber(2)
  void clearAccount() => $_clearField(2);
  @$pb.TagNumber(2)
  AccountProfile ensureAccount() => $_ensure(1);

  @$pb.TagNumber(3)
  $pb.PbList<AccountRole> get roles => $_getList(2);

  @$pb.TagNumber(4)
  AccountTokenCredential get credential => $_getN(3);
  @$pb.TagNumber(4)
  set credential(AccountTokenCredential value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasCredential() => $_has(3);
  @$pb.TagNumber(4)
  void clearCredential() => $_clearField(4);
  @$pb.TagNumber(4)
  AccountTokenCredential ensureCredential() => $_ensure(3);

  @$pb.TagNumber(5)
  $fixnum.Int64 get intervalSeconds => $_getI64(4);
  @$pb.TagNumber(5)
  set intervalSeconds($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasIntervalSeconds() => $_has(4);
  @$pb.TagNumber(5)
  void clearIntervalSeconds() => $_clearField(5);
}

class ApproveDeviceLoginRequest extends $pb.GeneratedMessage {
  factory ApproveDeviceLoginRequest({
    $core.String? userCode,
    $core.bool? allow,
  }) {
    final result = ApproveDeviceLoginRequest._();
    if (userCode != null) result.userCode = userCode;
    if (allow != null) result.allow = allow;
    return result;
  }

  ApproveDeviceLoginRequest._();

  factory ApproveDeviceLoginRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ApproveDeviceLoginRequest()..mergeFromBuffer(data, registry);
  factory ApproveDeviceLoginRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ApproveDeviceLoginRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ApproveDeviceLoginRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: ApproveDeviceLoginRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'userCode')
    ..aOB(2, _omitFieldNames ? '' : 'allow')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ApproveDeviceLoginRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ApproveDeviceLoginRequest copyWith(
          void Function(ApproveDeviceLoginRequest) updates) =>
      super.copyWith((message) => updates(message as ApproveDeviceLoginRequest))
          as ApproveDeviceLoginRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ApproveDeviceLoginRequest() / ApproveDeviceLoginRequest.new instead')
  static ApproveDeviceLoginRequest create() => ApproveDeviceLoginRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      ApproveDeviceLoginRequest._();
  @$core.override
  ApproveDeviceLoginRequest createEmptyInstance() =>
      ApproveDeviceLoginRequest._();
  @$core.pragma('dart2js:noInline')
  static ApproveDeviceLoginRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ApproveDeviceLoginRequest>(
          ApproveDeviceLoginRequest.$_createMessage);
  static ApproveDeviceLoginRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get userCode => $_getSZ(0);
  @$pb.TagNumber(1)
  set userCode($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUserCode() => $_has(0);
  @$pb.TagNumber(1)
  void clearUserCode() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get allow => $_getBF(1);
  @$pb.TagNumber(2)
  set allow($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasAllow() => $_has(1);
  @$pb.TagNumber(2)
  void clearAllow() => $_clearField(2);
}

class ApproveDeviceLoginResponse extends $pb.GeneratedMessage {
  factory ApproveDeviceLoginResponse() => ApproveDeviceLoginResponse._();

  ApproveDeviceLoginResponse._();

  factory ApproveDeviceLoginResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ApproveDeviceLoginResponse()..mergeFromBuffer(data, registry);
  factory ApproveDeviceLoginResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ApproveDeviceLoginResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ApproveDeviceLoginResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: ApproveDeviceLoginResponse.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ApproveDeviceLoginResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ApproveDeviceLoginResponse copyWith(
          void Function(ApproveDeviceLoginResponse) updates) =>
      super.copyWith(
              (message) => updates(message as ApproveDeviceLoginResponse))
          as ApproveDeviceLoginResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ApproveDeviceLoginResponse() / ApproveDeviceLoginResponse.new instead')
  static ApproveDeviceLoginResponse create() => ApproveDeviceLoginResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      ApproveDeviceLoginResponse._();
  @$core.override
  ApproveDeviceLoginResponse createEmptyInstance() =>
      ApproveDeviceLoginResponse._();
  @$core.pragma('dart2js:noInline')
  static ApproveDeviceLoginResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ApproveDeviceLoginResponse>(
          ApproveDeviceLoginResponse.$_createMessage);
  static ApproveDeviceLoginResponse? _defaultInstance;
}

/// AccountDeviceAttestation 是 Controller 对“同一账号的控制端公钥 + 目标 daemon”
/// 的短期 Ed25519 背书。它不授予 terminal 权限；daemon 仍须校验后自行签发 Grant。
class AccountDeviceAttestation extends $pb.GeneratedMessage {
  factory AccountDeviceAttestation({
    $core.String? accountId,
    $core.String? daemonId,
    $core.List<$core.int>? clientPublicKey,
    $0.Timestamp? issuedAt,
    $0.Timestamp? expiresAt,
    $core.String? keyId,
    $core.List<$core.int>? signature,
  }) {
    final result = AccountDeviceAttestation._();
    if (accountId != null) result.accountId = accountId;
    if (daemonId != null) result.daemonId = daemonId;
    if (clientPublicKey != null) result.clientPublicKey = clientPublicKey;
    if (issuedAt != null) result.issuedAt = issuedAt;
    if (expiresAt != null) result.expiresAt = expiresAt;
    if (keyId != null) result.keyId = keyId;
    if (signature != null) result.signature = signature;
    return result;
  }

  AccountDeviceAttestation._();

  factory AccountDeviceAttestation.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AccountDeviceAttestation()..mergeFromBuffer(data, registry);
  factory AccountDeviceAttestation.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AccountDeviceAttestation()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AccountDeviceAttestation',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: AccountDeviceAttestation.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'accountId')
    ..aOS(2, _omitFieldNames ? '' : 'daemonId')
    ..a<$core.List<$core.int>>(
        3, _omitFieldNames ? '' : 'clientPublicKey', $pb.PbFieldType.OY)
    ..aOM<$0.Timestamp>(4, _omitFieldNames ? '' : 'issuedAt',
        subBuilder: $0.Timestamp.$_createMessage)
    ..aOM<$0.Timestamp>(5, _omitFieldNames ? '' : 'expiresAt',
        subBuilder: $0.Timestamp.$_createMessage)
    ..aOS(6, _omitFieldNames ? '' : 'keyId')
    ..a<$core.List<$core.int>>(
        7, _omitFieldNames ? '' : 'signature', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AccountDeviceAttestation clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AccountDeviceAttestation copyWith(
          void Function(AccountDeviceAttestation) updates) =>
      super.copyWith((message) => updates(message as AccountDeviceAttestation))
          as AccountDeviceAttestation;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use AccountDeviceAttestation() / AccountDeviceAttestation.new instead')
  static AccountDeviceAttestation create() => AccountDeviceAttestation._();
  static $pb.GeneratedMessage $_createMessage() => AccountDeviceAttestation._();
  @$core.override
  AccountDeviceAttestation createEmptyInstance() =>
      AccountDeviceAttestation._();
  @$core.pragma('dart2js:noInline')
  static AccountDeviceAttestation getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AccountDeviceAttestation>(
          AccountDeviceAttestation.$_createMessage);
  static AccountDeviceAttestation? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get accountId => $_getSZ(0);
  @$pb.TagNumber(1)
  set accountId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasAccountId() => $_has(0);
  @$pb.TagNumber(1)
  void clearAccountId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get daemonId => $_getSZ(1);
  @$pb.TagNumber(2)
  set daemonId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDaemonId() => $_has(1);
  @$pb.TagNumber(2)
  void clearDaemonId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.List<$core.int> get clientPublicKey => $_getN(2);
  @$pb.TagNumber(3)
  set clientPublicKey($core.List<$core.int> value) => $_setBytes(2, value);
  @$pb.TagNumber(3)
  $core.bool hasClientPublicKey() => $_has(2);
  @$pb.TagNumber(3)
  void clearClientPublicKey() => $_clearField(3);

  @$pb.TagNumber(4)
  $0.Timestamp get issuedAt => $_getN(3);
  @$pb.TagNumber(4)
  set issuedAt($0.Timestamp value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasIssuedAt() => $_has(3);
  @$pb.TagNumber(4)
  void clearIssuedAt() => $_clearField(4);
  @$pb.TagNumber(4)
  $0.Timestamp ensureIssuedAt() => $_ensure(3);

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

  @$pb.TagNumber(6)
  $core.String get keyId => $_getSZ(5);
  @$pb.TagNumber(6)
  set keyId($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasKeyId() => $_has(5);
  @$pb.TagNumber(6)
  void clearKeyId() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.List<$core.int> get signature => $_getN(6);
  @$pb.TagNumber(7)
  set signature($core.List<$core.int> value) => $_setBytes(6, value);
  @$pb.TagNumber(7)
  $core.bool hasSignature() => $_has(6);
  @$pb.TagNumber(7)
  void clearSignature() => $_clearField(7);
}

class IssueAccountDeviceAttestationRequest extends $pb.GeneratedMessage {
  factory IssueAccountDeviceAttestationRequest({
    $core.String? daemonId,
    $core.List<$core.int>? clientPublicKey,
  }) {
    final result = IssueAccountDeviceAttestationRequest._();
    if (daemonId != null) result.daemonId = daemonId;
    if (clientPublicKey != null) result.clientPublicKey = clientPublicKey;
    return result;
  }

  IssueAccountDeviceAttestationRequest._();

  factory IssueAccountDeviceAttestationRequest.fromBuffer(
          $core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      IssueAccountDeviceAttestationRequest()..mergeFromBuffer(data, registry);
  factory IssueAccountDeviceAttestationRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      IssueAccountDeviceAttestationRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'IssueAccountDeviceAttestationRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance: IssueAccountDeviceAttestationRequest.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'daemonId')
    ..a<$core.List<$core.int>>(
        2, _omitFieldNames ? '' : 'clientPublicKey', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  IssueAccountDeviceAttestationRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  IssueAccountDeviceAttestationRequest copyWith(
          void Function(IssueAccountDeviceAttestationRequest) updates) =>
      super.copyWith((message) =>
              updates(message as IssueAccountDeviceAttestationRequest))
          as IssueAccountDeviceAttestationRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use IssueAccountDeviceAttestationRequest() / IssueAccountDeviceAttestationRequest.new instead')
  static IssueAccountDeviceAttestationRequest create() =>
      IssueAccountDeviceAttestationRequest._();
  static $pb.GeneratedMessage $_createMessage() =>
      IssueAccountDeviceAttestationRequest._();
  @$core.override
  IssueAccountDeviceAttestationRequest createEmptyInstance() =>
      IssueAccountDeviceAttestationRequest._();
  @$core.pragma('dart2js:noInline')
  static IssueAccountDeviceAttestationRequest getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<
              IssueAccountDeviceAttestationRequest>(
          IssueAccountDeviceAttestationRequest.$_createMessage);
  static IssueAccountDeviceAttestationRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get daemonId => $_getSZ(0);
  @$pb.TagNumber(1)
  set daemonId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasDaemonId() => $_has(0);
  @$pb.TagNumber(1)
  void clearDaemonId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.List<$core.int> get clientPublicKey => $_getN(1);
  @$pb.TagNumber(2)
  set clientPublicKey($core.List<$core.int> value) => $_setBytes(1, value);
  @$pb.TagNumber(2)
  $core.bool hasClientPublicKey() => $_has(1);
  @$pb.TagNumber(2)
  void clearClientPublicKey() => $_clearField(2);
}

class IssueAccountDeviceAttestationResponse extends $pb.GeneratedMessage {
  factory IssueAccountDeviceAttestationResponse({
    AccountDeviceAttestation? attestation,
  }) {
    final result = IssueAccountDeviceAttestationResponse._();
    if (attestation != null) result.attestation = attestation;
    return result;
  }

  IssueAccountDeviceAttestationResponse._();

  factory IssueAccountDeviceAttestationResponse.fromBuffer(
          $core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      IssueAccountDeviceAttestationResponse()..mergeFromBuffer(data, registry);
  factory IssueAccountDeviceAttestationResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      IssueAccountDeviceAttestationResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'IssueAccountDeviceAttestationResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'anytty.cloud.v1'),
      createEmptyInstance:
          IssueAccountDeviceAttestationResponse.$_createMessage)
    ..aOM<AccountDeviceAttestation>(1, _omitFieldNames ? '' : 'attestation',
        subBuilder: AccountDeviceAttestation.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  IssueAccountDeviceAttestationResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  IssueAccountDeviceAttestationResponse copyWith(
          void Function(IssueAccountDeviceAttestationResponse) updates) =>
      super.copyWith((message) =>
              updates(message as IssueAccountDeviceAttestationResponse))
          as IssueAccountDeviceAttestationResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use IssueAccountDeviceAttestationResponse() / IssueAccountDeviceAttestationResponse.new instead')
  static IssueAccountDeviceAttestationResponse create() =>
      IssueAccountDeviceAttestationResponse._();
  static $pb.GeneratedMessage $_createMessage() =>
      IssueAccountDeviceAttestationResponse._();
  @$core.override
  IssueAccountDeviceAttestationResponse createEmptyInstance() =>
      IssueAccountDeviceAttestationResponse._();
  @$core.pragma('dart2js:noInline')
  static IssueAccountDeviceAttestationResponse getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<
              IssueAccountDeviceAttestationResponse>(
          IssueAccountDeviceAttestationResponse.$_createMessage);
  static IssueAccountDeviceAttestationResponse? _defaultInstance;

  @$pb.TagNumber(1)
  AccountDeviceAttestation get attestation => $_getN(0);
  @$pb.TagNumber(1)
  set attestation(AccountDeviceAttestation value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasAttestation() => $_has(0);
  @$pb.TagNumber(1)
  void clearAttestation() => $_clearField(1);
  @$pb.TagNumber(1)
  AccountDeviceAttestation ensureAttestation() => $_ensure(0);
}

/// AccountService 是账号、credential、Access JWT 和 Refresh token 的唯一公共应用 API。
class AccountServiceApi {
  final $pb.RpcClient _client;

  AccountServiceApi(this._client);

  $async.Future<LoginAccountResponse> login(
          $pb.ClientContext? ctx, LoginAccountRequest request) =>
      _client.invoke<LoginAccountResponse>(
          ctx, 'AccountService', 'Login', request, LoginAccountResponse());
  $async.Future<RefreshAccountTokenResponse> refresh(
          $pb.ClientContext? ctx, RefreshAccountTokenRequest request) =>
      _client.invoke<RefreshAccountTokenResponse>(ctx, 'AccountService',
          'Refresh', request, RefreshAccountTokenResponse());
  $async.Future<LogoutAccountResponse> logout(
          $pb.ClientContext? ctx, LogoutAccountRequest request) =>
      _client.invoke<LogoutAccountResponse>(
          ctx, 'AccountService', 'Logout', request, LogoutAccountResponse());
  $async.Future<GetCurrentAccountResponse> getCurrent(
          $pb.ClientContext? ctx, GetCurrentAccountRequest request) =>
      _client.invoke<GetCurrentAccountResponse>(ctx, 'AccountService',
          'GetCurrent', request, GetCurrentAccountResponse());
  $async.Future<ListAccountRefreshTokensResponse> listRefreshTokens(
          $pb.ClientContext? ctx, ListAccountRefreshTokensRequest request) =>
      _client.invoke<ListAccountRefreshTokensResponse>(ctx, 'AccountService',
          'ListRefreshTokens', request, ListAccountRefreshTokensResponse());
  $async.Future<ChangeAccountPasswordResponse> changePassword(
          $pb.ClientContext? ctx, ChangeAccountPasswordRequest request) =>
      _client.invoke<ChangeAccountPasswordResponse>(ctx, 'AccountService',
          'ChangePassword', request, ChangeAccountPasswordResponse());
  $async.Future<RedeemAccountSetupResponse> redeemAccountSetup(
          $pb.ClientContext? ctx, RedeemAccountSetupRequest request) =>
      _client.invoke<RedeemAccountSetupResponse>(ctx, 'AccountService',
          'RedeemAccountSetup', request, RedeemAccountSetupResponse());
  $async.Future<RevokeAccountRefreshTokenResponse> revokeRefreshToken(
          $pb.ClientContext? ctx, RevokeAccountRefreshTokenRequest request) =>
      _client.invoke<RevokeAccountRefreshTokenResponse>(ctx, 'AccountService',
          'RevokeRefreshToken', request, RevokeAccountRefreshTokenResponse());
  $async.Future<ListAccountClientSubjectsResponse> listClientSubjects(
          $pb.ClientContext? ctx, ListAccountClientSubjectsRequest request) =>
      _client.invoke<ListAccountClientSubjectsResponse>(ctx, 'AccountService',
          'ListClientSubjects', request, ListAccountClientSubjectsResponse());
  $async.Future<RevokeAccountClientSubjectResponse> revokeClientSubject(
          $pb.ClientContext? ctx, RevokeAccountClientSubjectRequest request) =>
      _client.invoke<RevokeAccountClientSubjectResponse>(ctx, 'AccountService',
          'RevokeClientSubject', request, RevokeAccountClientSubjectResponse());
  $async.Future<DeleteAccountResponse> deleteAccount(
          $pb.ClientContext? ctx, DeleteAccountRequest request) =>
      _client.invoke<DeleteAccountResponse>(ctx, 'AccountService',
          'DeleteAccount', request, DeleteAccountResponse());
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
