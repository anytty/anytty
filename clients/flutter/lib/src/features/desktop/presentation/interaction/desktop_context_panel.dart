import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/material.dart';

import '../../../../app/anytty_localizations.dart';
import '../../data/desktop_signaling.dart';
import '../../domain/desktop_audio.dart';
import '../../domain/desktop_display.dart';
import '../../domain/desktop_session.dart';
import '../desktop_display_picker.dart';
import 'desktop_interaction_layout.dart';
import 'desktop_interaction_style.dart';
import 'desktop_interaction_types.dart';

/// Tabs available in the contextual stream/input panel.
enum DesktopContextTab { stream, input }

/// Side sheet in landscape and bottom sheet in portrait.
///
/// The panel only exists while a petal selected [DesktopContextTab.stream] or
/// [DesktopContextTab.input]; it is not a persistent right rail.
final class DesktopContextPanel extends StatelessWidget {
  const DesktopContextPanel({
    super.key,
    required this.layout,
    required this.tab,
    required this.streamSettings,
    required this.touchMode,
    required this.remoteOsProfile,
    required this.anchorBehavior,
    required this.naturalScroll,
    required this.controlMode,
    required this.fullscreen,
    required this.zoom,
    required this.stats,
    required this.codec,
    required this.audio,
    required this.displays,
    required this.selectedDisplayId,
    required this.onDisplaySelected,
    required this.onTabChanged,
    required this.onClose,
    required this.onStreamSettingsChanged,
    required this.onTouchModeChanged,
    required this.onRemoteOsProfileChanged,
    required this.onAnchorBehaviorChanged,
    required this.onNaturalScrollChanged,
    required this.onControlModeChanged,
    required this.onFullscreenChanged,
    required this.onResetZoom,
    required this.onApplyStreamSettings,
    required this.onOpenAdvancedSettings,
  });

  final DesktopInteractionLayout layout;
  final DesktopContextTab tab;
  final DesktopStreamSettings streamSettings;
  final DesktopTouchMode touchMode;
  final DesktopRemoteOsProfile remoteOsProfile;
  final DesktopAnchorBehavior anchorBehavior;
  final bool naturalScroll;
  final DesktopControlMode controlMode;
  final bool fullscreen;
  final double zoom;
  final DesktopSessionStats stats;
  final String? codec;
  final DesktopAudioControls? audio;
  final List<DesktopDisplay> displays;
  final int selectedDisplayId;
  final ValueChanged<int> onDisplaySelected;
  final ValueChanged<DesktopContextTab> onTabChanged;
  final VoidCallback onClose;
  final ValueChanged<DesktopStreamSettings> onStreamSettingsChanged;
  final ValueChanged<DesktopTouchMode> onTouchModeChanged;
  final ValueChanged<DesktopRemoteOsProfile> onRemoteOsProfileChanged;
  final ValueChanged<DesktopAnchorBehavior> onAnchorBehaviorChanged;
  final ValueChanged<bool> onNaturalScrollChanged;
  final ValueChanged<DesktopControlMode> onControlModeChanged;
  final ValueChanged<bool> onFullscreenChanged;
  final VoidCallback onResetZoom;
  final VoidCallback? onApplyStreamSettings;
  final VoidCallback onOpenAdvancedSettings;

  bool get _portrait => layout.isPortrait;

