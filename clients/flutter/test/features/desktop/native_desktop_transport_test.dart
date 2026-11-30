import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'package:anytty_native/src/features/desktop/data/desktop_texture_platform.dart';
import 'package:anytty_native/src/features/desktop/data/native_desktop_transport.dart';
import 'package:anytty_native/src/features/desktop/domain/desktop_session.dart';

final class _FakeDesktopTexturePlatform implements DesktopTexturePlatform {
  int? engineHandle;
  String? offer;
  int? width;
  int? height;
  final List<Uint8List> messages = <Uint8List>[];
  bool closed = false;

  @override
  Future<DesktopTextureStart> start({
    required int engineHandle,
    required String offer,
    int width = 1280,
    int height = 720,
  }) async {
    this.engineHandle = engineHandle;
    this.offer = offer;
    this.width = width;
    this.height = height;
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
}

http.Client _signalingClient(List<http.Request> requests) {
  return MockClient((request) async {
    requests.add(request);
    switch (request.url.path) {
      case '/v1/desktop/offer':
        return http.Response(
          jsonEncode({'sessionId': 'session-1', 'offer': 'v=0\r\noffer'}),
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
  test('connects through signaling and forwards input', () async {
    final requests = <http.Request>[];
    final platform = _FakeDesktopTexturePlatform();
    final transport = NativeDesktopTransport(
      engineHandle: 7,
      host: Uri.parse('http://127.0.0.1:8787'),
      token: 'secret',
      platform: platform,
      httpClient: _signalingClient(requests),
    );

    await transport.connect();
    expect(transport.state.value.phase, DesktopSessionPhase.connected);
    expect(platform.engineHandle, 7);
    expect(platform.offer, 'v=0\r\noffer');
    expect(platform.width, 1280);
    expect(platform.height, 720);
    expect(
      requests.first.headers['Authorization'],
      'Bearer secret',
    );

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

    await transport.disconnect();
    expect(platform.closed, isTrue);
    expect(
      requests.any((request) => request.method == 'DELETE'),
      isTrue,
    );
    expect(transport.state.value.phase, DesktopSessionPhase.closed);
    await transport.dispose();
  });

  testWidgets('renders a Texture once connected', (tester) async {
    final requests = <http.Request>[];
    final platform = _FakeDesktopTexturePlatform();
    final transport = NativeDesktopTransport(
      engineHandle: 8,
      host: Uri.parse('http://127.0.0.1:8787'),
      platform: platform,
      httpClient: _signalingClient(requests),
    );

    await transport.connect();
    await tester.pumpWidget(
      MaterialApp(
        home: Builder(
          builder: (context) => transport.buildVideo(context),
        ),
      ),
    );
    expect(find.byType(Texture), findsOneWidget);
    await transport.dispose();
  });
}
