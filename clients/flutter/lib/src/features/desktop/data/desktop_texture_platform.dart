import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

import 'android_desktop_texture_platform.dart';

/// Result of starting a native desktop texture session.
final class DesktopTextureStart {
  const DesktopTextureStart({required this.textureId, required this.answer});

  final int textureId;
  final String answer;
}

/// Native video/texture bridge used by the Go/Pion desktop client.
///
/// The Go side owns SDP, ICE, the data channel and H.264 depacketization.
/// The platform side only decodes Annex-B access units with
/// VideoToolbox/MediaCodec and exposes the result as a Flutter texture.
abstract interface class DesktopTexturePlatform {
  /// Starts a desktop session and returns its texture and SDP answer.
  ///
  /// [width] and [height] are the negotiated video dimensions. Android uses
  /// them to size the `SurfaceProducer` before configuring MediaCodec; iOS
  /// ignores them and takes the dimensions from the H.264 parameter sets.
  Future<DesktopTextureStart> start({
    required int engineHandle,
    required String offer,
    int width = 1280,
    int height = 720,
  });

  Future<void> sendInput(Uint8List message);

  Future<void> close();
}

typedef DesktopTexturePlatformFactory = DesktopTexturePlatform Function(
  int engineHandle,
);

/// Chooses the texture platform for the current target.
///
/// Android uses Dart FFI to start/poll the Go engine and only uses the method
/// channel for MediaCodec. Apple platforms keep the existing native bridge
/// that owns the VideoToolbox session. The factories are injectable so tests
/// can prove the selection without a device.
DesktopTexturePlatform createDesktopTexturePlatform({
  required int engineHandle,
  TargetPlatform? targetPlatform,
  DesktopTexturePlatformFactory? androidFactory,
  DesktopTexturePlatformFactory? appleFactory,
}) {
  final platform = targetPlatform ?? defaultTargetPlatform;
  if (platform == TargetPlatform.android) {
    final factory =
        androidFactory ?? (handle) => AndroidDesktopTexturePlatform(handle);
    return factory(engineHandle);
  }
  final factory =
      appleFactory ?? (handle) => MethodChannelDesktopTexturePlatform();
  return factory(engineHandle);
}

/// Method-channel bridge used by the iOS VideoToolbox texture session.
final class MethodChannelDesktopTexturePlatform
    implements DesktopTexturePlatform {
  MethodChannelDesktopTexturePlatform({MethodChannel? channel})
    : _channel = channel ?? const MethodChannel(_channelName);

  static const _channelName = 'com.anytty.app/desktop-texture';
  final MethodChannel _channel;

  @override
  Future<DesktopTextureStart> start({
    required int engineHandle,
    required String offer,
    int width = 1280,
    int height = 720,
  }) async {
    final raw = await _channel.invokeMethod<Object?>('start', {
      'engineHandle': engineHandle,
      'offer': offer,
      'width': width,
      'height': height,
    });
    if (raw is! Map) {
      throw PlatformException(
        code: 'desktop_texture_invalid_response',
        message: 'Native desktop texture start returned no map',
      );
    }
    final textureId = raw['textureId'];
    final answer = raw['answer'];
    if (textureId is! int || answer is! String) {
      throw PlatformException(
        code: 'desktop_texture_invalid_response',
        message: 'Native desktop texture start is missing textureId/answer',
      );
    }
    return DesktopTextureStart(textureId: textureId, answer: answer);
  }

  @override
  Future<void> sendInput(Uint8List message) {
    return _channel.invokeMethod<void>('sendInput', message);
  }

  @override
  Future<void> close() {
    return _channel.invokeMethod<void>('close');
  }
}
