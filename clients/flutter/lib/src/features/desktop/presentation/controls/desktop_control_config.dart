import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:shared_preferences/shared_preferences.dart';

enum DesktopControlActionKind { key, mouse, text, macro }

enum DesktopControlMouseButton { left, middle, right }

/// The fixed control types available in the add-control menu.
enum DesktopControlKind { circleButton, rectButton, joystick, dpad, lookStick }

enum DesktopControlShape { circle, roundedRect, rect }

extension DesktopControlKindInfo on DesktopControlKind {
  bool get isButton =>
      this == DesktopControlKind.circleButton ||
      this == DesktopControlKind.rectButton;

  bool get isStick =>
      this == DesktopControlKind.joystick ||
      this == DesktopControlKind.dpad ||
      this == DesktopControlKind.lookStick;

  bool get isLookStick => this == DesktopControlKind.lookStick;

  bool get isDpad => this == DesktopControlKind.dpad;

  DesktopControlShape get buttonShape => this == DesktopControlKind.circleButton
      ? DesktopControlShape.circle
      : DesktopControlShape.roundedRect;
}

final class DesktopControlAction {
  const DesktopControlAction.key(this.keyCode, {this.modifiers = const <int>[]})
    : kind = DesktopControlActionKind.key,
      mouseButton = DesktopControlMouseButton.left,
      text = '',
      macroKeys = const <int>[],
      delayMs = 40;

  const DesktopControlAction.mouse(this.mouseButton)
    : kind = DesktopControlActionKind.mouse,
      keyCode = 0,
      modifiers = const <int>[],
      text = '',
      macroKeys = const <int>[],
      delayMs = 40;

  const DesktopControlAction.text(this.text)
    : kind = DesktopControlActionKind.text,
      keyCode = 0,
      modifiers = const <int>[],
      mouseButton = DesktopControlMouseButton.left,
      macroKeys = const <int>[],
      delayMs = 40;

  const DesktopControlAction.macro(this.macroKeys, {this.delayMs = 40})
    : kind = DesktopControlActionKind.macro,
      keyCode = 0,
      modifiers = const <int>[],
      mouseButton = DesktopControlMouseButton.left,
      text = '';

  final DesktopControlActionKind kind;
  final int keyCode;
  final List<int> modifiers;
  final DesktopControlMouseButton mouseButton;
  final String text;
  final List<int> macroKeys;
  final int delayMs;

  bool get isKey => kind == DesktopControlActionKind.key;
  bool get isMouse => kind == DesktopControlActionKind.mouse;
  bool get isText => kind == DesktopControlActionKind.text;
  bool get isMacro => kind == DesktopControlActionKind.macro;

  String get summary {
    switch (kind) {
      case DesktopControlActionKind.key:
        final mods = modifiers.map(desktopHidKeyName).join('+');
        return mods.isEmpty
            ? desktopHidKeyName(keyCode)
            : '$mods+${desktopHidKeyName(keyCode)}';
      case DesktopControlActionKind.mouse:
        return switch (mouseButton) {
          DesktopControlMouseButton.left => 'Mouse L',
          DesktopControlMouseButton.middle => 'Mouse M',
          DesktopControlMouseButton.right => 'Mouse R',
        };
      case DesktopControlActionKind.text:
        return text.length <= 24 ? text : '${text.substring(0, 21)}…';
      case DesktopControlActionKind.macro:
        return macroKeys.map(desktopHidKeyName).join(' → ');
    }
  }

