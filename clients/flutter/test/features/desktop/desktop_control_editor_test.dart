import 'package:anytty_native/src/features/desktop/presentation/controls/desktop_control_config.dart';
import 'package:anytty_native/src/features/desktop/presentation/controls/desktop_control_editor.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  testWidgets('editor adds and binds a new virtual button', (tester) async {
    var config = DesktopControlConfig.defaults;
    await tester.pumpWidget(
      MaterialApp(
        home: DesktopControlEditor(
          config: config,
          onChanged: (value) => config = value,
          onClose: () {},
        ),
      ),
    );

    final before = config.buttons.length;
    await tester.tap(find.byKey(const ValueKey('desktop-editor-add-button')));
    await tester.pumpAndSettle();
    expect(find.byType(AlertDialog), findsOneWidget);
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();
    expect(config.buttons.length, before + 1);
  });

  testWidgets('editor applies Xbox preset', (tester) async {
    var config = DesktopControlConfig.defaults;
    await tester.pumpWidget(
      MaterialApp(
        home: DesktopControlEditor(
          config: config,
          onChanged: (value) => config = value,
          onClose: () {},
        ),
      ),
    );
    await tester.tap(find.byKey(const ValueKey('desktop-editor-preset-xbox')));
    await tester.pumpAndSettle();
    expect(config.preset, 'xbox');
    expect(config.buttons, hasLength(10));
  });
}
