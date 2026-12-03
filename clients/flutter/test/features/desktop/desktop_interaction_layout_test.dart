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
    }) {
      return DesktopPointerEngine(
        config: DesktopPointerEngineConfig(
          mode: mode,
          naturalScroll: naturalScroll,
          scrollInertia: scrollInertia,
          dragLock: dragLock,
        ),
        surface: () => surface,
        onPointer: pointers.add,
        onWheel: wheels.add,
        onCursor: cursors.add,
        onScaleStart: (scale, focal) {},
        onScaleUpdate: (scale, focal) => scales.add(scale),
        onThreeFingerSwipe: swipes.add,
        onThreeFingerCanceled: () => threeFingerCanceled += 1,
      );
    }

    setUp(() {
      pointers = [];
      wheels = [];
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
      engine.pointerDown(1, const Offset(300, 250));
      engine.pointerDown(2, const Offset(380, 250));
      engine.pointerMove(1, const Offset(300, 210));
      engine.pointerMove(2, const Offset(380, 210));
      engine.pointerMove(1, const Offset(300, 180));
      engine.pointerMove(2, const Offset(380, 180));
      expect(wheels, isNotEmpty);
      expect(wheels.first.delta, greaterThan(0));

      final beforeInertia = wheels.length;
      engine.pointerUp(2, const Offset(380, 180));
      engine.pointerUp(1, const Offset(300, 180));
      await tester.pump(const Duration(milliseconds: 200));
      expect(wheels.length, greaterThan(beforeInertia));
      engine.dispose();
    });

    testWidgets('traditional scroll reverses the wheel direction', (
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
      expect(wheels, isNotEmpty);
      expect(wheels.first.delta, lessThan(0));
    });

    testWidgets('pinch reports a local scale factor', (tester) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(400, 250));
      engine.pointerDown(2, const Offset(500, 250));
      engine.pointerMove(1, const Offset(350, 250));
      engine.pointerMove(2, const Offset(550, 250));

      expect(scales, isNotEmpty);
      expect(scales.last, greaterThan(1.5));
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

    testWidgets('three-finger swipe up reports one gesture', (tester) async {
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

      expect(swipes, [DesktopThreeFingerSwipe.up]);
      expect(pointers, isEmpty, reason: 'a swipe is not a click');
      expect(wheels, isEmpty, reason: 'a swipe is not a two-finger scroll');
    });

    testWidgets('three-finger swipe down reports one gesture', (tester) async {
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

      expect(swipes, [DesktopThreeFingerSwipe.down]);
      expect(pointers, isEmpty);
      expect(wheels, isEmpty);
    });

    testWidgets('small or horizontal three-finger motion is ignored', (
      tester,
    ) async {
      final engine = buildEngine();
      addTearDown(engine.dispose);
      engine.pointerDown(1, const Offset(300, 200));
      engine.pointerDown(2, const Offset(380, 200));
      engine.pointerDown(3, const Offset(460, 200));
      engine.pointerMove(1, const Offset(340, 205));
      engine.pointerMove(2, const Offset(420, 205));
      engine.pointerMove(3, const Offset(500, 205));
      engine.pointerUp(1, const Offset(340, 205));
      engine.pointerUp(2, const Offset(420, 205));
      engine.pointerUp(3, const Offset(500, 205));

      expect(swipes, isEmpty);
      expect(pointers, isEmpty);
      expect(wheels, isEmpty);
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
