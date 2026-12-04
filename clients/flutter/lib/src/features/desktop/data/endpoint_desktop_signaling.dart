import '../../../generated/proto/apipb/application.pb.dart';
import '../../../generated/proto/apipb/common.pb.dart';
import '../domain/desktop_display.dart';
import 'desktop_signaling.dart';

/// Executes one generated access application command.
typedef DesktopCommandExecutor = Future<ResultEnvelope> Function(
  CommandEnvelope command,
);

final class EndpointDesktopSignalingOffer extends DesktopSignalingOffer {
  const EndpointDesktopSignalingOffer({
    required this.resource,
    required super.sdp,
    required super.width,
    required super.height,
    required super.viewOnly,
    required super.codec,
    super.displays,
    super.selectedDisplayId,
  }) : super(sessionId: '');

  final ResourceHandle resource;
}

/// Desktop signaling over the authenticated endpoint access session.
///
/// The same session carries terminal/file commands and the desktop resource
/// stream; no bearer token, second listener or desktop-only ICE/TURN path is
/// involved. SDP mode remains only for the development HTTP harness.
final class EndpointDesktopSignaling implements DesktopSignaling {
  EndpointDesktopSignaling({required this.executor});

  final DesktopCommandExecutor executor;

  @override
  Future<DesktopSignalingOffer> open({
    bool viewOnly = false,
    DesktopStreamSettings? settings,
    List<String> codecs = const <String>[],
  }) async {
    final requested = settings ?? const DesktopStreamSettings();
    final result = await executor(
      CommandEnvelope(
        desktopSessionOpen: DesktopSessionOpenCommand(
          viewOnly: viewOnly,
          width: requested.width,
          height: requested.height,
          fps: requested.fps,
          bitrateKbps: requested.bitrateKbps,
          codecs: codecs,
          displayId: requested.displayId,
        ),
      ),
    );
    if (result.whichResult() != ResultEnvelope_Result.desktopSessionOpen) {
      throw StateError('desktop session open response was incomplete');
    }
    final opened = result.desktopSessionOpen;
    if (!opened.hasResource() || opened.resource.opaqueToken.isEmpty) {
      throw StateError('desktop session open response is missing the resource');
    }
    return EndpointDesktopSignalingOffer(
      resource: opened.resource.deepCopy(),
      sdp: opened.offer,
      width: opened.width > 0 ? opened.width : 1280,
      height: opened.height > 0 ? opened.height : 832,
      viewOnly: opened.viewOnly,
      codec: opened.codec.isEmpty ? 'h264' : opened.codec,
      displays: [
        for (final display in opened.displays)
          DesktopDisplay(
            id: display.id,
            name: display.name.isEmpty ? 'Display ${display.id}' : display.name,
            x: display.x,
            y: display.y,
            width: display.width,
            height: display.height,
            pixelWidth: display.pixelWidth,
            pixelHeight: display.pixelHeight,
            primary: display.primary,
            scale: display.scale,
          ),
      ],
      selectedDisplayId: opened.selectedDisplayId,
    );
  }

  @override
  Future<void> answer(DesktopSignalingOffer offer, String sdp) async {
    if (sdp.isEmpty) return;
    final resource = _resource(offer);
    final result = await executor(
      CommandEnvelope(
        desktopSessionAnswer: DesktopSessionAnswerCommand(
          resource: resource,
          answer: sdp,
        ),
      ),
    );
    _requireAcknowledge(result, 'desktop session answer');
  }

  @override
  Future<void> setViewOnly(DesktopSignalingOffer offer, bool viewOnly) async {
    final resource = _resource(offer);
    final result = await executor(
      CommandEnvelope(
        desktopSessionControl: DesktopSessionControlCommand(
          resource: resource,
          viewOnly: viewOnly,
        ),
      ),
    );
    _requireAcknowledge(result, 'desktop session control');
  }

  @override
  Future<void> close(DesktopSignalingOffer offer) async {
    if (offer is! EndpointDesktopSignalingOffer) return;
    try {
      final result = await executor(
        CommandEnvelope(
          desktopSessionClose: DesktopSessionCloseCommand(
            resource: offer.resource,
          ),
        ),
      );
      _requireAcknowledge(result, 'desktop session close');
    } catch (_) {
      // The access session or peer may already be gone.
    }
  }

  ResourceHandle _resource(DesktopSignalingOffer offer) {
    if (offer is! EndpointDesktopSignalingOffer) {
      throw ArgumentError.value(offer, 'offer', 'is not an endpoint offer');
    }
    return offer.resource;
  }

  void _requireAcknowledge(ResultEnvelope result, String operation) {
    if (result.whichResult() != ResultEnvelope_Result.acknowledge) {
      throw StateError('$operation was not acknowledged');
    }
  }
}
