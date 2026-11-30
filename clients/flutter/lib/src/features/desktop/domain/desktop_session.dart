import 'dart:ui';

/// Transport-independent remote desktop session model.
///
/// The mobile app and a future desktop GUI both consume this layer; only the
/// [DesktopTransport] implementation and the video surface differ.
enum DesktopSessionPhase {
  idle,
  connecting,
  connected,
  reconnecting,
  failed,
  closed,
}

enum DesktopControlMode { viewOnly, control }

enum DesktopPointerButton { left, middle, right }

/// One input action sent to the host. Coordinates are normalized to 0..1 so
/// the same event works for any client viewport and any host resolution.
sealed class DesktopInputEvent {
  const DesktopInputEvent();

  Map<String, Object?> toJson();
}

final class DesktopPointerEvent extends DesktopInputEvent {
  const DesktopPointerEvent({
    required this.position,
    this.button = DesktopPointerButton.left,
    this.down = false,
    this.move = false,
  });

  final Offset position;
  final DesktopPointerButton button;
  final bool down;
  final bool move;

  @override
  Map<String, Object?> toJson() => {
    'type': 'pointer',
    'x': position.dx,
    'y': position.dy,
    'button': button.name,
    'down': down,
    'move': move,
  };

  @override
  String toString() =>
      '${button.name} ${move
          ? 'move'
          : down
          ? 'down'
          : 'up'} '
      '@ ${position.dx.toStringAsFixed(2)},${position.dy.toStringAsFixed(2)}';
}

final class DesktopWheelEvent extends DesktopInputEvent {
  const DesktopWheelEvent({required this.position, required this.delta});

  final Offset position;
  final double delta;

  @override
  Map<String, Object?> toJson() => {
    'type': 'wheel',
    'x': position.dx,
    'y': position.dy,
    'delta': delta,
  };

  @override
  String toString() => 'wheel $delta @ ${position.dx.toStringAsFixed(2)}';
}

final class DesktopKeyEvent extends DesktopInputEvent {
  const DesktopKeyEvent({required this.keyCode, required this.down, this.text});

  final int keyCode;
  final bool down;
  final String? text;

  @override
  Map<String, Object?> toJson() => {
    'type': 'key',
    'keyCode': keyCode,
    'down': down,
    if (text != null) 'text': text,
  };

  @override
  String toString() => 'key $keyCode ${down ? 'down' : 'up'}';
}

final class DesktopTextEvent extends DesktopInputEvent {
  const DesktopTextEvent(this.text);

  final String text;

  @override
  Map<String, Object?> toJson() => {'type': 'text', 'text': text};

  @override
  String toString() => 'text "$text"';
}

final class DesktopSessionStats {
  const DesktopSessionStats({
    this.fps = 0,
    this.latencyMs = 0,
    this.bitrateMbps = 0,
    this.width = 1920,
    this.height = 1080,
  });

  final int fps;
  final int latencyMs;
  final double bitrateMbps;
  final int width;
  final int height;

  DesktopSessionStats copyWith({
    int? fps,
    int? latencyMs,
    double? bitrateMbps,
    int? width,
    int? height,
  }) => DesktopSessionStats(
    fps: fps ?? this.fps,
    latencyMs: latencyMs ?? this.latencyMs,
    bitrateMbps: bitrateMbps ?? this.bitrateMbps,
    width: width ?? this.width,
    height: height ?? this.height,
  );

  @override
  String toString() =>
      '$width×$height · $fps fps · $latencyMs ms · '
      '${bitrateMbps.toStringAsFixed(1)} Mbps';
}

final class DesktopSessionState {
  const DesktopSessionState({
    this.phase = DesktopSessionPhase.idle,
    this.controlMode = DesktopControlMode.control,
    this.stats = const DesktopSessionStats(),
    this.error,
  });

  final DesktopSessionPhase phase;
  final DesktopControlMode controlMode;
  final DesktopSessionStats stats;
  final String? error;

  bool get isConnected => phase == DesktopSessionPhase.connected;
  bool get isBusy =>
      phase == DesktopSessionPhase.connecting ||
      phase == DesktopSessionPhase.reconnecting;
  bool get canControl =>
      isConnected && controlMode == DesktopControlMode.control;

  DesktopSessionState copyWith({
    DesktopSessionPhase? phase,
    DesktopControlMode? controlMode,
    DesktopSessionStats? stats,
    String? error,
    bool clearError = false,
  }) => DesktopSessionState(
    phase: phase ?? this.phase,
    controlMode: controlMode ?? this.controlMode,
    stats: stats ?? this.stats,
    error: clearError ? null : (error ?? this.error),
  );
}
