import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:lucide_icons_flutter/lucide_icons.dart';

import '../../../../app/anytty_localizations.dart';
import '../../data/desktop_signaling.dart';
import '../../domain/desktop_audio.dart';
import '../../domain/desktop_display.dart';
import '../../domain/desktop_session.dart';
import '../desktop_display_picker.dart';
import 'desktop_gamepad.dart';
import 'desktop_interaction_layout.dart';
import 'desktop_interaction_style.dart';
import 'desktop_interaction_types.dart';

/// Tabs available in the contextual stream/input panel.
enum DesktopContextTab { stream, input, display }

/// Side sheet in landscape and bottom sheet in portrait.
///
/// The panel is the single desktop settings surface: stream, input and display.
/// It is not a persistent right rail.
final class DesktopContextPanel extends StatelessWidget {
  const DesktopContextPanel({
    super.key,
    required this.layout,
    required this.tab,
    required this.streamSettings,
    required this.touchMode,
    required this.remoteOsProfile,
    required this.anchorBehavior,
    required this.gamepadStick,
    required this.naturalScroll,
    required this.threeFingerDrag,
    required this.controlMode,
    required this.canControl,
    required this.fullscreen,
    required this.landscape,
    required this.fit,
    required this.debugOverlay,
    required this.localCursorEnabled,
    required this.zoom,
    required this.stats,
    required this.codec,
    required this.audio,
    this.supportedFrameRates = const [30, 60, 90, 120],
    required this.displays,
    required this.selectedDisplayId,
    required this.onDisplaySelected,
    required this.onTabChanged,
    required this.onClose,
    required this.onStreamSettingsChanged,
    required this.onTouchModeChanged,
    required this.onRemoteOsProfileChanged,
    required this.onAnchorBehaviorChanged,
    required this.onGamepadStickChanged,
    required this.onNaturalScrollChanged,
    required this.onThreeFingerDragChanged,
    required this.onControlModeChanged,
    required this.onFullscreenChanged,
    required this.onLandscapeChanged,
    required this.onFitChanged,
    required this.onDebugOverlayChanged,
    required this.onLocalCursorChanged,
    required this.onOpenGamepad,
    required this.onResetZoom,
    required this.onApplyStreamSettings,
  });

  final DesktopInteractionLayout layout;
  final DesktopContextTab tab;
  final DesktopStreamSettings streamSettings;
  final DesktopTouchMode touchMode;
  final DesktopRemoteOsProfile remoteOsProfile;
  final DesktopAnchorBehavior anchorBehavior;
  final Offset gamepadStick;
  final bool naturalScroll;
  final bool threeFingerDrag;
  final DesktopControlMode controlMode;
  final bool canControl;
  final bool fullscreen;
  final bool landscape;
  final BoxFit fit;
  final bool debugOverlay;
  final bool localCursorEnabled;
  final double zoom;
  final DesktopSessionStats stats;
  final String? codec;
  final DesktopAudioControls? audio;
  final List<int> supportedFrameRates;
  final List<DesktopDisplay> displays;
  final int selectedDisplayId;
  final ValueChanged<int> onDisplaySelected;
  final ValueChanged<DesktopContextTab> onTabChanged;
  final VoidCallback onClose;
  final ValueChanged<DesktopStreamSettings> onStreamSettingsChanged;
  final ValueChanged<DesktopTouchMode> onTouchModeChanged;
  final ValueChanged<DesktopRemoteOsProfile> onRemoteOsProfileChanged;
  final ValueChanged<DesktopAnchorBehavior> onAnchorBehaviorChanged;
  final ValueChanged<Offset> onGamepadStickChanged;
  final ValueChanged<bool> onNaturalScrollChanged;
  final ValueChanged<bool> onThreeFingerDragChanged;
  final ValueChanged<DesktopControlMode> onControlModeChanged;
  final ValueChanged<bool> onFullscreenChanged;
  final ValueChanged<bool> onLandscapeChanged;
  final ValueChanged<BoxFit> onFitChanged;
  final ValueChanged<bool> onDebugOverlayChanged;
  final ValueChanged<bool> onLocalCursorChanged;
  final VoidCallback onOpenGamepad;
  final VoidCallback onResetZoom;
  final VoidCallback? onApplyStreamSettings;

  bool get _portrait => layout.isPortrait;

  @override
  Widget build(BuildContext context) {
    return Theme(
      data: DesktopInteractionTheme.of(context),
      child: Builder(builder: _buildPanel),
    );
  }

