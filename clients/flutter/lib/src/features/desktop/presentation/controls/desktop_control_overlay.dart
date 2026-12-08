import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/scheduler.dart';
import 'package:flutter/services.dart';

import '../../../../app/anytty_localizations.dart';
import '../../data/desktop_hud_controller.dart';
import '../../domain/desktop_session.dart';
import 'desktop_control_config.dart';

enum DesktopControlMenuAction {
  keyboard,
  shortcutKeyboard,
  streamSettings,
  inputSettings,
  displaySettings,
  profiles,
  editLayout,
  disconnect,
}

/// Transparent control layer above the desktop video.
///
/// All geometry is normalized to this full-screen layer, not to the fitted
/// video rectangle. The side letterbox rails are therefore usable parts of the
/// phone surface, matching the physical device edges.
final class DesktopControlOverlay extends StatefulWidget {
  const DesktopControlOverlay({
    super.key,
    required this.config,
    required this.editing,
    required this.onConfigChanged,
    required this.onAction,
    required this.onStickVector,
    required this.onLook,
    required this.onMouseButton,
    required this.onMenuAction,
    required this.onReleaseControls,
    this.profileName = '默认',
    this.hud,
    this.canControl = true,
    this.suspended = false,
    this.zoomScale = 1.0,
    this.zoomHoldActive = false,
    this.onZoomHoldChanged,
    this.onZoomReset,
  });

  final DesktopControlConfig config;
  final bool editing;
  final ValueChanged<DesktopControlConfig> onConfigChanged;
  final void Function(DesktopControlAction action, bool down) onAction;
  final void Function(DesktopControlStick stick, Offset vector) onStickVector;
  final void Function(DesktopControlStick stick, Offset vector) onLook;
  final void Function(DesktopPointerButton button, bool down) onMouseButton;
  final ValueChanged<DesktopControlMenuAction> onMenuAction;
  final VoidCallback onReleaseControls;
  final String profileName;
  final DesktopHudController? hud;
  final bool canControl;
  final bool suspended;
  final double zoomScale;
  final bool zoomHoldActive;
  final ValueChanged<bool>? onZoomHoldChanged;
  final VoidCallback? onZoomReset;

  @override
  State<DesktopControlOverlay> createState() => _DesktopControlOverlayState();
}

final class _DesktopControlOverlayState extends State<DesktopControlOverlay> {
  bool _menuOpen = false;
  bool _addMenuOpen = false;
  Offset? _anchorDragPosition;
  bool _anchorMoved = false;
  String? _selectedControlId;
  Offset? _binderPosition;
  double? _binderHeight;
  final List<String> _zOrder = <String>[];

  DesktopControlConfig get _config => widget.config;

  bool get _nativeVisuals => widget.hud?.isSupported ?? false;

  DesktopControlButton? get _selectedButton {
    final id = _selectedControlId;
    if (id == null) return null;
    for (final button in _config.buttons) {
      if (button.id == id) return button;
    }
    return null;
  }

  DesktopControlStick? get _selectedStick {
    final id = _selectedControlId;
    if (id == null) return null;
    for (final stick in _config.sticks) {
      if (stick.id == id) return stick;
    }
    return null;
  }

  @override
  void initState() {
    super.initState();
    _bindHudMenu();
  }

  @override
  void dispose() {
    if (_menuOpen) widget.hud?.hideMenu();
    widget.hud?.setMenuCallbacks();
    super.dispose();
  }

  void _bindHudMenu() {
    widget.hud?.setMenuCallbacks(
      onAction: _onNativeMenuAction,
      onDismissed: _onNativeMenuDismissed,
    );
  }

  void _onNativeMenuDismissed() {
    if (mounted && _menuOpen) {
      setState(() => _menuOpen = false);
    }
  }

  void _onNativeMenuAction(String id) {
    if (!mounted) return;
    if (_menuOpen) setState(() => _menuOpen = false);
    switch (id) {
      case 'toggleGamepad':
        widget.onConfigChanged(
          _config.copyWith(showGamepad: !_config.showGamepad),
        );
        break;
      case 'toggleMouseRails':
        widget.onConfigChanged(
          _config.copyWith(showMouseButtons: !_config.showMouseButtons),
        );
        break;
      case 'toggleQuickActions':
        widget.onConfigChanged(
          _config.copyWith(showQuickActions: !_config.showQuickActions),
        );
        break;
      default:
        for (final action in DesktopControlMenuAction.values) {
          if (action.name == id) {
            if (action == DesktopControlMenuAction.editLayout) {
              HapticFeedback.selectionClick();
            }
            widget.onMenuAction(action);
            return;
          }
        }
    }
  }

