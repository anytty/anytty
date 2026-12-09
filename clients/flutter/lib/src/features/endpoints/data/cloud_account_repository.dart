import 'dart:async';

import '../../../generated/proto/apipb/common.pb.dart' show ApiError;
import '../../../generated/proto/bindingpb/client_binding.pb.dart';
import '../../../native/anytty_runtime.dart';
import '../../../native/binding_operation.dart';
import '../../../native/request_id.dart';
import 'endpoint_repository.dart' show AnyttyOperationException;

abstract interface class CloudAccountRepositoryApi {
  Future<CloudAccountStatusResult> getStatus();

  Future<CloudAccountLoginStartResult> startLogin({
    String deviceName = '',
    String controllerOrigin = '',
  });

  Future<CloudAccountLoginPollResult> pollLogin({
    required String deviceCode,
    String controllerOrigin = '',
    Future<void>? cancelWhen,
  });

  Future<CloudAccountStatusResult> loginWithPassword({
    required String login,
    required String password,
    String controllerOrigin = '',
  });

  Future<bool> approveDeviceLogin({
    required String userCode,
    bool allow = true,
  });

  Future<CloudAccountLogoutResult> logout({bool allSessions = false});

  Future<CloudAccountDevicesSyncResult> syncDevices({Future<void>? cancelWhen});

  Future<SelfRelayConfig> getSelfRelayConfig();

  Future<SelfRelayConfig> setSelfRelayConfig(SelfRelayConfig config);
}

final class CloudAccountRepository implements CloudAccountRepositoryApi {
  CloudAccountRepository(this._runtime);

  final AnyttyEngineRuntime _runtime;
  Future<CloudAccountDevicesSyncResult>? _inFlightSync;

  @override
  Future<CloudAccountStatusResult> getStatus() async {
    final result = await runBindingOperation<CloudAccountStatusResult>(
      runtime: _runtime,
      begin: () => _runtime.command(
        EngineCommand(
          cloudAccountStatusGet: CloudAccountStatusGetRequest(
            requestId: newRequestId(),
          ),
        ),
      ),
      select: (event) =>
          event.whichEvent() == EventEnvelope_Event.cloudAccountStatusGet
          ? event.cloudAccountStatusGet.deepCopy()
          : null,
      operationHandle: (value) => value.operationHandle.toInt(),
      timeoutMessage: 'Cloud account status request timed out',
      timeout: const Duration(seconds: 15),
    );
    _throwResultError(
      result.hasError(),
      result.error,
      'Cloud account status request failed',
    );
    return result;
  }

  @override
  Future<CloudAccountLoginStartResult> startLogin({
    String deviceName = '',
    String controllerOrigin = '',
  }) async {
    final result = await runBindingOperation<CloudAccountLoginStartResult>(
      runtime: _runtime,
      begin: () => _runtime.command(
        EngineCommand(
          cloudAccountLoginStart: CloudAccountLoginStartRequest(
            requestId: newRequestId(),
            deviceName: deviceName.trim(),
            controllerOrigin: controllerOrigin.trim(),
          ),
        ),
      ),
      select: (event) =>
          event.whichEvent() == EventEnvelope_Event.cloudAccountLoginStart
          ? event.cloudAccountLoginStart.deepCopy()
          : null,
      operationHandle: (value) => value.operationHandle.toInt(),
      timeoutMessage: 'Cloud login start timed out',
      timeout: const Duration(seconds: 30),
    );
    _throwResultError(
      result.hasError(),
      result.error,
      'Could not start Cloud login',
    );
    if (result.deviceCode.trim().isEmpty ||
        result.userCode.trim().isEmpty ||
        result.verificationUri.trim().isEmpty) {
      throw const AnyttyOperationException(
        'Cloud login start response was incomplete',
      );
    }
    return result;
  }

