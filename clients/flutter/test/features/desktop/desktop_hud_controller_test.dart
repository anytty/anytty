import 'dart:convert';

import 'package:anytty_native/src/features/desktop/data/desktop_hud_controller.dart';
import 'package:anytty_native/src/features/desktop/presentation/controls/desktop_control_config.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  const channel = MethodChannel('com.anytty.app/desktop-hud');
  final sentCalls = <MethodCall>[];

  setUp(() {
    sentCalls.clear();
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(channel, (call) async {
          sentCalls.add(call);
          return null;
        });
  });

  tearDown(() {
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(channel, null);
  });

  Future<void> simulateNative(String method, [Object? arguments]) async {
    final encoded = const StandardMethodCodec().encodeMethodCall(
      MethodCall(method, arguments),
    );
    await TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .handlePlatformMessage(channel.name, encoded, (_) {});
  }

  test('dispatches keyboard, profile, editor, and status callbacks', () async {
    final hud = DesktopHudController(isSupported: true);
    addTearDown(hud.dispose);

    int? tapHid;
    List<int>? tapMods;
    String? renamedId;
    String? renamedName;
    String? deletedProfileId;
    String? railSide;
    double? railX;
    double? railY;
    String? updatedBtnId;
    String? updatedBtnLabel;
    Map<String, Object?>? updatedBtnAction;
    String? updatedStickId;
    double? stickSens;
    bool? stickInvertX;
    bool exited = false;
    bool editResetCalled = false;

    hud.setKeyboardCallbacks(
      onKeyTap: (hid, mods) {
        tapHid = hid;
        tapMods = mods;
      },
    );
    hud.setProfileCallbacks(
      onRename: (id, name) {
        renamedId = id;
        renamedName = name;
      },
      onDelete: (id) => deletedProfileId = id,
    );
    hud.setEditorCallbacks(
      onMouseRail: (side, x, y) {
        railSide = side;
        railX = x;
        railY = y;
      },
      onUpdateButton: (id, label, action) {
        updatedBtnId = id;
        updatedBtnLabel = label;
        updatedBtnAction = action;
      },
      onUpdateStick: (
        id,
        label,
        bindings,
        deadZone,
        hysteresis,
        sensitivity,
        invertX,
        invertY,
      ) {
        updatedStickId = id;
        stickSens = sensitivity;
        stickInvertX = invertX;
      },
      onReset: () => editResetCalled = true,
    );
    hud.setStatusCallbacks(onExit: () => exited = true);

    await simulateNative('keyboardKeyTap', {
      'hid': 0x06,
      'modifiers': [0xe0],
    });
    expect(tapHid, 0x06);
    expect(tapMods, [0xe0]);

    await simulateNative('profileRename', {'id': 'p1', 'name': 'FPS'});
    expect(renamedId, 'p1');
    expect(renamedName, 'FPS');

    await simulateNative('profileDelete', 'p2');
    expect(deletedProfileId, 'p2');

    await simulateNative('editMouseRail', {
      'side': 'right',
      'x': 0.91,
      'y': 0.72,
    });
    expect(railSide, 'right');
    expect(railX, closeTo(0.91, 1e-6));
    expect(railY, closeTo(0.72, 1e-6));

    await simulateNative('editUpdateButton', {
      'id': 'btn1',
      'label': 'Jump',
      'action': {'kind': 'mouse', 'button': 'right'},
    });
    expect(updatedBtnId, 'btn1');
    expect(updatedBtnLabel, 'Jump');
    expect(updatedBtnAction?['kind'], 'mouse');
    expect(updatedBtnAction?['button'], 'right');

    await simulateNative('editUpdateStick', {
      'id': 'stick1',
      'label': 'Camera',
      'bindings': {
        'up': {'kind': 'key', 'keyCode': 0x1a},
        'down': {'kind': 'key', 'keyCode': 0x16},
        'left': {'kind': 'key', 'keyCode': 0x04},
        'right': {'kind': 'key', 'keyCode': 0x07},
      },
      'deadZone': 0.2,
      'hysteresis': 0.05,
      'sensitivity': 1.8,
      'invertX': true,
      'invertY': false,
    });
    expect(updatedStickId, 'stick1');
    expect(stickSens, closeTo(1.8, 1e-6));
    expect(stickInvertX, isTrue);

    await simulateNative('editReset');
    expect(editResetCalled, isTrue);

    await simulateNative('exitSession');
    expect(exited, isTrue);
  });

  test('control config opacity, borders, reset, and transient HUD reset', () {
    final custom = DesktopControlConfig.defaults.copyWith(
      showGamepad: true,
      showMouseButtons: false,
      controlOpacity: 0.45,
      showControlBorders: false,
    );
    final roundTripped = DesktopControlConfig.fromJson(custom.toJson())!;
    expect(roundTripped.controlOpacity, closeTo(0.45, 1e-6));
    expect(roundTripped.showControlBorders, isFalse);

    final reset = roundTripped.resetLayoutPreservingVisibility();
    expect(reset.showGamepad, isTrue);
    expect(reset.showMouseButtons, isFalse);
    expect(reset.controlOpacity, closeTo(1.0, 1e-6));
    expect(reset.showControlBorders, isTrue);

    final hud = DesktopHudController(isSupported: true);
    addTearDown(hud.dispose);
    hud.updateDisplay(
      width: 900,
      height: 410,
      config: custom,
      editing: false,
      selected: null,
      order: const ['stick-left', 'a'],
      visible: true,
      topInset: 0,
    );
    hud.setStickVector('stick-left', const Offset(0.8, -0.5));
    hud.setMouseRail(left: true, down: true);
    hud.clearTransientState();

    final lastUpdate = sentCalls.where((c) => c.method == 'update').last;
    final payload =
        jsonDecode((lastUpdate.arguments as Map)['state'] as String)
            as Map<String, Object?>;
    expect(payload['sticks'], isEmpty);
    expect(payload['mouseLeft'], isFalse);
    expect(payload['pressedButtons'], isEmpty);
  });

  test('forwards keyboardSendText, showKeyboard mode, and zoom HUD state', () async {
    final hud = DesktopHudController(isSupported: true);
    addTearDown(hud.dispose);

    String? sentText;
    bool? sentEnter;
    hud.setKeyboardCallbacks(
      onSendText: (text, sendEnter) {
        sentText = text;
        sentEnter = sendEnter;
      },
    );

    hud.showKeyboard(mode: 'shortcut', remoteOs: 'windows');
    final kbCall = sentCalls.where((c) => c.method == 'showKeyboard').last;
    expect((kbCall.arguments as Map)['mode'], 'shortcut');
    expect((kbCall.arguments as Map)['remoteOs'], 'windows');

    await simulateNative('keyboardSendText', {
      'text': '你好 world',
      'sendEnter': true,
    });
    expect(sentText, '你好 world');
    expect(sentEnter, isTrue);

    hud.updateDisplay(
      width: 900,
      height: 410,
      config: DesktopControlConfig.defaults,
      editing: false,
      selected: null,
      order: const [],
      visible: true,
      topInset: 0,
    );
    hud.setZoomState(active: true, zoom: 2.25);
    final lastUpdate = sentCalls.where((c) => c.method == 'update').last;
    final payload =
        jsonDecode((lastUpdate.arguments as Map)['state'] as String)
            as Map<String, Object?>;
    expect(payload['zoomHoldActive'], isTrue);
    expect(payload['zoomScale'], closeTo(2.25, 1e-6));
  });

  test('sends updateProfiles and settings payload to native channel', () {
    final hud = DesktopHudController(isSupported: true);
    addTearDown(hud.dispose);

    hud.updateProfiles(
      state: {
        'profiles': [
          {'id': 'default', 'name': '默认', 'active': true, 'buttons': 4, 'sticks': 1},
        ],
      },
    );
    hud.showSettings(
      tab: 'stream',
      state: {
        'audio': {'supported': true, 'playing': true, 'muted': false, 'volume': 0.8},
      },
    );

    expect(sentCalls.map((c) => c.method), ['updateProfiles', 'showSettings']);
    final profileState = jsonDecode(
      (sentCalls[0].arguments as Map)['state'] as String,
    ) as Map<String, Object?>;
    expect((profileState['profiles'] as List).length, 1);
    final settingsState = jsonDecode(
      (sentCalls[1].arguments as Map)['state'] as String,
    ) as Map<String, Object?>;
    expect((settingsState['audio'] as Map)['supported'], isTrue);
  });
}
