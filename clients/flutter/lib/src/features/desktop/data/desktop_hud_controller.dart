import 'dart:convert';
import 'dart:io' show Platform;

import 'package:flutter/services.dart';

import '../domain/desktop_session.dart';
import '../presentation/controls/desktop_control_config.dart';
import 'desktop_texture_platform.dart';

/// Bridge between Flutter's headless desktop session state and the native
/// Android streaming surfaces (HUD, session menu, settings drawer, live
/// keyboard dock, profile manager, layout editor/inspector, and status view).
///
/// Non-Android platforms keep the Flutter fallback UI when [isSupported] is
/// false.
final class DesktopHudController {
  DesktopHudController({bool? isSupported})
    : isSupported = isSupported ?? Platform.isAndroid,
      _channel = const MethodChannel(_channelName) {
    _channel.setMethodCallHandler(_handleNativeCall);
  }

  static const _channelName = 'com.anytty.app/desktop-hud';

  final bool isSupported;
  final MethodChannel _channel;
  Map<String, Object?> _display = const <String, Object?>{};
  Map<String, Object?> _telemetry = const <String, Object?>{};
  Map<String, Object?>? _cursor;
  final Set<String> _pressedButtons = <String>{};
  final Map<String, List<double>> _sticks = <String, List<double>>{};
  bool _leftMouseDown = false;
  bool _rightMouseDown = false;
  bool _zoomHoldActive = false;
  double _zoomScale = 1.0;
  String? _lastSent;

  void Function(String action)? _onMenuAction;
  void Function()? _onMenuDismissed;
  void Function(Map<String, Object?> values)? _onSettingsChanged;
  void Function()? _onSettingsClosed;
  void Function(String text, bool sendEnter)? _onKeyboardSendText;
  void Function(int removed, String inserted)? _onKeyboardDelta;
  void Function()? _onKeyboardEnter;
  void Function(int hid, List<int> modifiers)? _onKeyboardKeyTap;
  void Function()? _onKeyboardClosed;
  void Function(String id)? _onProfileSwitch;
  void Function(String name)? _onProfileSave;
  void Function()? _onProfileUpdate;
  void Function(String id, String name)? _onProfileRename;
  void Function(String id)? _onProfileDelete;
  void Function()? _onProfilesClosed;
  void Function(String id, double x, double y, double width, double height)?
  _onEditGeometry;
  void Function(String side, double x, double y)? _onEditMouseRail;
  void Function(String kind)? _onEditAdd;
  void Function(String id)? _onEditDelete;
  void Function(String id, String label, Map<String, Object?> action)?
  _onEditUpdateButton;
  void Function(
    String id,
    String label,
    Map<String, Object?> bindings,
    double deadZone,
    double hysteresis,
    double sensitivity,
    bool invertX,
    bool invertY,
  )?
  _onEditUpdateStick;
  void Function()? _onEditReset;
  void Function()? _onEditDone;
  void Function()? _onRetry;
  void Function()? _onExitSession;

