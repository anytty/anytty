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
}
