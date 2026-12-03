import 'dart:async';
import 'dart:math' as math;
import 'dart:ui' show Offset, Size;

import 'package:flutter/foundation.dart' show ValueChanged, VoidCallback;
import 'package:flutter/gestures.dart' show kTouchSlop;

import '../../domain/desktop_session.dart';
import 'desktop_interaction_layout.dart';

/// Behaviour knobs for [DesktopTrackpadEngine].
final class DesktopTrackpadConfig {
  const DesktopTrackpadConfig({
    this.naturalScroll = true,
    this.scrollInertia = true,
    this.movementAcceleration = true,
    this.sensitivity = 1.0,
    this.scrollSensitivity = 1.0,
    this.dragLock = false,
    this.longPressRightClick = true,
    this.twoFingerTapRightClick = true,
    this.threeFingerDrag = false,
    this.threeFingerLookUp = true,
    this.notificationCenterSwipe = true,
    this.longPressDelay = const Duration(milliseconds: 500),
    this.tapWindow = const Duration(milliseconds: 330),
    this.twoFingerTapWindow = const Duration(milliseconds: 350),
    this.tapDragWindow = const Duration(milliseconds: 300),
    this.doubleTapWindow = const Duration(milliseconds: 350),
  });

  final bool naturalScroll;
  final bool scrollInertia;
  final bool movementAcceleration;
  final double sensitivity;
  final double scrollSensitivity;
  final bool dragLock;
  final bool longPressRightClick;
  final bool twoFingerTapRightClick;

  /// Three fingers move the cursor while holding the left button. When false,
  /// three fingers are macOS system swipes (Mission Control/Spaces).
  final bool threeFingerDrag;

  /// Three-finger tap opens Look Up (Cmd+Ctrl+D).
  final bool threeFingerLookUp;

  /// Two fingers entering from the right edge open Notification Center.
  final bool notificationCenterSwipe;

  final Duration longPressDelay;
  final Duration tapWindow;
  final Duration twoFingerTapWindow;
  final Duration tapDragWindow;
  final Duration doubleTapWindow;

  DesktopTrackpadConfig copyWith({
    bool? naturalScroll,
    bool? scrollInertia,
    bool? movementAcceleration,
    double? sensitivity,
    double? scrollSensitivity,
    bool? dragLock,
    bool? longPressRightClick,
    bool? twoFingerTapRightClick,
    bool? threeFingerDrag,
    bool? threeFingerLookUp,
    bool? notificationCenterSwipe,
    Duration? longPressDelay,
    Duration? tapWindow,
    Duration? twoFingerTapWindow,
    Duration? tapDragWindow,
    Duration? doubleTapWindow,
  }) => DesktopTrackpadConfig(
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
    threeFingerLookUp: threeFingerLookUp ?? this.threeFingerLookUp,
    notificationCenterSwipe:
        notificationCenterSwipe ?? this.notificationCenterSwipe,
    longPressDelay: longPressDelay ?? this.longPressDelay,
    tapWindow: tapWindow ?? this.tapWindow,
    twoFingerTapWindow: twoFingerTapWindow ?? this.twoFingerTapWindow,
    tapDragWindow: tapDragWindow ?? this.tapDragWindow,
    doubleTapWindow: doubleTapWindow ?? this.doubleTapWindow,
  );
}

typedef DesktopTrackpadSink = void Function(DesktopTrackpadEvent event);

enum _Mode { idle, one, two, three, multi, ignoring }

enum _TwoLock { scroll, magnify, rotate, edge }

enum _ThreeLock { swipe, drag }

enum _MultiLock { horizontal, vertical, pinch }

final class _Contact {
  _Contact({
    required this.id,
    required this.start,
    required this.position,
    required this.downAt,
  });

  final int id;
  final Offset start;
  Offset position;
  final Duration downAt;
  bool moved = false;
}

final class _Sample {
  const _Sample(this.at, this.point);

  final Duration at;
  final Offset point;
}

/// Full macOS-style trackpad recognizer.
///
/// It consumes raw Flutter pointer events (up to five contacts) and emits
/// semantic [DesktopTrackpadEvent] phases. The macOS host turns those into
/// native CoreGraphics scroll, magnify, rotate and dock-swipe events.
///
/// The state machine follows the same decision rules as a hardware trackpad:
/// * one moving finger -> cursor; tap -> click; hold -> secondary click
/// * two fingers moving together -> scroll
/// * two fingers toward/away -> magnify; around each other -> rotate
/// * two fingers from the right edge -> Notification Center
/// * two-finger tap -> secondary click
/// * three fingers -> system swipe (or drag when enabled); tap -> Look Up
/// * four/five fingers -> Mission Control, Spaces, Launchpad, Show Desktop
final class DesktopTrackpadEngine {
  DesktopTrackpadEngine({
    required this.surface,
    required this.onPointer,
    required this.onCursor,
    required this.onTrackpad,
    this.onThreeFingerCanceled,
    DesktopTrackpadConfig? config,
  }) : _config = config ?? const DesktopTrackpadConfig();