  @override
  void didUpdateWidget(covariant DesktopControlOverlay oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.hud != widget.hud) {
      _bindHudMenu();
    }
    if (!widget.editing && oldWidget.editing) {
      _selectedControlId = null;
      _binderPosition = null;
      _addMenuOpen = false;
    }
    if (!widget.config.showGamepad) {
      _selectedControlId = null;
      _binderPosition = null;
    }
    final validIds = <String>{
      for (final button in _config.buttons) button.id,
      for (final stick in _config.sticks) stick.id,
    };
    _zOrder.removeWhere((id) => !validIds.contains(id));
    final id = _selectedControlId;
    if (id != null &&
        !_config.buttons.any((button) => button.id == id) &&
        !_config.sticks.any((stick) => stick.id == id)) {
      _selectedControlId = null;
      _binderPosition = null;
    }
  }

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

  void _openMenu(Size size) {
    if (_menuOpen) return;
    widget.onReleaseControls();
    HapticFeedback.selectionClick();
    setState(() {
      _menuOpen = true;
      _addMenuOpen = false;
      _selectedControlId = null;
      _binderPosition = null;
    });
    if (_nativeVisuals) {
      widget.hud?.showMenu(
        title: anyttyText(context, en: 'Session', zh: '会话'),
        items: _nativeMenuItems(),
        width: size.width,
        height: size.height,
      );
    }
  }

  void _closeMenu({bool hideNative = true}) {
    if (!_menuOpen) return;
    if (hideNative && _nativeVisuals) {
      widget.hud?.hideMenu();
    }
    setState(() => _menuOpen = false);
  }

  List<Map<String, Object?>> _nativeMenuItems() {
    return <Map<String, Object?>>[
      <String, Object?>{
        'id': 'toggleGamepad',
        'icon': 'gamepad',
        'label': anyttyText(
          context,
          en: _config.showGamepad ? 'Hide gamepad' : 'Show gamepad',
          zh: _config.showGamepad ? '隐藏游戏控件' : '显示游戏控件',
        ),
        'trailing': _config.showGamepad ? 'ON' : 'OFF',
      },
      <String, Object?>{
        'id': 'toggleMouseRails',
        'icon': 'mouse',
        'label': anyttyText(
          context,
          en: _config.showMouseButtons
              ? 'Hide mouse rails'
              : 'Show mouse rails',
          zh: _config.showMouseButtons ? '隐藏鼠标侧键' : '显示鼠标侧键',
        ),
        'trailing': _config.showMouseButtons ? 'ON' : 'OFF',
      },
      <String, Object?>{
        'id': 'toggleQuickActions',
        'icon': 'keyboard',
        'label': anyttyText(
          context,
          en: _config.showQuickActions
              ? 'Hide quick action pills'
              : 'Show quick action pills',
          zh: _config.showQuickActions ? '隐藏悬浮工具键' : '显示悬浮工具键',
        ),
        'trailing': _config.showQuickActions ? 'ON' : 'OFF',
      },
      <String, Object?>{
        'id': 'keyboard',
        'icon': 'keyboard',
        'label': anyttyText(context, en: 'System keyboard', zh: '系统键盘'),
      },
      <String, Object?>{
        'id': 'shortcutKeyboard',
        'icon': 'keyboard',
        'label': anyttyText(context, en: 'Shortcut keyboard', zh: '快捷键键盘'),
      },
      <String, Object?>{
        'id': 'streamSettings',
        'icon': 'settings',
        'label': anyttyText(context, en: 'Stream settings', zh: '串流设置'),
      },
      <String, Object?>{
        'id': 'inputSettings',
        'icon': 'mouse',
        'label': anyttyText(context, en: 'Input settings', zh: '输入设置'),
      },
      <String, Object?>{
        'id': 'displaySettings',
        'icon': 'display',
        'label': anyttyText(context, en: 'Display settings', zh: '显示设置'),
      },
      <String, Object?>{
        'id': 'profiles',
        'icon': 'profiles',
        'label': anyttyText(context, en: 'Profiles', zh: '配方'),
        'trailing': widget.profileName,
        'dividerBefore': true,
      },
      <String, Object?>{
        'id': 'editLayout',
        'icon': 'edit',
        'label': anyttyText(context, en: 'Edit layout', zh: '编辑布局'),
      },
      <String, Object?>{
        'id': 'disconnect',
        'icon': 'power',
        'label': anyttyText(context, en: 'Disconnect', zh: '断开'),
        'danger': true,
      },
    ];
  }

  void _selectMenu(DesktopControlMenuAction action) {
    _closeMenu();
    if (action == DesktopControlMenuAction.editLayout) {
      HapticFeedback.selectionClick();
    }
    widget.onMenuAction(action);
  }

  void _selectButton(Size size, DesktopControlButton button) {
    final center = _clampControlCenter(
      button.position,
      button.width,
      button.height,
      size,
    );
    final position = _binderTopLeft(
      size,
      Offset(center.dx * size.width, center.dy * size.height),
    );
    setState(() {
      _bringToFront(button.id);
      _selectedControlId = button.id;
      _binderPosition = position;
      _addMenuOpen = false;
    });
  }

  void _selectStick(Size size, DesktopControlStick stick) {
    final center = _clampControlCenter(
      stick.position,
      stick.width,
      stick.height,
      size,
    );
    final position = _binderTopLeft(
      size,
      Offset(center.dx * size.width, center.dy * size.height),
    );
    setState(() {
      _bringToFront(stick.id);
      _selectedControlId = stick.id;
      _binderPosition = position;
      _addMenuOpen = false;
    });
  }

  Offset _binderTopLeft(Size size, Offset controlCenter) {
    const width = 286.0;
    const estimatedHeight = 360.0;
    var left = controlCenter.dx - width / 2;
    var top = controlCenter.dy + 42;
    if (top + estimatedHeight > size.height - 8) {
      top = controlCenter.dy - estimatedHeight - 42;
    }
    left = left.clamp(8.0, math.max(8.0, size.width - width - 8)).toDouble();
    top = top.clamp(8.0, math.max(8.0, size.height - 160)).toDouble();
    return Offset(left, top);
  }

  void _closeBinder() {
    if (_selectedControlId == null) return;
    setState(() {
      _selectedControlId = null;
      _binderPosition = null;
    });
  }

  void _syncNativeHud(Size size, {required bool visible}) {
    final hud = widget.hud;
    if (hud == null || !hud.isSupported) return;
    final ids = _orderedControlIds();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      hud.updateDisplay(
        width: size.width,
        height: size.height,
        config: _config,
        editing: widget.editing,
        selected: _nativeVisuals ? null : _selectedControlId,
        order: ids,
        visible: visible,
        topInset: 0,
      );
    });
  }

  Offset _clampControlCenter(
    Offset center,
    double width,
    double height,
    Size size, {
    double topInset = 0,
  }) {
    final halfX = width / 2 / size.width;
    final halfY = height / 2 / size.height;
    final minY = math.min(
      0.5,
      math.max(halfY, (topInset + height / 2) / size.height),
    );
    return Offset(
      center.dx.clamp(math.min(0.5, halfX), math.max(0.5, 1 - halfX)),
      center.dy.clamp(minY, math.max(0.5, 1 - halfY)),
    );
  }

  void _bringToFront(String id) {
    _zOrder.remove(id);
    _zOrder.add(id);
  }

  List<String> _orderedControlIds() {
    final ids = <String>[
      for (final stick in _config.sticks) stick.id,
      for (final button in _config.buttons) button.id,
    ];
    final order = <String>[];
    for (final id in _zOrder) {
      if (ids.contains(id) && !order.contains(id)) order.add(id);
    }
    for (final id in ids) {
      if (!order.contains(id)) order.add(id);
    }
    return order;
  }

  void _moveBinder(Size size, Offset delta) {
    final current = _binderPosition;
    if (current == null) return;
    const width = 286.0;
    final height = _binderHeight ?? 360.0;
    setState(() {
      _binderPosition = Offset(
        (current.dx + delta.dx)
            .clamp(8.0, math.max(8.0, size.width - width - 8))
            .toDouble(),
        (current.dy + delta.dy)
            .clamp(8.0, math.max(8.0, size.height - height - 8))
            .toDouble(),
      );
    });
  }

  void _addControl(Size size, DesktopControlKind kind) {
    final index = _config.buttons.length + _config.sticks.length + 1;
    final position = Offset(
      (0.5 + ((index % 3) - 1) * 0.12).clamp(0.12, 0.88),
      (0.52 + ((index % 2) - 0.5) * 0.14).clamp(0.14, 0.86),
    );
    final id = '${kind.name}_${DateTime.now().microsecondsSinceEpoch}';
    if (kind.isButton) {
      final button = DesktopControlButton(
        id: id,
        label: kind == DesktopControlKind.circleButton ? 'A' : 'Key',
        action: const DesktopControlAction.key(0x2c),
        position: position,
        width: kind == DesktopControlKind.circleButton ? 58 : 110,
        height: kind == DesktopControlKind.circleButton ? 58 : 48,
        kind: kind,
      );
      widget.onConfigChanged(
        _config.copyWith(showGamepad: true).addButton(button),
      );
      _selectButton(size, button);
    } else {
      final stick = DesktopControlStick(
        id: id,
        label: switch (kind) {
          DesktopControlKind.dpad => 'D-pad',
          DesktopControlKind.lookStick => 'Look',
          _ => 'Stick',
        },
        kind: kind,
        position: position,
        bindings: kind.isLookStick
            ? DesktopControlConfig.defaults.sticks.first.bindings
            : DesktopJoystickBindings.defaults,
      );
      widget.onConfigChanged(
        _config.copyWith(showGamepad: true).addStick(stick),
      );
      _selectStick(size, stick);
    }
    setState(() => _addMenuOpen = false);
  }

  @override
  Widget build(BuildContext context) {
    return PopScope(
      canPop: !_menuOpen,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop && _menuOpen) _closeMenu();
      },
      child: LayoutBuilder(
        builder: (context, constraints) {
          final size = constraints.biggest;
          final anchor = Offset(
            _config.anchor.dx * size.width,
            _config.anchor.dy * size.height,
          );
          final showHud = widget.canControl && !widget.suspended && !_menuOpen;
          final showControls = _config.showGamepad && showHud;
          _syncNativeHud(
            size,
            visible: showHud && !_addMenuOpen && _selectedControlId == null,
          );
          return Stack(
            fit: StackFit.expand,
            children: [
              if (widget.editing && !_nativeVisuals)
                Positioned.fill(
                  child: GestureDetector(
                    key: const ValueKey('desktop-control-edit-barrier'),
                    behavior: HitTestBehavior.opaque,
                    onTap: _closeBinder,
                    onPanStart: (_) => _closeBinder(),
                  ),
                ),
              if (_config.showMouseButtons &&
                  widget.canControl &&
                  !widget.suspended &&
                  !_menuOpen)
                _mouseButtons(size),
              if (_config.showQuickActions && !widget.suspended && !_menuOpen)
                _quickActionButtons(size),
              if (widget.editing && !_nativeVisuals) _editBar(context, size),
              if (showControls) _controls(size),
              if (!_nativeVisuals) _anchor(size),
              if (_addMenuOpen && !_nativeVisuals) _addMenu(context, size),
              if (!_nativeVisuals &&
                  _selectedControlId != null &&
                  _binderPosition != null)
                _binder(context, size),
              if (_nativeVisuals && !_menuOpen && !widget.editing)
                Positioned(
                  right: 4,
                  top: size.height / 2 - 28,
                  child: GestureDetector(
                    key: const ValueKey('desktop-native-menu-button'),
                    behavior: HitTestBehavior.opaque,
                    onTap: () => _openMenu(size),
                    child: const SizedBox(width: 52, height: 56),
                  ),
                ),
              if (_menuOpen && !_nativeVisuals) _menu(context, size, anchor),
            ],
          );
        },
      ),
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
        onTap: _menuOpen ? _closeMenu : () => _openMenu(size),
        onPanStart: (_) {
          if (widget.editing) return;
          _anchorDragPosition = _config.anchor;
          _anchorMoved = false;
        },
        onPanUpdate: (details) {
          if (widget.editing) return;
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
        child: Opacity(
          opacity: _nativeVisuals ? 0 : 1,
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
      ),
    );
  }

  /// Flutter fallback for platforms without a native control HUD. Android
  /// opens the native session menu in [DesktopHudMenuView] instead.
  Widget _menu(BuildContext context, Size size, Offset anchor) {
    const width = 236.0;
    final estimatedHeight = 10 * 46.0 + 16;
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
                    Padding(
                      padding: const EdgeInsets.fromLTRB(14, 4, 8, 2),
                      child: Row(
                        children: [
                          Text(
                            anyttyText(context, en: 'Session', zh: '会话'),
                            style: const TextStyle(
                              color: Color(0xFF8B98A5),
                              fontSize: 11,
                              fontWeight: FontWeight.w700,
                              letterSpacing: 0.8,
                            ),
                          ),
                          const Spacer(),
                          GestureDetector(
                            key: const ValueKey('desktop-anchor-menu-close'),
                            behavior: HitTestBehavior.opaque,
                            onTap: _closeMenu,
                            child: const Padding(
                              padding: EdgeInsets.all(6),
                              child: Icon(
                                Icons.close,
                                size: 17,
                                color: Color(0xFF8B98A5),
                              ),
                            ),
                          ),
                        ],
                      ),
                    ),
                    _menuRow(
                      key: const ValueKey('desktop-anchor-menu-gamepad'),
                      icon: Icons.sports_esports_outlined,
                      label: anyttyText(
                        context,
                        en: _config.showGamepad
                            ? 'Hide gamepad'
                            : 'Show gamepad',
                        zh: _config.showGamepad ? '隐藏游戏控件' : '显示游戏控件',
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
                      key: const ValueKey('desktop-anchor-menu-mouse-rails'),
                      icon: Icons.mouse_outlined,
                      label: anyttyText(
                        context,
                        en: _config.showMouseButtons
                            ? 'Hide mouse rails'
                            : 'Show mouse rails',
                        zh: _config.showMouseButtons ? '隐藏鼠标侧键' : '显示鼠标侧键',
                      ),
                      trailing: _config.showMouseButtons ? 'ON' : 'OFF',
                      onTap: () {
                        widget.onConfigChanged(
                          _config.copyWith(
                            showMouseButtons: !_config.showMouseButtons,
                          ),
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
                    const Divider(height: 1),
                    if (widget.editing)
                      _menuRow(
                        key: const ValueKey('desktop-anchor-menu-add'),
                        icon: Icons.add_circle_outline,
                        label: anyttyText(
                          context,
                          en: 'Add control',
                          zh: '添加控件',
                        ),
                        onTap: () {
                          _closeMenu();
                          setState(() => _addMenuOpen = true);
                        },
                      ),
                    _menuRow(
                      key: const ValueKey('desktop-anchor-menu-profiles'),
                      icon: Icons.bookmarks_outlined,
                      label: anyttyText(context, en: 'Profiles', zh: '配方'),
                      trailing: widget.profileName,
                      onTap: () =>
                          _selectMenu(DesktopControlMenuAction.profiles),
                    ),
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

  Widget _controls(Size size) {
    final widgets = <String, Widget>{};
    for (final stick in _config.sticks) {
      final center = _clampControlCenter(
        stick.position,
        stick.width,
        stick.height,
        size,
      );
      widgets[stick.id] = Positioned(
        left: center.dx * size.width - stick.width / 2,
        top: center.dy * size.height - stick.height / 2,
        child: _ControlFrame(
          key: ValueKey('desktop-control-stick-${stick.id}'),
          canvasSize: size,
          center: center,
          width: stick.width,
          height: stick.height,
          editing: widget.editing,
          nativeVisuals: _nativeVisuals,
          selected: _selectedControlId == stick.id,
          onTap: () => _selectStick(size, stick),
          onDragEnd: () => setState(() => _bringToFront(stick.id)),
          onMove: (next) {
            final clamped = _clampControlCenter(
              next,
              stick.width,
              stick.height,
              size,
            );
            widget.onConfigChanged(
              _config.withStick(stick.copyWith(position: clamped)),
            );
          },
          onResize: (next, width, height) {
            final clamped = _clampControlCenter(
              next,
              width,
              height,
              size,
            );
            widget.onConfigChanged(
              _config.withStick(
                stick.copyWith(position: clamped, width: width, height: height),
              ),
            );
          },
          child: Opacity(
            opacity: _nativeVisuals ? 0 : _config.controlOpacity,
            child: IgnorePointer(
              ignoring: widget.editing,
              child: _StickControl(
                stick: stick,
                editing: widget.editing,
                showBorders: _config.showControlBorders,
                onVisualVector: (vector) {
                  widget.hud?.setStickVector(stick.id, vector);
                },
                onVector: (vector) {
                  widget.onStickVector(stick, vector);
                },
                onLook: (vector) {
                  widget.onLook(stick, vector);
                },
              ),
            ),
          ),
        ),
      );
    }
    for (final button in _config.buttons) {
      final center = _clampControlCenter(
        button.position,
        button.width,
        button.height,
        size,
      );
      widgets[button.id] = Positioned(
        left: center.dx * size.width - button.width / 2,
        top: center.dy * size.height - button.height / 2,
        child: _ControlFrame(
          key: ValueKey('desktop-control-button-${button.id}'),
          canvasSize: size,
          center: center,
          width: button.width,
          height: button.height,
          editing: widget.editing,
          nativeVisuals: _nativeVisuals,
          selected: _selectedControlId == button.id,
          onTap: () => _selectButton(size, button),
          onDragEnd: () => setState(() => _bringToFront(button.id)),
          onMove: (next) {
            final clamped = _clampControlCenter(
              next,
              button.width,
              button.height,
              size,
            );
            widget.onConfigChanged(
              _config.withButton(button.copyWith(position: clamped)),
            );
          },
          onResize: (next, width, height) {
            final clamped = _clampControlCenter(
              next,
              width,
              height,
              size,
            );
            widget.onConfigChanged(
              _config.withButton(
                button.copyWith(
                  position: clamped,
                  width: width,
                  height: height,
                ),
              ),
            );
          },
          child: Opacity(
            opacity: _nativeVisuals ? 0 : _config.controlOpacity,
            child: IgnorePointer(
              ignoring: widget.editing,
              child: _ControlButton(
                label: button.label,
                width: button.width,
                height: button.height,
                shape: button.shape,
                editing: widget.editing,
                showBorders: _config.showControlBorders,
                onPressed: (down) {
                  widget.hud?.setButtonPressed(button.id, down);
                  if (widget.editing || !widget.canControl) return;
                  widget.onAction(button.action, down);
                },
              ),
            ),
          ),
        ),
      );
    }
    return Stack(
      children: [for (final id in _orderedControlIds()) ?widgets[id]],
    );
  }

  Widget _mouseButtons(Size size) {
    final leftWidth = _config.leftMouseWidth * size.width;
    final leftHeight = _config.leftMouseHeight * size.height;
    final rightWidth = _config.rightMouseWidth * size.width;
    final rightHeight = _config.rightMouseHeight * size.height;
    final leftCenter = _clampControlCenter(
      _config.leftMouse,
      leftWidth,
      leftHeight,
      size,
    );
    final rightCenter = _clampControlCenter(
      _config.rightMouse,
      rightWidth,
      rightHeight,
      size,
    );
    return Stack(
      children: [
        _MouseControl(
          key: const ValueKey('desktop-mouse-left'),
          center: Offset(
            leftCenter.dx * size.width,
            leftCenter.dy * size.height,
          ),
          width: leftWidth,
          height: leftHeight,
          shape: _config.leftMouseShape,
          right: false,
          editing: widget.editing,
          nativeVisuals: _nativeVisuals,
          controlOpacity: _config.controlOpacity,
          showBorders: _config.showControlBorders,
          onButton: (down) {
            widget.hud?.setMouseRail(left: true, down: down);
            if (!widget.editing && widget.canControl) {
              widget.onMouseButton(DesktopPointerButton.left, down);
            }
          },
          onMove: widget.editing
              ? (center) => widget.onConfigChanged(
                  _config.copyWith(
                    leftMouse: _clampControlCenter(
                      Offset(center.dx / size.width, center.dy / size.height),
                      leftWidth,
                      leftHeight,
                      size,
                    ),
                  ),
                )
              : null,
        ),
        _MouseControl(
          key: const ValueKey('desktop-mouse-right'),
          center: Offset(
            rightCenter.dx * size.width,
            rightCenter.dy * size.height,
          ),
          width: rightWidth,
          height: rightHeight,
          shape: _config.rightMouseShape,
          right: true,
          editing: widget.editing,
          nativeVisuals: _nativeVisuals,
          controlOpacity: _config.controlOpacity,
          showBorders: _config.showControlBorders,
          onButton: (down) {
            widget.hud?.setMouseRail(left: false, down: down);
            if (!widget.editing && widget.canControl) {
              widget.onMouseButton(DesktopPointerButton.right, down);
            }
          },
          onMove: widget.editing
              ? (center) => widget.onConfigChanged(
                  _config.copyWith(
                    rightMouse: _clampControlCenter(
                      Offset(center.dx / size.width, center.dy / size.height),
                      rightWidth,
                      rightHeight,
                      size,
                    ),
                  ),
                )
              : null,
        ),
      ],
    );
  }

  Widget _quickActionButtons(Size size) {
    const diameter = 46.0;
    final zoomCenter = _clampControlCenter(
      _config.zoomHold,
      diameter,
      diameter,
      size,
    );
    final sysKbCenter = _clampControlCenter(
      _config.systemKeyboard,
      diameter,
      diameter,
      size,
    );
    final shortcutKbCenter = _clampControlCenter(
      _config.shortcutKeyboard,
      diameter,
      diameter,
      size,
    );
    final zoomLabel = widget.zoomScale > 1.02
        ? '${widget.zoomScale.toStringAsFixed(1)}×'
        : '缩放';
    return Stack(
      children: [
        _QuickActionControl(
          key: const ValueKey('desktop-quick-zoom'),
          center: Offset(
            zoomCenter.dx * size.width,
            zoomCenter.dy * size.height,
          ),
          diameter: diameter,
          icon: Icons.zoom_in_rounded,
          label: zoomLabel,
          holdMode: true,
          active: widget.zoomHoldActive,
          highlighted: widget.zoomScale > 1.02,
          editing: widget.editing,
          nativeVisuals: _nativeVisuals,
          controlOpacity: _config.controlOpacity,
          showBorders: _config.showControlBorders,
          onHoldChanged: (down) {
            if (widget.editing) return;
            widget.onZoomHoldChanged?.call(down);
          },
          onDoubleTap: () {
            if (widget.editing) return;
            widget.onZoomReset?.call();
          },
          onMove: (center) => widget.onConfigChanged(
            _config.copyWith(
              zoomHold: _clampControlCenter(
                Offset(center.dx / size.width, center.dy / size.height),
                diameter,
                diameter,
                size,
              ),
            ),
          ),
        ),
        if (widget.canControl) ...[
          _QuickActionControl(
            key: const ValueKey('desktop-quick-system-keyboard'),
            center: Offset(
              sysKbCenter.dx * size.width,
              sysKbCenter.dy * size.height,
            ),
            diameter: diameter,
            icon: Icons.keyboard_alt_outlined,
            label: '输入',
            holdMode: false,
            active: false,
            highlighted: false,
            editing: widget.editing,
            nativeVisuals: _nativeVisuals,
            controlOpacity: _config.controlOpacity,
            showBorders: _config.showControlBorders,
            onTap: () {
              if (widget.editing) return;
              widget.onMenuAction(DesktopControlMenuAction.keyboard);
            },
            onMove: (center) => widget.onConfigChanged(
              _config.copyWith(
                systemKeyboard: _clampControlCenter(
                  Offset(center.dx / size.width, center.dy / size.height),
                  diameter,
                  diameter,
                  size,
                ),
              ),
            ),
          ),
          _QuickActionControl(
            key: const ValueKey('desktop-quick-shortcut-keyboard'),
            center: Offset(
              shortcutKbCenter.dx * size.width,
              shortcutKbCenter.dy * size.height,
            ),
            diameter: diameter,
            icon: Icons.keyboard_command_key_rounded,
            label: '快捷',
            holdMode: false,
            active: false,
            highlighted: false,
            editing: widget.editing,
            nativeVisuals: _nativeVisuals,
            controlOpacity: _config.controlOpacity,
            showBorders: _config.showControlBorders,
            onTap: () {
              if (widget.editing) return;
              widget.onMenuAction(DesktopControlMenuAction.shortcutKeyboard);
            },
            onMove: (center) => widget.onConfigChanged(
              _config.copyWith(
                shortcutKeyboard: _clampControlCenter(
                  Offset(center.dx / size.width, center.dy / size.height),
                  diameter,
                  diameter,
                  size,
                ),
              ),
            ),
          ),
        ],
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
              color: Colors.black.withValues(alpha: 0.78),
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
                  anyttyText(
                    context,
                    en: 'Drag, resize, tap to edit',
                    zh: '拖动、缩放，点击编辑',
                  ),
                  style: const TextStyle(color: Colors.white70, fontSize: 11),
                ),
                const SizedBox(width: 4),
                IconButton(
                  key: const ValueKey('desktop-controls-add'),
                  tooltip: anyttyText(context, en: 'Add control', zh: '添加控件'),
                  onPressed: () => setState(() {
                    _addMenuOpen = !_addMenuOpen;
                    _selectedControlId = null;
                    _binderPosition = null;
                  }),
                  icon: const Icon(Icons.add_circle_outline, size: 20),
                  color: const Color(0xFF9AF7ED),
                  visualDensity: VisualDensity.compact,
                ),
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

  Widget _addMenu(BuildContext context, Size size) {
    final entries = <(DesktopControlKind, IconData, String, String)>[
      (
        DesktopControlKind.circleButton,
        Icons.circle_outlined,
        'Circle button',
        '圆形按键',
      ),
      (
        DesktopControlKind.rectButton,
        Icons.rounded_corner,
        'Rect button',
        '矩形按键',
      ),
      (
        DesktopControlKind.joystick,
        Icons.sports_esports_outlined,
        'Keyboard stick',
        '键盘摇杆',
      ),
      (
        DesktopControlKind.lookStick,
        Icons.mouse_outlined,
        'Mouse look stick',
        '鼠标视角摇杆',
      ),
      (DesktopControlKind.dpad, Icons.control_camera, 'D-pad', '十字键'),
    ];
    return Positioned(
      left: 16,
      top: 68,
      child: SafeArea(
        child: Material(
          color: Colors.transparent,
          child: Container(
            key: const ValueKey('desktop-controls-add-menu'),
            width: 214,
            padding: const EdgeInsets.symmetric(vertical: 6),
            decoration: BoxDecoration(
              color: const Color(0xFF151B22).withValues(alpha: 0.98),
              borderRadius: BorderRadius.circular(12),
              border: Border.all(color: const Color(0xFF394451)),
              boxShadow: const [
                BoxShadow(color: Colors.black54, blurRadius: 20),
              ],
            ),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                for (final entry in entries)
                  InkWell(
                    key: ValueKey('desktop-controls-add-${entry.$1.name}'),
                    onTap: () => _addControl(size, entry.$1),
                    child: Padding(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 13,
                        vertical: 9,
                      ),
                      child: Row(
                        children: [
                          Icon(
                            entry.$2,
                            size: 17,
                            color: const Color(0xFFB8C7D4),
                          ),
                          const SizedBox(width: 9),
                          Expanded(
                            child: Text(
                              anyttyText(context, en: entry.$3, zh: entry.$4),
                              style: const TextStyle(
                                color: Color(0xFFE6EDF3),
                                fontSize: 12,
                                fontWeight: FontWeight.w600,
                              ),
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _binder(BuildContext context, Size size) {
    final button = _selectedButton;
    final stick = _selectedStick;
    final position = _binderPosition;
    if (position == null || (button == null && stick == null)) {
      return const SizedBox.shrink();
    }
    return Positioned(
      left: position.dx,
      top: position.dy,
      width: 286,
      child: _ControlBinder(
        key: ValueKey('desktop-binder-${_selectedControlId ?? 'none'}'),
        button: button,
        stick: stick,
        onDrag: (delta) => _moveBinder(size, delta),
        onClose: _closeBinder,
        onButtonChanged: (value) {
          widget.onConfigChanged(_config.withButton(value));
        },
        onStickChanged: (value) {
          widget.onConfigChanged(_config.withStick(value));
        },
        onDelete: () {
          widget.onConfigChanged(
            button != null
                ? _config.removeButton(button.id)
                : _config.removeStick(stick!.id),
          );
          _closeBinder();
        },
      ),
    );
  }
}

/// A movable and resizable frame around one control. Handles are only visible
/// while the layout editor is open; they never take remote input.
final class _ControlFrame extends StatefulWidget {
  const _ControlFrame({
    super.key,
    required this.canvasSize,
    required this.center,
    required this.width,
    required this.height,
    required this.editing,
    required this.nativeVisuals,
    required this.selected,
    required this.onTap,
    required this.onDragEnd,
    required this.onMove,
    required this.onResize,
    required this.child,
  });

  final Size canvasSize;
  final Offset center;
  final double width;
  final double height;
  final bool editing;
  final bool nativeVisuals;
  final bool selected;
  final VoidCallback onTap;
  final VoidCallback onDragEnd;
  final ValueChanged<Offset> onMove;
  final void Function(Offset center, double width, double height) onResize;
  final Widget child;

  @override
  State<_ControlFrame> createState() => _ControlFrameState();
}

final class _ControlFrameState extends State<_ControlFrame> {
  Offset? _dragStartCenter;
  Offset _dragDelta = Offset.zero;
  double? _resizeStartWidth;
  double? _resizeStartHeight;
  Offset? _resizeStartCenter;
  Offset _resizeTotal = Offset.zero;

  void _move(Offset delta) {
    final canvas = widget.canvasSize;
    final start = _dragStartCenter ?? widget.center;
    _dragStartCenter = start;
    _dragDelta += delta;
    widget.onMove(
      Offset(
        (start.dx + _dragDelta.dx / canvas.width).clamp(0.02, 0.98),
        (start.dy + _dragDelta.dy / canvas.height).clamp(0.02, 0.98),
      ),
    );
  }

  void _resize(String corner, Offset delta) {
    final canvas = widget.canvasSize;
    final startW = _resizeStartWidth ?? widget.width;
    final startH = _resizeStartHeight ?? widget.height;
    final startCenter = _resizeStartCenter ?? widget.center;
    _resizeStartWidth = startW;
    _resizeStartHeight = startH;
    _resizeStartCenter = startCenter;
    final sx = corner.contains('l') ? -1.0 : 1.0;
    final sy = corner.contains('t') ? -1.0 : 1.0;
    final width = (startW + sx * delta.dx).clamp(34.0, 420.0).toDouble();
    final height = (startH + sy * delta.dy).clamp(34.0, 420.0).toDouble();
    final center = Offset(
      (startCenter.dx + (sx * (width - startW)) / 2 / canvas.width).clamp(
        0.02,
        0.98,
      ),
      (startCenter.dy + (sy * (height - startH)) / 2 / canvas.height).clamp(
        0.02,
        0.98,
      ),
    );
    widget.onResize(center, width, height);
  }

  @override
  Widget build(BuildContext context) {
    final frame = Container(
      width: widget.width,
      height: widget.height,
      decoration: widget.editing && !widget.nativeVisuals
          ? BoxDecoration(
              borderRadius: BorderRadius.circular(8),
              border: Border.all(
                color: widget.selected
                    ? const Color(0xFF9AF7ED)
                    : Colors.white.withValues(alpha: 0.32),
                width: widget.selected ? 1.8 : 1,
              ),
            )
          : null,
      child: widget.child,
    );
    return SizedBox(
      width: widget.width,
      height: widget.height,
      child: Stack(
        clipBehavior: Clip.none,
        children: [
          Positioned.fill(child: frame),
          if (widget.editing)
            Positioned.fill(
              child: GestureDetector(
                behavior: HitTestBehavior.opaque,
                onTap: widget.onTap,
                onPanStart: (_) {
                  _dragStartCenter = widget.center;
                  _dragDelta = Offset.zero;
                },
                onPanUpdate: (details) => _move(details.delta),
                onPanEnd: (_) {
                  _dragStartCenter = null;
                  _dragDelta = Offset.zero;
                  widget.onDragEnd();
                },
                onPanCancel: () {
                  _dragStartCenter = null;
                  _dragDelta = Offset.zero;
                },
                child: const ColoredBox(color: Colors.transparent),
              ),
            ),
          if (widget.editing && widget.selected)
            for (final corner in const ['tl', 'tr', 'bl', 'br'])
              Positioned(
                left: corner.contains('l') ? 1 : null,
                right: corner.contains('r') ? 1 : null,
                top: corner.contains('t') ? 1 : null,
                bottom: corner.contains('b') ? 1 : null,
                child: GestureDetector(
                  key: ValueKey('desktop-control-resize-$corner'),
                  behavior: HitTestBehavior.opaque,
                  onPanStart: (_) {
                    _resizeStartWidth = widget.width;
                    _resizeStartHeight = widget.height;
                    _resizeStartCenter = widget.center;
                    _resizeTotal = Offset.zero;
                  },
                  onPanUpdate: (details) {
                    _resizeTotal += details.delta;
                    _resize(corner, _resizeTotal);
                  },
                  onPanEnd: (_) {
                    _resizeStartWidth = null;
                    _resizeStartHeight = null;
                    _resizeStartCenter = null;
                    _resizeTotal = Offset.zero;
                  },
                  onPanCancel: () {
                    _resizeStartWidth = null;
                    _resizeStartHeight = null;
                    _resizeStartCenter = null;
                    _resizeTotal = Offset.zero;
                  },
                  child: Opacity(
                    opacity: widget.nativeVisuals ? 0 : 1,
                    child: Container(
                      width: 16,
                      height: 16,
                      decoration: BoxDecoration(
                        color: const Color(0xFF9AF7ED),
                        shape: BoxShape.circle,
                        border: Border.all(color: Colors.black54),
                      ),
                    ),
                  ),
                ),
              ),
        ],
      ),
    );
  }
}

final class _ControlButton extends StatefulWidget {
  const _ControlButton({
    required this.label,
    required this.width,
    required this.height,
    required this.shape,
    required this.editing,
    required this.showBorders,
    required this.onPressed,
  });

  final String label;
  final double width;
  final double height;
  final DesktopControlShape shape;
  final bool editing;
  final bool showBorders;
  final ValueChanged<bool> onPressed;

  @override
  State<_ControlButton> createState() => _ControlButtonState();
}

final class _ControlButtonState extends State<_ControlButton> {
  bool _pressed = false;

  @override
  void didUpdateWidget(covariant _ControlButton oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.editing && _pressed) _setPressed(false);
  }

  @override
  void dispose() {
    if (_pressed) {
      _pressed = false;
      widget.onPressed(false);
    }
    super.dispose();
  }

  void _setPressed(bool value) {
    if (_pressed == value) return;
    setState(() => _pressed = value);
    widget.onPressed(value);
  }

  @override
  Widget build(BuildContext context) {
    return Listener(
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
          border: _pressed || widget.showBorders
              ? Border.all(
                  color: _pressed
                      ? const Color(0xFF9AF7ED)
                      : Colors.white.withValues(alpha: 0.28),
                  width: _pressed ? 2 : 1,
                )
              : null,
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
            color: Colors.white.withValues(alpha: 0.95),
            fontSize: widget.label.length > 2 ? 10 : 16,
            fontWeight: FontWeight.w700,
          ),
        ),
      ),
    );
  }
}

final class _StickControl extends StatelessWidget {
  const _StickControl({
    required this.stick,
    required this.editing,
    required this.showBorders,
    required this.onVisualVector,
    required this.onVector,
    required this.onLook,
  });

  final DesktopControlStick stick;
  final bool editing;
  final bool showBorders;
  final ValueChanged<Offset> onVisualVector;
  final ValueChanged<Offset> onVector;
  final ValueChanged<Offset> onLook;

  @override
  Widget build(BuildContext context) {
    if (stick.isDpad) {
      return _DpadView(
        stick: stick,
        editing: editing,
        showBorders: showBorders,
        onVisualVector: onVisualVector,
        onVector: onVector,
      );
    }
    if (stick.isLook) {
      return _LookStickView(
        stick: stick,
        editing: editing,
        showBorders: showBorders,
        onVisualVector: onVisualVector,
        onLook: onLook,
      );
    }
    return _JoystickView(
      stick: stick,
      editing: editing,
      showBorders: showBorders,
      onVisualVector: onVisualVector,
      onVector: onVector,
    );
  }
}

final class _JoystickView extends StatefulWidget {
  const _JoystickView({
    required this.stick,
    required this.editing,
    required this.showBorders,
    required this.onVisualVector,
    required this.onVector,
  });

  final DesktopControlStick stick;
  final bool editing;
  final bool showBorders;
  final ValueChanged<Offset> onVisualVector;
  final ValueChanged<Offset> onVector;

  @override
  State<_JoystickView> createState() => _JoystickViewState();
}

final class _JoystickViewState extends State<_JoystickView> {
  Offset _vector = Offset.zero;
  int? _activePointer;

  @override
  void didUpdateWidget(covariant _JoystickView oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.editing && (_activePointer != null || _vector != Offset.zero)) {
      _reset();
    }
  }

  @override
  void dispose() {
    if (_vector != Offset.zero) {
      _vector = Offset.zero;
      widget.onVisualVector(Offset.zero);
      widget.onVector(Offset.zero);
    }
    super.dispose();
  }

  void _set(Offset local, Size size) {
    final radius = math.min(size.width, size.height) / 2;
    final travel = radius * 0.62;
    if (travel <= 0) return;
    final delta = local - Offset(size.width / 2, size.height / 2);
    final length = delta.distance;
    final vector = length <= travel ? delta / travel : delta / length;
    setState(() => _vector = vector);
    widget.onVisualVector(vector);
    widget.onVector(vector);
  }

  void _reset() {
    _activePointer = null;
    if (_vector == Offset.zero) return;
    setState(() => _vector = Offset.zero);
    widget.onVisualVector(Offset.zero);
    widget.onVector(Offset.zero);
  }

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, constraints) {
        final size = constraints.biggest;
        final knob = math.min(size.width, size.height) * 0.40;
        final travel = math.min(size.width, size.height) * 0.31;
        return Listener(
          behavior: HitTestBehavior.opaque,
          onPointerDown: (event) {
            if (widget.editing || _activePointer != null) return;
            _activePointer = event.pointer;
            _set(event.localPosition, size);
          },
          onPointerMove: (event) {
            if (_activePointer != event.pointer) return;
            _set(event.localPosition, size);
          },
          onPointerUp: (event) {
            if (_activePointer != event.pointer) return;
            _reset();
          },
          onPointerCancel: (event) {
            if (_activePointer != event.pointer) return;
            _reset();
          },
          child: Container(
            width: size.width,
            height: size.height,
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              color: Colors.black.withValues(alpha: 0.22),
              border: widget.showBorders
                  ? Border.all(
                      color: Colors.white.withValues(alpha: 0.28),
                      width: 1,
                    )
                  : null,
            ),
            child: Stack(
              alignment: Alignment.center,
              children: [
                Icon(
                  Icons.add,
                  size: math.min(size.width, size.height) * 0.40,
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
      },
    );
  }
}

final class _LookStickView extends StatefulWidget {
  const _LookStickView({
    required this.stick,
    required this.editing,
    required this.showBorders,
    required this.onVisualVector,
    required this.onLook,
  });

  final DesktopControlStick stick;
  final bool editing;
  final bool showBorders;
  final ValueChanged<Offset> onVisualVector;
  final ValueChanged<Offset> onLook;

  @override
  State<_LookStickView> createState() => _LookStickViewState();
}

final class _LookStickViewState extends State<_LookStickView>
    with SingleTickerProviderStateMixin {
  late final Ticker _ticker = createTicker(_tick);
  Offset _vector = Offset.zero;
  int? _activePointer;
  Size _size = Size.zero;
  Duration _lastElapsed = Duration.zero;

  @override
  void didUpdateWidget(covariant _LookStickView oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.editing && (_activePointer != null || _vector != Offset.zero)) {
      _reset();
    }
  }

  void _set(Offset local) {
    final radius = math.min(_size.width, _size.height) / 2;
    final travel = radius * 0.62;
    if (travel <= 0) return;
    final delta = local - Offset(_size.width / 2, _size.height / 2);
    final length = delta.distance;
    final vector = length <= travel ? delta / travel : delta / length;
    setState(() => _vector = vector);
    widget.onVisualVector(vector);
    if (!_ticker.isActive) {
      _lastElapsed = Duration.zero;
      _ticker.start();
    }
  }

  void _tick(Duration elapsed) {
    final elapsedSinceLast = elapsed - _lastElapsed;
    _lastElapsed = elapsed;
    final frameScale = (elapsedSinceLast.inMicroseconds / 16666.666).clamp(
      0.0,
      3.0,
    );
    final magnitude = _vector.distance;
    if (magnitude < widget.stick.deadZone) return;
    final normalized =
        ((magnitude - widget.stick.deadZone) / (1 - widget.stick.deadZone))
            .clamp(0.0, 1.0)
            .toDouble();
    final direction = _vector / magnitude;
    widget.onLook(
      Offset(
        direction.dx *
            normalized *
            frameScale *
            (widget.stick.invertX ? -1 : 1),
        direction.dy *
            normalized *
            frameScale *
            (widget.stick.invertY ? -1 : 1),
      ),
    );
  }

  void _reset() {
    _activePointer = null;
    _ticker.stop();
    _lastElapsed = Duration.zero;
    if (_vector == Offset.zero) return;
    setState(() => _vector = Offset.zero);
    widget.onVisualVector(Offset.zero);
  }

  @override
  void dispose() {
    _ticker.dispose();
    if (_vector != Offset.zero) {
      _vector = Offset.zero;
      widget.onVisualVector(Offset.zero);
    }
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, constraints) {
        _size = constraints.biggest;
        final knob = math.min(_size.width, _size.height) * 0.40;
        final travel = math.min(_size.width, _size.height) * 0.31;
        return Listener(
          behavior: HitTestBehavior.opaque,
          onPointerDown: (event) {
            if (widget.editing || _activePointer != null) return;
            _activePointer = event.pointer;
            _set(event.localPosition);
          },
          onPointerMove: (event) {
            if (_activePointer != event.pointer) return;
            _set(event.localPosition);
          },
          onPointerUp: (event) {
            if (_activePointer != event.pointer) return;
            _reset();
          },
          onPointerCancel: (event) {
            if (_activePointer != event.pointer) return;
            _reset();
          },
          child: Container(
            width: _size.width,
            height: _size.height,
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              color: Colors.black.withValues(alpha: 0.22),
              border: widget.showBorders
                  ? Border.all(
                      color: const Color(0xFFC4A8FF).withValues(alpha: 0.68),
                      width: 1.2,
                    )
                  : null,
            ),
            child: Stack(
              alignment: Alignment.center,
              children: [
                Icon(
                  Icons.mouse_outlined,
                  size: math.min(_size.width, _size.height) * 0.34,
                  color: Colors.white.withValues(alpha: 0.18),
                ),
                Transform.translate(
                  offset: _vector * travel,
                  child: Container(
                    width: knob,
                    height: knob,
                    decoration: BoxDecoration(
                      shape: BoxShape.circle,
                      color: const Color(0xFF9F7AEA).withValues(alpha: 0.35),
                      border: Border.all(
                        color: const Color(0xFFD8C7FF).withValues(alpha: 0.8),
                        width: 1.5,
                      ),
                    ),
                  ),
                ),
              ],
            ),
          ),
        );
      },
    );
  }
}

final class _DpadView extends StatefulWidget {
  const _DpadView({
    required this.stick,
    required this.editing,
    required this.showBorders,
    required this.onVisualVector,
    required this.onVector,
  });

  final DesktopControlStick stick;
  final bool editing;
  final bool showBorders;
  final ValueChanged<Offset> onVisualVector;
  final ValueChanged<Offset> onVector;

  @override
  State<_DpadView> createState() => _DpadViewState();
}

/// A MOBA-style movement pad: one outer ring, one inner knob and four
/// quantized directions. The knob follows the finger for feedback and always
/// snaps back to origin on release, while the emitted vector is one of
/// up/down/left/right so the bindings stay predictable.
final class _DpadViewState extends State<_DpadView> {
  Offset _vector = Offset.zero;
  Offset _direction = Offset.zero;
  int? _activePointer;
  Size _size = Size.zero;

  @override
  void didUpdateWidget(covariant _DpadView oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.editing &&
        (_activePointer != null ||
            _vector != Offset.zero ||
            _direction != Offset.zero)) {
      _reset();
    }
  }

  @override
  void dispose() {
    if (_vector != Offset.zero || _direction != Offset.zero) {
      _vector = Offset.zero;
      _direction = Offset.zero;
      widget.onVisualVector(Offset.zero);
      widget.onVector(Offset.zero);
    }
    super.dispose();
  }

  void _set(Offset local) {
    final radius = math.min(_size.width, _size.height) / 2;
    final travel = radius * 0.62;
    if (travel <= 0) return;
    final delta = local - Offset(_size.width / 2, _size.height / 2);
    final length = delta.distance;
    final vector = length <= travel ? delta / travel : delta / length;
    final threshold = math.max(0.18, widget.stick.deadZone);
    final nextDirection = vector.distance < threshold
        ? Offset.zero
        : (vector.dx.abs() >= vector.dy.abs()
              ? Offset(vector.dx.sign, 0)
              : Offset(0, vector.dy.sign));
    setState(() {
      _vector = vector;
      _direction = nextDirection;
    });
    widget.onVisualVector(vector);
    widget.onVector(nextDirection);
  }

  void _reset() {
    _activePointer = null;
    if (_vector == Offset.zero && _direction == Offset.zero) return;
    setState(() {
      _vector = Offset.zero;
      _direction = Offset.zero;
    });
    widget.onVisualVector(Offset.zero);
    widget.onVector(Offset.zero);
  }

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, constraints) {
        _size = constraints.biggest;
        final shortest = math.min(_size.width, _size.height);
        final knob = shortest * 0.38;
        final travel = shortest * 0.31;
        Widget arrow(Alignment alignment, IconData icon, Offset direction) {
          final selected = _direction == direction;
          return Align(
            alignment: alignment,
            child: Padding(
              padding: const EdgeInsets.all(8),
              child: Icon(
                icon,
                size: shortest * 0.12,
                color: selected
                    ? const Color(0xFFB8FFF8)
                    : Colors.white.withValues(alpha: 0.34),
              ),
            ),
          );
        }

        return Listener(
          behavior: HitTestBehavior.opaque,
          onPointerDown: (event) {
            if (widget.editing || _activePointer != null) return;
            _activePointer = event.pointer;
            _set(event.localPosition);
          },
          onPointerMove: (event) {
            if (_activePointer != event.pointer) return;
            _set(event.localPosition);
          },
          onPointerUp: (event) {
            if (_activePointer != event.pointer) return;
            _reset();
          },
          onPointerCancel: (event) {
            if (_activePointer != event.pointer) return;
            _reset();
          },
          child: Container(
            width: _size.width,
            height: _size.height,
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              color: Colors.black.withValues(alpha: 0.24),
              border: widget.showBorders
                  ? Border.all(
                      color: Colors.white.withValues(alpha: 0.32),
                      width: 1.4,
                    )
                  : null,
            ),
            child: Stack(
              alignment: Alignment.center,
              children: [
                arrow(
                  Alignment.topCenter,
                  Icons.keyboard_arrow_up,
                  const Offset(0, -1),
                ),
                arrow(
                  Alignment.bottomCenter,
                  Icons.keyboard_arrow_down,
                  const Offset(0, 1),
                ),
                arrow(
                  Alignment.centerLeft,
                  Icons.keyboard_arrow_left,
                  const Offset(-1, 0),
                ),
                arrow(
                  Alignment.centerRight,
                  Icons.keyboard_arrow_right,
                  const Offset(1, 0),
                ),
                Transform.translate(
                  offset: _vector * travel,
                  child: Container(
                    width: knob,
                    height: knob,
                    decoration: BoxDecoration(
                      shape: BoxShape.circle,
                      color: _direction == Offset.zero
                          ? Colors.black.withValues(alpha: 0.40)
                          : const Color(0xFF22D3C5).withValues(alpha: 0.34),
                      border: Border.all(
                        color: _direction == Offset.zero
                            ? Colors.white.withValues(alpha: 0.38)
                            : const Color(0xFF9AF7ED).withValues(alpha: 0.86),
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
      },
    );
  }
}

final class _ControlBinder extends StatefulWidget {
  const _ControlBinder({
    super.key,
    required this.button,
    required this.stick,
    required this.onDrag,
    required this.onClose,
    required this.onButtonChanged,
    required this.onStickChanged,
    required this.onDelete,
  });

  final DesktopControlButton? button;
  final DesktopControlStick? stick;
  final ValueChanged<Offset> onDrag;
  final VoidCallback onClose;
  final ValueChanged<DesktopControlButton> onButtonChanged;
  final ValueChanged<DesktopControlStick> onStickChanged;
  final VoidCallback onDelete;

  @override
  State<_ControlBinder> createState() => _ControlBinderState();
}

final class _ControlBinderState extends State<_ControlBinder> {
  final FocusNode _captureFocus = FocusNode(debugLabel: 'control-bind-capture');
  bool _capturing = false;
  String? _captureDirection;
  String? _selectedDirection;

  @override
  void dispose() {
    _captureFocus.dispose();
    super.dispose();
  }

  void _startCapture([String? direction]) {
    setState(() {
      _capturing = true;
      _captureDirection = direction;
      _selectedDirection = direction ?? _selectedDirection;
    });
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) _captureFocus.requestFocus();
    });
  }

  void _stopCapture() {
    if (!_capturing) return;
    setState(() {
      _capturing = false;
      _captureDirection = null;
    });
    _captureFocus.unfocus();
  }

  KeyEventResult _onKey(FocusNode node, KeyEvent event) {
    if (!_capturing || event is! KeyDownEvent) return KeyEventResult.ignored;
    final physical = event.physicalKey.usbHidUsage;
    const modifierCodes = <int>{0xe0, 0xe1, 0xe2, 0xe3, 0xe4, 0xe5, 0xe6, 0xe7};
    if (modifierCodes.contains(physical)) {
      return KeyEventResult.handled;
    }
    final modifiers = <int>[
      if (HardwareKeyboard.instance.isControlPressed) 0xe0,
      if (HardwareKeyboard.instance.isShiftPressed) 0xe1,
      if (HardwareKeyboard.instance.isAltPressed) 0xe2,
      if (HardwareKeyboard.instance.isMetaPressed) 0xe3,
    ];
    final action = DesktopControlAction.key(
      physical & 0xff,
      modifiers: modifiers,
    );
    _applyAction(action, _captureDirection);
    _stopCapture();
    HapticFeedback.selectionClick();
    return KeyEventResult.handled;
  }

  void _chooseMouse(DesktopControlAction action) {
    _applyAction(action, _selectedDirection);
    if (_capturing) _stopCapture();
  }

  Future<void> _manualAction(String? direction) async {
    if (_capturing) _stopCapture();
    final controller = TextEditingController();
    final modifiers = <int>{};
    final action = await showDialog<DesktopControlAction>(
      context: context,
      builder: (dialogContext) => StatefulBuilder(
        builder: (context, setDialogState) => AlertDialog(
          title: Text(
            anyttyText(dialogContext, en: 'Manual key', zh: '手动输入按键'),
          ),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              TextField(
                controller: controller,
                autofocus: true,
                decoration: InputDecoration(
                  hintText: anyttyText(
                    dialogContext,
                    en: 'A character, or 0x…',
                    zh: '一个字符，或 0x…',
                  ),
                ),
              ),
              const SizedBox(height: 10),
              Wrap(
                spacing: 6,
                children: [
                  for (final item in const [
                    (0xe0, 'Ctrl'),
                    (0xe1, 'Shift'),
                    (0xe2, 'Alt'),
                    (0xe3, 'Meta'),
                  ])
                    FilterChip(
                      label: Text(item.$2),
                      selected: modifiers.contains(item.$1),
                      onSelected: (selected) => setDialogState(() {
                        if (selected) {
                          modifiers.add(item.$1);
                        } else {
                          modifiers.remove(item.$1);
                        }
                      }),
                    ),
                ],
              ),
            ],
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.of(dialogContext).pop(),
              child: Text(anyttyText(dialogContext, en: 'Cancel', zh: '取消')),
            ),
            FilledButton(
              onPressed: () {
                final text = controller.text.trim();
                final code = text.toLowerCase().startsWith('0x')
                    ? int.tryParse(text.substring(2), radix: 16)
                    : desktopHidKeyCodeForCharacter(text) ?? int.tryParse(text);
                if (code != null) {
                  Navigator.of(dialogContext).pop(
                    DesktopControlAction.key(
                      code,
                      modifiers: modifiers.toList(),
                    ),
                  );
                }
              },
              child: Text(anyttyText(dialogContext, en: 'Bind', zh: '绑定')),
            ),
          ],
        ),
      ),
    );
    controller.dispose();
    if (action != null) _applyAction(action, direction);
  }

  void _applyAction(DesktopControlAction action, String? direction) {
    final button = widget.button;
    final stick = widget.stick;
    if (button != null && direction == null) {
      widget.onButtonChanged(button.copyWith(action: action));
      return;
    }
    if (stick != null && direction != null) {
      widget.onStickChanged(
        stick.copyWith(
          bindings: switch (direction) {
            'up' => stick.bindings.copyWith(up: action),
            'down' => stick.bindings.copyWith(down: action),
            'left' => stick.bindings.copyWith(left: action),
            _ => stick.bindings.copyWith(right: action),
          },
        ),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final button = widget.button;
    final stick = widget.stick;
    if (button == null && stick == null) return const SizedBox.shrink();
    final title = button?.label ?? stick?.label ?? '';
    final body = SingleChildScrollView(
      padding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (button != null) _buttonBody(button),
          if (stick != null) _stickBody(stick),
          const SizedBox(height: 8),
          Row(
            children: [
              TextButton.icon(
                key: const ValueKey('desktop-binder-delete'),
                onPressed: widget.onDelete,
                icon: const Icon(Icons.delete_outline, size: 16),
                label: Text(
                  anyttyText(context, en: 'Delete', zh: '删除'),
                  style: const TextStyle(fontSize: 11),
                ),
                style: TextButton.styleFrom(
                  foregroundColor: const Color(0xFFFF8A80),
                ),
              ),
              const Spacer(),
              TextButton(
                onPressed: widget.onClose,
                child: Text(anyttyText(context, en: 'Close', zh: '关闭')),
              ),
            ],
          ),
        ],
      ),
    );
    return Material(
      color: Colors.transparent,
      child: Builder(
        builder: (context) {
          return GestureDetector(
            behavior: HitTestBehavior.translucent,
            onPanUpdate: (details) => widget.onDrag(details.delta),
            child: Container(
              constraints: const BoxConstraints(maxHeight: 410),
              decoration: BoxDecoration(
                color: const Color(0xFF151B22).withValues(alpha: 0.985),
                borderRadius: BorderRadius.circular(13),
                border: Border.all(color: const Color(0xFF4B5D70)),
                boxShadow: const [
                  BoxShadow(color: Colors.black54, blurRadius: 22),
                ],
              ),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  GestureDetector(
                    key: const ValueKey('desktop-binder-header'),
                    behavior: HitTestBehavior.opaque,
                    onPanStart: (_) {},
                    onPanUpdate: (details) => widget.onDrag(details.delta),
                    child: Container(
                      padding: const EdgeInsets.fromLTRB(13, 9, 7, 7),
                      child: Row(
                        children: [
                          const Icon(
                            Icons.drag_indicator_rounded,
                            size: 18,
                            color: Color(0xFF71808F),
                          ),
                          const SizedBox(width: 5),
                          Expanded(
                            child: Text(
                              title,
                              style: const TextStyle(
                                color: Color(0xFFE6EDF3),
                                fontSize: 13,
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                          ),
                          IconButton(
                            key: const ValueKey('desktop-binder-close'),
                            onPressed: widget.onClose,
                            icon: const Icon(Icons.close, size: 16),
                            color: const Color(0xFF9BA9B7),
                            visualDensity: VisualDensity.compact,
                          ),
                        ],
                      ),
                    ),
                  ),
                  if (_capturing)
                    Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 12),
                      child: Focus(
                        focusNode: _captureFocus,
                        autofocus: true,
                        onKeyEvent: _onKey,
                        child: Container(
                          key: const ValueKey('desktop-binder-capturing'),
                          padding: const EdgeInsets.symmetric(
                            horizontal: 10,
                            vertical: 10,
                          ),
                          decoration: BoxDecoration(
                            color: const Color(0xFF0F151B),
                            borderRadius: BorderRadius.circular(8),
                            border: Border.all(color: const Color(0xFF5EEAD4)),
                          ),
                          child: Text(
                            anyttyText(
                              context,
                              en: 'Press a keyboard key…',
                              zh: '按下键盘按键…',
                            ),
                            style: const TextStyle(
                              color: Color(0xFF9AF7ED),
                              fontSize: 12,
                            ),
                            textAlign: TextAlign.center,
                          ),
                        ),
                      ),
                    ),
                  Flexible(child: body),
                ],
              ),
            ),
          );
        },
      ),
    );
  }

  Widget _buttonBody(DesktopControlButton button) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        TextFormField(
          key: const ValueKey('desktop-binder-label'),
          initialValue: button.label,
          style: const TextStyle(color: Color(0xFFE6EDF3), fontSize: 12),
          decoration: InputDecoration(
            isDense: true,
            labelText: anyttyText(context, en: 'Label', zh: '名称'),
          ),
          onFieldSubmitted: (value) {
            final label = value.trim();
            if (label.isNotEmpty) {
              widget.onButtonChanged(button.copyWith(label: label));
            }
          },
        ),
        const SizedBox(height: 10),
        _actionLine(
          label: anyttyText(context, en: 'Action', zh: '动作'),
          action: button.action,
          onTap: () => _startCapture(),
        ),
        const SizedBox(height: 7),
        _mouseActions(_chooseMouse),
        Align(
          alignment: Alignment.centerRight,
          child: TextButton(
            key: const ValueKey('desktop-binder-manual'),
            onPressed: () => _manualAction(null),
            child: Text(
              anyttyText(context, en: 'Manual input…', zh: '手动输入…'),
              style: const TextStyle(fontSize: 10),
            ),
          ),
        ),
      ],
    );
  }

  Widget _stickBody(DesktopControlStick stick) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (!stick.isLook) ...[
          for (final direction in const ['up', 'down', 'left', 'right'])
            _directionLine(stick, direction),
          const SizedBox(height: 4),
          Text(
            anyttyText(
              context,
              en: 'Tap a direction, then press a key or pick a mouse button.',
              zh: '点一个方向，然后按键盘键或选鼠标按键。',
            ),
            style: const TextStyle(color: Color(0xFF8C9AAA), fontSize: 10),
          ),
          if (_selectedDirection != null) ...[
            _mouseActions(_chooseMouse),
            Align(
              alignment: Alignment.centerRight,
              child: TextButton(
                key: const ValueKey('desktop-binder-manual'),
                onPressed: () => _manualAction(_selectedDirection),
                child: Text(
                  anyttyText(context, en: 'Manual input…', zh: '手动输入…'),
                  style: const TextStyle(fontSize: 10),
                ),
              ),
            ),
            const SizedBox(height: 4),
          ],
        ],
        if (!stick.isDpad) ...[
          _slider(
            label: anyttyText(context, en: 'Dead zone', zh: '死区'),
            value: stick.deadZone,
            min: 0.05,
            max: 0.55,
            onChanged: (value) =>
                widget.onStickChanged(stick.copyWith(deadZone: value)),
          ),
          if (!stick.isLook)
            _slider(
              label: anyttyText(context, en: 'Hysteresis', zh: '回差'),
              value: stick.hysteresis,
              min: 0,
              max: 0.3,
              onChanged: (value) =>
                  widget.onStickChanged(stick.copyWith(hysteresis: value)),
            ),
          if (stick.isLook) ...[
            _slider(
              label: anyttyText(context, en: 'Sensitivity', zh: '灵敏度'),
              value: stick.sensitivity,
              min: 0.2,
              max: 3,
              onChanged: (value) =>
                  widget.onStickChanged(stick.copyWith(sensitivity: value)),
            ),
            _switchLine(
              label: anyttyText(context, en: 'Invert X', zh: '反转 X'),
              value: stick.invertX,
              onChanged: (value) =>
                  widget.onStickChanged(stick.copyWith(invertX: value)),
            ),
            _switchLine(
              label: anyttyText(context, en: 'Invert Y', zh: '反转 Y'),
              value: stick.invertY,
              onChanged: (value) =>
                  widget.onStickChanged(stick.copyWith(invertY: value)),
            ),
          ],
        ],
      ],
    );
  }

  Widget _directionLine(DesktopControlStick stick, String direction) {
    final action = stick.bindings.forDirection(direction);
    return InkWell(
      key: ValueKey('desktop-binder-direction-$direction'),
      onTap: () {
        _selectedDirection = direction;
        _startCapture(direction);
      },
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 5),
        child: Row(
          children: [
            SizedBox(
              width: 42,
              child: Text(
                anyttyText(
                  context,
                  en: direction,
                  zh: switch (direction) {
                    'up' => '上',
                    'down' => '下',
                    'left' => '左',
                    _ => '右',
                  },
                ),
                style: const TextStyle(color: Color(0xFFB8C7D4), fontSize: 11),
              ),
            ),
            Expanded(
              child: Text(
                action.summary,
                style: const TextStyle(
                  color: Color(0xFF5EEAD4),
                  fontFamily: 'JetBrainsMonoNerd',
                  fontSize: 11,
                ),
              ),
            ),
            const Icon(
              Icons.keyboard_outlined,
              size: 15,
              color: Color(0xFF71808F),
            ),
          ],
        ),
      ),
    );
  }

  Widget _actionLine({
    required String label,
    required DesktopControlAction action,
    required VoidCallback onTap,
  }) {
    return InkWell(
      key: const ValueKey('desktop-binder-action'),
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 9),
        decoration: BoxDecoration(
          color: const Color(0xFF0F151B),
          borderRadius: BorderRadius.circular(8),
          border: Border.all(color: const Color(0xFF344354)),
        ),
        child: Row(
          children: [
            Text(
              label,
              style: const TextStyle(color: Color(0xFF8C9AAA), fontSize: 10),
            ),
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                action.summary,
                style: const TextStyle(
                  color: Color(0xFF9AF7ED),
                  fontFamily: 'JetBrainsMonoNerd',
                  fontSize: 12,
                ),
              ),
            ),
            const Icon(
              Icons.keyboard_outlined,
              size: 16,
              color: Color(0xFF71808F),
            ),
          ],
        ),
      ),
    );
  }

  Widget _mouseActions(ValueChanged<DesktopControlAction> onSelected) {
    return Row(
      children: [
        Text(
          anyttyText(context, en: 'Mouse', zh: '鼠标'),
          style: const TextStyle(color: Color(0xFF8C9AAA), fontSize: 10),
        ),
        const SizedBox(width: 6),
        for (final entry in const [
          (DesktopControlMouseButton.left, 'L'),
          (DesktopControlMouseButton.middle, 'M'),
          (DesktopControlMouseButton.right, 'R'),
        ])
          Padding(
            padding: const EdgeInsets.only(right: 5),
            child: OutlinedButton(
              onPressed: () => onSelected(DesktopControlAction.mouse(entry.$1)),
              style: OutlinedButton.styleFrom(
                minimumSize: const Size(30, 28),
                padding: EdgeInsets.zero,
                visualDensity: VisualDensity.compact,
              ),
              child: Text(entry.$2, style: const TextStyle(fontSize: 10)),
            ),
          ),
      ],
    );
  }

  Widget _slider({
    required String label,
    required double value,
    required double min,
    required double max,
    required ValueChanged<double> onChanged,
  }) {
    return Row(
      children: [
        SizedBox(
          width: 66,
          child: Text(
            label,
            style: const TextStyle(color: Color(0xFF8C9AAA), fontSize: 10),
          ),
        ),
        Expanded(
          child: Slider(
            value: value.clamp(min, max),
            min: min,
            max: max,
            onChanged: onChanged,
          ),
        ),
        SizedBox(
          width: 28,
          child: Text(
            value.toStringAsFixed(2),
            style: const TextStyle(color: Color(0xFF8C9AAA), fontSize: 9),
          ),
        ),
      ],
    );
  }

  Widget _switchLine({
    required String label,
    required bool value,
    required ValueChanged<bool> onChanged,
  }) {
    return Row(
      children: [
        Expanded(
          child: Text(
            label,
            style: const TextStyle(color: Color(0xFFB8C7D4), fontSize: 11),
          ),
        ),
        Switch(
          value: value,
          onChanged: onChanged,
          materialTapTargetSize: MaterialTapTargetSize.shrinkWrap,
        ),
      ],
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
    required this.nativeVisuals,
    this.controlOpacity = 1.0,
    this.showBorders = true,
    required this.onButton,
    required this.onMove,
  });

  final Offset center;
  final double width;
  final double height;
  final DesktopControlShape shape;
  final bool right;
  final bool editing;
  final bool nativeVisuals;
  final double controlOpacity;
  final bool showBorders;
  final ValueChanged<bool> onButton;
  final ValueChanged<Offset>? onMove;

  @override
  State<_MouseControl> createState() => _MouseControlState();
}

