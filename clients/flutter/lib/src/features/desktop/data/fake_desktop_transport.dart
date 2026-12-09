import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';

import '../domain/desktop_display.dart';
import '../domain/desktop_session.dart';
import '../domain/desktop_transport.dart';
import '../presentation/fake_desktop_video.dart';

/// Local, transport-free desktop session used by the app preview and tests.
///
/// It deliberately exercises the same session/input/control-mode API as the
/// production desktop transport, so the screen and a future desktop GUI do not
/// depend on the media implementation.
final class FakeDesktopTransport implements DesktopTransport {
  FakeDesktopTransport({
    this.connectDelay = const Duration(milliseconds: 350),
    this.stats = const DesktopSessionStats(fps: 60, width: 1920, height: 1080),
    this.failConnects = 0,
    this.simulateMetrics = true,
    this.displays = const <DesktopDisplay>[],
  });

  final Duration connectDelay;
  final DesktopSessionStats stats;

  /// Optional host display catalog for previewing the multi-display picker.
  final List<DesktopDisplay> displays;

  int? get _defaultDisplayId {
    if (displays.isEmpty) return null;
    return displays
        .firstWhere((display) => display.primary, orElse: () => displays.first)
        .id;
  }

  /// Whether the preview invents latency/bitrate values. Set to `false` to
  /// exercise the UI's explicit "unknown" stats state.
  final bool simulateMetrics;

  /// Number of upcoming connect attempts that fail. Used by the retry UI tests.
  int failConnects;

  final ValueNotifier<DesktopSessionState> _state = ValueNotifier(
    const DesktopSessionState(),
  );
  final ValueNotifier<DesktopInputEvent?> _lastInput = ValueNotifier(null);
  Timer? _statsTimer;
  bool _disposed = false;
  int _statsTick = 0;

  @override
  ValueListenable<DesktopSessionState> get state => _state;

  /// Inputs accepted by the fake host in order; used by input tests.
  final List<DesktopInputEvent> inputs = <DesktopInputEvent>[];

  /// Last input accepted by the fake host; used by the test pattern and tests.
  ValueListenable<DesktopInputEvent?> get lastInput => _lastInput;

  @override
  Widget buildVideo(BuildContext context) {
    return FakeDesktopVideo(state: _state, lastInput: _lastInput);
  }

  @override
  Future<void> connect() async {
    if (_disposed) return;
    _state.value = _state.value.copyWith(
      phase: DesktopSessionPhase.connecting,
      clearError: true,
      displays: displays,
      selectedDisplayId: _defaultDisplayId,
    );
    await Future<void>.delayed(connectDelay);
    if (_disposed) return;
    if (failConnects > 0) {
      failConnects -= 1;
      _state.value = _state.value.copyWith(
        phase: DesktopSessionPhase.failed,
        error: 'Simulated desktop connection failure',
      );
      return;
    }
    _statsTimer?.cancel();
    _statsTick = 0;
    _statsTimer = Timer.periodic(const Duration(seconds: 1), (_) {
      if (_disposed) return;
      _statsTick += 1;
      _state.value = _state.value.copyWith(
        phase: DesktopSessionPhase.connected,
        stats: simulateMetrics
            ? _state.value.stats.copyWith(
                fps: stats.fps,
                latencyMs: 14 + (_statsTick % 5),
                bitrateMbps: 11.8 + (_statsTick % 4) * 0.4,
                width: stats.width,
                height: stats.height,
              )
            : stats,
        displays: displays,
        selectedDisplayId: _defaultDisplayId,
      );
    });
    _state.value = _state.value.copyWith(
      phase: DesktopSessionPhase.connected,
      stats: simulateMetrics
          ? stats.copyWith(latencyMs: 16, bitrateMbps: 12.2)
          : stats,
      clearError: true,
      displays: displays,
      selectedDisplayId: _defaultDisplayId,
    );
  }

  @override
  Future<void> disconnect() async {
    _statsTimer?.cancel();
    _statsTimer = null;
    if (_disposed) return;
    _state.value = _state.value.copyWith(phase: DesktopSessionPhase.closed);
  }

  @override
  Future<void> dispose() async {
    if (_disposed) return;
    _disposed = true;
    _statsTimer?.cancel();
    _statsTimer = null;
    _state.dispose();
    _lastInput.dispose();
  }

  @override
  Future<void> sendInput(DesktopInputEvent event) async {
    if (!_state.value.canControl) return;
    inputs.add(event);
    _lastInput.value = event;
  }

  @override
  Future<void> sendText(String text) async {
    if (!_state.value.canControl || text.isEmpty) return;
    await sendInput(DesktopTextEvent(text));
  }

  @override
  Future<void> setControlMode(DesktopControlMode mode) async {
    if (_disposed) return;
    _state.value = _state.value.copyWith(controlMode: mode);
  }
}
