import 'dart:async';
import 'dart:math' as math;
import 'dart:ui' show Offset;

import 'package:flutter/foundation.dart' show ValueChanged, VoidCallback;
import 'package:flutter/gestures.dart' show kTouchSlop;

import '../../domain/desktop_session.dart';
import 'desktop_interaction_layout.dart';
import 'desktop_interaction_types.dart';
import 'desktop_trackpad_engine.dart';

/// Behaviour knobs for [DesktopPointerEngine].
final class DesktopPointerEngineConfig {
  const DesktopPointerEngineConfig({
    this.mode = DesktopTouchMode.trackpad,
    this.naturalScroll = true,
    this.scrollInertia = true,
    this.movementAcceleration = true,
    this.sensitivity = 1.0,
    this.scrollSensitivity = 1.0,
    this.dragLock = false,
    this.longPressRightClick = true,
    this.twoFingerTapRightClick = true,
    this.threeFingerDrag = false,
    this.longPressDelay = const Duration(milliseconds: 500),
    this.twoFingerTapWindow = const Duration(milliseconds: 350),
  });

  final DesktopTouchMode mode;
  final bool naturalScroll;
  final bool scrollInertia;
  final bool movementAcceleration;
  final double sensitivity;
  final double scrollSensitivity;

  /// When enabled, a trackpad drag holds the left button for its duration.
  final bool dragLock;

  final bool longPressRightClick;
  final bool twoFingerTapRightClick;

  /// When enabled, three fingers move the cursor while holding the left
  /// button instead of opening Mission Control.
  final bool threeFingerDrag;
  final Duration longPressDelay;
  final Duration twoFingerTapWindow;

  DesktopPointerEngineConfig copyWith({
    DesktopTouchMode? mode,
    bool? naturalScroll,
    bool? scrollInertia,
    bool? movementAcceleration,
    double? sensitivity,
    double? scrollSensitivity,
    bool? dragLock,
    bool? longPressRightClick,
    bool? twoFingerTapRightClick,
    bool? threeFingerDrag,
    Duration? longPressDelay,
    Duration? twoFingerTapWindow,
  }) => DesktopPointerEngineConfig(
    mode: mode ?? this.mode,
    naturalScroll: naturalScroll ?? this.naturalScroll,
    scrollInertia: scrollInertia ?? this.scrollInertia,
    movementAcceleration: movementAcceleration ?? this.movementAcceleration,
    sensitivity: sensitivity ?? this.sensitivity,
    scrollSensitivity: scrollSensitivity ?? this.scrollSensitivity,
    dragLock: dragLock ?? this.dragLock,
    longPressRightClick: longPressRightClick ?? this.longPressRightClick,
    twoFingerTapRightClick:
        twoFingerTapRightClick ?? this.twoFingerTapRightClick,
    threeFingerDrag: threeFingerDrag ?? this.threeFingerDrag,
    longPressDelay: longPressDelay ?? this.longPressDelay,
    twoFingerTapWindow: twoFingerTapWindow ?? this.twoFingerTapWindow,
  );
}

typedef DesktopPointerSink = void Function(DesktopPointerEvent event);
typedef DesktopWheelSink = void Function(DesktopWheelEvent event);
typedef DesktopCursorSink = void Function(Offset normalized);
typedef DesktopScaleSink = void Function(double scale, Offset focalPoint);

enum _TwoFingerMode { none, scroll, pinch }

final class _Finger {
  _Finger({required this.pointer, required this.start, required this.position});

  final int pointer;
  final Offset start;
  Offset position;

  double get travelled => (position - start).distance;
}

