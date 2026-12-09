import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';

import 'desktop_session.dart';

export 'desktop_audio.dart';

/// A remote desktop transport.
///
/// Production implementations own the native QUIC/resource desktop stream and
/// video decoder; tests and local UI work use [FakeDesktopTransport]. The API is
/// deliberately UI-agnostic except for [buildVideo], which lets the transport
/// provide the renderer it can support (native texture, test pattern, ...).
/// Optional display capability exposed by transports that can query the
/// physical panel. UI frame-rate choices should be filtered by this list.
abstract interface class DesktopFrameRateCapabilities {
  Future<List<int>> supportedFrameRates();
}

/// Optional codec capability exposed by transports that can probe hardware
/// decoder support (for example Vulkan PyroWave and hardware HEVC).
abstract interface class DesktopVideoCodecCapabilities {
  Future<List<String>> supportedVideoCodecs();
}

abstract interface class DesktopTransport {
  ValueListenable<DesktopSessionState> get state;

  /// Builds the video surface for the current session. Must be cheap to call
  /// on every frame; hosts usually return a stable renderer view.
  Widget buildVideo(BuildContext context);

  Future<void> connect();

  Future<void> disconnect();

  Future<void> dispose();

  Future<void> sendInput(DesktopInputEvent event);

  Future<void> sendText(String text);

  Future<void> setControlMode(DesktopControlMode mode);
}
