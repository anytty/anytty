import 'dart:async';

import 'package:anytty_native/src/app/anytty_localizations.dart';
import 'package:anytty_native/src/app/anytty_theme.dart';
import 'package:anytty_native/src/app/providers.dart';
import 'package:anytty_native/src/features/endpoints/data/cloud_account_repository.dart';
import 'package:anytty_native/src/features/endpoints/presentation/cloud_account_sheet.dart';
import 'package:anytty_native/src/features/settings/presentation/settings_screen.dart';
import 'package:anytty_native/src/generated/proto/bindingpb/client_binding.pb.dart';
import 'package:anytty_native/src/generated/proto/remoteauthpb/remote_auth.pb.dart';
import 'package:anytty_native/src/native/external_uri_platform.dart';
import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  setUp(() {
    SharedPreferences.setMockInitialValues({});
  });

  Widget wrapApp(
    Widget child, {
    required _FakeCloudAccountRepository repo,
    _RecordingUriLauncher? launcher,
    Locale locale = const Locale('zh', 'CN'),
  }) {
    return ProviderScope(
      overrides: [
        cloudAccountRepositoryProvider.overrideWith((ref) async => repo),
        if (launcher != null)
          externalUriLauncherProvider.overrideWithValue(launcher),
      ],
      child: MaterialApp(
        locale: locale,
        supportedLocales: AnyttyLocalizations.supportedLocales,
        localizationsDelegates: const [
          AnyttyLocalizations.delegate,
          GlobalMaterialLocalizations.delegate,
          GlobalWidgetsLocalizations.delegate,
          GlobalCupertinoLocalizations.delegate,
        ],
        theme: anyttyTheme(Brightness.dark),
        home: Scaffold(body: child),
      ),
    );
  }

  testWidgets(
    'CloudAccountLoginSheet displays confirmation code, opens browser, polls until approved, and syncs devices',
    (tester) async {
      final repo = _FakeCloudAccountRepository();
      final launcher = _RecordingUriLauncher();
      var poppedResult = false;

      await tester.pumpWidget(
        wrapApp(
          Builder(
            builder: (context) => ElevatedButton(
              onPressed: () async {
                poppedResult = await showCloudAccountLoginSheet(
                  context,
                  pollIntervalOverride: const Duration(milliseconds: 400),
                );
              },
              child: const Text('Open Login'),
            ),
          ),
          repo: repo,
          launcher: launcher,
        ),
      );

      await tester.tap(find.text('Open Login'));
      await tester.pump();
      // Let the bottom sheet slide-in animation finish while first poll waits.
      await tester.pump(const Duration(milliseconds: 350));

      expect(find.byKey(const ValueKey('cloud-login-user-code')), findsOneWidget);
      expect(find.text('ABCD-1234'), findsOneWidget);

      await tester.tap(find.byKey(const ValueKey('cloud-login-open-browser')));
      await tester.pump();
      expect(
        launcher.openedUris.single.toString(),
        'https://cloud.anytty.com/device',
      );

      // Advance timers so poll transitions pending -> approved.
      await tester.pump(const Duration(milliseconds: 450));
      await tester.pump(const Duration(milliseconds: 450));
      await tester.pumpAndSettle();

      expect(poppedResult, isTrue);
      expect(repo.syncCalls, 1);
    },
  );

  testWidgets(
    'CloudAccountPanelSheet shows account summary, syncs on tap, and signs out',
    (tester) async {
      final repo = _FakeCloudAccountRepository()
        ..status = CloudAccountStatusResult(
          signedIn: true,
          accountId: 'acct-42',
          email: 'alice@example.com',
          displayName: 'Alice',
          syncedDeviceCount: 2,
          offlineDeviceCount: 1,
        );

      await tester.pumpWidget(
        wrapApp(
          Builder(
            builder: (context) => ElevatedButton(
              onPressed: () => showCloudAccountPanelSheet(context),
              child: const Text('Open Account'),
            ),
          ),
          repo: repo,
        ),
      );

      await tester.tap(find.text('Open Account'));
      await tester.pumpAndSettle();

      expect(find.text('Alice'), findsOneWidget);
      expect(find.text('alice@example.com'), findsOneWidget);
      expect(find.textContaining('已同步：2 台'), findsOneWidget);
      expect(find.textContaining('离线：1 台'), findsOneWidget);

      await tester.tap(find.byKey(const ValueKey('cloud-account-sync-now')));
      await tester.pumpAndSettle();
      expect(repo.syncCalls, 1);
      expect(
        find.byKey(const ValueKey('cloud-account-sync-message')),
        findsOneWidget,
      );

      await tester.tap(find.byKey(const ValueKey('cloud-account-sign-out')));
      await tester.pumpAndSettle();
      expect(repo.logoutCalls, 1);
    },
  );

  testWidgets(
    'SettingsScreen renders AnyTTY Cloud Account and single Self-Hosted Relay config sections',
    (tester) async {
      final repo = _FakeCloudAccountRepository();

      await tester.pumpWidget(
        wrapApp(const SettingsScreen(), repo: repo),
      );
      await tester.pumpAndSettle();

      expect(
        find.byKey(const ValueKey('settings-cloud-account-card')),
        findsOneWidget,
      );
      expect(
        find.byKey(const ValueKey('settings-self-relay-card')),
        findsOneWidget,
      );
      expect(
        find.text('anytty relay serve --listen :41102 --token <token>'),
        findsOneWidget,
      );

      // Toggle relay on, enter endpoint and optional token, then Save.
      await tester.ensureVisible(
        find.byKey(const ValueKey('self-relay-enabled-switch')),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const ValueKey('self-relay-enabled-switch')));
      await tester.pump();
      await tester.ensureVisible(
        find.byKey(const ValueKey('self-relay-endpoint-field')),
      );
      await tester.enterText(
        find.byKey(const ValueKey('self-relay-endpoint-field')),
        'relay.home.arpa:41102',
      );
      await tester.ensureVisible(
        find.byKey(const ValueKey('self-relay-token-field')),
      );
      await tester.enterText(
        find.byKey(const ValueKey('self-relay-token-field')),
        'my-secret-token',
      );
      await tester.ensureVisible(
        find.byKey(const ValueKey('self-relay-save-button')),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const ValueKey('self-relay-save-button')));
      await tester.pumpAndSettle();

      expect(repo.relayConfig.enabled, isTrue);
      expect(repo.relayConfig.endpoint, 'relay.home.arpa:41102');
      expect(repo.relayConfig.token, 'my-secret-token');

      // Clear resets single endpoint config.
      await tester.ensureVisible(
        find.byKey(const ValueKey('self-relay-clear-button')),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const ValueKey('self-relay-clear-button')));
      await tester.pumpAndSettle();
      expect(repo.relayConfig.enabled, isFalse);
      expect(repo.relayConfig.endpoint, isEmpty);
      expect(repo.relayConfig.token, isEmpty);
    },
  );

  testWidgets(
    'CloudAccountLoginSheet post-login sync completes cleanly after sheet disposal and invalidates providers',
    (tester) async {
      final syncGate = Completer<void>();
      final repo = _FakeCloudAccountRepository()..syncCompleter = syncGate;
      var registryReads = 0;
      var statusReads = 0;

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            cloudAccountRepositoryProvider.overrideWith((ref) async => repo),
            endpointRegistryProvider.overrideWith((ref) async {
              registryReads += 1;
              return EndpointRegistryV1();
            }),
            cloudAccountStatusProvider.overrideWith((ref) async {
              statusReads += 1;
              return repo.getStatus();
            }),
          ],
          child: MaterialApp(
            locale: const Locale('zh', 'CN'),
            supportedLocales: AnyttyLocalizations.supportedLocales,
            localizationsDelegates: const [
              AnyttyLocalizations.delegate,
              GlobalMaterialLocalizations.delegate,
              GlobalWidgetsLocalizations.delegate,
              GlobalCupertinoLocalizations.delegate,
            ],
            theme: anyttyTheme(Brightness.dark),
            home: Scaffold(
              body: Consumer(
                builder: (context, ref, _) {
                  // Actively watch both providers so invalidation triggers rebuilds.
                  ref.watch(endpointRegistryProvider);
                  ref.watch(cloudAccountStatusProvider);
                  return ElevatedButton(
                    onPressed: () => showCloudAccountLoginSheet(
                      context,
                      pollIntervalOverride: const Duration(milliseconds: 20),
                    ),
                    child: const Text('Open Login'),
                  );
                },
              ),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();
      final initialRegistryReads = registryReads;
      final initialStatusReads = statusReads;

      await tester.tap(find.text('Open Login'));
      await tester.pump();
      // Pending poll -> approved poll -> sheet pops while syncGate is still pending.
      await tester.pump(const Duration(milliseconds: 30));
      await tester.pump(const Duration(milliseconds: 30));
      await tester.pumpAndSettle();

      // Sheet widget must already be completely disposed before sync finishes.
      expect(find.byType(CloudAccountLoginSheet), findsNothing);
      expect(repo.syncCalls, 1);

      // Now complete the deferred sync AFTER disposal: must not throw StateError
      // and must invalidate both endpointRegistryProvider and cloudAccountStatusProvider.
      syncGate.complete();
      await tester.pumpAndSettle();

      expect(tester.takeException(), isNull);
      expect(registryReads, greaterThan(initialRegistryReads));
      expect(statusReads, greaterThan(initialStatusReads));
    },
  );

  testWidgets(
    'CloudAccountLoginSheet rejects non-https verification_uri outside loopback and cancels timers on cancel',
    (tester) async {
      final repo = _FakeCloudAccountRepository()
        ..verificationUriOverride = 'http://evil.example/device';
      final launcher = _RecordingUriLauncher();

      await tester.pumpWidget(
        wrapApp(
          Builder(
            builder: (context) => ElevatedButton(
              onPressed: () => showCloudAccountLoginSheet(
                context,
                pollIntervalOverride: const Duration(seconds: 30),
              ),
              child: const Text('Open Login'),
            ),
          ),
          repo: repo,
          launcher: launcher,
        ),
      );

      await tester.tap(find.text('Open Login'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 350));

      await tester.tap(find.byKey(const ValueKey('cloud-login-open-browser')));
      await tester.pump();
      expect(launcher.openedUris, isEmpty);

      // Cancel must cancel the 30s poll timer cleanly so no pending timer remains.
      await tester.tap(find.byKey(const ValueKey('cloud-login-cancel')));
      await tester.pumpAndSettle();
      expect(find.byType(CloudAccountLoginSheet), findsNothing);
    },
  );
}