/// Reusable trackpad/direct touch gesture engine.
///
/// It is deliberately independent of widgets: the screen supplies a
/// [DesktopPointerSurface] mapper, receives normalized [DesktopPointerEvent] and
/// [DesktopWheelEvent] values, and forwards them over the existing input data
/// channel. The same engine can therefore back a future desktop GUI or tests.
///
/// Direct mode keeps the original absolute/tap behavior. Trackpad mode is
/// delegated to [DesktopTrackpadEngine], which emits native scroll, magnify,
/// rotate and dock-swipe frames through [onTrackpad]. Its gesture set includes
/// tap/click counts, tap-drag, two-finger scroll/pinch/rotate, right-edge
/// Notification Center, three/four/five-finger system swipes and optional
/// three-finger drag.
///
/// [onThreeFingerSwipe] remains for the legacy direct-mode path and non-macOS
/// shortcut fallbacks. Hardware mouse input bypasses this engine and stays
/// native.
final class DesktopPointerEngine {
  DesktopPointerEngine({
    DesktopPointerEngineConfig? config,
    required this.surface,
    required this.onPointer,
    required this.onWheel,
    required this.onCursor,
    this.onScaleStart,
    this.onScaleUpdate,
    this.onScaleEnd,
    this.onTrackpad,
    this.onThreeFingerSwipe,
    this.onThreeFingerCanceled,
  }) : _config = config ?? const DesktopPointerEngineConfig() {
    _trackpad = DesktopTrackpadEngine(
      surface: surface,
      onPointer: onPointer,
      onCursor: onCursor,
      onTrackpad: onTrackpad ?? (_) {},
      onThreeFingerCanceled: onThreeFingerCanceled,
      config: _trackpadConfig(_config),
    );
  }

  final DesktopPointerSurface Function() surface;
  final DesktopPointerSink onPointer;
  final DesktopWheelSink onWheel;
  final DesktopCursorSink onCursor;
  final DesktopScaleSink? onScaleStart;
  final DesktopScaleSink? onScaleUpdate;
  final VoidCallback? onScaleEnd;

  /// Native scroll/magnify/rotate/dock-swipe frames used by trackpad mode.
  final DesktopTrackpadSink? onTrackpad;

  /// Reports a completed three-finger vertical swipe. The screen maps this to
  /// the remote OS shortcut for non-macOS hosts.
  final ValueChanged<DesktopThreeFingerSwipe>? onThreeFingerSwipe;

  /// Reports a three-finger touch that the platform canceled before it
  /// completed. On Xiaomi/HyperOS this is commonly the system screenshot
  /// gesture taking over the touch stream.
  final VoidCallback? onThreeFingerCanceled;

  late final DesktopTrackpadEngine _trackpad;

  DesktopPointerEngineConfig _config;
  _Finger? _primary;
  _Finger? _secondary;
  _Finger? _tertiary;
  int? _ignoredPointer;
  final Set<int> _suppressedPointers = <int>{};
  bool _threeFingerArmed = false;
  Offset _threeFingerStart = Offset.zero;
  Offset _cursor = const Offset(0.5, 0.5);
  bool _anchorLocked = false;
  bool _primaryMoved = false;
  bool _multiTapCandidate = false;
  bool _multiTapPending = false;
  bool _primaryHoldsLongPress = false;
  DesktopPointerButton? _heldButton;
  Timer? _longPressTimer;

  _TwoFingerMode _twoMode = _TwoFingerMode.none;
  Duration _twoStartTimestamp = Duration.zero;
  double _twoStartDistance = 0;
  Offset _twoStartMidpoint = Offset.zero;
  Offset _twoLastMidpoint = Offset.zero;
  Duration? _twoLastTimestamp;
  bool _scaleStarted = false;
  double _scrollRemainder = 0;
  double _scrollVelocity = 0;
  Timer? _inertiaTimer;
  int _inertiaTicks = 0;

  DesktopPointerEngineConfig get config => _config;

  Offset get cursor =>
      _config.mode == DesktopTouchMode.trackpad ? _trackpad.cursor : _cursor;

  bool get anchorLocked => _anchorLocked;

  static DesktopTrackpadConfig _trackpadConfig(
    DesktopPointerEngineConfig config,
  ) => DesktopTrackpadConfig(
    naturalScroll: config.naturalScroll,
    scrollInertia: config.scrollInertia,
    movementAcceleration: config.movementAcceleration,
    sensitivity: config.sensitivity,
    scrollSensitivity: config.scrollSensitivity,
    dragLock: config.dragLock,
    longPressRightClick: config.longPressRightClick,
    twoFingerTapRightClick: config.twoFingerTapRightClick,
    threeFingerDrag: config.threeFingerDrag,
    longPressDelay: config.longPressDelay,
    twoFingerTapWindow: config.twoFingerTapWindow,
  );

