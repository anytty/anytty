import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'package:anytty_native/src/features/desktop/data/desktop_texture_platform.dart';
import 'package:anytty_native/src/features/desktop/data/native_desktop_transport.dart';
import 'package:anytty_native/src/features/desktop/domain/desktop_session.dart';

final class _FakeDesktopTexturePlatform
    implements DesktopTexturePlatform, DesktopTextureMetrics {
  int? engineHandle;
  String? offer;
  int startCount = 0;
  final List<Uint8List> messages = <Uint8List>[];
  bool closed = false;
  DesktopTextureStats? stats;
  DesktopTextureEventHandler? _eventHandler;
  int statsReads = 0;

  @override
  Future<DesktopTextureStart> start({
    required int engineHandle,
    required String offer,
  }) async {
    this.engineHandle = engineHandle;
    this.offer = offer;
    startCount += 1;
    closed = false;
    return const DesktopTextureStart(textureId: 42, answer: 'v=0\r\nanswer');
  }

  @override
  Future<void> sendInput(Uint8List message) async {
    messages.add(message);
  }

  @override
  Future<void> close() async {
    closed = true;
  }

  @override
  Future<DesktopTextureStats?> readStats() async {
    final sample = stats;
    if (sample == null) return null;
    statsReads += 1;
    // Advance the counters on every read so the transport always has a real
    // delta to turn into fps/bitrate, independent of timer scheduling.
    return DesktopTextureStats(
      decodedFrames: sample.decodedFrames + statsReads * 10,
      receivedBytes: sample.receivedBytes + statsReads * 1000,
      width: sample.width,
      height: sample.height,
      lastFrameAge: sample.lastFrameAge,
    );
  }

  @override
  void setEventHandler(DesktopTextureEventHandler? handler) {
    _eventHandler = handler;
  }

  @override
  Future<void> dispose() async {
    _eventHandler = null;
  }

  void end(DesktopTextureEndReason reason, {String? message}) {
    _eventHandler?.call(DesktopTextureEvent(reason, message: message));
  }
}

http.Client _signalingClient(List<http.Request> requests) {
  return MockClient((request) async {
    requests.add(request);
    switch (request.url.path) {
      case '/v1/desktop/offer':
        return http.Response(
          jsonEncode({
            'sessionId': 'session-1',
            'offer': 'v=0\r\noffer',
            'width': 1280,
            'height': 832,
          }),
          200,
        );
      case '/v1/desktop/answer':
        return http.Response('{"ok":true}', 200);
      default:
        if (request.method == 'DELETE') {
          return http.Response('{"ok":true}', 200);
        }
        return http.Response('not found', 404);
    }
  });
}