  Future<Object?> _handleNativeCall(MethodCall call) async {
    switch (call.method) {
      case 'menuAction':
        final action = call.arguments;
        if (action is String) _onMenuAction?.call(action);
      case 'menuDismissed':
        _onMenuDismissed?.call();
      case 'settingsChanged':
        final values = call.arguments;
        if (values is Map) {
          _onSettingsChanged?.call(_stringKeyMap(values));
        }
      case 'settingsClosed':
        _onSettingsClosed?.call();
      case 'keyboardSendText':
        final args = call.arguments;
        if (args is Map) {
          final text = args['text'] is String ? args['text'] as String : '';
          final sendEnter = args['sendEnter'] == true;
          _onKeyboardSendText?.call(text, sendEnter);
        }
      case 'keyboardDelta':
        final args = call.arguments;
        if (args is Map) {
          _onKeyboardDelta?.call(
            (args['removed'] as num?)?.toInt() ?? 0,
            args['inserted'] is String ? args['inserted'] as String : '',
          );
        }
      case 'keyboardEnter':
        _onKeyboardEnter?.call();
      case 'keyboardKeyTap':
        final args = call.arguments;
        if (args is Map) {
          final hid = (args['hid'] as num?)?.toInt() ?? 0;
          final rawMods = args['modifiers'];
          final mods = rawMods is List
              ? rawMods.whereType<num>().map((v) => v.toInt()).toList()
              : const <int>[];
          if (hid > 0) _onKeyboardKeyTap?.call(hid, mods);
        }
      case 'keyboardClosed':
        _onKeyboardClosed?.call();
      case 'profileSwitch':
        final id = call.arguments;
        if (id is String) _onProfileSwitch?.call(id);
      case 'profileSave':
        final name = call.arguments;
        if (name is String) _onProfileSave?.call(name);
      case 'profileUpdate':
        _onProfileUpdate?.call();
      case 'profileRename':
        final args = call.arguments;
        if (args is Map) {
          final id = args['id'];
          final name = args['name'];
          if (id is String && name is String) {
            _onProfileRename?.call(id, name);
          }
        }
      case 'profileDelete':
        final id = call.arguments;
        if (id is String) _onProfileDelete?.call(id);
      case 'profilesClosed':
        _onProfilesClosed?.call();
      case 'editGeometry':
        final args = call.arguments;
        if (args is Map) {
          _onEditGeometry?.call(
            args['id'] is String ? args['id'] as String : '',
            (args['x'] as num?)?.toDouble() ?? 0,
            (args['y'] as num?)?.toDouble() ?? 0,
            (args['width'] as num?)?.toDouble() ?? 0,
            (args['height'] as num?)?.toDouble() ?? 0,
          );
        }
      case 'editMouseRail':
        final args = call.arguments;
        if (args is Map) {
          final side = args['side'];
          if (side is String) {
            _onEditMouseRail?.call(
              side,
              (args['x'] as num?)?.toDouble() ?? 0.5,
              (args['y'] as num?)?.toDouble() ?? 0.5,
            );
          }
        }
      case 'editAdd':
        if (call.arguments is String) {
          _onEditAdd?.call(call.arguments as String);
        }
      case 'editDelete':
        if (call.arguments is String) {
          _onEditDelete?.call(call.arguments as String);
        }
      case 'editUpdateButton':
        final args = call.arguments;
        if (args is Map) {
          final id = args['id'];
          final label = args['label'];
          final action = args['action'];
          if (id is String && label is String && action is Map) {
            _onEditUpdateButton?.call(id, label, _stringKeyMap(action));
          }
        }
      case 'editUpdateStick':
        final args = call.arguments;
        if (args is Map) {
          final id = args['id'];
          final label = args['label'];
          final bindings = args['bindings'];
          if (id is String && label is String && bindings is Map) {
            _onEditUpdateStick?.call(
              id,
              label,
              _stringKeyMap(bindings),
              (args['deadZone'] as num?)?.toDouble() ?? 0.28,
              (args['hysteresis'] as num?)?.toDouble() ?? 0.08,
              (args['sensitivity'] as num?)?.toDouble() ?? 1.0,
              args['invertX'] == true,
              args['invertY'] == true,
            );
          }
        }
      case 'editReset':
        _onEditReset?.call();
      case 'editDone':
        _onEditDone?.call();
      case 'retry':
        _onRetry?.call();
      case 'exitSession':
        _onExitSession?.call();
    }
    return null;
  }

  static Map<String, Object?> _stringKeyMap(Map<Object?, Object?> raw) {
    return raw.map((key, value) {
      if (value is Map) return MapEntry('$key', _stringKeyMap(value));
      return MapEntry('$key', value);
    });
  }

  void setMenuCallbacks({
    void Function(String action)? onAction,
    void Function()? onDismissed,
  }) {
    _onMenuAction = onAction;
    _onMenuDismissed = onDismissed;
  }

  void showMenu({
    required String title,
    required List<Map<String, Object?>> items,
    required double width,
    required double height,
  }) {
    if (!isSupported) return;
    _channel
        .invokeMethod<void>('showMenu', <String, Object?>{
          'state': jsonEncode(<String, Object?>{
            'title': title,
            'width': width,
            'height': height,
            'items': items,
          }),
        })
        .catchError((Object _) => _onMenuDismissed?.call());
  }

