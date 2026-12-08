import 'dart:convert';
import 'dart:io' show Platform;

import 'package:flutter/services.dart';

import '../presentation/controls/desktop_control_config.dart';
import 'desktop_texture_platform.dart';

/// Sends the control/anchor/cursor state to the native Android HUD.
///
/// The video HUD is a transparent, non-touchable window above Flutter. It draws
/// the latency-sensitive controls while Flutter remains the touch and binding
/// owner. The session menu is a separate touchable native window; it reports
/// actions back through this controller. Non-Android targets keep the Flutter
/// menu fallback until their native control layer lands.
final class DesktopHudController {
  DesktopHudController() : _channel = const MethodChannel(_channelName) {
    _channel.setMethodCallHandler(_handleNativeCall);
  }

  static const _channelName = 'com.anytty.app/desktop-hud';

  final MethodChannel _channel;
  Map<String, Object?> _display = const <String, Object?>{};
  Map<String, Object?>? _cursor;
  final Set<String> _pressedButtons = <String>{};
  final Map<String, List<double>> _sticks = <String, List<double>>{};
  bool _leftMouseDown = false;
  bool _rightMouseDown = false;
  String? _lastSent;
  void Function(String action)? _onMenuAction;
  void Function()? _onMenuDismissed;
  void Function(Map<String, Object?> values)? _onSettingsChanged;
  void Function()? _onSettingsClosed;
  void Function(int removed, String inserted)? _onKeyboardDelta;
  void Function()? _onKeyboardEnter;
  void Function()? _onKeyboardClosed;
  void Function(String id)? _onProfileSwitch;
  void Function(String name)? _onProfileSave;
  void Function()? _onProfileUpdate;
  void Function()? _onProfilesClosed;
  void Function(String id, double x, double y, double width, double height)?
  _onEditGeometry;
  void Function(String kind)? _onEditAdd;
  void Function(String id)? _onEditDelete;
  void Function(String id, int keyCode)? _onEditBind;
  void Function()? _onEditDone;
  void Function()? _onRetry;

  bool get isSupported => Platform.isAndroid;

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
          _onSettingsChanged?.call(
            values.map((key, value) => MapEntry('$key', value)),
          );
        }
      case 'settingsClosed':
        _onSettingsClosed?.call();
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
      case 'editAdd':
        if (call.arguments is String) {
          _onEditAdd?.call(call.arguments as String);
        }
      case 'editDelete':
        if (call.arguments is String) {
          _onEditDelete?.call(call.arguments as String);
        }
      case 'editBind':
        final args = call.arguments;
        if (args is Map) {
          _onEditBind?.call(
            args['id'] is String ? args['id'] as String : '',
            (args['keyCode'] as num?)?.toInt() ?? 0,
          );
        }
      case 'editDone':
        _onEditDone?.call();
      case 'retry':
        _onRetry?.call();
    }
    return null;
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
    void Function(int removed, String inserted)? onDelta,
    void Function()? onEnter,
    void Function()? onClosed,
  }) {
    _onKeyboardDelta = onDelta;
    _onKeyboardEnter = onEnter;
    _onKeyboardClosed = onClosed;
  }

  void showKeyboard() {
    if (!isSupported) return;
    _channel
        .invokeMethod<void>('showKeyboard')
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
    void Function()? onClosed,
  }) {
    _onProfileSwitch = onSwitch;
    _onProfileSave = onSave;
    _onProfileUpdate = onUpdate;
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

  void hideProfiles() {
    if (!isSupported) return;
    _channel.invokeMethod<void>('hideProfiles').catchError((Object _) {});
  }

  void setEditorCallbacks({
    void Function(String id, double x, double y, double width, double height)?
    onGeometry,
    void Function(String kind)? onAdd,
    void Function(String id)? onDelete,
    void Function(String id, int keyCode)? onBind,
    void Function()? onDone,
  }) {
    _onEditGeometry = onGeometry;
    _onEditAdd = onAdd;
    _onEditDelete = onDelete;
    _onEditBind = onBind;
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
    _channel.invokeMethod<void>('updateEditor', <String, Object?>{
      'state': jsonEncode(state),
    });
  }

  void hideEditor() {
    if (!isSupported) return;
    _channel.invokeMethod<void>('hideEditor').catchError((Object _) {});
  }

  void setStatusCallback(void Function()? onRetry) {
    _onRetry = onRetry;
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
    };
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
    _cursor = null;
    _pressedButtons.clear();
    _sticks.clear();
    _leftMouseDown = false;
    _rightMouseDown = false;
    _lastSent = null;
    _onMenuAction = null;
    _onMenuDismissed = null;
    _onSettingsChanged = null;
    _onSettingsClosed = null;
    _onKeyboardDelta = null;
    _onKeyboardEnter = null;
    _onKeyboardClosed = null;
    _onProfileSwitch = null;
    _onProfileSave = null;
    _onProfileUpdate = null;
    _onProfilesClosed = null;
    _onEditGeometry = null;
    _onEditAdd = null;
    _onEditDelete = null;
    _onEditBind = null;
    _onEditDone = null;
    _onRetry = null;
  }
}
