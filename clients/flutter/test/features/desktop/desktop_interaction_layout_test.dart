import 'package:anytty_native/src/features/desktop/domain/desktop_session.dart';
import 'package:anytty_native/src/features/desktop/presentation/interaction/desktop_interaction_layout.dart';
import 'package:anytty_native/src/features/desktop/presentation/interaction/desktop_interaction_types.dart';
import 'package:anytty_native/src/features/desktop/presentation/interaction/desktop_pointer_engine.dart';
import 'package:anytty_native/src/features/desktop/presentation/interaction/desktop_remote_gestures.dart';
import 'package:flutter/painting.dart';
import 'package:flutter_test/flutter_test.dart';

void _expectPetalLayout(DesktopInteractionLayout layout, List<Offset> centers) {
  expect(centers, hasLength(5));
  for (final center in centers) {
    final rect = Rect.fromCenter(
      center: center,
      width: kDesktopPetalDiameter,
      height: kDesktopPetalDiameter,
    );
    expect(rect.left, greaterThanOrEqualTo(layout.safeRect.left - 0.01));
    expect(rect.top, greaterThanOrEqualTo(layout.safeRect.top - 0.01));
    expect(rect.right, lessThanOrEqualTo(layout.safeRect.right + 0.01));
    expect(rect.bottom, lessThanOrEqualTo(layout.safeRect.bottom + 0.01));
  }
}

