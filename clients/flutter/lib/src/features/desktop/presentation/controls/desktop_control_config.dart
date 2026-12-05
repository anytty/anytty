import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:shared_preferences/shared_preferences.dart';

enum DesktopControlActionKind { key, text, macro }

enum DesktopControlShape { circle, roundedRect, rect }

enum DesktopStickType { joystick, dpad }

final class DesktopControlAction {
  const DesktopControlAction.key(this.keyCode, {this.modifiers = const <int>[]})
    : kind = DesktopControlActionKind.key,
      text = '',
      macroKeys = const <int>[],
      delayMs = 40;

  const DesktopControlAction.text(this.text)
    : kind = DesktopControlActionKind.text,
      keyCode = 0,
      modifiers = const <int>[],
      macroKeys = const <int>[],
      delayMs = 40;

  const DesktopControlAction.macro(this.macroKeys, {this.delayMs = 40})
    : kind = DesktopControlActionKind.macro,
      keyCode = 0,
      text = '',
      modifiers = const <int>[];

  final DesktopControlActionKind kind;
  final int keyCode;
  final List<int> modifiers;
  final String text;
  final List<int> macroKeys;
  final int delayMs;

  bool get isKey => kind == DesktopControlActionKind.key;
  bool get isText => kind == DesktopControlActionKind.text;
  bool get isMacro => kind == DesktopControlActionKind.macro;

  String get summary {
    switch (kind) {
      case DesktopControlActionKind.key:
        final mods = modifiers.map(desktopHidKeyName).join('+');
        return mods.isEmpty
            ? desktopHidKeyName(keyCode)
            : '$mods+${desktopHidKeyName(keyCode)}';
      case DesktopControlActionKind.text:
        return text.length <= 24 ? text : '${text.substring(0, 21)}…';
      case DesktopControlActionKind.macro:
        return macroKeys.map(desktopHidKeyName).join(' → ');
    }
  }

  DesktopControlAction copyWith({
    int? keyCode,
    List<int>? modifiers,
    String? text,
    List<int>? macroKeys,
    int? delayMs,
  }) {
    switch (kind) {
      case DesktopControlActionKind.key:
        return DesktopControlAction.key(
          keyCode ?? this.keyCode,
          modifiers: modifiers ?? this.modifiers,
        );
      case DesktopControlActionKind.text:
        return DesktopControlAction.text(text ?? this.text);
      case DesktopControlActionKind.macro:
        return DesktopControlAction.macro(
          macroKeys ?? this.macroKeys,
          delayMs: delayMs ?? this.delayMs,
        );
    }
  }

  Map<String, Object?> toJson() => <String, Object?>{
    'kind': kind.name,
    if (kind == DesktopControlActionKind.key) 'keyCode': keyCode,
    if (kind == DesktopControlActionKind.key && modifiers.isNotEmpty)
      'modifiers': modifiers,
    if (kind == DesktopControlActionKind.text) 'text': text,
    if (kind == DesktopControlActionKind.macro) 'keys': macroKeys,
    if (kind == DesktopControlActionKind.macro) 'delayMs': delayMs,
  };

  static DesktopControlAction? fromJson(Object? value) {
    if (value is num) return DesktopControlAction.key(value.toInt());
    if (value is! Map) return null;
    if (!value.containsKey('kind')) {
      final legacy = value['keyCode'];
      return legacy is num ? DesktopControlAction.key(legacy.toInt()) : null;
    }
    final kind = value['kind'];
    if (kind == DesktopControlActionKind.key.name) {
      final keyCode = value['keyCode'];
      if (keyCode is! num) return null;
      final rawModifiers = value['modifiers'];
      final modifiers = rawModifiers is List
          ? rawModifiers.whereType<num>().map((v) => v.toInt()).toList()
          : const <int>[];
      return DesktopControlAction.key(keyCode.toInt(), modifiers: modifiers);
    }
    if (kind == DesktopControlActionKind.text.name) {
      final text = value['text'];
      return text is String ? DesktopControlAction.text(text) : null;
    }
    if (kind == DesktopControlActionKind.macro.name) {
      final rawKeys = value['keys'];
      if (rawKeys is! List) return null;
      final keys = rawKeys.whereType<num>().map((v) => v.toInt()).toList();
      final delay = value['delayMs'];
      return DesktopControlAction.macro(
        keys,
        delayMs: delay is num ? delay.toInt().clamp(0, 1000) : 40,
      );
    }
    return null;
  }

