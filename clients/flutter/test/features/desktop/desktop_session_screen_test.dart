import 'package:anytty_native/src/features/desktop/data/fake_desktop_transport.dart';
import 'package:anytty_native/src/features/desktop/domain/desktop_session.dart';
import 'package:anytty_native/src/features/desktop/presentation/desktop_session_screen.dart';
import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

Future<FakeDesktopTransport> _pumpScreen(
  WidgetTester tester, {
  DesktopSessionStats stats = const DesktopSessionStats(
    fps: 60,
    width: 1280,
    height: 832,
  ),
  int failConnects = 0,
  bool simulateMetrics = true,
  Size surface = const Size(800, 600),
}) async {
  tester.view.physicalSize = surface;
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  final fake = FakeDesktopTransport(
    connectDelay: Duration.zero,
    stats: stats,
    failConnects: failConnects,
    simulateMetrics: simulateMetrics,
  );
  await tester.pumpWidget(
    MaterialApp(home: DesktopSessionScreen(transport: fake)),
  );
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 20));
  return fake;
}

Finder get _anchor => find.byKey(const ValueKey('desktop-anchor-puck'));

Future<void> _openPetals(WidgetTester tester) async {
  await tester.tap(_anchor);
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 240));
}

Future<void> _openStreamPanel(WidgetTester tester) async {
  await _openPetals(tester);
  await tester.tap(find.byKey(const ValueKey('desktop-petal-stream')));
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 320));
}

Future<void> _openInputPanel(WidgetTester tester) async {
  await _openPetals(tester);
  await tester.tap(find.byKey(const ValueKey('desktop-petal-input')));
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 320));
}

Future<void> _closeContextPanel(WidgetTester tester) async {
  await tester.tap(find.byKey(const ValueKey('desktop-context-close')));
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 240));
}

Future<void> _selectDirectTouch(WidgetTester tester) async {
  await _openInputPanel(tester);
  await tester.tap(find.byKey(const ValueKey('desktop-input-mode-direct')));
  await tester.pump();
  await _closeContextPanel(tester);
}

