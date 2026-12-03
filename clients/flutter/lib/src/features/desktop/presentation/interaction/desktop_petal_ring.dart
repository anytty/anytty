import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:lucide_icons_flutter/lucide_icons.dart';

import '../../../../app/anytty_localizations.dart';
import '../../domain/desktop_session.dart';
import 'desktop_interaction_layout.dart';
import 'desktop_interaction_style.dart';

/// Stable ids for the five primary petals.
abstract final class DesktopPetalIds {
  static const stream = 'stream';
  static const input = 'input';
  static const keyboard = 'keyboard';
  static const dragLock = 'draglock';
  static const disconnect = 'disconnect';
}

/// One entry in the root action menu.
///
/// Future shortcut/script actions can be appended by supplying a
/// [DesktopPetalActionRegistry] to `DesktopSessionScreen`; the primary five are
/// always built in and keep their stable ids.
final class DesktopPetalAction {
  const DesktopPetalAction({
    required this.id,
    required this.label,
    required this.icon,
    this.active = false,
    this.enabled = true,
    this.destructive = false,
    this.opensPanel = false,
  });

  final String id;
  final String label;
  final IconData icon;
  final bool active;
  final bool enabled;

  /// Destructive actions use the theme's danger color.
  final bool destructive;

  /// Navigation-like actions show a chevron so the menu reads like the rest of
  /// the app instead of a set of floating toggles.
  final bool opensPanel;
}

/// Context available to a custom petal registry.
final class DesktopPetalActionContext {
  const DesktopPetalActionContext({
    required this.session,
    required this.dragLock,
    required this.fullscreen,
  });

  final DesktopSessionState session;
  final bool dragLock;
  final bool fullscreen;
}

/// Extension point for future shortcut/script petals.
typedef DesktopPetalActionRegistry = List<DesktopPetalAction> Function(
  DesktopPetalActionContext context,
);

/// Builds the five approved primary actions.
List<DesktopPetalAction> defaultDesktopPetalActions(
  BuildContext context, {
  required bool dragLock,
  required bool canControl,
}) => [
  DesktopPetalAction(
    id: DesktopPetalIds.stream,
    label: anyttyText(context, en: 'Stream', zh: '串流'),
    icon: LucideIcons.slidersHorizontal,
    opensPanel: true,
  ),
  DesktopPetalAction(
    id: DesktopPetalIds.input,
    label: anyttyText(context, en: 'Input', zh: '输入'),
    icon: LucideIcons.mouse,
    opensPanel: true,
  ),
  DesktopPetalAction(
    id: DesktopPetalIds.keyboard,
    label: anyttyText(context, en: 'Keyboard', zh: '键盘'),
    icon: LucideIcons.keyboard,
    enabled: canControl,
  ),
  DesktopPetalAction(
    id: DesktopPetalIds.dragLock,
    label: anyttyText(context, en: 'Drag lock', zh: '拖拽锁'),
    icon: LucideIcons.lock,
    active: dragLock,
    enabled: canControl,
  ),
  DesktopPetalAction(
    id: DesktopPetalIds.disconnect,
    label: anyttyText(context, en: 'Disconnect', zh: '断开'),
    icon: LucideIcons.power,
    destructive: true,
  ),
];

/// Root quick-action menu anchored to the draggable puck.
///
/// The menu is deliberately a compact card instead of a ring of floating
/// bubbles: it uses the same surface, border, icon tile and row rhythm as the
/// rest of AnyTTY, while keeping the single anchor + five actions model.
final class DesktopPetalRing extends StatelessWidget {
  const DesktopPetalRing({
    super.key,
    required this.layout,
    required this.anchor,
    required this.actions,
    required this.onSelected,
    required this.onDismiss,
  });

  final DesktopInteractionLayout layout;
  final Offset anchor;
  final List<DesktopPetalAction> actions;
  final ValueChanged<DesktopPetalAction> onSelected;
  final VoidCallback onDismiss;

  static const _menuWidth = 208.0;
  static const _rowHeight = 46.0;
  static const _verticalPadding = 6.0;
  static const _anchorGap = 12.0;