  @override
  bool operator ==(Object other) =>
      other is DesktopControlAction &&
      other.kind == kind &&
      other.keyCode == keyCode &&
      other.text == text &&
      other.delayMs == delayMs &&
      _listEquals(other.modifiers, modifiers) &&
      _listEquals(other.macroKeys, macroKeys);

  @override
  int get hashCode => Object.hash(
    kind,
    keyCode,
    text,
    delayMs,
    Object.hashAll(modifiers),
    Object.hashAll(macroKeys),
  );
}

bool _listEquals(List<int> a, List<int> b) {
  if (identical(a, b)) return true;
  if (a.length != b.length) return false;
  for (var i = 0; i < a.length; i++) {
    if (a[i] != b[i]) return false;
  }
  return true;
}

final class DesktopControlButton {
  const DesktopControlButton({
    required this.id,
    required this.label,
    required this.action,
    required this.position,
    this.width = 54,
    this.height = 54,
    this.shape = DesktopControlShape.circle,
  });

  final String id;
  final String label;
  final DesktopControlAction action;
  final Offset position;
  final double width;
  final double height;
  final DesktopControlShape shape;

  DesktopControlButton copyWith({
    String? id,
    String? label,
    DesktopControlAction? action,
    Offset? position,
    double? width,
    double? height,
    DesktopControlShape? shape,
  }) => DesktopControlButton(
    id: id ?? this.id,
    label: label ?? this.label,
    action: action ?? this.action,
    position: position ?? this.position,
    width: width ?? this.width,
    height: height ?? this.height,
    shape: shape ?? this.shape,
  );

  Map<String, Object?> toJson() => <String, Object?>{
    'id': id,
    'label': label,
    'action': action.toJson(),
    'x': position.dx,
    'y': position.dy,
    'width': width,
    'height': height,
    'shape': shape.name,
  };

  static DesktopControlButton? fromJson(Object? value) {
    if (value is! Map) return null;
    final id = value['id'];
    final label = value['label'];
    final x = value['x'];
    final y = value['y'];
    if (id is! String || label is! String || x is! num || y is! num) {
      return null;
    }
    final action = DesktopControlAction.fromJson(value['action'] ?? value);
    if (action == null) return null;
    return DesktopControlButton(
      id: id,
      label: label,
      action: action,
      position: Offset(
        x.toDouble().clamp(0.02, 0.98),
        y.toDouble().clamp(0.02, 0.98),
      ),
      width: value['width'] is num
          ? (value['width'] as num).toDouble().clamp(28, 600)
          : 54,
      height: value['height'] is num
          ? (value['height'] as num).toDouble().clamp(28, 600)
          : 54,
      shape: _shapeFromName(value['shape']),
    );
  }
}

DesktopControlShape _shapeFromName(Object? value) => switch (value) {
  'rect' => DesktopControlShape.rect,
  'roundedRect' => DesktopControlShape.roundedRect,
  _ => DesktopControlShape.circle,
};

final class DesktopJoystickBindings {
  const DesktopJoystickBindings({
    required this.up,
    required this.down,
    required this.left,
    required this.right,
  });

  final DesktopControlAction up;
  final DesktopControlAction down;
  final DesktopControlAction left;
  final DesktopControlAction right;

  static const defaults = DesktopJoystickBindings(
    up: DesktopControlAction.key(0x1a),
    down: DesktopControlAction.key(0x16),
    left: DesktopControlAction.key(0x04),
    right: DesktopControlAction.key(0x07),
  );

  DesktopJoystickBindings copyWith({
    DesktopControlAction? up,
    DesktopControlAction? down,
    DesktopControlAction? left,
    DesktopControlAction? right,
  }) => DesktopJoystickBindings(
    up: up ?? this.up,
    down: down ?? this.down,
    left: left ?? this.left,
    right: right ?? this.right,
  );