  Widget _buildPanel(BuildContext context) {
    final colors = DesktopInteractionColors.of(context);
    // Position the sheet against the physical phone surface, not the fitted
    // video rectangle. In landscape the letterbox rail is still part of the
    // phone and can hold controls; using the video width here clipped the
    // rightmost labels and made the sheet feel squeezed into the desktop.
    final screen = MediaQuery.sizeOf(context);
    final screenLayout = DesktopInteractionLayout(
      viewport: screen,
      videoSize: layout.videoSize,
      fit: layout.fit,
      safeInsets: layout.safeInsets,
    );
    final safe = screenLayout.safeRect;
    final width = _portrait
        ? screen.width
        : math.min(640.0, screen.width * 0.72);
    final height = _portrait
        ? math.min(safe.height * 0.82, 680.0)
        : safe.height;
    final left = _portrait ? 0.0 : screen.width - width;
    final top = _portrait ? safe.bottom - height : safe.top;
    final radius = _portrait
        ? const BorderRadius.vertical(top: Radius.circular(16))
        : const BorderRadius.horizontal(left: Radius.circular(16));

    return Stack(
      fit: StackFit.expand,
      children: [
        TweenAnimationBuilder<double>(
          tween: Tween(begin: 0, end: 1),
          duration: const Duration(milliseconds: 220),
          curve: Curves.easeOutCubic,
          builder: (context, value, child) => GestureDetector(
            behavior: HitTestBehavior.opaque,
            onTap: onClose,
            child: ColoredBox(
              color: colors.scrim.withValues(alpha: colors.scrim.a * value),
            ),
          ),
        ),
        Positioned(
          left: left,
          top: top,
          width: width,
          height: height,
          child: TweenAnimationBuilder<double>(
            tween: Tween(begin: 0, end: 1),
            duration: const Duration(milliseconds: 260),
            curve: Curves.easeOutCubic,
            builder: (context, value, child) => Transform.translate(
              offset: _portrait
                  ? Offset(0, (1 - value) * height * 0.5)
                  : Offset((1 - value) * width, 0),
              child: Opacity(opacity: value, child: child),
            ),
            child: Container(
              key: const ValueKey('desktop-context-panel'),
              decoration: BoxDecoration(
                color: colors.panel,
                borderRadius: radius,
                border: Border.all(color: colors.line),
                boxShadow: [
                  BoxShadow(
                    color: Colors.black.withValues(alpha: 0.42),
                    blurRadius: 28,
                    offset: const Offset(0, 10),
                  ),
                ],
              ),
              clipBehavior: Clip.antiAlias,
              child: Column(
                children: [
                  if (_portrait)
                    Padding(
                      padding: const EdgeInsets.only(top: 8),
                      child: Container(
                        width: 38,
                        height: 4,
                        decoration: BoxDecoration(
                          color: colors.lineStrong,
                          borderRadius: BorderRadius.circular(4),
                        ),
                      ),
                    ),
                  _Header(
                    tab: tab,
                    onTabChanged: onTabChanged,
                    onClose: onClose,
                  ),
                  Expanded(
                    child: Stack(
                      children: [
                        Positioned.fill(
                          child: SingleChildScrollView(
                            padding: const EdgeInsets.fromLTRB(20, 14, 28, 20),
                            child: switch (tab) {
                              DesktopContextTab.stream => _StreamTab(
                                settings: streamSettings,
                                fullscreen: fullscreen,
                                stats: stats,
                                codec: codec,
                                audio: audio,
                                supportedFrameRates: supportedFrameRates,
                                displays: displays,
                                selectedDisplayId: selectedDisplayId,
                                onDisplaySelected: onDisplaySelected,
                                onChanged: onStreamSettingsChanged,
                                onFullscreenChanged: onFullscreenChanged,
                              ),
                              DesktopContextTab.input => _InputTab(
                                touchMode: touchMode,
                                remoteOsProfile: remoteOsProfile,
                                anchorBehavior: anchorBehavior,
                                gamepadStick: gamepadStick,
                                naturalScroll: naturalScroll,
                                threeFingerDrag: threeFingerDrag,
                                controlMode: controlMode,
                                zoom: zoom,
                                onTouchModeChanged: onTouchModeChanged,
                                onRemoteOsProfileChanged:
                                    onRemoteOsProfileChanged,
                                onAnchorBehaviorChanged:
                                    onAnchorBehaviorChanged,
                                onGamepadStickChanged: onGamepadStickChanged,
                                onNaturalScrollChanged: onNaturalScrollChanged,
                                onThreeFingerDragChanged:
                                    onThreeFingerDragChanged,
                                onControlModeChanged: onControlModeChanged,
                                onResetZoom: onResetZoom,
                              ),
                              DesktopContextTab.display => _DisplayTab(
                                landscape: landscape,
                                fit: fit,
                                debugOverlay: debugOverlay,
                                localCursorEnabled: localCursorEnabled,
                                onLandscapeChanged: onLandscapeChanged,
                                onFitChanged: onFitChanged,
                                onDebugOverlayChanged: onDebugOverlayChanged,
                                onLocalCursorChanged: onLocalCursorChanged,
                                canControl: canControl,
                                onOpenGamepad: onOpenGamepad,
                              ),
                            },
                          ),
                        ),
                        Positioned(
                          left: 0,
                          right: 0,
                          bottom: 0,
                          height: 8,
                          child: IgnorePointer(
                            child: DecoratedBox(
                              decoration: BoxDecoration(
                                gradient: LinearGradient(
                                  begin: Alignment.topCenter,
                                  end: Alignment.bottomCenter,
                                  colors: [
                                    colors.panel.withValues(alpha: 0),
                                    colors.panel,
                                  ],
                                ),
                              ),
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
                  if (tab == DesktopContextTab.stream)
                    _Footer(
                      tab: tab,
                      onApplyStreamSettings: onApplyStreamSettings,
                      onClose: onClose,
                    ),
                ],
              ),
            ),
          ),
        ),
      ],
    );
  }
}

final class _Header extends StatelessWidget {
  const _Header({
    required this.tab,
    required this.onTabChanged,
    required this.onClose,
  });

  final DesktopContextTab tab;
  final ValueChanged<DesktopContextTab> onTabChanged;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    final colors = DesktopInteractionColors.of(context);
    return Container(
      padding: const EdgeInsets.fromLTRB(18, 12, 12, 10),
      decoration: BoxDecoration(
        border: Border(bottom: BorderSide(color: colors.line)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  anyttyText(context, en: 'Desktop controls', zh: '桌面控制'),
                  style: TextStyle(
                    color: colors.text,
                    fontSize: 17,
                    fontWeight: FontWeight.w700,
                    letterSpacing: 0,
                  ),
                ),
              ),
              IconButton(
                key: const ValueKey('desktop-context-close'),
                tooltip: anyttyText(context, en: 'Close', zh: '关闭'),
                onPressed: onClose,
                icon: Icon(LucideIcons.x, size: 17, color: colors.muted),
                style: IconButton.styleFrom(
                  backgroundColor: colors.panelRaised,
                  side: BorderSide(color: colors.line),
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(7),
                  ),
                  minimumSize: const Size(34, 34),
                  padding: EdgeInsets.zero,
                ).copyWith(tapTargetSize: MaterialTapTargetSize.shrinkWrap),
              ),
            ],
          ),
          const SizedBox(height: 12),
          Container(
            height: 44,
            padding: const EdgeInsets.all(3),
            decoration: BoxDecoration(
              color: colors.panelRaised,
              borderRadius: BorderRadius.circular(8),
              border: Border.all(color: colors.line),
            ),
            child: Row(
              children: [
                Expanded(
                  child: _TabButton(
                    key: const ValueKey('desktop-context-tab-stream'),
                    selected: tab == DesktopContextTab.stream,
                    label: anyttyText(context, en: 'Stream', zh: '串流'),
                    colors: colors,
                    onTap: () => onTabChanged(DesktopContextTab.stream),
                  ),
                ),
                const SizedBox(width: 3),
                Expanded(
                  child: _TabButton(
                    key: const ValueKey('desktop-context-tab-input'),
                    selected: tab == DesktopContextTab.input,
                    label: anyttyText(context, en: 'Input', zh: '输入'),
                    colors: colors,
                    onTap: () => onTabChanged(DesktopContextTab.input),
                  ),
                ),
                const SizedBox(width: 3),
                Expanded(
                  child: _TabButton(
                    key: const ValueKey('desktop-context-tab-display'),
                    selected: tab == DesktopContextTab.display,
                    label: anyttyText(context, en: 'Display', zh: '显示'),
                    colors: colors,
                    onTap: () => onTabChanged(DesktopContextTab.display),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

final class _TabButton extends StatelessWidget {
  const _TabButton({
    super.key,
    required this.selected,
    required this.label,
    required this.colors,
    required this.onTap,
  });

  final bool selected;
  final String label;
  final DesktopInteractionColors colors;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      selected: selected,
      button: true,
      child: Material(
        color: selected ? colors.accent : Colors.transparent,
        borderRadius: BorderRadius.circular(6),
        child: InkWell(
          borderRadius: BorderRadius.circular(6),
          onTap: onTap,
          child: Center(
            child: Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: selected ? colors.accentText : colors.muted,
                fontSize: 12.5,
                fontWeight: selected ? FontWeight.w700 : FontWeight.w500,
              ),
            ),
          ),
        ),
      ),
    );
  }
}

final class _StreamTab extends StatelessWidget {
  const _StreamTab({
    required this.settings,
    required this.fullscreen,
    required this.stats,
    required this.codec,
    required this.audio,
    this.supportedFrameRates = const [30, 60, 90, 120],
    required this.displays,
    required this.selectedDisplayId,
    required this.onDisplaySelected,
    required this.onChanged,
    required this.onFullscreenChanged,
  });

  final DesktopStreamSettings settings;
  final bool fullscreen;
  final DesktopSessionStats stats;
  final String? codec;
  final DesktopAudioControls? audio;
  final List<int> supportedFrameRates;
  final List<DesktopDisplay> displays;
  final int selectedDisplayId;
  final ValueChanged<int> onDisplaySelected;
  final ValueChanged<DesktopStreamSettings> onChanged;
  final ValueChanged<bool> onFullscreenChanged;

  @override
  Widget build(BuildContext context) {
    final bitrateMbps = (settings.bitrateKbps / 1000)
        .clamp(2.0, 30.0)
        .toDouble();
    final resolution = '${settings.width}×${settings.height}';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (displays.isNotEmpty) ...[
          DesktopDisplayPicker(
            displays: displays,
            selectedDisplayId: selectedDisplayId,
            onSelected: onDisplaySelected,
          ),
          const SizedBox(height: 20),
        ],
        _SectionLabel(
          title: anyttyText(context, en: 'Bitrate', zh: '码率'),
          hint: anyttyText(
            context,
            en: 'Default 8 Mbps · GCC adapts',
            zh: '默认 8 Mbps · GCC 动态调整',
          ),
        ),
        Row(
          children: [
            Expanded(
              child: SliderTheme(
                data: _sliderTheme(context),
                child: Slider(
                  key: const ValueKey('desktop-stream-bitrate'),
                  min: 2,
                  max: 30,
                  divisions: 28,
                  value: bitrateMbps,
                  onChanged: (value) => onChanged(
                    settings.copyWith(bitrateKbps: (value * 1000).round()),
                  ),
                ),
              ),
            ),
            const SizedBox(width: 8),
            Padding(
              padding: const EdgeInsets.only(right: 10),
              child: SizedBox(
                width: 76,
                child: Text(
                  '${settings.bitrateKbps ~/ 1000} Mbps',
                  textAlign: TextAlign.right,
                  style: TextStyle(
                    color: DesktopInteractionColors.of(context).accent,
                    fontFamily: 'JetBrainsMonoNerd',
                    fontSize: 12,
                  ),
                ),
              ),
            ),
          ],
        ),
        const SizedBox(height: 18),
        _SectionLabel(
          title: anyttyText(context, en: 'Codec', zh: '编码格式'),
          hint: anyttyText(
            context,
            en: 'H.265 preferred, H.264 fallback',
            zh: 'H.265 优先，失败自动回退',
          ),
        ),
        _OptionRow(
          options: [
            _Option(
              key: const ValueKey('desktop-stream-codec-auto'),
              label: 'Auto',
              selected:
                  settings.codecPreference == DesktopVideoCodecPreference.auto,
              onTap: () => onChanged(
                settings.copyWith(
                  codecPreference: DesktopVideoCodecPreference.auto,
                ),
              ),
            ),
            _Option(
              key: const ValueKey('desktop-stream-codec-h264'),
              label: 'H.264',
              selected:
                  settings.codecPreference == DesktopVideoCodecPreference.h264,
              onTap: () => onChanged(
                settings.copyWith(
                  codecPreference: DesktopVideoCodecPreference.h264,
                ),
              ),
            ),
          ],
        ),
        const SizedBox(height: 18),
        _SectionLabel(
          title: anyttyText(context, en: 'Resolution', zh: '分辨率'),
          hint: anyttyText(
            context,
            en: 'Reconnects when applied',
            zh: '应用后重新连接',
          ),
        ),
        _OptionRow(
          wrap: true,
          options: [
            for (final option in const [
              (width: 1280, height: 832),
              (width: 1920, height: 1200),
              (width: 2560, height: 1600),
            ])
              _Option(
                key: ValueKey('desktop-stream-resolution-${option.width}'),
                label: '${option.width}×${option.height}',
                selected:
                    settings.width == option.width &&
                    settings.height == option.height,
                onTap: () => onChanged(
                  settings.copyWith(width: option.width, height: option.height),
                ),
              ),
          ],
        ),
        const SizedBox(height: 18),
        _SectionLabel(
          title: anyttyText(context, en: 'Frame rate', zh: '帧率'),
          hint: anyttyText(context, en: '30 fps production', zh: '30 fps 默认'),
        ),
        _OptionRow(
          options: [
            for (final fps in supportedFrameRates)
              _Option(
                key: ValueKey('desktop-stream-fps-$fps'),
                label: '$fps fps',
                selected: settings.fps == fps,
                onTap: () => onChanged(settings.copyWith(fps: fps)),
              ),
          ],
        ),
        if (audio != null) ...[
          const SizedBox(height: 20),
          _AudioSection(audio: audio!),
        ],
        const SizedBox(height: 12),
        _SwitchRow(
          controlKey: const ValueKey('desktop-fullscreen-toggle'),
          title: anyttyText(context, en: 'Fullscreen', zh: '全屏'),
          description: anyttyText(
            context,
            en: 'Hide the window chrome and system bars',
            zh: '隐藏窗口框架与系统栏',
          ),
          value: fullscreen,
          onChanged: onFullscreenChanged,
        ),
        const SizedBox(height: 12),
        _Note(
          child: Text.rich(
            TextSpan(
              children: [
                TextSpan(
                  text: anyttyText(context, en: 'Current: ', zh: '当前组合：'),
                  style: const TextStyle(fontWeight: FontWeight.w600),
                ),
                TextSpan(
                  text:
                      '${codec?.toUpperCase() ?? 'AUTO'} · ${settings.fps} fps · '
                      '$resolution · ${(settings.bitrateKbps / 1000).toStringAsFixed(0)} Mbps\n',
                ),
                TextSpan(
                  text: '${stats.resolutionLabel} · ${stats.fpsLabel} · ',
                ),
                TextSpan(text: stats.bitrateLabel),
              ],
            ),
          ),
        ),
      ],
    );
  }
}

final class _InputTab extends StatelessWidget {
  const _InputTab({
    required this.touchMode,
    required this.remoteOsProfile,
    required this.anchorBehavior,
    required this.gamepadStick,
    required this.naturalScroll,
    required this.threeFingerDrag,
    required this.controlMode,
    required this.zoom,
    required this.onTouchModeChanged,
    required this.onRemoteOsProfileChanged,
    required this.onAnchorBehaviorChanged,
    required this.onGamepadStickChanged,
    required this.onNaturalScrollChanged,
    required this.onThreeFingerDragChanged,
    required this.onControlModeChanged,
    required this.onResetZoom,
  });

  final DesktopTouchMode touchMode;
  final DesktopRemoteOsProfile remoteOsProfile;
  final DesktopAnchorBehavior anchorBehavior;
  final Offset gamepadStick;
  final bool naturalScroll;
  final bool threeFingerDrag;
  final DesktopControlMode controlMode;
  final double zoom;
  final ValueChanged<DesktopTouchMode> onTouchModeChanged;
  final ValueChanged<DesktopRemoteOsProfile> onRemoteOsProfileChanged;
  final ValueChanged<DesktopAnchorBehavior> onAnchorBehaviorChanged;
  final ValueChanged<Offset> onGamepadStickChanged;
  final ValueChanged<bool> onNaturalScrollChanged;
  final ValueChanged<bool> onThreeFingerDragChanged;
  final ValueChanged<DesktopControlMode> onControlModeChanged;
  final VoidCallback onResetZoom;

  @override
  Widget build(BuildContext context) {
    final colors = DesktopInteractionColors.of(context);
    final modeHint = touchMode == DesktopTouchMode.direct
        ? anyttyText(
            context,
            en: 'Direct touch: pinch zooms the local video. Hold the anchor in Freeze cursor mode to pan.',
            zh: '直接触摸：双指缩放本地画面；长按锚点（冻结光标）可拖动平移。',
          )
        : anyttyText(
            context,
            en: 'Touchpad: two-finger gestures go to the remote app. Hold the anchor in Freeze cursor mode to zoom and pan locally.',
            zh: '触摸板：双指手势发给远端；长按锚点（冻结光标）可缩放、平移本地画面。',
          );
    final mapping = switch (remoteOsProfile) {
      DesktopRemoteOsProfile.macOS => const [
        ('One finger', 'Move / tap click / hold right click'),
        ('Tap, then drag', 'Hold left and drag'),
        ('Two fingers', 'Scroll + inertia'),
        ('Pinch / rotate', 'Zoom / rotate'),
        ('Two-finger tap', 'Right click'),
        ('Right-edge swipe', 'Notification Center'),
        ('Three-finger up/down', 'Mission Control / App Expose'),
        ('Three-finger left/right', 'Spaces'),
        ('Three-finger tap', 'Look Up'),
        ('Four-finger up/down', 'Mission Control / App Expose'),
        ('Four-finger left/right', 'Spaces'),
        ('Four-finger pinch', 'Launchpad / Show Desktop'),
      ],
      DesktopRemoteOsProfile.windows => const [
        ('One finger', 'Move / tap click / drag'),
        ('Two fingers', 'Scroll'),
        ('Two-finger tap', 'Right click'),
        ('Three-finger up/down', 'Task View / Show desktop'),
        ('Three-finger left/right', 'Not mapped'),
        ('Pinch', 'Not mapped'),
      ],
      DesktopRemoteOsProfile.custom => const [
        ('One finger', 'Move / tap click / drag'),
        ('Two fingers', 'Scroll'),
        ('Two-finger tap', 'Right click'),
        ('Three-finger gestures', 'Not mapped'),
        ('Pinch / rotate', 'Not mapped'),
      ],
    };
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _SectionLabel(
          title: anyttyText(context, en: 'Mouse mode', zh: '鼠标模式'),
          hint: anyttyText(
            context,
            en: 'Hardware mouse stays native',
            zh: '硬件鼠标始终原生',
          ),
        ),
        _OptionRow(
          options: [
            _Option(
              key: const ValueKey('desktop-input-mode-trackpad'),
              label: anyttyText(context, en: 'Touchpad', zh: '触摸板'),
              selected: touchMode == DesktopTouchMode.trackpad,
              onTap: () => onTouchModeChanged(DesktopTouchMode.trackpad),
            ),
            _Option(
              key: const ValueKey('desktop-input-mode-direct'),
              label: anyttyText(context, en: 'Direct touch', zh: '直接点击'),
              selected: touchMode == DesktopTouchMode.direct,
              onTap: () => onTouchModeChanged(DesktopTouchMode.direct),
            ),
          ],
        ),
        const SizedBox(height: 6),
        Text(
          modeHint,
          style: TextStyle(color: colors.muted, fontSize: 11.5, height: 1.45),
        ),
        const SizedBox(height: 18),
        _SectionLabel(
          title: anyttyText(context, en: 'Remote OS', zh: '远端系统'),
          hint: anyttyText(
            context,
            en: 'Selects gesture mapping',
            zh: '决定手势映射',
          ),
        ),
        _OptionRow(
          wrap: true,
          options: [
            _Option(
              key: const ValueKey('desktop-remote-os-macos'),
              label: 'macOS',
              selected: remoteOsProfile == DesktopRemoteOsProfile.macOS,
              onTap: () =>
                  onRemoteOsProfileChanged(DesktopRemoteOsProfile.macOS),
            ),
            _Option(
              key: const ValueKey('desktop-remote-os-windows'),
              label: 'Windows',
              selected: remoteOsProfile == DesktopRemoteOsProfile.windows,
              onTap: () =>
                  onRemoteOsProfileChanged(DesktopRemoteOsProfile.windows),
            ),
            _Option(
              key: const ValueKey('desktop-remote-os-custom'),
              label: anyttyText(context, en: 'Custom', zh: '自定义'),
              selected: remoteOsProfile == DesktopRemoteOsProfile.custom,
              onTap: () =>
                  onRemoteOsProfileChanged(DesktopRemoteOsProfile.custom),
            ),
          ],
        ),
        const SizedBox(height: 18),
        _SectionLabel(
          title: anyttyText(context, en: 'Anchor behavior', zh: '锚点行为'),
          hint: anyttyText(
            context,
            en: 'Hold the puck for 260 ms',
            zh: '长按锚点 260ms 生效',
          ),
        ),
        _OptionRow(
          options: [
            _Option(
              key: const ValueKey('desktop-anchor-behavior-freeze'),
              label: anyttyText(context, en: 'Freeze cursor', zh: '冻结光标'),
              selected: anchorBehavior == DesktopAnchorBehavior.freezeCursor,
              onTap: () =>
                  onAnchorBehaviorChanged(DesktopAnchorBehavior.freezeCursor),
            ),
            _Option(
              key: const ValueKey('desktop-anchor-behavior-left'),
              label: anyttyText(context, en: 'Hold left', zh: '按住左键'),
              selected: anchorBehavior == DesktopAnchorBehavior.holdLeftButton,
              onTap: () =>
                  onAnchorBehaviorChanged(DesktopAnchorBehavior.holdLeftButton),
            ),
          ],
        ),
        const SizedBox(height: 18),
        _SectionLabel(
          title: anyttyText(context, en: 'Joystick position', zh: '摇杆位置（锚点）'),
          hint: anyttyText(
            context,
            en: 'Normalized to the phone screen',
            zh: '按手机屏幕比例设置',
          ),
        ),
        _GamepadStickPosition(
          value: gamepadStick,
          onChanged: onGamepadStickChanged,
        ),
        const SizedBox(height: 12),
        _SwitchRow(
          controlKey: const ValueKey('desktop-natural-scroll-toggle'),
          title: anyttyText(context, en: 'Natural scrolling', zh: '自然滚动方向'),
          description: anyttyText(
            context,
            en: 'Two fingers up move content with the fingers',
            zh: '双指上推，内容跟随手指',
          ),
          value: naturalScroll,
          onChanged: onNaturalScrollChanged,
        ),
        _SwitchRow(
          controlKey: const ValueKey('desktop-three-finger-drag-toggle'),
          title: anyttyText(context, en: 'Three-finger drag', zh: '三指拖拽'),
          description: anyttyText(
            context,
            en: 'Moves the cursor with the left button held; disables three-finger swipes',
            zh: '三指移动并按住左键；关闭三指系统滑动',
          ),
          value: threeFingerDrag,
          onChanged: onThreeFingerDragChanged,
        ),
        _SwitchRow(
          controlKey: const ValueKey('desktop-control-mode-toggle'),
          title: anyttyText(context, en: 'Remote control', zh: '远程控制'),
          description: anyttyText(
            context,
            en: 'Off sends input as view-only',
            zh: '关闭后仅查看，不再发送输入',
          ),
          value: controlMode == DesktopControlMode.control,
          onChanged: (value) => onControlModeChanged(
            value ? DesktopControlMode.control : DesktopControlMode.viewOnly,
          ),
        ),
        const SizedBox(height: 8),
        Row(
          children: [
            Expanded(
              child: Text(
                anyttyText(context, en: 'Local zoom', zh: '本地缩放'),
                style: TextStyle(
                  color: DesktopInteractionColors.of(context).text,
                  fontSize: 13,
                ),
              ),
            ),
            Text(
              '${zoom.toStringAsFixed(1)}×',
              style: TextStyle(
                color: DesktopInteractionColors.of(context).accent,
                fontFamily: 'JetBrainsMonoNerd',
                fontSize: 12,
              ),
            ),
            TextButton(
              key: const ValueKey('desktop-zoom-reset'),
              onPressed: zoom > 1.01 ? onResetZoom : null,
              child: Text(
                anyttyText(context, en: 'Reset', zh: '重置'),
                style: const TextStyle(fontSize: 12.5),
              ),
            ),
          ],
        ),
        const SizedBox(height: 14),
        _SectionLabel(
          title: anyttyText(context, en: 'Gesture mapping', zh: '手势映射'),
          hint: switch (remoteOsProfile) {
            DesktopRemoteOsProfile.macOS => 'macOS',
            DesktopRemoteOsProfile.windows => 'Windows',
            DesktopRemoteOsProfile.custom => anyttyText(
              context,
              en: 'Custom',
              zh: '自定义',
            ),
          },
        ),
        _MappingTable(rows: mapping),
        const SizedBox(height: 10),
        _Note(
          child: Text(
            anyttyText(
              context,
              en:
                  'Three- and four-finger gestures use the same native screen. On Xiaomi/HyperOS, '
                  'the system may intercept three-finger down for a screenshot; use the four-finger '
                  'equivalent, or turn off Settings > Additional settings > Gesture shortcuts > '
                  'Take a screenshot > Slide 3 fingers down.',
              zh:
                  '三指和四指手势都使用同一套原生事件。小米/澎湃 OS 可能把三指下滑截屏拦在前面；'
                  '可直接改用四指等效手势，或到 设置 → 更多设置 → 快捷手势 → 截屏，关闭“三指下滑”。',
            ),
            style: const TextStyle(height: 1.45),
          ),
        ),
        const SizedBox(height: 14),
        _Note(
          child: Text(
            anyttyText(
              context,
              en:
                  'The anchor keeps the cursor frozen while another finger scrolls or clicks. '
                  'Only the puck handles a local long press; a long press on video is sent to the remote.',
              zh: '锚点保持光标不动，另一只手仍可滚动或点击。只有锚点处理本地长按；视频长按会发送到远端。',
            ),
            style: const TextStyle(height: 1.45),
          ),
        ),
      ],
    );
  }
}

final class _GamepadStickPosition extends StatelessWidget {
  const _GamepadStickPosition({required this.value, required this.onChanged});

  final Offset value;
  final ValueChanged<Offset> onChanged;

  @override
  Widget build(BuildContext context) {
    final colors = DesktopInteractionColors.of(context);
    return Column(
      children: [
        _StickSlider(
          key: const ValueKey('desktop-gamepad-stick-x'),
          label: 'X',
          value: value.dx,
          onChanged: (x) => onChanged(Offset(x, value.dy)),
        ),
        _StickSlider(
          key: const ValueKey('desktop-gamepad-stick-y'),
          label: 'Y',
          value: value.dy,
          onChanged: (y) => onChanged(Offset(value.dx, y)),
        ),
        Align(
          alignment: Alignment.centerRight,
          child: TextButton.icon(
            key: const ValueKey('desktop-gamepad-stick-reset'),
            onPressed: () => onChanged(DesktopGamepadLayout.defaults.stick),
            icon: const Icon(Icons.restart_alt_rounded, size: 16),
            label: Text(
              anyttyText(context, en: 'Reset joystick', zh: '重置摇杆'),
              style: TextStyle(color: colors.accent, fontSize: 12),
            ),
          ),
        ),
      ],
    );
  }
}

final class _StickSlider extends StatelessWidget {
  const _StickSlider({
    super.key,
    required this.label,
    required this.value,
    required this.onChanged,
  });

  final String label;
  final double value;
  final ValueChanged<double> onChanged;

  @override
  Widget build(BuildContext context) {
    final colors = DesktopInteractionColors.of(context);
    return Row(
      children: [
        SizedBox(
          width: 16,
          child: Text(
            label,
            style: TextStyle(
              color: colors.muted,
              fontFamily: 'JetBrainsMonoNerd',
              fontSize: 11,
            ),
          ),
        ),
        Expanded(
          child: SliderTheme(
            data: _sliderTheme(context),
            child: Slider(
              min: 0.08,
              max: 0.92,
              divisions: 84,
              value: value.clamp(0.08, 0.92),
              onChanged: onChanged,
            ),
          ),
        ),
        SizedBox(
          width: 38,
          child: Text(
            value.toStringAsFixed(2),
            textAlign: TextAlign.right,
            style: TextStyle(
              color: colors.accent,
              fontFamily: 'JetBrainsMonoNerd',
              fontSize: 10.5,
            ),
          ),
        ),
      ],
    );
  }
}

final class _Option {
  const _Option({
    required this.key,
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final Key key;
  final String label;
  final bool selected;
  final VoidCallback onTap;
}

final class _OptionRow extends StatelessWidget {
  const _OptionRow({required this.options, this.wrap = false});

  final List<_Option> options;
  final bool wrap;

  @override
  Widget build(BuildContext context) {
    final children = [
      for (final option in options)
        _OptionChip(
          key: option.key,
          selected: option.selected,
          label: option.label,
          onTap: option.onTap,
        ),
    ];
    if (!wrap) {
      return Row(
        children: [
          for (var index = 0; index < children.length; index++) ...[
            if (index > 0) const SizedBox(width: 8),
            Expanded(child: children[index]),
          ],
        ],
      );
    }
    return Wrap(spacing: 8, runSpacing: 8, children: children);
  }
}

final class _OptionChip extends StatelessWidget {
  const _OptionChip({
    super.key,
    required this.selected,
    required this.label,
    required this.onTap,
  });

  final bool selected;
  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final colors = DesktopInteractionColors.of(context);
    return Semantics(
      selected: selected,
      button: true,
      child: Material(
        color: selected ? colors.accentSoft : colors.panelRaised,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(7),
          side: BorderSide(
            color: selected
                ? colors.accent.withValues(alpha: 0.72)
                : colors.line,
          ),
        ),
        child: InkWell(
          borderRadius: BorderRadius.circular(7),
          onTap: onTap,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
            child: Text(
              label,
              textAlign: TextAlign.center,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: selected ? colors.accent : colors.muted,
                fontSize: 12.5,
                fontWeight: selected ? FontWeight.w700 : FontWeight.w500,
              ),
            ),
          ),
        ),
      ),
    );
  }
}

