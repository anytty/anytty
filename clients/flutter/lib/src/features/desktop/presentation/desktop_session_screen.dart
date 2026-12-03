import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../../app/anytty_localizations.dart';
import '../../../app/anytty_theme.dart';
import '../data/desktop_signaling.dart';
import '../data/desktop_texture_platform.dart';
import '../domain/desktop_session.dart';
import '../domain/desktop_transport.dart';
import 'desktop_display_picker.dart';
import 'desktop_session_controller.dart';

/// Touch input model for the remote desktop.
///
/// [direct] sends a click at the touched point (the default mobile model).
/// [trackpad] moves an absolute cursor by the touch delta, with tap-to-click
/// and the on-screen left/right buttons. A hardware mouse always stays native
/// and bypasses this mode.
enum _DesktopTouchMode { direct, trackpad }

/// Mobile remote-desktop session screen.
///
/// The media/session abstraction lives in [DesktopTransport]; this widget only
/// wires the Flutter interaction surface. A future desktop GUI can reuse the
/// controller and transport and supply its own window chrome instead.
final class DesktopSessionScreen extends StatefulWidget {
  const DesktopSessionScreen({
    super.key,
    required this.transport,
    this.title,
    this.autoConnect = true,
  });

  final DesktopTransport transport;
  final String? title;
  final bool autoConnect;

  @override
  State<DesktopSessionScreen> createState() => _DesktopSessionScreenState();
}

