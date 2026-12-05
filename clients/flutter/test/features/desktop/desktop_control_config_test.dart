import 'dart:convert';

import 'package:anytty_native/src/features/desktop/presentation/controls/desktop_control_config.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('key, text and macro actions round-trip through JSON', () {
    final actions = <DesktopControlAction>[
      const DesktopControlAction.key(0x1a, modifiers: [0xe1]),
      const DesktopControlAction.text('hello'),
      const DesktopControlAction.macro([0x1a, 0x16], delayMs: 35),
    ];
    for (final action in actions) {
      final decoded = DesktopControlAction.fromJson(
        jsonDecode(jsonEncode(action.toJson())),
      );
      expect(decoded, action);
    }
  });

  test('config round-trips buttons, joystick and rails', () {
    final config = DesktopControlConfig.defaults
        .copyWith(showGamepad: true, preset: 'custom')
        .addButton(
          const DesktopControlButton(
            id: 'l1',
            label: 'L1',
            action: DesktopControlAction.text('Q'),
            position: Offset(0.2, 0.2),
          ),
        );
    final decoded = DesktopControlConfig.fromJson(
      jsonDecode(jsonEncode(config.toJson())),
    );
    expect(decoded, isNotNull);
    expect(decoded!.showGamepad, isTrue);
    expect(decoded.buttons.last.label, 'L1');
    expect(decoded.buttons.last.action.text, 'Q');
    expect(decoded.joystick.left, config.joystick.left);
    expect(decoded.leftMouse, config.leftMouse);
  });

  test('button and rail geometry round-trips', () {
    final base = DesktopControlConfig.defaults;
    final button = base.buttons.first.copyWith(
      width: 180,
      height: 72,
      shape: DesktopControlShape.rect,
    );
    final config = base.copyWith(
      buttons: [button, ...base.buttons.skip(1)],
      leftMouseWidth: 0.28,
      leftMouseHeight: 0.82,
      leftMouseShape: DesktopControlShape.rect,
      stickDeadZone: 0.4,
      stickType: DesktopStickType.dpad,
    );
    final decoded = DesktopControlConfig.fromJson(
      jsonDecode(jsonEncode(config.toJson())),
    );
    expect(decoded!.buttons.first.width, 180);
    expect(decoded.buttons.first.height, 72);
    expect(decoded.buttons.first.shape, DesktopControlShape.rect);
    expect(decoded.leftMouseWidth, closeTo(0.28, 0.001));
    expect(decoded.leftMouseHeight, closeTo(0.82, 0.001));
    expect(decoded.leftMouseShape, DesktopControlShape.rect);
    expect(decoded.stickDeadZone, closeTo(0.4, 0.001));
    expect(decoded.stickType, DesktopStickType.dpad);
  });

  test('legacy key-only button JSON migrates', () {
    final button = DesktopControlButton.fromJson(<String, Object?>{
      'id': 'a',
      'label': 'A',
      'keyCode': 0x28,
      'x': 0.5,
      'y': 0.5,
    });
    expect(button, isNotNull);
    expect(button!.action.keyCode, 0x28);
  });

  test('preset changes buttons without resetting placement', () {
    final base = DesktopControlConfig.defaults.copyWith(
      anchor: const Offset(0.22, 0.44),
      stick: const Offset(0.33, 0.66),
      leftMouse: const Offset(0.1, 0.7),
      rightMouse: const Offset(0.9, 0.7),
    );
    final config = desktopControlPreset('xbox', base: base);
    expect(config.anchor, base.anchor);
    expect(config.stick, base.stick);
    expect(config.leftMouse, base.leftMouse);
    expect(config.rightMouse, base.rightMouse);
    expect(config.buttons, hasLength(10));
  });

  test('Xbox and PS5 presets add shoulder and menu buttons', () {
    for (final preset in ['xbox', 'ps5']) {
      final config = desktopControlPreset(preset);
      expect(config.preset, preset);
      expect(config.buttons, hasLength(10));
      expect(config.buttons.map((button) => button.id), contains('lb'));
      expect(config.buttons.map((button) => button.id), contains('menu'));
    }
    expect(desktopControlPreset('ps5').buttons.first.label, '✕');
  });
}