final class _SectionLabel extends StatelessWidget {
  const _SectionLabel({required this.title, this.hint});

  final String title;
  final String? hint;

  @override
  Widget build(BuildContext context) {
    final colors = DesktopInteractionColors.of(context);
    return Padding(
      padding: const EdgeInsets.only(bottom: 9),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            title,
            style: TextStyle(
              color: colors.text,
              fontSize: 13,
              fontWeight: FontWeight.w700,
              letterSpacing: 0,
            ),
          ),
          if (hint != null) ...[
            const SizedBox(height: 2),
            Text(
              hint!,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(color: colors.faint, fontSize: 11),
            ),
          ],
        ],
      ),
    );
  }
}

final class _SwitchRow extends StatelessWidget {
  const _SwitchRow({
    required this.controlKey,
    required this.title,
    required this.description,
    required this.value,
    required this.onChanged,
  });

  final Key controlKey;
  final String title;
  final String description;
  final bool value;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) {
    final colors = DesktopInteractionColors.of(context);
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 7),
      child: Row(
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: TextStyle(
                    color: colors.text,
                    fontSize: 13,
                    fontWeight: FontWeight.w500,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  description,
                  style: TextStyle(color: colors.faint, fontSize: 11.5),
                ),
              ],
            ),
          ),
          const SizedBox(width: 12),
          Switch.adaptive(
            key: controlKey,
            value: value,
            onChanged: onChanged,
            activeTrackColor: colors.accent,
            activeThumbColor: colors.accentText,
            inactiveThumbColor: colors.muted,
            inactiveTrackColor: colors.panelRaised,
          ),
        ],
      ),
    );
  }
}

