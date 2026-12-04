import 'package:flutter/material.dart';

import '../../../../app/anytty_localizations.dart';
import 'desktop_remote_gestures.dart';

/// A preset key/macro shown in the quick-controls overlay.
final class DesktopQuickShortcut {
  const DesktopQuickShortcut({
    required this.label,
    required this.keyCode,
    this.modifiers = const <int>[],
    this.icon,
  });

  final String label;
  final int keyCode;
  final List<int> modifiers;
  final IconData? icon;

  DesktopRemoteShortcut get remote =>
      DesktopRemoteShortcut(modifiers: modifiers, keyCode: keyCode);
}

/// Keyboard-mapped gamepad/shortcut overlay.
///
/// This first slice deliberately emits HID keyboard usages through the existing
/// input channel. It works with keyboard-controlled games and remote shortcuts;
/// a future ViGEm/HID gamepad backend can add a separate gamepad message
/// without changing the surface/overlay architecture.
final class DesktopQuickControls extends StatelessWidget {
  const DesktopQuickControls({
    super.key,
    required this.onShortcut,
    required this.onClose,
    this.shortcuts = defaultDesktopQuickShortcuts,
    this.gamepad = true,
  });

  final ValueChanged<DesktopRemoteShortcut> onShortcut;
  final VoidCallback onClose;
  final List<DesktopQuickShortcut> shortcuts;
  final bool gamepad;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.transparent,
      child: Container(
        width: 272,
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 12),
        decoration: BoxDecoration(
          color: Colors.black.withValues(alpha: 0.82),
          borderRadius: BorderRadius.circular(16),
          border: Border.all(color: Colors.white.withValues(alpha: 0.14)),
          boxShadow: const [
            BoxShadow(
              color: Colors.black54,
              blurRadius: 18,
              offset: Offset(0, 6),
            ),
          ],
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                const Icon(
                  Icons.sports_esports_outlined,
                  color: Colors.white70,
                  size: 17,
                ),
                const SizedBox(width: 7),
                Expanded(
                  child: Text(
                    anyttyText(
                      context,
                      en: 'Quick controls · keyboard mapping',
                      zh: '快捷控制 · 键盘映射',
                    ),
                    style: const TextStyle(
                      color: Colors.white,
                      fontSize: 11.5,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ),
                InkWell(
                  onTap: onClose,
                  borderRadius: BorderRadius.circular(14),
                  child: const Padding(
                    padding: EdgeInsets.all(3),
                    child: Icon(Icons.close, color: Colors.white60, size: 16),
                  ),
                ),
              ],
            ),
            if (gamepad) ...[
              const SizedBox(height: 8),
              _GamepadPad(onShortcut: onShortcut),
            ],
            const SizedBox(height: 8),
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                for (final shortcut in shortcuts)
                  _ShortcutChip(
                    shortcut: shortcut,
                    onPressed: () => onShortcut(shortcut.remote),
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

final class _GamepadPad extends StatelessWidget {
  const _GamepadPad({required this.onShortcut});

  final ValueChanged<DesktopRemoteShortcut> onShortcut;

  void _send(DesktopQuickShortcut shortcut) => onShortcut(shortcut.remote);

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisAlignment: MainAxisAlignment.spaceBetween,
      children: [
        Column(
          children: [
            _PadButton(
              icon: Icons.keyboard_arrow_up,
              onTap: () => _send(_dpadUp),
            ),
            Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                _PadButton(
                  icon: Icons.keyboard_arrow_left,
                  onTap: () => _send(_dpadLeft),
                ),
                const SizedBox(width: 30),
                _PadButton(
                  icon: Icons.keyboard_arrow_right,
                  onTap: () => _send(_dpadRight),
                ),
              ],
            ),
            _PadButton(
              icon: Icons.keyboard_arrow_down,
              onTap: () => _send(_dpadDown),
            ),
          ],
        ),
        Column(
          children: [
            Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                _ActionButton(label: 'Y', onTap: () => _send(_buttonY)),
                const SizedBox(width: 6),
                _ActionButton(label: 'X', onTap: () => _send(_buttonX)),
              ],
            ),
            const SizedBox(height: 6),
            Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                _ActionButton(label: 'B', onTap: () => _send(_buttonB)),
                const SizedBox(width: 6),
                _ActionButton(label: 'A', onTap: () => _send(_buttonA)),
              ],
            ),
          ],
        ),
      ],
    );
  }
}