  void hideMenu() {
    if (!isSupported) return;
    _channel.invokeMethod<void>('hideMenu').catchError((Object _) {});
  }

  void setSettingsCallbacks({
    void Function(Map<String, Object?> values)? onChanged,
    void Function()? onClosed,
  }) {
    _onSettingsChanged = onChanged;
    _onSettingsClosed = onClosed;
  }

  void showSettings({
    required String tab,
    required Map<String, Object?> state,
  }) {
    if (!isSupported) return;
    _channel
        .invokeMethod<void>('showSettings', <String, Object?>{
          'tab': tab,
          'state': jsonEncode(state),
        })
        .catchError((Object _) => _onSettingsClosed?.call());
  }

  void hideSettings() {
    if (!isSupported) return;
    _channel.invokeMethod<void>('hideSettings').catchError((Object _) {});
  }

  void setKeyboardCallbacks({
    void Function(String text, bool sendEnter)? onSendText,
    void Function(int removed, String inserted)? onDelta,
    void Function()? onEnter,
    void Function(int hid, List<int> modifiers)? onKeyTap,
    void Function()? onClosed,
  }) {
    _onKeyboardSendText = onSendText;
    _onKeyboardDelta = onDelta;
    _onKeyboardEnter = onEnter;
    _onKeyboardKeyTap = onKeyTap;
    _onKeyboardClosed = onClosed;
  }

  void showKeyboard({String mode = 'system', String remoteOs = 'macos'}) {
    if (!isSupported) return;
    _channel
        .invokeMethod<void>('showKeyboard', <String, Object?>{
          'mode': mode,
          'remoteOs': remoteOs,
        })
        .catchError((Object _) => _onKeyboardClosed?.call());
  }

  void hideKeyboard() {
    if (!isSupported) return;
    _channel.invokeMethod<void>('hideKeyboard').catchError((Object _) {});
  }

  void setProfileCallbacks({
    void Function(String id)? onSwitch,
    void Function(String name)? onSave,
    void Function()? onUpdate,
    void Function(String id, String name)? onRename,
    void Function(String id)? onDelete,
    void Function()? onClosed,
  }) {
    _onProfileSwitch = onSwitch;
    _onProfileSave = onSave;
    _onProfileUpdate = onUpdate;
    _onProfileRename = onRename;
    _onProfileDelete = onDelete;
    _onProfilesClosed = onClosed;
  }

  void showProfiles({required Map<String, Object?> state}) {
    if (!isSupported) return;
    _channel
        .invokeMethod<void>('showProfiles', <String, Object?>{
          'state': jsonEncode(state),
        })
        .catchError((Object _) => _onProfilesClosed?.call());
  }

  void updateProfiles({required Map<String, Object?> state}) {
    if (!isSupported) return;
    _channel
        .invokeMethod<void>('updateProfiles', <String, Object?>{
          'state': jsonEncode(state),
        })
        .catchError((Object _) {});
  }

  void hideProfiles() {
    if (!isSupported) return;
    _channel.invokeMethod<void>('hideProfiles').catchError((Object _) {});
  }

  void setEditorCallbacks({
    void Function(String id, double x, double y, double width, double height)?
    onGeometry,
    void Function(String side, double x, double y)? onMouseRail,
    void Function(String kind)? onAdd,
    void Function(String id)? onDelete,
    void Function(String id, String label, Map<String, Object?> action)?
    onUpdateButton,
    void Function(
      String id,
      String label,
      Map<String, Object?> bindings,
      double deadZone,
      double hysteresis,
      double sensitivity,
      bool invertX,
      bool invertY,
    )?
    onUpdateStick,
    void Function()? onReset,
    void Function()? onDone,
  }) {
    _onEditGeometry = onGeometry;
    _onEditMouseRail = onMouseRail;
    _onEditAdd = onAdd;
    _onEditDelete = onDelete;
    _onEditUpdateButton = onUpdateButton;
    _onEditUpdateStick = onUpdateStick;
    _onEditReset = onReset;
    _onEditDone = onDone;
  }

