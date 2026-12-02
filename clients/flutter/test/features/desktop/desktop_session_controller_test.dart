import 'package:anytty_native/src/features/desktop/data/fake_desktop_transport.dart';
import 'package:anytty_native/src/features/desktop/domain/desktop_session.dart';
import 'package:anytty_native/src/features/desktop/presentation/desktop_session_controller.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('fake desktop connects and enforces the control mode', () async {
    final fake = FakeDesktopTransport(connectDelay: Duration.zero);
    final controller = DesktopSessionController(fake);
    addTearDown(controller.dispose);

    expect(controller.state.phase, DesktopSessionPhase.idle);
    await controller.connect();
    expect(controller.state.phase, DesktopSessionPhase.connected);
    expect(controller.state.canControl, isTrue);
    expect(controller.state.stats.width, 1920);

    const event = DesktopPointerEvent(position: Offset(0.25, 0.75), down: true);
    await controller.sendInput(event);
    expect(fake.lastInput.value, event);

    await controller.setControlMode(DesktopControlMode.viewOnly);
    expect(controller.state.canControl, isFalse);
    await controller.sendInput(
      const DesktopPointerEvent(position: Offset(0.5, 0.5), down: true),
    );
    expect(fake.lastInput.value, event, reason: 'view-only drops input');

    await controller.sendText('ignored while view-only');
    expect(fake.lastInput.value, event);

    await controller.setControlMode(DesktopControlMode.control);
    await controller.sendText('hello');
    expect(fake.lastInput.value, isA<DesktopTextEvent>());
  });

  test('unknown stats are rendered explicitly, not as placeholders', () {
    const stats = DesktopSessionStats(width: 1280, height: 832);
    expect(stats.summary, contains('1280×832'));
    expect(stats.summary, contains('fps —'));
    expect(stats.summary, contains('latency —'));
    expect(stats.summary, contains('bitrate —'));
    expect(const DesktopSessionStats().summary, contains('resolution —'));
  });

  test('idle residual stats are labeled and do not imply full-rate jank', () {
    const idle = DesktopSessionStats(
      width: 2560,
      height: 1666,
      fps: 17,
      sourceFps: 18,
      p95FrameIntervalMs: 111,
      jankFrames: 79,
    );
    expect(idle.isIdleResidual, isTrue);
    expect(idle.summary, startsWith('idle · '));

    const live = DesktopSessionStats(
      width: 2560,
      height: 1666,
      fps: 60,
      sourceFps: 60,
      p95FrameIntervalMs: 18,
    );
    expect(live.isIdleResidual, isFalse);
    expect(live.summary, isNot(startsWith('idle · ')));
  });

  test('toggleControlMode flips between view-only and control', () async {
    final fake = FakeDesktopTransport(connectDelay: Duration.zero);
    final controller = DesktopSessionController(fake);
    addTearDown(controller.dispose);

    await controller.connect();
    await controller.toggleControlMode();
    expect(controller.state.controlMode, DesktopControlMode.viewOnly);
    await controller.toggleControlMode();
    expect(controller.state.controlMode, DesktopControlMode.control);
  });
}