  DesktopControlAction copyWith({
    int? keyCode,
    List<int>? modifiers,
    DesktopControlMouseButton? mouseButton,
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
      case DesktopControlActionKind.mouse:
        return DesktopControlAction.mouse(mouseButton ?? this.mouseButton);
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
    if (kind == DesktopControlActionKind.mouse) 'button': mouseButton.name,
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
    if (kind == DesktopControlActionKind.mouse.name) {
      return DesktopControlAction.mouse(switch (value['button']) {
        'middle' => DesktopControlMouseButton.middle,
        'right' => DesktopControlMouseButton.right,
        _ => DesktopControlMouseButton.left,
      });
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
      other.mouseButton == mouseButton &&
      other.text == text &&
      other.delayMs == delayMs &&
      _listEquals(other.modifiers, modifiers) &&
      _listEquals(other.macroKeys, macroKeys);

  @override
  int get hashCode => Object.hash(
    kind,
    keyCode,
    mouseButton,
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
    this.kind = DesktopControlKind.circleButton,
  });

  final String id;
  final String label;
  final DesktopControlAction action;

  /// Center, normalized to the full phone surface (including side rails).
  final Offset position;
  final double width;
  final double height;
  final DesktopControlKind kind;

  DesktopControlShape get shape => kind.buttonShape;

  DesktopControlButton copyWith({
    String? id,
    String? label,
    DesktopControlAction? action,
    Offset? position,
    double? width,
    double? height,
    DesktopControlKind? kind,
  }) => DesktopControlButton(
    id: id ?? this.id,
    label: label ?? this.label,
    action: action ?? this.action,
    position: position ?? this.position,
    width: width ?? this.width,
    height: height ?? this.height,
    kind: kind ?? this.kind,
  );

  Map<String, Object?> toJson() => <String, Object?>{
    'id': id,
    'label': label,
    'action': action.toJson(),
    'x': position.dx,
    'y': position.dy,
    'width': width,
    'height': height,
    'kind': kind.name,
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
      kind: switch (value['kind']) {
        'rectButton' => DesktopControlKind.rectButton,
        _ =>
          value['shape'] == 'roundedRect' || value['shape'] == 'rect'
              ? DesktopControlKind.rectButton
              : DesktopControlKind.circleButton,
      },
    );
  }
}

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

  DesktopControlAction forDirection(String direction) => switch (direction) {
    'up' => up,
    'down' => down,
    'left' => left,
    _ => right,
  };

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

final class DesktopControlStick {
  const DesktopControlStick({
    required this.id,
    required this.label,
    required this.kind,
    required this.position,
    this.width = 132,
    this.height = 132,
    this.bindings = DesktopJoystickBindings.defaults,
    this.deadZone = 0.28,
    this.hysteresis = 0.08,
    this.sensitivity = 1.0,
    this.invertX = false,
    this.invertY = false,
  });

  final String id;
  final String label;
  final DesktopControlKind kind;

  /// Center, normalized to the full phone surface (including side rails).
  final Offset position;
  final double width;
  final double height;
  final DesktopJoystickBindings bindings;
  final double deadZone;
  final double hysteresis;
  final double sensitivity;
  final bool invertX;
  final bool invertY;

  bool get isLook => kind.isLookStick;
  bool get isDpad => kind.isDpad;

  DesktopControlStick copyWith({
    String? id,
    String? label,
    DesktopControlKind? kind,
    Offset? position,
    double? width,
    double? height,
    DesktopJoystickBindings? bindings,
    double? deadZone,
    double? hysteresis,
    double? sensitivity,
    bool? invertX,
    bool? invertY,
  }) => DesktopControlStick(
    id: id ?? this.id,
    label: label ?? this.label,
    kind: kind ?? this.kind,
    position: position ?? this.position,
    width: width ?? this.width,
    height: height ?? this.height,
    bindings: bindings ?? this.bindings,
    deadZone: deadZone ?? this.deadZone,
    hysteresis: hysteresis ?? this.hysteresis,
    sensitivity: sensitivity ?? this.sensitivity,
    invertX: invertX ?? this.invertX,
    invertY: invertY ?? this.invertY,
  );

  Map<String, Object?> toJson() => <String, Object?>{
    'id': id,
    'label': label,
    'kind': kind.name,
    'x': position.dx,
    'y': position.dy,
    'width': width,
    'height': height,
    'bindings': bindings.toJson(),
    'deadZone': deadZone,
    'hysteresis': hysteresis,
    'sensitivity': sensitivity,
    'invertX': invertX,
    'invertY': invertY,
  };