  @override
  Widget build(BuildContext context) {
    final colors = DesktopInteractionColors.of(context);
    final safe = layout.safeRect;
    final width = math.min(_menuWidth, safe.width);
    final separatorCount = math.max(0, actions.length - 1);
    final contentHeight =
        actions.length * _rowHeight + separatorCount + _verticalPadding * 2;
    final height = math.min(contentHeight, safe.height);
    final anchorRadius = kDesktopAnchorDiameter / 2;
    final maxTop = math.max(safe.top, safe.bottom - height);
    final maxLeft = math.max(safe.left, safe.right - width);

    final right = anchor.dx + anchorRadius + _anchorGap;
    final left = anchor.dx - anchorRadius - _anchorGap - width;
    final canPlaceRight = right <= maxLeft;
    final canPlaceLeft = left >= safe.left;

    late final double panelLeft;
    late final double panelTop;
    late final Alignment scaleAlignment;
    if (canPlaceRight) {
      panelLeft = right;
      panelTop = (anchor.dy - height / 2).clamp(safe.top, maxTop);
      scaleAlignment = Alignment.centerLeft;
    } else if (canPlaceLeft) {
      panelLeft = left;
      panelTop = (anchor.dy - height / 2).clamp(safe.top, maxTop);
      scaleAlignment = Alignment.centerRight;
    } else {
      panelLeft = (anchor.dx - width / 2).clamp(safe.left, maxLeft);
      final above = anchor.dy - anchorRadius - _anchorGap - height;
      final below = anchor.dy + anchorRadius + _anchorGap;
      if (above >= safe.top) {
        panelTop = above;
        scaleAlignment = Alignment.bottomCenter;
      } else if (below <= maxTop) {
        panelTop = below;
        scaleAlignment = Alignment.topCenter;
      } else {
        panelTop = (anchor.dy - height / 2).clamp(safe.top, maxTop);
        scaleAlignment = Alignment.center;
      }
    }

    return Stack(
      fit: StackFit.expand,
      children: [
        TweenAnimationBuilder<double>(
          tween: Tween(begin: 0, end: 1),
          duration: const Duration(milliseconds: 180),
          curve: Curves.easeOutCubic,
          builder: (context, value, child) => GestureDetector(
            behavior: HitTestBehavior.opaque,
            onTap: onDismiss,
            child: ColoredBox(
              color: colors.scrim.withValues(alpha: colors.scrim.a * value),
            ),
          ),
        ),
        Positioned(
          left: panelLeft,
          top: panelTop,
          width: width,
          height: height,
          child: TweenAnimationBuilder<double>(
            tween: Tween(begin: 0, end: 1),
            duration: const Duration(milliseconds: 180),
            curve: Curves.easeOutCubic,
            builder: (context, value, child) => Opacity(
              opacity: value,
              child: Transform.scale(
                scale: 0.94 + 0.06 * value,
                alignment: scaleAlignment,
                child: child,
              ),
            ),
            child: DecoratedBox(
              key: const ValueKey('desktop-petal-menu'),
              decoration: BoxDecoration(
                borderRadius: BorderRadius.circular(10),
                boxShadow: [
                  BoxShadow(
                    color: Colors.black.withValues(alpha: 0.38),
                    blurRadius: 24,
                    offset: const Offset(0, 10),
                  ),
                ],
              ),
              child: Material(
                color: colors.panel,
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(10),
                  side: BorderSide(color: colors.line),
                ),
                clipBehavior: Clip.antiAlias,
                child: SingleChildScrollView(
                  padding: const EdgeInsets.symmetric(
                    vertical: _verticalPadding,
                  ),
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      for (var index = 0; index < actions.length; index++) ...[
                        if (index > 0)
                          Divider(height: 1, thickness: 1, color: colors.line),
                        _ActionRow(
                          key: ValueKey('desktop-petal-${actions[index].id}'),
                          action: actions[index],
                          colors: colors,
                          onTap: () => onSelected(actions[index]),
                        ),
                      ],
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      ],
    );
  }
}

final class _ActionRow extends StatelessWidget {
  const _ActionRow({
    super.key,
    required this.action,
    required this.colors,
    required this.onTap,
  });

  final DesktopPetalAction action;
  final DesktopInteractionColors colors;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final foreground = action.active
        ? colors.warning
        : action.destructive
        ? colors.danger
        : colors.text;
    final iconBackground = action.active
        ? colors.warningSoft
        : action.destructive
        ? colors.dangerSoft
        : colors.panelRaised;
    final iconColor = action.active
        ? colors.warning
        : action.destructive
        ? colors.danger
        : colors.muted;
    return Semantics(
      button: true,
      enabled: action.enabled,
      label: action.label,
      child: Material(
        color: action.active ? colors.warningSoft : Colors.transparent,
        child: InkWell(
          onTap: action.enabled ? onTap : null,
          child: SizedBox(
            height: 46,
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12),
              child: Opacity(
                opacity: action.enabled ? 1 : 0.38,
                child: Row(
                  children: [
                    Container(
                      width: 30,
                      height: 30,
                      decoration: BoxDecoration(
                        color: iconBackground,
                        borderRadius: BorderRadius.circular(7),
                      ),
                      alignment: Alignment.center,
                      child: Icon(action.icon, size: 17, color: iconColor),
                    ),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Text(
                        action.label,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: foreground,
                          fontSize: 14,
                          fontWeight: FontWeight.w500,
                          letterSpacing: 0,
                        ),
                      ),
                    ),
                    if (action.active)
                      Icon(LucideIcons.check, size: 17, color: colors.warning)
                    else if (action.opensPanel)
                      Icon(
                        LucideIcons.chevronRight,
                        size: 17,
                        color: colors.faint,
                      ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
