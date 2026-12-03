import 'desktop_interaction_types.dart';

/// USB HID usages used for remote desktop shortcuts.
///
/// The host maps these layout-independent usages to the platform key codes.
abstract final class DesktopHidUsage {
  static const int escape = 0x29;
  static const int tab = 0x2b;
  static const int arrowUp = 0x52;
  static const int d = 0x07;
  static const int leftControl = 0xe0;
  static const int leftGui = 0xe3;
}

/// One remote shortcut produced by a local trackpad gesture.
final class DesktopRemoteShortcut {
  const DesktopRemoteShortcut({required this.modifiers, required this.keyCode});

  final List<int> modifiers;
  final int keyCode;
}

/// Maps a three-finger vertical swipe to the closest native remote shortcut.
///
/// macOS uses Control-Up for Mission Control and Escape to leave it. Windows
/// uses Win-Tab for Task View and Win-D for Show Desktop. Custom profiles have
/// no implicit mapping because any shortcut choice would be arbitrary.
DesktopRemoteShortcut? desktopThreeFingerShortcut(
  DesktopRemoteOsProfile profile,
  DesktopThreeFingerSwipe swipe,
) {
  return switch (profile) {
    DesktopRemoteOsProfile.macOS => switch (swipe) {
      DesktopThreeFingerSwipe.up => const DesktopRemoteShortcut(
        modifiers: [DesktopHidUsage.leftControl],
        keyCode: DesktopHidUsage.arrowUp,
      ),
      DesktopThreeFingerSwipe.down => const DesktopRemoteShortcut(
        modifiers: [],
        keyCode: DesktopHidUsage.escape,
      ),
    },
    DesktopRemoteOsProfile.windows => switch (swipe) {
      DesktopThreeFingerSwipe.up => const DesktopRemoteShortcut(
        modifiers: [DesktopHidUsage.leftGui],
        keyCode: DesktopHidUsage.tab,
      ),
      DesktopThreeFingerSwipe.down => const DesktopRemoteShortcut(
        modifiers: [DesktopHidUsage.leftGui],
        keyCode: DesktopHidUsage.d,
      ),
    },
    DesktopRemoteOsProfile.custom => null,
  };
}