  final DesktopPointerSurface Function() surface;
  final void Function(DesktopPointerEvent event) onPointer;
  final ValueChanged<Offset> onCursor;
  final DesktopTrackpadSink onTrackpad;
  final VoidCallback? onThreeFingerCanceled;

  DesktopTrackpadConfig _config;
  final Map<int, _Contact> _contacts = <int, _Contact>{};
  _Mode _mode = _Mode.idle;
  Offset _cursor = const Offset(0.5, 0.5);
  bool _anchorLocked = false;

  int? _primaryId;
  bool _primaryMoved = false;
  bool _tapDragHeld = false;
  bool _tapDragPending = false;
  DesktopPointerButton? _heldButton;
  Timer? _longPressTimer;
  Duration? _lastTapAt;
  Offset? _lastTapPosition;
  int _clickCount = 0;
  Duration? _dragPrimeAt;

  _TwoLock? _twoLock;
  Offset _twoStartCentroid = Offset.zero;
  double _twoStartDistance = 0;
  double _twoStartAngle = 0;
  Offset _twoLastCentroid = Offset.zero;
  double _twoLastDistance = 0;
  double _twoLastAngle = 0;
  bool _twoTapCandidate = false;
  Duration _twoStartAt = Duration.zero;

  Offset _threeStartCentroid = Offset.zero;
  _ThreeLock? _threeLock;
  DesktopDockSwipeAxis? _threeAxis;
  Offset _threeLastCentroid = Offset.zero;
  Duration _threeStartAt = Duration.zero;

  Offset _multiStartCentroid = Offset.zero;
  double _multiStartSpread = 0;
  Offset _multiLastCentroid = Offset.zero;
  double _multiLastSpread = 0;
  _MultiLock? _multiLock;

  final List<_Sample> _scrollSamples = <_Sample>[];
  Timer? _momentumTimer;
  Duration _now = Duration.zero;

  DesktopTrackpadConfig get config => _config;

  Offset get cursor => _cursor;

  bool get anchorLocked => _anchorLocked;

  void setConfig(DesktopTrackpadConfig value) {
    final releaseDragLock =
        _config.dragLock &&
        !value.dragLock &&
        _heldButton == DesktopPointerButton.left;
    _config = value;
    if (releaseDragLock) {
      _releaseHeldButton(_cursor);
    }
  }

  void setAnchorLocked(bool value) {
    _anchorLocked = value;
    if (value) _cancelLongPress();
  }

  void setCursor(Offset position) => _setCursor(_clamp(position));

  void pointerDown(
    int pointer,
    Offset localPosition, {
    Duration timeStamp = Duration.zero,
  }) {
    _now = timeStamp;
    if (_mode == _Mode.ignoring) return;
    if (_contacts.containsKey(pointer)) return;
    final contact = _Contact(
      id: pointer,
      start: localPosition,
      position: localPosition,
      downAt: timeStamp,
    );
    _contacts[pointer] = contact;

    switch (_contacts.length) {
      case 1:
        _stopMomentum();
        _beginOne(contact);
      case 2:
        _beginTwo(contact);
      case 3:
        _beginThree(contact);
      case 4:
      case 5:
        _beginMulti(contact);
      default:
        _cancelActive();
        _mode = _Mode.ignoring;
    }
  }

  void pointerMove(
    int pointer,
    Offset localPosition, {
    Duration timeStamp = Duration.zero,
  }) {
    _now = timeStamp;
    final contact = _contacts[pointer];
    if (contact == null) return;
    final previous = contact.position;
    final travel = (localPosition - contact.start).distance;
    contact.position = localPosition;
    if (travel > kTouchSlop) contact.moved = true;

    switch (_mode) {
      case _Mode.one:
        if (pointer == _primaryId) {
          _moveOne(contact, previous, localPosition);
        }
      case _Mode.two:
        _updateTwo(timeStamp);
      case _Mode.three:
        _updateThree(timeStamp);
      case _Mode.multi:
        _updateMulti(timeStamp);
      case _Mode.idle:
      case _Mode.ignoring:
        break;
    }
  }