  Map<String, Object?> toJson() => <String, Object?>{
    'up': up.toJson(),
    'down': down.toJson(),
    'left': left.toJson(),
    'right': right.toJson(),
  };

  static DesktopJoystickBindings fromJson(Object? value) {
    if (value is! Map) return defaults;
    return DesktopJoystickBindings(
      up: DesktopControlAction.fromJson(value['up']) ?? defaults.up,
      down: DesktopControlAction.fromJson(value['down']) ?? defaults.down,
      left: DesktopControlAction.fromJson(value['left']) ?? defaults.left,
      right: DesktopControlAction.fromJson(value['right']) ?? defaults.right,
    );
  }
}

final class DesktopControlConfig {
  const DesktopControlConfig({
    required this.anchor,
    required this.stick,
    required this.buttons,
    required this.joystick,
    required this.leftMouse,
    required this.rightMouse,
    this.showGamepad = false,
    this.showMouseButtons = true,
    this.preset = 'custom',
    this.stickSize = 112,
    this.buttonSize = 54,
    this.leftMouseWidth = 0.06,
    this.leftMouseHeight = 0.10,
    this.rightMouseWidth = 0.06,
    this.rightMouseHeight = 0.10,
    this.leftMouseShape = DesktopControlShape.circle,
    this.rightMouseShape = DesktopControlShape.circle,
    this.stickDeadZone = 0.28,
    this.stickType = DesktopStickType.joystick,
  });

  final Offset anchor;
  final Offset stick;
  final List<DesktopControlButton> buttons;
  final DesktopJoystickBindings joystick;
  final Offset leftMouse;
  final Offset rightMouse;
  final bool showGamepad;
  final bool showMouseButtons;
  final String preset;
  final double stickSize;
  final double buttonSize;
  final double leftMouseWidth;
  final double leftMouseHeight;
  final double rightMouseWidth;
  final double rightMouseHeight;
  final DesktopControlShape leftMouseShape;
  final DesktopControlShape rightMouseShape;
  final double stickDeadZone;
  final DesktopStickType stickType;

  static const defaults = DesktopControlConfig(
    anchor: Offset(0.07, 0.55),
    stick: Offset(0.18, 0.72),
    buttons: <DesktopControlButton>[
      DesktopControlButton(
        id: 'a',
        label: 'A',
        action: DesktopControlAction.key(0x28),
        position: Offset(0.86, 0.70),
      ),
      DesktopControlButton(
        id: 'b',
        label: 'B',
        action: DesktopControlAction.key(0x29),
        position: Offset(0.75, 0.78),
      ),
      DesktopControlButton(
        id: 'x',
        label: 'X',
        action: DesktopControlAction.key(0x2c),
        position: Offset(0.75, 0.62),
      ),
      DesktopControlButton(
        id: 'y',
        label: 'Y',
        action: DesktopControlAction.key(0x2b),
        position: Offset(0.64, 0.70),
      ),
    ],
    joystick: DesktopJoystickBindings.defaults,
    leftMouse: Offset(0.055, 0.78),
    rightMouse: Offset(0.945, 0.78),
  );

  DesktopControlConfig copyWith({
    Offset? anchor,
    Offset? stick,
    List<DesktopControlButton>? buttons,
    DesktopJoystickBindings? joystick,
    Offset? leftMouse,
    Offset? rightMouse,
    bool? showGamepad,
    bool? showMouseButtons,
    String? preset,
    double? stickSize,
    double? buttonSize,
    double? leftMouseWidth,
    double? leftMouseHeight,
    double? rightMouseWidth,
    double? rightMouseHeight,
    DesktopControlShape? leftMouseShape,
    DesktopControlShape? rightMouseShape,
    double? stickDeadZone,
    DesktopStickType? stickType,
  }) => DesktopControlConfig(
    anchor: anchor ?? this.anchor,
    stick: stick ?? this.stick,
    buttons: buttons ?? this.buttons,
    joystick: joystick ?? this.joystick,
    leftMouse: leftMouse ?? this.leftMouse,
    rightMouse: rightMouse ?? this.rightMouse,
    showGamepad: showGamepad ?? this.showGamepad,
    showMouseButtons: showMouseButtons ?? this.showMouseButtons,
    preset: preset ?? this.preset,
    stickSize: stickSize ?? this.stickSize,
    buttonSize: buttonSize ?? this.buttonSize,
    leftMouseWidth: leftMouseWidth ?? this.leftMouseWidth,
    leftMouseHeight: leftMouseHeight ?? this.leftMouseHeight,
    rightMouseWidth: rightMouseWidth ?? this.rightMouseWidth,
    rightMouseHeight: rightMouseHeight ?? this.rightMouseHeight,
    leftMouseShape: leftMouseShape ?? this.leftMouseShape,
    rightMouseShape: rightMouseShape ?? this.rightMouseShape,
    stickDeadZone: stickDeadZone ?? this.stickDeadZone,
    stickType: stickType ?? this.stickType,
  );