  void setConfig(DesktopPointerEngineConfig value) {
    final switchingToTrackpad =
        value.mode == DesktopTouchMode.trackpad &&
        _config.mode != DesktopTouchMode.trackpad;
    final switchingToDirect =
        value.mode == DesktopTouchMode.direct &&
        _config.mode == DesktopTouchMode.trackpad;
    final releaseDragLock =
        _config.dragLock &&
        !value.dragLock &&
        _heldButton == DesktopPointerButton.left;
    if (switchingToTrackpad || switchingToDirect) {
      // Do not leave a synthetic button held when the touch model changes
      // between two pointer events.
      releaseAll();
    }
    _config = value;
    _trackpad.setConfig(_trackpadConfig(value));
    if (switchingToTrackpad) {
      _trackpad.setCursor(_cursor);
    } else if (switchingToDirect) {
      _cursor = _trackpad.cursor;
      onCursor(_cursor);
    }
    if (releaseDragLock) {
      _releaseHeldButton(_cursor);
    }
  }

  void setAnchorLocked(bool value) {
    _anchorLocked = value;
    _trackpad.setAnchorLocked(value);
    if (value) {
      _cancelLongPress();
    }
  }

  /// Places the cursor without emitting a pointer event, used when restoring a
  /// session or synchronizing with a host-provided position.
  void setCursor(Offset position) {
    if (_config.mode == DesktopTouchMode.trackpad) {
      _trackpad.setCursor(position);
      return;
    }
    _setCursor(_clamp(position));
  }

  void pointerDown(
    int pointer,
    Offset localPosition, {
    Duration timeStamp = Duration.zero,
  }) {
    if (_config.mode == DesktopTouchMode.trackpad) {
      _trackpad.pointerDown(pointer, localPosition, timeStamp: timeStamp);
      return;
    }
    if (_suppressedPointers.contains(pointer)) return;
    if (_suppressedPointers.isNotEmpty) return;
    if (_ignoredPointer == pointer) return;
    if (_ignoredPointer != null) return;
    if (_primary == null) {
      _stopInertia();
      _primary = _Finger(
        pointer: pointer,
        start: localPosition,
        position: localPosition,
      );
      _primaryMoved = false;
      _multiTapCandidate = false;
      _multiTapPending = false;
      _primaryHoldsLongPress = false;
      _heldButton = null;
      _tertiary = null;
      _threeFingerArmed = false;
      _twoMode = _TwoFingerMode.none;
      _scrollRemainder = 0;
      if (_config.mode == DesktopTouchMode.direct && !_anchorLocked) {
        final normalized = surface().toNormalized(localPosition);
        if (normalized != null) _setCursor(normalized);
      }
      _scheduleLongPress();
      return;
    }
    if (_secondary == null) {
      _cancelLongPress();
      // A second finger turns the gesture into scroll/pinch. If the long-press
      // right click already started, release it before the two-finger gesture.
      final heldLongPress = _primaryHoldsLongPress;
      _releaseHeldButton(_cursor);
      _primaryMoved = true;
      _secondary = _Finger(
        pointer: pointer,
        start: localPosition,
        position: localPosition,
      );
      _multiTapCandidate = !heldLongPress;
      _twoMode = _TwoFingerMode.none;
      _twoStartTimestamp = timeStamp;
      _twoStartDistance = (_primary!.position - localPosition).distance;
      _twoStartMidpoint = (_primary!.position + localPosition) / 2;
      _twoLastMidpoint = _twoStartMidpoint;
      _twoLastTimestamp = null;
      _scaleStarted = false;
      _scrollRemainder = 0;
      _scrollVelocity = 0;
      return;
    }
    if (_tertiary == null) {
      _cancelLongPress();
      // A third finger converts the gesture into a three-finger swipe. It is
      // only valid before two-finger scrolling/pinching has started; otherwise
      // the pointer stream is absorbed without emitting a misleading shortcut.
      final heldLongPress = _primaryHoldsLongPress || _heldButton != null;
      _releaseHeldButton(_cursor);
      _primaryMoved = true;
      _multiTapCandidate = false;
      _multiTapPending = false;
      _tertiary = _Finger(
        pointer: pointer,
        start: localPosition,
        position: localPosition,
      );
      _threeFingerArmed = !heldLongPress && _twoMode == _TwoFingerMode.none;
      _threeFingerStart = _threeFingerMidpoint();
      if (_twoMode == _TwoFingerMode.pinch && _scaleStarted) {
        onScaleEnd?.call();
      }
      _twoMode = _TwoFingerMode.none;
      _scaleStarted = false;
      _scrollRemainder = 0;
      _scrollVelocity = 0;
      _stopInertia();
      return;
    }
    // Four or more fingers are not a supported trackpad gesture. Keep them
    // from turning into clicks while the first three fingers are still down.
    _threeFingerArmed = false;
  }

