import 'dart:async';

import 'package:anytty_native/src/features/endpoints/data/cloud_account_repository.dart';
import 'package:anytty_native/src/features/endpoints/data/endpoint_repository.dart';
import 'package:anytty_native/src/generated/proto/apipb/application.pb.dart'
    show CommandEnvelope;
import 'package:anytty_native/src/generated/proto/apipb/common.pb.dart';
import 'package:anytty_native/src/generated/proto/bindingpb/client_binding.pb.dart';
import 'package:anytty_native/src/native/anytty_runtime.dart';
import 'package:anytty_native/src/native/client_credential_store.dart';
import 'package:anytty_native/src/native/endpoint_registry_platform.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('CloudAccountRepository dispatches all Cloud Account and Self-Relay commands and releases handles', () async {
    final runtime = _FakeCloudRuntime();
    final repo = CloudAccountRepository(runtime);

    final status = await repo.getStatus();
    expect(status.signedIn, isFalse);

    final started = await repo.startLogin(deviceName: 'Pixel 9');
    expect(started.userCode, 'WXYZ-1234');
    expect(started.deviceCode, 'dev-code-9');
    expect(started.verificationUri, 'https://cloud.anytty.com/device');

    final poll = await repo.pollLogin(deviceCode: started.deviceCode);
    expect(poll.status, 'approved');
    expect(poll.account.accountId, 'acct-1');

    final pwAccount = await repo.loginWithPassword(
      login: ' alice@example.com ',
      password: 'secret-password',
    );
    expect(pwAccount.signedIn, isTrue);
    expect(pwAccount.accountId, 'acct-pw');
    expect(runtime.lastPasswordLogin, 'alice@example.com');
    expect(runtime.lastPasswordSecret, 'secret-password');

    final approved = await repo.approveDeviceLogin(
      userCode: ' abcd-efgh ',
      allow: true,
    );
    expect(approved, isTrue);
    expect(runtime.lastApproveCode, 'ABCD-EFGH');
    expect(runtime.lastApproveAllow, isTrue);

    final denied = await repo.approveDeviceLogin(
      userCode: 'WXYZ-9999',
      allow: false,
    );
    expect(denied, isFalse);
    expect(runtime.lastApproveCode, 'WXYZ-9999');
    expect(runtime.lastApproveAllow, isFalse);

    final sync = await repo.syncDevices();
    expect(sync.pairedCount, 2);
    expect(sync.alreadySyncedCount, 1);
    expect(sync.offlineCount, 1);

    final logout = await repo.logout();
    expect(logout.removedEndpoints, 2);
    expect(logout.removedCredentials, 2);

    final initialRelay = await repo.getSelfRelayConfig();
    expect(initialRelay.enabled, isFalse);

    final savedRelay = await repo.setSelfRelayConfig(
      SelfRelayConfig(
        enabled: true,
        endpoint: 'relay.example.com:41102',
        token: 'tok-1',
      ),
    );
    expect(savedRelay.enabled, isTrue);
    expect(savedRelay.endpoint, 'relay.example.com:41102');
    expect(savedRelay.token, 'tok-1');

    expect(runtime.released, hasLength(10));
  });

  test('CloudAccountRepository validates loginWithPassword and approveDeviceLogin errors', () async {
    final runtime = _FakeCloudRuntime()..failPasswordLogin = true;
    final repo = CloudAccountRepository(runtime);

    await expectLater(
      repo.loginWithPassword(login: '   ', password: 'pw'),
      throwsA(isA<AnyttyOperationException>()),
    );
    await expectLater(
      repo.loginWithPassword(login: 'alice@example.com', password: ''),
      throwsA(isA<AnyttyOperationException>()),
    );
    await expectLater(
      repo.loginWithPassword(login: 'alice@example.com', password: 'wrong'),
      throwsA(
        isA<AnyttyOperationException>().having(
          (e) => e.message,
          'message',
          contains('invalid email or password'),
        ),
      ),
    );
    await expectLater(
      repo.approveDeviceLogin(userCode: '   '),
      throwsA(isA<AnyttyOperationException>()),
    );
  });

  test('CloudAccountRepository surfaces Go ApiError as AnyttyOperationException', () async {
    final runtime = _FakeCloudRuntime()..failSetRelay = true;
    final repo = CloudAccountRepository(runtime);

    await expectLater(
      repo.setSelfRelayConfig(
        SelfRelayConfig(enabled: true, endpoint: 'a:1,b:2'),
      ),
      throwsA(
        isA<AnyttyOperationException>().having(
          (e) => e.message,
          'message',
          contains('single endpoint'),
        ),
      ),
    );
  });

  test('FlutterClientPlatform persists opaque app state in secure storage and validates keys', () async {
    final secure = _MemorySecureStore();
    final platform = FlutterClientPlatform(
      registryStore: _MemoryBlobStore(),
      accessCredentials: ClientAccessCredentialStore(storage: secure),
      appStateStore: secure,
    );

    final missing = await platform.handle(
      PlatformRequest(
        requestId: Int64(1),
        appStateLoad: AppStateLoadRequest(key: 'cloud_account_session'),
      ),
    );
    expect(missing.hasError(), isFalse);
    expect(missing.appState.found, isFalse);

    final stored = await platform.handle(
      PlatformRequest(
        requestId: Int64(2),
        appStateStore: AppStateStoreRequest(
          key: 'cloud_account_session',
          payload: [10, 20, 30],
        ),
      ),
    );
    expect(stored.hasError(), isFalse);

    final loaded = await platform.handle(
      PlatformRequest(
        requestId: Int64(3),
        appStateLoad: AppStateLoadRequest(key: 'cloud_account_session'),
      ),
    );
    expect(loaded.hasError(), isFalse);
    expect(loaded.appState.found, isTrue);
    expect(loaded.appState.payload, [10, 20, 30]);

    final deleted = await platform.handle(
      PlatformRequest(
        requestId: Int64(4),
        appStateStore: AppStateStoreRequest(
          key: 'cloud_account_session',
          delete: true,
        ),
      ),
    );
    expect(deleted.hasError(), isFalse);

    final afterDelete = await platform.handle(
      PlatformRequest(
        requestId: Int64(5),
        appStateLoad: AppStateLoadRequest(key: 'cloud_account_session'),
      ),
    );
    expect(afterDelete.appState.found, isFalse);

    final badKey = await platform.handle(
      PlatformRequest(
        requestId: Int64(6),
        appStateLoad: AppStateLoadRequest(key: '../escape'),
      ),
    );
    expect(badKey.error.code, ApiErrorCode.API_ERROR_CODE_INVALID_REQUEST);
  });

  test('ClientAccessCredentialStore preserves backupCloudEdgeLocators and accountRoute', () async {
    final secure = _MemorySecureStore();
    final store = ClientAccessCredentialStore(storage: secure);
    await store.prepareRecord('account-abc', 'daemon-1');
    await store.bindRecord(
      credentialRef: 'account-abc',
      endpointId: 'daemon-1',
      capabilityGrant: 'grant-v1',
      cloudRouteGrant: [1, 2],
      cloudEdgeLocator: [3, 4],
      backupCloudEdgeLocators: [
        [5, 6],
        [7, 8],
      ],
      accountRoute: [9, 10, 11],
    );

    final resolved = await store.resolveRecord('account-abc', 'daemon-1');
    expect(resolved.backupCloudEdgeLocators, [
      [5, 6],
      [7, 8],
    ]);
    expect(resolved.accountRoute, [9, 10, 11]);
  });

  test('CloudAccountRepository coalesces overlapping syncDevices calls into one command', () async {
    final runtime = _FakeCloudRuntime()..holdSyncCompleter = Completer<void>();
    final repo = CloudAccountRepository(runtime);

    final first = repo.syncDevices();
    final second = repo.syncDevices();

    expect(runtime.syncCommandCount, 1);

    runtime.holdSyncCompleter!.complete();
    final results = await Future.wait([first, second]);
    expect(results[0].pairedCount, 2);
    expect(results[1].pairedCount, 2);
    expect(runtime.syncCommandCount, 1);

    // Subsequent call after completion starts a fresh command.
    runtime.holdSyncCompleter = null;
    await repo.syncDevices();
    expect(runtime.syncCommandCount, 2);
  });
}