  static DesktopControlStick? fromJson(Object? value) {
    if (value is! Map) return null;
    final id = value['id'];
    final label = value['label'];
    final x = value['x'];
    final y = value['y'];
    if (id is! String || label is! String || x is! num || y is! num) {
      return null;
    }
    return DesktopControlStick(
      id: id,
      label: label,
      kind: switch (value['kind']) {
        'dpad' => DesktopControlKind.dpad,
        'lookStick' => DesktopControlKind.lookStick,
        _ => DesktopControlKind.joystick,
      },
      position: Offset(
        x.toDouble().clamp(0.02, 0.98),
        y.toDouble().clamp(0.02, 0.98),
      ),
      width: value['width'] is num
          ? (value['width'] as num).toDouble().clamp(64, 420)
          : 132,
      height: value['height'] is num
          ? (value['height'] as num).toDouble().clamp(64, 420)
          : 132,
      bindings: DesktopJoystickBindings.fromJson(value['bindings']),
      deadZone: value['deadZone'] is num
          ? (value['deadZone'] as num).toDouble().clamp(0.05, 0.55)
          : 0.28,
      hysteresis: value['hysteresis'] is num
          ? (value['hysteresis'] as num).toDouble().clamp(0, 0.3)
          : 0.08,
      sensitivity: value['sensitivity'] is num
          ? (value['sensitivity'] as num).toDouble().clamp(0.15, 4)
          : 1,
      invertX: value['invertX'] == true,
      invertY: value['invertY'] == true,
    );
  }
}

final class DesktopControlConfig {
  const DesktopControlConfig({
    required this.anchor,
    required this.buttons,
    required this.sticks,
    required this.leftMouse,
    required this.rightMouse,
    this.zoomHold = const Offset(0.055, 0.32),
    this.systemKeyboard = const Offset(0.945, 0.23),
    this.shortcutKeyboard = const Offset(0.945, 0.36),
    this.showGamepad = false,
    this.showMouseButtons = true,
    this.showQuickActions = true,
    this.leftMouseWidth = 0.06,
    this.leftMouseHeight = 0.10,
    this.rightMouseWidth = 0.06,
    this.rightMouseHeight = 0.10,
    this.leftMouseShape = DesktopControlShape.circle,
    this.rightMouseShape = DesktopControlShape.circle,
    this.controlOpacity = 1.0,
    this.showControlBorders = true,
  });

  final Offset anchor;
  final List<DesktopControlButton> buttons;
  final List<DesktopControlStick> sticks;
  final Offset leftMouse;
  final Offset rightMouse;
  final Offset zoomHold;
  final Offset systemKeyboard;
  final Offset shortcutKeyboard;
  final bool showGamepad;
  final bool showMouseButtons;
  final bool showQuickActions;
  final double leftMouseWidth;
  final double leftMouseHeight;
  final double rightMouseWidth;
  final double rightMouseHeight;
  final DesktopControlShape leftMouseShape;
  final DesktopControlShape rightMouseShape;
  final double controlOpacity;
  final bool showControlBorders;

  static const defaults = DesktopControlConfig(
    anchor: Offset(0.07, 0.55),
    sticks: <DesktopControlStick>[
      DesktopControlStick(
        id: 'stick-left',
        label: 'Move',
        kind: DesktopControlKind.joystick,
        position: Offset(0.18, 0.72),
      ),
    ],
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
    leftMouse: Offset(0.055, 0.78),
    rightMouse: Offset(0.945, 0.78),
  );

  DesktopControlConfig copyWith({
    Offset? anchor,
    List<DesktopControlButton>? buttons,
    List<DesktopControlStick>? sticks,
    Offset? leftMouse,
    Offset? rightMouse,
    Offset? zoomHold,
    Offset? systemKeyboard,
    Offset? shortcutKeyboard,
    bool? showGamepad,
    bool? showMouseButtons,
    bool? showQuickActions,
    double? leftMouseWidth,
    double? leftMouseHeight,
    double? rightMouseWidth,
    double? rightMouseHeight,
    DesktopControlShape? leftMouseShape,
    DesktopControlShape? rightMouseShape,
    double? controlOpacity,
    bool? showControlBorders,
  }) => DesktopControlConfig(
    anchor: anchor ?? this.anchor,
    buttons: buttons ?? this.buttons,
    sticks: sticks ?? this.sticks,
    leftMouse: leftMouse ?? this.leftMouse,
    rightMouse: rightMouse ?? this.rightMouse,
    zoomHold: zoomHold ?? this.zoomHold,
    systemKeyboard: systemKeyboard ?? this.systemKeyboard,
    shortcutKeyboard: shortcutKeyboard ?? this.shortcutKeyboard,
    showGamepad: showGamepad ?? this.showGamepad,
    showMouseButtons: showMouseButtons ?? this.showMouseButtons,
    showQuickActions: showQuickActions ?? this.showQuickActions,
    leftMouseWidth: leftMouseWidth ?? this.leftMouseWidth,
    leftMouseHeight: leftMouseHeight ?? this.leftMouseHeight,
    rightMouseWidth: rightMouseWidth ?? this.rightMouseWidth,
    rightMouseHeight: rightMouseHeight ?? this.rightMouseHeight,
    leftMouseShape: leftMouseShape ?? this.leftMouseShape,
    rightMouseShape: rightMouseShape ?? this.rightMouseShape,
    controlOpacity: (controlOpacity ?? this.controlOpacity).clamp(0.2, 1.0),
    showControlBorders: showControlBorders ?? this.showControlBorders,
  );