  @override
  Future<CloudAccountLoginPollResult> pollLogin({
    required String deviceCode,
    String controllerOrigin = '',
    Future<void>? cancelWhen,
  }) async {
    final code = deviceCode.trim();
    if (code.isEmpty) {
      throw const AnyttyOperationException('Device code is required');
    }
    final result = await runBindingOperation<CloudAccountLoginPollResult>(
      runtime: _runtime,
      begin: () => _runtime.command(
        EngineCommand(
          cloudAccountLoginPoll: CloudAccountLoginPollRequest(
            requestId: newRequestId(),
            deviceCode: code,
            controllerOrigin: controllerOrigin.trim(),
          ),
        ),
      ),
      select: (event) =>
          event.whichEvent() == EventEnvelope_Event.cloudAccountLoginPoll
          ? event.cloudAccountLoginPoll.deepCopy()
          : null,
      operationHandle: (value) => value.operationHandle.toInt(),
      timeoutMessage: 'Cloud login poll timed out',
      timeout: const Duration(seconds: 30),
      cancelWhen: cancelWhen,
    );
    _throwResultError(
      result.hasError(),
      result.error,
      'Could not check Cloud login status',
    );
    return result;
  }

  @override
  Future<CloudAccountStatusResult> loginWithPassword({
    required String login,
    required String password,
    String controllerOrigin = '',
  }) async {
    final trimmedLogin = login.trim();
    if (trimmedLogin.isEmpty || password.isEmpty) {
      throw const AnyttyOperationException(
        'Email and password are required',
      );
    }
    final result = await runBindingOperation<CloudAccountPasswordLoginResult>(
      runtime: _runtime,
      begin: () => _runtime.command(
        EngineCommand(
          cloudAccountPasswordLogin: CloudAccountPasswordLoginRequest(
            requestId: newRequestId(),
            login: trimmedLogin,
            password: password,
            controllerOrigin: controllerOrigin.trim(),
          ),
        ),
      ),
      select: (event) =>
          event.whichEvent() == EventEnvelope_Event.cloudAccountPasswordLogin
          ? event.cloudAccountPasswordLogin.deepCopy()
          : null,
      operationHandle: (value) => value.operationHandle.toInt(),
      timeoutMessage: 'Cloud sign-in timed out',
      timeout: const Duration(seconds: 30),
    );
    _throwResultError(
      result.hasError(),
      result.error,
      'Cloud sign-in failed',
    );
    if (!result.hasAccount() || !result.account.signedIn) {
      throw const AnyttyOperationException(
        'Cloud sign-in response was incomplete',
      );
    }
    return result.account.deepCopy();
  }

  @override
  Future<bool> approveDeviceLogin({
    required String userCode,
    bool allow = true,
  }) async {
    final normalizedCode = userCode.trim().toUpperCase();
    if (normalizedCode.isEmpty) {
      throw const AnyttyOperationException('Confirmation code is required');
    }
    final result = await runBindingOperation<CloudAccountDeviceApproveResult>(
      runtime: _runtime,
      begin: () => _runtime.command(
        EngineCommand(
          cloudAccountDeviceApprove: CloudAccountDeviceApproveRequest(
            requestId: newRequestId(),
            userCode: normalizedCode,
            allow: allow,
          ),
        ),
      ),
      select: (event) =>
          event.whichEvent() == EventEnvelope_Event.cloudAccountDeviceApprove
          ? event.cloudAccountDeviceApprove.deepCopy()
          : null,
      operationHandle: (value) => value.operationHandle.toInt(),
      timeoutMessage: 'Device login approval timed out',
      timeout: const Duration(seconds: 20),
    );
    _throwResultError(
      result.hasError(),
      result.error,
      'Device login approval failed',
    );
    return result.approved;
  }

  @override
  Future<CloudAccountLogoutResult> logout({bool allSessions = false}) async {
    final result = await runBindingOperation<CloudAccountLogoutResult>(
      runtime: _runtime,
      begin: () => _runtime.command(
        EngineCommand(
          cloudAccountLogout: CloudAccountLogoutRequest(
            requestId: newRequestId(),
            allSessions: allSessions,
          ),
        ),
      ),
      select: (event) =>
          event.whichEvent() == EventEnvelope_Event.cloudAccountLogout
          ? event.cloudAccountLogout.deepCopy()
          : null,
      operationHandle: (value) => value.operationHandle.toInt(),
      timeoutMessage: 'Cloud logout timed out',
      timeout: const Duration(seconds: 20),
    );
    _throwResultError(
      result.hasError(),
      result.error,
      'Cloud logout failed',
    );
    return result;
  }