  @override
  Widget build(BuildContext context) {
    final safe = layout.safeRect;
    final width = _portrait ? safe.width : math.min(380.0, safe.width * 0.46);
    final height = _portrait
        ? math.min(safe.height * 0.78, 640.0)
        : safe.height;
    final left = _portrait ? safe.left : safe.right - width;
    final top = _portrait ? safe.bottom - height : safe.top;
    final radius = _portrait
        ? const BorderRadius.vertical(top: Radius.circular(22))
        : const BorderRadius.horizontal(left: Radius.circular(18));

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
              color: Colors.black.withValues(alpha: 0.5 * value),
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
                color: DesktopInteractionColors.panel,
                borderRadius: radius,
                border: Border.all(color: DesktopInteractionColors.line),
                boxShadow: [
                  BoxShadow(
                    color: Colors.black.withValues(alpha: 0.55),
                    blurRadius: 40,
                    spreadRadius: 2,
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
                          color: Colors.white.withValues(alpha: 0.18),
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
                    child: SingleChildScrollView(
                      padding: const EdgeInsets.fromLTRB(16, 14, 16, 18),
                      child: tab == DesktopContextTab.stream
                          ? _StreamTab(
                              settings: streamSettings,
                              fullscreen: fullscreen,
                              stats: stats,
                              codec: codec,
                              audio: audio,
                              displays: displays,
                              selectedDisplayId: selectedDisplayId,
                              onDisplaySelected: onDisplaySelected,
                              onChanged: onStreamSettingsChanged,
                              onFullscreenChanged: onFullscreenChanged,
                            )
                          : _InputTab(
                              touchMode: touchMode,
                              remoteOsProfile: remoteOsProfile,
                              anchorBehavior: anchorBehavior,
                              naturalScroll: naturalScroll,
                              controlMode: controlMode,
                              zoom: zoom,
                              onTouchModeChanged: onTouchModeChanged,
                              onRemoteOsProfileChanged:
                                  onRemoteOsProfileChanged,
                              onAnchorBehaviorChanged: onAnchorBehaviorChanged,
                              onNaturalScrollChanged: onNaturalScrollChanged,
                              onControlModeChanged: onControlModeChanged,
                              onResetZoom: onResetZoom,
                            ),
                    ),
                  ),
                  _Footer(
                    tab: tab,
                    onOpenAdvancedSettings: onOpenAdvancedSettings,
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
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 12, 12, 10),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  anyttyText(context, en: 'Stream & input', zh: '串流与输入'),
                  style: const TextStyle(
                    color: DesktopInteractionColors.text,
                    fontSize: 14,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ),
              IconButton(
                key: const ValueKey('desktop-context-close'),
                tooltip: anyttyText(context, en: 'Close', zh: '关闭'),
                onPressed: onClose,
                icon: const Icon(
                  Icons.close_rounded,
                  size: 18,
                  color: DesktopInteractionColors.muted,
                ),
                style: IconButton.styleFrom(
                  backgroundColor: Colors.white.withValues(alpha: 0.06),
                  minimumSize: const Size(32, 32),
                  padding: EdgeInsets.zero,
                ),
              ),
            ],
          ),
          const SizedBox(height: 10),
          Row(
            children: [
              _TabButton(
                key: const ValueKey('desktop-context-tab-stream'),
                selected: tab == DesktopContextTab.stream,
                label: anyttyText(context, en: 'Stream', zh: '串流'),
                onTap: () => onTabChanged(DesktopContextTab.stream),
              ),
              const SizedBox(width: 4),
              _TabButton(
                key: const ValueKey('desktop-context-tab-input'),
                selected: tab == DesktopContextTab.input,
                label: anyttyText(context, en: 'Input', zh: '输入'),
                onTap: () => onTabChanged(DesktopContextTab.input),
              ),
            ],
          ),
          const SizedBox(height: 10),
          Divider(height: 1, color: DesktopInteractionColors.line),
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
    required this.onTap,
  });

  final bool selected;
  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: selected
          ? DesktopInteractionColors.accent
          : Colors.white.withValues(alpha: 0.035),
      borderRadius: BorderRadius.circular(8),
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 7),
          child: Text(
            label,
            style: TextStyle(
              color: selected
                  ? DesktopInteractionColors.accentText
                  : DesktopInteractionColors.muted,
              fontSize: 10.5,
              fontWeight: selected ? FontWeight.w600 : FontWeight.w500,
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
          const SizedBox(height: 14),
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
                data: SliderThemeData(
                  activeTrackColor: DesktopInteractionColors.accent,
                  inactiveTrackColor: Colors.white.withValues(alpha: 0.08),
                  thumbColor: DesktopInteractionColors.accent,
                  overlayColor: DesktopInteractionColors.accentSoft,
                  trackHeight: 3,
                ),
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
            SizedBox(
              width: 70,
              child: Text(
                '${settings.bitrateKbps ~/ 1000} Mbps',
                textAlign: TextAlign.right,
                style: const TextStyle(
                  color: DesktopInteractionColors.accent,
                  fontFamily: 'JetBrainsMonoNerd',
                  fontSize: 11,
                ),
              ),
            ),
          ],
        ),
        const SizedBox(height: 12),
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
        const SizedBox(height: 14),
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
        const SizedBox(height: 14),
        _SectionLabel(
          title: anyttyText(context, en: 'Frame rate', zh: '帧率'),
          hint: anyttyText(context, en: '30 fps production', zh: '30 fps 默认'),
        ),
        _OptionRow(
          options: [
            for (final fps in const [30, 60])
              _Option(
                key: ValueKey('desktop-stream-fps-$fps'),
                label: '$fps fps',
                selected: settings.fps == fps,
                onTap: () => onChanged(settings.copyWith(fps: fps)),
              ),
          ],
        ),
        if (audio != null) ...[
          const SizedBox(height: 14),
          _AudioSection(audio: audio!),
        ],
        const SizedBox(height: 8),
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
        const SizedBox(height: 10),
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
    required this.naturalScroll,
    required this.controlMode,
    required this.zoom,
    required this.onTouchModeChanged,
    required this.onRemoteOsProfileChanged,
    required this.onAnchorBehaviorChanged,
    required this.onNaturalScrollChanged,
    required this.onControlModeChanged,
    required this.onResetZoom,
  });

  final DesktopTouchMode touchMode;
  final DesktopRemoteOsProfile remoteOsProfile;
  final DesktopAnchorBehavior anchorBehavior;
  final bool naturalScroll;
  final DesktopControlMode controlMode;
  final double zoom;
  final ValueChanged<DesktopTouchMode> onTouchModeChanged;
  final ValueChanged<DesktopRemoteOsProfile> onRemoteOsProfileChanged;
  final ValueChanged<DesktopAnchorBehavior> onAnchorBehaviorChanged;
  final ValueChanged<bool> onNaturalScrollChanged;
  final ValueChanged<DesktopControlMode> onControlModeChanged;
  final VoidCallback onResetZoom;

  @override
  Widget build(BuildContext context) {
    final mapping = switch (remoteOsProfile) {
      DesktopRemoteOsProfile.macOS => const [
        ('Two-finger drag', 'Pixel scroll + inertia'),
        ('Two-finger tap', 'Right click'),
        ('Pinch', 'Local zoom'),
        ('Long press', 'Right click'),
      ],
      DesktopRemoteOsProfile.windows => const [
        ('Two-finger drag', 'Wheel (system direction)'),
        ('Two-finger tap', 'Right click'),
        ('Pinch', 'Local zoom'),
        ('Long press', 'Right click'),
      ],
      DesktopRemoteOsProfile.custom => const [
        ('Two-finger drag', 'Wheel'),
        ('Two-finger tap', 'Right click'),
        ('Pinch', 'Local zoom'),
        ('Long press', 'Right click'),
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
              label: anyttyText(context, en: 'Trackpad', zh: '触摸板'),
              selected: touchMode == DesktopTouchMode.trackpad,
              onTap: () => onTouchModeChanged(DesktopTouchMode.trackpad),
            ),
            _Option(
              key: const ValueKey('desktop-input-mode-direct'),
              label: anyttyText(context, en: 'Direct', zh: '直接触摸'),
              selected: touchMode == DesktopTouchMode.direct,
              onTap: () => onTouchModeChanged(DesktopTouchMode.direct),
            ),
          ],
        ),
        const SizedBox(height: 14),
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
        const SizedBox(height: 14),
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
        const SizedBox(height: 8),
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
        const SizedBox(height: 6),
        Row(
          children: [
            Expanded(
              child: Text(
                anyttyText(context, en: 'Local zoom', zh: '本地缩放'),
                style: const TextStyle(
                  color: DesktopInteractionColors.text,
                  fontSize: 11,
                ),
              ),
            ),
            Text(
              '${zoom.toStringAsFixed(1)}×',
              style: const TextStyle(
                color: DesktopInteractionColors.accent,
                fontFamily: 'JetBrainsMonoNerd',
                fontSize: 11,
              ),
            ),
            TextButton(
              key: const ValueKey('desktop-zoom-reset'),
              onPressed: zoom > 1.01 ? onResetZoom : null,
              child: Text(
                anyttyText(context, en: 'Reset', zh: '重置'),
                style: const TextStyle(fontSize: 10.5),
              ),
            ),
          ],
        ),
        const SizedBox(height: 10),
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
                  'The anchor keeps the cursor frozen while another finger scrolls or clicks. '
                  'Only the puck handles a local long press; a long press on video is sent to the remote.',
              zh: '锚点保持光标不动，另一只手仍可滚动或点击。只有锚点处理本地长按；视频长按会发送到远端。',
            ),
            style: const TextStyle(
              color: DesktopInteractionColors.faint,
              fontSize: 9,
              height: 1.5,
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
            if (index > 0) const SizedBox(width: 4),
            Expanded(child: children[index]),
          ],
        ],
      );
    }
    return Wrap(spacing: 5, runSpacing: 5, children: children);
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
    return Material(
      color: selected
          ? DesktopInteractionColors.accent
          : Colors.white.withValues(alpha: 0.04),
      borderRadius: BorderRadius.circular(8),
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 7),
          child: Text(
            label,
            textAlign: TextAlign.center,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: selected
                  ? DesktopInteractionColors.accentText
                  : DesktopInteractionColors.muted,
              fontSize: 10,
              fontWeight: selected ? FontWeight.w600 : FontWeight.w500,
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
    return Padding(
      padding: const EdgeInsets.only(bottom: 7),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.baseline,
        textBaseline: TextBaseline.alphabetic,
        children: [
          Text(
            title,
            style: const TextStyle(
              color: DesktopInteractionColors.text,
              fontSize: 10.5,
              fontWeight: FontWeight.w600,
            ),
          ),
          if (hint != null) ...[
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                hint!,
                textAlign: TextAlign.right,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  color: DesktopInteractionColors.faint,
                  fontSize: 8.5,
                ),
              ),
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
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 5),
      child: Row(
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: const TextStyle(
                    color: DesktopInteractionColors.text,
                    fontSize: 10.5,
                  ),
                ),
                const SizedBox(height: 1),
                Text(
                  description,
                  style: const TextStyle(
                    color: DesktopInteractionColors.faint,
                    fontSize: 8.5,
                  ),
                ),
              ],
            ),
          ),
          Switch(
            key: controlKey,
            value: value,
            onChanged: onChanged,
            activeTrackColor: DesktopInteractionColors.accent.withValues(
              alpha: 0.55,
            ),
            activeThumbColor: DesktopInteractionColors.accent,
            inactiveThumbColor: DesktopInteractionColors.muted,
            inactiveTrackColor: Colors.white.withValues(alpha: 0.08),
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
    return Container(
      decoration: BoxDecoration(
        color: Colors.white.withValues(alpha: 0.025),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: DesktopInteractionColors.line),
      ),
      child: Column(
        children: [
          for (var index = 0; index < rows.length; index++)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 5),
              child: Row(
                children: [
                  Expanded(
                    child: Text(
                      rows[index].$1,
                      style: const TextStyle(
                        color: DesktopInteractionColors.muted,
                        fontSize: 9,
                      ),
                    ),
                  ),
                  Text(
                    rows[index].$2,
                    style: const TextStyle(
                      color: DesktopInteractionColors.text,
                      fontFamily: 'JetBrainsMonoNerd',
                      fontSize: 8.5,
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
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 8),
      decoration: BoxDecoration(
        color: Colors.white.withValues(alpha: 0.025),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: DesktopInteractionColors.line),
      ),
      child: DefaultTextStyle(
        style: const TextStyle(
          color: DesktopInteractionColors.muted,
          fontSize: 9,
          height: 1.5,
        ),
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
              padding: const EdgeInsets.only(top: 2),
              child: Row(
                children: [
                  const Icon(
                    Icons.volume_down_rounded,
                    size: 16,
                    color: DesktopInteractionColors.muted,
                  ),
                  Expanded(
                    child: SliderTheme(
                      data: SliderThemeData(
                        activeTrackColor: DesktopInteractionColors.accent,
                        inactiveTrackColor: Colors.white.withValues(
                          alpha: 0.08,
                        ),
                        thumbColor: DesktopInteractionColors.accent,
                        overlayColor: DesktopInteractionColors.accentSoft,
                        trackHeight: 3,
                      ),
                      child: Slider(
                        key: const ValueKey('desktop-audio-volume'),
                        value: state.volume.clamp(0.0, 1.0).toDouble(),
                        onChanged: (value) =>
                            unawaited(audio.setAudioVolume(value)),
                      ),
                    ),
                  ),
                  SizedBox(
                    width: 38,
                    child: Text(
                      '${(state.volume * 100).round()}%',
                      textAlign: TextAlign.right,
                      style: const TextStyle(
                        color: DesktopInteractionColors.muted,
                        fontFamily: 'JetBrainsMonoNerd',
                        fontSize: 9,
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
                color: state.hasError
                    ? Colors.orangeAccent
                    : DesktopInteractionColors.faint,
                fontSize: 8.5,
                height: 1.35,
              ),
            ),
          ],
        );
      },
    );
  }
}

final class _Footer extends StatelessWidget {
  const _Footer({
    required this.tab,
    required this.onOpenAdvancedSettings,
    required this.onApplyStreamSettings,
    required this.onClose,
  });

  final DesktopContextTab tab;
  final VoidCallback onOpenAdvancedSettings;
  final VoidCallback? onApplyStreamSettings;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 10, 16, 14),
      child: Row(
        children: [
          Expanded(
            child: OutlinedButton(
              key: const ValueKey('desktop-open-advanced-settings'),
              onPressed: onOpenAdvancedSettings,
              style: OutlinedButton.styleFrom(
                foregroundColor: DesktopInteractionColors.muted,
                side: const BorderSide(
                  color: DesktopInteractionColors.lineStrong,
                ),
                padding: const EdgeInsets.symmetric(vertical: 10),
              ),
              child: Text(
                anyttyText(context, en: 'Advanced', zh: '更多设置'),
                style: const TextStyle(fontSize: 10.5),
              ),
            ),
          ),
          const SizedBox(width: 8),
          Expanded(
            flex: 2,
            child: FilledButton(
              key: const ValueKey('desktop-context-apply'),
              onPressed: tab == DesktopContextTab.stream
                  ? onApplyStreamSettings
                  : onClose,
              style: FilledButton.styleFrom(
                backgroundColor: DesktopInteractionColors.accent,
                foregroundColor: DesktopInteractionColors.accentText,
                padding: const EdgeInsets.symmetric(vertical: 10),
              ),
              child: Text(
                tab == DesktopContextTab.stream
                    ? anyttyText(context, en: 'Apply & reconnect', zh: '应用并重连')
                    : anyttyText(context, en: 'Done', zh: '完成'),
                style: const TextStyle(
                  fontSize: 10.5,
                  fontWeight: FontWeight.w600,
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}
