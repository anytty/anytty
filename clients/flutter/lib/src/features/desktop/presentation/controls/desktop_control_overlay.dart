import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../../../app/anytty_localizations.dart';
import '../../domain/desktop_session.dart';
import 'desktop_control_config.dart';

enum DesktopControlMenuAction {
  keyboard,
  streamSettings,
  inputSettings,
  displaySettings,
  controlSettings,
  editLayout,
  disconnect,
}

/// Transparent control layer above the desktop video.
///
/// Only actual controls participate in hit testing. Empty letterbox space is
/// still part of the phone surface, so all positions are normalized to this
/// layer rather than to the fitted video rectangle.
final class DesktopControlOverlay extends StatefulWidget {
  const DesktopControlOverlay({
    super.key,
    required this.config,
    required this.editing,
    required this.onConfigChanged,
    required this.onAction,
    required this.onJoystick,
    required this.onMouseButton,
    required this.onMenuAction,
    required this.onReleaseControls,
    required this.onBindButton,
    required this.onBindStick,
    this.canControl = true,
    this.suspended = false,
  });

  final DesktopControlConfig config;
  final bool editing;
  final ValueChanged<DesktopControlConfig> onConfigChanged;
  final void Function(DesktopControlAction action, bool down) onAction;
  final ValueChanged<Offset> onJoystick;
  final void Function(DesktopPointerButton button, bool down) onMouseButton;
  final ValueChanged<DesktopControlMenuAction> onMenuAction;
  final VoidCallback onReleaseControls;
  final void Function(DesktopControlButton button) onBindButton;
  final VoidCallback onBindStick;
  final bool canControl;
  final bool suspended;

  @override
  State<DesktopControlOverlay> createState() => _DesktopControlOverlayState();
}

final class _DesktopControlOverlayState extends State<DesktopControlOverlay> {
  bool _menuOpen = false;
  Offset? _anchorDragPosition;
  bool _anchorMoved = false;

  DesktopControlConfig get _config => widget.config;

  void _updateAnchor(Offset position) {
    widget.onConfigChanged(
      _config.copyWith(
        anchor: Offset(
          position.dx.clamp(0.03, 0.97),
          position.dy.clamp(0.03, 0.97),
        ),
      ),
    );
  }

  void _openMenu() {
    if (!_menuOpen) {
      widget.onReleaseControls();
      widget.onJoystick(Offset.zero);
      HapticFeedback.selectionClick();
      setState(() => _menuOpen = true);
    }
  }

  void _closeMenu() {
    if (_menuOpen) setState(() => _menuOpen = false);
  }