  void pointerUp(
    int pointer,
    Offset localPosition, {
    Duration timeStamp = Duration.zero,
  }) {
    _now = timeStamp;
    final contact = _contacts[pointer];
    if (contact == null) return;
    contact.position = localPosition;
    if ((localPosition - contact.start).distance > kTouchSlop) {
      contact.moved = true;
    }

    switch (_mode) {
      case _Mode.one:
        if (pointer != _primaryId) break;
        _finishOne();
      case _Mode.two:
        _finishTwo(pointer);
      case _Mode.three:
        _finishThree(pointer);
      case _Mode.multi:
        _finishMulti(pointer);
      case _Mode.idle:
      case _Mode.ignoring:
        break;
    }

    _contacts.remove(pointer);
    if (_mode == _Mode.ignoring && _contacts.isEmpty) {
      _mode = _Mode.idle;
    }
    if (_mode == _Mode.two && _contacts.length < 2 && _twoLock != null) {
      _endTwo();
      _mode = _contacts.isEmpty ? _Mode.idle : _Mode.ignoring;
    }
    if (_mode == _Mode.three && _contacts.length < 3 && _threeLock != null) {
      _endThree();
      _mode = _contacts.isEmpty ? _Mode.idle : _Mode.ignoring;
    }
    if (_mode == _Mode.multi && _contacts.length < 4) {
      _endMulti();
      _mode = _contacts.isEmpty ? _Mode.idle : _Mode.ignoring;
    }
    if ((_mode == _Mode.one || _mode == _Mode.two || _mode == _Mode.three) &&
        _contacts.isEmpty) {
      _mode = _Mode.idle;
    }
  }

  void pointerCancel(int pointer) {
    final contact = _contacts[pointer];
    if (contact == null) return;
    if (_mode == _Mode.three && _threeLock == null) {
      onThreeFingerCanceled?.call();
    }
    _cancelActive();
    _contacts.remove(pointer);
    _mode = _contacts.isEmpty ? _Mode.idle : _Mode.ignoring;
  }

  void releaseAll() {
    _cancelLongPress();
    _stopMomentum();
    _releaseHeldButton(_cursor);
    _cancelActive();
    _contacts.clear();
    _mode = _Mode.idle;
  }

  void dispose() {
    _cancelLongPress();
    _stopMomentum();
    _contacts.clear();
    _mode = _Mode.idle;
  }

  void _beginOne(_Contact contact) {
    _mode = _Mode.one;
    _primaryId = contact.id;
    _primaryMoved = false;
    _tapDragHeld = false;
    _tapDragPending = false;
    _heldButton = null;
    _twoLock = null;
    _twoTapCandidate = false;
    _threeLock = null;
    _multiLock = null;

    final primed =
        _dragPrimeAt != null && _now - _dragPrimeAt! <= _config.tapDragWindow;
    _dragPrimeAt = null;
    if (primed && !_anchorLocked) {
      // Do not press yet: a second quick tap is a double click, not a drag.
      // The left button goes down only once the finger actually moves.
      _tapDragPending = true;
      _scheduleLongPress();
      return;
    }
    _scheduleLongPress();
  }

  void _beginTwo(_Contact second) {
    _cancelLongPress();
    _releaseHeldButton(_cursor);
    _primaryMoved = true;
    _tapDragHeld = false;
    _tapDragPending = false;
    _heldButton = null;
    if (_twoLock != null) {
      _endTwo();
    }
    final primary = _contacts.values.first;
    _twoStartCentroid = (primary.position + second.position) / 2;
    _twoLastCentroid = _twoStartCentroid;
    _twoStartDistance = (primary.position - second.position).distance;
    _twoLastDistance = _twoStartDistance;
    _twoStartAngle = _angle(primary.position, second.position);
    _twoLastAngle = _twoStartAngle;
    _twoStartAt = _now;
    _twoLock = null;
    _twoTapCandidate = _config.twoFingerTapRightClick;
    _mode = _Mode.two;
    _scrollSamples
      ..clear()
      ..add(_Sample(_now, _twoStartCentroid));
  }

  void _beginThree(_Contact third) {
    _cancelLongPress();
    _releaseHeldButton(_cursor);
    _primaryMoved = true;
    _tapDragHeld = false;
    _tapDragPending = false;
    _heldButton = null;
    if (_twoLock != null) {
      _endTwo(cancelled: true);
    }
    final points = _contacts.values.toList(growable: false);
    _threeStartCentroid = _centroid(points);
    _threeLastCentroid = _threeStartCentroid;
    _threeStartAt = _now;
    _threeLock = null;
    _mode = _Mode.three;
  }