final class _DesktopSessionScreenState extends State<DesktopSessionScreen>
    with WidgetsBindingObserver {
  /// Touch long-press delay before a right click; also the window in which a
  /// short tap becomes a left click instead of an immediate pointer-down.
  static const _longPressDelay = Duration(milliseconds: 500);

  late final DesktopSessionController _controller;
  final FocusNode _videoFocus = FocusNode(debugLabel: 'desktop-video');
  final Map<int, DesktopPointerButton> _mouseButtons =
      <int, DesktopPointerButton>{};
  final Map<int, Offset> _mousePositions = <int, Offset>{};

  BoxFit _fit = BoxFit.contain;
  Size _videoViewport = Size.zero;
  bool _immersive = true;
  bool _chromeVisible = true;
  bool _debugOverlay = true;
  bool _localCursorEnabled = true;
  bool _cursorModeSent = false;
  int _cursorModeAttempts = 0;
  Timer? _cursorModeTimer;
  final ValueNotifier<Offset?> _localCursor = ValueNotifier(null);
  DesktopPointerEvent? _pendingMove;
  Timer? _moveTimer;
  DateTime? _lastMoveSentAt;
  bool _nativePointerCapture = false;
  int _pointerCaptureGeneration = 0;
  Timer? _chromeTimer;
  bool _landscape = true;
  _DesktopTouchMode _touchMode = _DesktopTouchMode.direct;
  DesktopStreamSettings _streamSettings = const DesktopStreamSettings();

  double _zoom = 1.0;
  Offset _pan = Offset.zero;
  final Map<int, Offset> _zoomPointers = <int, Offset>{};
  Map<int, Offset>? _zoomStartPositions;
  double _zoomStartScale = 1.0;
  Offset _zoomStartPan = Offset.zero;

  /// Last absolute cursor position in normalized video coordinates. Direct
  /// taps update it; trackpad movement advances it.
  Offset _cursor = const Offset(0.5, 0.5);

  int? _touchPointer;
  Offset? _touchDownPosition;
  Offset? _touchCurrentPosition;
  DesktopPointerButton? _touchButton;
  Timer? _longPressTimer;
  bool _touchMoved = false;
  int? _scrollPointer;
  Offset? _scrollLastPosition;
  DesktopPointerButton? _auxButton;

  DesktopSessionState get _state => _controller.state;
  DesktopSessionState? _lastNotifiedState;

  BoxFit get _effectiveFit => _immersive ? BoxFit.contain : _fit;

  static const _landscapeOrientations = [
    DeviceOrientation.landscapeLeft,
    DeviceOrientation.landscapeRight,
  ];
  static const _portraitOrientations = [DeviceOrientation.portraitUp];

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    // The desktop is the one screen that is useful in landscape. Allow the
    // normal app chrome to rotate with it; restore portrait when leaving so
    // terminal/device-list screens keep their existing behavior.
    // A desktop is almost always wider than a phone. Enter landscape by
    // default, even when the OS rotation lock is enabled, and expose an
    // explicit rotate button for portrait.
    unawaited(SystemChrome.setPreferredOrientations(_landscapeOrientations));
    unawaited(
      SystemChrome.setEnabledSystemUIMode(SystemUiMode.immersiveSticky),
    );
    _scheduleChromeHide();
    final transport = widget.transport;
    if (transport is DesktopStreamSettingsTransport) {
      // The transport owns the initial offer settings; the screen only holds
      // the editable copy. Keep them in sync before the first offer.
      (transport as DesktopStreamSettingsTransport).setStreamSettings(
        _streamSettings,
      );
    }
    _controller = DesktopSessionController(transport)..addListener(_onState);
    if (widget.autoConnect) {
      unawaited(_controller.connect());
    }
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    // A retained FlutterEngine can outlive the Activity. When the last view is
    // detached there is no session UI left, so close the peer and release the
    // Go/Pion session instead of polling video in the background.
    if (state == AppLifecycleState.detached) {
      unawaited(_controller.disconnect());
    }
  }

  void _onState() {
    if (!mounted) return;
    final state = _controller.state;
    final previous = _lastNotifiedState;
    _lastNotifiedState = state;
    // fps/p95/bitrate change every second. Rebuilding the video tree for
    // diagnostic stats causes a visible hitch on its own; the HUD subscribes
    // to the ValueListenable directly. Only structural changes rebuild here.
    if (!state.isConnected) {
      _cursorModeSent = false;
      _cursorModeAttempts = 0;
      _cursorModeTimer?.cancel();
      _cursorModeTimer = null;
      _localCursor.value = null;
    } else if (state.canControl && !_cursorModeSent) {
      unawaited(_sendLocalCursorMode());
    }
    final structural =
        previous == null ||
        previous.phase != state.phase ||
        previous.controlMode != state.controlMode ||
        previous.error != state.error ||
        previous.stats.width != state.stats.width ||
        previous.stats.height != state.stats.height;
    if (structural) {
      setState(() {});
      _syncNativePointerCapture();
    }
  }

  void _syncNativePointerCapture() {
    final transport = widget.transport;
    final capture = transport is DesktopPointerCapture
        ? transport as DesktopPointerCapture
        : null;
    if (capture == null) {
      _nativePointerCapture = false;
      return;
    }
    final enabled =
        _state.isConnected &&
        _state.canControl &&
        _touchMode == _DesktopTouchMode.trackpad;
    final generation = ++_pointerCaptureGeneration;
    unawaited(
      capture.setPointerCapture(enabled: enabled).then((captured) {
        if (!mounted || generation != _pointerCaptureGeneration) return;
        if (_nativePointerCapture != captured) {
          setState(() => _nativePointerCapture = captured);
          if (captured) _localCursor.value = null;
          _cursorModeSent = false;
          unawaited(_sendLocalCursorMode());
        }
      }),
    );
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    final transport = widget.transport;
    if (transport is DesktopPointerCapture) {
      unawaited(
        (transport as DesktopPointerCapture).setPointerCapture(enabled: false),
      );
    }
    _longPressTimer?.cancel();
    _chromeTimer?.cancel();
    _moveTimer?.cancel();
    _moveTimer = null;
    _pendingMove = null;
    _cursorModeTimer?.cancel();
    _cursorModeTimer = null;
    _controller.removeListener(_onState);
    _controller.dispose();
    _localCursor.dispose();
    _videoFocus.dispose();
    // Do not leave the next screen rotated or hiding the status/navigation
    // bars after the desktop route is popped.
    unawaited(SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge));
    unawaited(
      SystemChrome.setPreferredOrientations(const [
        DeviceOrientation.portraitUp,
      ]),
    );
    super.dispose();
  }

  Size get _videoSize {
    final stats = _state.stats;
    if (!stats.hasResolution) return const Size(1600, 900);
    return Size(stats.width!.toDouble(), stats.height!.toDouble());
  }

  Offset _untransformedPoint(Offset local) {
    if (_zoom == 1.0 && _pan == Offset.zero) return local;
    final center = _videoViewport.center(Offset.zero);
    return center + (local - _pan - center) / _zoom;
  }

  Offset? _normalized(Offset local) {
    if (_videoViewport.isEmpty) return null;
    final video = _videoSize;
    final fitted = applyBoxFit(_effectiveFit, video, _videoViewport);
    final untransformed = _untransformedPoint(local);
    final destination = Alignment.center.inscribe(
      fitted.destination,
      Offset.zero & _videoViewport,
    );
    if (!destination.contains(untransformed)) return null;
    final sourceOffset = Offset(
      (video.width - fitted.source.width) / 2,
      (video.height - fitted.source.height) / 2,
    );
    final sourceX =
        sourceOffset.dx +
        (untransformed.dx - destination.left) /
            destination.width *
            fitted.source.width;
    final sourceY =
        sourceOffset.dy +
        (local.dy - destination.top) /
            destination.height *
            fitted.source.height;
    return Offset(
      (sourceX / video.width).clamp(0.0, 1.0),
      (sourceY / video.height).clamp(0.0, 1.0),
    );
  }

  Offset _clampCursor(Offset value) =>
      Offset(value.dx.clamp(0.0, 1.0), value.dy.clamp(0.0, 1.0));

  /// Converts a touch delta in video-viewport pixels into normalized video
  /// coordinates. BoxFit letterboxing means viewport pixels and video pixels
  /// are not interchangeable.
  Offset _normalizedDelta(Offset delta) {
    if (_videoViewport.isEmpty) return Offset.zero;
    final fitted = applyBoxFit(_effectiveFit, _videoSize, _videoViewport);
    final width = fitted.destination.width;
    final height = fitted.destination.height;
    if (width <= 0 || height <= 0) return Offset.zero;
    final effectiveZoom = _zoom <= 0 ? 1.0 : _zoom;
    return Offset(
      delta.dx / width / effectiveZoom,
      delta.dy / height / effectiveZoom,
    );
  }

  Offset _clampPan(Offset value) {
    if (_videoViewport.isEmpty) return Offset.zero;
    final fitted = applyBoxFit(_effectiveFit, _videoSize, _videoViewport);
    final scaledWidth = fitted.destination.width * _zoom;
    final scaledHeight = fitted.destination.height * _zoom;
    final maxX = math.max(0.0, (scaledWidth - _videoViewport.width) / 2);
    final maxY = math.max(0.0, (scaledHeight - _videoViewport.height) / 2);
    return Offset(value.dx.clamp(-maxX, maxX), value.dy.clamp(-maxY, maxY));
  }

  void _resetZoom() {
    if (_zoom == 1.0 && _pan == Offset.zero) return;
    setState(() {
      _zoom = 1.0;
      _pan = Offset.zero;
    });
  }

  void _beginZoomGesture(PointerDownEvent event) {
    final first = _touchPointer;
    final firstPosition = _touchCurrentPosition;
    if (first == null || firstPosition == null) return;
    // A second finger is a view gesture, not a remote click. Release any
    // already-held remote button without emitting a pending tap.
    final heldButton = _touchButton;
    if (heldButton != null) {
      final normalized = _touchMode == _DesktopTouchMode.trackpad
          ? _cursor
          : _normalized(firstPosition);
      if (normalized != null) {
        _sendPointerAt(
          normalized,
          down: false,
          move: false,
          button: heldButton,
        );
      }
    }
    _longPressTimer?.cancel();
    _longPressTimer = null;
    _touchButton = null;
    _touchPointer = null;
    _touchDownPosition = null;
    _touchCurrentPosition = null;
    _touchMoved = false;
    _scrollPointer = null;
    _scrollLastPosition = null;

    _zoomPointers[first] = firstPosition;
    _zoomPointers[event.pointer] = event.localPosition;
    _zoomStartPositions = Map<int, Offset>.from(_zoomPointers);
    _zoomStartScale = _zoom;
    _zoomStartPan = _pan;
  }

  void _updateZoomGesture() {
    final start = _zoomStartPositions;
    if (start == null || start.length < 2 || _zoomPointers.length < 2) return;
    final startPoints = start.values.toList(growable: false);
    final currentPoints = _zoomPointers.values.toList(growable: false);
    if (startPoints.length < 2 || currentPoints.length < 2) return;
    final startDistance = (startPoints[0] - startPoints[1]).distance;
    final currentDistance = (currentPoints[0] - currentPoints[1]).distance;
    if (startDistance <= 0) return;
    final nextZoom = (_zoomStartScale * currentDistance / startDistance).clamp(
      1.0,
      5.0,
    );
    final startMidpoint = (startPoints[0] + startPoints[1]) / 2;
    final currentMidpoint = (currentPoints[0] + currentPoints[1]) / 2;
    final nextPan = _clampPan(
      _zoomStartPan + (currentMidpoint - startMidpoint),
    );
    setState(() {
      _zoom = nextZoom;
      _pan = nextPan;
    });
  }

  void _addZoomPointer(int pointer, Offset position) {
    _zoomPointers[pointer] = position;
    if (_zoomStartPositions == null) {
      _zoomStartPositions = Map<int, Offset>.from(_zoomPointers);
      _zoomStartScale = _zoom;
      _zoomStartPan = _pan;
    }
    _updateZoomGesture();
  }

  bool _removeZoomPointer(int pointer) {
    if (!_zoomPointers.containsKey(pointer)) return false;
    _zoomPointers.remove(pointer);
    if (_zoomPointers.length < 2) {
      _zoomStartPositions = null;
    } else {
      _zoomStartPositions = Map<int, Offset>.from(_zoomPointers);
      _zoomStartScale = _zoom;
      _zoomStartPan = _pan;
    }
    return true;
  }

  void _moveTrackpadCursor(Offset delta) {
    _cursor = _clampCursor(_cursor + _normalizedDelta(delta));
  }

  void _sendPointerAt(
    Offset position, {
    required bool down,
    required bool move,
    required DesktopPointerButton button,
  }) {
    if (!_state.canControl) return;
    _localCursor.value = position;
    if (!_cursorModeSent) {
      unawaited(_sendLocalCursorMode());
    }
    final event = DesktopPointerEvent(
      position: position,
      button: button,
      down: down,
      move: move,
    );
    if (move && !down) {
      _pendingMove = event;
      final now = DateTime.now();
      final last = _lastMoveSentAt;
      if (last == null ||
          now.difference(last) >= const Duration(milliseconds: 8)) {
        _flushPendingMove();
      } else {
        _moveTimer ??= Timer(const Duration(milliseconds: 8), () {
          _moveTimer = null;
          _flushPendingMove();
        });
      }
      return;
    }
    _flushPendingMove();
    unawaited(_controller.sendInput(event));
  }

  void _flushPendingMove() {
    final pending = _pendingMove;
    _pendingMove = null;
    if (pending == null || !_state.canControl) return;
    _lastMoveSentAt = DateTime.now();
    unawaited(_controller.sendInput(pending));
  }

  Future<void> _sendLocalCursorMode() async {
    if (!_state.isConnected || !_state.canControl || _cursorModeSent) return;
    if (_cursorModeAttempts >= 2) return;
    _cursorModeSent = true;
    _cursorModeAttempts += 1;
    try {
      await _controller.sendInput(
        DesktopCursorModeEvent(
          localCursor: _localCursorEnabled && !_nativePointerCapture,
        ),
      );
    } catch (_) {
      _cursorModeSent = false;
    }
    // The input data channel can accept a buffered event before it is actually
    // live. Retry once with the final mode; the host handles the duplicate.
    if (!mounted) return;
    if (_cursorModeAttempts < 2 && _state.isConnected) {
      _cursorModeTimer?.cancel();
      _cursorModeTimer = Timer(const Duration(seconds: 1), () {
        _cursorModeTimer = null;
        if (!mounted || !_state.isConnected) return;
        _cursorModeSent = false;
        unawaited(_sendLocalCursorMode());
      });
    }
  }

  void _setLocalCursor(bool enabled) {
    _localCursorEnabled = enabled;
    _localCursor.value = enabled ? _cursor : null;
    _cursorModeSent = false;
    _cursorModeAttempts = 0;
    _cursorModeTimer?.cancel();
    _cursorModeTimer = null;
    unawaited(_sendLocalCursorMode());
    setState(() {});
  }

  void _sendPointer(
    PointerEvent event, {
    required bool down,
    required bool move,
    required DesktopPointerButton button,
  }) {
    final position = _normalized(event.localPosition);
    if (position == null) return;
    _sendPointerAt(position, down: down, move: move, button: button);
  }

  DesktopPointerButton _mouseButtonFor(int buttons) {
    if (buttons & kSecondaryMouseButton != 0) {
      return DesktopPointerButton.right;
    }
    if (buttons & kMiddleMouseButton != 0) {
      return DesktopPointerButton.middle;
    }
    return DesktopPointerButton.left;
  }

  bool _isMouseLike(PointerEvent event) =>
      event.kind == PointerDeviceKind.mouse ||
      event.kind == PointerDeviceKind.stylus;

  void _handlePointerDown(PointerDownEvent event) {
    _videoFocus.requestFocus();
    if (!_state.canControl) return;
    if (_isMouseLike(event)) {
      if (_nativePointerCapture) return;
      final button = _mouseButtonFor(event.buttons);
      _mouseButtons[event.pointer] = button;
      _mousePositions[event.pointer] = event.localPosition;
      _sendPointer(event, down: true, move: false, button: button);
      return;
    }
    if (event.kind != PointerDeviceKind.touch) return;
    if (_zoomPointers.isNotEmpty) {
      _addZoomPointer(event.pointer, event.localPosition);
      return;
    }
    if (_touchPointer != null) {
      _beginZoomGesture(event);
      return;
    }
    _touchPointer = event.pointer;
    _touchDownPosition = event.localPosition;
    _touchCurrentPosition = event.localPosition;
    _touchButton = null;
    _touchMoved = false;
    if (_touchMode == _DesktopTouchMode.direct) {
      final normalized = _normalized(event.localPosition);
      if (normalized != null) {
        _cursor = normalized;
        _localCursor.value = normalized;
      }
    }
    _longPressTimer?.cancel();
    _longPressTimer = Timer(_longPressDelay, _startTouchRightClick);
  }

  void _startTouchRightClick() {
    if (!mounted || !_state.canControl) return;
    final current = _touchCurrentPosition;
    if (_touchButton != null) return;
    final position = _touchMode == _DesktopTouchMode.trackpad
        ? _cursor
        : (current == null ? null : _normalized(current));
    if (position == null) return;
    if (_touchMode == _DesktopTouchMode.direct) {
      _cursor = position;
    }
    _touchButton = DesktopPointerButton.right;
    _sendPointerAt(
      position,
      down: true,
      move: false,
      button: DesktopPointerButton.right,
    );
  }

  void _handlePointerMove(PointerMoveEvent event) {
    if (_isMouseLike(event)) {
      if (_nativePointerCapture) return;
      final button =
          _mouseButtons[event.pointer] ?? _mouseButtonFor(event.buttons);
      _mousePositions[event.pointer] = event.localPosition;
      _sendPointer(event, down: false, move: true, button: button);
      return;
    }
    if (_zoomPointers.containsKey(event.pointer)) {
      _zoomPointers[event.pointer] = event.localPosition;
      _updateZoomGesture();
      return;
    }
    if (event.pointer == _scrollPointer) {
      final last = _scrollLastPosition;
      _scrollLastPosition = event.localPosition;
      if (last != null && _state.canControl) {
        final delta = (event.localPosition.dy - last.dy) / 20.0;
        if (delta.abs() >= 0.05) {
          unawaited(
            _controller.sendInput(
              DesktopWheelEvent(position: _cursor, delta: delta),
            ),
          );
        }
      }
      return;
    }
    if (event.pointer != _touchPointer) return;
    if (_scrollPointer != null) return;
    _touchCurrentPosition = event.localPosition;

    if (_touchButton != null) {
      if (_touchMode == _DesktopTouchMode.trackpad) {
        _moveTrackpadCursor(event.delta);
        _sendPointerAt(_cursor, down: false, move: true, button: _touchButton!);
      } else {
        final position = _normalized(event.localPosition);
        if (position != null) _cursor = position;
        _sendPointer(event, down: false, move: true, button: _touchButton!);
      }
      return;
    }

    if (_touchMode == _DesktopTouchMode.trackpad) {
      final downAt = _touchDownPosition;
      if (downAt != null &&
          (event.localPosition - downAt).distance > kTouchSlop) {
        _longPressTimer?.cancel();
        _touchMoved = true;
      }
      _moveTrackpadCursor(event.delta);
      _sendPointerAt(
        _cursor,
        down: false,
        move: true,
        button: DesktopPointerButton.left,
      );
      return;
    }

    final downAt = _touchDownPosition;
    if (downAt == null) return;
    if ((event.localPosition - downAt).distance <= kTouchSlop) return;
    // A touch that moves before the long-press delay becomes a left-button
    // drag. Press at the original point so the host sees a complete sequence.
    _longPressTimer?.cancel();
    _touchMoved = true;
    final position = _normalized(downAt);
    if (position != null) {
      _touchButton = DesktopPointerButton.left;
      _cursor = position;
      _sendPointerAt(
        position,
        down: true,
        move: false,
        button: DesktopPointerButton.left,
      );
    }
    _sendPointer(
      event,
      down: false,
      move: true,
      button: _touchButton ?? DesktopPointerButton.left,
    );
  }

  void _handlePointerUp(PointerUpEvent event) {
    if (_removeZoomPointer(event.pointer)) return;
    if (_isMouseLike(event)) {
      final button = _mouseButtons.remove(event.pointer);
      _mousePositions.remove(event.pointer);
      _sendPointer(
        event,
        down: false,
        move: false,
        button: button ?? _mouseButtonFor(event.buttons),
      );
      return;
    }
    if (event.pointer == _scrollPointer) {
      _scrollPointer = null;
      _scrollLastPosition = null;
      return;
    }
    if (event.pointer != _touchPointer) return;
    _longPressTimer?.cancel();
    final button = _touchButton;

    if (_touchMode == _DesktopTouchMode.trackpad) {
      if (button != null) {
        _sendPointerAt(_cursor, down: false, move: false, button: button);
      } else if (!_touchMoved) {
        // Tap-to-click in trackpad mode.
        _sendPointerAt(
          _cursor,
          down: true,
          move: false,
          button: DesktopPointerButton.left,
        );
        _sendPointerAt(
          _cursor,
          down: false,
          move: false,
          button: DesktopPointerButton.left,
        );
      }
      _resetTouch();
      return;
    }

    final position = _normalized(event.localPosition);
    if (position != null) {
      _cursor = position;
      if (button == null) {
        // A short touch is a click. Sending down and up at the release point
        // avoids the initial down of a long press leaking a stray left click.
        _sendPointerAt(
          position,
          down: true,
          move: false,
          button: DesktopPointerButton.left,
        );
        _sendPointerAt(
          position,
          down: false,
          move: false,
          button: DesktopPointerButton.left,
        );
      } else {
        _sendPointerAt(position, down: false, move: false, button: button);
      }
    }
    _resetTouch();
  }

  void _handlePointerCancel(PointerCancelEvent event) {
    if (_removeZoomPointer(event.pointer)) return;
    if (_isMouseLike(event)) {
      final button = _mouseButtons.remove(event.pointer);
      _mousePositions.remove(event.pointer);
      if (button != null) {
        _sendPointer(event, down: false, move: false, button: button);
      }
      return;
    }
    if (event.pointer == _scrollPointer) {
      _scrollPointer = null;
      _scrollLastPosition = null;
      return;
    }
    if (event.pointer != _touchPointer) return;
    _longPressTimer?.cancel();
    final button = _touchButton;
    if (_touchMode == _DesktopTouchMode.trackpad) {
      if (button != null) {
        _sendPointerAt(_cursor, down: false, move: false, button: button);
      }
    } else {
      final position = _touchCurrentPosition;
      if (button != null && position != null) {
        final normalized = _normalized(position);
        if (normalized != null) {
          _sendPointerAt(normalized, down: false, move: false, button: button);
        }
      }
    }
    _resetTouch();
  }

  void _handlePointerHover(PointerHoverEvent event) {
    if (!_isMouseLike(event) || _nativePointerCapture) return;
    _mousePositions[event.pointer] = event.localPosition;
    _sendPointer(
      event,
      down: false,
      move: true,
      button: DesktopPointerButton.left,
    );
  }

  void _resetTouch() {
    _longPressTimer?.cancel();
    _longPressTimer = null;
    _touchPointer = null;
    _touchDownPosition = null;
    _touchCurrentPosition = null;
    _touchButton = null;
    _touchMoved = false;
    _scrollPointer = null;
    _scrollLastPosition = null;
  }

  void _auxDown(DesktopPointerButton button) {
    if (!_state.canControl || _auxButton != null) return;
    _auxButton = button;
    _sendPointerAt(_cursor, down: true, move: false, button: button);
  }

  void _auxUp(DesktopPointerButton button) {
    if (_auxButton != button) return;
    _auxButton = null;
    _sendPointerAt(_cursor, down: false, move: false, button: button);
  }

  void _handlePointerSignal(PointerSignalEvent event) {
    if (!_state.canControl || _nativePointerCapture) return;
    if (event is! PointerScrollEvent) return;
    final position = _normalized(event.localPosition);
    if (position == null) return;
    unawaited(
      _controller.sendInput(
        DesktopWheelEvent(position: position, delta: event.scrollDelta.dy),
      ),
    );
  }

  KeyEventResult _handleKeyEvent(FocusNode node, KeyEvent event) {
    if (!_state.canControl) return KeyEventResult.ignored;
    final usage = event.physicalKey.usbHidUsage;
    if (usage == 0) return KeyEventResult.ignored;
    final down = event is KeyDownEvent || event is KeyRepeatEvent;
    unawaited(
      _controller.sendInput(
        DesktopKeyEvent(
          keyCode: usage,
          down: down,
          text: down ? event.character : null,
        ),
      ),
    );
    return KeyEventResult.handled;
  }

  Future<void> _openKeyboard() async {
    if (!_state.canControl) return;
    final controller = TextEditingController();
    final text = await showModalBottomSheet<String>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      builder: (context) {
        final palette = AnyttyPalette.of(context);
        return Padding(
          padding: EdgeInsets.fromLTRB(
            16,
            16,
            16,
            16 + MediaQuery.viewInsetsOf(context).bottom,
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(
                anyttyText(context, en: 'Send text', zh: '发送文本'),
                style: TextStyle(
                  color: palette.text,
                  fontSize: 16,
                  fontWeight: FontWeight.w600,
                ),
              ),
              const SizedBox(height: 12),
              TextField(
                controller: controller,
                autofocus: true,
                minLines: 1,
                maxLines: 4,
                textInputAction: TextInputAction.send,
                onSubmitted: (value) => Navigator.of(context).pop(value),
                decoration: InputDecoration(
                  hintText: anyttyText(
                    context,
                    en: 'Type into the remote desktop',
                    zh: '输入到远程桌面',
                  ),
                  border: const OutlineInputBorder(),
                ),
              ),
              const SizedBox(height: 12),
              FilledButton.icon(
                onPressed: () => Navigator.of(context).pop(controller.text),
                icon: const Icon(Icons.send_rounded, size: 18),
                label: Text(anyttyText(context, en: 'Send', zh: '发送')),
              ),
            ],
          ),
        );
      },
    );
    controller.dispose();
    if (text != null && text.isNotEmpty) {
      await _controller.sendText(text);
    }
    if (mounted) _videoFocus.requestFocus();
  }

  void _releasePointers() {
    if (!_state.canControl) return;
    for (final entry in _mouseButtons.entries.toList(growable: false)) {
      final position = _mousePositions[entry.key];
      if (position == null) continue;
      final normalized = _normalized(position);
      if (normalized != null) {
        _sendPointerAt(
          normalized,
          down: false,
          move: false,
          button: entry.value,
        );
      }
    }
    final touchButton = _touchButton;
    if (touchButton != null) {
      final normalized = _touchMode == _DesktopTouchMode.trackpad
          ? _cursor
          : (_touchCurrentPosition == null
                ? null
                : _normalized(_touchCurrentPosition!));
      if (normalized != null) {
        _sendPointerAt(
          normalized,
          down: false,
          move: false,
          button: touchButton,
        );
      }
    }
    final auxButton = _auxButton;
    if (auxButton != null) {
      _auxButton = null;
      _sendPointerAt(_cursor, down: false, move: false, button: auxButton);
    }
    _mouseButtons.clear();
    _mousePositions.clear();
    _resetTouch();
  }

  void _toggleControl() {
    if (_state.controlMode == DesktopControlMode.control) {
      // Release held buttons before the host drops further input, otherwise
      // macOS can keep a synthetic button pressed until the session closes.
      _releasePointers();
    }
    unawaited(_controller.toggleControlMode());
  }

  void _toggleFit() =>
      _setFit(_fit == BoxFit.contain ? BoxFit.cover : BoxFit.contain);

  Future<void> _openDesktopSettings() async {
    _chromeTimer?.cancel();
    _showChrome();
    final state = _state;
    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      backgroundColor: Colors.transparent,
      builder: (sheetContext) {
        final palette = AnyttyPalette.of(sheetContext);
        return StatefulBuilder(
          builder: (context, setSheetState) {
            void refresh(VoidCallback change) {
              change();
              setSheetState(() {});
            }

            return Container(
              decoration: BoxDecoration(
                color: palette.surface,
                borderRadius: const BorderRadius.vertical(
                  top: Radius.circular(20),
                ),
                border: Border.all(color: palette.border),
              ),
              padding: EdgeInsets.fromLTRB(
                20,
                10,
                20,
                20 + MediaQuery.viewInsetsOf(context).bottom,
              ),
              child: SingleChildScrollView(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Row(
                      children: [
                        Text(
                          anyttyText(
                            context,
                            en: 'Desktop settings',
                            zh: '桌面设置',
                          ),
                          style: TextStyle(
                            color: palette.text,
                            fontSize: 16,
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                        const Spacer(),
                        IconButton(
                          tooltip: anyttyText(context, en: 'Close', zh: '关闭'),
                          onPressed: () => Navigator.of(context).pop(),
                          icon: const Icon(Icons.close_rounded),
                        ),
                      ],
                    ),
                    Divider(height: 1, color: palette.border),
                    const SizedBox(height: 16),
                    Text(
                      anyttyText(context, en: 'Display', zh: '显示'),
                      style: TextStyle(
                        color: palette.muted,
                        fontSize: 11,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    const SizedBox(height: 8),
                    SegmentedButton<bool>(
                      segments: [
                        ButtonSegment(
                          value: true,
                          icon: const Icon(Icons.screen_rotation_rounded),
                          label: Text(
                            anyttyText(context, en: 'Landscape', zh: '横屏'),
                          ),
                        ),
                        ButtonSegment(
                          value: false,
                          icon: const Icon(Icons.phone_android_rounded),
                          label: Text(
                            anyttyText(context, en: 'Portrait', zh: '竖屏'),
                          ),
                        ),
                      ],
                      selected: {_landscape},
                      onSelectionChanged: (values) =>
                          refresh(() => _setOrientation(values.first)),
                    ),
                    const SizedBox(height: 12),
                    SegmentedButton<BoxFit>(
                      segments: [
                        ButtonSegment(
                          value: BoxFit.contain,
                          icon: const Icon(Icons.fit_screen_rounded),
                          label: Text(anyttyText(context, en: 'Fit', zh: '适应')),
                        ),
                        ButtonSegment(
                          value: BoxFit.cover,
                          icon: const Icon(Icons.crop_rounded),
                          label: Text(
                            anyttyText(context, en: 'Crop', zh: '裁切'),
                          ),
                        ),
                      ],
                      selected: {_fit},
                      onSelectionChanged: (values) =>
                          refresh(() => _setFit(values.first)),
                    ),
                    const SizedBox(height: 12),
                    SegmentedButton<_DesktopTouchMode>(
                      segments: [
                        ButtonSegment(
                          value: _DesktopTouchMode.direct,
                          icon: const Icon(Icons.touch_app_rounded),
                          label: Text(
                            anyttyText(context, en: 'Absolute', zh: '绝对鼠标'),
                          ),
                        ),
                        ButtonSegment(
                          value: _DesktopTouchMode.trackpad,
                          icon: const Icon(Icons.swipe_rounded),
                          label: Text(
                            anyttyText(context, en: 'Smart', zh: '智能鼠标'),
                          ),
                        ),
                      ],
                      selected: {_touchMode},
                      onSelectionChanged: (values) =>
                          refresh(() => _setTouchMode(values.first)),
                    ),
                    const SizedBox(height: 6),
                    Text(
                      anyttyText(
                        context,
                        en: 'Absolute mouse maps taps to the screen; Smart mouse moves relatively like a trackpad. A physical mouse is always native.',
                        zh: '绝对鼠标按点按位置定位；智能鼠标像触控板一样相对移动。外接物理鼠标始终走原生事件。',
                      ),
                      style: TextStyle(
                        color: palette.muted,
                        fontSize: 10,
                        height: 1.35,
                      ),
                    ),
                    const SizedBox(height: 12),
                    Row(
                      children: [
                        Expanded(
                          child: Text(
                            anyttyText(
                              context,
                              en: 'Zoom ${_zoom.toStringAsFixed(1)}×',
                              zh: '缩放 ${_zoom.toStringAsFixed(1)}×',
                            ),
                            style: TextStyle(color: palette.text, fontSize: 13),
                          ),
                        ),
                        TextButton(
                          onPressed: _zoom > 1.01
                              ? () => refresh(_resetZoom)
                              : null,
                          child: Text(
                            anyttyText(context, en: 'Reset zoom', zh: '重置缩放'),
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 8),
                    Row(
                      children: [
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              Text(
                                anyttyText(
                                  context,
                                  en: 'Debug overlay',
                                  zh: '调试浮窗',
                                ),
                                style: TextStyle(
                                  color: palette.text,
                                  fontSize: 13,
                                ),
                              ),
                              Text(
                                anyttyText(
                                  context,
                                  en: 'Show encode, transport, decode and pacing stats.',
                                  zh: '显示编码、传输、解码和帧间隔统计。',
                                ),
                                style: TextStyle(
                                  color: palette.muted,
                                  fontSize: 10,
                                ),
                              ),
                            ],
                          ),
                        ),
                        Switch(
                          value: _debugOverlay,
                          onChanged: (value) =>
                              refresh(() => _debugOverlay = value),
                        ),
                      ],
                    ),
                    Material(
                      type: MaterialType.transparency,
                      child: SwitchListTile(
                        contentPadding: EdgeInsets.zero,
                        dense: true,
                        title: Text(
                          anyttyText(context, en: 'Local cursor', zh: '本地光标'),
                          style: TextStyle(color: palette.text, fontSize: 13),
                        ),
                        subtitle: Text(
                          anyttyText(
                            context,
                            en: 'Draw the pointer locally and ask the host to hide its captured cursor.',
                            zh: '本地绘制指针，并请求主机隐藏采集到的光标。',
                          ),
                          style: TextStyle(color: palette.muted, fontSize: 10),
                        ),
                        value: _localCursorEnabled,
                        onChanged: (value) =>
                            refresh(() => _setLocalCursor(value)),
                      ),
                    ),
                    DesktopDisplayPicker(
                      displays: _state.displays,
                      selectedDisplayId: _streamSettings.displayId,
                      onSelected: (displayId) => refresh(() {
                        _streamSettings = _streamSettings.copyWith(
                          displayId: displayId,
                        );
                      }),
                    ),
                    const SizedBox(height: 8),
                    Text(
                      anyttyText(context, en: 'Stream quality', zh: '视频质量'),
                      style: TextStyle(
                        color: palette.muted,
                        fontSize: 11,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    const SizedBox(height: 8),
                    Wrap(
                      spacing: 8,
                      runSpacing: 6,
                      children: [
                        for (final option in const [
                          (width: 1280, height: 832),
                          (width: 1920, height: 1200),
                          (width: 2560, height: 1600),
                        ])
                          ChoiceChip(
                            label: Text('${option.width}px'),
                            selected: _streamSettings.width == option.width,
                            onSelected: (_) => refresh(() {
                              _streamSettings = _streamSettings.copyWith(
                                width: option.width,
                                height: option.height,
                              );
                            }),
                          ),
                      ],
                    ),
                    const SizedBox(height: 8),
                    Wrap(
                      spacing: 8,
                      runSpacing: 6,
                      children: [
                        for (final fps in const [30, 60])
                          ChoiceChip(
                            label: Text('$fps fps'),
                            selected: _streamSettings.fps == fps,
                            onSelected: (_) => refresh(() {
                              _streamSettings = _streamSettings.copyWith(
                                fps: fps,
                              );
                            }),
                          ),
                        for (final mbps in const [4, 6, 8, 16, 24, 30])
                          ChoiceChip(
                            label: Text('$mbps Mbps'),
                            selected:
                                _streamSettings.bitrateKbps == mbps * 1000,
                            onSelected: (_) => refresh(() {
                              _streamSettings = _streamSettings.copyWith(
                                bitrateKbps: mbps * 1000,
                              );
                            }),
                          ),
                      ],
                    ),
                    const SizedBox(height: 10),
                    Text(
                      anyttyText(context, en: 'Codec', zh: '编码'),
                      style: TextStyle(
                        color: palette.muted,
                        fontSize: 11,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    const SizedBox(height: 6),
                    SegmentedButton<DesktopVideoCodecPreference>(
                      segments: [
                        ButtonSegment(
                          value: DesktopVideoCodecPreference.auto,
                          icon: const Icon(
                            Icons.auto_awesome_rounded,
                            size: 16,
                          ),
                          label: Text(
                            anyttyText(
                              context,
                              en: 'Auto (H.265)',
                              zh: '自动（H.265）',
                            ),
                          ),
                        ),
                        ButtonSegment(
                          value: DesktopVideoCodecPreference.h264,
                          icon: const Icon(
                            Icons.video_settings_rounded,
                            size: 16,
                          ),
                          label: Text(
                            anyttyText(context, en: 'H.264', zh: 'H.264'),
                          ),
                        ),
                      ],
                      selected: {_streamSettings.codecPreference},
                      onSelectionChanged: (values) => refresh(() {
                        _streamSettings = _streamSettings.copyWith(
                          codecPreference: values.first,
                        );
                      }),
                    ),
                    const SizedBox(height: 4),
                    Text(
                      anyttyText(
                        context,
                        en: 'Auto negotiates H.265 when both sides support it and falls back to H.264. H.264 forces the compatibility path.',
                        zh: '自动模式在双方支持时优先 H.265，否则回退 H.264；选择 H.264 可强制兼容路径。',
                      ),
                      style: TextStyle(
                        color: palette.muted,
                        fontSize: 10,
                        height: 1.35,
                      ),
                    ),
                    const SizedBox(height: 8),
                    Text(
                      state.codec == null
                          ? state.stats.summary
                          : '${state.codec!.toUpperCase()} · ${state.stats.summary}',
                      style: TextStyle(color: palette.text, fontSize: 12),
                    ),
                    const SizedBox(height: 4),
                    Text(
                      'p95 frame ${state.stats.p95FrameIntervalMs ?? '—'} ms · '
                      'max ${state.stats.maxFrameIntervalMs ?? '—'} ms · '
                      'jank ${state.stats.jankFrames ?? '—'}',
                      style: TextStyle(
                        color: palette.muted,
                        fontFamily: 'JetBrainsMonoNerd',
                        fontSize: 10,
                      ),
                    ),
                    const SizedBox(height: 6),
                    Text(
                      anyttyText(
                        context,
                        en: 'The endpoint clamps the request and preserves the screen aspect. Applying reconnects the desktop; pinch to zoom locally and two-finger drag to pan.',
                        zh: '端点会限制请求范围并保持屏幕比例。应用后会重新连接桌面；可双指捏合缩放、双指拖动平移。',
                      ),
                      style: TextStyle(
                        color: palette.muted,
                        fontSize: 11,
                        height: 1.35,
                      ),
                    ),
                    const SizedBox(height: 12),
                    FilledButton.icon(
                      onPressed:
                          widget.transport is DesktopStreamSettingsTransport
                          ? () {
                              (widget.transport
                                      as DesktopStreamSettingsTransport)
                                  .setStreamSettings(_streamSettings);
                              Navigator.of(context).pop();
                              unawaited(
                                _controller.disconnect().then((_) {
                                  if (mounted) {
                                    unawaited(_controller.connect());
                                  }
                                }),
                              );
                            }
                          : null,
                      icon: const Icon(Icons.refresh_rounded, size: 18),
                      label: Text(
                        anyttyText(
                          context,
                          en: 'Apply and reconnect',
                          zh: '应用并重连',
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            );
          },
        );
      },
    );
    if (mounted) _videoFocus.requestFocus();
  }

  void _showChrome() {
    if (!mounted) return;
    if (!_chromeVisible) setState(() => _chromeVisible = true);
    _scheduleChromeHide();
  }

  void _scheduleChromeHide() {
    _chromeTimer?.cancel();
    _chromeTimer = Timer(const Duration(seconds: 3), () {
      if (mounted && _immersive && _chromeVisible) {
        setState(() => _chromeVisible = false);
      }
    });
  }

  void _toggleFullscreen() {
    final next = !_immersive;
    setState(() => _immersive = next);
    unawaited(
      SystemChrome.setEnabledSystemUIMode(
        next ? SystemUiMode.immersiveSticky : SystemUiMode.edgeToEdge,
      ),
    );
    if (!next) _videoFocus.requestFocus();
  }

  void _setOrientation(bool landscape) {
    if (_landscape == landscape) return;
    setState(() => _landscape = landscape);
    unawaited(
      SystemChrome.setPreferredOrientations(
        landscape ? _landscapeOrientations : _portraitOrientations,
      ),
    );
  }

  void _toggleOrientation() => _setOrientation(!_landscape);

  void _setFit(BoxFit fit) {
    if (_fit == fit) return;
    setState(() => _fit = fit);
  }

  void _setTouchMode(_DesktopTouchMode mode) {
    if (_touchMode == mode) return;
    _releasePointers();
    setState(() => _touchMode = mode);
    _syncNativePointerCapture();
    _videoFocus.requestFocus();
  }

  void _toggleTouchMode() {
    _setTouchMode(
      _touchMode == _DesktopTouchMode.direct
          ? _DesktopTouchMode.trackpad
          : _DesktopTouchMode.direct,
    );
  }

  void _disconnect() {
    _releasePointers();
    if (_immersive) {
      setState(() => _immersive = false);
      unawaited(SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge));
    }
    unawaited(_controller.disconnect());
  }

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final state = _state;
    final content = _immersive
        ? _buildImmersiveBody(context, palette, state)
        : _buildWindowedBody(context, palette, state);
    return PopScope(
      canPop: true,
      child: Scaffold(
        backgroundColor: _immersive ? Colors.black : palette.background,
        body: content,
      ),
    );
  }

  Widget _buildWindowedBody(
    BuildContext context,
    AnyttyPalette palette,
    DesktopSessionState state,
  ) {
    return SafeArea(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          _Header(
            title:
                widget.title ??
                anyttyText(context, en: 'Remote desktop', zh: '远程桌面'),
            state: state,
            onBack: () => Navigator.of(context).maybePop(),
            onToggleControl: _toggleControl,
            onToggleFullscreen: _toggleFullscreen,
            onToggleOrientation: _toggleOrientation,
            onSettings: _openDesktopSettings,
          ),
          Expanded(child: _buildVideoStack(context, palette, state)),
          _Toolbar(
            state: state,
            fit: _fit,
            touchMode: _touchMode,
            onKeyboard: _state.canControl ? _openKeyboard : null,
            onToggleControl: _toggleControl,
            onToggleTouchMode: _toggleTouchMode,
            onToggleFit: _toggleFit,
            onDisconnect: _disconnect,
          ),
        ],
      ),
    );
  }

  Widget _buildImmersiveBody(
    BuildContext context,
    AnyttyPalette palette,
    DesktopSessionState state,
  ) {
    return Stack(
      fit: StackFit.expand,
      children: [
        _buildVideoStack(context, palette, state),
        if (!_chromeVisible)
          Positioned(
            top: 0,
            left: 0,
            right: 0,
            height: 28,
            child: GestureDetector(
              key: const ValueKey('desktop-chrome-reveal'),
              behavior: HitTestBehavior.opaque,
              onTap: _showChrome,
              child: Align(
                alignment: Alignment.topCenter,
                child: Container(
                  margin: const EdgeInsets.only(top: 7),
                  width: 38,
                  height: 4,
                  decoration: BoxDecoration(
                    color: Colors.white.withValues(alpha: 0.55),
                    borderRadius: BorderRadius.circular(2),
                  ),
                ),
              ),
            ),
          ),
        Positioned(
          top: 0,
          left: 0,
          right: 0,
          child: IgnorePointer(
            ignoring: !_chromeVisible,
            child: AnimatedOpacity(
              opacity: _chromeVisible ? 1 : 0,
              duration: const Duration(milliseconds: 180),
              child: _ImmersiveBar(
                title:
                    widget.title ??
                    anyttyText(context, en: 'Remote desktop', zh: '远程桌面'),
                state: state,
                touchMode: _touchMode,
                onBack: () => Navigator.of(context).maybePop(),
                onToggleControl: _toggleControl,
                onToggleTouchMode: _toggleTouchMode,
                onToggleOrientation: _toggleOrientation,
                onSettings: _openDesktopSettings,
              ),
            ),
          ),
        ),
      ],
    );
  }

  Widget _buildLocalCursorOverlay() {
    final transport = widget.transport;
    final styleSource = transport is DesktopCursorStyleSource
        ? transport as DesktopCursorStyleSource
        : null;
    return Positioned.fill(
      child: IgnorePointer(
        child: ValueListenableBuilder<Offset?>(
          valueListenable: _localCursor,
          builder: (context, cursor, _) {
            if (cursor == null) return const SizedBox.shrink();
            if (styleSource == null) {
              return _cursorAt(cursor, null);
            }
            return ValueListenableBuilder<DesktopCursorStyle?>(
              valueListenable: styleSource.cursorStyle,
              builder: (context, style, _) => _cursorAt(cursor, style),
            );
          },
        ),
      ),
    );
  }

  Widget _cursorAt(Offset cursor, DesktopCursorStyle? style) {
    // Fall back to the previous glyph until the host sends its cursor
    // artwork. The host image already includes its own outline/shadow.
    final width = style?.width ?? 18.0;
    final height = style?.height ?? 18.0;
    final hotspotX = style?.hotspotX ?? width / 2;
    final hotspotY = style?.hotspotY ?? height / 2;
    final child = style == null
        ? Icon(
            Icons.near_me_rounded,
            size: 18,
            color: Colors.white.withValues(alpha: 0.95),
            shadows: const [Shadow(color: Colors.black87, blurRadius: 3)],
          )
        : Image.memory(
            style.image,
            width: width,
            height: height,
            filterQuality: FilterQuality.medium,
            gaplessPlayback: true,
          );
    return Stack(
      children: [
        Positioned(
          left: cursor.dx * _videoSize.width - hotspotX,
          top: cursor.dy * _videoSize.height - hotspotY,
          child: child,
        ),
      ],
    );
  }

  Widget _buildVideoStack(
    BuildContext context,
    AnyttyPalette palette,
    DesktopSessionState state,
  ) {
    return Stack(
      fit: StackFit.expand,
      children: [
        LayoutBuilder(
          builder: (context, constraints) {
            _videoViewport = constraints.biggest;
            return Focus(
              focusNode: _videoFocus,
              autofocus: true,
              onKeyEvent: _handleKeyEvent,
              child: ClipRect(
                child: Listener(
                  behavior: HitTestBehavior.opaque,
                  onPointerDown: _handlePointerDown,
                  onPointerMove: _handlePointerMove,
                  onPointerUp: _handlePointerUp,
                  onPointerCancel: _handlePointerCancel,
                  onPointerHover: _handlePointerHover,
                  onPointerSignal: _handlePointerSignal,
                  child: Transform(
                    alignment: Alignment.center,
                    transform: Matrix4.identity()
                      ..translateByDouble(_pan.dx, _pan.dy, 0, 1)
                      ..scaleByDouble(_zoom, _zoom, 1, 1),
                    child: FittedBox(
                      fit: _effectiveFit,
                      alignment: Alignment.center,
                      child: SizedBox(
                        width: _videoSize.width,
                        height: _videoSize.height,
                        child: Stack(
                          fit: StackFit.expand,
                          children: [
                            widget.transport.buildVideo(context),
                            if (_localCursorEnabled &&
                                !_nativePointerCapture &&
                                _state.isConnected &&
                                _state.canControl)
                              _buildLocalCursorOverlay(),
                          ],
                        ),
                      ),
                    ),
                  ),
                ),
              ),
            );
          },
        ),
        if (state.isBusy)
          _CenteredSurface(
            palette: palette,
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                const CircularProgressIndicator(),
                const SizedBox(height: 16),
                Text(
                  state.phase == DesktopSessionPhase.reconnecting
                      ? anyttyText(context, en: 'Reconnecting…', zh: '正在重连…')
                      : anyttyText(
                          context,
                          en: 'Connecting to desktop…',
                          zh: '正在连接桌面…',
                        ),
                  style: TextStyle(color: palette.muted),
                ),
              ],
            ),
          ),
        if (state.phase == DesktopSessionPhase.failed)
          _CenteredSurface(
            palette: palette,
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(
                  Icons.warning_amber_rounded,
                  color: palette.warning,
                  size: 32,
                ),
                const SizedBox(height: 12),
                Text(
                  state.error ??
                      anyttyText(
                        context,
                        en: 'The desktop session failed.',
                        zh: '桌面会话失败。',
                      ),
                  textAlign: TextAlign.center,
                  style: TextStyle(color: palette.text),
                ),
                const SizedBox(height: 16),
                FilledButton.icon(
                  onPressed: () => unawaited(_controller.connect()),
                  icon: const Icon(Icons.refresh_rounded, size: 18),
                  label: Text(anyttyText(context, en: 'Retry', zh: '重试')),
                ),
              ],
            ),
          ),
        if (state.phase == DesktopSessionPhase.closed)
          _CenteredSurface(
            palette: palette,
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  anyttyText(context, en: 'Session closed.', zh: '会话已关闭。'),
                  style: TextStyle(color: palette.text),
                ),
                const SizedBox(height: 16),
                OutlinedButton.icon(
                  onPressed: () => unawaited(_controller.connect()),
                  icon: const Icon(Icons.refresh_rounded, size: 18),
                  label: Text(anyttyText(context, en: 'Reconnect', zh: '重新连接')),
                ),
              ],
            ),
          ),
        if (state.isConnected && !state.isBusy)
          Positioned(
            top: 10,
            left: 10,
            child: _TouchModeBadge(mode: _touchMode, onTap: _toggleTouchMode),
          ),
        if (_debugOverlay && state.isConnected)
          Positioned(
            top: _chromeVisible ? 78 : 10,
            right: 10,
            child: ValueListenableBuilder<DesktopSessionState>(
              valueListenable: widget.transport.state,
              builder: (context, liveState, _) => IgnorePointer(
                child: _DesktopDebugOverlay(
                  stats: liveState.stats,
                  codec: liveState.codec,
                ),
              ),
            ),
          ),
        if (_zoom > 1.01)
          Positioned(
            left: 16,
            bottom: 16,
            child: _ZoomBadge(zoom: _zoom, onTap: _resetZoom),
          ),
        if (state.isConnected && state.canControl)
          Positioned(
            right: 16,
            bottom: 16,
            child: _AuxButtons(
              palette: palette,
              onLeftDown: () => _auxDown(DesktopPointerButton.left),
              onLeftUp: () => _auxUp(DesktopPointerButton.left),
              onRightDown: () => _auxDown(DesktopPointerButton.right),
              onRightUp: () => _auxUp(DesktopPointerButton.right),
            ),
          ),
      ],
    );
  }
}