  void showEditor({required Map<String, Object?> state}) {
    if (!isSupported) return;
    _channel
        .invokeMethod<void>('showEditor', <String, Object?>{
          'state': jsonEncode(state),
        })
        .catchError((Object _) => _onEditDone?.call());
  }

  void updateEditor({required Map<String, Object?> state}) {
    if (!isSupported) return;
    _channel
        .invokeMethod<void>('updateEditor', <String, Object?>{
          'state': jsonEncode(state),
        })
        .catchError((Object _) {});
  }

  void hideEditor() {
    if (!isSupported) return;
    _channel.invokeMethod<void>('hideEditor').catchError((Object _) {});
  }

  void setStatusCallbacks({void Function()? onRetry, void Function()? onExit}) {
    _onRetry = onRetry;
    _onExitSession = onExit;
  }

  void showToast(String message) {
    if (!isSupported) return;
    _channel.invokeMethod<void>('toast', message).catchError((Object _) {});
  }

  void updateStatus(Map<String, Object?> state) {
    if (!isSupported) return;
    _channel
        .invokeMethod<void>('status', <String, Object?>{
          'state': jsonEncode(state),
        })
        .catchError((Object _) {});
  }

  void updateDisplay({
    required double width,
    required double height,
    required DesktopControlConfig config,
    required bool editing,
    required String? selected,
    required List<String> order,
    required bool visible,
    required double topInset,
  }) {
    if (!editing) {
      _pressedButtons.clear();
      _sticks.clear();
      _leftMouseDown = false;
      _rightMouseDown = false;
    }
    _display = <String, Object?>{
      'width': width,
      'height': height,
      'config': config.toJson(),
      'editing': editing,
      'selected': selected,
      'order': order,
      'visible': visible,
      'topInset': topInset,
      'cursor': _cursor ?? const <String, Object?>{'visible': false},
      'pressedButtons': _pressedButtons.toList(growable: false),
      'sticks': _sticks,
      'mouseLeft': _leftMouseDown,
      'mouseRight': _rightMouseDown,
      'zoomHoldActive': _zoomHoldActive,
      'zoomScale': _zoomScale,
      'telemetry': _telemetry,
    };
    _send();
  }

  /// Pushes the lightweight live telemetry HUD independently from control
  /// geometry. Stats change every second and must not rebuild the Flutter
  /// video tree.
  void updateTelemetry({
    required String? codec,
    required DesktopSessionStats stats,
    required bool visible,
  }) {
    if (!isSupported) return;
    final next = <String, Object?>{
      'visible': visible,
      'codec': codec ?? '',
      'backend': stats.codecName ?? '',
      'fps': stats.fps,
      'sourceFps': stats.sourceFps,
      'rttMs': stats.netRttMs ?? stats.latencyMs,
      'encodeMs': stats.hostEncodeMs,
      'decodeMs': stats.codecDecodeMs ?? stats.decodeMs,
      'presentMs': stats.presentMs,
      'bitrateMbps': stats.bitrateMbps,
      'width': stats.width,
      'height': stats.height,
      'idle': stats.isIdleResidual,
    };
    if (jsonEncode(next) == jsonEncode(_telemetry)) return;
    _telemetry = next;
    _display = <String, Object?>{..._display, 'telemetry': next};
    _send();
  }

  void setCursor(Offset? normalizedScreenPosition) {
    final next = normalizedScreenPosition == null
        ? const <String, Object?>{'visible': false}
        : <String, Object?>{
            'visible': true,
            'x': normalizedScreenPosition.dx.clamp(0.0, 1.0),
            'y': normalizedScreenPosition.dy.clamp(0.0, 1.0),
          };
    if (_cursor == next) return;
    _cursor = next;
    _display = <String, Object?>{..._display, 'cursor': next};
    _send();
  }

  void setButtonPressed(String id, bool down) {
    final changed = down ? _pressedButtons.add(id) : _pressedButtons.remove(id);
    if (!changed) return;
    _display = <String, Object?>{
      ..._display,
      'pressedButtons': _pressedButtons.toList(growable: false),
    };
    _send();
  }

