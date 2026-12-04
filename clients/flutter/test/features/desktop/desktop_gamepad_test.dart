import 'package:anytty_native/src/features/desktop/presentation/interaction/desktop_gamepad.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  testWidgets('floating joystick follows the initial touch and springs back', (
    tester,
  ) async {
    final joystick = <Offset>[];
    final keys = <(int, bool)>[];
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: SizedBox.expand(
            child: DesktopGamepadLayer(
              layout: DesktopGamepadLayout.defaults,
              onLayoutChanged: (_) {},
              onKey: (code, down) => keys.add((code, down)),
              onJoystick: joystick.add,
              onClose: () {},
              onShortcuts: () {},
            ),
          ),
        ),
      ),
    );

    final gesture = await tester.startGesture(const Offset(100, 500));
    await gesture.moveBy(const Offset(36, 0));
    await tester.pump();
    expect(joystick, isNotEmpty);
    expect(joystick.last.dx, greaterThan(0));
    await gesture.up();
    await tester.pump();
    expect(joystick.last, Offset.zero);
    expect(keys, isEmpty);
  });

  testWidgets('action buttons emit key down and up', (tester) async {
    final keys = <(int, bool)>[];
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: SizedBox.expand(
            child: DesktopGamepadLayer(
              layout: DesktopGamepadLayout.defaults,
              onLayoutChanged: (_) {},
              onKey: (code, down) => keys.add((code, down)),
              onJoystick: (_) {},
              onClose: () {},
              onShortcuts: () {},
            ),
          ),
        ),
      ),
    );

    await tester.tap(find.text('A'));
    await tester.pump();
    expect(keys, contains((0x28, true)));
    expect(keys, contains((0x28, false)));
  });
}
