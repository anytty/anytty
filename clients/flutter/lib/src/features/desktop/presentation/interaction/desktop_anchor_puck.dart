import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:lucide_icons_flutter/lucide_icons.dart';

import '../../../../app/anytty_localizations.dart';
import 'desktop_interaction_layout.dart';
import 'desktop_interaction_style.dart';

/// Persistent anchor puck for the remote desktop.
///
/// It is the only always-visible control. The widget intentionally uses a raw
/// [Listener] instead of a gesture recognizer so the 260 ms hold and 8 dp drag
/// threshold are exact and never enter a gesture arena with the video surface.
/// Only this 54 dp circle ever handles a local long press.
final class DesktopAnchorPuck extends StatefulWidget {
  const DesktopAnchorPuck({
    super.key,
    required this.anchorEngaged,
    required this.dragLock,
    required this.onTap,
    required this.onDragStart,
    required this.onDragUpdate,
    required this.onDragEnd,
    required this.onHoldStart,
    required this.onHoldEnd,
    this.diameter = kDesktopAnchorDiameter,
  });

  final bool anchorEngaged;
  final bool dragLock;
  final VoidCallback onTap;
  final VoidCallback onDragStart;
  final ValueChanged<Offset> onDragUpdate;
  final VoidCallback onDragEnd;
  final VoidCallback onHoldStart;
  final VoidCallback onHoldEnd;
  final double diameter;

  static const holdDelay = Duration(milliseconds: 260);
  static const dragSlop = 8.0;

  @override
  State<DesktopAnchorPuck> createState() => _DesktopAnchorPuckState();
}