  void pointerMove(
    int pointer,
    Offset localPosition, {
    Duration timeStamp = Duration.zero,
  }) {
    if (_config.mode == DesktopTouchMode.trackpad) {
      _trackpad.pointerMove(pointer, localPosition, timeStamp: timeStamp);
      return;
    }
    if (_suppressedPointers.contains(pointer)) return;
    if (_ignoredPointer == pointer) return;
    if (_tertiary != null && _secondary != null && _primary != null) {
      if (_primary!.pointer == pointer) {
        _primary!.position = localPosition;
      } else if (_secondary!.pointer == pointer) {
        _secondary!.position = localPosition;
      } else if (_tertiary!.pointer == pointer) {
        _tertiary!.position = localPosition;
      }
      return;
    }
    if (_secondary != null && _primary != null) {
      if (_primary!.pointer == pointer) {
        _primary!.position = localPosition;
      } else if (_secondary!.pointer == pointer) {
        _secondary!.position = localPosition;
      } else {
        return;
      }
      _handleTwoFinger(timeStamp);
      return;
    }
    final primary = _primary;
    if (primary == null || primary.pointer != pointer) return;

    final delta = localPosition - primary.position;
    primary.position = localPosition;
    if (!_primaryMoved && primary.travelled > kTouchSlop) {
      _primaryMoved = true;
      _multiTapCandidate = false;
      _cancelLongPress();
    }

    switch (_config.mode) {
      case DesktopTouchMode.direct:
        _moveDirect(primary, localPosition);
      case DesktopTouchMode.trackpad:
        _moveTrackpad(primary, delta);
    }
  }

  void pointerUp(
    int pointer,
    Offset localPosition, {
    Duration timeStamp = Duration.zero,
  }) {
    if (_config.mode == DesktopTouchMode.trackpad) {
      _trackpad.pointerUp(pointer, localPosition, timeStamp: timeStamp);
      return;
    }
    if (_suppressedPointers.remove(pointer)) return;
    if (_ignoredPointer == pointer) {
      _ignoredPointer = null;
      _finishMultiTap(localPosition);
      return;
    }
    if (_tertiary != null && _secondary != null && _primary != null) {
      final primary = _primary!;
      final secondary = _secondary!;
      final tertiary = _tertiary!;
      if (pointer != primary.pointer &&
          pointer != secondary.pointer &&
          pointer != tertiary.pointer) {
        return;
      }
      final swipe = _threeFingerArmed ? _threeFingerSwipe() : null;
      _suppressedPointers.addAll(
        <int>{primary.pointer, secondary.pointer, tertiary.pointer}
          ..remove(pointer),
      );
      _resetPrimary();
      if (swipe != null) onThreeFingerSwipe?.call(swipe);
      return;
    }
    if (_secondary != null && _primary != null) {
      if (pointer != _primary!.pointer && pointer != _secondary!.pointer) {
        return;
      }
      final duration = _twoElapsed(timeStamp);
      final eligible =
          _multiTapCandidate &&
          _twoMode == _TwoFingerMode.none &&
          duration <= _config.twoFingerTapWindow;
      _finishTwoFinger();
      _ignoredPointer = pointer == _secondary!.pointer
          ? _primary!.pointer
          : _secondary!.pointer;
      _secondary = null;
      _primary = null;
      _multiTapPending = eligible;
      _primaryMoved = false;
      _multiTapCandidate = false;
      return;
    }
    final primary = _primary;
    if (primary == null || primary.pointer != pointer) return;
    _cancelLongPress();
    _stopInertia();

    if (_multiTapPending) {
      _finishMultiTap(localPosition);
      _resetPrimary();
      return;
    }

    if (_primaryHoldsLongPress || _heldButton != null) {
      final position = _positionForRelease(localPosition);
      if (position != null) {
        if (_config.mode == DesktopTouchMode.direct) _setCursor(position);
        _releaseHeldButton(position);
      } else {
        _releaseHeldButton(_cursor);
      }
      _primaryHoldsLongPress = false;
      _resetPrimary();
      return;
    }

    if (!_primaryMoved) {
      final position = _tapPosition(primary, localPosition);
      if (position != null) {
        _setCursorIfDirect(position);
        _emitClick(position, DesktopPointerButton.left);
      }
    }
    _resetPrimary();
  }

