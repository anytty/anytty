import 'package:anytty_native/src/features/desktop/data/fake_desktop_transport.dart';
import 'package:anytty_native/src/features/desktop/domain/desktop_display.dart';
import 'package:anytty_native/src/features/desktop/domain/desktop_session.dart';
import 'package:anytty_native/src/features/desktop/domain/desktop_transport.dart';
import 'package:anytty_native/src/features/desktop/presentation/desktop_session_screen.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

const _videoSize = Size(1280, 832);

Future<FakeDesktopTransport> _pumpScreen(
  WidgetTester tester,
  Size surface, {
  List<DesktopDisplay> displays = const <DesktopDisplay>[],
}) async {
  tester.view.physicalSize = surface;
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  final fake = FakeDesktopTransport(
    connectDelay: Duration.zero,
    stats: const DesktopSessionStats(fps: 60, width: 1280, height: 832),
    displays: displays,
  );
  await tester.pumpWidget(
    MaterialApp(home: DesktopSessionScreen(transport: fake)),
  );
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 20));
  return fake;
}

final class _AudioTransport implements DesktopTransport, DesktopAudioControls {
  _AudioTransport(this._delegate);

  final FakeDesktopTransport _delegate;
  final ValueNotifier<DesktopAudioState> _audio = ValueNotifier(
    const DesktopAudioState(
      supported: true,
      active: true,
      playing: true,
      trackReceived: true,
      bitrateKbps: 96,
      jitterBufferMs: 60,
      framesDecoded: 500,
      framesPlayed: 480,
    ),
  );

  @override
  ValueListenable<DesktopSessionState> get state => _delegate.state;

  @override
  ValueListenable<DesktopAudioState> get audioState => _audio;

  @override
  Widget buildVideo(BuildContext context) => _delegate.buildVideo(context);

  @override
  Future<void> connect() => _delegate.connect();

  @override
  Future<void> disconnect() => _delegate.disconnect();

  @override
  Future<void> dispose() async {
    _audio.dispose();
    await _delegate.dispose();
  }

  @override
  Future<void> sendInput(DesktopInputEvent event) => _delegate.sendInput(event);

  @override
  Future<void> sendText(String text) => _delegate.sendText(text);

  @override
  Future<void> setControlMode(DesktopControlMode mode) =>
      _delegate.setControlMode(mode);

  @override
  Future<void> setAudioMuted(bool muted) async {
    _audio.value = _audio.value.copyWith(muted: muted);
  }

  @override
  Future<void> setAudioVolume(double volume) async {
    _audio.value = _audio.value.copyWith(volume: volume);
  }
}

Finder get _anchor => find.byKey(const ValueKey('desktop-anchor-puck'));

Future<void> _openPetals(WidgetTester tester) async {
  await tester.tap(_anchor);
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 240));
}

Rect _safeRect(Size surface) =>
    Rect.fromLTRB(18, 34, surface.width - 18, surface.height - 26);

Rect _contentRect(Size surface) {
  final fitted = applyBoxFit(BoxFit.contain, _videoSize, surface);
  return Alignment.center.inscribe(fitted.destination, Offset.zero & surface);
}

void _expectInside(Rect inner, Rect outer, {String? reason}) {
  expect(inner.left, greaterThanOrEqualTo(outer.left - 0.01), reason: reason);
  expect(inner.top, greaterThanOrEqualTo(outer.top - 0.01), reason: reason);
  expect(inner.right, lessThanOrEqualTo(outer.right + 0.01), reason: reason);
  expect(inner.bottom, lessThanOrEqualTo(outer.bottom + 0.01), reason: reason);
}