  void _beginMulti(_Contact contact) {
    _cancelLongPress();
    _releaseHeldButton(_cursor);
    _primaryMoved = true;
    _tapDragHeld = false;
    _tapDragPending = false;
    _heldButton = null;
    if (_threeLock != null) {
      _endThree(cancelled: true);
    }
    if (_multiLock != null) {
      _endMulti(cancelled: true);
    }
    final points = _contacts.values.toList(growable: false);
    _multiStartCentroid = _centroid(points);
    _multiLastCentroid = _multiStartCentroid;
    _multiStartSpread = _spread(points);
    _multiLastSpread = _multiStartSpread;
    _multiLock = null;
    _mode = _Mode.multi;
  }

  void _moveOne(_Contact contact, Offset previous, Offset localPosition) {
    final delta = localPosition - previous;
    final travel = (localPosition - contact.start).distance;
    if (_tapDragPending) {
      if (travel <= kTouchSlop) return;
      _tapDragPending = false;
      _tapDragHeld = true;
      _primaryMoved = true;
      _cancelLongPress();
      _heldButton = DesktopPointerButton.left;
      _sendPointer(
        _cursor,
        button: DesktopPointerButton.left,
        down: true,
        clickCount: 1,
      );
    }
    if (!_primaryMoved && travel > kTouchSlop) {
      _primaryMoved = true;
      _cancelLongPress();
    }
    if (!_primaryMoved && !_tapDragHeld) return;
    if (_anchorLocked) return;

    if (_tapDragHeld || _config.dragLock) {
      if (_heldButton == null) {
        _heldButton = DesktopPointerButton.left;
        _sendPointer(
          _cursor,
          button: DesktopPointerButton.left,
          down: true,
          clickCount: 1,
        );
      }
    }

    final accelerated = _accelerate(delta);
    final normalized = surface().normalizedDelta(accelerated);
    _setCursor(_clamp(_cursor + normalized));
    _sendPointer(
      _cursor,
      button: _heldButton ?? DesktopPointerButton.left,
      move: true,
      clickCount: _clickCount,
    );
  }

  void _finishOne() {
    _cancelLongPress();
    _stopMomentum();
    if (_tapDragHeld) {
      _tapDragHeld = false;
      _releaseHeldButton(_cursor);
      _primaryId = null;
      return;
    }
    _tapDragPending = false;
    if (_primaryMoved) {
      _releaseHeldButton(_cursor);
      _primaryId = null;
      return;
    }
    if (_primaryId != null) {
      final count = _nextClickCount();
      _sendClick(_cursor, DesktopPointerButton.left, count);
      _dragPrimeAt = _now;
      _lastTapPosition = _cursor;
    }
    _primaryId = null;
  }

  void _finishTwo(int pointer) {
    if (_twoLock == null) {
      // Wait for the second finger to lift. Clicking on the first lift would
      // turn a two-finger tap into a right click while the other finger is
      // still resting on the glass.
      if (_contacts.length > 1) return;
      final quick = _now - _twoStartAt <= _config.twoFingerTapWindow;
      if (_twoTapCandidate && quick && !_contacts.values.any((c) => c.moved)) {
        _sendClick(_cursor, DesktopPointerButton.right, 1);
      }
      _twoTapCandidate = false;
      _twoLock = null;
      _mode = _Mode.ignoring;
      return;
    }
    _endTwo();
    _mode = _contacts.isEmpty ? _Mode.idle : _Mode.ignoring;
  }

