import 'package:anytty_native/src/features/desktop/data/fake_desktop_transport.dart';
import 'package:anytty_native/src/features/desktop/domain/desktop_session.dart';
import 'package:anytty_native/src/features/desktop/presentation/desktop_session_screen.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  testWidgets('desktop preview connects, renders and sends taps', (
    tester,
  ) async {
    final fake = FakeDesktopTransport(connectDelay: Duration.zero);
    await tester.pumpWidget(
      MaterialApp(home: DesktopSessionScreen(transport: fake)),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 20));

    expect(find.byKey(const ValueKey('fake-desktop-video')), findsOneWidget);
    expect(find.text('Control'), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('fake-desktop-video')));
    await tester.pump();
    expect(fake.lastInput.value, isA<DesktopPointerEvent>());

    await tester.tap(find.text('Control'));
    await tester.pump();
    expect(find.text('View only'), findsOneWidget);

    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('closes the session when the last view detaches', (tester) async {
    final fake = FakeDesktopTransport(connectDelay: Duration.zero);
    await tester.pumpWidget(
      MaterialApp(home: DesktopSessionScreen(transport: fake)),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 20));
    expect(fake.state.value.phase, DesktopSessionPhase.connected);

    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.detached);
    await tester.pump();
    expect(fake.state.value.phase, DesktopSessionPhase.closed);

    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('maps taps through the fitted video rectangle', (tester) async {
    final fake = FakeDesktopTransport(
      connectDelay: Duration.zero,
      stats: const DesktopSessionStats(width: 1280, height: 832),
    );
    await tester.pumpWidget(
      MaterialApp(home: DesktopSessionScreen(transport: fake)),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 20));

    final video = find.byKey(const ValueKey('fake-desktop-video'));
    final rect = tester.getRect(video);
    await tester.tapAt(
      rect.topLeft + Offset(rect.width * 0.25, rect.height * 0.75),
    );
    await tester.pump();

    final input = fake.lastInput.value;
    expect(input, isA<DesktopPointerEvent>());
    final position = (input as DesktopPointerEvent).position;
    expect(position.dx, closeTo(0.25, 0.01));
    expect(position.dy, closeTo(0.75, 0.01));

    await tester.pumpWidget(const SizedBox());
  });
}
