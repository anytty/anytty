/// Signaling contract used by [NativeDesktopTransport].
///
/// Implementations move only the SDP offer/answer and control mode. Media and
/// input stay on the Go/Pion desktop peer.
final class DesktopStreamSettings {
  const DesktopStreamSettings({
    this.width = 1280,
    this.height = 832,
    this.fps = 60,
    this.bitrateKbps = 8000,
  });

  final int width;
  final int height;
  final int fps;
  final int bitrateKbps;

  DesktopStreamSettings copyWith({
    int? width,
    int? height,
    int? fps,
    int? bitrateKbps,
  }) => DesktopStreamSettings(
    width: width ?? this.width,
    height: height ?? this.height,
    fps: fps ?? this.fps,
    bitrateKbps: bitrateKbps ?? this.bitrateKbps,
  );

  @override
  bool operator ==(Object other) =>
      other is DesktopStreamSettings &&
      other.width == width &&
      other.height == height &&
      other.fps == fps &&
      other.bitrateKbps == bitrateKbps;

  @override
  int get hashCode => Object.hash(width, height, fps, bitrateKbps);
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
  });

  final String sessionId;
  final String sdp;
  final int width;
  final int height;
  final bool viewOnly;
}

abstract interface class DesktopSignaling {
  Future<DesktopSignalingOffer> open({
    bool viewOnly = false,
    DesktopStreamSettings? settings,
  });

  Future<void> answer(DesktopSignalingOffer offer, String sdp);

  Future<void> setViewOnly(DesktopSignalingOffer offer, bool viewOnly);

  Future<void> close(DesktopSignalingOffer offer);
}
