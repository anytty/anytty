import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../../../app/anytty_localizations.dart';

/// One editable on-screen gamepad button. [position] is normalized to the
/// video viewport (0..1), so layouts survive rotation and different phones.
final class DesktopGamepadButton {
  const DesktopGamepadButton({
    required this.id,
    required this.label,
    required this.keyCode,
    required this.position,
  });

  final String id;
  final String label;
  final int keyCode;
  final Offset position;

  DesktopGamepadButton copyWith({Offset? position}) => DesktopGamepadButton(
    id: id,
    label: label,
    keyCode: keyCode,
    position: position ?? this.position,
  );

  Map<String, Object?> toJson() => <String, Object?>{
    'id': id,
    'label': label,
    'keyCode': keyCode,
    'x': position.dx,
    'y': position.dy,
  };

  static DesktopGamepadButton? fromJson(Object? value) {
    if (value is! Map) return null;
    final id = value['id'];
    final label = value['label'];
    final keyCode = value['keyCode'];
    final x = value['x'];
    final y = value['y'];
    if (id is! String ||
        label is! String ||
        keyCode is! num ||
        x is! num ||
        y is! num) {
      return null;
    }
    return DesktopGamepadButton(
      id: id,
      label: label,
      keyCode: keyCode.toInt(),
      position: Offset(
        x.toDouble().clamp(0.04, 0.96),
        y.toDouble().clamp(0.04, 0.96),
      ),
    );
  }
}

/// Editable gamepad layout. The joystick and action buttons are independent
/// overlays; no opaque panel is drawn over the desktop.
final class DesktopGamepadLayout {
  const DesktopGamepadLayout({
    required this.stick,
    required this.buttons,
    this.stickSize = 112,
    this.buttonSize = 54,
  });

  final Offset stick;
  final List<DesktopGamepadButton> buttons;
  final double stickSize;
  final double buttonSize;

  static const defaults = DesktopGamepadLayout(
    stick: Offset(0.18, 0.72),
    buttons: [
      DesktopGamepadButton(
        id: 'a',
        label: 'A',
        keyCode: 0x28, // Enter
        position: Offset(0.86, 0.70),
      ),
      DesktopGamepadButton(
        id: 'b',
        label: 'B',
        keyCode: 0x29, // Escape
        position: Offset(0.75, 0.78),
      ),
      DesktopGamepadButton(
        id: 'x',
        label: 'X',
        keyCode: 0x2c, // Space
        position: Offset(0.75, 0.62),
      ),
      DesktopGamepadButton(
        id: 'y',
        label: 'Y',
        keyCode: 0x2b, // Tab
        position: Offset(0.64, 0.70),
      ),
    ],
  );

  DesktopGamepadLayout copyWith({
    Offset? stick,
    List<DesktopGamepadButton>? buttons,
  }) => DesktopGamepadLayout(
    stick: stick ?? this.stick,
    buttons: buttons ?? this.buttons,
    stickSize: stickSize,
    buttonSize: buttonSize,
  );

  DesktopGamepadLayout withButtonPosition(String id, Offset position) {
    return copyWith(
      buttons: [
        for (final button in buttons)
          button.id == id ? button.copyWith(position: position) : button,
      ],
    );
  }

  Map<String, Object?> toJson() => <String, Object?>{
    'stickX': stick.dx,
    'stickY': stick.dy,
    'buttons': [for (final button in buttons) button.toJson()],
  };

  static DesktopGamepadLayout? fromJson(Object? value) {
    if (value is! Map) return null;
    final stickX = value['stickX'];
    final stickY = value['stickY'];
    final rawButtons = value['buttons'];
    if (stickX is! num || stickY is! num || rawButtons is! List) return null;
    final buttons = rawButtons
        .map(DesktopGamepadButton.fromJson)
        .whereType<DesktopGamepadButton>()
        .toList(growable: false);
    if (buttons.length < 4) return null;
    return DesktopGamepadLayout(
      stick: Offset(
        stickX.toDouble().clamp(0.08, 0.92),
        stickY.toDouble().clamp(0.08, 0.92),
      ),
      buttons: buttons,
    );
  }
}

/// Persists the player's control positions per installation.
final class DesktopGamepadLayoutStore {
  static const _key = 'anytty.desktop.gamepad.layout.v1';

  Future<DesktopGamepadLayout> load() async {
    try {
      final preferences = await SharedPreferences.getInstance();
      final raw = preferences.getString(_key);
      if (raw == null || raw.isEmpty) return DesktopGamepadLayout.defaults;
      return DesktopGamepadLayout.fromJson(jsonDecode(raw)) ??
          DesktopGamepadLayout.defaults;
    } catch (_) {
      return DesktopGamepadLayout.defaults;
    }
  }

