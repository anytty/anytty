import 'package:flutter/foundation.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:anytty_native/src/features/desktop/data/desktop_texture_platform.dart';

final class _FakeTexturePlatform implements DesktopTexturePlatform {
  _FakeTexturePlatform(this.engineHandle);

  final int engineHandle;
  bool closed = false;

  @override
  Future<DesktopTextureStart> start({
    required int engineHandle,
    required String offer,
    int width = 1280,
    int height = 720,
    int fps = 30,
    String codec = 'h264',
    bool nativePeer = true,
  }) async {
    return const DesktopTextureStart(textureId: 1, answer: 'v=0\r\n');
  }

  @override
  Future<void> sendInput(Uint8List message) async {}

  @override
  Future<void> close() async {
    closed = true;
  }
}

void main() {
  test('Android selects the FFI + SurfaceProducer platform', () {
    final android = _FakeTexturePlatform(7);
    final apple = _FakeTexturePlatform(7);
    final selected = createDesktopTexturePlatform(
      engineHandle: 7,
      targetPlatform: TargetPlatform.android,
      androidFactory: (handle) {
        expect(handle, 7);
        return android;
      },
      appleFactory: (handle) => apple,
    );

    expect(identical(selected, android), isTrue);
    expect(identical(selected, apple), isFalse);
  });

  for (final platform in [TargetPlatform.iOS, TargetPlatform.macOS]) {
    test('$platform keeps the native VideoToolbox bridge', () {
      final android = _FakeTexturePlatform(9);
      final apple = _FakeTexturePlatform(9);
      final selected = createDesktopTexturePlatform(
        engineHandle: 9,
        targetPlatform: platform,
        androidFactory: (handle) => android,
        appleFactory: (handle) {
          expect(handle, 9);
          return apple;
        },
      );

      expect(identical(selected, apple), isTrue);
      expect(identical(selected, android), isFalse);
    });
  }
}