  DesktopControlConfig withButton(DesktopControlButton button) => copyWith(
    buttons: [
      for (final existing in buttons)
        existing.id == button.id ? button : existing,
    ],
  );

  DesktopControlConfig addButton(DesktopControlButton button) =>
      copyWith(buttons: [...buttons, button]);

  DesktopControlConfig removeButton(String id) =>
      copyWith(buttons: buttons.where((button) => button.id != id).toList());

  Map<String, Object?> toJson() => <String, Object?>{
    'version': 2,
    'anchorX': anchor.dx,
    'anchorY': anchor.dy,
    'stickX': stick.dx,
    'stickY': stick.dy,
    'leftMouseX': leftMouse.dx,
    'leftMouseY': leftMouse.dy,
    'rightMouseX': rightMouse.dx,
    'rightMouseY': rightMouse.dy,
    'showGamepad': showGamepad,
    'showMouseButtons': showMouseButtons,
    'preset': preset,
    'stickSize': stickSize,
    'buttonSize': buttonSize,
    'leftMouseWidth': leftMouseWidth,
    'leftMouseHeight': leftMouseHeight,
    'rightMouseWidth': rightMouseWidth,
    'rightMouseHeight': rightMouseHeight,
    'leftMouseShape': leftMouseShape.name,
    'rightMouseShape': rightMouseShape.name,
    'stickDeadZone': stickDeadZone,
    'stickType': stickType.name,
    'joystick': joystick.toJson(),
    'buttons': [for (final button in buttons) button.toJson()],
  };

  static DesktopControlConfig? fromJson(Object? value) {
    if (value is! Map) return null;
    final rawButtons = value['buttons'];
    if (rawButtons is! List) return null;
    final parsed = rawButtons
        .map(DesktopControlButton.fromJson)
        .whereType<DesktopControlButton>()
        .toList(growable: false);
    final anchorX = value['anchorX'];
    final anchorY = value['anchorY'];
    final stickX = value['stickX'];
    final stickY = value['stickY'];
    final leftMouseX = value['leftMouseX'];
    final leftMouseY = value['leftMouseY'];
    final rightMouseX = value['rightMouseX'];
    final rightMouseY = value['rightMouseY'];
    return DesktopControlConfig(
      anchor: Offset(
        anchorX is num ? anchorX.toDouble().clamp(0.03, 0.97) : 0.07,
        anchorY is num ? anchorY.toDouble().clamp(0.03, 0.97) : 0.55,
      ),
      stick: Offset(
        stickX is num ? stickX.toDouble().clamp(0.03, 0.97) : 0.18,
        stickY is num ? stickY.toDouble().clamp(0.03, 0.97) : 0.72,
      ),
      buttons: parsed,
      joystick: DesktopJoystickBindings.fromJson(value['joystick']),
      leftMouse: Offset(
        leftMouseX is num ? leftMouseX.toDouble().clamp(0.03, 0.97) : 0.055,
        leftMouseY is num ? leftMouseY.toDouble().clamp(0.03, 0.97) : 0.78,
      ),
      rightMouse: Offset(
        rightMouseX is num ? rightMouseX.toDouble().clamp(0.03, 0.97) : 0.945,
        rightMouseY is num ? rightMouseY.toDouble().clamp(0.03, 0.97) : 0.78,
      ),
      showGamepad: value['showGamepad'] == true,
      showMouseButtons: value['showMouseButtons'] != false,
      preset: value['preset'] is String ? value['preset'] as String : 'custom',
      stickSize: value['stickSize'] is num
          ? (value['stickSize'] as num).toDouble().clamp(80, 180)
          : 112,
      buttonSize: value['buttonSize'] is num
          ? (value['buttonSize'] as num).toDouble().clamp(38, 88)
          : 54,
      leftMouseWidth: value['leftMouseWidth'] is num
          ? (value['leftMouseWidth'] as num).toDouble().clamp(0.03, 0.95)
          : 0.06,
      leftMouseHeight: value['leftMouseHeight'] is num
          ? (value['leftMouseHeight'] as num).toDouble().clamp(0.03, 0.98)
          : 0.10,
      rightMouseWidth: value['rightMouseWidth'] is num
          ? (value['rightMouseWidth'] as num).toDouble().clamp(0.03, 0.95)
          : 0.06,
      rightMouseHeight: value['rightMouseHeight'] is num
          ? (value['rightMouseHeight'] as num).toDouble().clamp(0.03, 0.98)
          : 0.10,
      leftMouseShape: _shapeFromName(value['leftMouseShape']),
      rightMouseShape: _shapeFromName(value['rightMouseShape']),
      stickDeadZone: value['stickDeadZone'] is num
          ? (value['stickDeadZone'] as num).toDouble().clamp(0.05, 0.55)
          : 0.28,
      stickType: value['stickType'] == DesktopStickType.dpad.name
          ? DesktopStickType.dpad
          : DesktopStickType.joystick,
    );
  }
}