  void _updateTwo(Duration timeStamp) {
    if (_twoLock == _TwoLock.edge) return;
    final points = _contacts.values.take(2).toList(growable: false);
    if (points.length < 2) return;
    final a = points[0];
    final b = points[1];
    final centroid = (a.position + b.position) / 2;
    final distance = (a.position - b.position).distance;
    final angle = _angle(a.position, b.position);
    if ((a.position - a.start).distance > kTouchSlop ||
        (b.position - b.start).distance > kTouchSlop) {
      _twoTapCandidate = false;
    }

    final panel = _panelSize();
    final decision = math.max(
      10.0,
      math.min(panel.width, panel.height) * 0.018,
    );
    final common = centroid - _twoStartCentroid;
    final da = a.position - a.start;
    final db = b.position - b.start;
    final ma = da.distance;
    final mb = db.distance;

    if (_twoLock == null) {
      // Flutter delivers one pointer move at a time. Wait until both contacts
      // have actually moved before deciding between scroll, pinch and rotate;
      // otherwise the first finger of a normal two-finger scroll is
      // misclassified as a rotation.
      if (ma < 2 || mb < 2) return;
      final axis = b.start - a.start;
      final length = axis.distance;
      final ux = length == 0 ? 0.0 : axis.dx / length;
      final uy = length == 0 ? 0.0 : axis.dy / length;
      final double radial =
          ((da.dx - db.dx) / 2 * ux + (da.dy - db.dy) / 2 * uy).abs();
      final double tangential =
          ((da.dx - db.dx) / 2 * uy - (da.dy - db.dy) / 2 * ux).abs();
      final together =
          ma >= 2 &&
          mb >= 2 &&
          (ma * mb > 0) &&
          (da.dx * db.dx + da.dy * db.dy) / (ma * mb) > 0.5;
      final startEdge = _twoStartCentroid;
      final content = surface().contentRect;
      final edgeZone = content.width * 0.055;
      final nearRightEdge =
          content.width > 0 && (content.right - startEdge.dx).abs() <= edgeZone;
      if (_config.notificationCenterSwipe &&
          nearRightEdge &&
          common.dx < -decision &&
          common.dx.abs() > common.dy.abs() * 2) {
        _twoLock = _TwoLock.edge;
        onTrackpad(
          DesktopTrackpadEvent(
            gesture: DesktopTrackpadGesture.notificationCenter,
            phase: DesktopTrackpadPhase.ended,
            position: _cursor,
          ),
        );
        return;
      }
      if (ma < decision && mb < decision && common.distance < decision) {
        return;
      }
      if (together && common.distance > math.max(radial, tangential)) {
        _twoLock = _TwoLock.scroll;
        _startScrollSamples(centroid);
        _emitScroll(
          _scrollDelta(common * 1.0, fromStart: true),
          DesktopTrackpadPhase.began,
        );
        return;
      }
      if (radial >= tangential && radial > decision * 0.6) {
        _twoLock = _TwoLock.magnify;
        _emitMagnify(
          _twoStartDistance <= 0 ? 0 : distance / _twoStartDistance - 1,
          DesktopTrackpadPhase.began,
        );
        return;
      }
      if (tangential > decision * 0.6) {
        _twoLock = _TwoLock.rotate;
        _emitRotate(
          _counterClockwise(_twoStartAngle, angle),
          DesktopTrackpadPhase.began,
        );
        return;
      }
      return;
    }

    switch (_twoLock) {
      case _TwoLock.scroll:
        final delta = _scrollDelta(
          centroid - _twoLastCentroid,
          fromStart: false,
        );
        _recordScrollSample(centroid);
        if (delta.dx != 0 || delta.dy != 0) {
          _emitScroll(delta, DesktopTrackpadPhase.changed);
        }
      case _TwoLock.magnify:
        if (_twoLastDistance > 0) {
          final value = distance / _twoLastDistance - 1;
          if (value != 0) {
            _emitMagnify(value, DesktopTrackpadPhase.changed);
          }
        }
      case _TwoLock.rotate:
        final value = _counterClockwise(_twoLastAngle, angle);
        if (value != 0) _emitRotate(value, DesktopTrackpadPhase.changed);
      case _TwoLock.edge:
        break;
      case null:
        break;
    }
    _twoLastCentroid = centroid;
    _twoLastDistance = distance;
    _twoLastAngle = angle;
  }

  void _endTwo({bool cancelled = false}) {
    final phase = cancelled
        ? DesktopTrackpadPhase.cancelled
        : DesktopTrackpadPhase.ended;
    switch (_twoLock) {
      case _TwoLock.scroll:
        if (cancelled) {
          _emitScroll(Offset.zero, phase);
        } else {
          final velocity = _scrollVelocity();
          _emitScroll(Offset.zero, phase, velocity: velocity);
          _startMomentum(velocity);
        }
      case _TwoLock.magnify:
        _emitMagnify(0, phase);
      case _TwoLock.rotate:
        _emitRotate(0, phase);
      case _TwoLock.edge:
        break;
      case null:
        break;
    }
    _twoLock = null;
    _twoTapCandidate = false;
    _scrollSamples.clear();
  }

