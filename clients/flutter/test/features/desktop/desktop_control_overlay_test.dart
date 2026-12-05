import 'package:anytty_native/src/features/desktop/presentation/controls/desktop_control_config.dart';
import 'package:anytty_native/src/features/desktop/presentation/controls/desktop_control_overlay.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

DesktopControlConfig _configWith(DesktopControlStick stick) =>
    DesktopControlConfig.defaults.copyWith(
      showGamepad: true,
      sticks: [stick],
      buttons: const [],
    );

Future<void> _pump(
  WidgetTester tester,
  DesktopControlConfig config, {
  bool editing = false,
  ValueChanged<Offset>? onVector,
  ValueChanged<Offset>? onLook,
}) async {
  tester.view.physicalSize = const Size(800, 600);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  await tester.pumpWidget(
    MaterialApp(
      home: Scaffold(
        body: DesktopControlOverlay(
          config: config,
          editing: editing,
          onConfigChanged: (_) {},
          onAction: (_, _) {},
          onStickVector: (_, vector) => onVector?.call(vector),
          onLook: (_, vector) => onLook?.call(vector),
          onMouseButton: (_, _) {},
          onMenuAction: (_) {},
          onReleaseControls: () {},
        ),
      ),
    ),
  );
  await tester.pump();
}

void main() {
  testWidgets('d-pad emits discrete direction vectors, not analog values', (
    tester,
  ) async {
    final vectors = <Offset>[];
    await _pump(
      tester,
      _configWith(
        const DesktopControlStick(
          id: 'dpad',
          label: 'D-pad',
          kind: DesktopControlKind.dpad,
          position: Offset(0.5, 0.5),
        ),
      ),
      onVector: vectors.add,
    );
    final center = tester.getCenter(
      find.byKey(const ValueKey('desktop-control-stick-dpad')),
    );
    final gesture = await tester.startGesture(center);
    await gesture.moveBy(const Offset(55, 0));
    await tester.pump();
    expect(vectors, contains(const Offset(1, 0)));
    await gesture.up();
    await tester.pump();
    expect(vectors.last, Offset.zero);
  });

  testWidgets('controls near an edge stay fully inside the phone surface', (
    tester,
  ) async {
    await _pump(
      tester,
      DesktopControlConfig.defaults.copyWith(
        showGamepad: true,
        sticks: const [],
        buttons: const [
          DesktopControlButton(
            id: 'edge',
            label: 'Edge',
            action: DesktopControlAction.key(0x2c),
            position: Offset(0.99, 0.99),
            width: 120,
            height: 80,
          ),
        ],
      ),
    );
    final rect = tester.getRect(
      find.byKey(const ValueKey('desktop-control-button-edge')),
    );
    expect(rect.left, greaterThanOrEqualTo(0));
    expect(rect.top, greaterThanOrEqualTo(0));
    expect(rect.right, lessThanOrEqualTo(800));
    expect(rect.bottom, lessThanOrEqualTo(600));
  });

  testWidgets('controls paint above the edit toolbar', (tester) async {
    await _pump(
      tester,
      DesktopControlConfig.defaults.copyWith(
        showGamepad: true,
        sticks: const [],
        buttons: const [
          DesktopControlButton(
            id: 'top',
            label: 'Top',
            action: DesktopControlAction.key(0x2c),
            position: Offset(0.2, 0.1),
            width: 100,
            height: 100,
          ),
        ],
      ),
      editing: true,
    );
    await tester.tap(find.byKey(const ValueKey('desktop-control-button-top')));
    await tester.pump();
    expect(find.byKey(const ValueKey('desktop-binder-top')), findsOneWidget);
  });

  testWidgets(
    'look stick emits per-frame relative output without key bindings',
    (tester) async {
      final look = <Offset>[];
      await _pump(
        tester,
        _configWith(
          const DesktopControlStick(
            id: 'look',
            label: 'Look',
            kind: DesktopControlKind.lookStick,
            position: Offset(0.5, 0.5),
            deadZone: 0.1,
          ),
        ),
        onLook: look.add,
      );
      final center = tester.getCenter(
        find.byKey(const ValueKey('desktop-control-stick-look')),
      );
      final gesture = await tester.startGesture(center);
      await gesture.moveBy(const Offset(55, 0));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 16));
      expect(look, isNotEmpty);
      expect(look.last.dx, greaterThan(0));
      await gesture.up();
      await tester.pumpWidget(const SizedBox());
    },
  );
}