final class _MappingTable extends StatelessWidget {
  const _MappingTable({required this.rows});

  final List<(String, String)> rows;

  @override
  Widget build(BuildContext context) {
    final colors = DesktopInteractionColors.of(context);
    return Container(
      decoration: BoxDecoration(
        color: colors.panelRaised,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: colors.line),
      ),
      child: Column(
        children: [
          for (var index = 0; index < rows.length; index++)
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
              decoration: BoxDecoration(
                border: index == 0
                    ? null
                    : Border(top: BorderSide(color: colors.line)),
              ),
              child: Row(
                children: [
                  Expanded(
                    flex: 4,
                    child: Text(
                      rows[index].$1,
                      style: TextStyle(color: colors.muted, fontSize: 12),
                    ),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    flex: 5,
                    child: Text(
                      rows[index].$2,
                      textAlign: TextAlign.right,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: colors.text,
                        fontFamily: 'JetBrainsMonoNerd',
                        fontSize: 11.5,
                        height: 1.35,
                      ),
                    ),
                  ),
                ],
              ),
            ),
        ],
      ),
    );
  }
}

final class _Note extends StatelessWidget {
  const _Note({required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) {
    final colors = DesktopInteractionColors.of(context);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      decoration: BoxDecoration(
        color: colors.panelRaised,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: colors.line),
      ),
      child: DefaultTextStyle(
        style: TextStyle(color: colors.muted, fontSize: 11.5, height: 1.45),
        child: child,
      ),
    );
  }
}