  Future<void> save(DesktopGamepadLayout layout) async {
    try {
      final preferences = await SharedPreferences.getInstance();
      await preferences.setString(_key, jsonEncode(layout.toJson()));
    } catch (_) {
      // A failed preference write must not break the input overlay.
    }
  }
}

/// Full-screen gamepad controls. The layer itself is transparent and only its
/// control hit targets receive pointers; the rest of the video remains usable.
final class DesktopGamepadLayer extends StatefulWidget {
  const DesktopGamepadLayer({
    super.key,
    required this.layout,
    required this.onLayoutChanged,
    required this.onKey,
    required this.onJoystick,
    required this.onClose,
    required this.onShortcuts,
    this.initialEditing = false,
  });

  final DesktopGamepadLayout layout;
  final ValueChanged<DesktopGamepadLayout> onLayoutChanged;
  final void Function(int keyCode, bool down) onKey;
  final ValueChanged<Offset> onJoystick;
  final VoidCallback onClose;
  final VoidCallback onShortcuts;
  final bool initialEditing;

  @override
  State<DesktopGamepadLayer> createState() => _DesktopGamepadLayerState();
}

final class _DesktopGamepadLayerState extends State<DesktopGamepadLayer> {
  late bool _editing = widget.initialEditing;
  final Map<int, Offset> _dragStarts = <int, Offset>{};
  Offset _joystick = Offset.zero;

  @override
  void didUpdateWidget(covariant DesktopGamepadLayer oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (!_editing && _joystick != Offset.zero) {
      _joystick = Offset.zero;
      widget.onJoystick(Offset.zero);
    }
  }

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, constraints) {
        final size = constraints.biggest;
        final stickCenter = Offset(
          widget.layout.stick.dx * size.width,
          widget.layout.stick.dy * size.height,
        );
        return Stack(
          fit: StackFit.expand,
          children: [
            Positioned(
              left: 14,
              top: 14,
              child: _GamepadToolbar(
                editing: _editing,
                onEdit: () {
                  if (_joystick != Offset.zero) {
                    _joystick = Offset.zero;
                    widget.onJoystick(Offset.zero);
                  }
                  setState(() => _editing = !_editing);
                },
                onShortcuts: widget.onShortcuts,
                onClose: widget.onClose,
              ),
            ),
            Positioned(
              left: stickCenter.dx - widget.layout.stickSize / 2,
              top: stickCenter.dy - widget.layout.stickSize / 2,
              child: GestureDetector(
                behavior: HitTestBehavior.opaque,
                onPanStart: _editing
                    ? (_) => _dragStarts[0] = widget.layout.stick
                    : null,
                onPanUpdate: (details) {
                  if (_editing) {
                    final start = _dragStarts[0] ?? widget.layout.stick;
                    final next = Offset(
                      (start.dx + details.delta.dx / size.width).clamp(
                        0.08,
                        0.92,
                      ),
                      (start.dy + details.delta.dy / size.height).clamp(
                        0.08,
                        0.92,
                      ),
                    );
                    _dragStarts[0] = next;
                    widget.onLayoutChanged(widget.layout.copyWith(stick: next));
                    return;
                  }
                  final local = details.localPosition;
                  final radius = widget.layout.stickSize / 2;
                  final vector = Offset(
                    ((local.dx - radius) / radius).clamp(-1.0, 1.0),
                    ((local.dy - radius) / radius).clamp(-1.0, 1.0),
                  );
                  _joystick = vector;
                  widget.onJoystick(vector);
                },
                onPanEnd: _editing
                    ? (_) => _dragStarts.remove(0)
                    : (_) {
                        _joystick = Offset.zero;
                        widget.onJoystick(Offset.zero);
                      },
                onPanCancel: () {
                  _dragStarts.remove(0);
                  if (!_editing) {
                    _joystick = Offset.zero;
                    widget.onJoystick(Offset.zero);
                  }
                },
                child: _Joystick(
                  size: widget.layout.stickSize,
                  vector: _joystick,
                  editing: _editing,
                ),
              ),
            ),
            for (final button in widget.layout.buttons)
              Positioned(
                left:
                    button.position.dx * size.width -
                    widget.layout.buttonSize / 2,
                top:
                    button.position.dy * size.height -
                    widget.layout.buttonSize / 2,
                child: GestureDetector(
                  behavior: HitTestBehavior.opaque,
                  onPanStart: _editing
                      ? (_) => _dragStarts[button.id.hashCode] = button.position
                      : null,
                  onPanUpdate: (details) {
                    if (!_editing) return;
                    final start =
                        _dragStarts[button.id.hashCode] ?? button.position;
                    final next = Offset(
                      (start.dx + details.delta.dx / size.width).clamp(
                        0.04,
                        0.96,
                      ),
                      (start.dy + details.delta.dy / size.height).clamp(
                        0.04,
                        0.96,
                      ),
                    );
                    _dragStarts[button.id.hashCode] = next;
                    widget.onLayoutChanged(
                      widget.layout.withButtonPosition(button.id, next),
                    );
                  },
                  onPanEnd: _editing
                      ? (_) => _dragStarts.remove(button.id.hashCode)
                      : null,
                  onTapDown: _editing
                      ? null
                      : (_) => widget.onKey(button.keyCode, true),
                  onTapUp: _editing
                      ? null
                      : (_) => widget.onKey(button.keyCode, false),
                  onTapCancel: _editing
                      ? null
                      : () => widget.onKey(button.keyCode, false),
                  child: _ActionButton(
                    label: button.label,
                    size: widget.layout.buttonSize,
                    editing: _editing,
                  ),
                ),
              ),
          ],
        );
      },
    );
  }
}