final class _Header extends StatelessWidget {
  const _Header({
    required this.title,
    required this.state,
    required this.onBack,
    required this.onToggleControl,
    required this.onToggleFullscreen,
    required this.onToggleOrientation,
    required this.onSettings,
  });

  final String title;
  final DesktopSessionState state;
  final VoidCallback onBack;
  final VoidCallback onToggleControl;
  final VoidCallback onToggleFullscreen;
  final VoidCallback onToggleOrientation;
  final VoidCallback onSettings;

  String _phaseLabel(BuildContext context) => switch (state.phase) {
    DesktopSessionPhase.idle => anyttyText(context, en: 'Ready', zh: '就绪'),
    DesktopSessionPhase.connecting => anyttyText(
      context,
      en: 'Connecting',
      zh: '连接中',
    ),
    DesktopSessionPhase.connected => anyttyText(
      context,
      en: 'Connected',
      zh: '已连接',
    ),
    DesktopSessionPhase.reconnecting => anyttyText(
      context,
      en: 'Reconnecting',
      zh: '重连中',
    ),
    DesktopSessionPhase.failed => anyttyText(context, en: 'Failed', zh: '失败'),
    DesktopSessionPhase.closed => anyttyText(context, en: 'Closed', zh: '已关闭'),
  };

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final phaseColor = switch (state.phase) {
      DesktopSessionPhase.connected => palette.success,
      DesktopSessionPhase.failed => palette.danger,
      DesktopSessionPhase.connecting ||
      DesktopSessionPhase.reconnecting => palette.warning,
      _ => palette.muted,
    };
    return Container(
      padding: const EdgeInsets.fromLTRB(4, 4, 12, 4),
      color: palette.surface,
      child: Row(
        children: [
          IconButton(
            tooltip: anyttyText(context, en: 'Back', zh: '返回'),
            onPressed: onBack,
            icon: const Icon(Icons.chevron_left_rounded),
          ),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: palette.text,
                    fontSize: 16,
                    fontWeight: FontWeight.w600,
                  ),
                ),
                Row(
                  children: [
                    Container(
                      width: 7,
                      height: 7,
                      decoration: BoxDecoration(
                        color: phaseColor,
                        shape: BoxShape.circle,
                      ),
                    ),
                    const SizedBox(width: 6),
                    Flexible(
                      child: Text(
                        _phaseLabel(context),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(color: palette.muted, fontSize: 11),
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),
          const SizedBox(width: 8),
          _ControlModeButton(state: state, onPressed: onToggleControl),
          const SizedBox(width: 2),
          IconButton(
            key: const ValueKey('desktop-settings'),
            tooltip: anyttyText(context, en: 'Desktop settings', zh: '桌面设置'),
            onPressed: onSettings,
            icon: const Icon(Icons.tune_rounded, size: 21),
            padding: EdgeInsets.zero,
            constraints: const BoxConstraints(minWidth: 40, minHeight: 40),
          ),
          const SizedBox(width: 2),
          IconButton(
            key: const ValueKey('desktop-orientation'),
            tooltip: anyttyText(context, en: 'Rotate', zh: '旋转屏幕'),
            onPressed: onToggleOrientation,
            icon: const Icon(Icons.screen_rotation_rounded, size: 21),
            padding: EdgeInsets.zero,
            constraints: const BoxConstraints(minWidth: 40, minHeight: 40),
          ),
          const SizedBox(width: 2),
          IconButton(
            key: const ValueKey('desktop-fullscreen'),
            tooltip: anyttyText(context, en: 'Fullscreen', zh: '全屏'),
            onPressed: onToggleFullscreen,
            icon: const Icon(Icons.fullscreen_rounded, size: 22),
            padding: EdgeInsets.zero,
            constraints: const BoxConstraints(minWidth: 40, minHeight: 40),
          ),
        ],
      ),
    );
  }
}