final class _AudioSection extends StatelessWidget {
  const _AudioSection({required this.audio});

  final DesktopAudioControls audio;

  @override
  Widget build(BuildContext context) {
    return ValueListenableBuilder<DesktopAudioState>(
      valueListenable: audio.audioState,
      builder: (context, state, _) {
        final colors = DesktopInteractionColors.of(context);
        if (!state.supported) {
          return _Note(
            child: Text(
              anyttyText(
                context,
                en: 'No audio output is available for this host/session. It may be a video-only source, or this platform has no audio sink.',
                zh: '当前主机/会话没有可用音频输出：可能是纯视频源，或本平台没有音频输出。',
              ),
            ),
          );
        }
        final metrics = [
          if (state.bitrateKbps > 0) '${state.bitrateKbps} kbps',
          if (state.jitterBufferMs > 0) '${state.jitterBufferMs} ms',
        ].join(' · ');
        final status = state.hasError
            ? state.error
            : state.muted
            ? anyttyText(context, en: 'Muted', zh: '已静音')
            : state.trackReceived && state.playing
            ? anyttyText(
                context,
                en: metrics.isEmpty ? 'Playing' : 'Playing · $metrics',
                zh: metrics.isEmpty ? '播放中' : '播放中 · $metrics',
              )
            : state.active
            ? anyttyText(context, en: 'Waiting for host audio…', zh: '等待主机音频…')
            : anyttyText(
                context,
                en: 'Audio output is not running',
                zh: '音频输出未启动',
              );
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            _SectionLabel(
              title: anyttyText(context, en: 'System audio', zh: '系统音频'),
              hint: 'Opus · 48 kHz stereo',
            ),
            _SwitchRow(
              controlKey: const ValueKey('desktop-audio-mute'),
              title: anyttyText(context, en: 'Mute', zh: '静音'),
              description: anyttyText(
                context,
                en: 'Keeps receiving so unmuting is instant',
                zh: '静音时仍继续接收，取消静音立即恢复',
              ),
              value: state.muted,
              onChanged: (value) => unawaited(audio.setAudioMuted(value)),
            ),
            Padding(
              padding: const EdgeInsets.only(top: 4),
              child: Row(
                children: [
                  Icon(LucideIcons.volume2, size: 17, color: colors.muted),
                  const SizedBox(width: 2),
                  Expanded(
                    child: SliderTheme(
                      data: _sliderTheme(context),
                      child: Slider(
                        key: const ValueKey('desktop-audio-volume'),
                        value: state.volume.clamp(0.0, 1.0).toDouble(),
                        onChanged: (value) =>
                            unawaited(audio.setAudioVolume(value)),
                      ),
                    ),
                  ),
                  SizedBox(
                    width: 42,
                    child: Text(
                      '${(state.volume * 100).round()}%',
                      textAlign: TextAlign.right,
                      style: TextStyle(
                        color: colors.muted,
                        fontFamily: 'JetBrainsMonoNerd',
                        fontSize: 11.5,
                      ),
                    ),
                  ),
                ],
              ),
            ),
            Text(
              status,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: state.hasError ? colors.warning : colors.faint,
                fontSize: 11,
                height: 1.35,
              ),
            ),
          ],
        );
      },
    );
  }
}