  void _selectMenu(DesktopControlMenuAction action) {
    _closeMenu();
    if (action == DesktopControlMenuAction.editLayout) {
      HapticFeedback.selectionClick();
      widget.onMenuAction(action);
      return;
    }
    widget.onMenuAction(action);
  }

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, constraints) {
        final size = constraints.biggest;
        final anchor = Offset(
          _config.anchor.dx * size.width,
          _config.anchor.dy * size.height,
        );
        return Stack(
          fit: StackFit.expand,
          children: [
            if (_config.showGamepad &&
                widget.canControl &&
                !widget.suspended &&
                !_menuOpen)
              _gamepad(size),
            if (_config.showMouseButtons &&
                widget.canControl &&
                !widget.suspended &&
                !_menuOpen)
              _mouseButtons(size),
            _anchor(size),
            if (widget.editing) _editBar(context, size),
            if (_menuOpen) _menu(context, size, anchor),
          ],
        );
      },
    );
  }

  Widget _anchor(Size size) {
    final position = Offset(
      _config.anchor.dx * size.width,
      _config.anchor.dy * size.height,
    );
    return Positioned(
      left: position.dx - 26,
      top: position.dy - 26,
      child: GestureDetector(
        key: const ValueKey('desktop-anchor'),
        behavior: HitTestBehavior.opaque,
        onTap: _menuOpen ? _closeMenu : _openMenu,
        onPanStart: (_) {
          _anchorDragPosition = _config.anchor;
          _anchorMoved = false;
        },
        onPanUpdate: (details) {
          final current = _anchorDragPosition;
          if (current == null) return;
          final next =
              current +
              Offset(
                details.delta.dx / size.width,
                details.delta.dy / size.height,
              );
          _anchorDragPosition = next;
          _anchorMoved = true;
          _updateAnchor(next);
        },
        onPanEnd: (_) {
          _anchorDragPosition = null;
          if (_anchorMoved) {
            _anchorMoved = false;
            HapticFeedback.selectionClick();
          }
        },
        onPanCancel: () => _anchorDragPosition = null,
        child: Semantics(
          button: true,
          label: anyttyText(
            context,
            en: 'Desktop controls. Tap for menu, drag to move.',
            zh: '桌面控制。点击打开菜单，拖动移动位置。',
          ),
          child: Container(
            width: 52,
            height: 52,
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              color: Colors.black.withValues(alpha: 0.56),
              border: Border.all(
                color: const Color(0xFF6EE7DB).withValues(alpha: 0.75),
                width: 1.4,
              ),
              boxShadow: const [
                BoxShadow(color: Colors.black45, blurRadius: 14),
              ],
            ),
            child: const Icon(
              Icons.control_camera_rounded,
              color: Color(0xFF9AF7ED),
              size: 25,
            ),
          ),
        ),
      ),
    );
  }

  Widget _menu(BuildContext context, Size size, Offset anchor) {
    const width = 236.0;
    final estimatedHeight = 8 * 46.0 + 22;
    final maxLeft = math.max(8.0, size.width - width - 8);
    final left = (anchor.dx + width + 18 > size.width)
        ? (anchor.dx - width - 18).clamp(8.0, maxLeft).toDouble()
        : anchor.dx + 18;
    final top = (anchor.dy - 24)
        .clamp(8.0, math.max(8.0, size.height - estimatedHeight - 8))
        .toDouble();
    return Positioned.fill(
      child: Stack(
        children: [
          GestureDetector(
            behavior: HitTestBehavior.opaque,
            onTap: _closeMenu,
            child: const ColoredBox(color: Colors.transparent),
          ),
          Positioned(
            left: left,
            top: top,
            width: width,
            child: Material(
              color: Colors.transparent,
              child: Container(
                key: const ValueKey('desktop-anchor-menu'),
                padding: const EdgeInsets.symmetric(vertical: 6),
                decoration: BoxDecoration(
                  color: const Color(0xFF151B22).withValues(alpha: 0.98),
                  borderRadius: BorderRadius.circular(14),
                  border: Border.all(color: const Color(0xFF394451)),
                  boxShadow: const [
                    BoxShadow(
                      color: Colors.black54,
                      blurRadius: 24,
                      offset: Offset(0, 8),
                    ),
                  ],
                ),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    _menuRow(
                      key: const ValueKey('desktop-anchor-menu-gamepad'),
                      icon: Icons.sports_esports_outlined,
                      label: anyttyText(
                        context,
                        en: _config.showGamepad
                            ? 'Hide gamepad'
                            : 'Show gamepad',
                        zh: _config.showGamepad ? '隐藏游戏手柄' : '显示游戏手柄',
                      ),
                      trailing: _config.showGamepad ? 'ON' : 'OFF',
                      onTap: () {
                        widget.onConfigChanged(
                          _config.copyWith(showGamepad: !_config.showGamepad),
                        );
                        _closeMenu();
                      },
                    ),
                    _menuRow(
                      key: const ValueKey('desktop-anchor-menu-keyboard'),
                      icon: Icons.keyboard_outlined,
                      label: anyttyText(context, en: 'Keyboard', zh: '键盘'),
                      onTap: () =>
                          _selectMenu(DesktopControlMenuAction.keyboard),
                    ),
                    _menuRow(
                      key: const ValueKey('desktop-anchor-menu-stream'),
                      icon: Icons.settings_outlined,
                      label: anyttyText(
                        context,
                        en: 'Stream settings',
                        zh: '串流设置',
                      ),
                      onTap: () =>
                          _selectMenu(DesktopControlMenuAction.streamSettings),
                    ),
                    _menuRow(
                      key: const ValueKey('desktop-anchor-menu-input'),
                      icon: Icons.mouse_outlined,
                      label: anyttyText(
                        context,
                        en: 'Input settings',
                        zh: '输入设置',
                      ),
                      onTap: () =>
                          _selectMenu(DesktopControlMenuAction.inputSettings),
                    ),
                    _menuRow(
                      key: const ValueKey('desktop-anchor-menu-display'),
                      icon: Icons.display_settings_outlined,
                      label: anyttyText(
                        context,
                        en: 'Display settings',
                        zh: '显示设置',
                      ),
                      onTap: () =>
                          _selectMenu(DesktopControlMenuAction.displaySettings),
                    ),
                    _menuRow(
                      key: const ValueKey('desktop-anchor-menu-bindings'),
                      icon: Icons.tune_rounded,
                      label: anyttyText(
                        context,
                        en: 'Control bindings',
                        zh: '按键与布局',
                      ),
                      onTap: () =>
                          _selectMenu(DesktopControlMenuAction.controlSettings),
                    ),
                    const Divider(height: 1),
                    _menuRow(
                      key: const ValueKey('desktop-anchor-menu-edit'),
                      icon: Icons.open_with_rounded,
                      label: anyttyText(context, en: 'Edit layout', zh: '编辑布局'),
                      onTap: () =>
                          _selectMenu(DesktopControlMenuAction.editLayout),
                    ),
                    _menuRow(
                      key: const ValueKey('desktop-anchor-menu-disconnect'),
                      icon: Icons.power_settings_new_rounded,
                      label: anyttyText(context, en: 'Disconnect', zh: '断开'),
                      danger: true,
                      onTap: () =>
                          _selectMenu(DesktopControlMenuAction.disconnect),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _menuRow({
    Key? key,
    required IconData icon,
    required String label,
    required VoidCallback onTap,
    String? trailing,
    bool danger = false,
  }) {
    final color = danger ? const Color(0xFFFF8A80) : const Color(0xFFE6EDF3);
    return InkWell(
      key: key,
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 11),
        child: Row(
          children: [
            Icon(icon, size: 18, color: color.withValues(alpha: 0.82)),
            const SizedBox(width: 11),
            Expanded(
              child: Text(
                label,
                style: TextStyle(
                  color: color,
                  fontSize: 13,
                  fontWeight: FontWeight.w600,
                ),
              ),
            ),
            if (trailing != null)
              Text(
                trailing,
                style: TextStyle(
                  color: trailing == 'ON'
                      ? const Color(0xFF5EEAD4)
                      : const Color(0xFF74808C),
                  fontSize: 10,
                  fontWeight: FontWeight.w800,
                ),
              ),
          ],
        ),
      ),
    );
  }

  Widget _gamepad(Size size) {
    final stickCenter = Offset(
      _config.stick.dx * size.width,
      _config.stick.dy * size.height,
    );
    return Stack(
      children: [
        Positioned(
          left: stickCenter.dx - _config.stickSize / 2,
          top: stickCenter.dy - _config.stickSize / 2,
          child: _Stick(
            key: const ValueKey('desktop-control-stick'),
            size: _config.stickSize,
            type: _config.stickType,
            onVector: widget.onJoystick,
            onBind: widget.onBindStick,
            onMove: widget.editing
                ? (center) => widget.onConfigChanged(
                    _config.copyWith(
                      stick: Offset(
                        (center.dx / size.width).clamp(0.04, 0.96),
                        (center.dy / size.height).clamp(0.04, 0.96),
                      ),
                    ),
                  )
                : null,
          ),
        ),
        for (final button in _config.buttons)
          Positioned(
            left: button.position.dx * size.width - button.width / 2,
            top: button.position.dy * size.height - button.height / 2,
            child: _ControlButton(
              key: ValueKey('desktop-control-button-${button.id}'),
              label: button.label,
              width: button.width,
              height: button.height,
              shape: button.shape,
              editing: widget.editing,
              onBind: () => widget.onBindButton(button),
              onPressed: (down) {
                if (widget.editing || !widget.canControl) return;
                widget.onAction(button.action, down);
              },
              onMove: widget.editing
                  ? (center) => widget.onConfigChanged(
                      _config.withButton(
                        button.copyWith(
                          position: Offset(
                            (center.dx / size.width).clamp(0.04, 0.96),
                            (center.dy / size.height).clamp(0.04, 0.96),
                          ),
                        ),
                      ),
                    )
                  : null,
            ),
          ),
      ],
    );
  }

  Widget _mouseButtons(Size size) {
    return Stack(
      children: [
        _MouseControl(
          key: const ValueKey('desktop-mouse-left'),
          center: Offset(
            _config.leftMouse.dx * size.width,
            _config.leftMouse.dy * size.height,
          ),
          width: _config.leftMouseWidth * size.width,
          height: _config.leftMouseHeight * size.height,
          shape: _config.leftMouseShape,
          right: false,
          editing: widget.editing,
          onButton: (down) {
            if (!widget.editing && widget.canControl) {
              widget.onMouseButton(DesktopPointerButton.left, down);
            }
          },
          onMove: widget.editing
              ? (center) => widget.onConfigChanged(
                  _config.copyWith(
                    leftMouse: Offset(
                      (center.dx / size.width).clamp(0.03, 0.97),
                      (center.dy / size.height).clamp(0.03, 0.97),
                    ),
                  ),
                )
              : null,
        ),
        _MouseControl(
          key: const ValueKey('desktop-mouse-right'),
          center: Offset(
            _config.rightMouse.dx * size.width,
            _config.rightMouse.dy * size.height,
          ),
          width: _config.rightMouseWidth * size.width,
          height: _config.rightMouseHeight * size.height,
          shape: _config.rightMouseShape,
          right: true,
          editing: widget.editing,
          onButton: (down) {
            if (!widget.editing && widget.canControl) {
              widget.onMouseButton(DesktopPointerButton.right, down);
            }
          },
          onMove: widget.editing
              ? (center) => widget.onConfigChanged(
                  _config.copyWith(
                    rightMouse: Offset(
                      (center.dx / size.width).clamp(0.03, 0.97),
                      (center.dy / size.height).clamp(0.03, 0.97),
                    ),
                  ),
                )
              : null,
        ),
      ],
    );
  }

  Widget _editBar(BuildContext context, Size size) {
    return Positioned(
      top: 16,
      left: 16,
      child: SafeArea(
        child: Material(
          color: Colors.transparent,
          child: Container(
            padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
            decoration: BoxDecoration(
              color: Colors.black.withValues(alpha: 0.72),
              borderRadius: BorderRadius.circular(10),
              border: Border.all(color: Colors.white.withValues(alpha: 0.16)),
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                const Icon(
                  Icons.open_with_rounded,
                  color: Colors.white70,
                  size: 16,
                ),
                const SizedBox(width: 6),
                Text(
                  anyttyText(context, en: 'Drag controls', zh: '拖动控件'),
                  style: const TextStyle(color: Colors.white70, fontSize: 11),
                ),
                const SizedBox(width: 8),
                TextButton(
                  key: const ValueKey('desktop-controls-edit-done'),
                  onPressed: () =>
                      widget.onMenuAction(DesktopControlMenuAction.editLayout),
                  child: Text(
                    anyttyText(context, en: 'Done', zh: '完成'),
                    style: const TextStyle(fontSize: 11.5),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

final class _ControlButton extends StatefulWidget {
  const _ControlButton({
    super.key,
    required this.label,
    required this.width,
    required this.height,
    required this.shape,
    required this.editing,
    required this.onBind,
    required this.onPressed,
    required this.onMove,
  });

  final String label;
  final double width;
  final double height;
  final DesktopControlShape shape;
  final bool editing;
  final VoidCallback onBind;
  final ValueChanged<bool> onPressed;
  final ValueChanged<Offset>? onMove;

  @override
  State<_ControlButton> createState() => _ControlButtonState();
}

final class _ControlButtonState extends State<_ControlButton> {
  bool _pressed = false;
  Offset? _dragStart;

  @override
  void didUpdateWidget(covariant _ControlButton oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.editing && _pressed) setState(() => _pressed = false);
  }

  void _setPressed(bool value) {
    if (_pressed == value) return;
    setState(() => _pressed = value);
    widget.onPressed(value);
  }

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTap: widget.editing ? widget.onBind : null,
      onLongPress: widget.editing ? null : widget.onBind,
      onPanStart: widget.editing ? (_) => _dragStart = Offset.zero : null,
      onPanUpdate: widget.editing
          ? (details) {
              final start = _dragStart ?? Offset.zero;
              final next = start + details.delta;
              _dragStart = next;
              final box = context.findRenderObject() as RenderBox?;
              final center = box == null
                  ? next
                  : box.localToGlobal(Offset.zero) +
                        Offset(widget.width / 2, widget.height / 2) +
                        details.delta;
              widget.onMove?.call(center);
            }
          : null,
      child: Listener(
        behavior: HitTestBehavior.opaque,
        onPointerDown: widget.editing ? null : (_) => _setPressed(true),
        onPointerUp: widget.editing ? null : (_) => _setPressed(false),
        onPointerCancel: widget.editing ? null : (_) => _setPressed(false),
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 80),
          width: widget.width,
          height: widget.height,
          alignment: Alignment.center,
          decoration: BoxDecoration(
            shape: widget.shape == DesktopControlShape.circle
                ? BoxShape.circle
                : BoxShape.rectangle,
            borderRadius: switch (widget.shape) {
              DesktopControlShape.circle => null,
              DesktopControlShape.roundedRect => BorderRadius.circular(14),
              DesktopControlShape.rect => BorderRadius.circular(2),
            },
            color: _pressed
                ? const Color(0xFF22D3C5).withValues(alpha: 0.55)
                : Colors.black.withValues(alpha: 0.46),
            border: Border.all(
              color: widget.editing
                  ? const Color(0xFF9AF7ED)
                  : _pressed
                  ? const Color(0xFF9AF7ED)
                  : Colors.white.withValues(alpha: 0.28),
              width: _pressed || widget.editing ? 2 : 1,
            ),
            boxShadow: const [
              BoxShadow(
                color: Colors.black38,
                blurRadius: 10,
                offset: Offset(0, 4),
              ),
            ],
          ),
          child: Text(
            widget.label,
            style: TextStyle(
              color: Colors.white.withValues(
                alpha: widget.editing ? 0.85 : 0.95,
              ),
              fontSize: widget.label.length > 2 ? 10 : 16,
              fontWeight: FontWeight.w700,
            ),
          ),
        ),
      ),
    );
  }
}

final class _Stick extends StatefulWidget {
  const _Stick({
    super.key,
    required this.size,
    required this.type,
    required this.onVector,
    required this.onMove,
    required this.onBind,
  });

  final double size;
  final DesktopStickType type;
  final ValueChanged<Offset> onVector;
  final ValueChanged<Offset>? onMove;
  final VoidCallback onBind;

  @override
  State<_Stick> createState() => _StickState();
}

final class _StickState extends State<_Stick> {
  Offset _vector = Offset.zero;
  Offset? _dragStart;

  @override
  void didUpdateWidget(covariant _Stick oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.onMove != null && _vector != Offset.zero) {
      setState(() => _vector = Offset.zero);
    }
  }

  void _set(Offset local) {
    final radius = widget.size / 2;
    final travel = widget.size * 0.31;
    final delta = local - Offset(radius, radius);
    final length = delta.distance;
    final vector = length <= travel ? delta / travel : delta / length;
    setState(() => _vector = vector);
    widget.onVector(vector);
  }

  @override
  Widget build(BuildContext context) {
    final knob = widget.size * 0.42;
    final travel = widget.size * 0.31;
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onLongPress: widget.onBind,
      onPanStart: (details) {
        if (widget.onMove != null) {
          _dragStart = details.localPosition;
        } else {
          _set(details.localPosition);
        }
      },
      onPanUpdate: (details) {
        if (widget.onMove != null) {
          final start = _dragStart ?? Offset.zero;
          final next = start + details.delta;
          _dragStart = next;
          final box = context.findRenderObject() as RenderBox?;
          if (box != null) {
            widget.onMove!(
              box.localToGlobal(Offset.zero) +
                  Offset(widget.size / 2, widget.size / 2) +
                  details.delta,
            );
          }
        } else {
          _set(details.localPosition);
        }
      },
      onPanEnd: (_) {
        _dragStart = null;
        if (widget.onMove == null && _vector != Offset.zero) {
          setState(() => _vector = Offset.zero);
          widget.onVector(Offset.zero);
        }
      },
      onPanCancel: () {
        _dragStart = null;
        if (widget.onMove == null) {
          setState(() => _vector = Offset.zero);
          widget.onVector(Offset.zero);
        }
      },
      child: Container(
        width: widget.size,
        height: widget.size,
        decoration: BoxDecoration(
          shape: BoxShape.circle,
          color: Colors.black.withValues(alpha: 0.22),
          border: Border.all(
            color: widget.onMove != null
                ? const Color(0xFF9AF7ED)
                : Colors.white.withValues(alpha: 0.28),
            width: widget.onMove != null ? 2 : 1,
          ),
        ),
        child: Stack(
          alignment: Alignment.center,
          children: [
            Icon(
              widget.type == DesktopStickType.dpad
                  ? Icons.control_camera_rounded
                  : Icons.add,
              size: widget.size * 0.42,
              color: Colors.white.withValues(alpha: 0.16),
            ),
            Transform.translate(
              offset: _vector * travel,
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
      ),
    );
  }
}

final class _MouseControl extends StatefulWidget {
  const _MouseControl({
    super.key,
    required this.center,
    required this.width,
    required this.height,
    required this.shape,
    required this.right,
    required this.editing,
    required this.onButton,
    required this.onMove,
  });

  final Offset center;
  final double width;
  final double height;
  final DesktopControlShape shape;
  final bool right;
  final bool editing;
  final ValueChanged<bool> onButton;
  final ValueChanged<Offset>? onMove;

  @override
  State<_MouseControl> createState() => _MouseControlState();
}

final class _MouseControlState extends State<_MouseControl> {
  bool _pressed = false;
  Offset? _dragStart;

  @override
  void didUpdateWidget(covariant _MouseControl oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.editing && _pressed) setState(() => _pressed = false);
  }

  void _set(bool down) {
    if (_pressed == down) return;
    setState(() => _pressed = down);
    widget.onButton(down);
  }

  @override
  Widget build(BuildContext context) {
    return Positioned(
      left: widget.center.dx - widget.width / 2,
      top: widget.center.dy - widget.height / 2,
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        onPanStart: widget.editing ? (_) => _dragStart = Offset.zero : null,
        onPanUpdate: widget.editing
            ? (details) {
                final start = _dragStart ?? Offset.zero;
                final next = start + details.delta;
                _dragStart = next;
                final box = context.findRenderObject() as RenderBox?;
                if (box != null) {
                  widget.onMove!(
                    box.localToGlobal(Offset.zero) +
                        const Offset(27, 27) +
                        details.delta,
                  );
                }
              }
            : null,
        onTapDown: widget.editing ? null : (_) => _set(true),
        onTapUp: widget.editing ? null : (_) => _set(false),
        onTapCancel: widget.editing ? null : () => _set(false),
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 80),
          width: widget.width,
          height: widget.height,
          decoration: BoxDecoration(
            shape: widget.shape == DesktopControlShape.circle
                ? BoxShape.circle
                : BoxShape.rectangle,
            borderRadius: switch (widget.shape) {
              DesktopControlShape.circle => null,
              DesktopControlShape.roundedRect => BorderRadius.circular(16),
              DesktopControlShape.rect => BorderRadius.circular(2),
            },
            color: _pressed
                ? const Color(0xFF22D3C5).withValues(alpha: 0.55)
                : Colors.black.withValues(alpha: 0.44),
            border: Border.all(
              color: widget.editing
                  ? const Color(0xFF9AF7ED)
                  : Colors.white.withValues(alpha: 0.32),
              width: _pressed || widget.editing ? 2 : 1,
            ),
            boxShadow: const [
              BoxShadow(
                color: Colors.black38,
                blurRadius: 10,
                offset: Offset(0, 4),
              ),
            ],
          ),
          child: CustomPaint(painter: _MouseGlyphPainter(right: widget.right)),
        ),
      ),
    );
  }
}

final class _MouseGlyphPainter extends CustomPainter {
  const _MouseGlyphPainter({required this.right});

  final bool right;

  @override
  void paint(Canvas canvas, Size size) {
    final body = RRect.fromRectAndRadius(
      Rect.fromCenter(
        center: size.center(Offset.zero),
        width: size.width * 0.38,
        height: size.height * 0.52,
      ),
      Radius.circular(size.width * 0.18),
    );
    final outline = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = 2
      ..color = Colors.white.withValues(alpha: 0.82);
    canvas.drawRRect(body, outline);
    final active = Paint()..color = const Color(0xFF6EE7DB);
    final buttonRect = RRect.fromRectAndCorners(
      Rect.fromLTWH(
        right ? body.left + body.width / 2 : body.left + 2,
        body.top + 2,
        body.width / 2 - 2,
        body.height * 0.36,
      ),
      topLeft: Radius.circular(right ? 0 : size.width * 0.16),
      topRight: Radius.circular(right ? size.width * 0.16 : 0),
    );
    canvas.drawRRect(buttonRect, active);
  }

  @override
  bool shouldRepaint(covariant _MouseGlyphPainter oldDelegate) =>
      oldDelegate.right != right;
}
