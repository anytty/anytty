import 'package:anytty_native/src/features/desktop/data/fake_desktop_transport.dart';
import 'package:anytty_native/src/features/desktop/domain/desktop_session.dart';
import 'package:anytty_native/src/features/desktop/presentation/desktop_session_screen.dart';
import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:shared_preferences/shared_preferences.dart';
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

Finder get _anchor => find.byKey(const ValueKey('desktop-anchor'));
Finder get _video => find.byKey(const ValueKey('fake-desktop-video'));

Future<void> _openMenu(WidgetTester tester) async {
  await tester.tap(_anchor);
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 60));
}

Future<void> _openSettings(
  WidgetTester tester, {
  String menuKey = 'desktop-anchor-menu-stream',
}) async {
  await _openMenu(tester);
  await tester.tap(find.byKey(ValueKey(menuKey)));
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 100));
}

Future<void> _showGamepad(WidgetTester tester) async {
  await _openMenu(tester);
  await tester.tap(find.byKey(const ValueKey('desktop-anchor-menu-gamepad')));
  await tester.pump();
}

Future<void> _startEdit(WidgetTester tester) async {
  await _openMenu(tester);
  await tester.tap(find.byKey(const ValueKey('desktop-anchor-menu-edit')));
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 80));
}

void main() {
  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

  testWidgets('connects, renders, and sends a normal video click', (
    tester,
  ) async {
    final fake = await _pumpScreen(tester);
    expect(_video, findsOneWidget);
    expect(_anchor, findsOneWidget);
    expect(find.byKey(const ValueKey('desktop-mouse-left')), findsOneWidget);
    expect(find.byKey(const ValueKey('desktop-mouse-right')), findsOneWidget);

    await tester.tapAt(tester.getCenter(_video));
    await tester.pump();
    final events = fake.inputs.whereType<DesktopPointerEvent>().toList();
    expect(events, hasLength(2));
    expect(events.first.button, DesktopPointerButton.left);
    expect(events.first.down, isTrue);

    // Hardware volume keys must pass through to the OS volume controller and
    // never be forwarded as remote desktop keys.
    await tester.sendKeyDownEvent(LogicalKeyboardKey.audioVolumeUp);
    await tester.sendKeyUpEvent(LogicalKeyboardKey.audioVolumeUp);
    await tester.sendKeyDownEvent(LogicalKeyboardKey.audioVolumeDown);
    await tester.sendKeyUpEvent(LogicalKeyboardKey.audioVolumeDown);
    await tester.pump();
    expect(fake.inputs.whereType<DesktopKeyEvent>(), isEmpty);
    expect(events.last.down, isFalse);

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('trackpad drag sends relative movement', (tester) async {
    final fake = await _pumpScreen(tester);
    final gesture = await tester.startGesture(tester.getCenter(_video));
    await gesture.moveBy(const Offset(40, 20));
    await tester.pump();
    await gesture.up();
    await tester.pump();
    final events = fake.inputs.whereType<DesktopPointerEvent>().toList();
    expect(events, isNotEmpty);
    expect(events.any((event) => event.move), isTrue);
    expect(events.any((event) => event.down), isFalse);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('hardware mouse still uses native button semantics', (
    tester,
  ) async {
    final fake = await _pumpScreen(tester);
    final center = tester.getCenter(_video);
    final right = await tester.startGesture(
      center,
      kind: PointerDeviceKind.mouse,
      buttons: kSecondaryMouseButton,
    );
    await tester.pump();
    await right.up();
    await tester.pump();
    final events = fake.inputs.whereType<DesktopPointerEvent>().toList();
    expect(events.map((event) => event.button).toSet(), {
      DesktopPointerButton.right,
    });
    expect(events.first.down, isTrue);
    expect(events.last.down, isFalse);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('settings sheet is anchored to the physical right edge', (
    tester,
  ) async {
    await _pumpScreen(tester);
    await _openSettings(tester);
    expect(
      find.byKey(const ValueKey('desktop-settings-panel')),
      findsOneWidget,
    );
    for (final tab in ['stream', 'input', 'display']) {
      expect(find.byKey(ValueKey('desktop-settings-tab-$tab')), findsOneWidget);
    }
    final rect = tester.getRect(
      find.byKey(const ValueKey('desktop-settings-panel')),
    );
    expect(rect.right, closeTo(800, 0.5));
    await tester.tap(find.byKey(const ValueKey('desktop-settings-close')));
    await tester.pump();
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('menu can show the gamepad and controls', (tester) async {
    await _pumpScreen(tester);
    await _openMenu(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-anchor-menu-gamepad')));
    await tester.pump();
    expect(
      find.byKey(const ValueKey('desktop-control-stick-stick-left')),
      findsOneWidget,
    );
    expect(
      find.byKey(const ValueKey('desktop-control-button-a')),
      findsOneWidget,
    );
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('hiding gamepad removes keys and sticks', (tester) async {
    await _pumpScreen(tester);
    await _showGamepad(tester);
    expect(
      find.byKey(const ValueKey('desktop-control-button-a')),
      findsOneWidget,
    );
    expect(
      find.byKey(const ValueKey('desktop-control-stick-stick-left')),
      findsOneWidget,
    );
    await _openMenu(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-anchor-menu-gamepad')));
    await tester.pump();
    expect(
      find.byKey(const ValueKey('desktop-control-button-a')),
      findsNothing,
    );
    expect(
      find.byKey(const ValueKey('desktop-control-stick-stick-left')),
      findsNothing,
    );
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('edit mode captures a key and binds it to a button', (
    tester,
  ) async {
    final fake = await _pumpScreen(tester);
    await _openMenu(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-anchor-menu-gamepad')));
    await tester.pump();
    await _openMenu(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-anchor-menu-edit')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 80));

    final button = find.byKey(const ValueKey('desktop-control-button-a'));
    await tester.tap(button);
    await tester.pump();
    expect(find.byKey(const ValueKey('desktop-binder-action')), findsOneWidget);
    await tester.tap(find.byKey(const ValueKey('desktop-binder-action')));
    await tester.pump();
    expect(
      find.byKey(const ValueKey('desktop-binder-capturing')),
      findsOneWidget,
    );
    await tester.sendKeyEvent(LogicalKeyboardKey.keyW);
    await tester.pump();
    await tester.tap(find.byKey(const ValueKey('desktop-binder-close')));
    await tester.pump();
    await tester.tap(find.byKey(const ValueKey('desktop-controls-edit-done')));
    await tester.pump();
    await tester.tap(button);
    await tester.pump();
    final keys = fake.inputs.whereType<DesktopKeyEvent>().toList();
    expect(keys.map((event) => event.keyCode), contains(0x1a));
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('gamepad button emits its configured HID action', (tester) async {
    final fake = await _pumpScreen(tester);
    await _openMenu(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-anchor-menu-gamepad')));
    await tester.pump();
    await tester.tap(find.byKey(const ValueKey('desktop-control-button-a')));
    await tester.pump();
    final keys = fake.inputs.whereType<DesktopKeyEvent>().toList();
    expect(keys.map((event) => event.keyCode), [0x28, 0x28]);
    expect(keys.first.down, isTrue);
    expect(keys.last.down, isFalse);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('stick movement does not release a held action button', (
    tester,
  ) async {
    final fake = await _pumpScreen(tester);
    await _openMenu(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-anchor-menu-gamepad')));
    await tester.pump();

    final button = await tester.startGesture(
      tester.getCenter(find.byKey(const ValueKey('desktop-control-button-a'))),
      pointer: 1,
    );
    await tester.pump();
    final stickCenter = tester.getCenter(
      find.byKey(const ValueKey('desktop-control-stick-stick-left')),
    );
    final stick = await tester.startGesture(stickCenter, pointer: 2);
    await tester.pump();
    await stick.moveBy(const Offset(50, 0));
    await tester.pump();
    await stick.up();
    await tester.pump();

    final enter = fake.inputs
        .whereType<DesktopKeyEvent>()
        .where((event) => event.keyCode == 0x28)
        .toList();
    expect(enter, hasLength(1));
    expect(enter.single.down, isTrue);

    await button.up();
    await tester.pump();
    final released = fake.inputs
        .whereType<DesktopKeyEvent>()
        .where((event) => event.keyCode == 0x28)
        .toList();
    expect(released.last.down, isFalse);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('add menu creates a look stick without keyboard bindings', (
    tester,
  ) async {
    await _pumpScreen(tester);
    await _openMenu(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-anchor-menu-edit')));
    await tester.pump();
    await tester.tap(find.byKey(const ValueKey('desktop-controls-add')));
    await tester.pump();
    expect(
      find.byKey(const ValueKey('desktop-controls-add-menu')),
      findsOneWidget,
    );
    await tester.tap(
      find.byKey(const ValueKey('desktop-controls-add-lookStick')),
    );
    await tester.pump();
    expect(find.byKey(const ValueKey('desktop-binder-action')), findsNothing);
    expect(
      find.byKey(const ValueKey('desktop-binder-direction-up')),
      findsNothing,
    );
    expect(find.text('Dead zone'), findsOneWidget);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('profiles menu can save and switch a recipe', (tester) async {
    await _pumpScreen(tester);
    await _openMenu(tester);
    await tester.tap(
      find.byKey(const ValueKey('desktop-anchor-menu-profiles')),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 350));
    final save = find.byKey(const ValueKey('desktop-profile-save'));
    await tester.scrollUntilVisible(save, 200);
    await tester.tap(save);
    await tester.pump();
    await tester.enterText(find.byType(TextField).last, 'Game');
    await tester.tap(find.text('Save').last);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));
    await _openMenu(tester);
    await tester.tap(
      find.byKey(const ValueKey('desktop-anchor-menu-profiles')),
    );
    await tester.pump();
    expect(find.text('Game'), findsWidgets);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('edit mode resizes a control from a corner handle', (
    tester,
  ) async {
    await _pumpScreen(tester);
    await _showGamepad(tester);
    await _startEdit(tester);
    final frame = find.byKey(const ValueKey('desktop-control-button-a'));
    await tester.tap(frame);
    await tester.pump();
    final before = tester.getRect(frame);
    final handle = find.descendant(
      of: frame,
      matching: find.byKey(const ValueKey('desktop-control-resize-br')),
    );
    expect(handle, findsOneWidget);
    await tester.drag(handle, const Offset(38, 24));
    await tester.pump();
    final after = tester.getRect(frame);
    expect(after.width, greaterThan(before.width + 20));
    expect(after.height, greaterThan(before.height + 10));
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('binder can be dragged by its header and stays on screen', (
    tester,
  ) async {
    await _pumpScreen(tester);
    await _showGamepad(tester);
    await _startEdit(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-control-button-a')));
    await tester.pump();
    final header = find.byKey(const ValueKey('desktop-binder-header'));
    expect(header, findsOneWidget);
    final before = tester.getRect(header);
    await tester.drag(header, const Offset(-120, 80));
    await tester.pump();
    final after = tester.getRect(header);
    expect(after.left, lessThan(before.left - 60));
    expect(after.top, greaterThan(before.top + 30));
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('dragging a control accumulates movement without jumping', (
    tester,
  ) async {
    await _pumpScreen(tester);
    await _showGamepad(tester);
    await _startEdit(tester);
    final frame = find.byKey(const ValueKey('desktop-control-button-a'));
    final before = tester.getRect(frame);
    final gesture = await tester.startGesture(before.center);
    for (var i = 0; i < 4; i++) {
      await gesture.moveBy(const Offset(20, 0));
      await tester.pump();
    }
    await gesture.up();
    await tester.pump();
    final after = tester.getRect(frame);
    expect(after.center.dx, greaterThan(before.center.dx + 40));
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('hiding the gamepad while editing really hides it', (
    tester,
  ) async {
    await _pumpScreen(tester);
    await _showGamepad(tester);
    await _startEdit(tester);
    await _openMenu(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-anchor-menu-gamepad')));
    await tester.pump();
    expect(
      find.byKey(const ValueKey('desktop-control-button-a')),
      findsNothing,
    );
    expect(find.byKey(const ValueKey('desktop-controls-add')), findsOneWidget);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('edit mode freezes remote pointer input', (tester) async {
    final fake = await _pumpScreen(tester);
    await _startEdit(tester);
    final before = fake.inputs.length;
    await tester.tapAt(tester.getCenter(_video));
    await tester.pump();
    expect(fake.inputs.length, before);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('anchor drag accumulates movement instead of resetting', (
    tester,
  ) async {
    await _pumpScreen(tester);
    final before = tester.getCenter(_anchor);
    final gesture = await tester.startGesture(before);
    await gesture.moveBy(const Offset(30, 0));
    await tester.pump();
    await gesture.moveBy(const Offset(30, 0));
    await tester.pump();
    await gesture.up();
    await tester.pump();
    final after = tester.getCenter(_anchor);
    expect(after.dx, greaterThan(before.dx + 10));
    expect(find.byKey(const ValueKey('desktop-anchor-menu')), findsNothing);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('mouse rail buttons send normal pointer events', (tester) async {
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
    expect(clicks.last.down, isFalse);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('keyboard menu opens a system keyboard and types live', (
    tester,
  ) async {
    final fake = await _pumpScreen(tester);
    await _openMenu(tester);
    await tester.tap(
      find.byKey(const ValueKey('desktop-anchor-menu-keyboard')),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 300));
    expect(
      find.byKey(const ValueKey('desktop-keyboard-input')),
      findsOneWidget,
    );
    await tester.enterText(
      find.byKey(const ValueKey('desktop-keyboard-input')),
      'hello',
    );
    await tester.pump();
    expect(
      fake.inputs.whereType<DesktopTextEvent>().map((e) => e.text).join(),
      'hello',
    );
    await tester.tap(find.byIcon(Icons.keyboard_hide_rounded));
    await tester.pump();
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('failed connection still offers retry', (tester) async {
    final fake = await _pumpScreen(tester, failConnects: 1);
    expect(find.text('Retry'), findsOneWidget);
    expect(fake.state.value.phase, DesktopSessionPhase.failed);
    await tester.tap(find.text('Retry'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 20));
    expect(fake.state.value.phase, DesktopSessionPhase.connected);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets(
    'hold-to-zoom intercepts pinch and pan locally without sending remote input and double-tap resets',
    (tester) async {
      final fake = await _pumpScreen(tester);
      final zoomFinder = find.byKey(const ValueKey('desktop-quick-zoom'));
      final transformFinder = find.byKey(
        const ValueKey('desktop-video-transform'),
      );
      expect(zoomFinder, findsOneWidget);
      expect(
        find.byKey(const ValueKey('desktop-quick-system-keyboard')),
        findsOneWidget,
      );
      expect(
        find.byKey(const ValueKey('desktop-quick-shortcut-keyboard')),
        findsOneWidget,
      );

      final beforeInputs = fake.inputs.length;
      final holdGesture = await tester.startGesture(
        tester.getCenter(zoomFinder),
      );
      await tester.pump();

      // Pinch outward with two fingers on the video while holding zoom.
      final f1 = await tester.startGesture(const Offset(360, 200));
      final f2 = await tester.startGesture(const Offset(440, 200));
      await tester.pump();
      await f1.moveTo(const Offset(300, 200));
      await f2.moveTo(const Offset(500, 200));
      await tester.pump();

      final zoomed = tester.widget<Transform>(transformFinder).transform;
      expect(zoomed.storage[0], greaterThan(2.0));

      // Lift second finger and pan with first finger.
      await f2.up();
      await tester.pump();
      await f1.moveBy(const Offset(60, 30));
      await tester.pump();

      final panned = tester.widget<Transform>(transformFinder).transform;
      expect(panned.storage[12], isNot(0.0));

      // Release zoom button BEFORE lifting pan finger; residual movement must
      // not leak to the remote host.
      await holdGesture.up();
      await tester.pump();
      await f1.moveBy(const Offset(25, 10));
      await f1.up();
      await tester.pump();

      expect(fake.inputs.length, beforeInputs);

      // Zoom stays persisted after releasing the hold button.
      final afterRelease = tester.widget<Transform>(transformFinder).transform;
      expect(afterRelease.storage[0], greaterThan(2.0));

      // Double-tap zoom button to reset back to 1.0x.
      await tester.tap(zoomFinder);
      await tester.pump(const Duration(milliseconds: 80));
      await tester.tap(zoomFinder);
      await tester.pump();

      final reset = tester.widget<Transform>(transformFinder).transform;
      expect(reset.storage[0], closeTo(1.0, 1e-6));
      expect(reset.storage[12], closeTo(0.0, 1e-6));
      expect(reset.storage[13], closeTo(0.0, 1e-6));
      await tester.pumpWidget(const SizedBox());
    },
  );
}