final class DesktopControlConfigStore {
  static const _key = 'anytty.desktop.controls.v2';
  static const _legacyKey = 'anytty.desktop.gamepad.layout.v1';

  Future<DesktopControlConfig> load() async {
    try {
      final preferences = await SharedPreferences.getInstance();
      final raw = preferences.getString(_key);
      if (raw != null && raw.isNotEmpty) {
        return DesktopControlConfig.fromJson(jsonDecode(raw)) ??
            DesktopControlConfig.defaults;
      }
      final legacy = preferences.getString(_legacyKey);
      if (legacy != null && legacy.isNotEmpty) {
        final migrated = _fromLegacy(jsonDecode(legacy));
        if (migrated != null) {
          await preferences.setString(_key, jsonEncode(migrated.toJson()));
          return migrated;
        }
      }
      return DesktopControlConfig.defaults;
    } catch (_) {
      return DesktopControlConfig.defaults;
    }
  }

  static DesktopControlConfig? _fromLegacy(Object? value) {
    if (value is! Map) return null;
    final rawButtons = value['buttons'];
    if (rawButtons is! List) return null;
    final buttons = rawButtons
        .map((raw) {
          if (raw is! Map) return null;
          final id = raw['id'];
          final label = raw['label'];
          final keyCode = raw['keyCode'];
          final x = raw['x'];
          final y = raw['y'];
          if (id is! String ||
              label is! String ||
              keyCode is! num ||
              x is! num ||
              y is! num) {
            return null;
          }
          return DesktopControlButton(
            id: id,
            label: label,
            action: DesktopControlAction.key(keyCode.toInt()),
            position: Offset(x.toDouble(), y.toDouble()),
          );
        })
        .whereType<DesktopControlButton>()
        .toList(growable: false);
    if (buttons.isEmpty) return null;
    final stickX = value['stickX'];
    final stickY = value['stickY'];
    return DesktopControlConfig.defaults.copyWith(
      stick: Offset(
        stickX is num ? stickX.toDouble() : 0.18,
        stickY is num ? stickY.toDouble() : 0.72,
      ),
      buttons: buttons,
      showGamepad: true,
      preset: 'custom',
    );
  }

  Future<void> save(DesktopControlConfig config) async {
    try {
      final preferences = await SharedPreferences.getInstance();
      await preferences.setString(_key, jsonEncode(config.toJson()));
    } catch (_) {
      // A failed preference write must not break input.
    }
  }
}

