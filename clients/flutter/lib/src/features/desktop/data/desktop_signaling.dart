/// Signaling contract used by [NativeDesktopTransport].
///
/// Implementations move only the SDP offer/answer and control mode. Media and
/// input stay on the Go/Pion desktop peer.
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
  Future<DesktopSignalingOffer> open({bool viewOnly = false});

  Future<void> answer(DesktopSignalingOffer offer, String sdp);

  Future<void> setViewOnly(DesktopSignalingOffer offer, bool viewOnly);

  Future<void> close(DesktopSignalingOffer offer);
}