final class _PadButton extends StatelessWidget {
  const _PadButton({required this.icon, required this.onTap});

  final IconData icon;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.all(2),
      child: InkResponse(
        onTap: onTap,
        radius: 22,
        child: Container(
          width: 34,
          height: 30,
          decoration: BoxDecoration(
            color: Colors.white.withValues(alpha: 0.10),
            borderRadius: BorderRadius.circular(8),
            border: Border.all(color: Colors.white.withValues(alpha: 0.14)),
          ),
          child: Icon(icon, color: Colors.white, size: 20),
        ),
      ),
    );
  }
}

final class _ActionButton extends StatelessWidget {
  const _ActionButton({required this.label, required this.onTap});

  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkResponse(
      onTap: onTap,
      radius: 22,
      child: Container(
        width: 34,
        height: 34,
        alignment: Alignment.center,
        decoration: BoxDecoration(
          shape: BoxShape.circle,
          color: const Color(0xFF22D3C5).withValues(alpha: 0.20),
          border: Border.all(
            color: const Color(0xFF22D3C5).withValues(alpha: 0.55),
          ),
        ),
        child: Text(
          label,
          style: const TextStyle(
            color: Color(0xFF9AF7ED),
            fontSize: 12,
            fontWeight: FontWeight.w800,
          ),
        ),
      ),
    );
  }
}

final class _ShortcutChip extends StatelessWidget {
  const _ShortcutChip({required this.shortcut, required this.onPressed});

  final DesktopQuickShortcut shortcut;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      onTap: onPressed,
      borderRadius: BorderRadius.circular(8),
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
        decoration: BoxDecoration(
          color: Colors.white.withValues(alpha: 0.08),
          borderRadius: BorderRadius.circular(8),
          border: Border.all(color: Colors.white.withValues(alpha: 0.12)),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            if (shortcut.icon != null) ...[
              Icon(shortcut.icon, color: Colors.white70, size: 13),
              const SizedBox(width: 4),
            ],
            Text(
              shortcut.label,
              style: const TextStyle(color: Colors.white, fontSize: 10.5),
            ),
          ],
        ),
      ),
    );
  }
}

// USB HID keyboard usages. These stay layout-independent; the Windows
// endpoint maps them through the existing SendInput adapter.
const _dpadUp = DesktopQuickShortcut(label: '↑', keyCode: 0x52);
const _dpadDown = DesktopQuickShortcut(label: '↓', keyCode: 0x51);
const _dpadLeft = DesktopQuickShortcut(label: '←', keyCode: 0x50);
const _dpadRight = DesktopQuickShortcut(label: '→', keyCode: 0x4f);
const _buttonA = DesktopQuickShortcut(
  label: 'A',
  keyCode: 0x28, // Enter
);
const _buttonB = DesktopQuickShortcut(
  label: 'B',
  keyCode: 0x29, // Escape
);
const _buttonX = DesktopQuickShortcut(
  label: 'X',
  keyCode: 0x2c, // Space
);
const _buttonY = DesktopQuickShortcut(
  label: 'Y',
  keyCode: 0x2b, // Tab
);

const defaultDesktopQuickShortcuts = <DesktopQuickShortcut>[
  DesktopQuickShortcut(label: 'Esc', keyCode: 0x29, icon: Icons.close),
  DesktopQuickShortcut(label: 'Tab', keyCode: 0x2b, icon: Icons.keyboard_tab),
  DesktopQuickShortcut(
    label: 'Enter',
    keyCode: 0x28,
    icon: Icons.keyboard_return,
  ),
  DesktopQuickShortcut(label: 'Space', keyCode: 0x2c, icon: Icons.space_bar),
  DesktopQuickShortcut(label: 'Win', keyCode: 0xe3, icon: Icons.window),
  DesktopQuickShortcut(
    label: 'Alt+Tab',
    keyCode: 0x2b,
    modifiers: [0xe2],
    icon: Icons.swap_horiz,
  ),
  DesktopQuickShortcut(
    label: 'Win+D',
    keyCode: 0x07,
    modifiers: [0xe3],
    icon: Icons.desktop_windows_outlined,
  ),
  DesktopQuickShortcut(
    label: 'Ctrl+Alt+Del',
    keyCode: 0x4c,
    modifiers: [0xe0, 0xe2],
    icon: Icons.security,
  ),
];