final class _FakeCloudRuntime implements AnyttyEngineRuntime {
  final _events = StreamController<EventEnvelope>.broadcast();
  final _foreground = StreamController<int>.broadcast();
  final List<int> released = [];
  int _nextHandle = 100;
  bool failSetRelay = false;
  bool failPasswordLogin = false;
  Completer<void>? holdSyncCompleter;
  int syncCommandCount = 0;
  String? lastPasswordLogin;
  String? lastPasswordSecret;
  String? lastApproveCode;
  bool? lastApproveAllow;

  @override
  Stream<EventEnvelope> get events => _events.stream;

  @override
  Stream<int> get foregroundResumes => _foreground.stream;

  @override
  int command(EngineCommand command) {
    final handle = ++_nextHandle;
    if (command.whichCommand() == EngineCommand_Command.cloudAccountDevicesSync) {
      syncCommandCount += 1;
    }
    scheduleMicrotask(() {
      switch (command.whichCommand()) {
        case EngineCommand_Command.cloudAccountStatusGet:
          _events.add(
            EventEnvelope(
              cloudAccountStatusGet: CloudAccountStatusResult(
                requestId: command.cloudAccountStatusGet.requestId,
                operationHandle: Int64(handle),
                signedIn: false,
              ),
            ),
          );
        case EngineCommand_Command.cloudAccountLoginStart:
          _events.add(
            EventEnvelope(
              cloudAccountLoginStart: CloudAccountLoginStartResult(
                requestId: command.cloudAccountLoginStart.requestId,
                operationHandle: Int64(handle),
                deviceCode: 'dev-code-9',
                userCode: 'WXYZ-1234',
                verificationUri: 'https://cloud.anytty.com/device',
                intervalSeconds: 5,
                controllerOrigin: 'https://cloud.anytty.com',
              ),
            ),
          );
        case EngineCommand_Command.cloudAccountLoginPoll:
          _events.add(
            EventEnvelope(
              cloudAccountLoginPoll: CloudAccountLoginPollResult(
                requestId: command.cloudAccountLoginPoll.requestId,
                operationHandle: Int64(handle),
                status: 'approved',
                account: CloudAccountStatusResult(
                  signedIn: true,
                  accountId: 'acct-1',
                  email: 'user@example.com',
                ),
              ),
            ),
          );
        case EngineCommand_Command.cloudAccountPasswordLogin:
          final req = command.cloudAccountPasswordLogin;
          lastPasswordLogin = req.login;
          lastPasswordSecret = req.password;
          if (failPasswordLogin) {
            _events.add(
              EventEnvelope(
                cloudAccountPasswordLogin: CloudAccountPasswordLoginResult(
                  requestId: req.requestId,
                  operationHandle: Int64(handle),
                  error: ApiError(
                    code: ApiErrorCode.API_ERROR_CODE_UNAUTHORIZED,
                    message: 'invalid email or password',
                  ),
                ),
              ),
            );
          } else {
            _events.add(
              EventEnvelope(
                cloudAccountPasswordLogin: CloudAccountPasswordLoginResult(
                  requestId: req.requestId,
                  operationHandle: Int64(handle),
                  account: CloudAccountStatusResult(
                    signedIn: true,
                    accountId: 'acct-pw',
                    email: req.login,
                    displayName: 'Alice',
                  ),
                ),
              ),
            );
          }
        case EngineCommand_Command.cloudAccountDeviceApprove:
          final req = command.cloudAccountDeviceApprove;
          lastApproveCode = req.userCode;
          lastApproveAllow = req.allow;
          _events.add(
            EventEnvelope(
              cloudAccountDeviceApprove: CloudAccountDeviceApproveResult(
                requestId: req.requestId,
                operationHandle: Int64(handle),
                approved: req.allow,
              ),
            ),
          );
        case EngineCommand_Command.cloudAccountDevicesSync:
          final syncGate = holdSyncCompleter;
          void emitSync() {
            _events.add(
              EventEnvelope(
                cloudAccountDevicesSync: CloudAccountDevicesSyncResult(
                  requestId: command.cloudAccountDevicesSync.requestId,
                  operationHandle: Int64(handle),
                  pairedCount: 2,
                  alreadySyncedCount: 1,
                  offlineCount: 1,
                ),
              ),
            );
          }
          if (syncGate != null) {
            syncGate.future.then((_) => emitSync());
          } else {
            emitSync();
          }
        case EngineCommand_Command.cloudAccountLogout:
          _events.add(
            EventEnvelope(
              cloudAccountLogout: CloudAccountLogoutResult(
                requestId: command.cloudAccountLogout.requestId,
                operationHandle: Int64(handle),
                removedRoutes: 2,
                removedEndpoints: 2,
                removedCredentials: 2,
              ),
            ),
          );
        case EngineCommand_Command.selfRelayConfigGet:
          _events.add(
            EventEnvelope(
              selfRelayConfigGet: SelfRelayConfigResult(
                requestId: command.selfRelayConfigGet.requestId,
                operationHandle: Int64(handle),
                config: SelfRelayConfig(enabled: false),
              ),
            ),
          );
        case EngineCommand_Command.selfRelayConfigSet:
          if (failSetRelay) {
            _events.add(
              EventEnvelope(
                selfRelayConfigSet: SelfRelayConfigResult(
                  requestId: command.selfRelayConfigSet.requestId,
                  operationHandle: Int64(handle),
                  error: ApiError(
                    code: ApiErrorCode.API_ERROR_CODE_INVALID_REQUEST,
                    message: 'self-hosted relay supports only a single endpoint',
                  ),
                ),
              ),
            );
          } else {
            _events.add(
              EventEnvelope(
                selfRelayConfigSet: SelfRelayConfigResult(
                  requestId: command.selfRelayConfigSet.requestId,
                  operationHandle: Int64(handle),
                  config: command.selfRelayConfigSet.config.deepCopy(),
                ),
              ),
            );
          }
        default:
          break;
      }
    });
    return handle;
  }

  @override
  void cancel(int operationHandle) {}

  @override
  void closeSession(int sessionHandle) {}

  @override
  int execute(int sessionHandle, CommandEnvelope request) => 0;

  @override
  int openSession(OpenSessionRequest request) => 0;

  @override
  void release(int handle) => released.add(handle);

  @override
  EndpointDemandLease retainEndpointDemand(String endpointId) =>
      EndpointDemandLease(() {});
}

final class _MemoryBlobStore implements EndpointRegistryBlobStore {
  List<int> value = const [];

  @override
  Future<void> clear() async => value = const [];

  @override
  Future<List<int>> load() async => value;

  @override
  Future<void> store(List<int> bytes) async => value = List.of(bytes);
}

final class _MemorySecureStore implements SecureValueStore {
  final Map<String, String> values = {};

  @override
  Future<void> delete(String key) async => values.remove(key);

  @override
  Future<String?> read(String key) async => values[key];

  @override
  Future<void> write(String key, String value) async => values[key] = value;
}
