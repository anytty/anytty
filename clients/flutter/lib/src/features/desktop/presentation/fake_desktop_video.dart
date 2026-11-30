import 'dart:math' as math;

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';

import '../../../app/anytty_theme.dart';
import '../domain/desktop_session.dart';

/// Local test-pattern surface used until the WebRTC video track is wired in.
///
/// It keeps the same lifecycle and input overlay as the real renderer: the
/// future `RtcDesktopVideo` can replace this widget without changing the
/// session screen or the controller.
final class FakeDesktopVideo extends StatefulWidget {
  const FakeDesktopVideo({
    super.key,
    required this.state,
    required this.lastInput,
  });

  final ValueListenable<DesktopSessionState> state;
  final ValueListenable<DesktopInputEvent?> lastInput;

  @override
  State<FakeDesktopVideo> createState() => _FakeDesktopVideoState();
}

final class _FakeDesktopVideoState extends State<FakeDesktopVideo>
    with SingleTickerProviderStateMixin {
  late final AnimationController _animation;

  @override
  void initState() {
    super.initState();
    _animation = AnimationController(
      vsync: this,
      duration: const Duration(seconds: 6),
    )..repeat();
  }

  @override
  void dispose() {
    _animation.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    return RepaintBoundary(
      key: const ValueKey('fake-desktop-video'),
      child: AnimatedBuilder(
        animation: Listenable.merge([
          _animation,
          widget.state,
          widget.lastInput,
        ]),
        builder: (context, _) {
          return CustomPaint(
            painter: _FakeDesktopPainter(
              phase: _animation.value,
              state: widget.state.value,
              lastInput: widget.lastInput.value,
              palette: palette,
            ),
            child: const SizedBox.expand(),
          );
        },
      ),
    );
  }
}

final class _FakeDesktopPainter extends CustomPainter {
  _FakeDesktopPainter({
    required this.phase,
    required this.state,
    required this.lastInput,
    required this.palette,
  });

  final double phase;
  final DesktopSessionState state;
  final DesktopInputEvent? lastInput;
  final AnyttyPalette palette;

  TextStyle _style(double size, Color color, {FontWeight? weight}) =>
      TextStyle(fontSize: size, color: color, fontWeight: weight);

  void _text(
    Canvas canvas,
    String text,
    Offset at,
    TextStyle style, {
    double maxWidth = double.infinity,
  }) {
    final painter = TextPainter(
      text: TextSpan(text: text, style: style),
      textDirection: TextDirection.ltr,
      maxLines: 1,
      ellipsis: '…',
    )..layout(maxWidth: maxWidth);
    painter.paint(canvas, at);
  }

  @override
  void paint(Canvas canvas, Size size) {
    if (size.isEmpty) return;
    final width = size.width;
    final height = size.height;

    canvas.drawRect(Offset.zero & size, Paint()..color = palette.background);

    final gridPaint = Paint()
      ..color = palette.border.withValues(alpha: 0.45)
      ..strokeWidth = 1;
    const step = 48.0;
    for (var x = 0.0; x < width; x += step) {
      canvas.drawLine(Offset(x, 0), Offset(x, height), gridPaint);
    }
    for (var y = 0.0; y < height; y += step) {
      canvas.drawLine(Offset(0, y), Offset(width, y), gridPaint);
    }

    final sweepX = width * phase;
    canvas.drawRect(
      Rect.fromLTWH(sweepX - width * 0.12, 0, width * 0.24, height),
      Paint()
        ..shader =
            LinearGradient(
              colors: [
                palette.accent.withValues(alpha: 0),
                palette.accent.withValues(alpha: 0.10),
                palette.accent.withValues(alpha: 0),
              ],
            ).createShader(
              Rect.fromLTWH(sweepX - width * 0.12, 0, width * 0.24, height),
            ),
    );

    final terminal = Offset(width * 0.08, height * 0.14);
    _text(
      canvas,
      'REMOTE DESKTOP',
      terminal,
      _style(
        math.max(12.0, width * 0.014),
        palette.text,
        weight: FontWeight.w700,
      ).copyWith(letterSpacing: 2),
      maxWidth: width * 0.8,
    );
    _text(
      canvas,
      'localhost / macOS · fake video source',
      terminal + const Offset(0, 26),
      _style(math.max(10.0, width * 0.010), palette.muted),
      maxWidth: width * 0.8,
    );

    final center = Offset(width * 0.5, height * 0.5);
    final ringRadius = math.min(width, height) * 0.16;
    canvas.drawCircle(
      center,
      ringRadius,
      Paint()
        ..style = PaintingStyle.stroke
        ..strokeWidth = 2
        ..color = palette.accent.withValues(alpha: 0.7),
    );
    canvas.drawCircle(
      center + Offset(math.cos(phase * math.pi * 2) * ringRadius, 0),
      math.max(5.0, width * 0.008),
      Paint()..color = palette.accent,
    );
    _text(
      canvas,
      '${state.stats.width}×${state.stats.height} · ${state.stats.fps} fps',
      center + Offset(-ringRadius, ringRadius + 16),
      _style(math.max(10.0, width * 0.011), palette.muted),
      maxWidth: ringRadius * 2,
    );

    final mode = state.canControl ? 'CONTROL' : 'VIEW ONLY';
    final modeColor = state.canControl ? palette.success : palette.warning;
    _text(
      canvas,
      '$mode · ${state.phase.name.toUpperCase()}',
      Offset(width * 0.08, height * 0.78),
      _style(math.max(10.0, width * 0.010), modeColor, weight: FontWeight.w600),
      maxWidth: width * 0.84,
    );
    if (lastInput case final event?) {
      _text(
        canvas,
        event.toString(),
        Offset(width * 0.08, height * 0.82),
        _style(math.max(9.0, width * 0.009), palette.faint),
        maxWidth: width * 0.84,
      );
    }

    _text(
      canvas,
      'SIMULATED VIDEO · WebRTC + hardware capture next',
      Offset(width * 0.08, height - math.max(26.0, height * 0.06)),
      _style(math.max(9.0, width * 0.009), palette.faint),
      maxWidth: width * 0.84,
    );
  }

  @override
  bool shouldRepaint(_FakeDesktopPainter oldDelegate) =>
      oldDelegate.phase != phase ||
      oldDelegate.state != state ||
      oldDelegate.lastInput != lastInput ||
      oldDelegate.palette != palette;
}
