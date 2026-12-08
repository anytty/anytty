import '../domain/desktop_display.dart';

/// Preferred codec for a new desktop session.
///
/// [auto] advertises every platform codec, including PyroWave when available,
/// and lets the endpoint fall back through the normal order.
/// [h265] disables PyroWave and asks for H.265 with an H.264 fallback.
/// [h264] is the diagnostic/fallback override.
enum DesktopVideoCodecPreference { auto, h265, h264, pyrowave }

// Desktop latency profile. The host is change-driven, so a static desktop
// falls back to the 1 fps heartbeat; 30 fps remains the default because 60 fps
// raised QSV encode time and did not reduce measured presentation latency.
const _defaultDesktopFps = int.fromEnvironment(
  'ANYTTY_DESKTOP_FPS',
  defaultValue: 30,
);
const _defaultDesktopBitrateKbps = int.fromEnvironment(
  'ANYTTY_DESKTOP_BITRATE_KBPS',
  defaultValue: 8000,
);

/// Signaling contract used by [NativeDesktopTransport].
///
/// Implementations move only the SDP offer/answer and control mode. Media and
/// input stay on the Go/Pion desktop peer.
final class DesktopStreamSettings {
  const DesktopStreamSettings({
    this.width = 1280,
    this.height = 832,
    this.fps = _defaultDesktopFps,
    this.bitrateKbps = _defaultDesktopBitrateKbps,
    this.codecPreference = DesktopVideoCodecPreference.auto,
    this.displayId = 0,
  });

  final int width;
  final int height;
  final int fps;
  final int bitrateKbps;
  final DesktopVideoCodecPreference codecPreference;

  /// Host display selected for the next offer. Zero keeps the endpoint's
  /// default (primary display) and is backward compatible with old endpoints.
  final int displayId;

  DesktopStreamSettings copyWith({
    int? width,
    int? height,
    int? fps,
    int? bitrateKbps,
    DesktopVideoCodecPreference? codecPreference,
    int? displayId,
  }) => DesktopStreamSettings(
    width: width ?? this.width,
    height: height ?? this.height,
    fps: fps ?? this.fps,
    bitrateKbps: bitrateKbps ?? this.bitrateKbps,
    codecPreference: codecPreference ?? this.codecPreference,
    displayId: displayId ?? this.displayId,
  );

  @override
  bool operator ==(Object other) =>
      other is DesktopStreamSettings &&
      other.width == width &&
      other.height == height &&
      other.fps == fps &&
      other.bitrateKbps == bitrateKbps &&
      other.codecPreference == codecPreference &&
      other.displayId == displayId;

  @override
  int get hashCode =>
      Object.hash(width, height, fps, bitrateKbps, codecPreference, displayId);
}

abstract interface class DesktopStreamSettingsTransport {
  void setStreamSettings(DesktopStreamSettings settings);
}

class DesktopSignalingOffer {
  const DesktopSignalingOffer({
    required this.sessionId,
    required this.sdp,
    required this.width,
    required this.height,
    this.viewOnly = false,
    this.codec = 'h264',
    this.displays = const <DesktopDisplay>[],
    this.selectedDisplayId = 0,
  });

  final String sessionId;
  final String sdp;
  final int width;
  final int height;
  final bool viewOnly;

  /// Negotiated normalized codec ("h265" or "h264").
  final String codec;

  /// Host displays observed when the offer was created. Empty for older or
  /// non-display-backed endpoints.
  final List<DesktopDisplay> displays;

  /// Display captured by this offer; zero means the endpoint default.
  final int selectedDisplayId;
}

abstract interface class DesktopSignaling {
  Future<DesktopSignalingOffer> open({
    bool viewOnly = false,
    DesktopStreamSettings? settings,
    List<String> codecs = const <String>[],
  });

  Future<void> answer(DesktopSignalingOffer offer, String sdp);

  Future<void> setViewOnly(DesktopSignalingOffer offer, bool viewOnly);

  Future<void> close(DesktopSignalingOffer offer);
}