void main() {
  test('connects through signaling and forwards unicode input', () async {
    final requests = <http.Request>[];
    final platform = _FakeDesktopTexturePlatform();
    final transport = NativeDesktopTransport(
      engineHandle: 7,
      host: Uri.parse('http://127.0.0.1:8787'),
      token: 'secret',
      platform: platform,
      httpClient: _signalingClient(requests),
      statsPollInterval: Duration.zero,
    );

    await transport.connect();
    expect(transport.state.value.phase, DesktopSessionPhase.connected);
    expect(platform.engineHandle, 7);
    expect(platform.offer, 'v=0\r\noffer');
    expect(requests.first.headers['Authorization'], 'Bearer secret');
    expect(transport.state.value.stats.width, 1280);
    expect(transport.state.value.stats.height, 832);
    expect(transport.state.value.stats.fps, isNull);
    expect(transport.state.value.stats.latencyMs, isNull);
    expect(transport.state.value.stats.bitrateMbps, isNull);

    final answerRequest = requests.firstWhere(
      (request) => request.url.path == '/v1/desktop/answer',
    );
    expect(
      (jsonDecode(answerRequest.body) as Map<String, Object?>)['answer'],
      'v=0\r\nanswer',
    );

    await transport.sendInput(
      const DesktopPointerEvent(position: Offset(0.5, 0.5), down: true),
    );
    final pointerMessage = platform.messages.lastWhere(
      (message) =>
          (jsonDecode(utf8.decode(message)) as Map<String, Object?>)['type'] ==
          'pointer',
    );
    expect(
      (jsonDecode(utf8.decode(pointerMessage)) as Map<String, Object?>)['type'],
      'pointer',
    );

    await transport.sendText('héllo 世界');
    final textMessage = platform.messages.lastWhere(
      (message) =>
          (jsonDecode(utf8.decode(message)) as Map<String, Object?>)['type'] ==
          'text',
    );
    expect(
      (jsonDecode(utf8.decode(textMessage)) as Map<String, Object?>)['text'],
      'héllo 世界',
    );

    await transport.setControlMode(DesktopControlMode.viewOnly);
    expect(transport.state.value.controlMode, DesktopControlMode.viewOnly);
    final controlMessage = platform.messages.lastWhere(
      (message) =>
          (jsonDecode(utf8.decode(message)) as Map<String, Object?>)['type'] ==
          'control',
    );
    expect(
      (jsonDecode(utf8.decode(controlMessage)) as Map<String, Object?>)['mode'],
      'viewOnly',
    );

    final beforeViewOnly = platform.messages.length;
    await transport.sendInput(
      const DesktopPointerEvent(position: Offset(0.2, 0.2), down: true),
    );
    expect(
      platform.messages.length,
      beforeViewOnly,
      reason: 'view-only drops input before it reaches the data channel',
    );

    await transport.disconnect();
    expect(platform.closed, isTrue);
    expect(requests.any((request) => request.method == 'DELETE'), isTrue);
    expect(transport.state.value.phase, DesktopSessionPhase.closed);
    await transport.dispose();
  });

  test('polls decoder stats and leaves latency explicitly unknown', () async {
    final platform = _FakeDesktopTexturePlatform();
    final transport = NativeDesktopTransport(
      engineHandle: 8,
      host: Uri.parse('http://127.0.0.1:8787'),
      platform: platform,
      httpClient: _signalingClient(<http.Request>[]),
      statsPollInterval: const Duration(milliseconds: 10),
      frameStallTimeout: Duration.zero,
    );

    platform.stats = const DesktopTextureStats(
      decodedFrames: 10,
      receivedBytes: 1000,
      width: 1280,
      height: 832,
      lastFrameAge: Duration.zero,
    );
    await transport.connect();
    await Future<void>.delayed(const Duration(milliseconds: 30));
    platform.stats = const DesktopTextureStats(
      decodedFrames: 70,
      receivedBytes: 3000,
      width: 1280,
      height: 832,
      lastFrameAge: Duration.zero,
    );
    await Future<void>.delayed(const Duration(milliseconds: 40));

    final stats = transport.state.value.stats;
    expect(stats.fps, isNotNull);
    expect(stats.fps, greaterThan(0));
    expect(stats.bitrateMbps, isNotNull);
    expect(stats.bitrateMbps, greaterThan(0));
    expect(stats.latencyMs, isNull);
    expect(stats.width, 1280);
    expect(stats.height, 832);
    await transport.dispose();
  });

  test('peer close fails the session, hides the texture and retries', () async {
    final platform = _FakeDesktopTexturePlatform();
    final requests = <http.Request>[];
    final transport = NativeDesktopTransport(
      engineHandle: 9,
      host: Uri.parse('http://127.0.0.1:8787'),
      platform: platform,
      httpClient: _signalingClient(requests),
      statsPollInterval: Duration.zero,
    );

    await transport.connect();
    expect(transport.state.value.phase, DesktopSessionPhase.connected);
    platform.end(DesktopTextureEndReason.closed, message: 'host went away');
    await Future<void>.delayed(Duration.zero);

    expect(transport.state.value.phase, DesktopSessionPhase.failed);
    expect(transport.state.value.error, contains('host went away'));
    await transport.setControlMode(DesktopControlMode.control);
    await transport.setControlMode(DesktopControlMode.viewOnly);
    expect(transport.state.value.phase, DesktopSessionPhase.failed);

    await transport.connect();
    expect(transport.state.value.phase, DesktopSessionPhase.connected);
    expect(platform.startCount, 2);
    expect(transport.state.value.controlMode, DesktopControlMode.viewOnly);

    await transport.dispose();
  });

  test('a stalled decoder fails the session and can reconnect', () async {
    final platform = _FakeDesktopTexturePlatform();
    final transport = NativeDesktopTransport(
      engineHandle: 10,
      host: Uri.parse('http://127.0.0.1:8787'),
      platform: platform,
      httpClient: _signalingClient(<http.Request>[]),
      statsPollInterval: const Duration(milliseconds: 10),
      frameStallTimeout: const Duration(milliseconds: 20),
    );

    platform.stats = const DesktopTextureStats(
      decodedFrames: 12,
      receivedBytes: 2000,
      width: 1280,
      height: 832,
      lastFrameAge: Duration(seconds: 3),
    );
    await transport.connect();
    await Future<void>.delayed(const Duration(milliseconds: 40));
    expect(transport.state.value.phase, DesktopSessionPhase.failed);
    expect(transport.state.value.error, contains('stalled'));

    platform.stats = const DesktopTextureStats(
      decodedFrames: 13,
      receivedBytes: 2200,
      width: 1280,
      height: 832,
      lastFrameAge: Duration.zero,
    );
    await transport.connect();
    expect(transport.state.value.phase, DesktopSessionPhase.connected);
    await transport.dispose();
  });

  testWidgets('renders a Texture only while connected', (tester) async {
    final platform = _FakeDesktopTexturePlatform();
    final transport = NativeDesktopTransport(
      engineHandle: 8,
      host: Uri.parse('http://127.0.0.1:8787'),
      platform: platform,
      httpClient: _signalingClient(<http.Request>[]),
      statsPollInterval: Duration.zero,
    );

    await transport.connect();
    await tester.pumpWidget(
      MaterialApp(
        home: ValueListenableBuilder<DesktopSessionState>(
          valueListenable: transport.state,
          builder: (context, state, _) => transport.buildVideo(context),
        ),
      ),
    );
    expect(find.byType(Texture), findsOneWidget);

    await transport.disconnect();
    await tester.pump();
    expect(transport.state.value.phase, DesktopSessionPhase.closed);
    expect(
      find.byType(Texture),
      findsNothing,
      reason: 'a stale texture must not stay visible after the session closes',
    );
    await tester.pumpWidget(const SizedBox());
    await transport.dispose();
  });
}
