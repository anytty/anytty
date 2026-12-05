import 'dart:convert';
import 'dart:io' show Platform;

import 'package:flutter/services.dart';

import '../presentation/controls/desktop_control_config.dart';
import 'desktop_texture_platform.dart';

/// Sends the control/anchor/cursor state to the native Android HUD.
///
/// The HUD is a transparent, non-touchable view above the Flutter window. It
/// draws the latency-sensitive visuals while Flutter remains the single touch
/// and binding owner. Flutter menus are drawn below the HUD; the HUD paints
/// nothing while a menu is open, so those menus remain visible.
final class DesktopHudController {
  DesktopHudController() : _channel = const MethodChannel(_channelName);

  static const _channelName = 'com.anytty.app/desktop-hud';

  final MethodChannel _channel;
  Map<String, Object?> _display = const <String, Object?>{};
  Map<String, Object?>? _cursor;
  final Set<String> _pressedButtons = <String>{};
  final Map<String, List<double>> _sticks = <String, List<double>>{};
  bool _leftMouseDown = false;
  bool _rightMouseDown = false;
  String? _lastSent;

  bool get isSupported => Platform.isAndroid;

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
    _display = const <String, Object?>{};
    _cursor = null;
    _pressedButtons.clear();
    _sticks.clear();
    _leftMouseDown = false;
    _rightMouseDown = false;
    _lastSent = null;
  }
}
