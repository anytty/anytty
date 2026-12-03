import 'package:flutter/material.dart';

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

/// One entry in the root petal menu.
///
/// Future shortcut/script petals can be appended by supplying a
/// [DesktopPetalActionRegistry] to `DesktopSessionScreen`; the primary five are
/// always built in and keep their stable ids.
final class DesktopPetalAction {
  const DesktopPetalAction({
    required this.id,
    required this.label,
    required this.icon,
    this.active = false,
    this.enabled = true,
  });

  final String id;
  final String label;
  final IconData icon;
  final bool active;
  final bool enabled;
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

/// Builds the five approved primary petals.
List<DesktopPetalAction> defaultDesktopPetalActions(
  BuildContext context, {
  required bool dragLock,
  required bool canControl,
}) => [
  DesktopPetalAction(
    id: DesktopPetalIds.stream,
    label: anyttyText(context, en: 'Stream', zh: '串流'),
    icon: Icons.tune_rounded,
  ),
  DesktopPetalAction(
    id: DesktopPetalIds.input,
    label: anyttyText(context, en: 'Input', zh: '输入'),
    icon: Icons.mouse_rounded,
  ),
  DesktopPetalAction(
    id: DesktopPetalIds.keyboard,
    label: anyttyText(context, en: 'Keyboard', zh: '键盘'),
    icon: Icons.keyboard_rounded,
    enabled: canControl,
  ),
  DesktopPetalAction(
    id: DesktopPetalIds.dragLock,
    label: anyttyText(context, en: 'Drag lock', zh: '拖拽锁'),
    icon: Icons.lock_rounded,
    active: dragLock,
    enabled: canControl,
  ),
  DesktopPetalAction(
    id: DesktopPetalIds.disconnect,
    label: anyttyText(context, en: 'Disconnect', zh: '断开'),
    icon: Icons.power_settings_new_rounded,
  ),
];

/// Root petal menu rendered around the anchor puck.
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

  @override
  Widget build(BuildContext context) {
    final centers = layout.petalCenters(anchor, count: actions.length);
    return Stack(
      fit: StackFit.expand,
      children: [
        GestureDetector(
          behavior: HitTestBehavior.opaque,
          onTap: onDismiss,
          child: const ColoredBox(color: Colors.transparent),
        ),
        for (var index = 0; index < actions.length; index++)
          _PetalPosition(
            key: ValueKey('desktop-petal-${actions[index].id}'),
            center: centers[index],
            action: actions[index],
            onTap: () => onSelected(actions[index]),
          ),
      ],
    );
  }
}

final class _PetalPosition extends StatelessWidget {
  const _PetalPosition({
    super.key,
    required this.center,
    required this.action,
    required this.onTap,
  });

  final Offset center;
  final DesktopPetalAction action;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final radius = kDesktopPetalDiameter / 2;
    return Positioned(
      left: center.dx - radius,
      top: center.dy - radius,
      child: TweenAnimationBuilder<double>(
        tween: Tween(begin: 0, end: 1),
        duration: const Duration(milliseconds: 170),
        curve: Curves.easeOutCubic,
        builder: (context, value, child) => Transform.scale(
          scale: 0.72 + 0.28 * value,
          child: Opacity(opacity: value, child: child),
        ),
        child: Semantics(
          button: true,
          enabled: action.enabled,
          label: action.label,
          child: Material(
            color: action.active
                ? DesktopInteractionColors.warningSoft
                : const Color(0xF20B1317),
            elevation: 8,
            shadowColor: Colors.black54,
            shape: CircleBorder(
              side: BorderSide(
                color: action.active
                    ? DesktopInteractionColors.warning.withValues(alpha: 0.6)
                    : Colors.white.withValues(alpha: 0.14),
              ),
            ),
            child: InkWell(
              customBorder: const CircleBorder(),
              onTap: action.enabled ? onTap : null,
              child: SizedBox(
                width: kDesktopPetalDiameter,
                height: kDesktopPetalDiameter,
                child: Opacity(
                  opacity: action.enabled ? 1 : 0.36,
                  child: Column(
                    mainAxisAlignment: MainAxisAlignment.center,
                    children: [
                      Icon(
                        action.icon,
                        size: 18,
                        color: action.active
                            ? DesktopInteractionColors.warning
                            : DesktopInteractionColors.accent,
                      ),
                      const SizedBox(height: 2),
                      Text(
                        action.label,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: action.active
                              ? DesktopInteractionColors.warning
                              : DesktopInteractionColors.muted,
                          fontSize: 8.5,
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