  void _updateThree(Duration timeStamp) {
    final points = _contacts.values.toList(growable: false);
    if (points.length < 3) return;
    final centroid = _centroid(points);
    final delta = centroid - _threeStartCentroid;
    final panel = _panelSize();
    final decision = math.max(14.0, math.min(panel.width, panel.height) * 0.03);

    if (_threeLock == null) {
      if (delta.distance < decision) return;
      if (_config.threeFingerDrag) {
        _threeLock = _ThreeLock.drag;
        _heldButton = DesktopPointerButton.left;
        _sendPointer(
          _cursor,
          button: DesktopPointerButton.left,
          down: true,
          clickCount: 1,
        );
        final normalized = surface().normalizedDelta(delta);
        if (!_anchorLocked) _setCursor(_clamp(_cursor + normalized));
        _sendPointer(
          _cursor,
          button: DesktopPointerButton.left,
          move: true,
          clickCount: 1,
        );
        _threeLastCentroid = centroid;
        return;
      }
      _threeLock = _ThreeLock.swipe;
      _threeLastCentroid = centroid;
      _threeAxis = delta.dx.abs() >= delta.dy.abs()
          ? DesktopDockSwipeAxis.horizontal
          : DesktopDockSwipeAxis.vertical;
      _emitDockSwipe(
        _threeAxis!,
        _dockProgress(_threeAxis!, delta),
        DesktopTrackpadPhase.began,
      );
      return;
    }

    switch (_threeLock) {
      case _ThreeLock.drag:
        final move = centroid - _threeLastCentroid;
        _threeLastCentroid = centroid;
        if (move == Offset.zero) return;
        if (!_anchorLocked) {
          _setCursor(_clamp(_cursor + surface().normalizedDelta(move)));
        }
        _sendPointer(
          _cursor,
          button: DesktopPointerButton.left,
          move: true,
          clickCount: 1,
        );
      case _ThreeLock.swipe:
        final move = centroid - _threeLastCentroid;
        _threeLastCentroid = centroid;
        final axis = _threeAxis ?? DesktopDockSwipeAxis.vertical;
        final progress = _dockProgress(axis, move);
        if (progress != 0) {
          _emitDockSwipe(axis, progress, DesktopTrackpadPhase.changed);
        }
      case null:
        break;
    }
  }

  void _finishThree(int pointer) {
    if (_threeLock == null) {
      if (_contacts.length > 1) return;
      final quick =
          _now - _threeStartAt <= _config.twoFingerTapWindow &&
          _contacts.values.every((c) => (c.position - c.start).distance <= 4);
      if (quick && _config.threeFingerLookUp) {
        onTrackpad(
          DesktopTrackpadEvent(
            gesture: DesktopTrackpadGesture.lookUp,
            phase: DesktopTrackpadPhase.ended,
            position: _cursor,
          ),
        );
      }
      _mode = _Mode.ignoring;
      return;
    }
    _endThree();
    _mode = _contacts.isEmpty ? _Mode.idle : _Mode.ignoring;
  }

  void _endThree({bool cancelled = false}) {
    switch (_threeLock) {
      case _ThreeLock.swipe:
        _emitDockSwipe(
          _threeAxis ?? DesktopDockSwipeAxis.vertical,
          0,
          cancelled
              ? DesktopTrackpadPhase.cancelled
              : DesktopTrackpadPhase.ended,
        );
      case _ThreeLock.drag:
        _releaseHeldButton(_cursor);
      case null:
        break;
    }
    _threeLock = null;
    _threeAxis = null;
  }

  void _updateMulti(Duration timeStamp) {
    final points = _contacts.values.toList(growable: false);
    if (points.length < 4) return;
    final centroid = _centroid(points);
    final spread = _spread(points);
    final panel = _panelSize();
    final decision = math.max(
      10.0,
      math.min(panel.width, panel.height) * 0.015,
    );

    if (_multiLock == null) {
      final travel = (centroid - _multiStartCentroid).distance;
      final spreadChange = spread - _multiStartSpread;
      if (spreadChange.abs() < decision && travel < decision) return;
      if (spreadChange.abs() > travel) {
        _multiLock = _MultiLock.pinch;
      } else if ((centroid - _multiStartCentroid).dy.abs() >=
          (centroid - _multiStartCentroid).dx.abs()) {
        _multiLock = _MultiLock.vertical;
      } else {
        _multiLock = _MultiLock.horizontal;
      }
      final axis = switch (_multiLock!) {
        _MultiLock.horizontal => DesktopDockSwipeAxis.horizontal,
        _MultiLock.vertical => DesktopDockSwipeAxis.vertical,
        _MultiLock.pinch => DesktopDockSwipeAxis.pinch,
      };
      final progress = _multiProgress(
        axis,
        centroid - _multiStartCentroid,
        spreadChange,
        panel,
      );
      _emitDockSwipe(axis, progress, DesktopTrackpadPhase.began);
      _multiLastCentroid = centroid;
      _multiLastSpread = spread;
      return;
    }

    final axis = switch (_multiLock!) {
      _MultiLock.horizontal => DesktopDockSwipeAxis.horizontal,
      _MultiLock.vertical => DesktopDockSwipeAxis.vertical,
      _MultiLock.pinch => DesktopDockSwipeAxis.pinch,
    };
    final progress = _multiProgress(
      axis,
      centroid - _multiLastCentroid,
      spread - _multiLastSpread,
      panel,
    );
    if (progress != 0) {
      _emitDockSwipe(axis, progress, DesktopTrackpadPhase.changed);
    }
    _multiLastCentroid = centroid;
    _multiLastSpread = spread;
  }

