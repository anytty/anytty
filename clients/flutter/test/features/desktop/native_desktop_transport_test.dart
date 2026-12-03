import 'dart:convert';
import 'dart:typed_data';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'package:anytty_native/src/features/desktop/data/desktop_signaling.dart';
import 'package:anytty_native/src/features/desktop/data/desktop_texture_platform.dart';
import 'package:anytty_native/src/features/desktop/data/dev_http_desktop_signaling.dart';
import 'package:anytty_native/src/features/desktop/data/endpoint_desktop_signaling.dart';
import 'package:anytty_native/src/features/desktop/data/native_desktop_transport.dart';
import 'package:anytty_native/src/features/desktop/domain/desktop_session.dart';
import 'package:anytty_native/src/generated/proto/apipb/application.pb.dart';
import 'package:anytty_native/src/generated/proto/apipb/common.pb.dart';

final class _FakeDesktopTexturePlatform
    implements
        DesktopTexturePlatform,
        DesktopTextureCodecs,
        DesktopTextureMetrics {
  int? engineHandle;
  String? offer;
  int? width;
  int? height;
  String? codec;
  List<String> supportedCodecs = const <String>['h264'];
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
    int width = 1280,
    int height = 720,
    int fps = 30,
    String codec = 'h264',
  }) async {
    this.engineHandle = engineHandle;
    this.offer = offer;
    this.width = width;
    this.height = height;
    this.codec = codec;
    startCount += 1;
    closed = false;
    return const DesktopTextureStart(textureId: 42, answer: 'v=0\r\nanswer');
  }

  @override
  Future<List<String>> supportedVideoCodecs() async => supportedCodecs;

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
    return DesktopTextureStats(
      decodedFrames: sample.decodedFrames + statsReads * 10,
      receivedBytes: sample.receivedBytes + statsReads * 1000,
      width: sample.width,
      height: sample.height,
      lastFrameAge: sample.lastFrameAge,
      p95FrameIntervalMs: sample.p95FrameIntervalMs,
      maxFrameIntervalMs: sample.maxFrameIntervalMs,
      jankFrames: sample.jankFrames,
      decodeMs: sample.decodeMs,
      codecDecodeMs: sample.codecDecodeMs,
      hostEncodeMs: sample.hostEncodeMs,
      transportMs: sample.transportMs,
      droppedFrames: sample.droppedFrames,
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

http.Client _signalingClient(
  List<http.Request> requests, {
  String codec = 'h264',
}) {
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
            'codec': codec,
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

final class _FakeEndpointExecutor {
  final List<CommandEnvelope> commands = <CommandEnvelope>[];
  final bool forceViewOnly;
  final String codec;

  _FakeEndpointExecutor({this.forceViewOnly = false, this.codec = 'h264'});

  Future<ResultEnvelope> execute(CommandEnvelope command) async {
    commands.add(command.deepCopy());
    if (command.hasDesktopSessionOpen()) {
      return ResultEnvelope(
        desktopSessionOpen: DesktopSessionOpenResult(
          resource: ResourceHandle(
            opaqueToken: Uint8List.fromList(<int>[1, 2, 3]),
            kind: ResourceKind.RESOURCE_KIND_DESKTOP_SESSION,
            session: EndpointSessionStamp(
              endpointId: 'endpoint-1',
              routeId: 'direct',
              generation: Int64(1),
            ),
            generation: Int64(1),
          ),
          offer: 'v=0\r\noffer',
          width: 1280,
          height: 832,
          viewOnly: forceViewOnly,
          codec: codec,
        ),
      );
    }
    return ResultEnvelope(acknowledge: AcknowledgeResult());
  }
}

void main() {
  test(
    'Auto advertises H.265 first and starts the negotiated decoder',
    () async {
      final requests = <http.Request>[];
      final platform = _FakeDesktopTexturePlatform()
        ..supportedCodecs = const <String>['h265', 'h264'];
      final transport = NativeDesktopTransport(
        engineHandle: 6,
        signaling: DevHttpDesktopSignaling(
          host: Uri.parse('http://127.0.0.1:8787'),
          httpClient: _signalingClient(requests, codec: 'h265'),
        ),
        platform: platform,
        statsPollInterval: Duration.zero,
      );

      await transport.connect();
      expect(transport.state.value.codec, 'h265');
      expect(platform.codec, 'h265');
      final offer = requests.firstWhere(
        (request) => request.url.path == '/v1/desktop/offer',
      );
      final offerBody = jsonDecode(offer.body) as Map<String, Object?>;
      expect(offerBody['codecs'], <String>['h265', 'h264']);
      expect(offerBody['width'], 1280);
      expect(offerBody['height'], 832);
      expect(offerBody['fps'], 30);
      expect(offerBody['bitrateKbps'], 8000);
      await transport.dispose();
    },
  );

  test('H.264 preference forces the compatibility path', () async {
    final requests = <http.Request>[];
    final platform = _FakeDesktopTexturePlatform()
      ..supportedCodecs = const <String>['h265', 'h264'];
    final transport = NativeDesktopTransport(
      engineHandle: 6,
      signaling: DevHttpDesktopSignaling(
        host: Uri.parse('http://127.0.0.1:8787'),
        httpClient: _signalingClient(requests),
      ),
      platform: platform,
      statsPollInterval: Duration.zero,
    );
    transport.setStreamSettings(
      const DesktopStreamSettings(
        codecPreference: DesktopVideoCodecPreference.h264,
      ),
    );

    await transport.connect();
    final offer = requests.firstWhere(
      (request) => request.url.path == '/v1/desktop/offer',
    );
    expect((jsonDecode(offer.body) as Map<String, Object?>)['codecs'], <String>[
      'h264',
    ]);
    expect(platform.codec, 'h264');
    await transport.dispose();
  });

  test(
    'dev HTTP signaling connects, forwards input and enforces view-only',
    () async {
      final requests = <http.Request>[];
      final platform = _FakeDesktopTexturePlatform();
      final transport = NativeDesktopTransport(
        engineHandle: 7,
        signaling: DevHttpDesktopSignaling(
          host: Uri.parse('http://127.0.0.1:8787'),
          token: 'secret',
          httpClient: _signalingClient(requests),
        ),
        platform: platform,
        statsPollInterval: Duration.zero,
      );

      await transport.connect();
      expect(transport.state.value.phase, DesktopSessionPhase.connected);
      expect(platform.engineHandle, 7);
      expect(platform.offer, 'v=0\r\noffer');
      expect(platform.width, 1280);
      expect(platform.height, 832);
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
            (jsonDecode(utf8.decode(message))
                as Map<String, Object?>)['type'] ==
            'pointer',
      );
      expect(
        (jsonDecode(utf8.decode(pointerMessage))
            as Map<String, Object?>)['type'],
        'pointer',
      );

      await transport.sendText('héllo 世界');
      final textMessage = platform.messages.lastWhere(
        (message) =>
            (jsonDecode(utf8.decode(message))
                as Map<String, Object?>)['type'] ==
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
            (jsonDecode(utf8.decode(message))
                as Map<String, Object?>)['type'] ==
            'control',
      );
      expect(
        (jsonDecode(utf8.decode(controlMessage))
            as Map<String, Object?>)['mode'],
        'viewOnly',
      );

      final beforeViewOnly = platform.messages.length;
      await transport.sendInput(
        const DesktopPointerEvent(position: Offset(0.2, 0.2), down: true),
      );
      expect(platform.messages.length, beforeViewOnly);

      await transport.disconnect();
      expect(platform.closed, isTrue);
      expect(requests.any((request) => request.method == 'DELETE'), isTrue);
      expect(transport.state.value.phase, DesktopSessionPhase.closed);
      await transport.dispose();
    },
  );

  test('endpoint-backed transport uses access desktop commands', () async {
    final executor = _FakeEndpointExecutor();
    final platform = _FakeDesktopTexturePlatform();
    final transport = NativeDesktopTransport(
      engineHandle: 9,
      signaling: EndpointDesktopSignaling(executor: executor.execute),
      platform: platform,
      statsPollInterval: Duration.zero,
    );

    await transport.connect();
    expect(transport.state.value.phase, DesktopSessionPhase.connected);
    expect(transport.state.value.stats.width, 1280);
    expect(transport.state.value.stats.height, 832);
    expect(platform.offer, 'v=0\r\noffer');
    expect(platform.width, 1280);
    expect(platform.height, 832);
    expect(executor.commands.length, 2);
    expect(executor.commands[0].hasDesktopSessionOpen(), isTrue);
    expect(executor.commands[0].desktopSessionOpen.codecs, <String>['h264']);
    expect(executor.commands[1].hasDesktopSessionAnswer(), isTrue);
    expect(executor.commands[1].desktopSessionAnswer.answer, 'v=0\r\nanswer');
    expect(
      executor.commands[1].desktopSessionAnswer.resource.kind,
      ResourceKind.RESOURCE_KIND_DESKTOP_SESSION,
    );

    await transport.setControlMode(DesktopControlMode.viewOnly);
    expect(executor.commands.length, 3);
    expect(executor.commands[2].hasDesktopSessionControl(), isTrue);
    expect(executor.commands[2].desktopSessionControl.viewOnly, isTrue);

    await transport.disconnect();
    expect(executor.commands.length, 4);
    expect(executor.commands[3].hasDesktopSessionClose(), isTrue);
    expect(platform.closed, isTrue);
    await transport.dispose();
  });

  test('endpoint negotiates H.265 from the client capability list', () async {
    final executor = _FakeEndpointExecutor(codec: 'h265');
    final platform = _FakeDesktopTexturePlatform()
      ..supportedCodecs = const <String>['h265', 'h264'];
    final transport = NativeDesktopTransport(
      engineHandle: 9,
      signaling: EndpointDesktopSignaling(executor: executor.execute),
      platform: platform,
      statsPollInterval: Duration.zero,
    );

    await transport.connect();
    expect(executor.commands[0].desktopSessionOpen.codecs, <String>[
      'h265',
      'h264',
    ]);
    expect(executor.commands[0].desktopSessionOpen.codecs.first, 'h265');
    expect(platform.codec, 'h265');
    expect(transport.state.value.codec, 'h265');
    await transport.dispose();
  });

  test('endpoint force view-only is reflected in transport state', () async {
    final executor = _FakeEndpointExecutor(forceViewOnly: true);
    final transport = NativeDesktopTransport(
      engineHandle: 10,
      signaling: EndpointDesktopSignaling(executor: executor.execute),
      platform: _FakeDesktopTexturePlatform(),
      statsPollInterval: Duration.zero,
    );

    await transport.connect();
    expect(transport.state.value.controlMode, DesktopControlMode.viewOnly);
    expect(transport.state.value.canControl, isFalse);
    await transport.dispose();
  });

  test('polls decoder stats and leaves latency unknown', () async {
    final requests = <http.Request>[];
    final platform = _FakeDesktopTexturePlatform()
      ..stats = const DesktopTextureStats(
        decodedFrames: 0,
        receivedBytes: 0,
        width: 1280,
        height: 832,
        lastFrameAge: Duration.zero,
      );
    final transport = NativeDesktopTransport(
      engineHandle: 11,
      signaling: DevHttpDesktopSignaling(
        host: Uri.parse('http://127.0.0.1:8787'),
        httpClient: _signalingClient(requests),
      ),
      platform: platform,
      statsPollInterval: const Duration(milliseconds: 10),
    );

    await transport.connect();
    await Future<void>.delayed(const Duration(milliseconds: 40));
    expect(transport.state.value.stats.fps, isNotNull);
    expect(transport.state.value.stats.bitrateMbps, isNotNull);
    expect(transport.state.value.stats.latencyMs, isNull);
    await transport.dispose();
  });

  test(
    'native failure hides the texture and retry starts a fresh session',
    () async {
      final requests = <http.Request>[];
      final platform = _FakeDesktopTexturePlatform();
      final transport = NativeDesktopTransport(
        engineHandle: 12,
        signaling: DevHttpDesktopSignaling(
          host: Uri.parse('http://127.0.0.1:8787'),
          httpClient: _signalingClient(requests),
        ),
        platform: platform,
        statsPollInterval: Duration.zero,
      );

      await transport.connect();
      expect(transport.state.value.phase, DesktopSessionPhase.connected);
      platform.end(DesktopTextureEndReason.failed, message: 'peer gone');
      await Future<void>.delayed(Duration.zero);
      expect(transport.state.value.phase, DesktopSessionPhase.failed);
      expect(platform.closed, isTrue);

      await transport.connect();
      expect(transport.state.value.phase, DesktopSessionPhase.connected);
      expect(platform.startCount, 2);
      await transport.dispose();
    },
  );

  test('ignores a single decoder drop without a transport hole', () async {
    final requests = <http.Request>[];
    final platform = _FakeDesktopTexturePlatform()
      ..stats = const DesktopTextureStats(
        decodedFrames: 0,
        receivedBytes: 0,
        lastFrameAge: Duration.zero,
      );
    final transport = NativeDesktopTransport(
      engineHandle: 13,
      signaling: DevHttpDesktopSignaling(
        host: Uri.parse('http://127.0.0.1:8787'),
        httpClient: _signalingClient(requests),
      ),
      platform: platform,
      statsPollInterval: const Duration(milliseconds: 10),
    );

    await transport.connect();
    platform.stats = const DesktopTextureStats(
      decodedFrames: 0,
      receivedBytes: 0,
      lastFrameAge: Duration.zero,
      droppedFrames: 1,
    );
    await Future<void>.delayed(const Duration(milliseconds: 50));
    final keyframe = platform.messages.where((message) {
      final decoded = jsonDecode(utf8.decode(message));
      return decoded is Map && decoded['type'] == 'keyframe';
    });
    expect(keyframe, isEmpty);
    await transport.dispose();
  });

  test(
    'requests a keyframe after a burst of drops and degraded pacing',
    () async {
      final requests = <http.Request>[];
      final platform = _FakeDesktopTexturePlatform()
        ..stats = const DesktopTextureStats(
          decodedFrames: 0,
          receivedBytes: 0,
          lastFrameAge: Duration.zero,
        );
      final transport = NativeDesktopTransport(
        engineHandle: 14,
        signaling: DevHttpDesktopSignaling(
          host: Uri.parse('http://127.0.0.1:8787'),
          httpClient: _signalingClient(requests),
        ),
        platform: platform,
        statsPollInterval: const Duration(milliseconds: 10),
      );

      await transport.connect();
      platform.stats = const DesktopTextureStats(
        decodedFrames: 0,
        receivedBytes: 0,
        lastFrameAge: Duration.zero,
        droppedFrames: 10,
        maxFrameIntervalMs: 250,
      );
      await Future<void>.delayed(const Duration(milliseconds: 50));
      final keyframe = platform.messages.where((message) {
        final decoded = jsonDecode(utf8.decode(message));
        return decoded is Map && decoded['type'] == 'keyframe';
      });
      expect(keyframe, isNotEmpty);
      await transport.dispose();
    },
  );

  testWidgets('renders a Texture once connected', (tester) async {
    final requests = <http.Request>[];
    final transport = NativeDesktopTransport(
      engineHandle: 8,
      signaling: DevHttpDesktopSignaling(
        host: Uri.parse('http://127.0.0.1:8787'),
        httpClient: _signalingClient(requests),
      ),
      platform: _FakeDesktopTexturePlatform(),
      statsPollInterval: Duration.zero,
    );

    await transport.connect();
    await tester.pumpWidget(
      MaterialApp(
        home: Builder(builder: (context) => transport.buildVideo(context)),
      ),
    );
    expect(find.byType(Texture), findsOneWidget);
    await transport.dispose();
  });
}