DesktopControlConfig desktopControlPreset(
  String preset, {
  DesktopControlConfig? base,
}) {
  final current = base ?? DesktopControlConfig.defaults;
  if (preset == 'custom') {
    return current.copyWith(preset: 'custom');
  }
  const positions = <String, Offset>{
    'a': Offset(0.88, 0.72),
    'b': Offset(0.78, 0.80),
    'x': Offset(0.78, 0.64),
    'y': Offset(0.68, 0.72),
    'lb': Offset(0.20, 0.16),
    'rb': Offset(0.80, 0.16),
    'lt': Offset(0.10, 0.10),
    'rt': Offset(0.90, 0.10),
    'view': Offset(0.60, 0.18),
    'menu': Offset(0.72, 0.18),
  };
  final labels = switch (preset) {
    'xbox' => <String, String>{
      'a': 'A',
      'b': 'B',
      'x': 'X',
      'y': 'Y',
      'lb': 'LB',
      'rb': 'RB',
      'lt': 'LT',
      'rt': 'RT',
      'view': 'View',
      'menu': 'Menu',
    },
    'ps5' => <String, String>{
      'a': '✕',
      'b': '○',
      'x': '□',
      'y': '△',
      'lb': 'L1',
      'rb': 'R1',
      'lt': 'L2',
      'rt': 'R2',
      'view': 'Create',
      'menu': 'Options',
    },
    _ => <String, String>{
      for (final button in current.buttons) button.id: button.label,
    },
  };
  const keys = <String, int>{
    'a': 0x28,
    'b': 0x29,
    'x': 0x2c,
    'y': 0x2b,
    'lb': 0x14,
    'rb': 0x08,
    'lt': 0xe1,
    'rt': 0xe0,
    'view': 0x2b,
    'menu': 0x28,
  };
  const ids = ['a', 'b', 'x', 'y', 'lb', 'rb', 'lt', 'rt', 'view', 'menu'];
  return current.copyWith(
    preset: preset,
    buttons: [
      for (final id in ids)
        DesktopControlButton(
          id: id,
          label: labels[id] ?? id.toUpperCase(),
          action: DesktopControlAction.key(keys[id] ?? 0x2c),
          position: positions[id] ?? const Offset(0.5, 0.5),
        ),
    ],
  );
}

const _desktopHidKeyNames = <int, String>{
  0x04: 'A',
  0x05: 'B',
  0x06: 'C',
  0x07: 'D',
  0x08: 'E',
  0x09: 'F',
  0x0a: 'G',
  0x0b: 'H',
  0x0c: 'I',
  0x0d: 'J',
  0x0e: 'K',
  0x0f: 'L',
  0x10: 'M',
  0x11: 'N',
  0x12: 'O',
  0x13: 'P',
  0x14: 'Q',
  0x15: 'R',
  0x16: 'S',
  0x17: 'T',
  0x18: 'U',
  0x19: 'V',
  0x1a: 'W',
  0x1b: 'X',
  0x1c: 'Y',
  0x1d: 'Z',
  0x28: 'Enter',
  0x29: 'Esc',
  0x2a: 'Backspace',
  0x2b: 'Tab',
  0x2c: 'Space',
  0x2d: '-',
  0x2e: '=',
  0x2f: '[',
  0x30: ']',
  0x31: '\\\\',
  0x33: ';',
  0x34: '\'',
  0x35: '`',
  0x36: ',',
  0x37: '.',
  0x38: '/',
  0x4f: '→',
  0x50: '←',
  0x51: '↓',
  0x52: '↑',
  0xe0: 'Ctrl',
  0xe1: 'Shift',
  0xe2: 'Alt',
  0xe3: 'Meta',
  0x39: 'Caps',
  0x3a: 'F1',
  0x3b: 'F2',
  0x3c: 'F3',
  0x3d: 'F4',
  0x3e: 'F5',
  0x3f: 'F6',
  0x40: 'F7',
  0x41: 'F8',
  0x42: 'F9',
  0x43: 'F10',
  0x44: 'F11',
  0x45: 'F12',
};

String desktopHidKeyName(int keyCode) =>
    _desktopHidKeyNames[keyCode] ?? '0x${keyCode.toRadixString(16)}';
