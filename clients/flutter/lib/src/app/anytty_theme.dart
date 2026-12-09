import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'app_color_preferences.dart';

@immutable
final class AnyttyPalette extends ThemeExtension<AnyttyPalette> {
  const AnyttyPalette({
    required this.background,
    required this.surface,
    required this.surfaceRaised,
    required this.border,
    required this.borderStrong,
    required this.text,
    required this.muted,
    required this.faint,
    required this.accent,
    required this.accentText,
    required this.success,
    required this.warning,
    required this.danger,
    required this.overlay,
  });

  final Color background;
  final Color surface;
  final Color surfaceRaised;
  final Color border;
  final Color borderStrong;
  final Color text;
  final Color muted;
  final Color faint;
  final Color accent;
  final Color accentText;
  final Color success;
  final Color warning;
  final Color danger;
  final Color overlay;

  static final light = _paletteFor(
    Brightness.light,
    AppColorPreferences.defaults,
  );

  static final dark = _paletteFor(
    Brightness.dark,
    AppColorPreferences.defaults,
  );

  static AnyttyPalette of(BuildContext context) =>
      Theme.of(context).extension<AnyttyPalette>() ?? light;

  @override
  AnyttyPalette copyWith({
    Color? background,
    Color? surface,
    Color? surfaceRaised,
    Color? border,
    Color? borderStrong,
    Color? text,
    Color? muted,
    Color? faint,
    Color? accent,
    Color? accentText,
    Color? success,
    Color? warning,
    Color? danger,
    Color? overlay,
  }) => AnyttyPalette(
    background: background ?? this.background,
    surface: surface ?? this.surface,
    surfaceRaised: surfaceRaised ?? this.surfaceRaised,
    border: border ?? this.border,
    borderStrong: borderStrong ?? this.borderStrong,
    text: text ?? this.text,
    muted: muted ?? this.muted,
    faint: faint ?? this.faint,
    accent: accent ?? this.accent,
    accentText: accentText ?? this.accentText,
    success: success ?? this.success,
    warning: warning ?? this.warning,
    danger: danger ?? this.danger,
    overlay: overlay ?? this.overlay,
  );

  @override
  AnyttyPalette lerp(covariant AnyttyPalette? other, double t) {
    if (other == null) return this;
    return AnyttyPalette(
      background: Color.lerp(background, other.background, t)!,
      surface: Color.lerp(surface, other.surface, t)!,
      surfaceRaised: Color.lerp(surfaceRaised, other.surfaceRaised, t)!,
      border: Color.lerp(border, other.border, t)!,
      borderStrong: Color.lerp(borderStrong, other.borderStrong, t)!,
      text: Color.lerp(text, other.text, t)!,
      muted: Color.lerp(muted, other.muted, t)!,
      faint: Color.lerp(faint, other.faint, t)!,
      accent: Color.lerp(accent, other.accent, t)!,
      accentText: Color.lerp(accentText, other.accentText, t)!,
      success: Color.lerp(success, other.success, t)!,
      warning: Color.lerp(warning, other.warning, t)!,
      danger: Color.lerp(danger, other.danger, t)!,
      overlay: Color.lerp(overlay, other.overlay, t)!,
    );
  }
}

abstract final class AnyttyMotion {
  static const quick = Duration(milliseconds: 120);
  static const standard = Duration(milliseconds: 200);
  static const routeEnter = Duration(milliseconds: 200);
  static const routeExit = Duration(milliseconds: 200);
  static const emphasized = Cubic(0.16, 1, 0.3, 1);

  static bool disabled(BuildContext context) =>
      MediaQuery.maybeOf(context)?.disableAnimations ?? false;

  static Duration resolve(BuildContext context, Duration duration) =>
      disabled(context) ? Duration.zero : duration;
}

final class AnyttyPageTransitionsBuilder extends PageTransitionsBuilder {
  const AnyttyPageTransitionsBuilder();

  @override
  Widget buildTransitions<T>(
    PageRoute<T> route,
    BuildContext context,
    Animation<double> animation,
    Animation<double> secondaryAnimation,
    Widget child,
  ) => child;
}

