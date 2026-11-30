import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../app/anytty_localizations.dart';
import '../../../app/providers.dart';
import '../data/fake_desktop_transport.dart';
import '../data/native_desktop_transport.dart';
import 'desktop_session_screen.dart';

const _devHost = String.fromEnvironment('ANYTTY_DESKTOP_HOST');
const _devToken = String.fromEnvironment('ANYTTY_DESKTOP_TOKEN');

/// `/desktop` entry point.
///
/// Without `ANYTTY_DESKTOP_HOST` it keeps the Phase 0 fake preview. With the
/// define set, it connects to the development signaling host using the Go/Pion
/// client and the platform texture bridge.
final class DesktopSessionRoute extends ConsumerWidget {
  const DesktopSessionRoute({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (_devHost.isEmpty) {
      return DesktopSessionScreen(transport: FakeDesktopTransport());
    }
    final runtime = ref.watch(anyttyRuntimeProvider);
    return runtime.when(
      data: (value) => DesktopSessionScreen(
        transport: NativeDesktopTransport(
          engineHandle: value.nativeEngineHandle,
          host: Uri.parse(_devHost),
          token: _devToken,
        ),
        title: anyttyText(
          context,
          en: 'Remote desktop (dev)',
          zh: '远程桌面（开发）',
        ),
      ),
      loading: () => const Scaffold(
        body: Center(child: CircularProgressIndicator()),
      ),
      error: (error, stackTrace) => Scaffold(
        body: Center(
          child: Text(
            anyttyText(
              context,
              en: 'Remote desktop engine is not ready',
              zh: '远程桌面引擎未就绪',
            ),
          ),
        ),
      ),
    );
  }
}