  @override
  Future<CloudAccountDevicesSyncResult> syncDevices({
    Future<void>? cancelWhen,
  }) {
    final existing = _inFlightSync;
    if (existing != null) {
      if (cancelWhen == null) return existing;
      return Future.any<CloudAccountDevicesSyncResult>([
        existing,
        cancelWhen.then<CloudAccountDevicesSyncResult>(
          (_) => throw const BindingOperationCancelledException(),
        ),
      ]);
    }
    late final Future<CloudAccountDevicesSyncResult> future;
    future = _runSyncDevices(cancelWhen: cancelWhen).whenComplete(() {
      if (identical(_inFlightSync, future)) {
        _inFlightSync = null;
      }
    });
    _inFlightSync = future;
    return future;
  }

  Future<CloudAccountDevicesSyncResult> _runSyncDevices({
    Future<void>? cancelWhen,
  }) async {
    final result = await runBindingOperation<CloudAccountDevicesSyncResult>(
      runtime: _runtime,
      begin: () => _runtime.command(
        EngineCommand(
          cloudAccountDevicesSync: CloudAccountDevicesSyncRequest(
            requestId: newRequestId(),
          ),
        ),
      ),
      select: (event) =>
          event.whichEvent() == EventEnvelope_Event.cloudAccountDevicesSync
          ? event.cloudAccountDevicesSync.deepCopy()
          : null,
      operationHandle: (value) => value.operationHandle.toInt(),
      timeoutMessage: 'Cloud device sync timed out',
      timeout: const Duration(seconds: 60),
      cancelWhen: cancelWhen,
    );
    _throwResultError(
      result.hasError(),
      result.error,
      'Cloud device sync failed',
    );
    return result;
  }

  @override
  Future<SelfRelayConfig> getSelfRelayConfig() async {
    final result = await runBindingOperation<SelfRelayConfigResult>(
      runtime: _runtime,
      begin: () => _runtime.command(
        EngineCommand(
          selfRelayConfigGet: SelfRelayConfigGetRequest(
            requestId: newRequestId(),
          ),
        ),
      ),
      select: (event) =>
          event.whichEvent() == EventEnvelope_Event.selfRelayConfigGet
          ? event.selfRelayConfigGet.deepCopy()
          : null,
      operationHandle: (value) => value.operationHandle.toInt(),
      timeoutMessage: 'Self-hosted relay config request timed out',
      timeout: const Duration(seconds: 15),
    );
    _throwResultError(
      result.hasError(),
      result.error,
      'Could not load self-hosted relay config',
    );
    return result.hasConfig() ? result.config.deepCopy() : SelfRelayConfig();
  }

  @override
  Future<SelfRelayConfig> setSelfRelayConfig(SelfRelayConfig config) async {
    final result = await runBindingOperation<SelfRelayConfigResult>(
      runtime: _runtime,
      begin: () => _runtime.command(
        EngineCommand(
          selfRelayConfigSet: SelfRelayConfigSetRequest(
            requestId: newRequestId(),
            config: config.deepCopy(),
          ),
        ),
      ),
      select: (event) =>
          event.whichEvent() == EventEnvelope_Event.selfRelayConfigSet
          ? event.selfRelayConfigSet.deepCopy()
          : null,
      operationHandle: (value) => value.operationHandle.toInt(),
      timeoutMessage: 'Self-hosted relay config update timed out',
      timeout: const Duration(seconds: 15),
    );
    _throwResultError(
      result.hasError(),
      result.error,
      'Could not save self-hosted relay config',
    );
    return result.hasConfig() ? result.config.deepCopy() : SelfRelayConfig();
  }

  void _throwResultError(bool hasError, ApiError error, String fallback) {
    if (!hasError) return;
    throw AnyttyOperationException(
      error.message.isEmpty ? fallback : error.message,
    );
  }
}