ThemeData anyttyTheme(
  Brightness brightness, [
  AppColorPreferences colors = AppColorPreferences.defaults,
]) {
  final dark = brightness == Brightness.dark;
  final palette = _paletteFor(brightness, colors);
  final accentContainer = _mix(
    palette.background,
    palette.accent,
    dark ? 0.22 : 0.14,
  );
  final onAccentContainer = _bestForeground(accentContainer);
  final scheme = dark
      ? ColorScheme.dark(
          primary: palette.accent,
          onPrimary: palette.accentText,
          primaryContainer: accentContainer,
          onPrimaryContainer: onAccentContainer,
          secondary: palette.muted,
          onSecondary: _bestForeground(palette.muted),
          secondaryContainer: palette.surfaceRaised,
          onSecondaryContainer: palette.text,
          error: palette.danger,
          onError: _bestForeground(palette.danger),
          surface: palette.surface,
          onSurface: palette.text,
          outline: palette.borderStrong,
          outlineVariant: palette.border,
          surfaceContainerLowest: palette.background,
          surfaceContainerLow: palette.surface,
          surfaceContainer: palette.surfaceRaised,
        )
      : ColorScheme.light(
          primary: palette.accent,
          onPrimary: palette.accentText,
          primaryContainer: accentContainer,
          onPrimaryContainer: onAccentContainer,
          secondary: palette.muted,
          onSecondary: _bestForeground(palette.muted),
          secondaryContainer: palette.surfaceRaised,
          onSecondaryContainer: palette.text,
          error: palette.danger,
          onError: _bestForeground(palette.danger),
          surface: palette.surface,
          onSurface: palette.text,
          outline: palette.borderStrong,
          outlineVariant: palette.border,
          surfaceContainerLowest: palette.background,
          surfaceContainerLow: palette.surface,
          surfaceContainer: palette.surfaceRaised,
        );
  const radius = BorderRadius.all(Radius.circular(14));
  final seed = ThemeData(
    useMaterial3: true,
    brightness: brightness,
    colorScheme: scheme,
    scaffoldBackgroundColor: palette.background,
    extensions: [palette],
    visualDensity: VisualDensity.standard,
    splashFactory: NoSplash.splashFactory,
    pageTransitionsTheme: const PageTransitionsTheme(
      builders: {
        TargetPlatform.android: AnyttyPageTransitionsBuilder(),
        TargetPlatform.iOS: AnyttyPageTransitionsBuilder(),
        TargetPlatform.macOS: AnyttyPageTransitionsBuilder(),
        TargetPlatform.linux: AnyttyPageTransitionsBuilder(),
        TargetPlatform.windows: AnyttyPageTransitionsBuilder(),
        TargetPlatform.fuchsia: AnyttyPageTransitionsBuilder(),
      },
    ),
  );
  final base = seed.copyWith(textTheme: _zeroLetterSpacing(seed.textTheme));
  return base.copyWith(
    appBarTheme: AppBarTheme(
      toolbarHeight: 52,
      backgroundColor: palette.background,
      foregroundColor: palette.text,
      surfaceTintColor: Colors.transparent,
      elevation: 0,
      scrolledUnderElevation: 0,
      systemOverlayStyle: anyttySystemUiOverlayStyle(
        brightness,
        palette: palette,
      ),
      titleTextStyle: base.textTheme.titleLarge?.copyWith(
        color: palette.text,
        fontSize: 19,
        fontWeight: FontWeight.w700,
      ),
    ),
    bottomSheetTheme: BottomSheetThemeData(
      backgroundColor: palette.surface,
      surfaceTintColor: Colors.transparent,
      modalBackgroundColor: palette.surface,
      modalBarrierColor: palette.overlay,
      showDragHandle: true,
      dragHandleColor: palette.borderStrong,
      dragHandleSize: const Size(38, 4),
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
      ),
    ),
    cardTheme: CardThemeData(
      color: palette.surface,
      surfaceTintColor: Colors.transparent,
      elevation: 0,
      margin: EdgeInsets.zero,
      shape: RoundedRectangleBorder(
        borderRadius: const BorderRadius.all(Radius.circular(18)),
        side: BorderSide(
          color: dark
              ? palette.border
              : palette.border.withValues(alpha: 0.72),
        ),
      ),
    ),
    dividerTheme: DividerThemeData(
      color: dark ? palette.border : palette.border.withValues(alpha: 0.75),
      thickness: 1,
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: dark ? palette.surfaceRaised : palette.surface,
      contentPadding: const EdgeInsets.symmetric(horizontal: 14, vertical: 13),
      border: OutlineInputBorder(
        borderRadius: radius,
        borderSide: BorderSide(color: palette.border),
      ),
      enabledBorder: OutlineInputBorder(
        borderRadius: radius,
        borderSide: BorderSide(
          color: dark ? palette.borderStrong : palette.border,
        ),
      ),
      focusedBorder: OutlineInputBorder(
        borderRadius: radius,
        borderSide: BorderSide(color: palette.accent, width: 1.6),
      ),
      labelStyle: TextStyle(color: palette.muted, fontWeight: FontWeight.w500),
      hintStyle: TextStyle(color: palette.faint),
    ),
    searchBarTheme: SearchBarThemeData(
      elevation: const WidgetStatePropertyAll(0),
      backgroundColor: WidgetStatePropertyAll(palette.surface),
      side: WidgetStatePropertyAll(BorderSide(color: palette.border)),
      shape: const WidgetStatePropertyAll(
        RoundedRectangleBorder(borderRadius: radius),
      ),
      textStyle: WidgetStatePropertyAll(
        base.textTheme.bodyMedium?.copyWith(color: palette.text),
      ),
      hintStyle: WidgetStatePropertyAll(
        base.textTheme.bodyMedium?.copyWith(color: palette.muted),
      ),
    ),
    iconButtonTheme: IconButtonThemeData(
      style: ButtonStyle(
        minimumSize: const WidgetStatePropertyAll(Size.square(48)),
        overlayColor: WidgetStatePropertyAll(
          dark ? const Color(0x18FFFFFF) : const Color(0x0D0F172A),
        ),
      ),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: ButtonStyle(
        elevation: const WidgetStatePropertyAll(0),
        minimumSize: const WidgetStatePropertyAll(Size(48, 50)),
        padding: const WidgetStatePropertyAll(
          EdgeInsets.symmetric(horizontal: 20, vertical: 12),
        ),
        shape: const WidgetStatePropertyAll(
          RoundedRectangleBorder(borderRadius: radius),
        ),
        textStyle: WidgetStatePropertyAll(
          base.textTheme.labelLarge?.copyWith(
            fontSize: 15,
            fontWeight: FontWeight.w600,
          ),
        ),
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: ButtonStyle(
        minimumSize: const WidgetStatePropertyAll(Size(48, 50)),
        padding: const WidgetStatePropertyAll(
          EdgeInsets.symmetric(horizontal: 18, vertical: 12),
        ),
        backgroundColor: WidgetStateProperty.resolveWith((states) {
          final baseBg = dark ? palette.surfaceRaised : palette.surface;
          return states.contains(WidgetState.disabled)
              ? baseBg.withValues(alpha: 0.5)
              : baseBg;
        }),
        foregroundColor: WidgetStateProperty.resolveWith(
          (states) => states.contains(WidgetState.disabled)
              ? palette.faint
              : palette.text,
        ),
        side: WidgetStateProperty.resolveWith((states) {
          if (states.contains(WidgetState.disabled)) {
            return BorderSide(color: palette.border.withValues(alpha: 0.6));
          }
          return BorderSide(
            color: dark
                ? palette.borderStrong
                : palette.borderStrong.withValues(alpha: 0.85),
          );
        }),
        shape: const WidgetStatePropertyAll(
          RoundedRectangleBorder(borderRadius: radius),
        ),
        textStyle: WidgetStatePropertyAll(
          base.textTheme.labelLarge?.copyWith(
            fontSize: 15,
            fontWeight: FontWeight.w600,
          ),
        ),
      ),
    ),
    textButtonTheme: TextButtonThemeData(
      style: ButtonStyle(
        minimumSize: const WidgetStatePropertyAll(Size(48, 48)),
        padding: const WidgetStatePropertyAll(
          EdgeInsets.symmetric(horizontal: 14, vertical: 10),
        ),
        shape: const WidgetStatePropertyAll(
          RoundedRectangleBorder(borderRadius: radius),
        ),
        textStyle: WidgetStatePropertyAll(
          base.textTheme.labelLarge?.copyWith(
            fontSize: 14,
            fontWeight: FontWeight.w600,
          ),
        ),
      ),
    ),
    popupMenuTheme: PopupMenuThemeData(
      color: palette.surface,
      surfaceTintColor: Colors.transparent,
      elevation: 6,
      shadowColor: const Color(0x1F0F172A),
      shape: RoundedRectangleBorder(
        borderRadius: const BorderRadius.all(Radius.circular(16)),
        side: BorderSide(color: palette.border),
      ),
    ),
    segmentedButtonTheme: SegmentedButtonThemeData(
      style: ButtonStyle(
        minimumSize: const WidgetStatePropertyAll(Size(48, 48)),
        side: WidgetStatePropertyAll(BorderSide(color: palette.border)),
        shape: const WidgetStatePropertyAll(
          RoundedRectangleBorder(borderRadius: radius),
        ),
      ),
    ),
    snackBarTheme: SnackBarThemeData(
      backgroundColor: palette.surfaceRaised,
      contentTextStyle: TextStyle(
        color: palette.text,
        fontSize: 13,
        fontWeight: FontWeight.w500,
        letterSpacing: 0,
      ),
      behavior: SnackBarBehavior.floating,
      elevation: 3,
      insetPadding: const EdgeInsets.fromLTRB(16, 0, 16, 14),
      shape: RoundedRectangleBorder(
        borderRadius: const BorderRadius.all(Radius.circular(14)),
        side: BorderSide(color: palette.borderStrong),
      ),
    ),
  );
}