final class _GamepadToolbar extends StatelessWidget {
  const _GamepadToolbar({
    required this.editing,
    required this.onEdit,
    required this.onShortcuts,
    required this.onClose,
  });

  final bool editing;
  final VoidCallback onEdit;
  final VoidCallback onShortcuts;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.transparent,
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          _ToolbarButton(
            icon: editing ? Icons.check : Icons.edit_outlined,
            label: anyttyText(
              context,
              en: editing ? 'Done' : 'Edit layout',
              zh: editing ? '完成' : '编辑布局',
            ),
            onTap: onEdit,
          ),
          const SizedBox(width: 6),
          _ToolbarButton(
            icon: Icons.keyboard_outlined,
            label: anyttyText(context, en: 'Shortcuts', zh: '快捷键'),
            onTap: onShortcuts,
          ),
          const SizedBox(width: 6),
          _ToolbarButton(
            icon: Icons.close,
            label: anyttyText(context, en: 'Close', zh: '关闭'),
            onTap: onClose,
          ),
        ],
      ),
    );
  }
}

final class _ToolbarButton extends StatelessWidget {
  const _ToolbarButton({
    required this.icon,
    required this.label,
    required this.onTap,
  });

  final IconData icon;
  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(8),
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
        decoration: BoxDecoration(
          color: Colors.black.withValues(alpha: 0.62),
          borderRadius: BorderRadius.circular(8),
          border: Border.all(color: Colors.white.withValues(alpha: 0.16)),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, color: Colors.white70, size: 14),
            const SizedBox(width: 4),
            Text(
              label,
              style: const TextStyle(color: Colors.white, fontSize: 10.5),
            ),
          ],
        ),
      ),
    );
  }
}

final class _Joystick extends StatelessWidget {
  const _Joystick({
    required this.size,
    required this.vector,
    required this.editing,
  });

  final double size;
  final Offset vector;
  final bool editing;

  @override
  Widget build(BuildContext context) {
    final knobTravel = size * 0.26;
    final knob = size * 0.42;
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        shape: BoxShape.circle,
        color: Colors.black.withValues(alpha: editing ? 0.28 : 0.20),
        border: Border.all(
          color: Colors.white.withValues(alpha: editing ? 0.55 : 0.28),
          width: editing ? 1.5 : 1,
        ),
      ),
      child: Stack(
        alignment: Alignment.center,
        children: [
          Icon(
            Icons.add,
            color: Colors.white.withValues(alpha: 0.18),
            size: size * 0.42,
          ),
          Transform.translate(
            offset: vector * knobTravel,
            child: Container(
              width: knob,
              height: knob,
              decoration: BoxDecoration(
                shape: BoxShape.circle,
                color: const Color(0xFF22D3C5).withValues(alpha: 0.36),
                border: Border.all(
                  color: const Color(0xFF8EF9EE).withValues(alpha: 0.75),
                  width: 1.5,
                ),
                boxShadow: const [
                  BoxShadow(color: Colors.black45, blurRadius: 8),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

final class _ActionButton extends StatelessWidget {
  const _ActionButton({
    required this.label,
    required this.size,
    required this.editing,
  });

  final String label;
  final double size;
  final bool editing;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: size,
      height: size,
      alignment: Alignment.center,
      decoration: BoxDecoration(
        shape: BoxShape.circle,
        color: Colors.black.withValues(alpha: editing ? 0.36 : 0.42),
        border: Border.all(
          color: const Color(0xFF9AF7ED)
              .withValues(alpha: editing ? 0.9 : 0.58),
          width: editing ? 1.8 : 1.2,
        ),
        boxShadow: const [BoxShadow(color: Colors.black54, blurRadius: 8)],
      ),
      child: Text(
        label,
        style: TextStyle(
          color: const Color(0xFF9AF7ED),
          fontSize: size * 0.30,
          fontWeight: FontWeight.w800,
        ),
      ),
    );
  }
}