final class _ControlModeButton extends StatelessWidget {
  const _ControlModeButton({required this.state, required this.onPressed});

  final DesktopSessionState state;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final control = state.controlMode == DesktopControlMode.control;
    return OutlinedButton.icon(
      onPressed: state.isConnected ? onPressed : null,
      icon: Icon(
        control ? Icons.mouse_rounded : Icons.visibility_rounded,
        size: 16,
      ),
      label: Text(
        control
            ? anyttyText(context, en: 'Control', zh: '控制')
            : anyttyText(context, en: 'View only', zh: '仅查看'),
        style: const TextStyle(fontSize: 12),
      ),
      style: OutlinedButton.styleFrom(
        foregroundColor: control ? palette.accent : palette.warning,
        side: BorderSide(color: palette.border),
        padding: const EdgeInsets.symmetric(horizontal: 10),
        minimumSize: const Size(0, 32),
      ),
    );
  }
}

final class _Toolbar extends StatelessWidget {
  const _Toolbar({
    required this.state,
    required this.fit,
    required this.touchMode,
    required this.onKeyboard,
    required this.onToggleControl,
    required this.onToggleTouchMode,
    required this.onToggleFit,
    required this.onDisconnect,
  });

  final DesktopSessionState state;
  final BoxFit fit;
  final _DesktopTouchMode touchMode;
  final Future<void> Function()? onKeyboard;
  final VoidCallback onToggleControl;
  final VoidCallback onToggleTouchMode;
  final VoidCallback onToggleFit;
  final VoidCallback onDisconnect;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    return Container(
      color: palette.surface,
      padding: const EdgeInsets.fromLTRB(12, 6, 8, 6),
      child: Row(
        children: [
          Expanded(
            child: Text(
              state.isConnected ? state.stats.summary : state.phase.name,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(color: palette.muted, fontSize: 10),
            ),
          ),
          IconButton(
            tooltip: anyttyText(context, en: 'Keyboard', zh: '键盘'),
            onPressed: onKeyboard == null
                ? null
                : () => unawaited(onKeyboard!()),
            icon: const Icon(Icons.keyboard_rounded, size: 20),
          ),
          IconButton(
            key: const ValueKey('desktop-touch-mode'),
            tooltip: touchMode == _DesktopTouchMode.direct
                ? anyttyText(
                    context,
                    en: 'Absolute mouse (tap position)',
                    zh: '绝对鼠标（点按定位）',
                  )
                : anyttyText(
                    context,
                    en: 'Trackpad (relative movement)',
                    zh: '触控板（相对移动）',
                  ),
            onPressed: onToggleTouchMode,
            icon: Icon(
              touchMode == _DesktopTouchMode.direct
                  ? Icons.touch_app_rounded
                  : Icons.swipe_rounded,
              size: 20,
            ),
          ),
          IconButton(
            tooltip: anyttyText(context, en: 'Control mode', zh: '控制模式'),
            onPressed: onToggleControl,
            icon: Icon(
              state.controlMode == DesktopControlMode.control
                  ? Icons.mouse_rounded
                  : Icons.visibility_rounded,
              size: 20,
            ),
          ),
          IconButton(
            tooltip: anyttyText(context, en: 'Fit or crop', zh: '适应或裁切'),
            onPressed: onToggleFit,
            icon: Icon(
              fit == BoxFit.contain
                  ? Icons.fit_screen_rounded
                  : Icons.crop_rounded,
              size: 20,
            ),
          ),
          IconButton(
            tooltip: anyttyText(context, en: 'Disconnect', zh: '断开'),
            onPressed: onDisconnect,
            icon: const Icon(Icons.logout_rounded, size: 20),
          ),
        ],
      ),
    );
  }
}

