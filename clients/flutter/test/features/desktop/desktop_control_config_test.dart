import 'dart:convert';

import 'package:anytty_native/src/features/desktop/presentation/controls/desktop_control_config.dart';
import 'package:anytty_native/src/features/desktop/presentation/controls/desktop_control_profiles.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('key, mouse, text and macro actions round-trip through JSON', () {
    final actions = <DesktopControlAction>[
      const DesktopControlAction.key(0x1a, modifiers: [0xe1]),
      const DesktopControlAction.mouse(DesktopControlMouseButton.right),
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

  test('config round-trips buttons, sticks and mouse rails', () {
    final config = DesktopControlConfig.defaults
        .copyWith(showGamepad: true)
        .addButton(
          const DesktopControlButton(
            id: 'l1',
            label: 'L1',
            action: DesktopControlAction.mouse(DesktopControlMouseButton.left),
            position: Offset(0.2, 0.2),
            kind: DesktopControlKind.rectButton,
          ),
        )
        .addStick(
          const DesktopControlStick(
            id: 'look',
            label: 'Look',
            kind: DesktopControlKind.lookStick,
            position: Offset(0.7, 0.7),
            deadZone: 0.31,
            sensitivity: 1.8,
            invertY: true,
          ),
        );
    final decoded = DesktopControlConfig.fromJson(
      jsonDecode(jsonEncode(config.toJson())),
    );
    expect(decoded, isNotNull);
    expect(decoded!.showGamepad, isTrue);
    expect(decoded.buttons.last.label, 'L1');
    expect(decoded.buttons.last.kind, DesktopControlKind.rectButton);
    expect(
      decoded.buttons.last.action.mouseButton,
      DesktopControlMouseButton.left,
    );
    expect(decoded.sticks, hasLength(2));
    expect(decoded.sticks.last.kind, DesktopControlKind.lookStick);
    expect(decoded.sticks.last.deadZone, closeTo(0.31, 0.001));
    expect(decoded.sticks.last.invertY, isTrue);
    expect(decoded.leftMouse, config.leftMouse);
  });

  test('button and stick geometry round-trips', () {
    final base = DesktopControlConfig.defaults;
    final button = base.buttons.first.copyWith(
      width: 180,
      height: 72,
      kind: DesktopControlKind.rectButton,
    );
    final stick = base.sticks.first.copyWith(
      width: 190,
      height: 160,
      deadZone: 0.4,
      hysteresis: 0.12,
    );
    final config = base.copyWith(
      buttons: [button, ...base.buttons.skip(1)],
      sticks: [stick],
      leftMouseWidth: 0.28,
      leftMouseHeight: 0.82,
      leftMouseShape: DesktopControlShape.rect,
    );
    final decoded = DesktopControlConfig.fromJson(
      jsonDecode(jsonEncode(config.toJson())),
    );
    expect(decoded!.buttons.first.width, 180);
    expect(decoded.buttons.first.height, 72);
    expect(decoded.buttons.first.shape, DesktopControlShape.roundedRect);
    expect(decoded.sticks.single.width, 190);
    expect(decoded.sticks.single.deadZone, closeTo(0.4, 0.001));
    expect(decoded.sticks.single.hysteresis, closeTo(0.12, 0.001));
    expect(decoded.leftMouseWidth, closeTo(0.28, 0.001));
    expect(decoded.leftMouseShape, DesktopControlShape.rect);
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

  test('version 2 config migrates its single stick and joystick bindings', () {
    final decoded = DesktopControlConfig.fromJson(<String, Object?>{
      'version': 2,
      'buttons': <Object?>[],
      'showGamepad': true,
      'stickX': 0.33,
      'stickY': 0.66,
      'stickType': 'dpad',
      'stickDeadZone': 0.4,
      'joystick': const DesktopJoystickBindings(
        up: DesktopControlAction.key(0x52),
        down: DesktopControlAction.key(0x51),
        left: DesktopControlAction.key(0x50),
        right: DesktopControlAction.key(0x4f),
      ).toJson(),
    });
    expect(decoded, isNotNull);
    expect(decoded!.sticks, hasLength(1));
    expect(decoded.sticks.single.kind, DesktopControlKind.dpad);
    expect(decoded.sticks.single.position, const Offset(0.33, 0.66));
    expect(decoded.sticks.single.deadZone, closeTo(0.4, 0.001));
    expect(decoded.sticks.single.bindings.up.keyCode, 0x52);
  });

  test('profile store creates and persists a default recipe', () async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    final store = DesktopControlProfileStore();
    final first = await store.load();
    expect(first.profiles, hasLength(1));
    expect(first.active.name, '默认');

    final saved = first
        .withProfile(
          DesktopControlProfile(
            id: 'game',
            name: '游戏',
            config: first.active.config.copyWith(showGamepad: true),
          ),
        )
        .activate('game');
    await store.save(saved);
    final loaded = await store.load();
    expect(loaded.active.name, '游戏');
    expect(loaded.active.config.showGamepad, isTrue);
  });

  test('profiles preserve complete layouts and active selection', () {
    final set = DesktopControlProfileSet(
      profiles: [
        const DesktopControlProfile(
          id: 'office',
          name: '办公',
          config: DesktopControlConfig.defaults,
        ),
        DesktopControlProfile(
          id: 'game',
          name: '游戏',
          config: DesktopControlConfig.defaults.copyWith(showGamepad: true),
        ),
      ],
      activeId: 'office',
    );
    final decoded = DesktopControlProfileSet.fromJson(
      jsonDecode(jsonEncode(set.toJson())),
    );
    expect(decoded, isNotNull);
    expect(decoded!.profiles, hasLength(2));
    expect(decoded.active.name, '办公');
    final switched = decoded.activate('game');
    expect(switched.active.config.showGamepad, isTrue);
    expect(decoded.remove('office').activeId, 'game');
  });

  test('quick action positions and visibility round-trip and reset', () {
    final custom = DesktopControlConfig.defaults.copyWith(
      showQuickActions: false,
      zoomHold: const Offset(0.12, 0.48),
      systemKeyboard: const Offset(0.88, 0.25),
      shortcutKeyboard: const Offset(0.88, 0.40),
    );
    final decoded = DesktopControlConfig.fromJson(
      jsonDecode(jsonEncode(custom.toJson())),
    )!;
    expect(decoded.showQuickActions, isFalse);
    expect(decoded.zoomHold, const Offset(0.12, 0.48));
    expect(decoded.systemKeyboard, const Offset(0.88, 0.25));
    expect(decoded.shortcutKeyboard, const Offset(0.88, 0.40));

    final reset = decoded.resetLayoutPreservingVisibility();
    expect(reset.showQuickActions, isFalse);
    expect(reset.zoomHold, DesktopControlConfig.defaults.zoomHold);
    expect(reset.systemKeyboard, DesktopControlConfig.defaults.systemKeyboard);
    expect(
      reset.shortcutKeyboard,
      DesktopControlConfig.defaults.shortcutKeyboard,
    );
  });
}
