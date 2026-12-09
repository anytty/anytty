import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../app/anytty_localizations.dart';
import '../../../app/providers.dart';
import '../data/endpoint_desktop_signaling.dart';
import '../data/fake_desktop_transport.dart';
import '../data/native_desktop_transport.dart';
import 'desktop_session_screen.dart';

/// Builds the production desktop transport from the authenticated endpoint
/// access session. The session is shared with terminal/file commands.
final desktopEndpointTransportProvider = FutureProvider.autoDispose
    .family<NativeDesktopTransport, String>((ref, endpointId) async {
      final runtime = await ref.watch(anyttyRuntimeProvider.future);
      final session = await ref.watch(
        endpointSessionProvider(endpointId).future,
      );
      final transport = NativeDesktopTransport(
        engineHandle: runtime.nativeEngineHandle,
        sessionHandle: session.sessionHandle,
        signaling: EndpointDesktopSignaling(executor: session.execute),
        autoReconnect: true,
      );
      var disposed = false;
      ref.onDispose(() {
        disposed = true;
        unawaited(transport.dispose());
      });
      unawaited(
        session.closed.then((_) {
          if (!disposed) unawaited(transport.disconnect());
        }),
      );
      return transport;
    });

/// Development-only `/desktop` preview entry point.
final class DesktopSessionRoute extends ConsumerWidget {
  const DesktopSessionRoute({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return DesktopSessionScreen(transport: FakeDesktopTransport());
  }
}

/// Production `/desktop/:endpointId` entry point.
final class DesktopEndpointSessionRoute extends ConsumerWidget {
  const DesktopEndpointSessionRoute({
    super.key,
    required this.endpointId,
    this.label,
  });

  final String endpointId;
  final String? label;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final transport = ref.watch(desktopEndpointTransportProvider(endpointId));
    return transport.when(
      data: (value) => DesktopSessionScreen(
        key: ValueKey(value),
        transport: value,
        endpointId: endpointId,
        title: label?.trim().isNotEmpty == true ? label : endpointId,
      ),
      loading: () =>
          const Scaffold(body: Center(child: CircularProgressIndicator())),
      error: (error, stackTrace) => Scaffold(
        appBar: AppBar(title: Text(label ?? endpointId)),
        body: Center(
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: Text(
              anyttyText(
                context,
                en: 'Desktop session could not connect: $error',
                zh: '桌面会话无法连接：$error',
              ),
              textAlign: TextAlign.center,
            ),
          ),
        ),
      ),
    );
  }
}
