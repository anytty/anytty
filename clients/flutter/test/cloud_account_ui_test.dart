import 'dart:async';

import 'package:anytty_native/src/app/anytty_localizations.dart';
import 'package:anytty_native/src/app/anytty_theme.dart';
import 'package:anytty_native/src/app/providers.dart';
import 'package:anytty_native/src/features/endpoints/data/cloud_account_repository.dart';
import 'package:anytty_native/src/features/endpoints/data/endpoint_repository.dart';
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

  group('parseCloudDeviceLoginCode', () {
    test('accepts valid Cloud activate URIs matching expectedOrigin and anytty:// URIs', () {
      expect(
        parseCloudDeviceLoginCode(
          'https://cloud.anytty.com/app/activate?code=ABCD-EFGH',
        ),
        'ABCD-EFGH',
      );
      expect(
        parseCloudDeviceLoginCode(
          'https://cloud.anytty.com/app/activate?code=abcd-efgh',
        ),
        'ABCD-EFGH',
      );
      expect(
        parseCloudDeviceLoginCode(
          'https://staging.anytty.example/app/activate/?code=1234-5678',
          expectedOrigin: 'https://staging.anytty.example',
        ),
        '1234-5678',
      );
      expect(
        parseCloudDeviceLoginCode(
          'http://localhost:8080/app/activate?code=1234-5678',
          expectedOrigin: 'http://localhost:8080',
        ),
        '1234-5678',
      );
      expect(
        parseCloudDeviceLoginCode('anytty://activate?code=wxyz-9012'),
        'WXYZ-9012',
      );
      expect(
        parseCloudDeviceLoginCode(
          'https://cloud.anytty.com/app/activate?code=AB12-CD34-EF56',
        ),
        'AB12-CD34-EF56',
      );
    });

    test('rejects third-party origins, invalid, insecure, non-activate, and malicious payloads', () {
      for (final raw in <String>[
        '',
        '   ',
        'ABCD-EFGH',
        'anytty-pair:v1:abc123',
        'https://evil.com/app/activate?code=ABCD-EFGH',
        'https://cloud.anytty.com.evil.com/app/activate?code=ABCD-EFGH',
        'https://staging.anytty.example/app/activate?code=ABCD-EFGH',
        'http://localhost:8080/app/activate?code=ABCD-EFGH',
        'http://cloud.anytty.com/app/activate?code=ABCD-EFGH',
        'javascript:alert(1)//app/activate?code=ABCD-EFGH',
        'https://user:pass@cloud.anytty.com/app/activate?code=ABCD-EFGH',
        'https://cloud.anytty.com/other?code=ABCD-EFGH',
        'https://cloud.anytty.com/app/activate',
        'https://cloud.anytty.com/app/activate?code=',
        'https://cloud.anytty.com/app/activate?code=AB',
        'https://cloud.anytty.com/app/activate?code=A123456789012345678901',
        'https://cloud.anytty.com/app/activate?code=ABCD--EFGH',
        'https://cloud.anytty.com/app/activate?code=-ABCD-EFGH',
        'https://cloud.anytty.com/app/activate?code=ABCD-EFGH-',
        'https://cloud.anytty.com/app/activate?code=ABCD%20EFGH',
        'https://cloud.anytty.com/app/activate?code=ABCD-EFGH%0Aevil',
        'https://cloud.anytty.com/app/activate?code=../../etc/passwd',
        'https://cloud.anytty.com/app/activate?code=ABCD-EFGH&code=WXYZ-1234',
        'anytty://other?code=ABCD-EFGH',
        'anytty://activate/extra?code=ABCD-EFGH',
        'https://cloud.anytty.com/app/activate?code=ABCD-EFGH\n',
      ]) {
        expect(
          parseCloudDeviceLoginCode(raw),
          isNull,
          reason: 'Expected null for: $raw',
        );
      }
      // Mismatched loopback port must also be rejected.
      expect(
        parseCloudDeviceLoginCode(
          'http://localhost:9090/app/activate?code=ABCD-EFGH',
          expectedOrigin: 'http://localhost:8080',
        ),
        isNull,
      );
    });
  });

  testWidgets(
    'CloudAccountLoginSheet signs in with email+password, opens register/forgot links, and syncs devices',
    (tester) async {
      final repo = _FakeCloudAccountRepository();
      final launcher = _RecordingUriLauncher();
      var poppedResult = false;

      await tester.pumpWidget(
        wrapApp(
          Builder(
            builder: (context) => ElevatedButton(
              onPressed: () async {
                poppedResult = await showCloudAccountLoginSheet(context);
              },
              child: const Text('Open Login'),
            ),
          ),
          repo: repo,
          launcher: launcher,
        ),
      );

      await tester.tap(find.text('Open Login'));
      await tester.pumpAndSettle();

      // Secondary links open the expected external URLs.
      await tester.tap(find.byKey(const ValueKey('cloud-login-register-link')));
      await tester.pump();
      await tester.tap(
        find.byKey(const ValueKey('cloud-login-forgot-password-link')),
      );
      await tester.pump();
      expect(
        launcher.openedUris.map((u) => u.toString()).toList(),
        [
          'https://cloud.anytty.com/login?mode=register',
          'https://cloud.anytty.com/forgot-password',
        ],
      );

      // Enter email & password and submit.
      await tester.enterText(
        find.byKey(const ValueKey('cloud-login-email-field')),
        'alice@example.com',
      );
      await tester.enterText(
        find.byKey(const ValueKey('cloud-login-password-field')),
        'secret-pass-1',
      );
      await tester.tap(find.byKey(const ValueKey('cloud-login-submit')));
      await tester.pumpAndSettle();

      expect(poppedResult, isTrue);
      expect(repo.lastLogin, 'alice@example.com');
      expect(repo.lastPassword, 'secret-pass-1');
      expect(repo.syncCalls, 1);
    },
  );

  testWidgets(
    'CloudAccountLoginSheet displays error message on failed sign-in without popping',
    (tester) async {
      final repo = _FakeCloudAccountRepository()
        ..passwordLoginError = 'Invalid email or password';

      await tester.pumpWidget(
        wrapApp(
          Builder(
            builder: (context) => ElevatedButton(
              onPressed: () => showCloudAccountLoginSheet(context),
              child: const Text('Open Login'),
            ),
          ),
          repo: repo,
        ),
      );

      await tester.tap(find.text('Open Login'));
      await tester.pumpAndSettle();

      await tester.enterText(
        find.byKey(const ValueKey('cloud-login-email-field')),
        'alice@example.com',
      );
      await tester.enterText(
        find.byKey(const ValueKey('cloud-login-password-field')),
        'wrong-pass',
      );
      await tester.tap(find.byKey(const ValueKey('cloud-login-submit')));
      await tester.pumpAndSettle();

      expect(find.byType(CloudAccountLoginSheet), findsOneWidget);
      expect(find.byKey(const ValueKey('cloud-login-error')), findsOneWidget);
      expect(find.text('Invalid email or password'), findsOneWidget);
      expect(repo.syncCalls, 0);
    },
  );

  testWidgets(
    'CloudAccountPanelSheet shows account summary, opens subscription link, syncs on tap, and signs out',
    (tester) async {
      final launcher = _RecordingUriLauncher();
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
          launcher: launcher,
        ),
      );

      await tester.tap(find.text('Open Account'));
      await tester.pumpAndSettle();

      expect(find.text('Alice'), findsOneWidget);
      expect(find.text('alice@example.com'), findsOneWidget);
      expect(find.textContaining('已同步：2 台'), findsOneWidget);
      expect(find.textContaining('离线：1 台'), findsOneWidget);

      await tester.tap(
        find.byKey(const ValueKey('cloud-account-manage-subscription')),
      );
      await tester.pump();
      expect(
        launcher.openedUris.single.toString(),
        'https://cloud.anytty.com/app/subscription',
      );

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
    'SettingsScreen renders AnyTTY Cloud Account, subscription link when signed in, and single Self-Hosted Relay config',
    (tester) async {
      final launcher = _RecordingUriLauncher();
      final repo = _FakeCloudAccountRepository()
        ..status = CloudAccountStatusResult(
          signedIn: true,
          accountId: 'acct-42',
          email: 'alice@example.com',
          displayName: 'Alice',
        );

      await tester.pumpWidget(
        wrapApp(const SettingsScreen(), repo: repo, launcher: launcher),
      );
      await tester.pumpAndSettle();

      expect(
        find.byKey(const ValueKey('settings-cloud-account-card')),
        findsOneWidget,
      );
      await tester.tap(
        find.byKey(const ValueKey('settings-cloud-manage-subscription-button')),
      );
      await tester.pump();
      expect(
        launcher.openedUris.single.toString(),
        'https://cloud.anytty.com/app/subscription',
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
                    onPressed: () => showCloudAccountLoginSheet(context),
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
      await tester.pumpAndSettle();

      await tester.enterText(
        find.byKey(const ValueKey('cloud-login-email-field')),
        'alice@example.com',
      );
      await tester.enterText(
        find.byKey(const ValueKey('cloud-login-password-field')),
        'secret-pass-1',
      );
      await tester.tap(find.byKey(const ValueKey('cloud-login-submit')));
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
    'handleCloudDeviceLoginQr confirms approve and deny when signed in',
    (tester) async {
      final repo = _FakeCloudAccountRepository()
        ..status = CloudAccountStatusResult(
          signedIn: true,
          accountId: 'acct-42',
          email: 'alice@example.com',
          displayName: 'Alice',
          controllerOrigin: 'https://cloud.anytty.com',
        );
      bool? lastHandled;

      await tester.pumpWidget(
        wrapApp(
          Builder(
            builder: (context) => ElevatedButton(
              onPressed: () async {
                final container = ProviderScope.containerOf(
                  context,
                  listen: false,
                );
                lastHandled = await handleCloudDeviceLoginQr(
                  context,
                  container,
                  'ABCD-EFGH',
                );
              },
              child: const Text('Scan Device QR'),
            ),
          ),
          repo: repo,
        ),
      );

      // 1. Approve flow.
      await tester.tap(find.text('Scan Device QR'));
      await tester.pumpAndSettle();
      expect(
        find.byKey(const ValueKey('cloud-device-approve-dialog')),
        findsOneWidget,
      );
      expect(find.text('ABCD-EFGH'), findsOneWidget);
      expect(
        find.byKey(const ValueKey('cloud-device-approve-account')),
        findsOneWidget,
      );
      expect(find.textContaining('alice@example.com'), findsOneWidget);
      expect(
        find.byKey(const ValueKey('cloud-device-approve-origin')),
        findsOneWidget,
      );
      expect(find.textContaining('https://cloud.anytty.com'), findsOneWidget);

      await tester.tap(
        find.byKey(const ValueKey('cloud-device-approve-button')),
      );
      await tester.pumpAndSettle();
      expect(lastHandled, isTrue);
      expect(repo.approveCalls, [('ABCD-EFGH', true)]);
      expect(find.text('已授权该设备登录'), findsOneWidget);

      // 2. Deny flow.
      await tester.tap(find.text('Scan Device QR'));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const ValueKey('cloud-device-deny-button')));
      await tester.pumpAndSettle();
      expect(lastHandled, isTrue);
      expect(repo.approveCalls.last, ('ABCD-EFGH', false));
      expect(find.text('已拒绝该登录请求'), findsOneWidget);
    },
  );

  testWidgets(
    'handleCloudDeviceLoginQr prompts sign-in first when signed out and then approves',
    (tester) async {
      final repo = _FakeCloudAccountRepository();
      bool? handled;

      await tester.pumpWidget(
        wrapApp(
          Builder(
            builder: (context) => ElevatedButton(
              onPressed: () async {
                final container = ProviderScope.containerOf(
                  context,
                  listen: false,
                );
                handled = await handleCloudDeviceLoginQr(
                  context,
                  container,
                  'WXYZ-1234',
                );
              },
              child: const Text('Scan Device QR'),
            ),
          ),
          repo: repo,
        ),
      );

      await tester.tap(find.text('Scan Device QR'));
      await tester.pumpAndSettle();
      expect(
        find.byKey(const ValueKey('cloud-device-sign-in-required-dialog')),
        findsOneWidget,
      );

      await tester.tap(find.byKey(const ValueKey('cloud-device-open-login')));
      await tester.pumpAndSettle();
      expect(find.byType(CloudAccountLoginSheet), findsOneWidget);

      await tester.enterText(
        find.byKey(const ValueKey('cloud-login-email-field')),
        'alice@example.com',
      );
      await tester.enterText(
        find.byKey(const ValueKey('cloud-login-password-field')),
        'secret-pass-1',
      );
      await tester.tap(find.byKey(const ValueKey('cloud-login-submit')));
      await tester.pumpAndSettle();

      // Approval confirmation dialog immediately appears after sign-in.
      expect(
        find.byKey(const ValueKey('cloud-device-approve-dialog')),
        findsOneWidget,
      );
      expect(find.text('WXYZ-1234'), findsOneWidget);
      await tester.tap(
        find.byKey(const ValueKey('cloud-device-approve-button')),
      );
      await tester.pumpAndSettle();

      expect(handled, isTrue);
      expect(repo.approveCalls, [('WXYZ-1234', true)]);
    },
  );

  group('isAllowedVerificationUri', () {
    test('allows https and loopback http URIs and rejects unsafe schemes', () {
      expect(
        isAllowedVerificationUri(
          Uri.parse('https://cloud.anytty.com/api/auth/github/authorize?user_code=ABCD-1234'),
        ),
        isTrue,
      );
      expect(
        isAllowedVerificationUri(
          Uri.parse('http://127.0.0.1:8080/api/auth/google/authorize?user_code=ABCD-1234'),
        ),
        isTrue,
      );
      expect(
        isAllowedVerificationUri(
          Uri.parse('http://cloud.anytty.com/api/auth/github/authorize'),
        ),
        isFalse,
      );
      expect(
        isAllowedVerificationUri(
          Uri.parse('https://user:pass@cloud.anytty.com/api/auth/github/authorize'),
        ),
        isFalse,
      );
      expect(
        isAllowedVerificationUri(Uri.parse('javascript:alert(1)')),
        isFalse,
      );
    });
  });

  testWidgets(
    'CloudAccountLoginSheet GitHub OAuth opens authorize URL, polls until approved, syncs, and pops true',
    (tester) async {
      final repo = _FakeCloudAccountRepository();
      final launcher = _RecordingUriLauncher();
      var poppedResult = false;
      var statusReads = 0;

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            cloudAccountRepositoryProvider.overrideWith((ref) async => repo),
            externalUriLauncherProvider.overrideWithValue(launcher),
            endpointRegistryProvider.overrideWith(
              (ref) async => EndpointRegistryV1(),
            ),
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
            theme: anyttyTheme(Brightness.light),
            home: Scaffold(
              body: Consumer(
                builder: (context, ref, _) {
                  ref.watch(cloudAccountStatusProvider);
                  return ElevatedButton(
                    onPressed: () async {
                      poppedResult = await showCloudAccountLoginSheet(context);
                    },
                    child: const Text('Open Login'),
                  );
                },
              ),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();
      final initialStatusReads = statusReads;

      await tester.tap(find.text('Open Login'));
      await tester.pumpAndSettle();

      await tester.ensureVisible(
        find.byKey(const ValueKey('cloud-login-github-button')),
      );
      await tester.tap(find.byKey(const ValueKey('cloud-login-github-button')));
      await tester.pump();
      await tester.pump();

      expect(repo.startLoginCalls, 1);
      expect(
        launcher.openedUris.single.toString(),
        'https://cloud.anytty.com/api/auth/github/authorize?user_code=ABCD-1234',
      );
      expect(
        find.byKey(const ValueKey('cloud-login-oauth-waiting-title')),
        findsOneWidget,
      );
      expect(
        find.byKey(const ValueKey('cloud-login-oauth-user-code')),
        findsOneWidget,
      );
      expect(find.text('ABCD-1234'), findsOneWidget);

      // First scheduled poll at 2s returns pending.
      await tester.pump(const Duration(seconds: 2));
      expect(repo.pollCalls, 1);
      expect(find.byType(CloudAccountLoginSheet), findsOneWidget);

      // Second scheduled poll at +2s returns approved -> pops true & syncs.
      await tester.pump(const Duration(seconds: 2));
      await tester.pumpAndSettle();

      expect(repo.pollCalls, 2);
      expect(poppedResult, isTrue);
      expect(find.byType(CloudAccountLoginSheet), findsNothing);
      expect(repo.syncCalls, 1);
      expect(statusReads, greaterThan(initialStatusReads));
    },
  );

  testWidgets(
    'CloudAccountLoginSheet Google OAuth opens authorize URL and Cancel stops polling cleanly',
    (tester) async {
      final repo = _FakeCloudAccountRepository()..alwaysPendingPoll = true;
      final launcher = _RecordingUriLauncher();

      await tester.pumpWidget(
        wrapApp(
          Builder(
            builder: (context) => ElevatedButton(
              onPressed: () => showCloudAccountLoginSheet(context),
              child: const Text('Open Login'),
            ),
          ),
          repo: repo,
          launcher: launcher,
        ),
      );

      await tester.tap(find.text('Open Login'));
      await tester.pumpAndSettle();

      await tester.ensureVisible(
        find.byKey(const ValueKey('cloud-login-google-button')),
      );
      await tester.tap(find.byKey(const ValueKey('cloud-login-google-button')));
      await tester.pump();
      await tester.pump();

      expect(
        launcher.openedUris.single.toString(),
        'https://cloud.anytty.com/api/auth/google/authorize?user_code=ABCD-1234',
      );
      expect(
        find.byKey(const ValueKey('cloud-login-oauth-waiting-title')),
        findsOneWidget,
      );

      // App lifecycle resume triggers an immediate poll.
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
      await tester.pump();
      expect(repo.pollCalls, 1);

      // Tap Cancel: stops polling timer and returns to form cleanly.
      await tester.tap(find.byKey(const ValueKey('cloud-login-oauth-cancel')));
      await tester.pump();
      expect(
        find.byKey(const ValueKey('cloud-login-oauth-waiting-title')),
        findsNothing,
      );
      expect(
        find.byKey(const ValueKey('cloud-login-github-button')),
        findsOneWidget,
      );

      final pollsAtCancel = repo.pollCalls;
      await tester.pump(const Duration(seconds: 10));
      expect(repo.pollCalls, pollsAtCancel);
      expect(repo.syncCalls, 0);
    },
  );

  testWidgets(
    'CloudAccountLoginSheet normalizes trailing-slash controllerOrigin, retries transient poll errors, and pauses/resumes cleanly',
    (tester) async {
      final repo = _FakeCloudAccountRepository()
        ..startControllerOrigin = 'https://cloud.anytty.com/'
        ..startIntervalSeconds = 2
        ..transientPollErrorsRemaining = 2;
      final launcher = _RecordingUriLauncher();
      var poppedResult = false;

      await tester.pumpWidget(
        wrapApp(
          Builder(
            builder: (context) => ElevatedButton(
              onPressed: () async {
                poppedResult = await showCloudAccountLoginSheet(context);
              },
              child: const Text('Open Login'),
            ),
          ),
          repo: repo,
          launcher: launcher,
        ),
      );

      await tester.tap(find.text('Open Login'));
      await tester.pumpAndSettle();

      await tester.ensureVisible(
        find.byKey(const ValueKey('cloud-login-github-button')),
      );
      await tester.tap(find.byKey(const ValueKey('cloud-login-github-button')));
      await tester.pump();
      await tester.pump();

      // Trailing slash must NOT produce //api/auth/github/authorize.
      expect(
        launcher.openedUris.single.toString(),
        'https://cloud.anytty.com/api/auth/github/authorize?user_code=ABCD-1234',
      );
      expect(
        find.byKey(const ValueKey('cloud-login-oauth-user-code')),
        findsOneWidget,
      );

      // Pause lifecycle (user switched to browser): stops timer without wiping OAuth state.
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
      await tester.pump();
      await tester.pump(const Duration(seconds: 10));
      expect(repo.pollCalls, 0);
      expect(
        find.byKey(const ValueKey('cloud-login-oauth-waiting-title')),
        findsOneWidget,
      );
      expect(
        find.byKey(const ValueKey('cloud-login-oauth-user-code')),
        findsOneWidget,
      );

      // Resume lifecycle: triggers immediate poll #1 -> transient error #1 (must NOT abort).
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
      await tester.pump();
      expect(repo.pollCalls, 1);
      expect(
        find.byKey(const ValueKey('cloud-login-oauth-waiting-title')),
        findsOneWidget,
      );

      // Backoff timer (2 + 2 = 4s) -> poll #2 -> transient error #2 (must NOT abort).
      await tester.pump(const Duration(seconds: 4));
      expect(repo.pollCalls, 2);
      expect(
        find.byKey(const ValueKey('cloud-login-oauth-waiting-title')),
        findsOneWidget,
      );

      // Backoff timer (4 + 2 = 6s) -> poll #3 -> approved!
      await tester.pump(const Duration(seconds: 6));
      await tester.pumpAndSettle();

      expect(repo.pollCalls, 3);
      expect(poppedResult, isTrue);
      expect(find.byType(CloudAccountLoginSheet), findsNothing);
      expect(repo.syncCalls, 1);
    },
  );

  testWidgets(
    'ProfileSettingsTab safely extracts emoji grapheme initial for avatar',
    (tester) async {
      final repo = _FakeCloudAccountRepository()
        ..status = CloudAccountStatusResult(
          signedIn: true,
          accountId: 'acct-emoji',
          email: 'emoji@example.com',
          displayName: '🚀 Alice',
        );

      await tester.pumpWidget(
        wrapApp(const ProfileSettingsTab(), repo: repo),
      );
      await tester.pumpAndSettle();

      expect(find.text('🚀'), findsOneWidget);
      expect(find.text('🚀 Alice'), findsOneWidget);
      expect(tester.takeException(), isNull);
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
  int startLoginCalls = 0;
  int syncCalls = 0;
  int logoutCalls = 0;
  bool alwaysPendingPoll = false;
  int transientPollErrorsRemaining = 0;
  String startControllerOrigin = 'https://cloud.anytty.com';
  int startIntervalSeconds = 1;
  Completer<void>? syncCompleter;
  String? passwordLoginError;
  String? lastLogin;
  String? lastPassword;
  final List<(String, bool)> approveCalls = [];

  int get pollCalls => _pollCount;

  @override
  Future<CloudAccountStatusResult> getStatus() async => status.deepCopy();

  @override
  Future<CloudAccountLoginStartResult> startLogin({
    String deviceName = '',
    String controllerOrigin = '',
  }) async {
    startLoginCalls += 1;
    return CloudAccountLoginStartResult(
      deviceCode: 'device-code-1',
      userCode: 'ABCD-1234',
      verificationUri: 'https://cloud.anytty.com/device',
      intervalSeconds: startIntervalSeconds,
      controllerOrigin: startControllerOrigin,
    );
  }

  @override
  Future<CloudAccountLoginPollResult> pollLogin({
    required String deviceCode,
    String controllerOrigin = '',
    Future<void>? cancelWhen,
  }) async {
    _pollCount += 1;
    if (transientPollErrorsRemaining > 0) {
      transientPollErrorsRemaining -= 1;
      throw const AnyttyOperationException('Temporary network error');
    }
    if (alwaysPendingPoll || _pollCount == 1) {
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
  Future<CloudAccountStatusResult> loginWithPassword({
    required String login,
    required String password,
    String controllerOrigin = '',
  }) async {
    lastLogin = login;
    lastPassword = password;
    if (passwordLoginError != null) {
      throw AnyttyOperationException(passwordLoginError!);
    }
    status = CloudAccountStatusResult(
      signedIn: true,
      accountId: 'acct-42',
      email: login,
      displayName: 'Alice',
      controllerOrigin: 'https://cloud.anytty.com',
    );
    return status.deepCopy();
  }

  @override
  Future<bool> approveDeviceLogin({
    required String userCode,
    bool allow = true,
  }) async {
    approveCalls.add((userCode, allow));
    return allow;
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
