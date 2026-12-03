import 'dart:convert';

import 'package:http/http.dart' as http;

import '../domain/desktop_display.dart';
import 'desktop_signaling.dart';

/// Development-only HTTP signaling harness.
///
/// This is deliberately not used by `/desktop/:endpointId`. It exists for the
/// `ANYTTY_DESKTOP_HOST` developer route and accepts the explicit bearer token
/// passed on the command line. Production signaling goes through the
/// authenticated access session in [EndpointDesktopSignaling].
final class DevHttpDesktopSignaling implements DesktopSignaling {
  DevHttpDesktopSignaling({
    required this.host,
    this.token = '',
    http.Client? httpClient,
    this.requestTimeout = const Duration(seconds: 20),
  }) : _http = httpClient ?? http.Client();

  final Uri host;
  final String token;
  final Duration requestTimeout;
  final http.Client _http;

  @override
  Future<DesktopSignalingOffer> open({
    bool viewOnly = false,
    DesktopStreamSettings? settings,
    List<String> codecs = const <String>[],
  }) async {
    final requested = settings ?? const DesktopStreamSettings();
    final payload = await _postJson('/v1/desktop/offer', {
      'width': requested.width,
      'height': requested.height,
      'fps': requested.fps,
      'bitrateKbps': requested.bitrateKbps,
      'viewOnly': viewOnly,
      'codecs': codecs,
      'displayId': requested.displayId,
    });
    final sessionId = payload['sessionId'];
    final offer = payload['offer'];
    if (sessionId is! String || offer is! String) {
      throw const FormatException('desktop offer response is incomplete');
    }
    final rawWidth = payload['width'];
    final rawHeight = payload['height'];
    final rawDisplays = payload['displays'];
    final displays = <DesktopDisplay>[
      if (rawDisplays is List)
        for (final entry in rawDisplays)
          if (entry is Map)
            DesktopDisplay.fromJson(entry.cast<String, Object?>()),
    ];
    final rawSelected = payload['selectedDisplayId'];
    return DesktopSignalingOffer(
      sessionId: sessionId,
      sdp: offer,
      width: rawWidth is int && rawWidth > 0 ? rawWidth : 1280,
      height: rawHeight is int && rawHeight > 0 ? rawHeight : 832,
      codec:
          payload['codec'] is String && (payload['codec'] as String).isNotEmpty
          ? payload['codec'] as String
          : 'h264',
      displays: displays,
      selectedDisplayId: rawSelected is int && rawSelected > 0 ? rawSelected : 0,
    );
  }

  @override
  Future<void> answer(DesktopSignalingOffer offer, String sdp) async {
    await _postJson('/v1/desktop/answer', {
      'sessionId': offer.sessionId,
      'answer': sdp,
    });
  }

  @override
  Future<void> setViewOnly(DesktopSignalingOffer offer, bool viewOnly) async {
    // The dev host receives the control frame on the input data channel.
  }

  @override
  Future<void> close(DesktopSignalingOffer offer) async {
    if (offer.sessionId.isEmpty) return;
    try {
      await _http
          .delete(
            host.resolve('/v1/desktop/session/${offer.sessionId}'),
            headers: {if (token.isNotEmpty) 'Authorization': 'Bearer $token'},
          )
          .timeout(requestTimeout);
    } catch (_) {
      // The host may already be gone; disconnect is best-effort.
    }
  }

  Future<Map<String, Object?>> _postJson(
    String path,
    Map<String, Object?> body,
  ) async {
    final response = await _http
        .post(
          host.resolve(path),
          headers: {
            'Content-Type': 'application/json',
            if (token.isNotEmpty) 'Authorization': 'Bearer $token',
          },
          body: jsonEncode(body),
        )
        .timeout(requestTimeout);
    if (response.statusCode < 200 || response.statusCode >= 300) {
      throw StateError(
        'desktop signaling $path failed: ${response.statusCode} '
        '${response.body}',
      );
    }
    final decoded = jsonDecode(response.body);
    if (decoded is! Map) {
      throw const FormatException('desktop signaling response is not a map');
    }
    return decoded.cast<String, Object?>();
  }
}