final class _DesktopAnchorPuckState extends State<DesktopAnchorPuck>
    with SingleTickerProviderStateMixin {
  late final AnimationController _holdProgress;
  Timer? _holdTimer;
  Offset? _downPosition;
  Offset? _lastPosition;
  bool _moved = false;
  bool _dragging = false;
  bool _holding = false;

  bool get _active => widget.anchorEngaged || _holding;

  @override
  void initState() {
    super.initState();
    _holdProgress = AnimationController(
      vsync: this,
      duration: DesktopAnchorPuck.holdDelay,
    );
  }

  @override
  void dispose() {
    _holdTimer?.cancel();
    _holdProgress.dispose();
    super.dispose();
  }

  void _handleDown(PointerDownEvent event) {
    _holdTimer?.cancel();
    _downPosition = event.position;
    _lastPosition = event.position;
    _moved = false;
    _dragging = false;
    _holding = false;
    _holdProgress
      ..value = 0
      ..forward();
    _holdTimer = Timer(DesktopAnchorPuck.holdDelay, () {
      if (!mounted || _moved || _dragging) return;
      setState(() => _holding = true);
      widget.onHoldStart();
    });
  }

  void _handleMove(PointerMoveEvent event) {
    final down = _downPosition;
    if (down == null) return;
    if (_holding || widget.anchorEngaged) return;
    final distance = (event.position - down).distance;
    if (!_dragging && distance > DesktopAnchorPuck.dragSlop) {
      _holdTimer?.cancel();
      _holdProgress
        ..stop()
        ..value = 0;
      setState(() {
        _moved = true;
        _dragging = true;
      });
      widget.onDragStart();
    }
    if (_dragging) {
      final last = _lastPosition ?? event.position;
      _lastPosition = event.position;
      widget.onDragUpdate(event.position - last);
    }
  }

  void _handleUp(PointerUpEvent event) {
    final wasHolding = _holding;
    final wasDragging = _dragging;
    final wasMoved = _moved;
    _cancelHold();
    setState(() {
      _downPosition = null;
      _lastPosition = null;
      _moved = false;
      _dragging = false;
      _holding = false;
    });
    if (wasHolding || widget.anchorEngaged) {
      widget.onHoldEnd();
    } else if (wasDragging) {
      widget.onDragEnd();
    } else if (!wasMoved) {
      widget.onTap();
    }
  }

  void _handleCancel(PointerCancelEvent event) {
    final wasHolding = _holding;
    final wasDragging = _dragging;
    _cancelHold();
    setState(() {
      _downPosition = null;
      _lastPosition = null;
      _moved = false;
      _dragging = false;
      _holding = false;
    });
    if (wasHolding || widget.anchorEngaged) {
      widget.onHoldEnd();
    } else if (wasDragging) {
      widget.onDragEnd();
    }
  }

  void _cancelHold() {
    _holdTimer?.cancel();
    _holdTimer = null;
    _holdProgress
      ..stop()
      ..value = 0;
  }

  @override
  Widget build(BuildContext context) {
    final diameter = widget.diameter;
    final colors = DesktopInteractionColors.of(context);
    final ringColor = _active || widget.dragLock
        ? colors.warning
        : colors.accent;
    final label = anyttyText(
      context,
      en: 'Anchor. Tap for the petal menu, hold to freeze the cursor and use the local view, drag to move.',
      zh: '锚点。点击打开花瓣菜单，长按冻结光标并进入本地视图，拖动可移动位置。',
    );
    return Semantics(
      button: true,
      label: label,
      child: Listener(
        behavior: HitTestBehavior.opaque,
        onPointerDown: _handleDown,
        onPointerMove: _handleMove,
        onPointerUp: _handleUp,
        onPointerCancel: _handleCancel,
        child: SizedBox(
          width: diameter,
          height: diameter,
          child: AnimatedScale(
            scale: _dragging ? 1.06 : 1,
            duration: const Duration(milliseconds: 110),
            child: Stack(
              alignment: Alignment.center,
              clipBehavior: Clip.none,
              children: [
                Positioned.fill(
                  child: AnimatedBuilder(
                    animation: _holdProgress,
                    builder: (context, _) => CustomPaint(
                      painter: _HoldRingPainter(
                        progress: _holdProgress.value,
                        color: ringColor,
                        engaged: _active,
                      ),
                    ),
                  ),
                ),
                AnimatedOpacity(
                  opacity: _active || widget.dragLock ? 1 : 0.76,
                  duration: const Duration(milliseconds: 160),
                  child: AnimatedContainer(
                    key: widget.anchorEngaged
                        ? const ValueKey('desktop-anchor-locked')
                        : null,
                    duration: const Duration(milliseconds: 140),
                    width: diameter - 6,
                    height: diameter - 6,
                    decoration: BoxDecoration(
                      shape: BoxShape.circle,
                      color: _active
                          ? colors.warningSoft
                          : colors.panel.withValues(alpha: 0.94),
                      border: Border.all(
                        color: _active || widget.dragLock
                            ? ringColor.withValues(alpha: 0.82)
                            : colors.lineStrong,
                        width: _active ? 1.6 : 1.1,
                      ),
                      boxShadow: [
                        BoxShadow(
                          color: Colors.black.withValues(alpha: 0.38),
                          blurRadius: 14,
                          offset: const Offset(0, 6),
                        ),
                      ],
                    ),
                    child: Icon(LucideIcons.anchor, size: 20, color: ringColor),
                  ),
                ),
                if (widget.dragLock)
                  Positioned(
                    right: 3,
                    bottom: 4,
                    child: Container(
                      key: const ValueKey('desktop-anchor-draglock'),
                      width: 10,
                      height: 10,
                      decoration: BoxDecoration(
                        shape: BoxShape.circle,
                        color: colors.warning,
                        border: Border.all(color: colors.panel, width: 1.5),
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
}

final class _HoldRingPainter extends CustomPainter {
  const _HoldRingPainter({
    required this.progress,
    required this.color,
    required this.engaged,
  });

  final double progress;
  final Color color;
  final bool engaged;

  @override
  void paint(Canvas canvas, Size size) {
    final rect = Offset.zero & size;
    final center = rect.center;
    final radius = size.shortestSide / 2 - 3;
    final track = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = 2
      ..color = Colors.white.withValues(alpha: 0.08);
    canvas.drawCircle(center, radius, track);
    if (progress <= 0 && !engaged) return;
    final arc = Paint()
      ..style = PaintingStyle.stroke
      ..strokeCap = StrokeCap.round
      ..strokeWidth = 2.6
      ..color = color;
    final sweep = engaged
        ? math.pi * 2
        : math.pi * 2 * progress.clamp(0.0, 1.0);
    canvas.drawArc(
      Rect.fromCircle(center: center, radius: radius),
      -math.pi / 2,
      sweep,
      false,
      arc,
    );
  }

  @override
  bool shouldRepaint(_HoldRingPainter oldDelegate) =>
      oldDelegate.progress != progress ||
      oldDelegate.color != color ||
      oldDelegate.engaged != engaged;
}
