import 'dart:convert';
import 'dart:typed_data';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'package:anytty_native/src/features/desktop/data/desktop_signaling.dart';
import 'package:anytty_native/src/features/desktop/data/dev_http_desktop_signaling.dart';
import 'package:anytty_native/src/features/desktop/data/endpoint_desktop_signaling.dart';
import 'package:anytty_native/src/generated/proto/apipb/application.pb.dart';
import 'package:anytty_native/src/generated/proto/apipb/common.pb.dart';

final class _DisplayExecutor {
  final List<CommandEnvelope> commands = <CommandEnvelope>[];
  final List<DesktopDisplayInfo> displays;
  final int selectedDisplayId;

  _DisplayExecutor({
    this.displays = const <DesktopDisplayInfo>[],
    this.selectedDisplayId = 0,
  });

  Future<ResultEnvelope> execute(CommandEnvelope command) async {
    commands.add(command.deepCopy());
    if (!command.hasDesktopSessionOpen()) {
      return ResultEnvelope(acknowledge: AcknowledgeResult());
    }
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
        width: 2560,
        height: 1440,
        codec: 'h265',
        displays: displays,
        selectedDisplayId: selectedDisplayId,
      ),
    );
  }
}

void main() {
  test('open sends displayId and parses the display catalog', () async {
    final executor = _DisplayExecutor(
      selectedDisplayId: 7,
      displays: <DesktopDisplayInfo>[
        DesktopDisplayInfo(
          id: 7,
          name: 'Studio Display',
          x: -2560,
          y: 0,
          width: 2560,
          height: 1440,
          pixelWidth: 5120,
          pixelHeight: 2880,
          scale: 2,
        ),
        DesktopDisplayInfo(
          id: 1,
          name: 'Built-in',
          width: 1710,
          height: 1112,
          pixelWidth: 3420,
          pixelHeight: 2224,
          primary: true,
          scale: 2,
        ),
      ],
    );
    final signaling = EndpointDesktopSignaling(executor: executor.execute);

    final offer = await signaling.open(
      settings: const DesktopStreamSettings(displayId: 7),
    );

    expect(executor.commands.single.desktopSessionOpen.displayId, 7);
    expect(offer.selectedDisplayId, 7);
    expect(offer.displays, hasLength(2));
    expect(offer.displays.first.id, 7);
    expect(offer.displays.first.name, 'Studio Display');
    expect(offer.displays.first.x, -2560);
    expect(offer.displays.first.pixelWidth, 5120);
    expect(offer.displays.first.scale, 2);
    expect(offer.displays.last.primary, isTrue);
  });

  test('old endpoints with no display fields stay compatible', () async {
    final executor = _DisplayExecutor();
    final signaling = EndpointDesktopSignaling(executor: executor.execute);

    final offer = await signaling.open();

    expect(executor.commands.single.desktopSessionOpen.displayId, 0);
    expect(offer.displays, isEmpty);
    expect(offer.selectedDisplayId, 0);
  });

  test('dev HTTP signaling parses the display payload', () async {
    final client = MockClient((request) async {
      return http.Response(
        jsonEncode({
          'sessionId': 'session-1',
          'offer': 'v=0\r\noffer',
          'width': 1280,
          'height': 720,
          'codec': 'h264',
          'displays': [
            {
              'id': 2,
              'name': 'Side display',
              'x': -1280,
              'y': 0,
              'width': 1280,
              'height': 720,
              'pixelWidth': 2560,
              'pixelHeight': 1440,
              'primary': false,
              'scale': 2,
            },
          ],
          'selectedDisplayId': 2,
        }),
        200,
      );
    });
    final signaling = DevHttpDesktopSignaling(
      host: Uri.parse('http://127.0.0.1:8787'),
      httpClient: client,
    );

    final offer = await signaling.open(
      settings: const DesktopStreamSettings(displayId: 2),
    );

    expect(offer.displays.single.id, 2);
    expect(offer.displays.single.x, -1280);
    expect(offer.displays.single.resolutionLabel, '2560×1440');
    expect(offer.selectedDisplayId, 2);
  });
}