  void pointerCancel(int pointer) {
    if (_config.mode == DesktopTouchMode.trackpad) {
      _trackpad.pointerCancel(pointer);
      return;
    }
    if (_suppressedPointers.remove(pointer)) return;
    if (_ignoredPointer == pointer) {
      _ignoredPointer = null;
      _multiTapPending = false;
      return;
    }
    if (_tertiary != null && _secondary != null && _primary != null) {
      final primary = _primary!;
      final secondary = _secondary!;
      final tertiary = _tertiary!;
      if (pointer != primary.pointer &&
          pointer != secondary.pointer &&
          pointer != tertiary.pointer) {
        return;
      }
      final armed = _threeFingerArmed;
      _suppressedPointers.addAll(
        <int>{primary.pointer, secondary.pointer, tertiary.pointer}
          ..remove(pointer),
      );
      _resetPrimary();
      if (armed) onThreeFingerCanceled?.call();
      return;
    }
    if (_secondary != null && _primary != null) {
      _finishTwoFinger();
      _ignoredPointer = pointer == _primary!.pointer
          ? _secondary!.pointer
          : _primary!.pointer;
      _secondary = null;
      _primary = null;
      _multiTapPending = false;
      return;
    }
    if (_primary?.pointer == pointer) {
      _cancelLongPress();
      _releaseHeldButton(_cursor);
      _resetPrimary();
    }
  }

  /// Releases any synthetic button and forgets in-flight touches/scroll.
  void releaseAll() {
    _trackpad.releaseAll();
    _cancelLongPress();
    _stopInertia();
    _releaseHeldButton(_cursor);
    _primary = null;
    _secondary = null;
    _tertiary = null;
    _ignoredPointer = null;
    _suppressedPointers.clear();
    _threeFingerArmed = false;
    _multiTapCandidate = false;
    _multiTapPending = false;
    _primaryHoldsLongPress = false;
    _twoMode = _TwoFingerMode.none;
    _scaleStarted = false;
  }

  void dispose() {
    _trackpad.dispose();
    _cancelLongPress();
    _stopInertia();
    _primary = null;
    _secondary = null;
    _tertiary = null;
    _ignoredPointer = null;
    _suppressedPointers.clear();
    _threeFingerArmed = false;
  }

  void _moveDirect(_Finger primary, Offset localPosition) {
    final normalized = surface().toNormalized(localPosition);
    if (_heldButton != null) {
      if (_anchorLocked) return;
      if (normalized != null) _setCursor(normalized);
      onPointer(
        DesktopPointerEvent(
          position: _cursor,
          button: _heldButton!,
          move: true,
        ),
      );
      return;
    }
    if (!_primaryMoved || _anchorLocked) return;
    final start = surface().toNormalized(primary.start);
    if (start == null) return;
    _setCursor(start);
    _heldButton = DesktopPointerButton.left;
    onPointer(
      DesktopPointerEvent(
        position: _cursor,
        button: DesktopPointerButton.left,
        down: true,
      ),
    );
    if (normalized != null) _setCursor(normalized);
    onPointer(
      DesktopPointerEvent(
        position: _cursor,
        button: DesktopPointerButton.left,
        move: true,
      ),
    );
  }

  void _moveTrackpad(_Finger primary, Offset delta) {
    if (_anchorLocked) return;
    if (!_primaryMoved) return;
    if (_config.dragLock && _heldButton == null && _primaryMoved) {
      _heldButton = DesktopPointerButton.left;
      onPointer(
        DesktopPointerEvent(
          position: _cursor,
          button: DesktopPointerButton.left,
          down: true,
        ),
      );
    }
    final surfaceValue = surface();
    final accelerated = _accelerate(delta);
    _setCursor(_clamp(_cursor + surfaceValue.normalizedDelta(accelerated)));
    onPointer(
      DesktopPointerEvent(
        position: _cursor,
        button: _heldButton ?? DesktopPointerButton.left,
        move: true,
      ),
    );
  }

