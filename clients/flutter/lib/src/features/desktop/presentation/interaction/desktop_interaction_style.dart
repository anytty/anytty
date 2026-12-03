import 'package:flutter/widgets.dart';

/// Dark translucent palette used by the remote-desktop interaction layer.
///
/// The video surface is always dark, so these widgets do not follow the app's
/// light/dark theme. Keeping one palette also makes the letters consistent with
/// the approved interaction mock.
abstract final class DesktopInteractionColors {
  static const panel = Color(0xF20C1418);
  static const panelRaised = Color(0xFF111B20);
  static const line = Color(0x24149BAC);
  static const lineStrong = Color(0x42A7C7CE);
  static const text = Color(0xFFE8F1F4);
  static const muted = Color(0xFF8AA1A9);
  static const faint = Color(0xFF5B7178);
  static const accent = Color(0xFF5EEAD4);
  static const accentSoft = Color(0x245EEAD4);
  static const accentText = Color(0xFF05231F);
  static const warning = Color(0xFFFBBF24);
  static const warningSoft = Color(0x24FBBF24);
  static const danger = Color(0xFFFB7185);
}