/// Shared soft-elevated card decoration used across Device List, Terminal List,
/// Assist, and Profile screens so every surface shares one cohesive design language.
BoxDecoration anyttyCardDecoration(
  BuildContext context, {
  double radius = 18,
  Color? color,
  Color? borderColor,
}) {
  final palette = AnyttyPalette.of(context);
  final dark = Theme.of(context).brightness == Brightness.dark;
  return BoxDecoration(
    color: color ?? palette.surface,
    borderRadius: BorderRadius.circular(radius),
    border: Border.all(
      color:
          borderColor ??
          (dark ? palette.border : palette.border.withValues(alpha: 0.72)),
    ),
    boxShadow: dark
        ? [
            BoxShadow(
              color: Colors.black.withValues(alpha: 0.22),
              blurRadius: 14,
              offset: const Offset(0, 4),
            ),
          ]
        : const [
            BoxShadow(
              color: Color(0x0B0F172A),
              blurRadius: 16,
              offset: Offset(0, 5),
            ),
            BoxShadow(
              color: Color(0x050F172A),
              blurRadius: 3,
              offset: Offset(0, 1),
            ),
          ],
  );
}

TextTheme _zeroLetterSpacing(TextTheme theme) => theme.copyWith(
  displayLarge: theme.displayLarge?.copyWith(letterSpacing: 0),
  displayMedium: theme.displayMedium?.copyWith(letterSpacing: 0),
  displaySmall: theme.displaySmall?.copyWith(letterSpacing: 0),
  headlineLarge: theme.headlineLarge?.copyWith(letterSpacing: 0),
  headlineMedium: theme.headlineMedium?.copyWith(letterSpacing: 0),
  headlineSmall: theme.headlineSmall?.copyWith(letterSpacing: 0),
  titleLarge: theme.titleLarge?.copyWith(letterSpacing: 0),
  titleMedium: theme.titleMedium?.copyWith(letterSpacing: 0),
  titleSmall: theme.titleSmall?.copyWith(letterSpacing: 0),
  bodyLarge: theme.bodyLarge?.copyWith(letterSpacing: 0),
  bodyMedium: theme.bodyMedium?.copyWith(letterSpacing: 0),
  bodySmall: theme.bodySmall?.copyWith(letterSpacing: 0),
  labelLarge: theme.labelLarge?.copyWith(letterSpacing: 0),
  labelMedium: theme.labelMedium?.copyWith(letterSpacing: 0),
  labelSmall: theme.labelSmall?.copyWith(letterSpacing: 0),
);

