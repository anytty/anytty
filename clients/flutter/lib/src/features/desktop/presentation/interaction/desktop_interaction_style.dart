import 'package:flutter/material.dart';

import '../../../../app/anytty_theme.dart';
import '../../../../app/app_color_preferences.dart';

/// Palette used by the remote-desktop interaction layer.
///
/// The video surface is dark, so the overlay keeps the app's dark palette even
/// when the rest of the app is in light mode. The accent and semantic colors
/// still follow the user's theme, which keeps the menu tied to AnyTTY instead
/// of looking like a separate neon HUD.
@immutable
final class DesktopInteractionColors {
  const DesktopInteractionColors({
    required this.panel,
    required this.panelRaised,
    required this.line,
    required this.lineStrong,
    required this.text,
    required this.muted,
    required this.faint,
    required this.accent,
    required this.accentSoft,
    required this.accentText,
    required this.warning,
    required this.warningSoft,
    required this.danger,
    required this.dangerSoft,
    required this.scrim,
  });

  factory DesktopInteractionColors.of(BuildContext context) {
    final live = AnyttyPalette.of(context);
    final accent = _accentOnDark(live.accent);
    final dark = AnyttyPalette.dark;
    return DesktopInteractionColors(
      panel: dark.surface,
      panelRaised: dark.surfaceRaised,
      line: dark.border,
      lineStrong: dark.borderStrong,
      text: dark.text,
      muted: dark.muted,
      faint: dark.faint,
      accent: accent,
      accentSoft: accent.withValues(alpha: 0.14),
      accentText: _bestForeground(accent),
      warning: dark.warning,
      warningSoft: dark.warning.withValues(alpha: 0.14),
      danger: dark.danger,
      dangerSoft: dark.danger.withValues(alpha: 0.14),
      scrim: dark.background.withValues(alpha: 0.44),
    );
  }

  final Color panel;
  final Color panelRaised;
  final Color line;
  final Color lineStrong;
  final Color text;
  final Color muted;
  final Color faint;
  final Color accent;
  final Color accentSoft;
  final Color accentText;
  final Color warning;
  final Color warningSoft;
  final Color danger;
  final Color dangerSoft;
  final Color scrim;
}

/// Dark app theme for standard controls inside the desktop overlay.
///
/// Wrapping the context sheet in this theme means switches, sliders, radio
/// rows and buttons use the same Material styling as the rest of AnyTTY while
/// the overlay still keeps its video-friendly dark surface.
abstract final class DesktopInteractionTheme {
  static final Map<int, ThemeData> _cache = <int, ThemeData>{};

  static ThemeData of(BuildContext context) {
    final liveAccent = AnyttyPalette.of(context).accent;
    return _cache.putIfAbsent(
      liveAccent.toARGB32(),
      () => anyttyTheme(
        Brightness.dark,
        AppColorPreferences(
          accent: _accentOnDark(liveAccent),
          darkBackground: AnyttyPalette.dark.background,
          darkSurface: AnyttyPalette.dark.surface,
        ),
      ),
    );
  }
}

Color _accentOnDark(Color accent) {
  final background = AnyttyPalette.dark.surface;
  if (_contrastRatio(accent, background) >= 3) return accent;
  for (var step = 1; step <= 20; step++) {
    final candidate = Color.lerp(accent, Colors.white, step / 20)!;
    if (_contrastRatio(candidate, background) >= 3) return candidate;
  }
  return Colors.white;
}

Color _bestForeground(Color background) {
  const dark = Color(0xff081916);
  const light = Color(0xfff4f8f7);
  return _contrastRatio(background, dark) >= _contrastRatio(background, light)
      ? dark
      : light;
}

double _contrastRatio(Color first, Color second) {
  final firstLuminance = first.computeLuminance();
  final secondLuminance = second.computeLuminance();
  final lighter = firstLuminance > secondLuminance
      ? firstLuminance
      : secondLuminance;
  final darker = firstLuminance < secondLuminance
      ? firstLuminance
      : secondLuminance;
  return (lighter + 0.05) / (darker + 0.05);
}
