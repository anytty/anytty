import 'package:flutter/services.dart';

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
  Future<DesktopTextureStart> start({
    required int engineHandle,
    required String offer,
  });

  Future<void> sendInput(Uint8List message);

  Future<void> close();
}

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
  }) async {
    final raw = await _channel.invokeMethod<Object?>('start', {
      'engineHandle': engineHandle,
      'offer': offer,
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
