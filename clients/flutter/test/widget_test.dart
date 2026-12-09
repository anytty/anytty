import 'dart:ui' as ui;

import 'package:anytty_native/src/app/anytty_app.dart';
import 'package:anytty_native/src/app/providers.dart';
import 'package:anytty_native/src/generated/proto/apipb/common.pb.dart';
import 'package:anytty_native/src/generated/proto/apipb/terminal.pb.dart';
import 'package:anytty_native/src/generated/proto/bindingpb/client_binding.pb.dart';
import 'package:anytty_native/src/generated/proto/remoteauthpb/remote_auth.pb.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter/semantics.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  testWidgets('shows the native endpoint registry', (tester) async {
    anyttyRouter.go('/');
    final registry = EndpointRegistryV1(
      schemaVersion: 1,
      defaultEndpointId: 'device-studio-raw-id',
      endpoints: [
        EndpointConfigV1(
          endpointId: 'device-studio-raw-id',
          label: 'Studio Mac',
          platform: 'darwin',
          enabled: true,
        ),
        EndpointConfigV1(
          endpointId: 'device-offline-raw-id',
          label: 'Office PC',
          platform: 'windows',
          enabled: false,
        ),
      ],
    );

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          endpointRegistryProvider.overrideWith((ref) async => registry),
        ],
        child: const AnyttyApp(),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('header-scan-button')), findsOneWidget);
    expect(find.byKey(const ValueKey('header-add-button')), findsOneWidget);
    expect(find.byKey(const ValueKey('nav-tab-devices')), findsOneWidget);
    expect(find.byKey(const ValueKey('nav-tab-assist')), findsOneWidget);
    expect(find.byKey(const ValueKey('nav-tab-profile')), findsOneWidget);
    expect(find.byKey(const ValueKey('device-section-online')), findsOneWidget);
    expect(
      find.byKey(const ValueKey('device-section-offline')),
      findsOneWidget,
    );
    expect(find.text('Studio Mac'), findsOneWidget);
    expect(find.text('Office PC'), findsOneWidget);
    // Raw endpoint IDs are hidden from main cards.
    expect(find.text('device-studio-raw-id'), findsNothing);
    expect(find.text('device-offline-raw-id'), findsNothing);
    expect(find.byTooltip('Search devices'), findsOneWidget);
    expect(find.byKey(const ValueKey('device-search-field')), findsNothing);

    // Collapsing the offline section hides offline cards and expands back on tap.
    await tester.tap(find.byKey(const ValueKey('device-section-offline')));
    await tester.pumpAndSettle();
    expect(find.text('Office PC'), findsNothing);
    await tester.tap(find.byKey(const ValueKey('device-section-offline')));
    await tester.pumpAndSettle();
    expect(find.text('Office PC'), findsOneWidget);

    await tester.tap(find.byTooltip('Search devices'));
    await tester.pump();
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pump();
    expect(find.byKey(const ValueKey('device-search-field')), findsNothing);
    await tester.tap(find.byTooltip('Search devices'));
    await tester.pump();
    await tester.enterText(
      find.byKey(const ValueKey('device-search-field')),
      'missing',
    );
    await tester.pump();
    expect(find.text('Studio Mac'), findsNothing);
    expect(find.text('No matching devices'), findsOneWidget);
    await tester.enterText(
      find.byKey(const ValueKey('device-search-field')),
      '',
    );
    await tester.pump();
    expect(find.text('Studio Mac'), findsOneWidget);
    await tester.tap(find.byTooltip('Close search'));
    await tester.pump();
    expect(find.byKey(const ValueKey('device-search-field')), findsNothing);

    await tester.tap(find.byTooltip('More actions for Studio Mac'));
    await tester.pumpAndSettle();

    expect(find.text('Device actions'), findsOneWidget);
    // Device ID remains accessible inside the device actions sheet.
    expect(find.text('device-studio-raw-id'), findsOneWidget);
    expect(find.text('Display name'), findsOneWidget);
    expect(find.text('Default device'), findsOneWidget);
    expect(find.text('Connection'), findsOneWidget);
    expect(find.text('Disconnect'), findsOneWidget);
    expect(find.text('Remove device'), findsOneWidget);
    expect(tester.takeException(), isNull);

    await tester.tap(find.byTooltip('Close device actions'));
    await tester.pumpAndSettle();

    // Switch to Assist tab and verify offline assist hub renders cleanly.
    await tester.tap(find.byKey(const ValueKey('nav-tab-assist')));
    await tester.pumpAndSettle();
    expect(find.byKey(const ValueKey('assist-code-input')), findsOneWidget);
    expect(find.byKey(const ValueKey('assist-scan-qr-tile')), findsOneWidget);
    expect(find.byTooltip('Download center'), findsOneWidget);

    // Switch to Me/Profile tab for account + settings.
    await tester.tap(find.byKey(const ValueKey('nav-tab-profile')));
    await tester.pumpAndSettle();

    expect(
      find.byKey(const ValueKey('profile-cloud-hero-card')),
      findsOneWidget,
    );
    expect(find.text('APPEARANCE'), findsOneWidget);
    expect(find.text('Light'), findsOneWidget);
    expect(find.text('Dark'), findsOneWidget);
    expect(find.text('System'), findsWidgets);
    final light = tester.getSemantics(
      find.bySemanticsLabel('Light interface theme'),
    );
    final dark = tester.getSemantics(
      find.bySemanticsLabel('Dark interface theme'),
    );
    final system = tester.getSemantics(
      find.bySemanticsLabel('System interface theme'),
    );
    expect(light.flagsCollection.isButton, isTrue);
    expect(dark.flagsCollection.isButton, isTrue);
    expect(system.flagsCollection.isButton, isTrue);
    // Light is now the default appearance.
    expect(light.flagsCollection.isSelected, ui.Tristate.isTrue);
    expect(dark.flagsCollection.isSelected, ui.Tristate.isFalse);
    expect(system.flagsCollection.isSelected, ui.Tristate.isFalse);
    expect(
      tester.getSize(find.bySemanticsLabel('Light interface theme')).height,
      greaterThanOrEqualTo(48),
    );
    expect(
      tester.getSize(find.bySemanticsLabel('System interface theme')).height,
      greaterThanOrEqualTo(48),
    );

    final themeColorsLink = find.byKey(
      const ValueKey('theme-color-settings-link'),
    );
    await tester.ensureVisible(themeColorsLink);
    await tester.pumpAndSettle();
    await tester.tap(themeColorsLink);
    for (
      var frame = 0;
      frame < 10 &&
          find.byKey(const ValueKey('theme-color-plane')).evaluate().isEmpty;
      frame += 1
    ) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    await tester.pump(const Duration(milliseconds: 200));
    expect(find.text('Theme colors'), findsOneWidget);
    expect(find.text('Color direction'), findsOneWidget);
    expect(find.byKey(const ValueKey('theme-color-plane')), findsOneWidget);
    await tester.tap(find.byTooltip('Back to settings'));
    await tester.pump(const Duration(milliseconds: 400));

    await tester.scrollUntilVisible(
      find.byKey(const ValueKey('petal-menu-settings-link')),
      240,
      scrollable: find.byType(Scrollable).last,
    );
    await tester.pumpAndSettle();
    expect(find.bySemanticsLabel(RegExp('Terminal preview')), findsOneWidget);
    expect(
      tester.getSize(find.byTooltip('Decrease font size')).height,
      greaterThanOrEqualTo(48),
    );

    final petalMenuLink = find.byKey(
      const ValueKey('petal-menu-settings-link'),
    );
    expect(tester.getSemantics(petalMenuLink).flagsCollection.isButton, isTrue);
    await tester.tap(petalMenuLink);
    await tester.pumpAndSettle();
    expect(find.text('Petal menu'), findsOneWidget);
    expect(find.text('Current menu'), findsOneWidget);
    expect(find.text('Haptic feedback'), findsOneWidget);
    await tester.tap(find.byTooltip('Back to settings'));
    await tester.pumpAndSettle();

    await tester.scrollUntilVisible(
      find.byKey(const ValueKey('terminal-theme-picker')),
      240,
      scrollable: find.byType(Scrollable).last,
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('terminal-theme-picker')));
    await tester.pumpAndSettle();
    expect(find.text('Choose terminal theme'), findsOneWidget);
    expect(find.text('DARK THEMES'), findsOneWidget);
    final selectedTheme = tester.getSemantics(
      find.bySemanticsLabel('AnyTTY Dark theme palette preview'),
    );
    expect(selectedTheme.label, 'AnyTTY Dark theme palette preview');
    expect(selectedTheme.flagsCollection.isButton, isTrue);
    expect(selectedTheme.flagsCollection.isSelected, ui.Tristate.isTrue);
    expect(
      find.byKey(const ValueKey('terminal-theme-dracula')),
      findsOneWidget,
    );
    await tester.scrollUntilVisible(
      find.text('LIGHT THEMES'),
      240,
      scrollable: find.byType(Scrollable).last,
    );
    expect(find.text('LIGHT THEMES'), findsOneWidget);
    await tester.tap(find.byTooltip('Close theme picker'));
    await tester.pumpAndSettle();

    await tester.ensureVisible(
      find.byKey(const ValueKey('terminal-font-picker')),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('terminal-font-picker')));
    await tester.pumpAndSettle();
    expect(find.text('Choose font'), findsOneWidget);
    expect(find.text('JetBrains Mono'), findsWidgets);
    expect(find.text('Fira Code'), findsOneWidget);
    final selectedFont = tester.getSemantics(
      find.bySemanticsLabel('JetBrains Mono font preview'),
    );
    expect(selectedFont.label, 'JetBrains Mono font preview');
    expect(selectedFont.flagsCollection.isButton, isTrue);
    expect(selectedFont.flagsCollection.isSelected, ui.Tristate.isTrue);
    await tester.scrollUntilVisible(
      find.text('System Mono'),
      160,
      scrollable: find.byType(Scrollable).last,
    );
    expect(find.text('System Mono'), findsOneWidget);
    await tester.tap(find.byTooltip('Close font picker'));
    await tester.pumpAndSettle();

    await tester.scrollUntilVisible(
      find.text('BACKGROUND'),
      240,
      scrollable: find.byType(Scrollable).last,
    );
    await tester.pumpAndSettle();

    expect(find.text('BACKGROUND'), findsOneWidget);
    expect(find.text('Background connections'), findsOneWidget);
    expect(find.text('Terminal notifications'), findsOneWidget);
    final keyboardMode = tester.getSemantics(
      find.bySemanticsLabel(RegExp(r'^Keyboard mode')),
    );
    expect(keyboardMode.label, contains('Keyboard mode'));
    expect(keyboardMode.label, contains('Auto'));
    expect(keyboardMode.flagsCollection.isButton, isTrue);
    final inertia = tester.getSemantics(
      find.bySemanticsLabel(RegExp(r'^Scroll inertia')),
    );
    expect(inertia.label, contains('Scroll inertia'));
    SemanticsNode? inertiaControl;
    inertia.visitChildren((child) {
      if (child.flagsCollection.isSlider) inertiaControl = child;
      return true;
    });
    expect(inertiaControl, isNotNull);
    expect(inertiaControl!.value, contains('60'));
    final backgroundConnections = tester.getSemantics(
      find.bySemanticsLabel(RegExp(r'^Background connections')),
    );
    final terminalNotifications = tester.getSemantics(
      find.bySemanticsLabel(RegExp(r'^Terminal notifications')),
    );
    expect(backgroundConnections.flagsCollection.isToggled, ui.Tristate.isTrue);
    expect(
      terminalNotifications.flagsCollection.isToggled,
      ui.Tristate.isFalse,
    );
    expect(tester.takeException(), isNull);

    await tester.tap(find.byKey(const ValueKey('nav-tab-devices')));
    await tester.pumpAndSettle();
  });

  testWidgets('keeps the first-use layout readable at 320 logical pixels', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(320, 640);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    anyttyRouter.go('/');

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          endpointRegistryProvider.overrideWith(
            (ref) async => EndpointRegistryV1(schemaVersion: 1),
          ),
        ],
        child: const AnyttyApp(),
      ),
    );
    await tester.pumpAndSettle();

    expect(
      find.textContaining(RegExp('No paired devices|还没有可控制的设备')),
      findsOneWidget,
    );
    expect(
      find.byKey(const ValueKey('empty-cloud-action-button')),
      findsOneWidget,
    );
    expect(
      find.byKey(const ValueKey('empty-scan-pair-button')),
      findsOneWidget,
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets('keeps settings usable at 200 percent text on a narrow phone', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(320, 640);
    tester.view.devicePixelRatio = 1;
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    anyttyRouter.go('/');

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          endpointRegistryProvider.overrideWith(
            (ref) async => EndpointRegistryV1(schemaVersion: 1),
          ),
        ],
        child: const AnyttyApp(),
      ),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('nav-tab-profile')));
    await tester.pumpAndSettle();

    await tester.scrollUntilVisible(
      find.bySemanticsLabel('System interface theme'),
      180,
      scrollable: find.byType(Scrollable).last,
    );
    await tester.pumpAndSettle();
    expect(find.bySemanticsLabel('System interface theme'), findsOneWidget);
    expect(tester.takeException(), isNull);

    await tester.scrollUntilVisible(
      find.text('BACKGROUND'),
      240,
      scrollable: find.byType(Scrollable).last,
    );
    await tester.pumpAndSettle();
    expect(find.text('Background connections'), findsOneWidget);
    expect(find.text('Terminal notifications'), findsOneWidget);
    expect(tester.takeException(), isNull);

    await tester.tap(find.byKey(const ValueKey('nav-tab-devices')));
    await tester.pumpAndSettle();
  });

  testWidgets('stops the settings preview when animations are disabled', (
    tester,
  ) async {
    tester.platformDispatcher.accessibilityFeaturesTestValue =
        const FakeAccessibilityFeatures(disableAnimations: true);
    addTearDown(tester.platformDispatcher.clearAccessibilityFeaturesTestValue);
    anyttyRouter.go('/');

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          endpointRegistryProvider.overrideWith(
            (ref) async => EndpointRegistryV1(schemaVersion: 1),
          ),
        ],
        child: const AnyttyApp(),
      ),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('nav-tab-profile')));
    await tester.pumpAndSettle();

    await tester.scrollUntilVisible(
      find.byTooltip('Increase font size'),
      240,
      scrollable: find.byType(Scrollable).last,
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byTooltip('Increase font size'));
    await tester.pump(const Duration(milliseconds: 350));

    expect(tester.hasRunningAnimations, isFalse);
    expect(tester.takeException(), isNull);

    await tester.tap(find.byKey(const ValueKey('nav-tab-devices')));
    await tester.pumpAndSettle();
  });

  testWidgets('shows authenticated Cloud presence separately from enablement', (
    tester,
  ) async {
    final endpoint = EndpointConfigV1(
      endpointId: 'cloud-mac',
      label: 'Cloud Mac',
      platform: 'darwin',
      enabled: true,
      routes: [
        EndpointRouteConfigV1(
          routeId: 'cloud',
          enabled: true,
          credentialRef: 'credential:cloud-mac',
          cloudQuic: CloudQUICRouteConfig(targetDeviceId: 'device-1'),
        ),
      ],
    );
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          endpointRegistryProvider.overrideWith(
            (ref) async => EndpointRegistryV1(
              schemaVersion: 1,
              defaultEndpointId: endpoint.endpointId,
              endpoints: [endpoint],
            ),
          ),
          endpointCloudPresenceProvider.overrideWith(
            (ref, endpointId) async => EndpointCloudPresenceGetResult(
              endpointId: endpointId,
              online: true,
              edgeRegion: 'cn-east',
            ),
          ),
        ],
        child: const AnyttyApp(),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('device-section-online')), findsOneWidget);
    expect(find.text('Online'), findsWidgets);
    expect(find.bySemanticsLabel(RegExp('Online')), findsWidgets);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
    'dual-route endpoint with offline Cloud presence shows Direct ready in Online section',
    (tester) async {
      final endpoint = EndpointConfigV1(
        endpointId: 'dual-mac',
        label: 'Dual Mac',
        platform: 'darwin',
        enabled: true,
        routes: [
          EndpointRouteConfigV1(
            routeId: 'direct',
            enabled: true,
            credentialRef: 'credential:dual-direct',
            directQuic: DirectQUICRouteConfig(
              signalingAddresses: ['192.168.1.10:41120'],
              iceTcpAddresses: ['192.168.1.10:41121'],
            ),
          ),
          EndpointRouteConfigV1(
            routeId: 'cloud',
            enabled: true,
            credentialRef: 'credential:dual-cloud',
            cloudQuic: CloudQUICRouteConfig(targetDeviceId: 'device-dual'),
          ),
        ],
      );
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            endpointRegistryProvider.overrideWith(
              (ref) async => EndpointRegistryV1(
                schemaVersion: 1,
                defaultEndpointId: endpoint.endpointId,
                endpoints: [endpoint],
              ),
            ),
            endpointCloudPresenceProvider.overrideWith(
              (ref, endpointId) async => EndpointCloudPresenceGetResult(
                endpointId: endpointId,
                online: false,
              ),
            ),
          ],
          child: const AnyttyApp(),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byKey(const ValueKey('device-section-online')), findsOneWidget);
      expect(find.byKey(const ValueKey('device-section-offline')), findsNothing);
      expect(find.text('Direct ready'), findsOneWidget);
      expect(find.text('Offline'), findsNothing);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets('projects missing remote credentials as authorization required', (
    tester,
  ) async {
    final endpoint = EndpointConfigV1(
      endpointId: 'shared-mac',
      label: 'Shared Mac',
      platform: 'darwin',
      enabled: true,
      routes: [
        EndpointRouteConfigV1(
          routeId: 'direct',
          enabled: true,
          directQuic: DirectQUICRouteConfig(
            signalingAddresses: ['127.0.0.1:41120'],
            iceTcpAddresses: ['127.0.0.1:41121'],
          ),
        ),
      ],
    );
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          endpointRegistryProvider.overrideWith(
            (ref) async => EndpointRegistryV1(
              schemaVersion: 1,
              defaultEndpointId: endpoint.endpointId,
              endpoints: [endpoint],
            ),
          ),
        ],
        child: const AnyttyApp(),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('Authorization required'), findsOneWidget);
    expect(
      find.bySemanticsLabel(RegExp('Authorization required')),
      findsOneWidget,
    );

    await tester.tap(find.byTooltip('More actions for Shared Mac'));
    await tester.pumpAndSettle();
    expect(find.text('Authorize device'), findsOneWidget);
    expect(find.text('Fresh pairing required'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('uses two terminal columns on a phone landscape viewport', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(844, 390);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    anyttyRouter.go('/');

    final endpoint = EndpointConfigV1(
      endpointId: 'landscape-mac',
      label: 'Landscape Mac',
      platform: 'darwin',
      enabled: true,
      routes: [
        EndpointRouteConfigV1(
          routeId: 'direct',
          enabled: true,
          credentialRef: 'credential:landscape',
          directQuic: DirectQUICRouteConfig(
            signalingAddresses: ['127.0.0.1:41120'],
            iceTcpAddresses: ['127.0.0.1:41121'],
          ),
        ),
      ],
    );
    final terminals = [
      for (var index = 1; index <= 4; index++)
        TerminalInfo(
          ref: TerminalRef(
            endpointId: endpoint.endpointId,
            terminalId: 'terminal-$index',
          ),
          name: 'Terminal $index',
          state: TerminalState.TERMINAL_STATE_RUNNING,
          cwd: '/workspace/$index',
        ),
    ];

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          endpointRegistryProvider.overrideWith(
            (ref) async => EndpointRegistryV1(
              schemaVersion: 1,
              defaultEndpointId: endpoint.endpointId,
              endpoints: [endpoint],
            ),
          ),
          terminalListProvider.overrideWith(
            (ref, endpointId) async => terminals,
          ),
          connectionDiagnosticsProvider.overrideWith((ref, endpointId) async {
            return (
              session: EndpointSessionStamp(endpointId: endpointId),
              snapshot: ConnectionSnapshot(
                connected: true,
                routeId: 'direct',
                routeKind: ConnectionRouteKind.CONNECTION_ROUTE_KIND_DIRECT,
                observedPath:
                    ConnectionObservedPath.CONNECTION_OBSERVED_PATH_DIRECT,
              ),
            );
          }),
        ],
        child: const AnyttyApp(),
      ),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('Landscape Mac'));
    await tester.pumpAndSettle();

    final first = tester.getTopLeft(find.text('Terminal 1'));
    final second = tester.getTopLeft(find.text('Terminal 2'));
    final third = tester.getTopLeft(find.text('Terminal 3'));
    final runningFilter = find.bySemanticsLabel('Running, 4 terminals');
    final runningSemantics = tester.getSemantics(runningFilter);
    expect(find.bySemanticsLabel(RegExp('Filter by tags')), findsNothing);
    expect((first.dy - second.dy).abs(), lessThan(1));
    expect(second.dx, greaterThan(first.dx + 200));
    expect(third.dy, greaterThan(first.dy + 60));
    expect(tester.getSize(runningFilter).height, greaterThanOrEqualTo(48));
    expect(runningSemantics.flagsCollection.isButton, isTrue);
    expect(runningSemantics.flagsCollection.isSelected, ui.Tristate.isTrue);
    expect(tester.takeException(), isNull);
  });
}