final class _ImmersiveBar extends StatelessWidget {
  const _ImmersiveBar({
    required this.title,
    required this.state,
    required this.touchMode,
    required this.onBack,
    required this.onToggleControl,
    required this.onToggleTouchMode,
    required this.onToggleOrientation,
    required this.onSettings,
  });

  final String title;
  final DesktopSessionState state;
  final _DesktopTouchMode touchMode;
  final VoidCallback onBack;
  final VoidCallback onToggleControl;
  final VoidCallback onToggleTouchMode;
  final VoidCallback onToggleOrientation;
  final VoidCallback onSettings;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.black.withValues(alpha: 0.62),
      child: SafeArea(
        bottom: false,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(4, 2, 4, 2),
          child: Row(
            children: [
              IconButton(
                tooltip: anyttyText(context, en: 'Back', zh: '返回'),
                onPressed: onBack,
                icon: const Icon(
                  Icons.chevron_left_rounded,
                  color: Colors.white,
                ),
              ),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(
                      title,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        color: Colors.white,
                        fontSize: 14,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    Text(
                      state.isConnected
                          ? state.stats.summary
                          : state.phase.name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: Colors.white.withValues(alpha: 0.7),
                        fontSize: 10,
                      ),
                    ),
                  ],
                ),
              ),
              IconButton(
                key: const ValueKey('desktop-touch-mode'),
                tooltip: touchMode == _DesktopTouchMode.direct
                    ? anyttyText(
                        context,
                        en: 'Absolute mouse (tap position)',
                        zh: '绝对鼠标（点按定位）',
                      )
                    : anyttyText(
                        context,
                        en: 'Trackpad (relative movement)',
                        zh: '触控板（相对移动）',
                      ),
                onPressed: onToggleTouchMode,
                icon: Icon(
                  touchMode == _DesktopTouchMode.direct
                      ? Icons.touch_app_rounded
                      : Icons.swipe_rounded,
                  color: Colors.white,
                  size: 20,
                ),
              ),
              _ControlModeButton(state: state, onPressed: onToggleControl),
              IconButton(
                key: const ValueKey('desktop-settings'),
                tooltip: anyttyText(
                  context,
                  en: 'Desktop settings',
                  zh: '桌面设置',
                ),
                onPressed: onSettings,
                icon: const Icon(
                  Icons.tune_rounded,
                  color: Colors.white,
                  size: 20,
                ),
              ),
              IconButton(
                key: const ValueKey('desktop-orientation'),
                tooltip: anyttyText(context, en: 'Rotate', zh: '旋转屏幕'),
                onPressed: onToggleOrientation,
                icon: const Icon(
                  Icons.screen_rotation_rounded,
                  color: Colors.white,
                  size: 20,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

final class _DesktopDebugOverlay extends StatelessWidget {
  const _DesktopDebugOverlay({required this.stats, this.codec});

  final DesktopSessionStats stats;
  final String? codec;

  String _ms(int? value) => value == null || value < 0 ? '—' : '$value';

  /// Keep codec time separate from total decode. The delta is release and
  /// platform handoff; collapsing them previously hid an 8 ms output-poll
  /// regression that only appeared in the total.
  String get _decodeLabel {
    final total = _ms(stats.decodeMs);
    final codec = _ms(stats.codecDecodeMs);
    if (codec == '—' || codec == total) return 'dec ${total}ms';
    return 'dec ${total}ms (codec ${codec}ms)';
  }

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 7),
      decoration: BoxDecoration(
        color: Colors.black.withValues(alpha: 0.62),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: Colors.white.withValues(alpha: 0.12)),
      ),
      child: DefaultTextStyle(
        style: const TextStyle(
          color: Colors.white,
          fontFamily: 'JetBrainsMonoNerd',
          fontSize: 9,
          height: 1.45,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(
              '${(stats.codecName?.isNotEmpty ?? false) ? stats.codecName : codec?.toUpperCase() ?? '—'}  '
              'enc ${_ms(stats.hostEncodeMs)}ms  '
              'buf ${_ms(stats.bufferFrames)}f/${_ms(stats.bufferMs)}ms '
              '(j${_ms(stats.jitterDepth)} d${_ms(stats.decoderQueueDepth)} '
              'p${_ms(stats.presentationDepth)})',
            ),
            Text(
              'net cap ${_ms(stats.netCaptureMs)} enc ${_ms(stats.netEncodeMs)} '
              'rtt ${_ms(stats.netRttMs)}ms',
            ),
            Text(
              'loss ${((stats.packetLossTenths ?? 0) / 10).toStringAsFixed(1)}%  '
              'nack ${_ms(stats.nackCount)}  fec ${_ms(stats.fecRecovered)}  '
              'jit ${_ms(stats.jitterMs)}ms  '
              'dropIn ${_ms(stats.decoderInputDrops)} '
              'eng ${_ms(stats.engineVideoDrops)} '
              'jdrop ${_ms(stats.jitterDrops)}',
            ),
            Text(
              stats.isIdleResidual
                  ? 'idle residual  ${stats.fpsLabel}  '
                        '$_decodeLabel  '
                        'kf ${_ms(stats.keyframeCount)}/'
                        '${_ms(stats.lastKeyframeAgeMs)}ms'
                  : '$_decodeLabel  '
                        'iv p95 ${_ms(stats.p95FrameIntervalMs)} '
                        'max ${_ms(stats.maxFrameIntervalMs)} '
                        'jank ${_ms(stats.jankFrames)} '
                        'late ${_ms(stats.lateDrops)}  '
                        'kf ${_ms(stats.keyframeCount)}/'
                        '${_ms(stats.lastKeyframeAgeMs)}ms',
            ),
            Text(
              '${stats.isIdleResidual ? 'idle · ' : ''}'
              '${stats.sourceFpsLabel}  ${stats.fpsLabel}  '
              '${stats.bitrateLabel}',
            ),
          ],
        ),
      ),
    );
  }
}

