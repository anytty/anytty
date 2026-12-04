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
import 'interaction/desktop_anchor_puck.dart';
import 'interaction/desktop_context_panel.dart';
import 'interaction/desktop_interaction_layout.dart';
import 'interaction/desktop_interaction_style.dart';
import 'interaction/desktop_interaction_types.dart';
import 'interaction/desktop_petal_ring.dart';
import 'interaction/desktop_pointer_engine.dart';
import 'interaction/desktop_gamepad.dart';
import 'interaction/desktop_quick_controls.dart';
import 'interaction/desktop_remote_gestures.dart';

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
    this.petalActionRegistry,
    this.onPetalAction,
  });

  final DesktopTransport transport;
  final String? title;
  final bool autoConnect;

  /// Optional extension point for future shortcut/script petals. Returned
  /// actions are appended after the five primary petals.
  final DesktopPetalActionRegistry? petalActionRegistry;

  /// Handler invoked for custom petals returned by [petalActionRegistry].
  final ValueChanged<DesktopPetalAction>? onPetalAction;

  @override
  State<DesktopSessionScreen> createState() => _DesktopSessionScreenState();
}

final class _DesktopSessionScreenState extends State<DesktopSessionScreen>
    with WidgetsBindingObserver {
  late final DesktopSessionController _controller;
  late final DesktopPointerEngine _pointerEngine;
  final FocusNode _videoFocus = FocusNode(debugLabel: 'desktop-video');
  final Map<int, DesktopPointerButton> _mouseButtons =
      <int, DesktopPointerButton>{};
  final Map<int, Offset> _mousePositions = <int, Offset>{};

  BoxFit _fit = BoxFit.contain;
  Size _videoViewport = Size.zero;
  bool _immersive = true;
  bool _debugOverlay = false;
  bool _quickControlsOpen = false;
  bool _gamepadOpen = false;
  DesktopGamepadLayout _gamepadLayout = DesktopGamepadLayout.defaults;
  final DesktopGamepadLayoutStore _gamepadLayoutStore =
      DesktopGamepadLayoutStore();
  final Set<int> _gamepadKeysDown = <int>{};
  Timer? _gamepadSaveTimer;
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
  bool _landscape = true;
  DesktopTouchMode _touchMode = DesktopTouchMode.trackpad;
  DesktopStreamSettings _streamSettings = const DesktopStreamSettings();
  List<int> _supportedFrameRates = const [30, 60, 90, 120];

  double _zoom = 1.0;
  Offset _pan = Offset.zero;
  double _zoomStartScale = 1.0;
  Offset _zoomStartPan = Offset.zero;
  Offset _zoomStartFocal = Offset.zero;

  /// Video-surface touches that are currently down. The anchor hold needs to
  /// take over fingers that were already on the video when it engaged.
  final Map<int, Offset> _activeTouchPointers = <int, Offset>{};

  /// Touch pointers owned by the temporary local viewport while the anchor is
  /// held. They never reach the pointer engine or the remote host.
  final Map<int, Offset> _localViewPointers = <int, Offset>{};
  double _localViewStartZoom = 1.0;
  Offset _localViewStartPan = Offset.zero;
  Offset _localViewStartFocal = Offset.zero;
  double _localViewStartDistance = 0;

  DesktopRemoteOsProfile _remoteOsProfile = DesktopRemoteOsProfile.macOS;
  DesktopAnchorBehavior _anchorBehavior = DesktopAnchorBehavior.freezeCursor;
  bool _naturalScroll = true;
  bool _threeFingerDrag = false;
  bool _dragLock = false;
  bool _anchorLocked = false;
  bool _anchorHoldsLeft = false;
  bool _petalsOpen = false;
  Offset? _anchorPosition;
  DesktopContextTab? _contextTab;
  Timer? _toastTimer;
  String? _toast;
  bool _threeFingerCanceledNoticeShown = false;

  DesktopSessionState get _state => _controller.state;
  DesktopSessionState? _lastNotifiedState;

  DesktopInteractionLayout get _interactionLayout => DesktopInteractionLayout(
    viewport: _videoViewport,
    videoSize: _videoSize,
    fit: _effectiveFit,
  );

  Offset get _cursor => _pointerEngine.cursor;

  DesktopPointerEngineConfig get _engineConfig => DesktopPointerEngineConfig(
    mode: _touchMode,
    naturalScroll: _naturalScroll,
    threeFingerDrag: _threeFingerDrag,
    dragLock: _dragLock,
  );

  BoxFit get _effectiveFit => _immersive ? BoxFit.contain : _fit;

  static const _landscapeOrientations = [
    DeviceOrientation.landscapeLeft,
    DeviceOrientation.landscapeRight,
  ];
  static const _portraitOrientations = [DeviceOrientation.portraitUp];

  Future<void> _loadSupportedFrameRates(DesktopTransport transport) async {
    if (transport is! DesktopFrameRateCapabilities) return;
    try {
      final rates = await (transport as DesktopFrameRateCapabilities)
          .supportedFrameRates();
      if (!mounted || rates.isEmpty) return;
      final normalized = rates.where((rate) => rate >= 30).toSet().toList()
        ..sort();
      if (normalized.isEmpty) return;
      setState(() {
        _supportedFrameRates = normalized;
        if (!_supportedFrameRates.contains(_streamSettings.fps)) {
          _streamSettings = _streamSettings.copyWith(
            fps: _supportedFrameRates.last,
          );
        }
      });
    } catch (_) {
      // Keep the conservative defaults when the bridge predates the query.
    }
  }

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
    unawaited(_loadGamepadLayout());
    final transport = widget.transport;
    unawaited(_loadSupportedFrameRates(transport));
    if (transport is DesktopStreamSettingsTransport) {
      // The transport owns the initial offer settings; the screen only holds
      // the editable copy. Keep them in sync before the first offer.
      (transport as DesktopStreamSettingsTransport).setStreamSettings(
        _streamSettings,
      );
    }
    _controller = DesktopSessionController(transport)..addListener(_onState);
    _pointerEngine = DesktopPointerEngine(
      config: _engineConfig,
      surface: () => _interactionLayout.pointerSurface(zoom: _zoom, pan: _pan),
      onPointer: _forwardPointer,
      onWheel: _forwardWheel,
      onCursor: _onEngineCursor,
      onScaleStart: (scale, focalPoint) {
        _zoomStartScale = _zoom;
        _zoomStartPan = _pan;
        _zoomStartFocal = focalPoint;
      },
      onScaleUpdate: _onEngineScale,
      onTrackpad: _onTrackpad,
      onThreeFingerSwipe: _onThreeFingerSwipe,
      onThreeFingerCanceled: _onThreeFingerCanceled,
    );
    if (widget.autoConnect) {
      unawaited(_controller.connect());
    }
  }

  void _forwardPointer(DesktopPointerEvent event) {
    _sendPointerAt(
      event.position,
      down: event.down,
      move: event.move,
      button: event.button,
      clickCount: event.clickCount,
    );
  }

  void _forwardWheel(DesktopWheelEvent event) {
    if (!_state.canControl) return;
    unawaited(_controller.sendInput(event));
  }

  void _onEngineCursor(Offset position) {
    if (!mounted) return;
    _localCursor.value = position;
  }

  void _onEngineScale(double scale, Offset focalPoint) {
    if (!mounted || _touchMode != DesktopTouchMode.direct) return;
    setState(() {
      _zoom = (_zoomStartScale * scale).clamp(1.0, 5.0).toDouble();
      _pan = _clampPan(_zoomStartPan + (focalPoint - _zoomStartFocal));
    });
  }

  bool get _localViewActive => _localViewPointers.isNotEmpty;

  /// While the anchor is held, touches on the video are owned by a temporary
  /// local viewport. This keeps local pan/zoom available in trackpad mode,
  /// where two fingers normally go to the remote application.
  bool get _localViewCapturesTouch => _anchorLocked || _localViewActive;

  void _beginLocalViewFromActivePointers() {
    _localViewPointers
      ..clear()
      ..addAll(_activeTouchPointers);
    _resetLocalViewOrigin();
  }

  void _resetLocalViewOrigin() {
    _localViewStartZoom = _zoom;
    _localViewStartPan = _pan;
    final points = _localViewPointers.values.toList(growable: false);
    if (points.isEmpty) {
      _localViewStartFocal = Offset.zero;
      _localViewStartDistance = 0;
      return;
    }
    if (points.length == 1) {
      _localViewStartFocal = points.first;
      _localViewStartDistance = 0;
      return;
    }
    final first = points[0];
    final second = points[1];
    _localViewStartFocal = (first + second) / 2;
    _localViewStartDistance = (first - second).distance;
  }

  void _updateLocalView() {
    final points = _localViewPointers.values.take(2).toList(growable: false);
    if (points.isEmpty) return;
    if (points.length == 1) {
      final focal = points.first;
      setState(() {
        _pan = _clampPan(_localViewStartPan + focal - _localViewStartFocal);
      });
      return;
    }
    final first = points[0];
    final second = points[1];
    final midpoint = (first + second) / 2;
    final distance = (first - second).distance;
    final scale = _localViewStartDistance <= 0
        ? 1.0
        : distance / _localViewStartDistance;
    final nextZoom = (_localViewStartZoom * scale).clamp(1.0, 5.0).toDouble();
    setState(() {
      _zoom = nextZoom;
      _pan = _clampPan(_localViewStartPan + midpoint - _localViewStartFocal);
    });
  }

  double _dockSwipeProgress = 0;
  DesktopDockSwipeAxis? _dockSwipeAxis;

  void _onTrackpad(DesktopTrackpadEvent event) {
    if (!_state.canControl) return;
    if (event.gesture == DesktopTrackpadGesture.dockSwipe) {
      if (event.phase == DesktopTrackpadPhase.began) {
        _dockSwipeProgress = event.progress;
        _dockSwipeAxis = event.axis;
      } else if (event.phase == DesktopTrackpadPhase.changed) {
        _dockSwipeProgress += event.progress;
      } else if (event.phase == DesktopTrackpadPhase.ended ||
          event.phase == DesktopTrackpadPhase.cancelled) {
        final axis = event.axis ?? _dockSwipeAxis;
        final progress = _dockSwipeProgress;
        _dockSwipeProgress = 0;
        _dockSwipeAxis = null;
        if (_remoteOsProfile != DesktopRemoteOsProfile.macOS) {
          if (axis == DesktopDockSwipeAxis.vertical && progress.abs() > 0.35) {
            final swipe = progress > 0
                ? DesktopThreeFingerSwipe.up
                : DesktopThreeFingerSwipe.down;
            final shortcut = desktopThreeFingerShortcut(
              _remoteOsProfile,
              swipe,
            );
            if (shortcut != null) {
              unawaited(_sendRemoteShortcut(shortcut));
            }
          }
          return;
        }
      }
      if (_remoteOsProfile != DesktopRemoteOsProfile.macOS) return;
    }
    if (_remoteOsProfile != DesktopRemoteOsProfile.macOS &&
        event.gesture != DesktopTrackpadGesture.scroll) {
      return;
    }
    unawaited(_controller.sendInput(event));
  }

  void _onThreeFingerSwipe(DesktopThreeFingerSwipe swipe) {
    if (!_state.canControl || _touchMode != DesktopTouchMode.trackpad) return;
    final shortcut = desktopThreeFingerShortcut(_remoteOsProfile, swipe);
    if (shortcut == null) return;
    unawaited(HapticFeedback.lightImpact());
    unawaited(_sendRemoteShortcut(shortcut));
  }

  void _onThreeFingerCanceled() {
    if (!mounted ||
        !_state.canControl ||
        _touchMode != DesktopTouchMode.trackpad) {
      return;
    }
    if (_threeFingerCanceledNoticeShown) return;
    _threeFingerCanceledNoticeShown = true;
    _showToast(
      anyttyText(
        context,
        en: 'Three-finger gesture was intercepted. On Xiaomi, turn off Slide 3 fingers down in Gesture shortcuts.',
        zh: '三指手势被系统拦截。小米请到 设置 > 更多设置 > 快捷手势 > 截屏 关闭“三指下滑”。',
      ),
    );
  }

  Future<void> _sendRemoteShortcut(DesktopRemoteShortcut shortcut) async {
    if (!_state.canControl) return;
    final pressed = <int>{};
    try {
      for (final modifier in shortcut.modifiers) {
        pressed.add(modifier);
        await _controller.sendInput(
          DesktopKeyEvent(keyCode: modifier, down: true),
        );
      }
      await _controller.sendInput(
        DesktopKeyEvent(keyCode: shortcut.keyCode, down: true),
      );
      await _controller.sendInput(
        DesktopKeyEvent(keyCode: shortcut.keyCode, down: false),
      );
    } finally {
      for (final modifier in pressed.toList().reversed) {
        try {
          await _controller.sendInput(
            DesktopKeyEvent(keyCode: modifier, down: false),
          );
        } catch (_) {
          // The transport may already be gone; do not leave the remaining
          // modifiers pressed because one release failed.
        }
      }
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
      if (_gamepadKeysDown.isNotEmpty) _releaseGamepadKeys();
      _gamepadOpen = false;
      _cursorModeSent = false;
      _cursorModeAttempts = 0;
      _cursorModeTimer?.cancel();
      _cursorModeTimer = null;
      _localCursor.value = null;
      _pointerEngine.releaseAll();
      _activeTouchPointers.clear();
      _localViewPointers.clear();
      _anchorLocked = false;
      _anchorHoldsLeft = false;
      _petalsOpen = false;
      _contextTab = null;
      _threeFingerCanceledNoticeShown = false;
    } else if (state.canControl && !_cursorModeSent) {
      unawaited(_sendLocalCursorMode());
    }
    if (previous != null && previous.canControl && !state.canControl) {
      _releaseGamepadKeys();
      _pointerEngine.releaseAll();
      _activeTouchPointers.clear();
      _localViewPointers.clear();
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
        _touchMode == DesktopTouchMode.trackpad;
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
    _releaseGamepadKeys();
    _flushGamepadLayout();
    WidgetsBinding.instance.removeObserver(this);
    final transport = widget.transport;
    if (transport is DesktopPointerCapture) {
      unawaited(
        (transport as DesktopPointerCapture).setPointerCapture(enabled: false),
      );
    }
    _pointerEngine.dispose();
    _toastTimer?.cancel();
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

  Offset _clampPan(Offset value) {
    if (_videoViewport.isEmpty) return Offset.zero;
    final fitted = applyBoxFit(_effectiveFit, _videoSize, _videoViewport);
    final scaledWidth = fitted.destination.width * _zoom;
    final scaledHeight = fitted.destination.height * _zoom;
    final maxX = math.max(0.0, (scaledWidth - _videoViewport.width) / 2);
    final maxY = math.max(0.0, (scaledHeight - _videoViewport.height) / 2);
    return Offset(
      value.dx.clamp(-maxX, maxX).toDouble(),
      value.dy.clamp(-maxY, maxY).toDouble(),
    );
  }

  void _resetZoom() {
    if (_zoom == 1.0 && _pan == Offset.zero) return;
    setState(() {
      _zoom = 1.0;
      _pan = Offset.zero;
    });
  }

  void _sendPointerAt(
    Offset position, {
    required bool down,
    required bool move,
    required DesktopPointerButton button,
    int clickCount = 1,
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
      clickCount: clickCount,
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

  Offset? _normalizedAt(Offset local) => _interactionLayout
      .pointerSurface(zoom: _zoom, pan: _pan)
      .toNormalized(local);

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
      final position = _normalizedAt(event.localPosition);
      if (position == null) return;
      _sendPointerAt(position, down: true, move: false, button: button);
      return;
    }
    if (event.kind != PointerDeviceKind.touch) return;
    _activeTouchPointers[event.pointer] = event.localPosition;
    if (_localViewCapturesTouch) {
      _localViewPointers[event.pointer] = event.localPosition;
      _resetLocalViewOrigin();
      return;
    }
    _pointerEngine.pointerDown(
      event.pointer,
      event.localPosition,
      timeStamp: event.timeStamp,
    );
  }

  void _handlePointerMove(PointerMoveEvent event) {
    if (_isMouseLike(event)) {
      if (_nativePointerCapture) return;
      final button =
          _mouseButtons[event.pointer] ?? _mouseButtonFor(event.buttons);
      _mousePositions[event.pointer] = event.localPosition;
      final position = _normalizedAt(event.localPosition);
      if (position == null) return;
      _sendPointerAt(position, down: false, move: true, button: button);
      return;
    }
    if (event.kind != PointerDeviceKind.touch) return;
    _activeTouchPointers[event.pointer] = event.localPosition;
    if (_localViewActive && _localViewPointers.containsKey(event.pointer)) {
      _localViewPointers[event.pointer] = event.localPosition;
      _updateLocalView();
      return;
    }
    _pointerEngine.pointerMove(
      event.pointer,
      event.localPosition,
      timeStamp: event.timeStamp,
    );
  }

  void _handlePointerUp(PointerUpEvent event) {
    if (_isMouseLike(event)) {
      final button = _mouseButtons.remove(event.pointer);
      _mousePositions.remove(event.pointer);
      final position = _normalizedAt(event.localPosition);
      if (position == null) return;
      _sendPointerAt(
        position,
        down: false,
        move: false,
        button: button ?? _mouseButtonFor(event.buttons),
      );
      return;
    }
    if (event.kind != PointerDeviceKind.touch) return;
    _activeTouchPointers.remove(event.pointer);
    if (_localViewActive && _localViewPointers.containsKey(event.pointer)) {
      _localViewPointers.remove(event.pointer);
      _resetLocalViewOrigin();
      return;
    }
    _pointerEngine.pointerUp(
      event.pointer,
      event.localPosition,
      timeStamp: event.timeStamp,
    );
  }

  void _handlePointerCancel(PointerCancelEvent event) {
    if (_isMouseLike(event)) {
      final button = _mouseButtons.remove(event.pointer);
      _mousePositions.remove(event.pointer);
      if (button == null) return;
      final position = _normalizedAt(event.localPosition);
      if (position == null) return;
      _sendPointerAt(position, down: false, move: false, button: button);
      return;
    }
    if (event.kind != PointerDeviceKind.touch) return;
    _activeTouchPointers.remove(event.pointer);
    if (_localViewActive && _localViewPointers.containsKey(event.pointer)) {
      _localViewPointers.remove(event.pointer);
      _resetLocalViewOrigin();
      return;
    }
    _pointerEngine.pointerCancel(event.pointer);
  }

  void _handlePointerHover(PointerHoverEvent event) {
    if (!_isMouseLike(event) || _nativePointerCapture) return;
    _mousePositions[event.pointer] = event.localPosition;
    final position = _normalizedAt(event.localPosition);
    if (position == null) return;
    _sendPointerAt(
      position,
      down: false,
      move: true,
      button: DesktopPointerButton.left,
    );
  }

  void _handlePointerSignal(PointerSignalEvent event) {
    if (!_state.canControl || _nativePointerCapture) return;
    if (event is! PointerScrollEvent) return;
    final position = _normalizedAt(event.localPosition);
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
      final normalized = _normalizedAt(position);
      if (normalized != null) {
        _sendPointerAt(
          normalized,
          down: false,
          move: false,
          button: entry.value,
        );
      }
    }
    _pointerEngine.releaseAll();
    _activeTouchPointers.clear();
    _localViewPointers.clear();
    _mouseButtons.clear();
    _mousePositions.clear();
  }

  void _toggleControl() {
    _releaseGamepadKeys();
    if (_state.controlMode == DesktopControlMode.control) {
      // Release held buttons before the host drops further input, otherwise
      // macOS can keep a synthetic button pressed until the session closes.
      _releasePointers();
    }
    unawaited(_controller.toggleControlMode());
  }

  Future<void> _openDesktopSettings() async {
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
                    SegmentedButton<DesktopTouchMode>(
                      segments: [
                        ButtonSegment(
                          value: DesktopTouchMode.direct,
                          icon: const Icon(Icons.touch_app_rounded),
                          label: Text(
                            anyttyText(context, en: 'Direct touch', zh: '直接点击'),
                          ),
                        ),
                        ButtonSegment(
                          value: DesktopTouchMode.trackpad,
                          icon: const Icon(Icons.swipe_rounded),
                          label: Text(
                            anyttyText(context, en: 'Touchpad', zh: '触摸板'),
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
                        en: 'Direct touch maps taps to the screen; Touchpad moves the cursor relatively. A physical mouse is always native.',
                        zh: '直接点击按点按位置定位；触摸板按触控板方式相对移动。外接物理鼠标始终走原生事件。',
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
                        for (final fps in _supportedFrameRates)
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

  void _setFullscreen(bool fullscreen) {
    if (_immersive == fullscreen) return;
    setState(() => _immersive = fullscreen);
    unawaited(
      SystemChrome.setEnabledSystemUIMode(
        fullscreen ? SystemUiMode.immersiveSticky : SystemUiMode.edgeToEdge,
      ),
    );
    if (fullscreen) _videoFocus.requestFocus();
  }

  void _toggleFullscreen() => _setFullscreen(!_immersive);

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

  void _setTouchMode(DesktopTouchMode mode) {
    if (_touchMode == mode) return;
    _releasePointers();
    setState(() => _touchMode = mode);
    _pointerEngine.setConfig(_engineConfig);
    _syncNativePointerCapture();
    _videoFocus.requestFocus();
  }

  void _setRemoteOsProfile(DesktopRemoteOsProfile profile) {
    if (_remoteOsProfile == profile) return;
    setState(() => _remoteOsProfile = profile);
    unawaited(HapticFeedback.selectionClick());
  }

  void _setAnchorBehavior(DesktopAnchorBehavior behavior) {
    if (_anchorBehavior == behavior) return;
    setState(() => _anchorBehavior = behavior);
    unawaited(HapticFeedback.selectionClick());
  }

  void _setNaturalScroll(bool value) {
    if (_naturalScroll == value) return;
    setState(() => _naturalScroll = value);
    _pointerEngine.setConfig(_engineConfig);
  }

  void _setThreeFingerDrag(bool value) {
    if (_threeFingerDrag == value) return;
    setState(() => _threeFingerDrag = value);
    _pointerEngine.setConfig(_engineConfig);
  }

  void _setControlMode(DesktopControlMode mode) {
    if (_state.controlMode == mode) return;
    if (mode == DesktopControlMode.viewOnly) {
      _releasePointers();
      _releaseGamepadKeys();
    }
    unawaited(_controller.setControlMode(mode));
  }

  void _toggleDragLock() {
    if (!_state.canControl) return;
    setState(() => _dragLock = !_dragLock);
    _pointerEngine.setConfig(_engineConfig);
    unawaited(HapticFeedback.lightImpact());
    _showToast(
      anyttyText(
        context,
        en: _dragLock ? 'Drag lock: drag holds left' : 'Drag lock: released',
        zh: _dragLock ? '拖拽锁：拖动即按住左键' : '拖拽锁：已释放',
      ),
    );
  }

  Future<void> _loadGamepadLayout() async {
    final layout = await _gamepadLayoutStore.load();
    if (mounted) setState(() => _gamepadLayout = layout);
  }

  void _saveGamepadLayout(DesktopGamepadLayout layout) {
    setState(() => _gamepadLayout = layout);
    _gamepadSaveTimer?.cancel();
    _gamepadSaveTimer = Timer(const Duration(milliseconds: 250), () {
      unawaited(_gamepadLayoutStore.save(layout));
    });
  }

  void _flushGamepadLayout() {
    _gamepadSaveTimer?.cancel();
    _gamepadSaveTimer = null;
    unawaited(_gamepadLayoutStore.save(_gamepadLayout));
  }

  void _toggleGamepad() {
    if (!_gamepadOpen) {
      setState(() {
        _gamepadOpen = true;
        _quickControlsOpen = false;
        _petalsOpen = false;
        _contextTab = null;
      });
      unawaited(HapticFeedback.selectionClick());
    } else {
      _closeGamepad();
    }
  }

  void _closeGamepad() {
    if (!_gamepadOpen) return;
    _releaseGamepadKeys();
    setState(() => _gamepadOpen = false);
    _videoFocus.requestFocus();
  }

  void _openShortcutsFromGamepad() {
    _closeGamepad();
    _flushGamepadLayout();
    setState(() => _quickControlsOpen = true);
  }

  void _releaseGamepadKeys() {
    final keys = _gamepadKeysDown.toList(growable: false);
    _gamepadKeysDown.clear();
    for (final key in keys) {
      unawaited(
        _controller.sendInput(DesktopKeyEvent(keyCode: key, down: false)),
      );
    }
  }

  void _onGamepadKey(int keyCode, bool down, {bool haptic = true}) {
    if (!_state.canControl) return;
    if (down) {
      if (!_gamepadKeysDown.add(keyCode)) return;
      if (haptic) unawaited(HapticFeedback.lightImpact());
    } else if (!_gamepadKeysDown.remove(keyCode)) {
      return;
    }
    unawaited(
      _controller.sendInput(DesktopKeyEvent(keyCode: keyCode, down: down)),
    );
  }

  void _onGamepadJoystick(Offset vector) {
    if (!_state.canControl) return;
    const pressZone = 0.28;
    const releaseZone = 0.18;
    const keyW = 0x1a;
    const keyA = 0x04;
    const keyS = 0x16;
    const keyD = 0x07;
    final next = <int>{};
    bool axisActive(int key, double value) {
      final threshold = _gamepadKeysDown.contains(key)
          ? releaseZone
          : pressZone;
      return value.abs() > threshold;
    }

    if (axisActive(keyA, vector.dx) && vector.dx < 0) next.add(keyA);
    if (axisActive(keyD, vector.dx) && vector.dx > 0) next.add(keyD);
    if (axisActive(keyW, vector.dy) && vector.dy < 0) next.add(keyW);
    if (axisActive(keyS, vector.dy) && vector.dy > 0) next.add(keyS);
    for (final key
        in _gamepadKeysDown.difference(next).toList(growable: false)) {
      _onGamepadKey(key, false);
    }
    for (final key
        in next.difference(_gamepadKeysDown).toList(growable: false)) {
      _onGamepadKey(key, true);
    }
  }

  void _togglePetals() {
    if (_contextTab != null) {
      setState(() => _contextTab = null);
      return;
    }
    setState(() {
      _petalsOpen = !_petalsOpen;
      if (_petalsOpen) {
        _anchorLocked = false;
        _gamepadOpen = false;
        _releaseGamepadKeys();
      }
    });
    if (_petalsOpen) unawaited(HapticFeedback.selectionClick());
  }

  void _closePetals() {
    if (!_petalsOpen) return;
    setState(() => _petalsOpen = false);
  }

  void _openContextPanel(DesktopContextTab tab) {
    _releaseGamepadKeys();
    setState(() {
      _petalsOpen = false;
      _gamepadOpen = false;
      _contextTab = tab;
    });
  }

  void _closeContextPanel() {
    if (_contextTab == null) return;
    setState(() => _contextTab = null);
    _videoFocus.requestFocus();
  }

  void _selectPetal(DesktopPetalAction action) {
    if (!action.enabled) return;
    unawaited(HapticFeedback.selectionClick());
    switch (action.id) {
      case DesktopPetalIds.stream:
        _openContextPanel(DesktopContextTab.stream);
      case DesktopPetalIds.input:
        _openContextPanel(DesktopContextTab.input);
      case DesktopPetalIds.keyboard:
        _closePetals();
        unawaited(_openKeyboard());
      case DesktopPetalIds.dragLock:
        _closePetals();
        _toggleDragLock();
      case DesktopPetalIds.disconnect:
        _closePetals();
        _disconnect();
      default:
        _closePetals();
        widget.onPetalAction?.call(action);
    }
  }

  List<DesktopPetalAction> _petalActions(BuildContext context) {
    final primary = defaultDesktopPetalActions(
      context,
      dragLock: _dragLock,
      canControl: _state.canControl,
    );
    final extra = widget.petalActionRegistry?.call(
      DesktopPetalActionContext(
        session: _state,
        dragLock: _dragLock,
        fullscreen: _immersive,
      ),
    );
    if (extra == null || extra.isEmpty) return primary;
    return [...primary, ...extra];
  }

  void _onAnchorDragStart() {
    if (_petalsOpen) setState(() => _petalsOpen = false);
  }

  void _onAnchorDragUpdate(Offset delta) {
    final layout = _interactionLayout;
    final base = _anchorPosition ?? layout.defaultAnchor;
    setState(() {
      _anchorPosition = layout.clampAnchor(base + delta);
    });
  }

  void _onAnchorDragEnd() {
    _showToast(anyttyText(context, en: 'Anchor position saved', zh: '锚点位置已更新'));
  }

  void _engageAnchor() {
    if (_anchorLocked) return;
    final holdsLeft =
        _anchorBehavior == DesktopAnchorBehavior.holdLeftButton &&
        _state.canControl;
    // A remote gesture may already be in flight when the anchor engages.
    // Cancel it before switching the video surface into local-view mode.
    _pointerEngine.releaseAll();
    if (holdsLeft) {
      _sendPointerAt(
        _pointerEngine.cursor,
        down: true,
        move: false,
        button: DesktopPointerButton.left,
      );
    }
    setState(() {
      _anchorLocked = true;
      _anchorHoldsLeft = holdsLeft;
      _petalsOpen = false;
    });
    _pointerEngine.setAnchorLocked(true);
    if (!holdsLeft) _beginLocalViewFromActivePointers();
    unawaited(HapticFeedback.mediumImpact());
    _showToast(
      anyttyText(
        context,
        en: holdsLeft
            ? 'Anchor holds the left button'
            : 'Anchor held · drag to pan, pinch to zoom',
        zh: holdsLeft ? '锚点按住 · 左键' : '锚点按住 · 拖动平移，双指缩放',
      ),
    );
  }

  void _releaseAnchor() {
    if (!_anchorLocked) return;
    if (_anchorHoldsLeft) {
      _sendPointerAt(
        _pointerEngine.cursor,
        down: false,
        move: false,
        button: DesktopPointerButton.left,
      );
    }
    setState(() {
      _anchorLocked = false;
      _anchorHoldsLeft = false;
    });
    _pointerEngine.setAnchorLocked(false);
    _showToast(anyttyText(context, en: 'Anchor released', zh: '锚点已释放'));
  }

  void _showToast(String message) {
    _toastTimer?.cancel();
    setState(() => _toast = message);
    _toastTimer = Timer(const Duration(milliseconds: 1800), () {
      if (!mounted) return;
      setState(() => _toast = null);
    });
  }

  void _applyStreamSettingsAndReconnect() {
    final transport = widget.transport;
    unawaited(_loadSupportedFrameRates(transport));
    if (transport is DesktopStreamSettingsTransport) {
      (transport as DesktopStreamSettingsTransport).setStreamSettings(
        _streamSettings,
      );
    }
    _closeContextPanel();
    unawaited(
      _controller.disconnect().then((_) {
        if (mounted) unawaited(_controller.connect());
      }),
    );
  }

  void _disconnect() {
    _releaseGamepadKeys();
    _releasePointers();
    setState(() {
      _petalsOpen = false;
      _contextTab = null;
    });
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
        ],
      ),
    );
  }

  Widget _buildImmersiveBody(
    BuildContext context,
    AnyttyPalette palette,
    DesktopSessionState state,
  ) {
    return _buildVideoStack(context, palette, state);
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
    return LayoutBuilder(
      builder: (context, constraints) {
        _videoViewport = constraints.biggest;
        final layout = _interactionLayout;
        final anchor = layout.clampAnchor(
          _anchorPosition ?? layout.defaultAnchor,
        );
        final petals = _petalActions(context);
        final showAnchor = state.isConnected && !state.isBusy;
        return Stack(
          fit: StackFit.expand,
          children: [
            Focus(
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
                    key: const ValueKey('desktop-video-transform'),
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
                          ? anyttyText(
                              context,
                              en: 'Reconnecting…',
                              zh: '正在重连…',
                            )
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
                      label: Text(
                        anyttyText(context, en: 'Reconnect', zh: '重新连接'),
                      ),
                    ),
                  ],
                ),
              ),
            if (_debugOverlay && state.isConnected)
              Positioned(
                left: layout.safeRect.left + 8,
                top: layout.safeRect.top + 8,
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
            if (_petalsOpen && showAnchor)
              Positioned.fill(
                child: DesktopPetalRing(
                  key: const ValueKey('desktop-petal-ring'),
                  layout: layout,
                  anchor: anchor,
                  actions: petals,
                  onSelected: _selectPetal,
                  onDismiss: _closePetals,
                ),
              ),
            if (showAnchor)
              Positioned(
                left: anchor.dx - kDesktopAnchorDiameter / 2,
                top: anchor.dy - kDesktopAnchorDiameter / 2,
                child: DesktopAnchorPuck(
                  key: const ValueKey('desktop-anchor-puck'),
                  anchorEngaged: _anchorLocked,
                  dragLock: _dragLock,
                  onTap: _togglePetals,
                  onDragStart: _onAnchorDragStart,
                  onDragUpdate: _onAnchorDragUpdate,
                  onDragEnd: _onAnchorDragEnd,
                  onHoldStart: _engageAnchor,
                  onHoldEnd: _releaseAnchor,
                ),
              ),
            if (state.isConnected && state.canControl)
              Positioned(
                left: layout.safeRect.left + 12,
                bottom: layout.viewport.height - layout.safeRect.bottom + 72,
                child: Semantics(
                  label: '手柄控制',
                  button: true,
                  child: Material(
                    color: Colors.transparent,
                    child: InkResponse(
                      key: const ValueKey('desktop-quick-controls-toggle'),
                      onTap: _toggleGamepad,
                      radius: 24,
                      child: Container(
                        width: 42,
                        height: 42,
                        alignment: Alignment.center,
                        decoration: BoxDecoration(
                          color: Colors.black.withValues(alpha: 0.68),
                          shape: BoxShape.circle,
                          border: Border.all(
                            color: Colors.white.withValues(alpha: 0.18),
                          ),
                        ),
                        child: const Icon(
                          Icons.sports_esports_outlined,
                          color: Colors.white,
                          size: 21,
                        ),
                      ),
                    ),
                  ),
                ),
              ),
            if (_gamepadOpen && state.isConnected && state.canControl)
              Positioned.fill(
                child: DesktopGamepadLayer(
                  key: const ValueKey('desktop-gamepad-layer'),
                  layout: _gamepadLayout,
                  onLayoutChanged: _saveGamepadLayout,
                  onKey: _onGamepadKey,
                  onJoystick: _onGamepadJoystick,
                  onClose: _closeGamepad,
                  onShortcuts: _openShortcutsFromGamepad,
                ),
              ),
            if (_quickControlsOpen && state.isConnected && state.canControl)
              Positioned(
                left: layout.safeRect.left + 12,
                bottom: layout.viewport.height - layout.safeRect.bottom + 124,
                child: DesktopQuickControls(
                  key: const ValueKey('desktop-quick-controls'),
                  onShortcut: (shortcut) =>
                      unawaited(_sendRemoteShortcut(shortcut)),
                  onClose: () => setState(() => _quickControlsOpen = false),
                ),
              ),
            if (_contextTab case final tab?)
              Positioned.fill(
                child: DesktopContextPanel(
                  layout: layout,
                  tab: tab,
                  streamSettings: _streamSettings,
                  touchMode: _touchMode,
                  remoteOsProfile: _remoteOsProfile,
                  anchorBehavior: _anchorBehavior,
                  naturalScroll: _naturalScroll,
                  threeFingerDrag: _threeFingerDrag,
                  controlMode: state.controlMode,
                  fullscreen: _immersive,
                  zoom: _zoom,
                  stats: state.stats,
                  codec: state.codec,
                  audio: _controller.audio,
                  supportedFrameRates: _supportedFrameRates,
                  displays: state.displays,
                  selectedDisplayId: _streamSettings.displayId,
                  onDisplaySelected: (displayId) => setState(() {
                    _streamSettings = _streamSettings.copyWith(
                      displayId: displayId,
                    );
                  }),
                  onTabChanged: (value) => setState(() => _contextTab = value),
                  onClose: _closeContextPanel,
                  onStreamSettingsChanged: (value) =>
                      setState(() => _streamSettings = value),
                  onTouchModeChanged: _setTouchMode,
                  onRemoteOsProfileChanged: _setRemoteOsProfile,
                  onAnchorBehaviorChanged: _setAnchorBehavior,
                  onNaturalScrollChanged: _setNaturalScroll,
                  onThreeFingerDragChanged: _setThreeFingerDrag,
                  onControlModeChanged: _setControlMode,
                  onFullscreenChanged: _setFullscreen,
                  onResetZoom: _resetZoom,
                  onApplyStreamSettings:
                      widget.transport is DesktopStreamSettingsTransport
                      ? _applyStreamSettingsAndReconnect
                      : null,
                  onOpenAdvancedSettings: () {
                    _closeContextPanel();
                    unawaited(_openDesktopSettings());
                  },
                ),
              ),
            if (_toast case final message?)
              Positioned(
                left: layout.safeRect.left + 16,
                right: layout.viewport.width - layout.safeRect.right + 16,
                bottom: layout.viewport.height - layout.safeRect.bottom + 14,
                child: Theme(
                  data: DesktopInteractionTheme.of(context),
                  child: Builder(
                    builder: (context) {
                      final colors = DesktopInteractionColors.of(context);
                      return IgnorePointer(
                        child: Center(
                          child: Container(
                            key: const ValueKey('desktop-toast'),
                            padding: const EdgeInsets.symmetric(
                              horizontal: 14,
                              vertical: 9,
                            ),
                            decoration: BoxDecoration(
                              color: colors.panel,
                              borderRadius: BorderRadius.circular(8),
                              border: Border.all(color: colors.line),
                              boxShadow: [
                                BoxShadow(
                                  color: Colors.black.withValues(alpha: 0.3),
                                  blurRadius: 12,
                                  offset: const Offset(0, 4),
                                ),
                              ],
                            ),
                            child: Text(
                              message,
                              textAlign: TextAlign.center,
                              style: TextStyle(
                                color: colors.text,
                                fontSize: 12,
                                fontWeight: FontWeight.w500,
                              ),
                            ),
                          ),
                        ),
                      );
                    },
                  ),
                ),
              ),
          ],
        );
      },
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
              'present ${_ms(stats.presentMs)}ms  '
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