final class _DisplayTab extends StatelessWidget {
  const _DisplayTab({
    required this.landscape,
    required this.fit,
    required this.debugOverlay,
    required this.localCursorEnabled,
    required this.onLandscapeChanged,
    required this.onFitChanged,
    required this.onDebugOverlayChanged,
    required this.onLocalCursorChanged,
    required this.canControl,
    required this.onOpenGamepad,
  });

  final bool landscape;
  final BoxFit fit;
  final bool debugOverlay;
  final bool localCursorEnabled;
  final ValueChanged<bool> onLandscapeChanged;
  final ValueChanged<BoxFit> onFitChanged;
  final ValueChanged<bool> onDebugOverlayChanged;
  final ValueChanged<bool> onLocalCursorChanged;
  final bool canControl;
  final VoidCallback onOpenGamepad;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _SectionLabel(
          title: anyttyText(context, en: 'Display', zh: '显示'),
          hint: anyttyText(context, en: 'Local viewport only', zh: '仅影响本地画面'),
        ),
        SegmentedButton<bool>(
          segments: [
            ButtonSegment(
              value: true,
              icon: const Icon(Icons.screen_rotation_rounded),
              label: Text(anyttyText(context, en: 'Landscape', zh: '横屏')),
            ),
            ButtonSegment(
              value: false,
              icon: const Icon(Icons.phone_android_rounded),
              label: Text(anyttyText(context, en: 'Portrait', zh: '竖屏')),
            ),
          ],
          selected: {landscape},
          onSelectionChanged: (values) => onLandscapeChanged(values.first),
        ),
        const SizedBox(height: 10),
        SegmentedButton<BoxFit>(
          segments: [
            ButtonSegment(
              value: BoxFit.contain,
              icon: const Icon(Icons.fit_screen_rounded),
              label: Text(anyttyText(context, en: 'Fit', zh: '适应')),
            ),
            ButtonSegment(
              value: BoxFit.cover,
              icon: const Icon(Icons.crop_rounded),
              label: Text(anyttyText(context, en: 'Crop', zh: '裁切')),
            ),
          ],
          selected: {fit},
          onSelectionChanged: (values) => onFitChanged(values.first),
        ),
        const SizedBox(height: 10),
        _SwitchRow(
          controlKey: const ValueKey('desktop-display-local-cursor-toggle'),
          title: anyttyText(context, en: 'Local cursor', zh: '本地光标'),
          description: anyttyText(
            context,
            en: 'Draw pointer locally and hide the captured host cursor.',
            zh: '本地绘制指针，并让主机隐藏采集到的光标。',
          ),
          value: localCursorEnabled,
          onChanged: onLocalCursorChanged,
        ),
        _SwitchRow(
          controlKey: const ValueKey('desktop-display-debug-toggle'),
          title: anyttyText(context, en: 'Debug overlay', zh: '调试浮窗'),
          description: anyttyText(
            context,
            en: 'Show capture, encode, transport and decode timing.',
            zh: '显示采集、编码、传输和解码时间。',
          ),
          value: debugOverlay,
          onChanged: onDebugOverlayChanged,
        ),
        if (canControl) ...[
          const SizedBox(height: 14),
          OutlinedButton.icon(
            key: const ValueKey('desktop-open-gamepad-settings'),
            onPressed: onOpenGamepad,
            icon: const Icon(Icons.sports_esports_outlined, size: 18),
            label: Text(
              anyttyText(context, en: 'Gamepad & shortcuts', zh: '手柄与快捷键'),
            ),
          ),
        ],
      ],
    );
  }
}