  /// Resets control layout, mouse rails, opacity and borders back to defaults
  /// while preserving current visibility toggles.
  DesktopControlConfig resetLayoutPreservingVisibility() => defaults.copyWith(
    showGamepad: showGamepad,
    showMouseButtons: showMouseButtons,
    showQuickActions: showQuickActions,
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

  DesktopControlConfig withStick(DesktopControlStick stick) => copyWith(
    sticks: [
      for (final existing in sticks) existing.id == stick.id ? stick : existing,
    ],
  );

  DesktopControlConfig addStick(DesktopControlStick stick) =>
      copyWith(sticks: [...sticks, stick]);

  DesktopControlConfig removeStick(String id) =>
      copyWith(sticks: sticks.where((stick) => stick.id != id).toList());

  Map<String, Object?> toJson() => <String, Object?>{
    'version': 3,
    'anchorX': anchor.dx,
    'anchorY': anchor.dy,
    'leftMouseX': leftMouse.dx,
    'leftMouseY': leftMouse.dy,
    'rightMouseX': rightMouse.dx,
    'rightMouseY': rightMouse.dy,
    'zoomHoldX': zoomHold.dx,
    'zoomHoldY': zoomHold.dy,
    'systemKeyboardX': systemKeyboard.dx,
    'systemKeyboardY': systemKeyboard.dy,
    'shortcutKeyboardX': shortcutKeyboard.dx,
    'shortcutKeyboardY': shortcutKeyboard.dy,
    'showGamepad': showGamepad,
    'showMouseButtons': showMouseButtons,
    'showQuickActions': showQuickActions,
    'leftMouseWidth': leftMouseWidth,
    'leftMouseHeight': leftMouseHeight,
    'rightMouseWidth': rightMouseWidth,
    'rightMouseHeight': rightMouseHeight,
    'leftMouseShape': leftMouseShape.name,
    'rightMouseShape': rightMouseShape.name,
    'controlOpacity': controlOpacity,
    'showControlBorders': showControlBorders,
    'sticks': [for (final stick in sticks) stick.toJson()],
    'buttons': [for (final button in buttons) button.toJson()],
  };

  static DesktopControlConfig? fromJson(Object? value) {
    if (value is! Map) return null;
    final rawButtons = value['buttons'];
    if (rawButtons is! List) return null;
    final parsedButtons = rawButtons
        .map(DesktopControlButton.fromJson)
        .whereType<DesktopControlButton>()
        .toList(growable: false);
    final rawSticks = value['sticks'];
    final parsedSticks = rawSticks is List
        ? rawSticks
              .map(DesktopControlStick.fromJson)
              .whereType<DesktopControlStick>()
              .toList(growable: false)
        : <DesktopControlStick>[];
    final migratedSticks = rawSticks is List
        ? parsedSticks
        : _legacySticks(value, parsedSticks);
    final anchorX = value['anchorX'];
    final anchorY = value['anchorY'];
    final leftMouseX = value['leftMouseX'];
    final leftMouseY = value['leftMouseY'];
    final rightMouseX = value['rightMouseX'];
    final rightMouseY = value['rightMouseY'];
    final zoomHoldX = value['zoomHoldX'];
    final zoomHoldY = value['zoomHoldY'];
    final systemKeyboardX = value['systemKeyboardX'];
    final systemKeyboardY = value['systemKeyboardY'];
    final shortcutKeyboardX = value['shortcutKeyboardX'];
    final shortcutKeyboardY = value['shortcutKeyboardY'];
    return DesktopControlConfig(
      anchor: Offset(
        anchorX is num ? anchorX.toDouble().clamp(0.03, 0.97) : 0.07,
        anchorY is num ? anchorY.toDouble().clamp(0.03, 0.97) : 0.55,
      ),
      buttons: parsedButtons,
      sticks: migratedSticks,
      leftMouse: Offset(
        leftMouseX is num ? leftMouseX.toDouble().clamp(0.03, 0.97) : 0.055,
        leftMouseY is num ? leftMouseY.toDouble().clamp(0.03, 0.97) : 0.78,
      ),
      rightMouse: Offset(
        rightMouseX is num ? rightMouseX.toDouble().clamp(0.03, 0.97) : 0.945,
        rightMouseY is num ? rightMouseY.toDouble().clamp(0.03, 0.97) : 0.78,
      ),
      zoomHold: Offset(
        zoomHoldX is num ? zoomHoldX.toDouble().clamp(0.03, 0.97) : 0.055,
        zoomHoldY is num ? zoomHoldY.toDouble().clamp(0.05, 0.96) : 0.32,
      ),
      systemKeyboard: Offset(
        systemKeyboardX is num
            ? systemKeyboardX.toDouble().clamp(0.03, 0.97)
            : 0.945,
        systemKeyboardY is num
            ? systemKeyboardY.toDouble().clamp(0.05, 0.96)
            : 0.23,
      ),
      shortcutKeyboard: Offset(
        shortcutKeyboardX is num
            ? shortcutKeyboardX.toDouble().clamp(0.03, 0.97)
            : 0.945,
        shortcutKeyboardY is num
            ? shortcutKeyboardY.toDouble().clamp(0.05, 0.96)
            : 0.36,
      ),
      showGamepad: value['showGamepad'] == true,
      showMouseButtons: value['showMouseButtons'] != false,
      showQuickActions: value['showQuickActions'] != false,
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
      controlOpacity: value['controlOpacity'] is num
          ? (value['controlOpacity'] as num).toDouble().clamp(0.2, 1.0)
          : 1.0,
      showControlBorders: value['showControlBorders'] != false,
    );
  }

  static List<DesktopControlStick> _legacySticks(
    Map<dynamic, dynamic> value,
    List<DesktopControlStick> parsed,
  ) {
    if (parsed.isNotEmpty) return parsed;
    final stickX = value['stickX'];
    final stickY = value['stickY'];
    if (stickX is! num && stickY is! num) return const <DesktopControlStick>[];
    return <DesktopControlStick>[
      DesktopControlStick(
        id: 'stick-left',
        label: value['stickType'] == 'dpad' ? 'D-pad' : 'Move',
        kind: value['stickType'] == 'dpad'
            ? DesktopControlKind.dpad
            : DesktopControlKind.joystick,
        position: Offset(
          stickX is num ? stickX.toDouble().clamp(0.03, 0.97) : 0.18,
          stickY is num ? stickY.toDouble().clamp(0.03, 0.97) : 0.72,
        ),
        width: value['stickSize'] is num
            ? (value['stickSize'] as num).toDouble().clamp(80, 180)
            : 132,
        height: value['stickSize'] is num
            ? (value['stickSize'] as num).toDouble().clamp(80, 180)
            : 132,
        bindings: DesktopJoystickBindings.fromJson(value['joystick']),
        deadZone: value['stickDeadZone'] is num
            ? (value['stickDeadZone'] as num).toDouble().clamp(0.05, 0.55)
            : 0.28,
      ),
    ];
  }
}

DesktopControlShape _shapeFromName(Object? value) => switch (value) {
  'rect' => DesktopControlShape.rect,
  'roundedRect' => DesktopControlShape.roundedRect,
  _ => DesktopControlShape.circle,
};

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
      sticks: [
        DesktopControlStick(
          id: 'stick-left',
          label: 'Move',
          kind: DesktopControlKind.joystick,
          position: Offset(
            stickX is num ? stickX.toDouble() : 0.18,
            stickY is num ? stickY.toDouble() : 0.72,
          ),
        ),
      ],
      buttons: buttons,
      showGamepad: true,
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
  0x31: '\\',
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

/// Best-effort HID mapping for the on-screen keyboard fallback.
///
/// Physical keyboards should be captured as USB HID usages directly; this
/// helper is only for typing a single printable character when no hardware
/// keyboard is attached.
int? desktopHidKeyCodeForCharacter(String value) {
  if (value.length != 1) return null;
  final code = value.codeUnitAt(0);
  if (code >= 0x61 && code <= 0x7a) return 0x04 + code - 0x61; // a-z
  if (code >= 0x41 && code <= 0x5a) return 0x04 + code - 0x41; // A-Z
  if (code >= 0x31 && code <= 0x39) return 0x1e + code - 0x31; // 1-9
  return switch (value) {
    '0' => 0x27,
    '\n' || '\r' => 0x28,
    '\t' => 0x2b,
    ' ' => 0x2c,
    '-' => 0x2d,
    '=' => 0x2e,
    '[' => 0x2f,
    ']' => 0x30,
    '\\' => 0x31,
    ';' => 0x33,
    "'" => 0x34,
    '`' => 0x35,
    ',' => 0x36,
    '.' => 0x37,
    '/' => 0x38,
    _ => null,
  };
}