final class _RecordingUriLauncher implements ExternalUriLauncher {
  final List<Uri> openedUris = [];

  @override
  Future<void> open(Uri uri) async {
    openedUris.add(uri);
  }
}

final class _FakeCloudAccountRepository implements CloudAccountRepositoryApi {
  CloudAccountStatusResult status = CloudAccountStatusResult(signedIn: false);
  SelfRelayConfig relayConfig = SelfRelayConfig(enabled: false);
  int _pollCount = 0;
  int syncCalls = 0;
  int logoutCalls = 0;
  Completer<void>? syncCompleter;
  String? verificationUriOverride;

  @override
  Future<CloudAccountStatusResult> getStatus() async => status.deepCopy();

  @override
  Future<CloudAccountLoginStartResult> startLogin({
    String deviceName = '',
    String controllerOrigin = '',
  }) async {
    return CloudAccountLoginStartResult(
      deviceCode: 'device-code-1',
      userCode: 'ABCD-1234',
      verificationUri:
          verificationUriOverride ?? 'https://cloud.anytty.com/device',
      intervalSeconds: 1,
      controllerOrigin: 'https://cloud.anytty.com',
    );
  }

  @override
  Future<CloudAccountLoginPollResult> pollLogin({
    required String deviceCode,
    String controllerOrigin = '',
    Future<void>? cancelWhen,
  }) async {
    _pollCount += 1;
    if (_pollCount == 1) {
      return CloudAccountLoginPollResult(status: 'pending', intervalSeconds: 1);
    }
    status = CloudAccountStatusResult(
      signedIn: true,
      accountId: 'acct-42',
      email: 'alice@example.com',
      displayName: 'Alice',
    );
    return CloudAccountLoginPollResult(
      status: 'approved',
      account: status.deepCopy(),
    );
  }

  @override
  Future<CloudAccountDevicesSyncResult> syncDevices({
    Future<void>? cancelWhen,
  }) async {
    syncCalls += 1;
    final gate = syncCompleter;
    if (gate != null) {
      await gate.future;
    }
    status = status.deepCopy()
      ..syncedDeviceCount = 2
      ..offlineDeviceCount = 1;
    return CloudAccountDevicesSyncResult(
      pairedCount: 1,
      alreadySyncedCount: 1,
      offlineCount: 1,
    );
  }

  @override
  Future<CloudAccountLogoutResult> logout({bool allSessions = false}) async {
    logoutCalls += 1;
    status = CloudAccountStatusResult(signedIn: false);
    return CloudAccountLogoutResult(
      removedRoutes: 2,
      removedEndpoints: 2,
      removedCredentials: 2,
    );
  }

  @override
  Future<SelfRelayConfig> getSelfRelayConfig() async => relayConfig.deepCopy();

  @override
  Future<SelfRelayConfig> setSelfRelayConfig(SelfRelayConfig config) async {
    relayConfig = config.deepCopy();
    return relayConfig.deepCopy();
  }
}
