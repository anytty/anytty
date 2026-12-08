import 'dart:convert';

import 'package:shared_preferences/shared_preferences.dart';

import 'desktop_signaling.dart';

/// Persisted user preferences for desktop video streaming and telemetry HUD.
final class DesktopStreamPreferences {
  const DesktopStreamPreferences({
    this.streamSettings = const DesktopStreamSettings(),
    this.showPerformanceHud = true,
  });

  static const defaults = DesktopStreamPreferences();

  final DesktopStreamSettings streamSettings;
  final bool showPerformanceHud;

  DesktopStreamPreferences copyWith({
    DesktopStreamSettings? streamSettings,
    bool? showPerformanceHud,
  }) => DesktopStreamPreferences(
    streamSettings: streamSettings ?? this.streamSettings,
    showPerformanceHud: showPerformanceHud ?? this.showPerformanceHud,
  );

  Map<String, Object?> toJson() => <String, Object?>{
    'width': streamSettings.width,
    'height': streamSettings.height,
    'fps': streamSettings.fps,
    'bitrateKbps': streamSettings.bitrateKbps,
    'codecPreference': streamSettings.codecPreference.name,
    'displayId': streamSettings.displayId,
    'showPerformanceHud': showPerformanceHud,
  };

  static DesktopStreamPreferences? fromJson(Object? raw) {
    if (raw is! Map) return null;
    const base = DesktopStreamSettings();
    final width = ((raw['width'] as num?)?.toInt() ?? base.width).clamp(
      320,
      3840,
    );
    final height = ((raw['height'] as num?)?.toInt() ?? base.height).clamp(
      180,
      2160,
    );
    final fps = ((raw['fps'] as num?)?.toInt() ?? base.fps).clamp(1, 120);
    final bitrateKbps =
        ((raw['bitrateKbps'] as num?)?.toInt() ?? base.bitrateKbps).clamp(
          500,
          100000,
        );
    final codecName = raw['codecPreference'];
    final codecPreference = switch (codecName) {
      'h264' => DesktopVideoCodecPreference.h264,
      'h265' => DesktopVideoCodecPreference.h265,
      'pyrowave' => DesktopVideoCodecPreference.pyrowave,
      'auto' => DesktopVideoCodecPreference.auto,
      _ => base.codecPreference,
    };
    final displayIdRaw = (raw['displayId'] as num?)?.toInt() ?? base.displayId;
    final displayId = displayIdRaw < 0 ? 0 : displayIdRaw;
    final showPerformanceHud = raw['showPerformanceHud'] is bool
        ? raw['showPerformanceHud'] as bool
        : true;
    return DesktopStreamPreferences(
      streamSettings: DesktopStreamSettings(
        width: width,
        height: height,
        fps: fps,
        bitrateKbps: bitrateKbps,
        codecPreference: codecPreference,
        displayId: displayId,
      ),
      showPerformanceHud: showPerformanceHud,
    );
  }

  @override
  bool operator ==(Object other) =>
      other is DesktopStreamPreferences &&
      other.streamSettings == streamSettings &&
      other.showPerformanceHud == showPerformanceHud;

  @override
  int get hashCode => Object.hash(streamSettings, showPerformanceHud);
}

final class DesktopStreamPreferencesStore {
  static const _key = 'anytty.desktop.stream.preferences.v1';

  Future<DesktopStreamPreferences> load() async {
    try {
      final preferences = await SharedPreferences.getInstance();
      final raw = preferences.getString(_key);
      if (raw == null || raw.isEmpty) {
        return DesktopStreamPreferences.defaults;
      }
      return DesktopStreamPreferences.fromJson(jsonDecode(raw)) ??
          DesktopStreamPreferences.defaults;
    } catch (_) {
      return DesktopStreamPreferences.defaults;
    }
  }

  Future<void> save(DesktopStreamPreferences value) async {
    try {
      final preferences = await SharedPreferences.getInstance();
      await preferences.setString(_key, jsonEncode(value.toJson()));
    } catch (_) {
      // A failed preference write must not break the desktop session.
    }
  }
}