final class _MouseControlState extends State<_MouseControl> {
  bool _pressed = false;
  int? _activePointer;
  Offset? _dragStartCenter;
  Offset _dragDelta = Offset.zero;

  @override
  void didUpdateWidget(covariant _MouseControl oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.editing && _pressed) _set(false);
  }

  @override
  void dispose() {
    if (_pressed) {
      _pressed = false;
      widget.onButton(false);
    }
    super.dispose();
  }

  void _set(bool down) {
    if (!down) _activePointer = null;
    if (_pressed == down) return;
    setState(() => _pressed = down);
    widget.onButton(down);
  }

  @override
  Widget build(BuildContext context) {
    final child = Opacity(
      opacity: widget.nativeVisuals ? 0 : widget.controlOpacity,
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
          border: _pressed || widget.editing || widget.showBorders
              ? Border.all(
                  color: widget.editing
                      ? const Color(0xFF9AF7ED)
                      : Colors.white.withValues(alpha: 0.32),
                  width: _pressed || widget.editing ? 2 : 1,
                )
              : null,
          boxShadow: const [
            BoxShadow(
              color: Colors.black38,
              blurRadius: 10,
              offset: Offset(0, 4),
            ),
          ],
        ),
        child: CustomPaint(
          painter: _MouseGlyphPainter(right: widget.right),
        ),
      ),
    );
    return Positioned(
      left: widget.center.dx - widget.width / 2,
      top: widget.center.dy - widget.height / 2,
      child: widget.editing
          ? GestureDetector(
              behavior: HitTestBehavior.opaque,
              onPanStart: (_) {
                _dragStartCenter = widget.center;
                _dragDelta = Offset.zero;
              },
              onPanUpdate: (details) {
                final start = _dragStartCenter ?? widget.center;
                _dragStartCenter = start;
                _dragDelta += details.delta;
                widget.onMove!(start + _dragDelta);
              },
              onPanEnd: (_) {
                _dragStartCenter = null;
                _dragDelta = Offset.zero;
              },
              onPanCancel: () {
                _dragStartCenter = null;
                _dragDelta = Offset.zero;
              },
              child: child,
            )
          : Listener(
              behavior: HitTestBehavior.opaque,
              onPointerDown: (event) {
                if (_activePointer != null) return;
                _activePointer = event.pointer;
                _set(true);
              },
              onPointerUp: (event) {
                if (_activePointer != event.pointer) return;
                _set(false);
              },
              onPointerCancel: (event) {
                if (_activePointer != event.pointer) return;
                _set(false);
              },
              child: child,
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

/// Draggable circular floating utility button (zoom-hold, system keyboard,
/// custom shortcut keyboard).
///
/// - When [holdMode] is true (`zoomHold`), pressing engages hold immediately
///   via a raw [Listener] with zero gesture-arena delay, and double-tapping
///   resets zoom. Dragging is available in edit mode.
/// - When [holdMode] is false (keyboard launchers), short tap triggers [onTap]
///   immediately, while long-press-and-drag (or direct drag in edit mode)
///   repositions the button freely.
final class _QuickActionControl extends StatefulWidget {
  const _QuickActionControl({
    super.key,
    required this.center,
    required this.diameter,
    required this.icon,
    required this.label,
    required this.holdMode,
    required this.active,
    required this.highlighted,
    required this.editing,
    required this.nativeVisuals,
    required this.controlOpacity,
    required this.showBorders,
    required this.onMove,
    this.onTap,
    this.onHoldChanged,
    this.onDoubleTap,
  });

  final Offset center;
  final double diameter;
  final IconData icon;
  final String label;
  final bool holdMode;
  final bool active;
  final bool highlighted;
  final bool editing;
  final bool nativeVisuals;
  final double controlOpacity;
  final bool showBorders;
  final ValueChanged<Offset> onMove;
  final VoidCallback? onTap;
  final ValueChanged<bool>? onHoldChanged;
  final VoidCallback? onDoubleTap;

  @override
  State<_QuickActionControl> createState() => _QuickActionControlState();
}

final class _QuickActionControlState extends State<_QuickActionControl> {
  int? _activePointer;
  DateTime? _downAt;
  DateTime? _lastShortTapAt;
  Offset? _dragStartCenter;
  Offset _dragDelta = Offset.zero;
  Offset? _longPressStartGlobal;
  bool _dragging = false;

  @override
  void didUpdateWidget(covariant _QuickActionControl oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.editing && !oldWidget.editing && _activePointer != null) {
      _releaseHold();
    }
  }

  @override
  void dispose() {
    if (_activePointer != null) {
      _activePointer = null;
      widget.onHoldChanged?.call(false);
    }
    super.dispose();
  }

  void _releaseHold() {
    if (_activePointer == null) return;
    _activePointer = null;
    widget.onHoldChanged?.call(false);
  }

  @override
  Widget build(BuildContext context) {
    final active = widget.active;
    final highlighted = widget.highlighted;
    final visual = Opacity(
      opacity: widget.nativeVisuals ? 0 : widget.controlOpacity.clamp(0.2, 1.0),
      child: Container(
        width: widget.diameter,
        height: widget.diameter,
        decoration: BoxDecoration(
          shape: BoxShape.circle,
          color: active
              ? const Color(0xFF2DD4BF).withValues(alpha: 0.72)
              : highlighted
              ? const Color(0xFF123030).withValues(alpha: 0.76)
              : const Color(0xFF0C1219).withValues(alpha: 0.68),
          border: (active || highlighted || widget.showBorders)
              ? Border.all(
                  color: active
                      ? const Color(0xFF5EEAD4)
                      : highlighted
                      ? const Color(0xFF2DD4BF).withValues(alpha: 0.65)
                      : Colors.white.withValues(alpha: 0.36),
                  width: active ? 2 : 1.2,
                )
              : null,
        ),
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(
              widget.icon,
              size: 16,
              color: active
                  ? const Color(0xFF042F2E)
                  : highlighted
                  ? const Color(0xFF5EEAD4)
                  : Colors.white.withValues(alpha: 0.92),
            ),
            Text(
              widget.label,
              style: TextStyle(
                fontSize: 9,
                fontWeight: FontWeight.w600,
                height: 1.1,
                color: active
                    ? const Color(0xFF042F2E)
                    : highlighted
                    ? const Color(0xFF5EEAD4)
                    : Colors.white.withValues(alpha: 0.92),
              ),
            ),
          ],
        ),
      ),
    );

    Widget interactive;
    if (widget.editing) {
      interactive = GestureDetector(
        behavior: HitTestBehavior.opaque,
        onPanStart: (_) {
          _dragStartCenter = widget.center;
          _dragDelta = Offset.zero;
        },
        onPanUpdate: (details) {
          final start = _dragStartCenter;
          if (start == null) return;
          _dragDelta += details.delta;
          widget.onMove(start + _dragDelta);
        },
        onPanEnd: (_) => _dragStartCenter = null,
        onPanCancel: () => _dragStartCenter = null,
        child: visual,
      );
    } else if (widget.holdMode) {
      interactive = Listener(
        behavior: HitTestBehavior.opaque,
        onPointerDown: (event) {
          if (_activePointer != null) return;
          _activePointer = event.pointer;
          _downAt = DateTime.now();
          widget.onHoldChanged?.call(true);
        },
        onPointerUp: (event) {
          if (_activePointer != event.pointer) return;
          final downAt = _downAt;
          _downAt = null;
          _releaseHold();
          if (downAt != null &&
              DateTime.now().difference(downAt) <
                  const Duration(milliseconds: 240)) {
            final now = DateTime.now();
            final previous = _lastShortTapAt;
            if (previous != null &&
                now.difference(previous) < const Duration(milliseconds: 420)) {
              _lastShortTapAt = null;
              widget.onDoubleTap?.call();
            } else {
              _lastShortTapAt = now;
            }
          }
        },
        onPointerCancel: (event) {
          if (_activePointer != event.pointer) return;
          _downAt = null;
          _releaseHold();
        },
        child: visual,
      );
    } else {
      interactive = GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTap: () {
          if (_dragging) return;
          HapticFeedback.selectionClick();
          widget.onTap?.call();
        },
        onLongPressStart: (details) {
          _dragging = true;
          _dragStartCenter = widget.center;
          _longPressStartGlobal = details.globalPosition;
          HapticFeedback.mediumImpact();
        },
        onLongPressMoveUpdate: (details) {
          final start = _dragStartCenter;
          final origin = _longPressStartGlobal;
          if (start == null || origin == null) return;
          widget.onMove(start + (details.globalPosition - origin));
        },
        onLongPressEnd: (_) {
          _dragging = false;
          _dragStartCenter = null;
          _longPressStartGlobal = null;
          HapticFeedback.selectionClick();
        },
        onLongPressCancel: () {
          _dragging = false;
          _dragStartCenter = null;
          _longPressStartGlobal = null;
        },
        child: visual,
      );
    }

    return Positioned(
      left: widget.center.dx - widget.diameter / 2,
      top: widget.center.dy - widget.diameter / 2,
      child: interactive,
    );
  }
}