  Offset _accelerate(Offset delta) {
    final speed = delta.distance;
    if (!_config.movementAcceleration || speed <= 0) {
      return delta * _config.sensitivity;
    }
    // Fast flicks travel further than the same distance moved slowly. The
    // curve is intentionally mild so small corrections stay precise.
    final factor =
        1 +
        (speed / 12).clamp(0.0, 2.0).toDouble() * 0.35 * _config.sensitivity;
    return delta * factor;
  }

  void _handleTwoFinger(Duration timeStamp) {
    final primary = _primary;
    final secondary = _secondary;
    if (primary == null || secondary == null) return;
    final midpoint = (primary.position + secondary.position) / 2;
    final distance = (primary.position - secondary.position).distance;
    final midpointTravelled = (midpoint - _twoStartMidpoint).distance;
    final fingerTravelled = math.max(primary.travelled, secondary.travelled);
    if (fingerTravelled > kTouchSlop || distance > kTouchSlop) {
      _multiTapCandidate = false;
    }

    if (_twoMode == _TwoFingerMode.none) {
      final distanceDelta = (distance - _twoStartDistance).abs();
      if (distanceDelta > 14 && distanceDelta > midpointTravelled * 0.8) {
        _twoMode = _TwoFingerMode.pinch;
        _scaleStarted = true;
        _scrollVelocity = 0;
        onScaleStart?.call(1, midpoint);
      } else if (midpointTravelled > kTouchSlop) {
        _twoMode = _TwoFingerMode.scroll;
        _twoLastMidpoint = midpoint;
        _twoLastTimestamp = timeStamp;
        onScaleEnd?.call();
        _scaleStarted = false;
      }
    }

    switch (_twoMode) {
      case _TwoFingerMode.pinch:
        if (_twoStartDistance <= 0) return;
        onScaleUpdate?.call(distance / _twoStartDistance, midpoint);
      case _TwoFingerMode.scroll:
        final delta = midpoint - _twoLastMidpoint;
        final last = _twoLastTimestamp;
        final elapsed = last == null
            ? 16.0
            : (timeStamp - last).inMicroseconds / 1000;
        _twoLastMidpoint = midpoint;
        _twoLastTimestamp = timeStamp;
        _emitScroll(delta, elapsed <= 0 ? 16.0 : elapsed);
      case _TwoFingerMode.none:
        break;
    }
  }

  void _emitScroll(Offset midpointDelta, double elapsedMs) {
    final direction = _config.naturalScroll ? -1.0 : 1.0;
    _scrollRemainder +=
        midpointDelta.dy * direction * _config.scrollSensitivity * 1.4;
    if (_scrollRemainder.abs() < 0.5) return;
    final amount = _scrollRemainder;
    _scrollRemainder = 0;
    _scrollVelocity = amount / elapsedMs * 16;
    onWheel(DesktopWheelEvent(position: _cursor, delta: amount));
  }

  void _startInertia() {
    final initialVelocity = _scrollVelocity;
    _stopInertia();
    if (!_config.scrollInertia) return;
    var velocity = initialVelocity;
    if (velocity.abs() < 0.8) return;
    _inertiaTicks = 20;
    _inertiaTimer = Timer.periodic(const Duration(milliseconds: 16), (timer) {
      if (_inertiaTicks <= 0 || velocity.abs() < 0.4) {
        timer.cancel();
        _inertiaTimer = null;
        return;
      }
      onWheel(DesktopWheelEvent(position: _cursor, delta: velocity));
      velocity *= 0.86;
      _inertiaTicks -= 1;
    });
  }

  void _stopInertia() {
    _inertiaTimer?.cancel();
    _inertiaTimer = null;
    _inertiaTicks = 0;
    _scrollVelocity = 0;
  }

  void _finishTwoFinger() {
    _cancelLongPress();
    if (_twoMode == _TwoFingerMode.scroll) {
      _startInertia();
    } else if (_scaleStarted) {
      onScaleEnd?.call();
    }
    _scaleStarted = false;
    _twoMode = _TwoFingerMode.none;
    _scrollRemainder = 0;
  }

  Duration _twoElapsed(Duration timeStamp) {
    final elapsed = timeStamp - _twoStartTimestamp;
    return elapsed.isNegative ? Duration.zero : elapsed;
  }