final class _ZoomBadge extends StatelessWidget {
  const _ZoomBadge({required this.zoom, required this.onTap});

  final double zoom;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.black.withValues(alpha: 0.58),
      borderRadius: BorderRadius.circular(18),
      child: InkWell(
        key: const ValueKey('desktop-zoom-reset'),
        borderRadius: BorderRadius.circular(18),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 7),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Icon(
                Icons.zoom_out_map_rounded,
                size: 15,
                color: Colors.white,
              ),
              const SizedBox(width: 5),
              Text(
                '${zoom.toStringAsFixed(1)}×',
                style: const TextStyle(
                  color: Colors.white,
                  fontSize: 11,
                  fontWeight: FontWeight.w600,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

final class _TouchModeBadge extends StatelessWidget {
  const _TouchModeBadge({required this.mode, required this.onTap});

  final _DesktopTouchMode mode;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final direct = mode == _DesktopTouchMode.direct;
    return Material(
      color: Colors.black.withValues(alpha: 0.58),
      borderRadius: BorderRadius.circular(18),
      child: InkWell(
        key: const ValueKey('desktop-touch-mode-badge'),
        borderRadius: BorderRadius.circular(18),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 7),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(
                direct ? Icons.touch_app_rounded : Icons.swipe_rounded,
                size: 16,
                color: Colors.white,
              ),
              const SizedBox(width: 6),
              Text(
                direct
                    ? anyttyText(context, en: 'Absolute', zh: '绝对鼠标')
                    : anyttyText(context, en: 'Smart', zh: '智能鼠标'),
                style: const TextStyle(
                  color: Colors.white,
                  fontSize: 11,
                  fontWeight: FontWeight.w600,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

final class _AuxButtons extends StatelessWidget {
  const _AuxButtons({
    required this.palette,
    required this.onLeftDown,
    required this.onLeftUp,
    required this.onRightDown,
    required this.onRightUp,
  });

  final AnyttyPalette palette;
  final VoidCallback onLeftDown;
  final VoidCallback onLeftUp;
  final VoidCallback onRightDown;
  final VoidCallback onRightUp;

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        _AuxButton(
          key: const ValueKey('desktop-aux-left'),
          label: 'L',
          semanticLabel: anyttyText(context, en: 'Left click', zh: '左键'),
          palette: palette,
          onDown: onLeftDown,
          onUp: onLeftUp,
        ),
        const SizedBox(width: 10),
        _AuxButton(
          key: const ValueKey('desktop-aux-right'),
          label: 'R',
          semanticLabel: anyttyText(context, en: 'Right click', zh: '右键'),
          palette: palette,
          onDown: onRightDown,
          onUp: onRightUp,
        ),
      ],
    );
  }
}

final class _AuxButton extends StatelessWidget {
  const _AuxButton({
    super.key,
    required this.label,
    required this.semanticLabel,
    required this.palette,
    required this.onDown,
    required this.onUp,
  });

  final String label;
  final String semanticLabel;
  final AnyttyPalette palette;
  final VoidCallback onDown;
  final VoidCallback onUp;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      button: true,
      label: semanticLabel,
      child: Listener(
        behavior: HitTestBehavior.opaque,
        onPointerDown: (_) => onDown(),
        onPointerUp: (_) => onUp(),
        onPointerCancel: (_) => onUp(),
        child: Material(
          color: palette.surface.withValues(alpha: 0.78),
          elevation: 4,
          shape: const CircleBorder(),
          child: SizedBox(
            width: 54,
            height: 54,
            child: Center(
              child: Text(
                label,
                style: TextStyle(
                  color: palette.text,
                  fontSize: 18,
                  fontWeight: FontWeight.w700,
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

final class _CenteredSurface extends StatelessWidget {
  const _CenteredSurface({required this.palette, required this.child});

  final AnyttyPalette palette;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return ColoredBox(
      color: palette.background.withValues(alpha: 0.82),
      child: Center(
        child: Padding(padding: const EdgeInsets.all(24), child: child),
      ),
    );
  }
}
