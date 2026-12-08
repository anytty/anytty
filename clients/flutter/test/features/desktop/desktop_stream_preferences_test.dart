import 'package:anytty_native/src/features/desktop/data/desktop_signaling.dart';
import 'package:anytty_native/src/features/desktop/data/desktop_stream_preferences.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

  test('saves and restores desktop stream settings and HUD visibility', () async {
    final store = DesktopStreamPreferencesStore();
    expect(await store.load(), DesktopStreamPreferences.defaults);

    const saved = DesktopStreamPreferences(
      streamSettings: DesktopStreamSettings(
        width: 2560,
        height: 1600,
        fps: 60,
        bitrateKbps: 100000,
        codecPreference: DesktopVideoCodecPreference.h265,
        displayId: 2,
      ),
      showPerformanceHud: false,
    );
    await store.save(saved);

    final loaded = await store.load();
    expect(loaded, saved);
  });

  test('clamps out-of-range values and falls back on corrupt JSON', () async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'anytty.desktop.stream.preferences.v1': '{invalid-json',
    });
    final store = DesktopStreamPreferencesStore();
    expect(await store.load(), DesktopStreamPreferences.defaults);

    final clamped = DesktopStreamPreferences.fromJson(<String, Object?>{
      'width': 99999,
      'height': 10,
      'fps': 999,
      'bitrateKbps': 500000,
      'codecPreference': 'unknown',
      'displayId': -5,
      'showPerformanceHud': false,
    });
    expect(clamped, isNotNull);
    expect(clamped!.streamSettings.width, 3840);
    expect(clamped.streamSettings.height, 180);
    expect(clamped.streamSettings.fps, 120);
    expect(clamped.streamSettings.bitrateKbps, 100000);
    expect(
      clamped.streamSettings.codecPreference,
      DesktopVideoCodecPreference.auto,
    );
    expect(clamped.streamSettings.displayId, 0);
    expect(clamped.showPerformanceHud, isFalse);
  });
}