  void _finishMultiTap(Offset localPosition) {
    if (!_multiTapPending) return;
    _multiTapPending = false;
    final position = _config.mode == DesktopTouchMode.direct
        ? (surface().toNormalized(localPosition) ?? _cursor)
        : _cursor;
    _emitClick(position, DesktopPointerButton.right);
  }

  void _scheduleLongPress() {
    _cancelLongPress();
    if (!_config.longPressRightClick) return;
    _longPressTimer = Timer(_config.longPressDelay, () {
      _longPressTimer = null;
      final primary = _primary;
      if (primary == null || _secondary != null || _primaryMoved) return;
      final position = _config.mode == DesktopTouchMode.direct
          ? (surface().toNormalized(primary.position) ??
                surface().toNormalized(primary.start))
          : _cursor;
      if (position == null) return;
      if (_config.mode == DesktopTouchMode.direct) _setCursor(position);
      _heldButton = DesktopPointerButton.right;
      _primaryHoldsLongPress = true;
      _primaryMoved = true;
      _multiTapCandidate = false;
      onPointer(
        DesktopPointerEvent(
          position: position,
          button: DesktopPointerButton.right,
          down: true,
        ),
      );
    });
  }

  void _cancelLongPress() {
    _longPressTimer?.cancel();
    _longPressTimer = null;
  }

  Offset? _tapPosition(_Finger primary, Offset localPosition) {
    if (_config.mode == DesktopTouchMode.trackpad) return _cursor;
    if (_anchorLocked) return _cursor;
    return surface().toNormalized(localPosition) ??
        surface().toNormalized(primary.start);
  }

  Offset? _positionForRelease(Offset localPosition) {
    if (_config.mode == DesktopTouchMode.trackpad) return _cursor;
    if (_anchorLocked) return _cursor;
    return surface().toNormalized(localPosition) ?? _cursor;
  }

  void _emitClick(Offset position, DesktopPointerButton button) {
    onPointer(
      DesktopPointerEvent(position: position, button: button, down: true),
    );
    onPointer(
      DesktopPointerEvent(position: position, button: button, down: false),
    );
  }

  void _releaseHeldButton(Offset position) {
    final button = _heldButton;
    if (button == null) return;
    _heldButton = null;
    _primaryHoldsLongPress = false;
    onPointer(
      DesktopPointerEvent(position: position, button: button, down: false),
    );
  }

  void _setCursorIfDirect(Offset position) {
    if (_config.mode == DesktopTouchMode.direct) _setCursor(position);
  }

  void _setCursor(Offset position) {
    final next = _clamp(position);
    if (next == _cursor) {
      onCursor(next);
      return;
    }
    _cursor = next;
    onCursor(next);
  }

  Offset _clamp(Offset value) => Offset(
    value.dx.clamp(0.0, 1.0).toDouble(),
    value.dy.clamp(0.0, 1.0).toDouble(),
  );

  Offset _threeFingerMidpoint() {
    final primary = _primary!;
    final secondary = _secondary!;
    final tertiary = _tertiary!;
    return (primary.position + secondary.position + tertiary.position) / 3;
  }

  DesktopThreeFingerSwipe? _threeFingerSwipe() {
    if (_primary == null || _secondary == null || _tertiary == null) {
      return null;
    }
    final delta = _threeFingerMidpoint() - _threeFingerStart;
    // Keep the gesture deliberate: a small wiggle while resting three fingers
    // must not toggle Mission Control. The dominant axis wins so a diagonal
    // swipe still has an unambiguous action.
    const threshold = 48.0;
    if (delta.dy.abs() < threshold || delta.dy.abs() < delta.dx.abs()) {
      return null;
    }
    return delta.dy < 0
        ? DesktopThreeFingerSwipe.up
        : DesktopThreeFingerSwipe.down;
  }

  void _resetPrimary() {
    _cancelLongPress();
    _primary = null;
    _secondary = null;
    _tertiary = null;
    _primaryMoved = false;
    _multiTapCandidate = false;
    _multiTapPending = false;
    _primaryHoldsLongPress = false;
    _heldButton = null;
    _threeFingerArmed = false;
    _threeFingerStart = Offset.zero;
    _twoMode = _TwoFingerMode.none;
    _scrollRemainder = 0;
    _ignoredPointer = null;
  }
}