void main() {
  testWidgets('desktop preview connects, renders and sends taps', (
    tester,
  ) async {
    final fake = await _pumpScreen(tester);

    expect(find.byKey(const ValueKey('fake-desktop-video')), findsOneWidget);
    expect(_anchor, findsOneWidget);
    expect(find.byKey(const ValueKey('desktop-petal-ring')), findsNothing);

    await tester.tap(find.byKey(const ValueKey('fake-desktop-video')));
    await tester.pump();
    expect(fake.lastInput.value, isA<DesktopPointerEvent>());
    final tap = fake.inputs.whereType<DesktopPointerEvent>().toList();
    expect(tap.map((event) => event.button), [
      DesktopPointerButton.left,
      DesktopPointerButton.left,
    ]);
    expect(tap.first.down, isTrue);
    expect(tap.last.down, isFalse);

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('closes the session when the last view detaches', (tester) async {
    final fake = FakeDesktopTransport(connectDelay: Duration.zero);
    await tester.pumpWidget(
      MaterialApp(home: DesktopSessionScreen(transport: fake)),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 20));
    expect(fake.state.value.phase, DesktopSessionPhase.connected);

    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.detached);
    await tester.pump();
    expect(fake.state.value.phase, DesktopSessionPhase.closed);

    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('maps taps through the fitted video rectangle', (tester) async {
    final fake = await _pumpScreen(tester);
    await _selectDirectTouch(tester);

    final video = find.byKey(const ValueKey('fake-desktop-video'));
    final rect = tester.getRect(video);
    await tester.tapAt(
      rect.topLeft + Offset(rect.width * 0.25, rect.height * 0.75),
    );
    await tester.pump();

    final input = fake.lastInput.value;
    expect(input, isA<DesktopPointerEvent>());
    final position = (input as DesktopPointerEvent).position;
    expect(position.dx, closeTo(0.25, 0.01));
    expect(position.dy, closeTo(0.75, 0.01));

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('touch drag sends a complete left-button sequence', (
    tester,
  ) async {
    final fake = await _pumpScreen(tester);
    await _selectDirectTouch(tester);
    final center = tester.getCenter(
      find.byKey(const ValueKey('fake-desktop-video')),
    );

    final gesture = await tester.startGesture(center);
    await gesture.moveBy(const Offset(40, 20));
    await tester.pump();
    await gesture.moveBy(const Offset(20, 10));
    await tester.pump();
    await gesture.up();
    await tester.pump();

    final events = fake.inputs.whereType<DesktopPointerEvent>().toList();
    expect(events, isNotEmpty);
    expect(events.first.down, isTrue);
    expect(events.first.move, isFalse);
    expect(events.first.button, DesktopPointerButton.left);
    expect(events.any((event) => event.move), isTrue);
    expect(events.last.down, isFalse);
    expect(events.last.move, isFalse);

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('long press is a right click without a stray left click', (
    tester,
  ) async {
    final fake = await _pumpScreen(tester);
    final center = tester.getCenter(
      find.byKey(const ValueKey('fake-desktop-video')),
    );

    final gesture = await tester.startGesture(center);
    await tester.pump(const Duration(milliseconds: 600));
    await gesture.up();
    await tester.pump();

    final events = fake.inputs.whereType<DesktopPointerEvent>().toList();
    expect(events.map((event) => event.button).toSet(), {
      DesktopPointerButton.right,
    });
    expect(events.first.down, isTrue);
    expect(events.last.down, isFalse);

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('hardware mouse sends right, middle, hover and drag', (
    tester,
  ) async {
    final fake = await _pumpScreen(tester);
    final center = tester.getCenter(
      find.byKey(const ValueKey('fake-desktop-video')),
    );

    final right = await tester.startGesture(
      center,
      kind: PointerDeviceKind.mouse,
      buttons: kSecondaryMouseButton,
    );
    await tester.pump();
    await right.up();
    await tester.pump();

    final middle = await tester.startGesture(
      center,
      kind: PointerDeviceKind.mouse,
      buttons: kMiddleMouseButton,
    );
    await tester.pump();
    await middle.up();
    await tester.pump();

    final drag = await tester.startGesture(
      center,
      kind: PointerDeviceKind.mouse,
    );
    await drag.moveBy(const Offset(25, 10));
    await tester.pump();
    await drag.up();
    await tester.pump();

    final events = fake.inputs.whereType<DesktopPointerEvent>().toList();
    expect(
      events.where((event) => event.button == DesktopPointerButton.right),
      hasLength(2),
    );
    expect(
      events.where((event) => event.button == DesktopPointerButton.middle),
      hasLength(2),
    );
    final left = events
        .where((event) => event.button == DesktopPointerButton.left)
        .toList();
    expect(left.first.down, isTrue);
    expect(left.any((event) => event.move), isTrue);
    expect(left.last.down, isFalse);
    expect(left.last.move, isFalse);

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('scroll and hardware keys reach the transport', (tester) async {
    final fake = await _pumpScreen(tester);
    final center = tester.getCenter(
      find.byKey(const ValueKey('fake-desktop-video')),
    );

    await tester.sendEventToBinding(
      PointerScrollEvent(position: center, scrollDelta: const Offset(0, 120)),
    );
    await tester.pump();
    expect(fake.lastInput.value, isA<DesktopWheelEvent>());
    final wheel = fake.lastInput.value! as DesktopWheelEvent;
    expect(wheel.delta, 120);

    await tester.sendKeyDownEvent(LogicalKeyboardKey.keyA);
    await tester.pump();
    final key = fake.lastInput.value;
    expect(key, isA<DesktopKeyEvent>());
    expect(
      (key as DesktopKeyEvent).keyCode,
      PhysicalKeyboardKey.keyA.usbHidUsage,
    );
    expect(key.down, isTrue);

    await tester.sendKeyUpEvent(LogicalKeyboardKey.keyA);
    await tester.pump();
    expect((fake.lastInput.value! as DesktopKeyEvent).down, isFalse);

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('shows explicit unknown stats instead of placeholders', (
    tester,
  ) async {
    await _pumpScreen(
      tester,
      stats: const DesktopSessionStats(width: 1280, height: 832),
      simulateMetrics: false,
    );

    await _openStreamPanel(tester);
    expect(find.textContaining('1280×832'), findsWidgets);
    expect(find.textContaining('fps —'), findsWidgets);
    expect(find.textContaining('bitrate —'), findsWidgets);

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('immersive session only keeps the anchor and no top chrome', (
    tester,
  ) async {
    await _pumpScreen(tester);
    expect(find.byKey(const ValueKey('desktop-chrome-reveal')), findsNothing);
    expect(find.byKey(const ValueKey('desktop-settings')), findsNothing);
    expect(find.byKey(const ValueKey('desktop-fullscreen')), findsNothing);
    expect(_anchor, findsOneWidget);

    await tester.pump(const Duration(seconds: 4));
    expect(find.byKey(const ValueKey('desktop-chrome-reveal')), findsNothing);
    expect(_anchor, findsOneWidget);

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets(
    'trackpad mode moves relatively and does not click after a drag',
    (tester) async {
      final fake = await _pumpScreen(tester);
      await _openInputPanel(tester);
      await tester.tap(
        find.byKey(const ValueKey('desktop-input-mode-trackpad')),
      );
      await tester.pump();
      await _closeContextPanel(tester);

      final center = tester.getCenter(
        find.byKey(const ValueKey('fake-desktop-video')),
      );
      final gesture = await tester.startGesture(center);
      await gesture.moveBy(const Offset(50, 25));
      await tester.pump();
      await gesture.up();
      await tester.pump();

      final events = fake.inputs.whereType<DesktopPointerEvent>().toList();
      expect(events, isNotEmpty);
      expect(events.where((event) => event.down), isEmpty);
      expect(events.where((event) => event.move), isNotEmpty);
      expect(events.where((event) => event.down && event.move), isEmpty);

      await tester.pumpWidget(const SizedBox());
    },
  );

  testWidgets('three-finger swipe sends a native Mission Control gesture', (
    tester,
  ) async {
    final fake = await _pumpScreen(tester);
    await _openInputPanel(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-input-mode-trackpad')));
    await tester.pump();
    await _closeContextPanel(tester);
    fake.inputs.clear();

    final center = tester.getCenter(
      find.byKey(const ValueKey('fake-desktop-video')),
    );
    final first = await tester.startGesture(
      center + const Offset(-40, 0),
      pointer: 31,
    );
    final second = await tester.startGesture(center, pointer: 32);
    final third = await tester.startGesture(
      center + const Offset(40, 0),
      pointer: 33,
    );
    await tester.pump();
    await first.moveBy(const Offset(0, -80));
    await second.moveBy(const Offset(0, -80));
    await third.moveBy(const Offset(0, -80));
    await tester.pump();
    await first.up();
    await second.up();
    await third.up();
    await tester.pump();

    final gestures = fake.inputs.whereType<DesktopTrackpadEvent>().toList();
    expect(gestures, isNotEmpty);
    expect(gestures.first.gesture, DesktopTrackpadGesture.dockSwipe);
    expect(gestures.first.axis, DesktopDockSwipeAxis.vertical);
    expect(gestures.first.phase, DesktopTrackpadPhase.began);
    expect(gestures.first.progress, greaterThan(0));
    expect(gestures.last.phase, DesktopTrackpadPhase.ended);
    expect(fake.inputs.whereType<DesktopKeyEvent>(), isEmpty);

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('trackpad tap clicks at the relative cursor position', (
    tester,
  ) async {
    final fake = await _pumpScreen(tester);
    await _openInputPanel(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-input-mode-trackpad')));
    await tester.pump();
    await _closeContextPanel(tester);

    final center = tester.getCenter(
      find.byKey(const ValueKey('fake-desktop-video')),
    );
    final drag = await tester.startGesture(center);
    await drag.moveBy(const Offset(70, 0));
    await tester.pump();
    await drag.up();
    await tester.pump();

    fake.inputs.clear();
    await tester.tapAt(center);
    await tester.pump();

    final events = fake.inputs.whereType<DesktopPointerEvent>().toList();
    expect(events.map((event) => event.button), [
      DesktopPointerButton.left,
      DesktopPointerButton.left,
    ]);
    expect(events.first.position.dx, greaterThan(0.52));

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('double tap carries the native click count', (tester) async {
    final fake = await _pumpScreen(tester);
    await _openInputPanel(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-input-mode-trackpad')));
    await tester.pump();
    await _closeContextPanel(tester);

    final center = tester.getCenter(
      find.byKey(const ValueKey('fake-desktop-video')),
    );
    await tester.tapAt(center);
    await tester.pump();
    await tester.tapAt(center);
    await tester.pump();

    final downs = fake.inputs
        .whereType<DesktopPointerEvent>()
        .where((event) => event.down)
        .toList();
    expect(downs.map((event) => event.clickCount), [1, 2]);

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('two-finger tap sends a right click in trackpad mode', (
    tester,
  ) async {
    final fake = await _pumpScreen(tester);
    await _openInputPanel(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-input-mode-trackpad')));
    await tester.pump();
    await _closeContextPanel(tester);

    final center = tester.getCenter(
      find.byKey(const ValueKey('fake-desktop-video')),
    );
    final first = await tester.startGesture(center, pointer: 21);
    final second = await tester.startGesture(
      center + const Offset(60, 0),
      pointer: 22,
    );
    await tester.pump();
    await first.up();
    await second.up();
    await tester.pump();

    final events = fake.inputs.whereType<DesktopPointerEvent>().toList();
    expect(events.map((event) => event.button).toSet(), {
      DesktopPointerButton.right,
    });
    expect(events.first.down, isTrue);
    expect(events.last.down, isFalse);

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('control mode toggle in the input panel stops remote input', (
    tester,
  ) async {
    final fake = await _pumpScreen(tester);
    await _openInputPanel(tester);
    final controlToggle = find.byKey(
      const ValueKey('desktop-control-mode-toggle'),
    );
    await tester.ensureVisible(controlToggle);
    await tester.pump();
    await tester.tap(controlToggle);
    await tester.pump();
    await _closeContextPanel(tester);
    expect(fake.state.value.controlMode, DesktopControlMode.viewOnly);

    final before = fake.inputs.whereType<DesktopPointerEvent>().length;
    await tester.tap(find.byKey(const ValueKey('fake-desktop-video')));
    await tester.pump();
    expect(
      fake.inputs.whereType<DesktopPointerEvent>().length,
      before,
      reason: 'view-only drops taps',
    );

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('keyboard petal opens a live remote keyboard', (tester) async {
    final fake = await _pumpScreen(tester);
    await _openPetals(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-petal-keyboard')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 350));
    expect(
      find.byKey(const ValueKey('desktop-keyboard-input')),
      findsOneWidget,
    );
    expect(find.text('Send'), findsNothing);
    await tester.enterText(
      find.byKey(const ValueKey('desktop-keyboard-input')),
      'hello',
    );
    await tester.pump();
    expect(
      fake.inputs
          .whereType<DesktopTextEvent>()
          .map((event) => event.text)
          .join(),
      'hello',
    );
    await tester.tap(find.byIcon(Icons.keyboard_hide_rounded));
    await tester.pump(const Duration(milliseconds: 350));
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('mouse buttons click at the current remote cursor', (
    tester,
  ) async {
    final fake = await _pumpScreen(tester);
    final before = fake.inputs.whereType<DesktopPointerEvent>().length;
    await tester.tap(find.byKey(const ValueKey('desktop-mouse-left')));
    await tester.pump();
    final clicks = fake.inputs
        .whereType<DesktopPointerEvent>()
        .skip(before)
        .toList(growable: false);
    expect(clicks, hasLength(2));
    expect(clicks.first.button, DesktopPointerButton.left);
    expect(clicks.first.down, isTrue);
    expect(clicks.last.down, isFalse);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('gamepad joystick drag does not leak a remote pointer', (
    tester,
  ) async {
    final fake = await _pumpScreen(tester);
    await tester.tap(
      find.byKey(const ValueKey('desktop-quick-controls-toggle')),
    );
    await tester.pump();
    expect(find.byKey(const ValueKey('desktop-gamepad-layer')), findsOneWidget);
    final before = fake.inputs.whereType<DesktopPointerEvent>().length;
    await tester.dragFrom(const Offset(100, 400), const Offset(40, 0));
    await tester.pump();
    final after = fake.inputs.whereType<DesktopPointerEvent>().length;
    expect(after, before, reason: 'gamepad overlay owns the joystick drag');
    await tester.tap(find.byIcon(Icons.close));
    await tester.pump();
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('desktop settings tabs include stream, input and display', (
    tester,
  ) async {
    await _pumpScreen(tester);
    await _openStreamPanel(tester);
    expect(
      find.byKey(const ValueKey('desktop-context-tab-stream')),
      findsOneWidget,
    );
    expect(
      find.byKey(const ValueKey('desktop-context-tab-input')),
      findsOneWidget,
    );
    expect(
      find.byKey(const ValueKey('desktop-context-tab-display')),
      findsOneWidget,
    );
    expect(find.text('1280×832'), findsWidgets);
    expect(find.text('30 fps'), findsWidgets);
    expect(find.text('8 Mbps'), findsWidgets);

    await tester.tap(find.byKey(const ValueKey('desktop-context-tab-display')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 320));
    expect(find.text('Landscape'), findsOneWidget);
    expect(find.text('Portrait'), findsOneWidget);
    expect(find.text('Fit'), findsOneWidget);
    expect(find.text('Crop'), findsOneWidget);
    expect(find.text('Local cursor'), findsOneWidget);
    expect(find.text('Debug overlay'), findsOneWidget);
    await tester.tap(find.text('Portrait'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 200));
    expect(tester.takeException(), isNull);
    await tester.tap(find.byTooltip('Close'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 350));
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('two-finger pinch zooms and the input panel resets it', (
    tester,
  ) async {
    await _pumpScreen(tester);
    await _selectDirectTouch(tester);
    final center = tester.getCenter(
      find.byKey(const ValueKey('fake-desktop-video')),
    );
    final first = await tester.startGesture(
      center - const Offset(40, 0),
      pointer: 11,
    );
    final second = await tester.startGesture(
      center + const Offset(40, 0),
      pointer: 12,
    );
    await tester.pump();
    await first.moveTo(center - const Offset(100, 0));
    await second.moveTo(center + const Offset(100, 0));
    await tester.pump();

    await first.up();
    await second.up();
    await tester.pump();
    await _openInputPanel(tester);
    expect(find.text('2.5×'), findsOneWidget);
    await tester.ensureVisible(
      find.byKey(const ValueKey('desktop-zoom-reset')),
    );
    await tester.pump();
    await tester.tap(find.byKey(const ValueKey('desktop-zoom-reset')));
    await tester.pump();
    expect(find.text('1.0×'), findsOneWidget);

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('holding the anchor pans and zooms the local video', (
    tester,
  ) async {
    final fake = await _pumpScreen(tester);
    await _openInputPanel(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-input-mode-trackpad')));
    await tester.pump();
    await _closeContextPanel(tester);

    final anchorHold = await tester.startGesture(tester.getCenter(_anchor));
    await tester.pump(const Duration(milliseconds: 300));
    fake.inputs.clear();

    final center = tester.getCenter(
      find.byKey(const ValueKey('fake-desktop-video')),
    );
    final first = await tester.startGesture(
      center - const Offset(40, 0),
      pointer: 21,
    );
    final second = await tester.startGesture(
      center + const Offset(40, 0),
      pointer: 22,
    );
    await tester.pump();
    await first.moveTo(center - const Offset(100, 0));
    await second.moveTo(center + const Offset(100, 0));
    await tester.pump();
    expect(
      fake.inputs,
      isEmpty,
      reason: 'the held anchor owns touch input on the video surface',
    );

    await first.up();
    await tester.pump();
    await second.moveBy(const Offset(60, 0));
    await tester.pump();

    final transform = tester.widget<Transform>(
      find.byKey(const ValueKey('desktop-video-transform')),
    );
    expect(transform.transform.storage[12], greaterThan(20));

    await second.up();
    await tester.pump();
    await anchorHold.up();
    await tester.pump();

    await _openInputPanel(tester);
    expect(find.text('2.5×'), findsOneWidget);

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('failed connection offers Retry and reconnects', (tester) async {
    final fake = await _pumpScreen(tester, failConnects: 1);

    expect(find.text('Retry'), findsOneWidget);
    expect(fake.state.value.phase, DesktopSessionPhase.failed);

    await tester.tap(find.text('Retry'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 20));

    expect(fake.state.value.phase, DesktopSessionPhase.connected);
    expect(find.text('Retry'), findsNothing);
    expect(_anchor, findsOneWidget);

    await tester.pumpWidget(const SizedBox());
  });
}
