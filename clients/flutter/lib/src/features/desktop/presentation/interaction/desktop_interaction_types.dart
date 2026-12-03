/// Touch input model for the remote desktop.
enum DesktopTouchMode {
  /// Taps and drags map to the absolute point under the finger.
  direct,

  /// One finger moves the remote cursor relatively, like a trackpad.
  trackpad,
}

/// Remote operating-system profile used for gesture documentation and defaults.
enum DesktopRemoteOsProfile { macOS, windows, custom }

/// Vertical swipe directions recognised when three fingers move together.
enum DesktopThreeFingerSwipe { up, down }

/// What a long-press on the anchor puck does while it is held.
enum DesktopAnchorBehavior {
  /// Freeze the remote cursor in place and keep accepting clicks there.
  freezeCursor,

  /// Freeze the cursor and hold the remote left button until the anchor is
  /// released. Useful for drag-and-drop across a long distance.
  holdLeftButton,
}