  void _finishMulti(int pointer) {
    if (_multiLock == null) {
      _mode = _Mode.ignoring;
      return;
    }
    _endMulti();
    _mode = _contacts.isEmpty ? _Mode.idle : _Mode.ignoring;
  }

  void _endMulti({bool cancelled = false}) {
    final axis = switch (_multiLock) {
      _MultiLock.horizontal => DesktopDockSwipeAxis.horizontal,
      _MultiLock.vertical => DesktopDockSwipeAxis.vertical,
      _MultiLock.pinch => DesktopDockSwipeAxis.pinch,
      null => DesktopDockSwipeAxis.vertical,
    };
    _emitDockSwipe(
      axis,
      0,
      cancelled ? DesktopTrackpadPhase.cancelled : DesktopTrackpadPhase.ended,
    );
    _multiLock = null;
  }

  void _emitDockSwipe(
    DesktopDockSwipeAxis axis,
    double progress,
    DesktopTrackpadPhase phase,
  ) {
    onTrackpad(
      DesktopTrackpadEvent(
        gesture: DesktopTrackpadGesture.dockSwipe,
        phase: phase,
        position: _cursor,
        axis: axis,
        progress: progress,
      ),
    );
  }

  double _dockProgress(DesktopDockSwipeAxis axis, Offset delta) {
    final panel = _panelSize();
    return switch (axis) {
      DesktopDockSwipeAxis.vertical => -delta.dy / (panel.height * 0.45),
      DesktopDockSwipeAxis.horizontal => -delta.dx / (panel.width * 0.45),
      DesktopDockSwipeAxis.pinch => 0,
    };
  }

  double _multiProgress(
    DesktopDockSwipeAxis axis,
    Offset centroidDelta,
    double spreadDelta,
    Size panel,
  ) {
    return switch (axis) {
      DesktopDockSwipeAxis.vertical =>
        -centroidDelta.dy / (panel.height * 0.45),
      DesktopDockSwipeAxis.horizontal =>
        -centroidDelta.dx / (panel.width * 0.45),
      DesktopDockSwipeAxis.pinch => -spreadDelta / (panel.height * 0.35),
    };
  }

  Offset _scrollDelta(Offset delta, {required bool fromStart}) {
    final direction = _config.naturalScroll ? 1.0 : -1.0;
    final scale = _config.scrollSensitivity;
    return Offset(delta.dx * direction * scale, delta.dy * direction * scale);
  }

  void _emitScroll(
    Offset delta,
    DesktopTrackpadPhase phase, {
    Offset velocity = Offset.zero,
  }) {
    onTrackpad(
      DesktopTrackpadEvent(
        gesture: DesktopTrackpadGesture.scroll,
        phase: phase,
        position: _cursor,
        dx: delta.dx,
        dy: delta.dy,
      ),
    );
  }

  void _emitMagnify(double value, DesktopTrackpadPhase phase) {
    onTrackpad(
      DesktopTrackpadEvent(
        gesture: DesktopTrackpadGesture.magnify,
        phase: phase,
        position: _cursor,
        magnification: value,
      ),
    );
  }

  void _emitRotate(double value, DesktopTrackpadPhase phase) {
    onTrackpad(
      DesktopTrackpadEvent(
        gesture: DesktopTrackpadGesture.rotate,
        phase: phase,
        position: _cursor,
        rotation: value,
      ),
    );
  }

  void _startScrollSamples(Offset centroid) {
    _scrollSamples
      ..clear()
      ..add(_Sample(_now, centroid));
  }

  void _recordScrollSample(Offset centroid) {
    _scrollSamples.add(_Sample(_now, centroid));
    final cutoff = _now - const Duration(milliseconds: 120);
    _scrollSamples.removeWhere((sample) => sample.at < cutoff);
  }

  Offset _scrollVelocity() {
    if (_scrollSamples.length < 2) return Offset.zero;
    final first = _scrollSamples.first;
    final last = _scrollSamples.last;
    final elapsed = last.at - first.at;
    if (elapsed <= Duration.zero) return Offset.zero;
    if (_now - last.at > const Duration(milliseconds: 80)) return Offset.zero;
    final delta = last.point - first.point;
    final seconds = elapsed.inMicroseconds / 1e6;
    return delta / seconds * (_config.naturalScroll ? 1 : -1);
  }

  void _startMomentum(Offset velocity) {
    _stopMomentum();
    if (!_config.scrollInertia) return;
    if (velocity.distance < 120) return;
    var current = velocity;
    var started = false;
    _momentumTimer = Timer.periodic(const Duration(milliseconds: 16), (timer) {
      if (!started) {
        started = true;
        _emitMomentum(current, DesktopTrackpadPhase.momentumBegan);
      } else {
        _emitMomentum(current, DesktopTrackpadPhase.momentumChanged);
      }
      current *= 0.92;
      if (current.distance < 18) {
        timer.cancel();
        _momentumTimer = null;
        _emitMomentum(Offset.zero, DesktopTrackpadPhase.momentumEnded);
      }
    });
  }

