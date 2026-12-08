import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/foundation.dart';
import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:go_router/go_router.dart';

import '../../../app/anytty_localizations.dart';
import '../../../app/anytty_theme.dart';
import '../data/desktop_signaling.dart';
import '../data/desktop_hud_controller.dart';
import '../data/desktop_stream_preferences.dart';
import '../data/desktop_texture_platform.dart';
import '../domain/desktop_session.dart';
import '../domain/desktop_transport.dart';
import 'controls/desktop_control_config.dart';
import 'controls/desktop_control_overlay.dart';
import 'desktop_session_controller.dart';
import 'controls/desktop_control_profiles.dart';
import 'controls/desktop_settings_sheet.dart';
import 'interaction/desktop_interaction_layout.dart';
import 'interaction/desktop_interaction_style.dart';
import 'interaction/desktop_interaction_types.dart';
import 'interaction/desktop_pointer_engine.dart';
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
    this.endpointId,
    this.title,
    this.autoConnect = true,
  });

  final DesktopTransport transport;
  final String? endpointId;
  final String? title;
  final bool autoConnect;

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
  final Map<DesktopPointerButton, int> _overlayMouseButtonsDown =
      <DesktopPointerButton, int>{};
  final DesktopHudController _controlHud = DesktopHudController();
  ValueListenable<DesktopCursorStyle?>? _cursorStyleSource;

  BoxFit _fit = BoxFit.contain;
  Size _videoViewport = Size.zero;
  bool _immersive = true;
  bool _debugOverlay = false;
  bool _performanceHud = true;
  DesktopControlConfig _controlConfig = DesktopControlConfig.defaults;
  final DesktopControlProfileStore _controlProfileStore =
      DesktopControlProfileStore();
  DesktopControlProfileSet? _controlProfiles;
  Timer? _controlConfigSaveTimer;
  bool _controlsEditing = false;
  bool _controlConfigLoaded = false;
  bool _systemKeyboardOpen = false;
  bool _shortcutKeyboardOpen = false;
  Future<void> _keyboardSendChain = Future<void>.value();
  final Map<int, int> _keyRefCounts = <int, int>{};
  final Map<String, Map<String, DesktopControlAction>> _stickActionsDown =
      <String, Map<String, DesktopControlAction>>{};
  int _controlGestureGeneration = 0;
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
  final DesktopStreamPreferencesStore _streamPreferencesStore =
      DesktopStreamPreferencesStore();
  bool _userModifiedStreamPreferences = false;
  List<int> _supportedFrameRates = const [30, 60, 90, 120];
  bool _pyrowaveSupported = false;

  double _zoom = 1.0;
  Offset _pan = Offset.zero;
  double _zoomStartScale = 1.0;
  Offset _zoomStartPan = Offset.zero;
  Offset _zoomStartFocal = Offset.zero;

  /// Video-surface touches that are currently down. The zoom-hold button takes
  /// over any fingers already on the video when engaged so pinch/pan stays
  /// purely local.
  final Map<int, Offset> _activeTouchPointers = <int, Offset>{};

  /// Touch pointers owned by the temporary local viewport while the zoom-hold
  /// button is pressed. They never reach the pointer engine or the remote host.
  bool _zoomHoldActive = false;
  final Map<int, Offset> _zoomViewportPointers = <int, Offset>{};
  final Set<int> _suppressedTouchPointers = <int>{};
  double _zoomHoldStartScale = 1.0;
  Offset _zoomHoldStartPan = Offset.zero;
  Offset _zoomHoldStartFocal = Offset.zero;
  double _zoomHoldStartSpan = 0.0;

  DesktopRemoteOsProfile _remoteOsProfile = DesktopRemoteOsProfile.macOS;
  bool _naturalScroll = true;
  bool _threeFingerDrag = false;
  final bool _dragLock = false;
  DesktopSettingsTab? _contextTab;
  int _hudModalDepth = 0;
  bool _nativeEditorOpen = false;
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

  BoxFit get _effectiveFit => _fit;

  static const _landscapeOrientations = [
    DeviceOrientation.landscapeLeft,
    DeviceOrientation.landscapeRight,
  ];
  static const _portraitOrientations = [DeviceOrientation.portraitUp];

  Future<void> _loadSupportedCodecs(DesktopTransport transport) async {
    if (transport is! DesktopVideoCodecCapabilities) return;
    try {
      final codecs = await (transport as DesktopVideoCodecCapabilities)
          .supportedVideoCodecs();
      if (!mounted) return;
      final supported = codecs.any((c) {
        final lower = c.toLowerCase();
        return lower == 'pyrowave' || lower == 'pyro';
      });
      if (_pyrowaveSupported != supported) {
        setState(() {
          _pyrowaveSupported = supported;
        });
      }
    } catch (_) {
      // Capability probe is advisory; keep PyroWave hidden unless verified.
    }
  }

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
    _bindNativeSettings();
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
    unawaited(_loadControlConfig());
    final transport = widget.transport;
    unawaited(_loadSupportedFrameRates(transport));
    unawaited(_loadSupportedCodecs(transport));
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
    _localCursor.addListener(_syncNativeCursor);
    if (widget.transport is DesktopCursorStyleSource) {
      _cursorStyleSource =
          (widget.transport as DesktopCursorStyleSource).cursorStyle;
      _cursorStyleSource!.addListener(_syncNativeCursorStyle);
      _syncNativeCursorStyle();
    }
    if (widget.autoConnect) {
      unawaited(_loadStreamPreferencesAndConnect());
    } else {
      unawaited(_loadStreamPreferences());
    }
  }

  Future<void> _loadStreamPreferences() async {
    final prefs = await _streamPreferencesStore.load();
    if (!mounted || _userModifiedStreamPreferences) return;
    var restored = prefs.streamSettings;
    if (_supportedFrameRates.isNotEmpty &&
        !_supportedFrameRates.contains(restored.fps)) {
      restored = restored.copyWith(fps: _supportedFrameRates.last);
    }
    setState(() {
      _streamSettings = restored;
      _performanceHud = prefs.showPerformanceHud;
    });
    final transport = widget.transport;
    if (transport is DesktopStreamSettingsTransport) {
      (transport as DesktopStreamSettingsTransport).setStreamSettings(
        _streamSettings,
      );
    }
    _controlHud.updateTelemetry(
      codec: _state.codec,
      stats: _state.stats,
      visible: _performanceHud,
    );
  }

  Future<void> _loadStreamPreferencesAndConnect() async {
    await _loadStreamPreferences();
    if (!mounted) return;
    await _controller.connect();
  }

  void _persistStreamPreferences() {
    _userModifiedStreamPreferences = true;
    unawaited(
      _streamPreferencesStore.save(
        DesktopStreamPreferences(
          streamSettings: _streamSettings,
          showPerformanceHud: _performanceHud,
        ),
      ),
    );
  }

  void _syncNativeCursorStyle() {
    if (!_controlHud.isSupported) return;
    unawaited(_controlHud.setCursorStyle(_cursorStyleSource?.value));
  }

  void _syncNativeCursor() {
    if (!_controlHud.isSupported) return;
    if (!_state.isConnected ||
        !_state.canControl ||
        !_localCursorEnabled ||
        _videoViewport.isEmpty) {
      _controlHud.setCursor(null);
      return;
    }
    final screen = _interactionLayout
        .pointerSurface(zoom: _zoom, pan: _pan)
        .toLocal(_cursor);
    if (screen == null) {
      _controlHud.setCursor(null);
      return;
    }
    _controlHud.setCursor(
      Offset(
        screen.dx / _videoViewport.width,
        screen.dy / _videoViewport.height,
      ),
    );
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
    _controlHud.setZoomState(active: _zoomHoldActive, zoom: _zoom);
    _syncNativeCursor();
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

  void _syncNativeStatus() {
    if (!_controlHud.isSupported) return;
    final state = _state;
    if (state.isConnected) {
      _controlHud.updateStatus(const <String, Object?>{'kind': 'hidden'});
      return;
    }
    if (state.isBusy) {
      _controlHud.updateStatus(<String, Object?>{
        'kind': 'busy',
        'title': state.phase == DesktopSessionPhase.reconnecting
            ? '正在重连…'
            : '正在连接桌面…',
        'message': '',
      });
      return;
    }
    if (state.phase == DesktopSessionPhase.failed) {
      _controlHud.updateStatus(<String, Object?>{
        'kind': 'failed',
        'title': '桌面会话失败',
        'message': state.error ?? '',
      });
      return;
    }
    if (state.phase == DesktopSessionPhase.closed) {
      _controlHud.updateStatus(const <String, Object?>{
        'kind': 'closed',
        'title': '会话已关闭',
        'message': '',
      });
      return;
    }
    _controlHud.updateStatus(const <String, Object?>{'kind': 'hidden'});
  }

  void _onState() {
    if (!mounted) return;
    final state = _controller.state;
    _syncNativeStatus();
    if (state.isConnected) {
      _controlHud.updateTelemetry(
        codec: state.codec,
        stats: state.stats,
        visible: _performanceHud,
      );
    }
    final previous = _lastNotifiedState;
    _lastNotifiedState = state;
    if (state.isConnected) {
      if (_localCursorEnabled && _localCursor.value == null) {
        _localCursor.value = _cursor;
      }
      _syncNativeCursor();
    } else {
      _controlHud.hide();
    }
    // fps/p95/bitrate change every second. Rebuilding the video tree for
    // diagnostic stats causes a visible hitch on its own; the HUD subscribes
    // to the ValueListenable directly. Only structural changes rebuild here.
    if (!state.isConnected) {
      _releaseAllControls();
      _cursorModeSent = false;
      _cursorModeAttempts = 0;
      _cursorModeTimer?.cancel();
      _cursorModeTimer = null;
      _localCursor.value = null;
      _pointerEngine.releaseAll();
      _activeTouchPointers.clear();
      _contextTab = null;
      _threeFingerCanceledNoticeShown = false;
    } else if (state.canControl && !_cursorModeSent) {
      unawaited(_sendLocalCursorMode());
    }
    if (previous != null && previous.canControl && !state.canControl) {
      _releaseAllControls();
      _releaseOverlayMouseButtons();
      _pointerEngine.releaseAll();
      _activeTouchPointers.clear();
      _cursorModeTimer?.cancel();
      _cursorModeTimer = null;
    }
    if (previous != null && !previous.canControl && state.canControl) {
      // The host forced the captured cursor visible in view-only mode. Send
      // the user's local-cursor preference again when control returns.
      _cursorModeSent = false;
      _cursorModeAttempts = 0;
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
    _releaseAllControls();
    _flushControlConfig();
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
    _localCursor.removeListener(_syncNativeCursor);
    _cursorStyleSource?.removeListener(_syncNativeCursorStyle);
    _controlHud.hideSettings();
    _controlHud.hideKeyboard();
    _controlHud.hideProfiles();
    _controlHud.hideEditor();
    _controlHud.hideMenu();
    _controlHud.updateStatus(const <String, Object?>{'kind': 'hidden'});
    _controlHud.hide();
    _controlHud.dispose();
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

  Offset _clampPan(Offset value) => _clampPanForZoom(value, _zoom);

  Offset _clampPanForZoom(Offset value, double zoom) {
    if (_videoViewport.isEmpty) return Offset.zero;
    final fitted = applyBoxFit(_effectiveFit, _videoSize, _videoViewport);
    final scaledWidth = fitted.destination.width * zoom;
    final scaledHeight = fitted.destination.height * zoom;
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
    _controlHud.setZoomState(active: _zoomHoldActive, zoom: _zoom);
    _syncNativeCursor();
    _showToast(
      anyttyText(context, en: 'Zoom reset to 1.0×', zh: '已恢复原始缩放 (1.0×)'),
    );
  }

  void _setZoomHold(bool active) {
    if (_zoomHoldActive == active) return;
    if (active) {
      _pointerEngine.releaseAll();
      if (_activeTouchPointers.isNotEmpty) {
        _zoomViewportPointers.addAll(_activeTouchPointers);
        _activeTouchPointers.clear();
      }
      _suppressedTouchPointers.clear();
      _resetZoomHoldBaseline();
    } else {
      _suppressedTouchPointers.addAll(_zoomViewportPointers.keys);
      _zoomViewportPointers.clear();
      _zoomHoldStartSpan = 0.0;
    }
    setState(() => _zoomHoldActive = active);
    _controlHud.setZoomState(active: active, zoom: _zoom);
  }

  void _resetZoomHoldBaseline() {
    _zoomHoldStartScale = _zoom;
    _zoomHoldStartPan = _pan;
    if (_zoomViewportPointers.isEmpty) {
      _zoomHoldStartFocal = Offset.zero;
      _zoomHoldStartSpan = 0.0;
      return;
    }
    final focal = _centroidOf(_zoomViewportPointers.values);
    _zoomHoldStartFocal = focal;
    _zoomHoldStartSpan = _zoomViewportPointers.length >= 2
        ? _spanAround(_zoomViewportPointers.values, focal)
        : 0.0;
  }

  Offset _centroidOf(Iterable<Offset> points) {
    var sumX = 0.0;
    var sumY = 0.0;
    var count = 0;
    for (final p in points) {
      sumX += p.dx;
      sumY += p.dy;
      count++;
    }
    if (count == 0) return Offset.zero;
    return Offset(sumX / count, sumY / count);
  }

  double _spanAround(Iterable<Offset> points, Offset focal) {
    var sum = 0.0;
    var count = 0;
    for (final p in points) {
      sum += (p - focal).distance;
      count++;
    }
    if (count == 0) return 0.0;
    return (sum / count) * 2.0;
  }

  void _updateZoomHoldViewport() {
    if (_zoomViewportPointers.isEmpty) return;
    final focal = _centroidOf(_zoomViewportPointers.values);
    var nextZoom = _zoomHoldStartScale;
    if (_zoomViewportPointers.length >= 2 && _zoomHoldStartSpan > 12.0) {
      final currentSpan = _spanAround(_zoomViewportPointers.values, focal);
      if (currentSpan > 0.0) {
        nextZoom = (_zoomHoldStartScale * (currentSpan / _zoomHoldStartSpan))
            .clamp(1.0, 5.0)
            .toDouble();
      }
    }
    final center = _videoViewport.isEmpty
        ? Offset.zero
        : Offset(_videoViewport.width / 2, _videoViewport.height / 2);
    final ratio = _zoomHoldStartScale > 0
        ? nextZoom / _zoomHoldStartScale
        : 1.0;
    final rawPan =
        (focal - center) -
        ((_zoomHoldStartFocal - center) - _zoomHoldStartPan) * ratio;
    final nextPan = _clampPanForZoom(rawPan, nextZoom);
    if (nextZoom == _zoom && nextPan == _pan) return;
    setState(() {
      _zoom = nextZoom;
      _pan = nextPan;
    });
    _controlHud.setZoomState(active: _zoomHoldActive, zoom: _zoom);
    _syncNativeCursor();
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

  void _sendOverlayMouseButton(DesktopPointerButton button, bool down) {
    if (down) {
      _retainMouseButton(button);
    } else {
      _releaseMouseButton(button);
    }
  }

  void _retainMouseButton(DesktopPointerButton button) {
    if (!_state.canControl) return;
    final count = (_overlayMouseButtonsDown[button] ?? 0) + 1;
    _overlayMouseButtonsDown[button] = count;
    if (count != 1) return;
    // DesktopPointerEngine cursors are normalized to the captured video. Do
    // not run this through _normalizedAt (that converts a local pixel point).
    final position = _cursor;
    _localCursor.value = position;
    _sendPointerAt(position, down: true, move: false, button: button);
  }

  void _releaseMouseButton(DesktopPointerButton button) {
    final count = _overlayMouseButtonsDown[button] ?? 0;
    if (count <= 0) return;
    if (count > 1) {
      _overlayMouseButtonsDown[button] = count - 1;
      return;
    }
    _overlayMouseButtonsDown.remove(button);
    _sendPointerAt(_cursor, down: false, move: false, button: button);
  }

  void _releaseOverlayMouseButtons() {
    for (final button in _overlayMouseButtonsDown.keys.toList(
      growable: false,
    )) {
      _sendPointerAt(_cursor, down: false, move: false, button: button);
    }
    _overlayMouseButtonsDown.clear();
  }

  void _handlePointerDown(PointerDownEvent event) {
    if (event.kind == PointerDeviceKind.touch && _zoomHoldActive) {
      _zoomViewportPointers[event.pointer] = event.localPosition;
      _resetZoomHoldBaseline();
      return;
    }
    if (!_systemKeyboardOpen) {
      _videoFocus.requestFocus();
    }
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
    _pointerEngine.pointerDown(
      event.pointer,
      event.localPosition,
      timeStamp: event.timeStamp,
    );
  }

  void _handlePointerMove(PointerMoveEvent event) {
    if (event.kind == PointerDeviceKind.touch &&
        _suppressedTouchPointers.contains(event.pointer)) {
      return;
    }
    if (event.kind == PointerDeviceKind.touch &&
        (_zoomHoldActive || _zoomViewportPointers.containsKey(event.pointer))) {
      if (_zoomViewportPointers.containsKey(event.pointer)) {
        _zoomViewportPointers[event.pointer] = event.localPosition;
        _updateZoomHoldViewport();
      } else {
        _zoomViewportPointers[event.pointer] = event.localPosition;
        _resetZoomHoldBaseline();
      }
      return;
    }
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
    _pointerEngine.pointerMove(
      event.pointer,
      event.localPosition,
      timeStamp: event.timeStamp,
    );
  }

  void _handlePointerUp(PointerUpEvent event) {
    if (event.kind == PointerDeviceKind.touch &&
        _suppressedTouchPointers.remove(event.pointer)) {
      return;
    }
    if (event.kind == PointerDeviceKind.touch &&
        _zoomViewportPointers.remove(event.pointer) != null) {
      _resetZoomHoldBaseline();
      return;
    }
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
    _pointerEngine.pointerUp(
      event.pointer,
      event.localPosition,
      timeStamp: event.timeStamp,
    );
  }

  void _handlePointerCancel(PointerCancelEvent event) {
    if (event.kind == PointerDeviceKind.touch &&
        _suppressedTouchPointers.remove(event.pointer)) {
      return;
    }
    if (event.kind == PointerDeviceKind.touch &&
        _zoomViewportPointers.remove(event.pointer) != null) {
      _resetZoomHoldBaseline();
      return;
    }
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

  static bool _isSystemHardwareKey(KeyEvent event) {
    final physical = event.physicalKey;
    final logical = event.logicalKey;
    return physical == PhysicalKeyboardKey.audioVolumeUp ||
        physical == PhysicalKeyboardKey.audioVolumeDown ||
        physical == PhysicalKeyboardKey.audioVolumeMute ||
        physical == PhysicalKeyboardKey.power ||
        logical == LogicalKeyboardKey.audioVolumeUp ||
        logical == LogicalKeyboardKey.audioVolumeDown ||
        logical == LogicalKeyboardKey.audioVolumeMute ||
        logical == LogicalKeyboardKey.goBack ||
        logical == LogicalKeyboardKey.goHome ||
        logical == LogicalKeyboardKey.appSwitch;
  }

  KeyEventResult _handleKeyEvent(FocusNode node, KeyEvent event) {
    if (!_state.canControl) return KeyEventResult.ignored;
    if (_isSystemHardwareKey(event)) return KeyEventResult.ignored;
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

  Future<void> _openKeyboard({String mode = 'system'}) async {
    if (!_state.canControl) return;
    if (_controlHud.isSupported) {
      if (mode == 'system') {
        if (_systemKeyboardOpen) {
          _systemKeyboardOpen = false;
          _controlHud.hideKeyboard();
          if (mounted) _videoFocus.requestFocus();
          return;
        }
        if (_shortcutKeyboardOpen) {
          _shortcutKeyboardOpen = false;
          _endHudModal();
        }
        // Release Flutter's video focus node before activating Android's
        // invisible direct IME passthrough view, and do NOT open a modal scrim
        // so the remote desktop remains fully visible and interactive.
        _videoFocus.unfocus();
        _systemKeyboardOpen = true;
        _controlHud.showKeyboard(mode: mode, remoteOs: _remoteOsProfile.name);
        return;
      }
      _videoFocus.unfocus();
      _systemKeyboardOpen = false;
      if (!_shortcutKeyboardOpen) {
        _shortcutKeyboardOpen = true;
        _beginHudModal();
      }
      _controlHud.showKeyboard(mode: mode, remoteOs: _remoteOsProfile.name);
      return;
    }
    _beginHudModal();
    try {
      await showModalBottomSheet<void>(
        context: context,
        isScrollControlled: true,
        useSafeArea: true,
        builder: (context) => _DesktopKeyboardSheet(
          onSendText: _controller.sendText,
          onSendKey: (keyCode) async {
            await _controller.sendInput(
              DesktopKeyEvent(keyCode: keyCode, down: true),
            );
            await _controller.sendInput(
              DesktopKeyEvent(keyCode: keyCode, down: false),
            );
          },
        ),
      );
    } finally {
      _endHudModal();
      if (mounted) _videoFocus.requestFocus();
    }
  }

  void _beginHudModal() {
    if (!mounted) return;
    setState(() => _hudModalDepth += 1);
  }

  void _endHudModal() {
    if (!mounted || _hudModalDepth == 0) return;
    setState(() => _hudModalDepth -= 1);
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
    _mouseButtons.clear();
    _mousePositions.clear();
  }

  void _toggleControl() {
    _releaseAllControls();
    if (_state.controlMode == DesktopControlMode.control) {
      // Release held buttons before the host drops further input, otherwise
      // macOS can keep a synthetic button pressed until the session closes.
      _releasePointers();
    }
    unawaited(_controller.toggleControlMode());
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
    if (!_systemKeyboardOpen) {
      _videoFocus.requestFocus();
    }
  }

  void _setRemoteOsProfile(DesktopRemoteOsProfile profile) {
    if (_remoteOsProfile == profile) return;
    setState(() => _remoteOsProfile = profile);
    // Windows hosts capture the real pointer in the video. A second local
    // pointer overlay drifts from the host cursor and makes clicks look wrong,
    // so default to the native captured cursor when the user selects Windows.
    if (profile == DesktopRemoteOsProfile.windows && _localCursorEnabled) {
      _setLocalCursor(false);
    }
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
      _releaseAllControls();
    }
    unawaited(_controller.setControlMode(mode));
  }

  Future<void> _loadControlConfig() async {
    final set = await _controlProfileStore.load();
    _controlConfigLoaded = true;
    if (!mounted) return;
    setState(() {
      _controlProfiles = set;
      _controlConfig = set.active.config;
    });
  }

  void _saveControlConfig(DesktopControlConfig config) {
    _controlConfigLoaded = true;
    if (_controlConfig.showGamepad && !config.showGamepad) {
      _releaseAllControls();
    }
    final set = _controlProfiles;
    setState(() {
      _controlConfig = config;
      if (set != null) {
        _controlProfiles = set.withProfile(set.active.copyWith(config: config));
      }
    });
    _controlConfigSaveTimer?.cancel();
    _controlConfigSaveTimer = Timer(const Duration(milliseconds: 180), () {
      final current = _controlProfiles;
      if (current != null) unawaited(_controlProfileStore.save(current));
    });
  }

  void _flushControlConfig() {
    if (!_controlConfigLoaded) return;
    _controlConfigSaveTimer?.cancel();
    _controlConfigSaveTimer = null;
    final current = _controlProfiles;
    if (current != null) unawaited(_controlProfileStore.save(current));
  }

  void _sendControlAction(DesktopControlAction action, bool down) {
    if (!_state.canControl) return;
    switch (action.kind) {
      case DesktopControlActionKind.key:
        if (down) {
          _pressBinding(action);
          unawaited(HapticFeedback.lightImpact());
        } else {
          _releaseBinding(action);
        }
      case DesktopControlActionKind.mouse:
        if (down) {
          _retainMouseButton(_pointerButton(action.mouseButton));
          unawaited(HapticFeedback.lightImpact());
        } else {
          _releaseMouseButton(_pointerButton(action.mouseButton));
        }
      case DesktopControlActionKind.text:
        if (down) unawaited(_controller.sendText(action.text));
      case DesktopControlActionKind.macro:
        if (down) unawaited(_runControlMacro(action));
    }
  }

  void _retainKey(int keyCode) {
    final count = (_keyRefCounts[keyCode] ?? 0) + 1;
    _keyRefCounts[keyCode] = count;
    if (count == 1) {
      unawaited(
        _controller.sendInput(DesktopKeyEvent(keyCode: keyCode, down: true)),
      );
    }
  }

  void _releaseKey(int keyCode) {
    final count = _keyRefCounts[keyCode] ?? 0;
    if (count <= 0) return;
    if (count > 1) {
      _keyRefCounts[keyCode] = count - 1;
      return;
    }
    _keyRefCounts.remove(keyCode);
    unawaited(
      _controller.sendInput(DesktopKeyEvent(keyCode: keyCode, down: false)),
    );
  }

  void _pressBinding(DesktopControlAction action) {
    if (action.isKey) {
      for (final modifier in action.modifiers) {
        _retainKey(modifier);
      }
      _retainKey(action.keyCode);
      return;
    }
    if (action.isMouse) {
      _retainMouseButton(_pointerButton(action.mouseButton));
    }
  }

  void _releaseBinding(DesktopControlAction action) {
    if (action.isKey) {
      _releaseKey(action.keyCode);
      for (final modifier in action.modifiers.reversed) {
        _releaseKey(modifier);
      }
      return;
    }
    if (action.isMouse) {
      _releaseMouseButton(_pointerButton(action.mouseButton));
    }
  }

  DesktopPointerButton _pointerButton(DesktopControlMouseButton button) =>
      switch (button) {
        DesktopControlMouseButton.left => DesktopPointerButton.left,
        DesktopControlMouseButton.middle => DesktopPointerButton.middle,
        DesktopControlMouseButton.right => DesktopPointerButton.right,
      };

  Future<void> _runControlMacro(DesktopControlAction action) async {
    final generation = _controlGestureGeneration;
    for (final key in action.macroKeys) {
      if (!mounted ||
          !_state.canControl ||
          generation != _controlGestureGeneration) {
        return;
      }
      _retainKey(key);
      await Future<void>.delayed(Duration(milliseconds: action.delayMs));
      if (!mounted ||
          !_state.canControl ||
          generation != _controlGestureGeneration) {
        return;
      }
      _releaseKey(key);
    }
  }

  void _onControlStick(DesktopControlStick stick, Offset vector) {
    if (!_state.canControl || _controlsEditing) return;
    final pressZone = stick.deadZone;
    final releaseZone = math.max(0.0, pressZone - stick.hysteresis);
    final previous =
        _stickActionsDown[stick.id] ?? const <String, DesktopControlAction>{};
    final next = <String, DesktopControlAction>{};
    bool isDown(String direction, bool negativeAxis, bool horizontal) {
      final value = horizontal ? vector.dx : vector.dy;
      final magnitude = negativeAxis ? -value : value;
      final wasDown = previous.containsKey(direction);
      return magnitude >= (wasDown ? releaseZone : pressZone);
    }

    for (final direction in const ['up', 'down', 'left', 'right']) {
      final down = switch (direction) {
        'up' => isDown(direction, true, false),
        'down' => isDown(direction, false, false),
        'left' => isDown(direction, true, true),
        _ => isDown(direction, false, true),
      };
      if (down) next[direction] = stick.bindings.forDirection(direction);
    }
    final previousDirections = previous.keys.toSet();
    final nextDirections = next.keys.toSet();
    for (final direction in previousDirections.difference(nextDirections)) {
      _releaseBinding(previous[direction]!);
    }
    for (final direction in nextDirections.difference(previousDirections)) {
      _pressBinding(next[direction]!);
    }
    if (next.isEmpty) {
      _stickActionsDown.remove(stick.id);
    } else {
      _stickActionsDown[stick.id] = next;
    }
  }

  void _onControlLook(DesktopControlStick stick, Offset vector) {
    if (!_state.canControl || _controlsEditing || vector == Offset.zero) {
      return;
    }
    final delta = vector * (0.006 * stick.sensitivity);
    final next = Offset(
      (_cursor.dx + delta.dx).clamp(0.0, 1.0),
      (_cursor.dy + delta.dy).clamp(0.0, 1.0),
    );
    _pointerEngine.setCursor(next);
    _sendPointerAt(
      next,
      down: false,
      move: true,
      button: DesktopPointerButton.left,
    );
  }

  void _releaseAllControls() {
    _controlGestureGeneration++;
    for (final actions in _stickActionsDown.values) {
      for (final action in actions.values) {
        _releaseBinding(action);
      }
    }
    _stickActionsDown.clear();
    final keys = _keyRefCounts.keys.toList(growable: false);
    _keyRefCounts.clear();
    for (final key in keys) {
      unawaited(
        _controller.sendInput(DesktopKeyEvent(keyCode: key, down: false)),
      );
    }
    _releaseOverlayMouseButtons();
    if (_zoomHoldActive ||
        _zoomViewportPointers.isNotEmpty ||
        _suppressedTouchPointers.isNotEmpty) {
      _zoomHoldActive = false;
      _zoomViewportPointers.clear();
      _suppressedTouchPointers.clear();
      _zoomHoldStartSpan = 0.0;
      _controlHud.setZoomState(active: false, zoom: _zoom);
    }
    _controlHud.clearTransientState();
  }

  void _handleControlMenu(DesktopControlMenuAction action) {
    switch (action) {
      case DesktopControlMenuAction.keyboard:
        unawaited(_openKeyboard(mode: 'system'));
      case DesktopControlMenuAction.shortcutKeyboard:
        unawaited(_openKeyboard(mode: 'shortcut'));
      case DesktopControlMenuAction.streamSettings:
        if (_controlHud.isSupported) {
          _openNativeSettings(DesktopSettingsTab.stream);
        } else {
          _openContextPanel(DesktopSettingsTab.stream);
        }
      case DesktopControlMenuAction.inputSettings:
        if (_controlHud.isSupported) {
          _openNativeSettings(DesktopSettingsTab.input);
        } else {
          _openContextPanel(DesktopSettingsTab.input);
        }
      case DesktopControlMenuAction.displaySettings:
        if (_controlHud.isSupported) {
          _openNativeSettings(DesktopSettingsTab.display);
        } else {
          _openContextPanel(DesktopSettingsTab.display);
        }
      case DesktopControlMenuAction.profiles:
        _openProfiles();
      case DesktopControlMenuAction.editLayout:
        _releaseAllControls();
        if (!_controlsEditing && !_controlConfig.showGamepad) {
          _saveControlConfig(_controlConfig.copyWith(showGamepad: true));
        }
        setState(() => _controlsEditing = !_controlsEditing);
      case DesktopControlMenuAction.disconnect:
        _disconnect();
    }
  }

  void _bindNativeSettings() {
    _controlHud.setSettingsCallbacks(
      onChanged: _onNativeSettingsChanged,
      onClosed: _onNativeSettingsClosed,
    );
    _controlHud.setKeyboardCallbacks(
      onSendText: _onNativeKeyboardSendText,
      onDelta: _onNativeKeyboardDelta,
      onEnter: _onNativeKeyboardEnter,
      onKeyTap: _onNativeKeyboardKeyTap,
      onClosed: _onNativeKeyboardClosed,
    );
    _controlHud.setProfileCallbacks(
      onSwitch: _onNativeProfileSwitch,
      onSave: _onNativeProfileSave,
      onUpdate: _onNativeProfileUpdate,
      onRename: _onNativeProfileRename,
      onDelete: _onNativeProfileDelete,
      onClosed: _endHudModal,
    );
    _controlHud.setEditorCallbacks(
      onGeometry: _onNativeEditGeometry,
      onMouseRail: _onNativeEditMouseRail,
      onAdd: _onNativeEditAdd,
      onDelete: _onNativeEditDelete,
      onUpdateButton: _onNativeEditUpdateButton,
      onUpdateStick: _onNativeEditUpdateStick,
      onReset: _resetControlLayout,
      onDone: _onNativeEditDone,
    );
    _controlHud.setStatusCallbacks(
      onRetry: () {
        unawaited(
          _controller.disconnect().then((_) {
            if (mounted) unawaited(_controller.connect());
          }),
        );
      },
      onExit: _disconnect,
    );
  }

  Map<String, Object?> _nativeEditorState() {
    final size = MediaQuery.sizeOf(context);
    return <String, Object?>{
      'width': size.width,
      'height': size.height,
      'topInset': 0.0,
      'visible': true,
      'config': _controlConfig.toJson(),
    };
  }

  void _syncNativeEditor() {
    if (!_controlHud.isSupported) return;
    if (_controlsEditing) {
      if (!_nativeEditorOpen) {
        _nativeEditorOpen = true;
        _controlHud.showEditor(state: _nativeEditorState());
      } else {
        _controlHud.updateEditor(state: _nativeEditorState());
      }
    } else if (_nativeEditorOpen) {
      _nativeEditorOpen = false;
      _controlHud.hideEditor();
    }
  }

  void _onNativeEditDone() {
    if (!mounted) return;
    setState(() => _controlsEditing = false);
    if (_nativeEditorOpen) {
      _nativeEditorOpen = false;
      _controlHud.hideEditor();
    }
  }

  void _onNativeEditGeometry(
    String id,
    double x,
    double y,
    double width,
    double height,
  ) {
    final button = _controlConfig.buttons.where((item) => item.id == id);
    if (button.isNotEmpty) {
      _saveControlConfig(
        _controlConfig.withButton(
          button.first.copyWith(
            position: Offset(x, y),
            width: width,
            height: height,
          ),
        ),
      );
      return;
    }
    final stick = _controlConfig.sticks.where((item) => item.id == id);
    if (stick.isNotEmpty) {
      _saveControlConfig(
        _controlConfig.withStick(
          stick.first.copyWith(
            position: Offset(x, y),
            width: width,
            height: height,
          ),
        ),
      );
    }
  }

  void _onNativeEditMouseRail(String side, double x, double y) {
    final next = Offset(x.clamp(0.03, 0.97), y.clamp(0.05, 0.96));
    _saveControlConfig(switch (side) {
      'left' => _controlConfig.copyWith(leftMouse: next),
      'right' => _controlConfig.copyWith(rightMouse: next),
      'zoomHold' => _controlConfig.copyWith(zoomHold: next),
      'systemKeyboard' => _controlConfig.copyWith(systemKeyboard: next),
      'shortcutKeyboard' => _controlConfig.copyWith(shortcutKeyboard: next),
      _ => _controlConfig.copyWith(rightMouse: next),
    });
  }

  void _onNativeEditDelete(String id) {
    _saveControlConfig(
      _controlConfig.buttons.any((item) => item.id == id)
          ? _controlConfig.removeButton(id)
          : _controlConfig.removeStick(id),
    );
  }

  void _onNativeEditAdd(String kind) {
    final index =
        _controlConfig.buttons.length + _controlConfig.sticks.length + 1;
    final position = Offset(
      (0.5 + ((index % 3) - 1) * 0.12).clamp(0.12, 0.88),
      (0.52 + ((index % 2) - 0.5) * 0.14).clamp(0.14, 0.86),
    );
    final id = '${kind}_${DateTime.now().microsecondsSinceEpoch}';
    if (kind == 'circleButton' || kind == 'rectButton') {
      final circle = kind == 'circleButton';
      _saveControlConfig(
        _controlConfig
            .copyWith(showGamepad: true)
            .addButton(
              DesktopControlButton(
                id: id,
                label: circle ? 'A' : 'Key',
                action: const DesktopControlAction.key(0x2c),
                position: position,
                width: circle ? 58 : 110,
                height: circle ? 58 : 48,
                kind: circle
                    ? DesktopControlKind.circleButton
                    : DesktopControlKind.rectButton,
              ),
            ),
      );
      return;
    }
    final controlKind = switch (kind) {
      'dpad' => DesktopControlKind.dpad,
      'lookStick' => DesktopControlKind.lookStick,
      _ => DesktopControlKind.joystick,
    };
    _saveControlConfig(
      _controlConfig
          .copyWith(showGamepad: true)
          .addStick(
            DesktopControlStick(
              id: id,
              label: switch (controlKind) {
                DesktopControlKind.dpad => 'D-pad',
                DesktopControlKind.lookStick => 'Look',
                _ => 'Stick',
              },
              kind: controlKind,
              position: position,
              bindings: controlKind.isLookStick
                  ? DesktopControlConfig.defaults.sticks.first.bindings
                  : DesktopJoystickBindings.defaults,
            ),
          ),
    );
  }

  void _onNativeEditUpdateButton(
    String id,
    String label,
    Map<String, Object?> actionJson,
  ) {
    final button = _controlConfig.buttons.where((item) => item.id == id);
    if (button.isEmpty) return;
    final action = DesktopControlAction.fromJson(actionJson);
    final trimmed = label.trim();
    _saveControlConfig(
      _controlConfig.withButton(
        button.first.copyWith(
          label: trimmed.isEmpty ? button.first.label : trimmed,
          action: action ?? button.first.action,
        ),
      ),
    );
  }

  void _onNativeEditUpdateStick(
    String id,
    String label,
    Map<String, Object?> bindingsJson,
    double deadZone,
    double hysteresis,
    double sensitivity,
    bool invertX,
    bool invertY,
  ) {
    final stick = _controlConfig.sticks.where((item) => item.id == id);
    if (stick.isEmpty) return;
    final trimmed = label.trim();
    _saveControlConfig(
      _controlConfig.withStick(
        stick.first.copyWith(
          label: trimmed.isEmpty ? stick.first.label : trimmed,
          bindings: DesktopJoystickBindings.fromJson(bindingsJson),
          deadZone: deadZone.clamp(0.05, 0.55),
          hysteresis: hysteresis.clamp(0.0, 0.30),
          sensitivity: sensitivity.clamp(0.15, 4.0),
          invertX: invertX,
          invertY: invertY,
        ),
      ),
    );
  }

  Map<String, Object?> _nativeProfilesState(DesktopControlProfileSet set) {
    return <String, Object?>{
      'profiles': <Map<String, Object?>>[
        for (final profile in set.profiles)
          <String, Object?>{
            'id': profile.id,
            'name': profile.name,
            'active': profile.id == set.active.id,
            'buttons': profile.config.buttons.length,
            'sticks': profile.config.sticks.length,
          },
      ],
    };
  }

  void _onNativeProfileSwitch(String id) {
    final current = _controlProfiles;
    if (current == null) return;
    final next = current.activate(id);
    setState(() {
      _controlProfiles = next;
      _controlConfig = next.active.config;
      _controlsEditing = false;
    });
    unawaited(_controlProfileStore.save(next));
    _showToast('已切换配方：${next.active.name}');
  }

  void _onNativeProfileSave(String name) {
    final current = _controlProfiles;
    if (current == null) return;
    final id = 'profile_${DateTime.now().microsecondsSinceEpoch}';
    final next = current
        .withProfile(
          DesktopControlProfile(id: id, name: name, config: _controlConfig),
        )
        .activate(id);
    setState(() {
      _controlProfiles = next;
      _controlConfig = next.active.config;
    });
    unawaited(_controlProfileStore.save(next));
    _controlHud.updateProfiles(state: _nativeProfilesState(next));
    _showToast('配方已保存：$name');
  }

  void _onNativeProfileUpdate() {
    final current = _controlProfiles;
    if (current == null) return;
    final next = current.withProfile(
      current.active.copyWith(config: _controlConfig),
    );
    setState(() => _controlProfiles = next);
    unawaited(_controlProfileStore.save(next));
    _showToast('配方已更新');
  }

  void _onNativeProfileRename(String id, String name) {
    final current = _controlProfiles;
    if (current == null) return;
    final trimmed = name.trim();
    if (trimmed.isEmpty) return;
    final next = current.rename(id, trimmed);
    setState(() => _controlProfiles = next);
    unawaited(_controlProfileStore.save(next));
    _controlHud.updateProfiles(state: _nativeProfilesState(next));
    _showToast('已重命名为：$trimmed');
  }

  void _onNativeProfileDelete(String id) {
    final current = _controlProfiles;
    if (current == null || current.profiles.length <= 1) return;
    final next = current.remove(id);
    setState(() {
      _controlProfiles = next;
      _controlConfig = next.active.config;
    });
    unawaited(_controlProfileStore.save(next));
    _controlHud.updateProfiles(state: _nativeProfilesState(next));
    _showToast('配方已删除');
  }

  void _onNativeKeyboardClosed() {
    final wasShortcut = _shortcutKeyboardOpen;
    _systemKeyboardOpen = false;
    _shortcutKeyboardOpen = false;
    if (wasShortcut) {
      _endHudModal();
    }
    if (mounted) _videoFocus.requestFocus();
  }

  void _enqueueKeyboardAction(Future<void> Function() action) {
    _keyboardSendChain = _keyboardSendChain.then((_) async {
      if (!mounted || !_state.canControl) return;
      await action();
    }).catchError((Object _) {});
  }

  void _onNativeKeyboardSendText(String text, bool sendEnter) {
    if (!_state.canControl) return;
    _enqueueKeyboardAction(() => _sendNativeKeyboardMessage(text, sendEnter));
  }

  Future<void> _sendNativeKeyboardMessage(String text, bool sendEnter) async {
    if (text.isNotEmpty) {
      await _controller.sendText(text);
    }
    if (sendEnter) {
      await _sendNativeKeyTap(0x28);
    }
  }

  void _onNativeKeyboardDelta(int removed, String inserted) {
    if (!_state.canControl) return;
    _enqueueKeyboardAction(() async {
      if (removed > 0) {
        await _sendNativeBackspaces(removed);
      }
      if (inserted.isNotEmpty) {
        await _controller.sendText(inserted);
      }
    });
  }

  Future<void> _sendNativeBackspaces(int count) async {
    for (var i = 0; i < count; i++) {
      await _controller.sendInput(
        const DesktopKeyEvent(keyCode: 0x2a, down: true),
      );
      await _controller.sendInput(
        const DesktopKeyEvent(keyCode: 0x2a, down: false),
      );
    }
  }

  void _onNativeKeyboardEnter() {
    if (!_state.canControl) return;
    _enqueueKeyboardAction(() => _sendNativeKeyTap(0x28));
  }

  void _onNativeKeyboardKeyTap(int hid, List<int> modifiers) {
    if (!_state.canControl) return;
    if (modifiers.isEmpty) {
      _enqueueKeyboardAction(() => _sendNativeKeyTap(hid));
      return;
    }
    _enqueueKeyboardAction(
      () => _sendRemoteShortcut(
        DesktopRemoteShortcut(modifiers: modifiers, keyCode: hid),
      ),
    );
  }

  Future<void> _sendNativeKeyTap(int keyCode) async {
    await _controller.sendInput(DesktopKeyEvent(keyCode: keyCode, down: true));
    await _controller.sendInput(DesktopKeyEvent(keyCode: keyCode, down: false));
  }

  void _onNativeSettingsClosed() {
    _endHudModal();
  }

  void _onNativeSettingsChanged(Map<String, Object?> values) {
    switch (values['type']) {
      case 'hud':
        if (values['performanceHud'] is bool) {
          final visible = values['performanceHud'] as bool;
          setState(() {
            _performanceHud = visible;
            _controlHud.updateTelemetry(
              codec: _state.codec,
              stats: _state.stats,
              visible: visible,
            );
          });
          _persistStreamPreferences();
        }
      case 'stream':
        setState(() {
          _streamSettings = _streamSettings.copyWith(
            width: (values['width'] as num?)?.toInt(),
            height: (values['height'] as num?)?.toInt(),
            fps: (values['fps'] as num?)?.toInt(),
            bitrateKbps: (values['bitrateKbps'] as num?)?.toInt(),
            codecPreference: switch (values['codecPreference']) {
              'h264' => DesktopVideoCodecPreference.h264,
              'h265' => DesktopVideoCodecPreference.h265,
              'pyrowave' => DesktopVideoCodecPreference.pyrowave,
              _ => DesktopVideoCodecPreference.auto,
            },
            displayId: (values['displayId'] as num?)?.toInt(),
          );
          if (values['performanceHud'] is bool) {
            _performanceHud = values['performanceHud'] as bool;
            _controlHud.updateTelemetry(
              codec: _state.codec,
              stats: _state.stats,
              visible: _performanceHud,
            );
          }
        });
        _persistStreamPreferences();
        _applyStreamSettingsAndReconnect();
      case 'input':
        final key = values['key'];
        final value = values['value'];
        switch (key) {
          case 'touchMode':
            if (value is String) {
              _setTouchMode(DesktopTouchMode.values.byName(value));
            }
          case 'remoteOs':
            if (value is String) {
              _setRemoteOsProfile(DesktopRemoteOsProfile.values.byName(value));
            }
          case 'naturalScroll':
            if (value is bool) _setNaturalScroll(value);
          case 'threeFingerDrag':
            if (value is bool) _setThreeFingerDrag(value);
          case 'controlMode':
            if (value is bool) {
              _setControlMode(
                value
                    ? DesktopControlMode.control
                    : DesktopControlMode.viewOnly,
              );
            }
          case 'resetZoom':
            _resetZoom();
          case 'audioMuted':
            if (value is bool) {
              unawaited(_controller.audio?.setAudioMuted(value));
            }
          case 'audioVolume':
            if (value is num) {
              unawaited(_controller.audio?.setAudioVolume(value.toDouble()));
            }
        }
      case 'display':
        final key = values['key'];
        final value = values['value'];
        switch (key) {
          case 'landscape':
            if (value is bool) _setOrientation(value);
          case 'fit':
            if (value is String) {
              _setFit(value == 'cover' ? BoxFit.cover : BoxFit.contain);
            }
          case 'localCursor':
            if (value is bool) _setLocalCursor(value);
          case 'controlOpacity':
            if (value is num) {
              _saveControlConfig(
                _controlConfig.copyWith(controlOpacity: value.toDouble()),
              );
            }
          case 'showControlBorders':
            if (value is bool) {
              _saveControlConfig(
                _controlConfig.copyWith(showControlBorders: value),
              );
            }
          case 'resetControls':
            _resetControlLayout();
        }
    }
  }

  void _resetControlLayout() {
    _releaseAllControls();
    _saveControlConfig(_controlConfig.resetLayoutPreservingVisibility());
    _showToast(
      anyttyText(context, en: 'Controls reset to defaults', zh: '已重置默认控件布局与外观'),
    );
  }

  Map<String, Object?> _nativeSettingsState() {
    final state = _state;
    final audio = _controller.audio?.audioState.value;
    return <String, Object?>{
      'stream': <String, Object?>{
        'width': _streamSettings.width,
        'height': _streamSettings.height,
        'fps': _streamSettings.fps,
        'bitrateKbps': _streamSettings.bitrateKbps,
        'codecPreference': _streamSettings.codecPreference.name,
        'displayId': _streamSettings.displayId,
        'performanceHud': _performanceHud,
      },
      'displays': [
        for (final display in state.displays)
          <String, Object?>{'id': display.id, 'name': display.label},
      ],
      'supportedFps': _supportedFrameRates,
      'pyrowaveSupported': _pyrowaveSupported,
      if (audio != null)
        'audio': <String, Object?>{
          'supported': audio.supported,
          'playing': audio.playing,
          'muted': audio.muted,
          'volume': audio.volume,
          'error': audio.error,
        },
      'streamStats':
          '${state.codec?.toUpperCase() ?? 'AUTO'} · ${state.stats.resolutionLabel} · '
          '${state.stats.fpsLabel} · ${state.stats.bitrateLabel}',
      'input': <String, Object?>{
        'touchMode': _touchMode.name,
        'remoteOs': _remoteOsProfile.name,
        'naturalScroll': _naturalScroll,
        'threeFingerDrag': _threeFingerDrag,
        'controlMode': state.controlMode == DesktopControlMode.control,
        'zoom': _zoom,
      },
      'display': <String, Object?>{
        'landscape': _landscape,
        'fit': _fit == BoxFit.cover ? 'cover' : 'contain',
        'localCursor': _localCursorEnabled,
        'controlOpacity': _controlConfig.controlOpacity,
        'showControlBorders': _controlConfig.showControlBorders,
      },
    };
  }

  void _openNativeSettings(DesktopSettingsTab tab) {
    _releaseAllControls();
    _beginHudModal();
    _controlHud.showSettings(tab: tab.name, state: _nativeSettingsState());
  }

  void _openContextPanel(DesktopSettingsTab tab) {
    _releaseAllControls();
    setState(() {
      _contextTab = tab;
    });
  }

  void _closeContextPanel() {
    if (_contextTab == null) return;
    setState(() => _contextTab = null);
    if (!_systemKeyboardOpen) {
      _videoFocus.requestFocus();
    }
  }

  void _showToast(String message) {
    if (_controlHud.isSupported) {
      _controlHud.showToast(message);
      return;
    }
    _toastTimer?.cancel();
    setState(() => _toast = message);
    _toastTimer = Timer(const Duration(milliseconds: 1800), () {
      if (!mounted) return;
      setState(() => _toast = null);
    });
  }

  void _applyStreamSettingsAndReconnect() {
    _persistStreamPreferences();
    final transport = widget.transport;
    unawaited(_loadSupportedFrameRates(transport));
    unawaited(_loadSupportedCodecs(transport));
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
    _releaseAllControls();
    _releasePointers();
    if (_controlHud.isSupported) {
      _controlHud.updateStatus(const <String, Object?>{'kind': 'hidden'});
      _controlHud.hide();
    }
    setState(() {
      _contextTab = null;
      _controlsEditing = false;
    });
    if (_immersive) {
      setState(() => _immersive = false);
      unawaited(SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge));
    }
    unawaited(
      SystemChrome.setPreferredOrientations(const <DeviceOrientation>[]),
    );
    unawaited(_controller.disconnect());
    if (!mounted) return;
    final router = GoRouter.maybeOf(context);
    if (router != null) {
      final matches = router.routerDelegate.currentConfiguration.matches;
      final previousIsTerminal =
          matches.length >= 2 &&
          matches[matches.length - 2].matchedLocation.startsWith('/terminal/');
      if (previousIsTerminal && router.canPop()) {
        router.pop();
        return;
      }
      final endpointId = widget.endpointId;
      if (endpointId != null && endpointId.isNotEmpty) {
        final label = widget.title;
        final labelQuery = (label != null && label.isNotEmpty)
            ? '?label=${Uri.encodeQueryComponent(label)}'
            : '';
        router.go('/terminal/${Uri.encodeComponent(endpointId)}$labelQuery');
        return;
      }
      if (router.canPop()) {
        router.pop();
        return;
      }
    }
    final navigator = Navigator.of(context);
    if (navigator.canPop()) {
      navigator.pop();
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final state = _state;
    final content = _immersive || _controlHud.isSupported
        ? _buildImmersiveBody(context, palette, state)
        : _buildWindowedBody(context, palette, state);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) _syncNativeEditor();
    });
    return PopScope(
      canPop: true,
      child: Scaffold(
        resizeToAvoidBottomInset: false,
        backgroundColor: _immersive ? Colors.black : palette.background,
        body: Stack(
          fit: StackFit.expand,
          children: [
            content,
            if (!_controlHud.isSupported)
              if (_contextTab case final tab?) _buildSettingsSheet(tab, state),
          ],
        ),
      ),
    );
  }

  Future<void> _openProfiles() async {
    final set = _controlProfiles;
    if (set == null) return;
    _releaseAllControls();
    if (_controlHud.isSupported) {
      _beginHudModal();
      _controlHud.showProfiles(state: _nativeProfilesState(set));
      return;
    }
    _beginHudModal();
    try {
      final choice = await showModalBottomSheet<String>(
        context: context,
        useSafeArea: true,
        isScrollControlled: true,
        builder: (context) => _ProfileSheet(profiles: set),
      );
      if (!mounted || choice == null) return;
      if (choice == 'update') {
        final current = _controlProfiles;
        if (current == null) return;
        final next = current.withProfile(
          current.active.copyWith(config: _controlConfig),
        );
        setState(() => _controlProfiles = next);
        unawaited(_controlProfileStore.save(next));
        _showToast(anyttyText(context, en: 'Profile updated', zh: '配方已更新'));
        return;
      }
      if (choice == 'save') {
        final name = await _askProfileName(
          anyttyText(context, en: 'New profile', zh: '新配方名称'),
          anyttyText(context, en: 'Office', zh: '办公'),
        );
        if (!mounted || name == null) return;
        final current = _controlProfiles;
        if (current == null) return;
        final id = 'profile_${DateTime.now().microsecondsSinceEpoch}';
        final next = current
            .withProfile(
              DesktopControlProfile(id: id, name: name, config: _controlConfig),
            )
            .activate(id);
        setState(() {
          _controlProfiles = next;
          _controlConfig = next.active.config;
        });
        unawaited(_controlProfileStore.save(next));
        _showToast(anyttyText(context, en: 'Profile saved', zh: '配方已保存'));
        return;
      }
      if (choice.startsWith('switch:')) {
        final id = choice.substring('switch:'.length);
        final current = _controlProfiles;
        if (current == null) return;
        final next = current.activate(id);
        setState(() {
          _controlProfiles = next;
          _controlConfig = next.active.config;
          _controlsEditing = false;
        });
        unawaited(_controlProfileStore.save(next));
      }
    } finally {
      _endHudModal();
    }
  }

  Future<String?> _askProfileName(String title, String initial) async {
    final controller = TextEditingController(text: initial);
    final value = await showDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(title),
        content: TextField(
          controller: controller,
          autofocus: true,
          maxLength: 32,
          decoration: InputDecoration(
            hintText: anyttyText(context, en: 'Profile name', zh: '配方名称'),
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(),
            child: Text(anyttyText(context, en: 'Cancel', zh: '取消')),
          ),
          FilledButton(
            onPressed: () => Navigator.of(context).pop(controller.text.trim()),
            child: Text(anyttyText(context, en: 'Save', zh: '保存')),
          ),
        ],
      ),
    );
    controller.dispose();
    return value == null || value.isEmpty ? null : value;
  }

  Widget _buildSettingsSheet(
    DesktopSettingsTab tab,
    DesktopSessionState state,
  ) {
    return DesktopSettingsSheet(
      key: const ValueKey('desktop-settings-sheet'),
      tab: tab,
      streamSettings: _streamSettings,
      stats: state.stats,
      codec: state.codec,
      audio: _controller.audio,
      displays: state.displays,
      selectedDisplayId: _streamSettings.displayId,
      supportedFrameRates: _supportedFrameRates,
      pyrowaveSupported: _pyrowaveSupported,
      showPerformanceHud: _performanceHud,
      touchMode: _touchMode,
      remoteOsProfile: _remoteOsProfile,
      naturalScroll: _naturalScroll,
      threeFingerDrag: _threeFingerDrag,
      controlMode: state.controlMode,
      landscape: _landscape,
      fit: _fit,
      fullscreen: _immersive,
      debugOverlay: _debugOverlay,
      localCursorEnabled: _localCursorEnabled,
      zoom: _zoom,
      onTabChanged: (value) => setState(() => _contextTab = value),
      onClose: _closeContextPanel,
      onStreamSettingsChanged: (value) {
        setState(() => _streamSettings = value);
        _persistStreamPreferences();
      },
      onDisplaySelected: (displayId) {
        setState(() {
          _streamSettings = _streamSettings.copyWith(displayId: displayId);
        });
        _persistStreamPreferences();
      },
      onShowPerformanceHudChanged: (value) {
        setState(() {
          _performanceHud = value;
          _controlHud.updateTelemetry(
            codec: _state.codec,
            stats: _state.stats,
            visible: value,
          );
        });
        _persistStreamPreferences();
      },
      onTouchModeChanged: _setTouchMode,
      onRemoteOsProfileChanged: _setRemoteOsProfile,
      onNaturalScrollChanged: _setNaturalScroll,
      onThreeFingerDragChanged: _setThreeFingerDrag,
      onControlModeChanged: _setControlMode,
      onLandscapeChanged: _setOrientation,
      onFitChanged: _setFit,
      onFullscreenChanged: _setFullscreen,
      onDebugOverlayChanged: (value) => setState(() => _debugOverlay = value),
      onLocalCursorChanged: _setLocalCursor,
      onResetZoom: _resetZoom,
      onApplyStreamSettings: widget.transport is DesktopStreamSettingsTransport
          ? _applyStreamSettingsAndReconnect
          : null,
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
            onSettings: () {
              if (_controlHud.isSupported) {
                _openNativeSettings(DesktopSettingsTab.display);
              } else {
                _openContextPanel(DesktopSettingsTab.display);
              }
            },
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
    final scaleX = style != null && style.desktopWidth > 0
        ? _videoSize.width / style.desktopWidth
        : 1.0;
    final scaleY = style != null && style.desktopHeight > 0
        ? _videoSize.height / style.desktopHeight
        : 1.0;
    final width = (style?.width ?? 18.0) * scaleX;
    final height = (style?.height ?? 18.0) * scaleY;
    final hotspotX = (style?.hotspotX ?? (style?.width ?? 18.0) / 2) * scaleX;
    final hotspotY = (style?.hotspotY ?? (style?.height ?? 18.0) / 2) * scaleY;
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
        if (_controlHud.isSupported) {
          WidgetsBinding.instance.addPostFrameCallback((_) {
            if (mounted) _syncNativeCursor();
          });
        }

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
                            if (!_controlHud.isSupported &&
                                _localCursorEnabled &&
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
            if (state.isBusy && !_controlHud.isSupported)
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
            if (state.phase == DesktopSessionPhase.failed &&
                !_controlHud.isSupported)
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
            if (state.phase == DesktopSessionPhase.closed &&
                !_controlHud.isSupported)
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
            if (_debugOverlay && state.isConnected && !_controlHud.isSupported)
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
            if (state.isConnected)
              Positioned.fill(
                key: const ValueKey('desktop-control-overlay'),
                child: DesktopControlOverlay(
                  config: _controlConfig,
                  editing: _controlsEditing,
                  canControl: state.canControl,
                  suspended: _contextTab != null || _hudModalDepth > 0,
                  onConfigChanged: _saveControlConfig,
                  onAction: _sendControlAction,
                  onStickVector: _onControlStick,
                  onLook: _onControlLook,
                  onMouseButton: _sendOverlayMouseButton,
                  onMenuAction: _handleControlMenu,
                  onReleaseControls: _releaseAllControls,
                  profileName: _controlProfiles?.active.name ?? '默认',
                  hud: _controlHud,
                  zoomScale: _zoom,
                  zoomHoldActive: _zoomHoldActive,
                  onZoomHoldChanged: _setZoomHold,
                  onZoomReset: _resetZoom,
                ),
              ),
            if (!_controlHud.isSupported)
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

final class _ProfileSheet extends StatelessWidget {
  const _ProfileSheet({required this.profiles});

  final DesktopControlProfileSet profiles;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    return SafeArea(
      child: SizedBox(
        height: 380,
        child: Column(
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(18, 14, 18, 8),
              child: Row(
                children: [
                  Expanded(
                    child: Text(
                      anyttyText(context, en: 'Profiles', zh: '配方'),
                      style: TextStyle(
                        color: palette.text,
                        fontSize: 16,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ),
                  Text(
                    profiles.active.name,
                    style: TextStyle(color: palette.accent, fontSize: 11),
                  ),
                ],
              ),
            ),
            Expanded(
              child: ListView(
                children: [
                  for (final profile in profiles.profiles)
                    ListTile(
                      key: ValueKey('desktop-profile-${profile.id}'),
                      leading: Icon(
                        profile.id == profiles.activeId
                            ? Icons.check_circle_rounded
                            : Icons.circle_outlined,
                        color: profile.id == profiles.activeId
                            ? palette.accent
                            : palette.faint,
                        size: 20,
                      ),
                      title: Text(
                        profile.name,
                        style: TextStyle(color: palette.text),
                      ),
                      subtitle: Text(
                        '${profile.config.buttons.length} '
                        '${anyttyText(context, en: 'buttons', zh: '个按键')} · '
                        '${profile.config.sticks.length} '
                        '${anyttyText(context, en: 'sticks', zh: '个摇杆')}',
                        style: TextStyle(color: palette.faint, fontSize: 10),
                      ),
                      onTap: () =>
                          Navigator.of(context).pop('switch:${profile.id}'),
                    ),
                  const Divider(height: 1),
                  ListTile(
                    key: const ValueKey('desktop-profile-save'),
                    leading: Icon(Icons.add_rounded, color: palette.accent),
                    title: Text(
                      anyttyText(
                        context,
                        en: 'Save current layout as…',
                        zh: '保存当前布局为配方…',
                      ),
                      style: TextStyle(color: palette.text),
                    ),
                    onTap: () => Navigator.of(context).pop('save'),
                  ),
                  ListTile(
                    key: const ValueKey('desktop-profile-update'),
                    leading: Icon(Icons.save_outlined, color: palette.muted),
                    title: Text(
                      anyttyText(
                        context,
                        en: 'Update current profile',
                        zh: '更新当前配方',
                      ),
                      style: TextStyle(color: palette.text),
                    ),
                    onTap: () => Navigator.of(context).pop('update'),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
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

final class _DesktopKeyboardSheet extends StatefulWidget {
  const _DesktopKeyboardSheet({
    required this.onSendText,
    required this.onSendKey,
  });

  final Future<void> Function(String text) onSendText;
  final Future<void> Function(int keyCode) onSendKey;

  @override
  State<_DesktopKeyboardSheet> createState() => _DesktopKeyboardSheetState();
}

final class _DesktopKeyboardSheetState extends State<_DesktopKeyboardSheet> {
  final TextEditingController _controller = TextEditingController();
  String _previous = '';

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  void _sendDelta(String value) {
    if (value == _previous) return;
    var prefix = 0;
    final minLength = value.length < _previous.length
        ? value.length
        : _previous.length;
    while (prefix < minLength &&
        value.codeUnitAt(prefix) == _previous.codeUnitAt(prefix)) {
      prefix++;
    }
    final removed = _previous.length - prefix;
    final inserted = value.substring(prefix);
    _previous = value;
    unawaited(_applyDelta(removed, inserted));
  }

  Future<void> _applyDelta(int removed, String inserted) async {
    for (var i = 0; i < removed; i++) {
      await widget.onSendKey(0x2a);
    }
    if (inserted.isNotEmpty) await widget.onSendText(inserted);
  }

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final inset = MediaQuery.viewInsetsOf(context).bottom.clamp(0.0, 320.0);
    return Padding(
      padding: EdgeInsets.fromLTRB(16, 12, 16, 12 + inset),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  anyttyText(context, en: 'Keyboard', zh: '键盘'),
                  style: TextStyle(
                    color: palette.text,
                    fontSize: 16,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ),
              IconButton(
                onPressed: () => Navigator.of(context).pop(),
                icon: const Icon(Icons.keyboard_hide_rounded),
                tooltip: anyttyText(context, en: 'Hide keyboard', zh: '收起键盘'),
              ),
            ],
          ),
          TextField(
            key: const ValueKey('desktop-keyboard-input'),
            controller: _controller,
            autofocus: true,
            maxLines: 1,
            textInputAction: TextInputAction.done,
            onChanged: _sendDelta,
            onSubmitted: (_) {
              unawaited(widget.onSendKey(0x28));
            },
            decoration: InputDecoration(
              hintText: anyttyText(
                context,
                en: 'Typing is sent to the remote desktop',
                zh: '输入内容会实时发送到远端',
              ),
              border: const OutlineInputBorder(),
            ),
          ),
        ],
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