void main() {
  group('DesktopInteractionLayout', () {
    test('computes landscape letterbox rails from applyBoxFit', () {
      final layout = DesktopInteractionLayout(
        viewport: const Size(1000, 500),
        videoSize: const Size(1280, 832),
      );
      final content = layout.contentRect;
      expect(content.width, closeTo(769.23, 0.1));
      expect(content.height, closeTo(500, 0.1));
      expect(layout.leftRail, isNotNull);
      expect(layout.rightRail, isNotNull);
      expect(layout.topBar, isNull);
      expect(layout.bottomBar, isNull);
      expect(layout.contentFills, isFalse);
    });

    test('puts the default anchor in the landscape rail', () {
      final layout = DesktopInteractionLayout(
        viewport: const Size(1000, 500),
        videoSize: const Size(1280, 832),
      );
      final anchor = layout.defaultAnchor;
      final rect = layout.anchorRect(anchor);
      expect(rect.right, lessThanOrEqualTo(layout.contentRect.left + 0.01));
      expect(rect.left, greaterThanOrEqualTo(layout.safeRect.left - 0.01));
      expect(rect.top, greaterThanOrEqualTo(layout.safeRect.top - 0.01));
      expect(rect.bottom, lessThanOrEqualTo(layout.safeRect.bottom + 0.01));
    });

    test('puts the default anchor in the portrait bottom bar', () {
      final layout = DesktopInteractionLayout(
        viewport: const Size(420, 900),
        videoSize: const Size(1280, 832),
      );
      final anchor = layout.defaultAnchor;
      final rect = layout.anchorRect(anchor);
      expect(rect.top, greaterThanOrEqualTo(layout.contentRect.bottom - 0.01));
      expect(rect.left, greaterThanOrEqualTo(layout.safeRect.left - 0.01));
      expect(rect.right, lessThanOrEqualTo(layout.safeRect.right + 0.01));
      expect(rect.bottom, lessThanOrEqualTo(layout.safeRect.bottom + 0.01));
    });

    test('falls back to a safe overlay when cover fills the viewport', () {
      final layout = DesktopInteractionLayout(
        viewport: const Size(800, 600),
        videoSize: const Size(1600, 900),
        fit: BoxFit.cover,
      );
      expect(layout.contentFills, isTrue);
      final rect = layout.anchorRect(layout.defaultAnchor);
      expect(rect.left, greaterThanOrEqualTo(layout.safeRect.left - 0.01));
      expect(rect.top, greaterThanOrEqualTo(layout.safeRect.top - 0.01));
      expect(rect.right, lessThanOrEqualTo(layout.safeRect.right + 0.01));
      expect(rect.bottom, lessThanOrEqualTo(layout.safeRect.bottom + 0.01));
    });

    test('clamps the anchor outside the top gesture band', () {
      final layout = DesktopInteractionLayout(
        viewport: const Size(1000, 500),
        videoSize: const Size(1280, 832),
      );
      final clamped = layout.clampAnchor(const Offset(0, 0));
      expect(clamped.dy, greaterThanOrEqualTo(kDesktopSafeTop + 27));
      expect(clamped.dx, greaterThanOrEqualTo(kDesktopSafeSide + 27));
    });

    test('petal centres stay inside the safe region', () {
      final layout = DesktopInteractionLayout(
        viewport: const Size(420, 900),
        videoSize: const Size(1280, 832),
      );
      final anchor = layout.defaultAnchor;
      final centers = layout.petalCenters(anchor);
      expect(centers, hasLength(5));
      _expectPetalLayout(layout, centers);
    });

    test('petals separate after the anchor is dragged into a corner', () {
      final layouts = [
        DesktopInteractionLayout(
          viewport: const Size(420, 900),
          videoSize: const Size(1280, 832),
        ),
        DesktopInteractionLayout(
          viewport: const Size(1000, 500),
          videoSize: const Size(1280, 832),
        ),
      ];
      for (final layout in layouts) {
        final anchor = layout.clampAnchor(
          Offset(layout.safeRect.left, layout.safeRect.bottom),
        );
        final centers = layout.petalCenters(anchor);
        _expectPetalLayout(layout, centers);
        for (var i = 0; i < centers.length; i++) {
          for (var j = i + 1; j < centers.length; j++) {
            expect(
              (centers[j] - centers[i]).distance,
              greaterThanOrEqualTo(kDesktopPetalDiameter - 0.01),
              reason: 'petals must not overlap near a corner',
            );
          }
        }
      }
    });

    test('pointer surface maps letterbox, zoom and pan', () {
      final layout = DesktopInteractionLayout(
        viewport: const Size(1000, 500),
        videoSize: const Size(1280, 832),
      );
      final surface = layout.pointerSurface();
      expect(surface.toNormalized(const Offset(0, 0)), isNull);
      expect(
        surface.toNormalized(const Offset(500, 250)),
        const Offset(0.5, 0.5),
      );
      expect(
        surface.normalizedDelta(const Offset(80, 50)),
        const Offset(0.104, 0.1),
      );

      final zoomed = layout.pointerSurface(zoom: 2, pan: const Offset(50, 0));
      final normalized = zoomed.toNormalized(const Offset(500, 250));
      expect(normalized, isNotNull);
      // Zooming around the viewport centre keeps the centre fixed even with
      // the pan applied.
      expect(normalized!.dx, closeTo(0.4675, 0.001));
    });
  });

  group('DesktopPointerEngine', () {
    late List<DesktopPointerEvent> pointers;
    late List<DesktopWheelEvent> wheels;
    late List<DesktopTrackpadEvent> trackpad;
    late List<Offset> cursors;
    late List<double> scales;
    late List<DesktopThreeFingerSwipe> swipes;
    late int threeFingerCanceled;
    const surface = DesktopPointerSurface(
      contentRect: Rect.fromLTWH(0, 0, 800, 500),
    );

    DesktopPointerEngine buildEngine({
      DesktopTouchMode mode = DesktopTouchMode.trackpad,
      bool naturalScroll = true,
      bool scrollInertia = true,
      bool dragLock = false,
      bool threeFingerDrag = false,
    }) {
      return DesktopPointerEngine(
        config: DesktopPointerEngineConfig(
          mode: mode,
          naturalScroll: naturalScroll,
          scrollInertia: scrollInertia,
          dragLock: dragLock,
          threeFingerDrag: threeFingerDrag,
        ),
        surface: () => surface,
        onPointer: pointers.add,
        onWheel: wheels.add,
        onCursor: cursors.add,
        onTrackpad: trackpad.add,
        onScaleStart: (scale, focal) {},
        onScaleUpdate: (scale, focal) => scales.add(scale),
        onThreeFingerSwipe: swipes.add,
        onThreeFingerCanceled: () => threeFingerCanceled += 1,
      );
    }

    setUp(() {
      pointers = [];
      wheels = [];
      trackpad = [];
      cursors = [];
      scales = [];
      swipes = [];
      threeFingerCanceled = 0;
    });

    testWidgets('direct tap maps to the absolute point', (tester) async {
      final engine = buildEngine(mode: DesktopTouchMode.direct);
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(200, 125));
      engine.pointerUp(1, const Offset(200, 125));

      expect(pointers, hasLength(2));
      expect(pointers.first.down, isTrue);
      expect(pointers.first.position.dx, closeTo(0.25, 0.001));
      expect(pointers.first.position.dy, closeTo(0.25, 0.001));
      expect(pointers.last.down, isFalse);
    });

    testWidgets('direct drag starts at the down point and moves', (
      tester,
    ) async {
      final engine = buildEngine(mode: DesktopTouchMode.direct);
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(400, 250));
      engine.pointerMove(1, const Offset(480, 300));
      engine.pointerUp(1, const Offset(480, 300));

      expect(pointers.first.down, isTrue);
      expect(pointers.first.position, const Offset(0.5, 0.5));
      final move = pointers.firstWhere((event) => event.move);
      expect(move.position.dx, closeTo(0.6, 0.001));
      expect(pointers.last.down, isFalse);
    });

    testWidgets('trackpad moves relatively with acceleration', (tester) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(100, 100));
      engine.pointerMove(1, const Offset(180, 100));
      engine.pointerUp(1, const Offset(180, 100));

      expect(pointers.where((event) => event.down), isEmpty);
      expect(pointers, hasLength(1));
      expect(pointers.first.move, isTrue);
      expect(engine.cursor.dx, greaterThan(0.5 + 80 / 800));
      expect(engine.cursor.dy, closeTo(0.5, 0.001));
    });

    testWidgets('trackpad tap clicks at the current cursor', (tester) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.setCursor(const Offset(0.25, 0.75));
      engine.pointerDown(1, const Offset(600, 400));
      engine.pointerUp(1, const Offset(600, 400));

      expect(pointers, hasLength(2));
      expect(pointers.first.position, const Offset(0.25, 0.75));
      expect(pointers.first.button, DesktopPointerButton.left);
    });

    testWidgets('anchor lock freezes cursor movement', (tester) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(100, 100));
      engine.pointerMove(1, const Offset(140, 100));
      final frozen = engine.cursor;
      pointers.clear();
      engine.setAnchorLocked(true);
      engine.pointerMove(1, const Offset(240, 100));
      engine.pointerUp(1, const Offset(240, 100));

      expect(engine.cursor, frozen);
      expect(pointers, isEmpty);
    });

    testWidgets('long press sends a right-button drag', (tester) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(400, 250));
      await tester.pump(const Duration(milliseconds: 520));
      expect(pointers.single.button.name, 'right');
      expect(pointers.single.down, isTrue);

      engine.pointerMove(1, const Offset(440, 250));
      engine.pointerUp(1, const Offset(440, 250));
      expect(pointers.every((event) => event.button.name == 'right'), isTrue);
      expect(pointers.last.down, isFalse);
      expect(pointers.last.move, isFalse);
    });

    testWidgets('two-finger tap sends a right click', (tester) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(300, 250));
      engine.pointerDown(2, const Offset(380, 250));
      engine.pointerUp(2, const Offset(380, 250));
      engine.pointerUp(1, const Offset(300, 250));

      expect(pointers, hasLength(2));
      expect(pointers.map((event) => event.button.name).toSet(), {'right'});
    });

    testWidgets('two-finger scroll follows natural direction and inertia', (
      tester,
    ) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(300, 250), timeStamp: Duration.zero);
      engine.pointerDown(
        2,
        const Offset(380, 250),
        timeStamp: const Duration(milliseconds: 4),
      );
      engine.pointerMove(
        1,
        const Offset(300, 210),
        timeStamp: const Duration(milliseconds: 16),
      );
      engine.pointerMove(
        2,
        const Offset(380, 210),
        timeStamp: const Duration(milliseconds: 20),
      );
      engine.pointerMove(
        1,
        const Offset(300, 180),
        timeStamp: const Duration(milliseconds: 32),
      );
      engine.pointerMove(
        2,
        const Offset(380, 180),
        timeStamp: const Duration(milliseconds: 36),
      );
      expect(trackpad, isNotEmpty);
      final began = trackpad.firstWhere(
        (event) => event.phase == DesktopTrackpadPhase.began,
      );
      expect(began.gesture, DesktopTrackpadGesture.scroll);
      expect(began.dy, lessThan(0));

      final beforeInertia = trackpad.length;
      engine.pointerUp(
        2,
        const Offset(380, 180),
        timeStamp: const Duration(milliseconds: 48),
      );
      engine.pointerUp(
        1,
        const Offset(300, 180),
        timeStamp: const Duration(milliseconds: 48),
      );
      await tester.pump(const Duration(milliseconds: 200));
      expect(trackpad.length, greaterThan(beforeInertia));
      expect(
        trackpad.any(
          (event) => event.phase == DesktopTrackpadPhase.momentumBegan,
        ),
        isTrue,
      );
      engine.dispose();
    });

    testWidgets('a new touch closes an active scroll momentum phase', (
      tester,
    ) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(300, 250), timeStamp: Duration.zero);
      engine.pointerDown(
        2,
        const Offset(380, 250),
        timeStamp: const Duration(milliseconds: 4),
      );
      engine.pointerMove(
        1,
        const Offset(300, 210),
        timeStamp: const Duration(milliseconds: 16),
      );
      engine.pointerMove(
        2,
        const Offset(380, 210),
        timeStamp: const Duration(milliseconds: 20),
      );
      engine.pointerMove(
        1,
        const Offset(300, 180),
        timeStamp: const Duration(milliseconds: 32),
      );
      engine.pointerMove(
        2,
        const Offset(380, 180),
        timeStamp: const Duration(milliseconds: 36),
      );
      engine.pointerUp(
        2,
        const Offset(380, 180),
        timeStamp: const Duration(milliseconds: 48),
      );
      engine.pointerUp(
        1,
        const Offset(300, 180),
        timeStamp: const Duration(milliseconds: 48),
      );
      await tester.pump(const Duration(milliseconds: 40));
      expect(
        trackpad.any(
          (event) => event.phase == DesktopTrackpadPhase.momentumBegan,
        ),
        isTrue,
      );

      final before = trackpad.length;
      engine.pointerDown(
        3,
        const Offset(400, 250),
        timeStamp: const Duration(milliseconds: 96),
      );
      expect(
        trackpad
            .skip(before)
            .any((event) => event.phase == DesktopTrackpadPhase.momentumEnded),
        isTrue,
      );
      engine.pointerUp(
        3,
        const Offset(400, 250),
        timeStamp: const Duration(milliseconds: 120),
      );
    });

    testWidgets('traditional scroll reverses the scroll direction', (
      tester,
    ) async {
      final engine = buildEngine(naturalScroll: false, scrollInertia: false);
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(300, 250));
      engine.pointerDown(2, const Offset(380, 250));
      engine.pointerMove(1, const Offset(300, 210));
      engine.pointerMove(2, const Offset(380, 210));
      engine.pointerMove(1, const Offset(300, 180));
      engine.pointerMove(2, const Offset(380, 180));
      expect(trackpad, isNotEmpty);
      final began = trackpad.firstWhere(
        (event) => event.phase == DesktopTrackpadPhase.began,
      );
      expect(began.dy, greaterThan(0));
    });

    testWidgets('pinch sends a native magnify gesture', (tester) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(400, 250));
      engine.pointerDown(2, const Offset(500, 250));
      engine.pointerMove(1, const Offset(350, 250));
      engine.pointerMove(2, const Offset(550, 250));

      expect(scales, isEmpty, reason: 'trackpad pinch goes to the remote app');
      final magnify = trackpad.where(
        (event) => event.gesture == DesktopTrackpadGesture.magnify,
      );
      expect(magnify, isNotEmpty);
      expect(
        magnify
            .firstWhere((event) => event.phase == DesktopTrackpadPhase.began)
            .magnification,
        greaterThan(0.5),
      );
    });

    testWidgets('drag lock holds left for trackpad drags', (tester) async {
      final engine = buildEngine(dragLock: true);
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(100, 100));
      engine.pointerMove(1, const Offset(180, 100));
      expect(pointers.first.down, isTrue);
      expect(pointers.first.button.name, 'left');
      engine.pointerUp(1, const Offset(180, 100));
      expect(pointers.last.down, isFalse);
    });

    testWidgets('three-finger swipe up starts Mission Control dock swipe', (
      tester,
    ) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(300, 300));
      engine.pointerDown(2, const Offset(380, 300));
      engine.pointerDown(3, const Offset(460, 300));
      engine.pointerMove(1, const Offset(300, 200));
      engine.pointerMove(2, const Offset(380, 200));
      engine.pointerMove(3, const Offset(460, 200));
      engine.pointerUp(1, const Offset(300, 200));
      engine.pointerUp(2, const Offset(380, 200));
      engine.pointerUp(3, const Offset(460, 200));

      final dock = trackpad
          .where((event) => event.gesture == DesktopTrackpadGesture.dockSwipe)
          .toList();
      expect(dock, isNotEmpty);
      expect(dock.first.axis, DesktopDockSwipeAxis.vertical);
      expect(dock.first.progress, greaterThan(0));
      expect(dock.last.phase, DesktopTrackpadPhase.ended);
      expect(pointers, isEmpty, reason: 'a swipe is not a click');
      expect(
        trackpad.any((e) => e.gesture == DesktopTrackpadGesture.scroll),
        isFalse,
      );
    });

    testWidgets('cancelled three-finger swipe cancels the host gesture', (
      tester,
    ) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(300, 300));
      engine.pointerDown(2, const Offset(380, 300));
      engine.pointerDown(3, const Offset(460, 300));
      engine.pointerMove(1, const Offset(300, 200));
      engine.pointerMove(2, const Offset(380, 200));
      engine.pointerMove(3, const Offset(460, 200));
      engine.pointerCancel(1);

      final dock = trackpad.where(
        (event) => event.gesture == DesktopTrackpadGesture.dockSwipe,
      );
      expect(dock, isNotEmpty);
      expect(dock.last.phase, DesktopTrackpadPhase.cancelled);
      expect(pointers, isEmpty);
    });

    testWidgets('three-finger swipe down starts App Expose dock swipe', (
      tester,
    ) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(300, 200));
      engine.pointerDown(2, const Offset(380, 200));
      engine.pointerDown(3, const Offset(460, 200));
      engine.pointerMove(1, const Offset(300, 300));
      engine.pointerMove(2, const Offset(380, 300));
      engine.pointerMove(3, const Offset(460, 300));
      engine.pointerUp(1, const Offset(300, 300));
      engine.pointerUp(2, const Offset(380, 300));
      engine.pointerUp(3, const Offset(460, 300));

      final dock = trackpad
          .where((event) => event.gesture == DesktopTrackpadGesture.dockSwipe)
          .toList();
      expect(dock, isNotEmpty);
      expect(dock.first.axis, DesktopDockSwipeAxis.vertical);
      expect(dock.first.progress, lessThan(0));
      expect(pointers, isEmpty);
    });

    testWidgets('three-finger horizontal swipe switches Spaces', (
      tester,
    ) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(300, 200));
      engine.pointerDown(2, const Offset(380, 200));
      engine.pointerDown(3, const Offset(460, 200));
      engine.pointerMove(1, const Offset(200, 200));
      engine.pointerMove(2, const Offset(280, 200));
      engine.pointerMove(3, const Offset(360, 200));
      engine.pointerUp(1, const Offset(200, 200));
      engine.pointerUp(2, const Offset(280, 200));
      engine.pointerUp(3, const Offset(360, 200));

      final dock = trackpad.where(
        (event) => event.gesture == DesktopTrackpadGesture.dockSwipe,
      );
      expect(dock.first.axis, DesktopDockSwipeAxis.horizontal);
      expect(dock.first.progress, greaterThan(0));
    });

    testWidgets('small three-finger motion is ignored', (tester) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(300, 200));
      engine.pointerDown(2, const Offset(380, 200));
      engine.pointerDown(3, const Offset(460, 200));
      engine.pointerMove(1, const Offset(305, 203));
      engine.pointerMove(2, const Offset(385, 203));
      engine.pointerMove(3, const Offset(465, 203));
      engine.pointerUp(1, const Offset(305, 203));
      engine.pointerUp(2, const Offset(385, 203));
      engine.pointerUp(3, const Offset(465, 203));

      expect(trackpad, isEmpty);
      expect(pointers, isEmpty);
    });

    testWidgets('third finger suppresses the two-finger tap right click', (
      tester,
    ) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(300, 200));
      engine.pointerDown(2, const Offset(380, 200));
      engine.pointerDown(3, const Offset(460, 200));
      engine.pointerUp(3, const Offset(460, 200));
      engine.pointerUp(2, const Offset(380, 200));
      engine.pointerUp(1, const Offset(300, 200));

      expect(pointers, isEmpty);
      expect(swipes, isEmpty);
    });

    testWidgets('canceled three-finger gesture reports the platform takeover', (
      tester,
    ) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(300, 200));
      engine.pointerDown(2, const Offset(380, 200));
      engine.pointerDown(3, const Offset(460, 200));
      engine.pointerCancel(1);
      engine.pointerCancel(2);
      engine.pointerCancel(3);

      expect(threeFingerCanceled, 1);
      expect(pointers, isEmpty);
      expect(swipes, isEmpty);
    });

    testWidgets('two-finger rotation sends a native rotate gesture', (
      tester,
    ) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(400, 250));
      engine.pointerDown(2, const Offset(500, 250));
      engine.pointerMove(1, const Offset(400, 200));
      engine.pointerMove(2, const Offset(500, 300));

      final rotate = trackpad.where(
        (event) => event.gesture == DesktopTrackpadGesture.rotate,
      );
      expect(rotate, isNotEmpty);
      expect(
        rotate
            .firstWhere((event) => event.phase == DesktopTrackpadPhase.began)
            .rotation
            .abs(),
        greaterThan(20),
      );
    });

    testWidgets('two fingers from the right edge open Notification Center', (
      tester,
    ) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(760, 250));
      engine.pointerDown(2, const Offset(790, 250));
      engine.pointerMove(1, const Offset(680, 250));
      engine.pointerMove(2, const Offset(710, 250));

      expect(
        trackpad.any(
          (event) => event.gesture == DesktopTrackpadGesture.notificationCenter,
        ),
        isTrue,
      );
      expect(pointers, isEmpty);
    });

    testWidgets('four-finger vertical swipe opens Mission Control', (
      tester,
    ) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      for (var i = 0; i < 4; i++) {
        engine.pointerDown(i + 1, Offset(300 + i * 80, 300));
      }
      for (var i = 0; i < 4; i++) {
        engine.pointerMove(i + 1, Offset(300 + i * 80, 200));
      }

      final dock = trackpad.where(
        (event) => event.gesture == DesktopTrackpadGesture.dockSwipe,
      );
      expect(dock.first.axis, DesktopDockSwipeAxis.vertical);
      expect(dock.first.progress, greaterThan(0));
    });

    testWidgets('four-finger horizontal swipe switches Spaces', (tester) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      for (var i = 0; i < 4; i++) {
        engine.pointerDown(i + 1, Offset(300 + i * 80, 300));
      }
      for (var i = 0; i < 4; i++) {
        engine.pointerMove(i + 1, Offset(220 + i * 80, 300));
      }

      final dock = trackpad.where(
        (event) => event.gesture == DesktopTrackpadGesture.dockSwipe,
      );
      expect(dock.first.axis, DesktopDockSwipeAxis.horizontal);
      expect(dock.first.progress, greaterThan(0));
    });

    testWidgets('four-finger pinch opens Launchpad', (tester) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      const starts = [
        Offset(350, 200),
        Offset(450, 200),
        Offset(350, 300),
        Offset(450, 300),
      ];
      const ends = [
        Offset(375, 225),
        Offset(425, 225),
        Offset(375, 275),
        Offset(425, 275),
      ];
      for (var i = 0; i < 4; i++) {
        engine.pointerDown(i + 1, starts[i]);
      }
      for (var i = 0; i < 4; i++) {
        engine.pointerMove(i + 1, ends[i]);
      }

      final dock = trackpad.where(
        (event) => event.gesture == DesktopTrackpadGesture.dockSwipe,
      );
      expect(dock.first.axis, DesktopDockSwipeAxis.pinch);
      expect(dock.first.progress, greaterThan(0));
    });

    testWidgets('tap then touch-drag holds the left button', (tester) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(400, 250));
      engine.pointerUp(1, const Offset(400, 250));
      pointers.clear();
      engine.pointerDown(
        2,
        const Offset(400, 250),
        timeStamp: const Duration(milliseconds: 120),
      );
      engine.pointerMove(
        2,
        const Offset(480, 250),
        timeStamp: const Duration(milliseconds: 160),
      );
      engine.pointerUp(
        2,
        const Offset(480, 250),
        timeStamp: const Duration(milliseconds: 200),
      );

      expect(pointers.first.down, isTrue);
      expect(pointers.first.button, DesktopPointerButton.left);
      expect(pointers.any((event) => event.move), isTrue);
      expect(pointers.last.down, isFalse);
    });

    testWidgets('double tap reports click count two', (tester) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(400, 250));
      engine.pointerUp(1, const Offset(400, 250));
      engine.pointerDown(
        2,
        const Offset(400, 250),
        timeStamp: const Duration(milliseconds: 160),
      );
      engine.pointerUp(
        2,
        const Offset(400, 250),
        timeStamp: const Duration(milliseconds: 180),
      );

      final downs = pointers.where((event) => event.down).toList();
      expect(downs.map((event) => event.clickCount), [1, 2]);
    });

    testWidgets('three-finger drag mode holds left while moving', (
      tester,
    ) async {
      final engine = buildEngine(threeFingerDrag: true);
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(300, 250));
      engine.pointerDown(2, const Offset(380, 250));
      engine.pointerDown(3, const Offset(460, 250));
      engine.pointerMove(1, const Offset(300, 200));
      engine.pointerMove(2, const Offset(380, 200));
      engine.pointerMove(3, const Offset(460, 200));
      engine.pointerUp(1, const Offset(300, 200));
      engine.pointerUp(2, const Offset(380, 200));
      engine.pointerUp(3, const Offset(460, 200));

      expect(pointers.first.down, isTrue);
      expect(pointers.first.button, DesktopPointerButton.left);
      expect(pointers.last.down, isFalse);
      expect(trackpad, isEmpty);
    });
  });

  group('desktopThreeFingerShortcut', () {
    test('maps macOS vertical swipes to Mission Control and Escape', () {
      final up = desktopThreeFingerShortcut(
        DesktopRemoteOsProfile.macOS,
        DesktopThreeFingerSwipe.up,
      );
      expect(up?.modifiers, [DesktopHidUsage.leftControl]);
      expect(up?.keyCode, DesktopHidUsage.arrowUp);

      final down = desktopThreeFingerShortcut(
        DesktopRemoteOsProfile.macOS,
        DesktopThreeFingerSwipe.down,
      );
      expect(down?.modifiers, isEmpty);
      expect(down?.keyCode, DesktopHidUsage.escape);
    });

    test('maps Windows vertical swipes to Task View and Show desktop', () {
      final up = desktopThreeFingerShortcut(
        DesktopRemoteOsProfile.windows,
        DesktopThreeFingerSwipe.up,
      );
      expect(up?.modifiers, [DesktopHidUsage.leftGui]);
      expect(up?.keyCode, DesktopHidUsage.tab);

      final down = desktopThreeFingerShortcut(
        DesktopRemoteOsProfile.windows,
        DesktopThreeFingerSwipe.down,
      );
      expect(down?.modifiers, [DesktopHidUsage.leftGui]);
      expect(down?.keyCode, DesktopHidUsage.d);
    });

    test('custom profile has no implicit mapping', () {
      expect(
        desktopThreeFingerShortcut(
          DesktopRemoteOsProfile.custom,
          DesktopThreeFingerSwipe.up,
        ),
        isNull,
      );
    });
  });
}