SystemUiOverlayStyle anyttySystemUiOverlayStyle(
  Brightness brightness, {
  AnyttyPalette? palette,
}) {
  final background =
      palette?.background ??
      (brightness == Brightness.dark
          ? AnyttyPalette.dark.background
          : AnyttyPalette.light.background);
  final surfaceBrightness = ThemeData.estimateBrightnessForColor(background);
  final iconBrightness = surfaceBrightness == Brightness.dark
      ? Brightness.light
      : Brightness.dark;
  return SystemUiOverlayStyle(
    statusBarColor: background,
    statusBarIconBrightness: iconBrightness,
    statusBarBrightness: surfaceBrightness,
    systemNavigationBarColor: background,
    systemNavigationBarIconBrightness: iconBrightness,
    systemNavigationBarDividerColor: background,
    systemNavigationBarContrastEnforced: false,
  );
}

AnyttyPalette _paletteFor(Brightness brightness, AppColorPreferences colors) {
  final dark = brightness == Brightness.dark;
  if (!dark) {
    const background = Color(0xFFF4F6F9);
    const surface = Color(0xFFFFFFFF);
    const surfaceRaised = Color(0xFFF8FAFC);
    const border = Color(0xFFE5EAF2);
    const borderStrong = Color(0xFFD0D9E6);
    const text = Color(0xFF0F172A);
    const muted = Color(0xFF64748B);
    const faint = Color(0xFF94A3B8);
    final rawAccent = colors.accent == AppColorPreferences.defaults.accent
        ? const Color(0xFF1A73E8)
        : colors.accent;
    final accent = _ensureContrast(rawAccent, background, 3);
    return AnyttyPalette(
      background: background,
      surface: surface,
      surfaceRaised: surfaceRaised,
      border: border,
      borderStrong: borderStrong,
      text: text,
      muted: muted,
      faint: faint,
      accent: accent,
      accentText: _bestForeground(accent),
      success: const Color(0xFF16A34A),
      warning: const Color(0xFFD97706),
      danger: const Color(0xFFDC2626),
      overlay: const Color(0x3D000000),
    );
  }
  final background = colors.darkBackground;
  final surface = colors.darkSurface;
  final text = _bestForeground(surface);
  final accent = _ensureContrast(colors.accent, background, 3);
  return AnyttyPalette(
    background: background,
    surface: surface,
    surfaceRaised: _mix(surface, text, 0.06),
    border: _mix(surface, text, 0.11),
    borderStrong: _mix(surface, text, 0.20),
    text: text,
    muted: _mix(text, surface, 0.40),
    faint: _mix(text, surface, 0.58),
    accent: accent,
    accentText: _bestForeground(accent),
    success: const Color(0xff4ade80),
    warning: const Color(0xfffbbf24),
    danger: const Color(0xfff87171),
    overlay: const Color(0x52000000),
  );
}

Color _bestForeground(Color background) {
  const dark = Color(0xff081916);
  const light = Color(0xfff4f8f7);
  return _contrastRatio(background, dark) >= _contrastRatio(background, light)
      ? dark
      : light;
}

Color _ensureContrast(Color color, Color background, double minimum) {
  if (_contrastRatio(color, background) >= minimum) return color;
  final target =
      ThemeData.estimateBrightnessForColor(background) == Brightness.light
      ? const Color(0xff000000)
      : const Color(0xffffffff);
  for (var step = 1; step <= 20; step += 1) {
    final candidate = _mix(color, target, step / 20);
    if (_contrastRatio(candidate, background) >= minimum) return candidate;
  }
  return target;
}

double _contrastRatio(Color first, Color second) {
  final lighter = mathMax(first.computeLuminance(), second.computeLuminance());
  final darker = mathMin(first.computeLuminance(), second.computeLuminance());
  return (lighter + 0.05) / (darker + 0.05);
}

double mathMax(double first, double second) => first > second ? first : second;

double mathMin(double first, double second) => first < second ? first : second;

Color _mix(Color first, Color second, double amount) =>
    Color.lerp(first, second, amount)!;