void main() {
  testWidgets('tapping the anchor opens the petal ring', (tester) async {
    final fake = await _pumpScreen(tester, const Size(1000, 500));
    expect(find.byKey(const ValueKey('desktop-petal-ring')), findsNothing);

    await _openPetals(tester);

    expect(find.byKey(const ValueKey('desktop-petal-ring')), findsOneWidget);
    for (final id in const [
      'stream',
      'input',
      'keyboard',
      'draglock',
      'disconnect',
    ]) {
      expect(find.byKey(ValueKey('desktop-petal-$id')), findsOneWidget);
    }
    expect(
      fake.inputs.whereType<DesktopPointerEvent>(),
      isEmpty,
      reason: 'the anchor menu is local-only',
    );

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('long-pressing the anchor freezes without opening petals', (
    tester,
  ) async {
    final fake = await _pumpScreen(tester, const Size(1000, 500));
    final gesture = await tester.startGesture(tester.getCenter(_anchor));
    await tester.pump(const Duration(milliseconds: 300));

    expect(find.byKey(const ValueKey('desktop-petal-ring')), findsNothing);
    expect(find.byKey(const ValueKey('desktop-anchor-locked')), findsOneWidget);
    expect(fake.inputs.whereType<DesktopPointerEvent>(), isEmpty);

    await gesture.up();
    await tester.pump();
    expect(find.byKey(const ValueKey('desktop-anchor-locked')), findsNothing);
    expect(find.byKey(const ValueKey('desktop-petal-ring')), findsNothing);

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('dragging the anchor moves it without opening petals', (
    tester,
  ) async {
    final fake = await _pumpScreen(tester, const Size(1000, 500));
    final before = tester.getCenter(_anchor);
    final gesture = await tester.startGesture(before);
    await gesture.moveBy(const Offset(55, -25));
    await tester.pump();
    final after = tester.getCenter(_anchor);
    await gesture.up();
    await tester.pump();

    expect(after.dx - before.dx, closeTo(55, 1.5));
    expect(after.dy - before.dy, closeTo(-25, 1.5));
    expect(find.byKey(const ValueKey('desktop-petal-ring')), findsNothing);
    expect(fake.inputs.whereType<DesktopPointerEvent>(), isEmpty);

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('stream and input petals open their matching context panel', (
    tester,
  ) async {
    await _pumpScreen(tester, const Size(1000, 500));

    await _openPetals(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-petal-stream')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 320));

    final panel = find.byKey(const ValueKey('desktop-context-panel'));
    expect(panel, findsOneWidget);
    expect(
      find.byKey(const ValueKey('desktop-stream-bitrate')),
      findsOneWidget,
    );
    final rect = tester.getRect(panel);
    final safe = _safeRect(const Size(1000, 500));
    expect(
      rect.right,
      closeTo(1000, 0.5),
      reason: 'panel uses the full phone width',
    );
    expect(rect.top, closeTo(safe.top, 0.5));
    expect(rect.left, greaterThan(0), reason: 'panel is a side sheet');
    expect(
      rect.width,
      lessThan(safe.width),
      reason: 'panel leaves video visible',
    );
    expect(
      find.byKey(const ValueKey('desktop-petal-ring')),
      findsNothing,
      reason: 'no persistent rail next to the petals',
    );

    await tester.tap(find.byKey(const ValueKey('desktop-context-tab-input')));
    await tester.pump();
    expect(
      find.byKey(const ValueKey('desktop-input-mode-trackpad')),
      findsOneWidget,
    );
    await tester.tap(find.byKey(const ValueKey('desktop-context-close')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 240));

    await _openPetals(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-petal-input')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 320));
    expect(
      find.byKey(const ValueKey('desktop-input-mode-trackpad')),
      findsOneWidget,
    );

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('stream panel can choose a host display', (tester) async {
    const displays = <DesktopDisplay>[
      DesktopDisplay(
        id: 1,
        name: 'Built-in Retina Display',
        width: 1710,
        height: 1112,
        primary: true,
      ),
      DesktopDisplay(
        id: 2,
        name: 'DELL S2722QC',
        x: -224,
        y: -1296,
        width: 2304,
        height: 1296,
      ),
    ];
    await _pumpScreen(tester, const Size(1000, 500), displays: displays);

    await _openPetals(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-petal-stream')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 320));

    final picker = find.byKey(const ValueKey('desktop-display-picker'));
    expect(picker, findsOneWidget);
    await tester.tap(picker);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 320));

    expect(
      find.byKey(const ValueKey('desktop-display-default')),
      findsOneWidget,
    );
    expect(find.byKey(const ValueKey('desktop-display-1')), findsOneWidget);
    expect(find.byKey(const ValueKey('desktop-display-2')), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('desktop-display-2')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 320));
    expect(find.text('DELL S2722QC'), findsOneWidget);

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('stream panel exposes system audio controls', (tester) async {
    tester.view.physicalSize = const Size(1000, 500);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final fake = _AudioTransport(
      FakeDesktopTransport(
        connectDelay: Duration.zero,
        stats: const DesktopSessionStats(fps: 30, width: 1280, height: 832),
      ),
    );
    await tester.pumpWidget(
      MaterialApp(home: DesktopSessionScreen(transport: fake)),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 20));

    await _openPetals(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-petal-stream')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 320));

    final mute = find.byKey(const ValueKey('desktop-audio-mute'));
    expect(mute, findsOneWidget);
    expect(find.byKey(const ValueKey('desktop-audio-volume')), findsOneWidget);
    await tester.ensureVisible(mute);
    await tester.pump();
    await tester.tap(mute);
    await tester.pump();
    expect(fake.audioState.value.muted, isTrue);

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('action menu stays in the safe area and clear of the anchor', (
    tester,
  ) async {
    for (final surface in const [Size(1000, 500), Size(420, 900)]) {
      await _pumpScreen(tester, surface);
      final safe = _safeRect(surface);
      final anchor = tester.getRect(_anchor);
      await _openPetals(tester);

      final menu = tester.getRect(
        find.byKey(const ValueKey('desktop-petal-menu')),
      );
      _expectInside(menu, safe, reason: 'menu respects gesture insets');
      expect(
        menu.overlaps(anchor),
        isFalse,
        reason: 'menu never covers the anchor puck',
      );

      await tester.pumpWidget(const SizedBox());
    }
  });

  testWidgets('anchor and petals stay inside landscape safe letterbox', (
    tester,
  ) async {
    const surface = Size(1000, 500);
    await _pumpScreen(tester, surface);
    final safe = _safeRect(surface);
    final content = _contentRect(surface);
    final anchorRect = tester.getRect(_anchor);

    _expectInside(anchorRect, safe, reason: 'anchor respects gesture insets');
    expect(
      anchorRect.right,
      lessThanOrEqualTo(content.left + 0.5),
      reason: 'landscape anchor uses the left letterbox rail',
    );

    await _openPetals(tester);
    for (final id in const [
      'stream',
      'input',
      'keyboard',
      'draglock',
      'disconnect',
    ]) {
      final rect = tester.getRect(find.byKey(ValueKey('desktop-petal-$id')));
      _expectInside(rect, safe, reason: 'petal $id respects gesture insets');
    }

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('anchor uses the bottom letterbox bar in portrait', (
    tester,
  ) async {
    const surface = Size(420, 900);
    await _pumpScreen(tester, surface);
    final safe = _safeRect(surface);
    final content = _contentRect(surface);
    final anchorRect = tester.getRect(_anchor);

    _expectInside(anchorRect, safe, reason: 'anchor respects gesture insets');
    expect(
      anchorRect.top,
      greaterThanOrEqualTo(content.bottom - 0.5),
      reason: 'portrait anchor uses the bottom letterbox bar',
    );

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('direct taps are absolute and trackpad drags are relative', (
    tester,
  ) async {
    final fake = await _pumpScreen(tester, const Size(1000, 500));
    await _openPetals(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-petal-input')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 320));
    await tester.tap(find.byKey(const ValueKey('desktop-input-mode-direct')));
    await tester.pump();
    await tester.tap(find.byKey(const ValueKey('desktop-context-close')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 240));
    final video = find.byKey(const ValueKey('fake-desktop-video'));

    final directPoint =
        tester.getRect(video).topLeft +
        Offset(
          tester.getRect(video).width * 0.75,
          tester.getRect(video).height * 0.25,
        );
    await tester.tapAt(directPoint);
    await tester.pump();
    final direct = fake.inputs.whereType<DesktopPointerEvent>().last;
    expect(direct.position.dx, closeTo(0.75, 0.01));
    expect(direct.position.dy, closeTo(0.25, 0.01));

    await _openPetals(tester);
    await tester.tap(find.byKey(const ValueKey('desktop-petal-input')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 320));
    await tester.tap(find.byKey(const ValueKey('desktop-input-mode-trackpad')));
    await tester.pump();
    await tester.tap(find.byKey(const ValueKey('desktop-context-close')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 240));

    final center = tester.getCenter(video);
    final drag = await tester.startGesture(center);
    await drag.moveBy(const Offset(90, 0));
    await tester.pump();
    await drag.up();
    await tester.pump();

    final moves = fake.inputs
        .whereType<DesktopPointerEvent>()
        .where((event) => event.move)
        .toList();
    expect(moves, isNotEmpty);
    expect(moves.where((event) => event.down), isEmpty);
    expect(moves.last.position.dx, greaterThan(0.55));

    fake.inputs.clear();
    await tester.tapAt(tester.getRect(video).topLeft + const Offset(20, 20));
    await tester.pump();
    final trackpadTap = fake.inputs.whereType<DesktopPointerEvent>().first;
    expect(
      trackpadTap.position.dx,
      greaterThan(0.55),
      reason: 'a trackpad tap clicks at the relative cursor, not the finger',
    );

    await tester.pumpWidget(const SizedBox());
  });
}
