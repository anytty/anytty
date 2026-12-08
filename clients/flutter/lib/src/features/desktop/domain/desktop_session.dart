import 'dart:ui';

import 'desktop_display.dart';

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

/// Native trackpad gesture channels. These are not shortcuts: the macOS host
/// posts the same CoreGraphics gesture events a Magic Trackpad produces, so
/// apps receive real scroll/magnify/rotate/swipe phases.
enum DesktopTrackpadGesture {
  scroll,
  magnify,
  rotate,
  dockSwipe,
  notificationCenter,
  lookUp,
}

enum DesktopTrackpadPhase {
  began,
  changed,
  ended,
  cancelled,
  momentumBegan,
  momentumChanged,
  momentumEnded,
}

/// Axis used by macOS dock-swipe gestures.
enum DesktopDockSwipeAxis { horizontal, vertical, pinch }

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
    this.clickCount = 1,
  });

  final Offset position;
  final DesktopPointerButton button;
  final bool down;
  final bool move;

  /// Native click count for double/triple clicks. macOS reads this from
  /// kCGMouseEventClickState; without it two fast taps are just two clicks.
  final int clickCount;

  @override
  Map<String, Object?> toJson() => {
    'type': 'pointer',
    'x': position.dx,
    'y': position.dy,
    'button': button.name,
    'down': down,
    'move': move,
    'clickCount': clickCount,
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

final class DesktopCursorModeEvent extends DesktopInputEvent {
  const DesktopCursorModeEvent({required this.localCursor});

  final bool localCursor;

  @override
  Map<String, Object?> toJson() => {
    'type': 'cursor',
    'mode': localCursor ? 'local' : 'host',
  };

  @override
  String toString() => 'cursor ${localCursor ? 'local' : 'host'}';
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

/// A native trackpad gesture frame.
///
/// The client recognizes the physical gesture (finger count, movement,
/// pinch/rotate geometry) and sends semantic phases. The macOS host maps each
/// frame to CoreGraphics scroll/gesture/dock-swipe events, so apps see the
/// same NSEvent phases as a built-in trackpad.
final class DesktopTrackpadEvent extends DesktopInputEvent {
  const DesktopTrackpadEvent({
    required this.gesture,
    required this.phase,
    required this.position,
    this.dx = 0,
    this.dy = 0,
    this.magnification = 0,
    this.rotation = 0,
    this.axis,
    this.progress = 0,
  });

  final DesktopTrackpadGesture gesture;
  final DesktopTrackpadPhase phase;

  /// Focal point in normalized video coordinates. macOS routes scroll/gesture
  /// events to the window under the current cursor, so this is diagnostic and
  /// used for the notification-center edge click.
  final Offset position;

  /// Scroll movement in screen pixels, positive when content follows the
  /// fingers (natural scrolling).
  final double dx;
  final double dy;

  /// Incremental magnification (`0.1` = ten percent larger).
  final double magnification;

  /// Incremental rotation in degrees, positive counter-clockwise.
  final double rotation;

  /// Dock-swipe axis for Mission Control / Spaces / Launchpad.
  final DesktopDockSwipeAxis? axis;

  /// Incremental dock-swipe progress. The host accumulates it and commits the
  /// gesture on [DesktopTrackpadPhase.ended].
  final double progress;

  @override
  Map<String, Object?> toJson() => {
    'type': 'trackpad',
    'gesture': gesture.name,
    'phase': phase.name,
    'x': position.dx,
    'y': position.dy,
    if (dx != 0) 'dx': dx,
    if (dy != 0) 'dy': dy,
    if (magnification != 0) 'magnification': magnification,
    if (rotation != 0) 'rotation': rotation,
    if (axis != null) 'axis': axis!.name,
    if (progress != 0) 'progress': progress,
  };

  @override
  String toString() =>
      'trackpad ${gesture.name} ${phase.name} '
      '@ ${position.dx.toStringAsFixed(2)},${position.dy.toStringAsFixed(2)}';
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

/// Real session metrics supplied by the transport.
///
/// A `null` field means the transport cannot measure that value yet; the UI
/// renders it as an explicit unknown instead of a placeholder. Resolution is
/// the capture/decoder size, fps and bitrate are measured from decoded frames,
/// and latency is only set when an end-to-end clock is available.
final class DesktopSessionStats {
  const DesktopSessionStats({
    this.fps,
    this.sourceFps,
    this.latencyMs,
    this.bitrateMbps,
    this.width,
    this.height,
    this.p95FrameIntervalMs,
    this.maxFrameIntervalMs,
    this.jankFrames,
    this.decodeMs,
    this.codecDecodeMs,
    this.presentMs,
    this.hostEncodeMs,
    this.transportMs,
    this.droppedFrames,
    this.lateDrops,
    this.jitterDepth,
    this.codecName,
    this.netCaptureMs,
    this.netEncodeMs,
    this.netRttMs,
    this.packetLossPercent,
    this.packetLossTenths,
    this.nackCount,
    this.fecRecovered,
    this.jitterMs,
    this.bufferMs,
    this.duplicatePackets,
    this.duplicateRecovered,
    this.recoveredPackets,
    this.engineVideoDrops,
    this.jitterDrops,
    this.decoderInputFrames,
    this.decoderInputDrops,
    this.decoderInputTimeouts,
    this.decoderQueueDepth,
    this.presentationDepth,
    this.presentationDrops,
    this.presentedFrames,
    this.keyframeCount,
    this.lastKeyframeAgeMs,
    this.bufferFrames,
    this.frameFps,
  });

  final int? fps;
  final int? sourceFps;
  final int? latencyMs;
  final double? bitrateMbps;
  final int? width;
  final int? height;
  final int? p95FrameIntervalMs;
  final int? maxFrameIntervalMs;
  final int? jankFrames;
  final int? decodeMs;
  final int? codecDecodeMs;
  final int? presentMs;
  final int? hostEncodeMs;
  final int? transportMs;
  final int? droppedFrames;
  final int? lateDrops;
  final int? jitterDepth;
  final String? codecName;
  final int? netCaptureMs;
  final int? netEncodeMs;
  final int? netRttMs;
  final int? packetLossPercent;
  final int? packetLossTenths;
  final int? nackCount;
  final int? fecRecovered;
  final int? jitterMs;
  final int? bufferMs;
  final int? duplicatePackets;
  final int? duplicateRecovered;
  final int? recoveredPackets;
  final int? engineVideoDrops;
  final int? jitterDrops;
  final int? decoderInputFrames;
  final int? decoderInputDrops;
  final int? decoderInputTimeouts;
  final int? decoderQueueDepth;
  final int? presentationDepth;
  final int? presentationDrops;
  final int? presentedFrames;
  final int? keyframeCount;
  final int? lastKeyframeAgeMs;
  final int? bufferFrames;
  final int? frameFps;

  bool get hasResolution =>
      width != null && height != null && width! > 0 && height! > 0;

  String get resolutionLabel =>
      hasResolution ? '${width!}×${height!}' : 'resolution —';

  String get fpsLabel => fps == null ? 'fps —' : '$fps fps';

  String get sourceFpsLabel => sourceFps == null ? 'src —' : 'src $sourceFps';

  String get latencyLabel => latencyMs == null ? 'latency —' : '$latencyMs ms';

  String get bitrateLabel {
    final value = bitrateMbps;
    if (value == null) return 'bitrate —';
    if (value < 1) return '${(value * 1000).round()} Kbps';
    return '${value.toStringAsFixed(1)} Mbps';
  }

  /// The host deliberately drops to a low residual cadence when the desktop
  /// is unchanged. Those frames are real, but their 50–120 ms spacing is not
  /// jank and must not be presented as a stalled full-rate stream.
  bool get isIdleResidual {
    final source = sourceFps;
    final measured = fps;
    final interval = p95FrameIntervalMs;
    if (source == null || measured == null || interval == null) return false;
    return source <= 20 && measured <= 20 && interval >= 50;
  }

  String get summary =>
      '${isIdleResidual ? 'idle · ' : ''}'
      '$resolutionLabel · $fpsLabel · $latencyLabel · $bitrateLabel';

  DesktopSessionStats copyWith({
    int? fps,
    int? sourceFps,
    int? latencyMs,
    double? bitrateMbps,
    int? width,
    int? height,
    int? p95FrameIntervalMs,
    int? maxFrameIntervalMs,
    int? jankFrames,
    int? decodeMs,
    int? codecDecodeMs,
    int? presentMs,
    int? hostEncodeMs,
    int? transportMs,
    int? droppedFrames,
    int? lateDrops,
    int? jitterDepth,
    String? codecName,
    int? netCaptureMs,
    int? netEncodeMs,
    int? netRttMs,
    int? packetLossPercent,
    int? packetLossTenths,
    int? nackCount,
    int? fecRecovered,
    int? jitterMs,
    int? bufferMs,
    int? duplicatePackets,
    int? duplicateRecovered,
    int? recoveredPackets,
    int? engineVideoDrops,
    int? jitterDrops,
    int? decoderInputFrames,
    int? decoderInputDrops,
    int? decoderInputTimeouts,
    int? decoderQueueDepth,
    int? presentationDepth,
    int? presentationDrops,
    int? presentedFrames,
    int? keyframeCount,
    int? lastKeyframeAgeMs,
    int? bufferFrames,
    int? frameFps,
  }) => DesktopSessionStats(
    fps: fps ?? this.fps,
    sourceFps: sourceFps ?? this.sourceFps,
    latencyMs: latencyMs ?? this.latencyMs,
    bitrateMbps: bitrateMbps ?? this.bitrateMbps,
    width: width ?? this.width,
    height: height ?? this.height,
    p95FrameIntervalMs: p95FrameIntervalMs ?? this.p95FrameIntervalMs,
    maxFrameIntervalMs: maxFrameIntervalMs ?? this.maxFrameIntervalMs,
    jankFrames: jankFrames ?? this.jankFrames,
    decodeMs: decodeMs ?? this.decodeMs,
    codecDecodeMs: codecDecodeMs ?? this.codecDecodeMs,
    presentMs: presentMs ?? this.presentMs,
    hostEncodeMs: hostEncodeMs ?? this.hostEncodeMs,
    transportMs: transportMs ?? this.transportMs,
    droppedFrames: droppedFrames ?? this.droppedFrames,
    lateDrops: lateDrops ?? this.lateDrops,
    jitterDepth: jitterDepth ?? this.jitterDepth,
    codecName: codecName ?? this.codecName,
    netCaptureMs: netCaptureMs ?? this.netCaptureMs,
    netEncodeMs: netEncodeMs ?? this.netEncodeMs,
    netRttMs: netRttMs ?? this.netRttMs,
    packetLossPercent: packetLossPercent ?? this.packetLossPercent,
    packetLossTenths: packetLossTenths ?? this.packetLossTenths,
    nackCount: nackCount ?? this.nackCount,
    fecRecovered: fecRecovered ?? this.fecRecovered,
    jitterMs: jitterMs ?? this.jitterMs,
    bufferMs: bufferMs ?? this.bufferMs,
    duplicatePackets: duplicatePackets ?? this.duplicatePackets,
    duplicateRecovered: duplicateRecovered ?? this.duplicateRecovered,
    recoveredPackets: recoveredPackets ?? this.recoveredPackets,
    engineVideoDrops: engineVideoDrops ?? this.engineVideoDrops,
    jitterDrops: jitterDrops ?? this.jitterDrops,
    decoderInputFrames: decoderInputFrames ?? this.decoderInputFrames,
    decoderInputDrops: decoderInputDrops ?? this.decoderInputDrops,
    decoderInputTimeouts: decoderInputTimeouts ?? this.decoderInputTimeouts,
    decoderQueueDepth: decoderQueueDepth ?? this.decoderQueueDepth,
    presentationDepth: presentationDepth ?? this.presentationDepth,
    presentationDrops: presentationDrops ?? this.presentationDrops,
    presentedFrames: presentedFrames ?? this.presentedFrames,
    keyframeCount: keyframeCount ?? this.keyframeCount,
    lastKeyframeAgeMs: lastKeyframeAgeMs ?? this.lastKeyframeAgeMs,
    bufferFrames: bufferFrames ?? this.bufferFrames,
    frameFps: frameFps ?? this.frameFps,
  );

  @override
  String toString() => summary;
}

final class DesktopSessionState {
  const DesktopSessionState({
    this.phase = DesktopSessionPhase.idle,
    this.controlMode = DesktopControlMode.control,
    this.stats = const DesktopSessionStats(),
    this.error,
    this.codec,
    this.displays = const <DesktopDisplay>[],
    this.selectedDisplayId,
  });

  final DesktopSessionPhase phase;
  final DesktopControlMode controlMode;
  final DesktopSessionStats stats;
  final String? error;

  /// Negotiated codec reported by the endpoint ("h264" or "h265").
  final String? codec;

  /// Host display catalog from the last offer. Empty means the endpoint has no
  /// display selection (test pattern, unsupported host, or older endpoint).
  final List<DesktopDisplay> displays;

  /// Display the current offer captures. Null/0 means the platform default.
  final int? selectedDisplayId;

  DesktopDisplay? get selectedDisplay {
    final selected = selectedDisplayId;
    if (selected == null) return null;
    for (final display in displays) {
      if (display.id == selected) return display;
    }
    return null;
  }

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
    String? codec,
    List<DesktopDisplay>? displays,
    int? selectedDisplayId,
  }) => DesktopSessionState(
    phase: phase ?? this.phase,
    controlMode: controlMode ?? this.controlMode,
    stats: stats ?? this.stats,
    error: clearError ? null : (error ?? this.error),
    codec: codec ?? this.codec,
    displays: displays ?? this.displays,
    selectedDisplayId: selectedDisplayId ?? this.selectedDisplayId,
  );
}
