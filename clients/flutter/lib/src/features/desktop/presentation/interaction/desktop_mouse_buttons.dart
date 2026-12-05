import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../../../app/anytty_localizations.dart';
import '../../domain/desktop_session.dart';

/// Two persistent touch targets for the remote left and right mouse buttons.
///
/// The user can tap/hold them without moving the pointer. They intentionally do
/// not look like a floating window: only the two hit targets are visible, and
/// they disappear while a settings sheet or gamepad is open.
final class DesktopMouseButtons extends StatefulWidget {
  const DesktopMouseButtons({
    super.key,
    required this.onButton,
    this.enabled = true,
  });

  final void Function(DesktopPointerButton button, bool down) onButton;
  final bool enabled;

  @override
  State<DesktopMouseButtons> createState() => _DesktopMouseButtonsState();
}

final class _DesktopMouseButtonsState extends State<DesktopMouseButtons> {
  final Set<DesktopPointerButton> _pressed = <DesktopPointerButton>{};

  void _press(DesktopPointerButton button, bool down) {
    if (!widget.enabled) return;
    if (down) {
      if (!_pressed.add(button)) return;
      setState(() {});
      HapticFeedback.selectionClick();
    } else {
      if (!_pressed.remove(button)) return;
      setState(() {});
    }
    widget.onButton(button, down);
  }

  @override
  void didUpdateWidget(covariant DesktopMouseButtons oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (!widget.enabled && _pressed.isNotEmpty) {
      for (final button in _pressed.toList(growable: false)) {
        widget.onButton(button, false);
      }
      _pressed.clear();
    }
  }

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        _MouseButton(
          key: const ValueKey('desktop-mouse-left'),
          label: anyttyText(context, en: 'L', zh: '左'),
          semanticsLabel: anyttyText(
            context,
            en: 'Left mouse button',
            zh: '鼠标左键',
          ),
          pressed: _pressed.contains(DesktopPointerButton.left),
          onDown: () => _press(DesktopPointerButton.left, true),
          onUp: () => _press(DesktopPointerButton.left, false),
        ),
        const SizedBox(width: 12),
        _MouseButton(
          key: const ValueKey('desktop-mouse-right'),
          label: anyttyText(context, en: 'R', zh: '右'),
          semanticsLabel: anyttyText(
            context,
            en: 'Right mouse button',
            zh: '鼠标右键',
          ),
          pressed: _pressed.contains(DesktopPointerButton.right),
          onDown: () => _press(DesktopPointerButton.right, true),
          onUp: () => _press(DesktopPointerButton.right, false),
        ),
      ],
    );
  }
}

final class _MouseButton extends StatelessWidget {
  const _MouseButton({
    super.key,
    required this.label,
    required this.semanticsLabel,
    required this.pressed,
    required this.onDown,
    required this.onUp,
  });

  final String label;
  final String semanticsLabel;
  final bool pressed;
  final VoidCallback onDown;
  final VoidCallback onUp;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      button: true,
      label: semanticsLabel,
      child: Listener(
        behavior: HitTestBehavior.opaque,
        onPointerDown: (_) => onDown(),
        onPointerUp: (_) => onUp(),
        onPointerCancel: (_) => onUp(),
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 80),
          width: 54,
          height: 54,
          alignment: Alignment.center,
          decoration: BoxDecoration(
            shape: BoxShape.circle,
            color: pressed
                ? const Color(0xFF22D3C5).withValues(alpha: 0.58)
                : Colors.black.withValues(alpha: 0.55),
            border: Border.all(
              color: pressed
                  ? const Color(0xFF9AF7ED)
                  : Colors.white.withValues(alpha: 0.35),
              width: pressed ? 2.0 : 1.0,
            ),
            boxShadow: const [
              BoxShadow(
                color: Colors.black45,
                blurRadius: 10,
                offset: Offset(0, 4),
              ),
            ],
          ),
          child: Text(
            label,
            style: TextStyle(
              color: Colors.white,
              fontSize: 15,
              fontWeight: FontWeight.w700,
              shadows: const [Shadow(color: Colors.black54, blurRadius: 4)],
            ),
          ),
        ),
      ),
    );
  }
}
