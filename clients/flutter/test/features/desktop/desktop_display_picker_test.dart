import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:anytty_native/src/features/desktop/domain/desktop_display.dart';
import 'package:anytty_native/src/features/desktop/presentation/desktop_display_picker.dart';

const _displays = <DesktopDisplay>[
  DesktopDisplay(
    id: 1,
    name: 'Built-in Retina Display',
    width: 1710,
    height: 1112,
    pixelWidth: 1710,
    pixelHeight: 1112,
    primary: true,
    scale: 2,
  ),
  DesktopDisplay(
    id: 2,
    name: 'DELL S2722QC',
    x: -224,
    y: -1296,
    width: 2304,
    height: 1296,
    pixelWidth: 2304,
    pixelHeight: 1296,
    scale: 2,
  ),
];

Future<List<int>> _pumpPicker(
  WidgetTester tester, {
  List<DesktopDisplay> displays = _displays,
  int selectedDisplayId = 0,
}) async {
  final selections = <int>[];
  await tester.pumpWidget(
    MaterialApp(
      home: Scaffold(
        body: StatefulBuilder(
          builder: (context, setState) => DesktopDisplayPicker(
            displays: displays,
            selectedDisplayId: selectedDisplayId,
            onSelected: (id) {
              selections.add(id);
              setState(() => selectedDisplayId = id);
            },
          ),
        ),
      ),
    ),
  );
  return selections;
}

Finder get _picker => find.byKey(const ValueKey('desktop-display-picker'));

void main() {
  testWidgets('lists host displays and reports a selection', (tester) async {
    final selections = await _pumpPicker(tester);

    await tester.tap(_picker);
    await tester.pumpAndSettle();
    expect(
      find.byKey(const ValueKey('desktop-display-default')),
      findsOneWidget,
    );
    expect(find.text('Built-in Retina Display · Primary'), findsOneWidget);
    expect(find.text('DELL S2722QC'), findsOneWidget);
    expect(find.text('2304×1296 · 2304×1296 pt'), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('desktop-display-2')));
    await tester.pumpAndSettle();
    expect(selections, <int>[2]);
    expect(find.text('DELL S2722QC'), findsOneWidget);

    await tester.tap(_picker);
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('desktop-display-default')));
    await tester.pumpAndSettle();
    expect(selections, <int>[2, 0]);
  });

  testWidgets('selection comes from the supplied value', (tester) async {
    await _pumpPicker(tester, selectedDisplayId: 2);

    expect(find.text('DELL S2722QC'), findsOneWidget);
    await tester.tap(_picker);
    await tester.pumpAndSettle();
    expect(
      find.descendant(
        of: find.byKey(const ValueKey('desktop-display-2')),
        matching: find.byIcon(Icons.check_rounded),
      ),
      findsOneWidget,
    );
  });

  testWidgets('renders nothing when the endpoint has no catalog', (
    tester,
  ) async {
    await _pumpPicker(tester, displays: const <DesktopDisplay>[]);
    expect(find.byType(DesktopDisplayPicker), findsOneWidget);
    expect(_picker, findsNothing);
  });
}