  void setStickVector(String id, Offset vector) {
    if (vector == Offset.zero) {
      if (_sticks.remove(id) == null) return;
    } else {
      _sticks[id] = <double>[vector.dx, vector.dy];
    }
    _display = <String, Object?>{..._display, 'sticks': _sticks};
    _send();
  }

  void setZoomState({required bool active, required double zoom}) {
    if (_zoomHoldActive == active && (_zoomScale - zoom).abs() < 0.01) {
      return;
    }
    _zoomHoldActive = active;
    _zoomScale = zoom;
    if (_display.isEmpty) return;
    _display = <String, Object?>{
      ..._display,
      'zoomHoldActive': _zoomHoldActive,
      'zoomScale': _zoomScale,
    };
    _send();
  }

  void setMouseRail({required bool left, required bool down}) {
    if (left) {
      if (_leftMouseDown == down) return;
      _leftMouseDown = down;
    } else {
      if (_rightMouseDown == down) return;
      _rightMouseDown = down;
    }
    _display = <String, Object?>{
      ..._display,
      'mouseLeft': _leftMouseDown,
      'mouseRight': _rightMouseDown,
    };
    _send();
  }

  void clearTransientState() {
    if (_pressedButtons.isEmpty &&
        _sticks.isEmpty &&
        !_leftMouseDown &&
        !_rightMouseDown) {
      return;
    }
    _pressedButtons.clear();
    _sticks.clear();
    _leftMouseDown = false;
    _rightMouseDown = false;
    if (_display.isEmpty) return;
    _display = <String, Object?>{
      ..._display,
      'pressedButtons': const <String>[],
      'sticks': const <String, List<double>>{},
      'mouseLeft': false,
      'mouseRight': false,
    };
    _send();
  }

  void hide() {
    if (_display.isEmpty) {
      _display = <String, Object?>{'visible': false};
    } else {
      _display = <String, Object?>{..._display, 'visible': false};
    }
    _send();
  }

  Future<void> setCursorStyle(DesktopCursorStyle? style) async {
    if (!isSupported) return;
    try {
      if (style == null) {
        await _channel.invokeMethod<void>('cursorStyle', null);
        return;
      }
      await _channel.invokeMethod<void>('cursorStyle', <String, Object?>{
        'image': base64Encode(style.image),
        'width': style.width,
        'height': style.height,
        'hotspotX': style.hotspotX,
        'hotspotY': style.hotspotY,
        'desktopWidth': style.desktopWidth,
        'desktopHeight': style.desktopHeight,
      });
    } catch (_) {
      // A bridge that has just been detached can miss one cosmetic update.
    }
  }

  void _send() {
    if (!isSupported || _display.isEmpty) return;
    final encoded = jsonEncode(_display);
    if (encoded == _lastSent) return;
    _lastSent = encoded;
    _channel.invokeMethod<void>('update', <String, Object?>{'state': encoded});
  }

  void dispose() {
    updateStatus(const <String, Object?>{'kind': 'hidden'});
    hide();
    _display = const <String, Object?>{};
    _telemetry = const <String, Object?>{};
    _cursor = null;
    _pressedButtons.clear();
    _sticks.clear();
    _leftMouseDown = false;
    _rightMouseDown = false;
    _zoomHoldActive = false;
    _zoomScale = 1.0;
    _lastSent = null;
    _onMenuAction = null;
    _onMenuDismissed = null;
    _onSettingsChanged = null;
    _onSettingsClosed = null;
    _onKeyboardSendText = null;
    _onKeyboardDelta = null;
    _onKeyboardEnter = null;
    _onKeyboardKeyTap = null;
    _onKeyboardClosed = null;
    _onProfileSwitch = null;
    _onProfileSave = null;
    _onProfileUpdate = null;
    _onProfileRename = null;
    _onProfileDelete = null;
    _onProfilesClosed = null;
    _onEditGeometry = null;
    _onEditMouseRail = null;
    _onEditAdd = null;
    _onEditDelete = null;
    _onEditUpdateButton = null;
    _onEditUpdateStick = null;
    _onEditReset = null;
    _onEditDone = null;
    _onRetry = null;
    _onExitSession = null;
  }
}