final class _Footer extends StatelessWidget {
  const _Footer({
    required this.tab,
    required this.onApplyStreamSettings,
    required this.onClose,
  });

  final DesktopContextTab tab;
  final VoidCallback? onApplyStreamSettings;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    final colors = DesktopInteractionColors.of(context);
    return Container(
      padding: const EdgeInsets.fromLTRB(18, 10, 18, 12),
      decoration: BoxDecoration(
        border: Border(top: BorderSide(color: colors.line)),
      ),
      child: Row(
        children: [
          Expanded(
            flex: 2,
            child: FilledButton(
              key: const ValueKey('desktop-context-apply'),
              onPressed: tab == DesktopContextTab.stream
                  ? onApplyStreamSettings
                  : onClose,
              style: FilledButton.styleFrom(
                backgroundColor: colors.accent,
                foregroundColor: colors.accentText,
                minimumSize: const Size(0, 40),
                padding: const EdgeInsets.symmetric(horizontal: 12),
              ).copyWith(tapTargetSize: MaterialTapTargetSize.shrinkWrap),
              child: Text(
                tab == DesktopContextTab.stream
                    ? anyttyText(context, en: 'Apply & reconnect', zh: '应用并重连')
                    : anyttyText(context, en: 'Done', zh: '完成'),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  fontSize: 12.5,
                  fontWeight: FontWeight.w700,
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

SliderThemeData _sliderTheme(BuildContext context) {
  final colors = DesktopInteractionColors.of(context);
  return SliderThemeData(
    activeTrackColor: colors.accent,
    inactiveTrackColor: colors.panelRaised,
    thumbColor: colors.accent,
    overlayColor: colors.accentSoft,
    trackHeight: 4,
    thumbShape: const RoundSliderThumbShape(enabledThumbRadius: 8),
  );
}
