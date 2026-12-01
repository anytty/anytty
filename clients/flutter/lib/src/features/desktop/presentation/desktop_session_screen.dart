import 'dart:async';

import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../../app/anytty_localizations.dart';
import '../../../app/anytty_theme.dart';
import '../domain/desktop_session.dart';
import '../domain/desktop_transport.dart';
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
  bool _immersive = false;
  _DesktopTouchMode _touchMode = _DesktopTouchMode.direct;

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

  BoxFit get _effectiveFit => _immersive ? BoxFit.contain : _fit;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    // The desktop is the one screen that is useful in landscape. Allow the
    // normal app chrome to rotate with it; restore portrait when leaving so
    // terminal/device-list screens keep their existing behavior.
    unawaited(
      SystemChrome.setPreferredOrientations(const [
        DeviceOrientation.portraitUp,
        DeviceOrientation.landscapeLeft,
        DeviceOrientation.landscapeRight,
      ]),
    );
    _controller = DesktopSessionController(widget.transport)
      ..addListener(_onState);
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
    if (mounted) setState(() {});
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _longPressTimer?.cancel();
    _controller.removeListener(_onState);
    _controller.dispose();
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

  Offset? _normalized(Offset local) {
    if (_videoViewport.isEmpty) return null;
    final video = _videoSize;
    final fitted = applyBoxFit(_effectiveFit, video, _videoViewport);
    final destination = Alignment.center.inscribe(
      fitted.destination,
      Offset.zero & _videoViewport,
    );
    if (!destination.contains(local)) return null;
    final sourceOffset = Offset(
      (video.width - fitted.source.width) / 2,
      (video.height - fitted.source.height) / 2,
    );
    final sourceX =
        sourceOffset.dx +
        (local.dx - destination.left) / destination.width * fitted.source.width;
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
    return Offset(delta.dx / width, delta.dy / height);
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
    unawaited(
      _controller.sendInput(
        DesktopPointerEvent(
          position: position,
          button: button,
          down: down,
          move: move,
        ),
      ),
    );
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
      final button = _mouseButtonFor(event.buttons);
      _mouseButtons[event.pointer] = button;
      _mousePositions[event.pointer] = event.localPosition;
      _sendPointer(event, down: true, move: false, button: button);
      return;
    }
    if (event.kind != PointerDeviceKind.touch) return;
    if (_touchPointer != null) {
      // A second finger in trackpad mode scrolls instead of moving the
      // cursor. Direct touch keeps the simple single-pointer behavior.
      if (_touchMode == _DesktopTouchMode.trackpad && _scrollPointer == null) {
        _scrollPointer = event.pointer;
        _scrollLastPosition = event.localPosition;
        _touchMoved = true;
        _longPressTimer?.cancel();
      }
      return;
    }
    _touchPointer = event.pointer;
    _touchDownPosition = event.localPosition;
    _touchCurrentPosition = event.localPosition;
    _touchButton = null;
    _touchMoved = false;
    if (_touchMode == _DesktopTouchMode.direct) {
      final normalized = _normalized(event.localPosition);
      if (normalized != null) _cursor = normalized;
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
      final button =
          _mouseButtons[event.pointer] ?? _mouseButtonFor(event.buttons);
      _mousePositions[event.pointer] = event.localPosition;
      _sendPointer(event, down: false, move: true, button: button);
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
    if (!_isMouseLike(event)) return;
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
    if (!_state.canControl || event is! PointerScrollEvent) return;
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

  void _toggleFit() {
    setState(() {
      _fit = _fit == BoxFit.contain ? BoxFit.cover : BoxFit.contain;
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

  void _toggleTouchMode() {
    _releasePointers();
    setState(() {
      _touchMode = _touchMode == _DesktopTouchMode.direct
          ? _DesktopTouchMode.trackpad
          : _DesktopTouchMode.direct;
    });
    _videoFocus.requestFocus();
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
      canPop: !_immersive,
      onPopInvokedWithResult: (didPop, result) {
        if (!didPop && _immersive) _toggleFullscreen();
      },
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
        Positioned(
          top: 0,
          left: 0,
          right: 0,
          child: _ImmersiveBar(
            title:
                widget.title ??
                anyttyText(context, en: 'Remote desktop', zh: '远程桌面'),
            state: state,
            touchMode: _touchMode,
            onBack: () => Navigator.of(context).maybePop(),
            onToggleControl: _toggleControl,
            onToggleTouchMode: _toggleTouchMode,
            onExitFullscreen: _toggleFullscreen,
          ),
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
                  child: FittedBox(
                    fit: _effectiveFit,
                    alignment: Alignment.center,
                    child: SizedBox(
                      width: _videoSize.width,
                      height: _videoSize.height,
                      child: widget.transport.buildVideo(context),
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
        if (!_immersive && state.isConnected && !state.isBusy)
          Positioned(
            top: 10,
            left: 10,
            child: _TouchModeBadge(mode: _touchMode, onTap: _toggleTouchMode),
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
  });

  final String title;
  final DesktopSessionState state;
  final VoidCallback onBack;
  final VoidCallback onToggleControl;
  final VoidCallback onToggleFullscreen;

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
                ? anyttyText(context, en: 'Tap where you touch', zh: '点按定位')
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
    required this.onExitFullscreen,
  });

  final String title;
  final DesktopSessionState state;
  final _DesktopTouchMode touchMode;
  final VoidCallback onBack;
  final VoidCallback onToggleControl;
  final VoidCallback onToggleTouchMode;
  final VoidCallback onExitFullscreen;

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
                tooltip: touchMode == _DesktopTouchMode.direct
                    ? anyttyText(context, en: 'Tap where you touch', zh: '点按定位')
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
                key: const ValueKey('desktop-exit-fullscreen'),
                tooltip: anyttyText(context, en: 'Exit fullscreen', zh: '退出全屏'),
                onPressed: onExitFullscreen,
                icon: const Icon(
                  Icons.fullscreen_exit_rounded,
                  color: Colors.white,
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
                    ? anyttyText(context, en: 'Tap', zh: '点按')
                    : anyttyText(context, en: 'Trackpad', zh: '触控板'),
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