  void _emitMomentum(Offset velocity, DesktopTrackpadPhase phase) {
    onTrackpad(
      DesktopTrackpadEvent(
        gesture: DesktopTrackpadGesture.scroll,
        phase: phase,
        position: _cursor,
        dx: velocity.dx * 0.016,
        dy: velocity.dy * 0.016,
      ),
    );
  }

  void _stopMomentum() {
    final active = _momentumTimer != null;
    _momentumTimer?.cancel();
    _momentumTimer = null;
    if (active) {
      // Close the host's momentum phase when a new touch interrupts the
      // coast, otherwise macOS can keep the scroll session open.
      _emitMomentum(Offset.zero, DesktopTrackpadPhase.momentumEnded);
    }
  }

  void _scheduleLongPress() {
    _cancelLongPress();
    if (!_config.longPressRightClick) return;
    _longPressTimer = Timer(_config.longPressDelay, () {
      _longPressTimer = null;
      if (_mode != _Mode.one || _primaryMoved) return;
      final position = _cursor;
      _heldButton = DesktopPointerButton.right;
      _primaryMoved = true;
      _sendPointer(
        position,
        button: DesktopPointerButton.right,
        down: true,
        clickCount: 1,
      );
    });
  }

  void _cancelLongPress() {
    _longPressTimer?.cancel();
    _longPressTimer = null;
  }

  int _nextClickCount() {
    final position = _cursor;
    final last = _lastTapAt;
    if (last != null &&
        _now - last <= _config.doubleTapWindow &&
        _lastTapPosition != null &&
        (position - _lastTapPosition!).distance < 0.025) {
      _clickCount = math.min(3, _clickCount + 1);
    } else {
      _clickCount = 1;
    }
    _lastTapAt = _now;
    _lastTapPosition = position;
    return _clickCount;
  }

  Offset _accelerate(Offset delta) {
    final speed = delta.distance;
    if (!_config.movementAcceleration || speed <= 0) {
      return delta * _config.sensitivity;
    }
    final factor =
        1 + (speed / 12).clamp(0.0, 2.0) * 0.35 * _config.sensitivity;
    return delta * factor;
  }

  void _sendClick(Offset position, DesktopPointerButton button, int count) {
    _sendPointer(position, button: button, down: true, clickCount: count);
    _sendPointer(position, button: button, down: false, clickCount: count);
  }

  void _sendPointer(
    Offset position, {
    required DesktopPointerButton button,
    bool down = false,
    bool move = false,
    required int clickCount,
  }) {
    onPointer(
      DesktopPointerEvent(
        position: position,
        button: button,
        down: down,
        move: move,
        clickCount: clickCount,
      ),
    );
  }

  void _releaseHeldButton(Offset position) {
    final button = _heldButton;
    if (button == null) return;
    _heldButton = null;
    _sendPointer(position, button: button, down: false, clickCount: 1);
  }

  void _cancelActive() {
    _cancelLongPress();
    _releaseHeldButton(_cursor);
    if (_twoLock != null) {
      _endTwo();
    }
    if (_threeLock != null) {
      _endThree(cancelled: true);
    }
    if (_multiLock != null) {
      _endMulti(cancelled: true);
    }
    _stopMomentum();
    _twoLock = null;
    _threeLock = null;
    _multiLock = null;
    _primaryId = null;
    _primaryMoved = false;
    _tapDragHeld = false;
    _tapDragPending = false;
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

  Size _panelSize() {
    final size = surface().contentRect.size;
    if (size.width <= 0 || size.height <= 0) {
      return const Size(800, 500);
    }
    return size;
  }

  Offset _centroid(List<_Contact> points) {
    if (points.isEmpty) return Offset.zero;
    var sum = Offset.zero;
    for (final point in points) {
      sum += point.position;
    }
    return sum / points.length.toDouble();
  }

  double _spread(List<_Contact> points) {
    if (points.isEmpty) return 0;
    final center = _centroid(points);
    var sum = 0.0;
    for (final point in points) {
      sum += (point.position - center).distance;
    }
    return sum / points.length;
  }

  double _angle(Offset a, Offset b) =>
      math.atan2(b.dy - a.dy, b.dx - a.dx) * 180 / math.pi;

  double _counterClockwise(double from, double to) {
    var delta = from - to;
    if (delta > 180) delta -= 360;
    if (delta < -180) delta += 360;
    return delta;
  }
}
