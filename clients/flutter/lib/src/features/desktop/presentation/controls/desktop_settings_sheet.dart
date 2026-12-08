import 'dart:async';

import 'package:flutter/material.dart';

import '../../../../app/anytty_localizations.dart';
import '../../../../app/anytty_theme.dart';
import '../../data/desktop_signaling.dart';
import '../../domain/desktop_audio.dart';
import '../../domain/desktop_display.dart';
import '../../domain/desktop_session.dart';
import '../desktop_display_picker.dart';
import '../interaction/desktop_interaction_types.dart';

enum DesktopSettingsTab { stream, input, display }

/// Single desktop settings surface.
///
/// It is mounted above the video stack and therefore derives its geometry from
/// the physical phone surface, including landscape letterbox side rails.
final class DesktopSettingsSheet extends StatelessWidget {
  const DesktopSettingsSheet({
    super.key,
    required this.tab,
    required this.streamSettings,
    required this.stats,
    required this.codec,
    required this.audio,
    required this.displays,
    required this.selectedDisplayId,
    required this.supportedFrameRates,
    this.pyrowaveSupported = false,
    required this.showPerformanceHud,
    required this.touchMode,
    required this.remoteOsProfile,
    required this.naturalScroll,
    required this.threeFingerDrag,
    required this.controlMode,
    required this.landscape,
    required this.fit,
    required this.fullscreen,
    required this.debugOverlay,
    required this.localCursorEnabled,
    required this.zoom,
    required this.onTabChanged,
    required this.onClose,
    required this.onStreamSettingsChanged,
    required this.onDisplaySelected,
    required this.onShowPerformanceHudChanged,
    required this.onTouchModeChanged,
    required this.onRemoteOsProfileChanged,
    required this.onNaturalScrollChanged,
    required this.onThreeFingerDragChanged,
    required this.onControlModeChanged,
    required this.onLandscapeChanged,
    required this.onFitChanged,
    required this.onFullscreenChanged,
    required this.onDebugOverlayChanged,
    required this.onLocalCursorChanged,
    required this.onResetZoom,
    required this.onApplyStreamSettings,
  });

  final DesktopSettingsTab tab;
  final DesktopStreamSettings streamSettings;
  final DesktopSessionStats stats;
  final String? codec;
  final DesktopAudioControls? audio;
  final List<DesktopDisplay> displays;
  final int selectedDisplayId;
  final List<int> supportedFrameRates;
  final bool pyrowaveSupported;
  final bool showPerformanceHud;
  final DesktopTouchMode touchMode;
  final DesktopRemoteOsProfile remoteOsProfile;
  final bool naturalScroll;
  final bool threeFingerDrag;
  final DesktopControlMode controlMode;
  final bool landscape;
  final BoxFit fit;
  final bool fullscreen;
  final bool debugOverlay;
  final bool localCursorEnabled;
  final double zoom;
  final ValueChanged<DesktopSettingsTab> onTabChanged;
  final VoidCallback onClose;
  final ValueChanged<DesktopStreamSettings> onStreamSettingsChanged;
  final ValueChanged<int> onDisplaySelected;
  final ValueChanged<bool> onShowPerformanceHudChanged;
  final ValueChanged<DesktopTouchMode> onTouchModeChanged;
  final ValueChanged<DesktopRemoteOsProfile> onRemoteOsProfileChanged;
  final ValueChanged<bool> onNaturalScrollChanged;
  final ValueChanged<bool> onThreeFingerDragChanged;
  final ValueChanged<DesktopControlMode> onControlModeChanged;
  final ValueChanged<bool> onLandscapeChanged;
  final ValueChanged<BoxFit> onFitChanged;
  final ValueChanged<bool> onFullscreenChanged;
  final ValueChanged<bool> onDebugOverlayChanged;
  final ValueChanged<bool> onLocalCursorChanged;
  final VoidCallback onResetZoom;
  final VoidCallback? onApplyStreamSettings;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final media = MediaQuery.of(context);
    final landscape = media.size.width > media.size.height;
    final width = landscape
        ? (media.size.width * 0.56).clamp(340.0, 660.0)
        : media.size.width;
    final rightPadding = (media.size.width * 0.16).clamp(24.0, 144.0);
    return Stack(
      fit: StackFit.expand,
      children: [
        GestureDetector(
          behavior: HitTestBehavior.opaque,
          onTap: onClose,
          child: ColoredBox(color: Colors.black.withValues(alpha: 0.38)),
        ),
        Positioned(
          right: 0,
          top: media.viewPadding.top,
          bottom: media.viewPadding.bottom,
          width: width,
          child: Material(
            key: const ValueKey('desktop-settings-panel'),
            color: palette.surface,
            elevation: 20,
            child: SafeArea(
              left: false,
              top: false,
              bottom: false,
              right: true,
              child: Column(
                children: [
                  _Header(
                    tab: tab,
                    onTabChanged: onTabChanged,
                    onClose: onClose,
                    palette: palette,
                  ),
                  Expanded(
                    child: SingleChildScrollView(
                      padding: EdgeInsets.fromLTRB(18, 14, rightPadding, 22),
                      child: switch (tab) {
                        DesktopSettingsTab.stream => _StreamSettings(
                          settings: streamSettings,
                          stats: stats,
                          codec: codec,
                          audio: audio,
                          displays: displays,
                          selectedDisplayId: selectedDisplayId,
                          supportedFrameRates: supportedFrameRates,
                          pyrowaveSupported: pyrowaveSupported,
                          showPerformanceHud: showPerformanceHud,
                          onChanged: onStreamSettingsChanged,
                          onDisplaySelected: onDisplaySelected,
                          onShowPerformanceHudChanged:
                              onShowPerformanceHudChanged,
                        ),
                        DesktopSettingsTab.input => _InputSettings(
                          touchMode: touchMode,
                          remoteOsProfile: remoteOsProfile,
                          naturalScroll: naturalScroll,
                          threeFingerDrag: threeFingerDrag,
                          controlMode: controlMode,
                          zoom: zoom,
                          onTouchModeChanged: onTouchModeChanged,
                          onRemoteOsProfileChanged: onRemoteOsProfileChanged,
                          onNaturalScrollChanged: onNaturalScrollChanged,
                          onThreeFingerDragChanged: onThreeFingerDragChanged,
                          onControlModeChanged: onControlModeChanged,
                          onResetZoom: onResetZoom,
                        ),
                        DesktopSettingsTab.display => _DisplaySettings(
                          landscape: landscape,
                          fit: fit,
                          fullscreen: fullscreen,
                          debugOverlay: debugOverlay,
                          localCursorEnabled: localCursorEnabled,
                          onLandscapeChanged: onLandscapeChanged,
                          onFitChanged: onFitChanged,
                          onFullscreenChanged: onFullscreenChanged,
                          onDebugOverlayChanged: onDebugOverlayChanged,
                          onLocalCursorChanged: onLocalCursorChanged,
                        ),
                      },
                    ),
                  ),
                  if (tab == DesktopSettingsTab.stream)
                    _ApplyBar(onApply: onApplyStreamSettings, palette: palette),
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
    required this.palette,
  });

  final DesktopSettingsTab tab;
  final ValueChanged<DesktopSettingsTab> onTabChanged;
  final VoidCallback onClose;
  final AnyttyPalette palette;

  @override
  Widget build(BuildContext context) {
    const labels = {
      DesktopSettingsTab.stream: ('Stream', '串流'),
      DesktopSettingsTab.input: ('Input', '输入'),
      DesktopSettingsTab.display: ('Display', '显示'),
    };
    return Container(
      padding: EdgeInsets.fromLTRB(
        18,
        12,
        (MediaQuery.sizeOf(context).width * 0.16).clamp(24.0, 144.0),
        10,
      ),
      decoration: BoxDecoration(
        border: Border(bottom: BorderSide(color: palette.border)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              IconButton(
                key: const ValueKey('desktop-settings-close'),
                onPressed: onClose,
                icon: const Icon(Icons.close_rounded),
                color: palette.muted,
              ),
              const SizedBox(width: 2),
              Expanded(
                child: Text(
                  anyttyText(context, en: 'Desktop settings', zh: '桌面设置'),
                  style: TextStyle(
                    color: palette.text,
                    fontSize: 17,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Container(
            height: 42,
            padding: const EdgeInsets.all(3),
            decoration: BoxDecoration(
              color: palette.surfaceRaised,
              borderRadius: BorderRadius.circular(7),
            ),
            child: Row(
              children: [
                for (final entry in labels.entries)
                  Expanded(
                    child: _Tab(
                      key: ValueKey('desktop-settings-tab-${entry.key.name}'),
                      selected: entry.key == tab,
                      label: anyttyText(
                        context,
                        en: entry.value.$1,
                        zh: entry.value.$2,
                      ),
                      palette: palette,
                      onTap: () => onTabChanged(entry.key),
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

final class _Tab extends StatelessWidget {
  const _Tab({
    super.key,
    required this.selected,
    required this.label,
    required this.palette,
    required this.onTap,
  });

  final bool selected;
  final String label;
  final AnyttyPalette palette;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Semantics(
    selected: selected,
    button: true,
    child: Material(
      color: selected ? palette.accent : Colors.transparent,
      borderRadius: BorderRadius.circular(5),
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(5),
        child: Center(
          child: Text(
            label,
            style: TextStyle(
              color: selected ? palette.accentText : palette.muted,
              fontSize: 12.5,
              fontWeight: selected ? FontWeight.w700 : FontWeight.w500,
            ),
          ),
        ),
      ),
    ),
  );
}

final class _StreamSettings extends StatelessWidget {
  const _StreamSettings({
    required this.settings,
    required this.stats,
    required this.codec,
    required this.audio,
    required this.displays,
    required this.selectedDisplayId,
    required this.supportedFrameRates,
    this.pyrowaveSupported = false,
    required this.showPerformanceHud,
    required this.onChanged,
    required this.onDisplaySelected,
    required this.onShowPerformanceHudChanged,
  });

  final DesktopStreamSettings settings;
  final DesktopSessionStats stats;
  final String? codec;
  final DesktopAudioControls? audio;
  final List<DesktopDisplay> displays;
  final int selectedDisplayId;
  final List<int> supportedFrameRates;
  final bool pyrowaveSupported;
  final bool showPerformanceHud;
  final ValueChanged<DesktopStreamSettings> onChanged;
  final ValueChanged<int> onDisplaySelected;
  final ValueChanged<bool> onShowPerformanceHudChanged;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final mbps = (settings.bitrateKbps / 1000).clamp(2.0, 100.0);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (displays.isNotEmpty) ...[
          DesktopDisplayPicker(
            displays: displays,
            selectedDisplayId: selectedDisplayId,
            onSelected: onDisplaySelected,
          ),
          const SizedBox(height: 18),
        ],
        _Section(
          title: anyttyText(context, en: 'Bitrate', zh: '码率'),
          subtitle: anyttyText(
            context,
            en: 'Default 8 Mbps · up to 100 Mbps · GCC adapts',
            zh: '默认 8 Mbps · 最高 100 Mbps · GCC 动态调整',
          ),
          child: Row(
            children: [
              Expanded(
                child: Slider(
                  key: const ValueKey('desktop-settings-bitrate'),
                  min: 2,
                  max: 100,
                  divisions: 98,
                  value: mbps,
                  onChanged: (value) => onChanged(
                    settings.copyWith(bitrateKbps: (value * 1000).round()),
                  ),
                ),
              ),
              SizedBox(
                width: 82,
                child: Text(
                  '${settings.bitrateKbps ~/ 1000} Mbps',
                  textAlign: TextAlign.right,
                  style: TextStyle(
                    color: palette.accent,
                    fontFamily: 'JetBrainsMonoNerd',
                    fontSize: 12,
                  ),
                ),
              ),
            ],
          ),
        ),
        _Section(
          title: anyttyText(context, en: 'Codec', zh: '编码格式'),
          subtitle: settings.codecPreference ==
                  DesktopVideoCodecPreference.pyrowave
              ? anyttyText(
                  context,
                  en: 'Best on high-bandwidth / LAN links; requires GPU acceleration on both sides (macOS Metal / Windows Vulkan + client Vulkan), falls back to H.265/H.264 if unsupported',
                  zh: '适合局域网/高带宽环境；需双端硬件加速（macOS Metal / Windows Vulkan + 本机 Vulkan），不支持时自动回退 H.265/H.264',
                )
              : pyrowaveSupported
              ? anyttyText(
                  context,
                  en: 'Auto prefers H.265 then H.264; select PyroWave manually on high-bandwidth links with Metal/Vulkan GPU support on both sides',
                  zh: '自动优先 H.265，其次 H.264；PyroWave 需手动选择，建议带宽充足且双端支持 Metal/Vulkan 硬件加速时使用',
                )
              : anyttyText(
                  context,
                  en: 'Auto prefers H.265 then H.264 (PyroWave requires Vulkan hardware acceleration)',
                  zh: '自动优先 H.265，其次 H.264（当前设备不支持 Vulkan 硬件加速，PyroWave 不可用）',
                ),
          child: SegmentedButton<DesktopVideoCodecPreference>(
            segments: [
              const ButtonSegment(
                value: DesktopVideoCodecPreference.auto,
                label: Text('Auto'),
              ),
              const ButtonSegment(
                value: DesktopVideoCodecPreference.h265,
                label: Text('H.265'),
              ),
              const ButtonSegment(
                value: DesktopVideoCodecPreference.h264,
                label: Text('H.264'),
              ),
              if (pyrowaveSupported)
                const ButtonSegment(
                  value: DesktopVideoCodecPreference.pyrowave,
                  label: Text('PyroWave'),
                ),
            ],
            selected: {
              settings.codecPreference ==
                          DesktopVideoCodecPreference.pyrowave &&
                      !pyrowaveSupported
                  ? DesktopVideoCodecPreference.auto
                  : settings.codecPreference,
            },
            onSelectionChanged: (value) =>
                onChanged(settings.copyWith(codecPreference: value.first)),
          ),
        ),
        _Section(
          title: anyttyText(context, en: 'Resolution', zh: '分辨率'),
          subtitle: anyttyText(
            context,
            en: 'Applied on reconnect',
            zh: '应用后重连',
          ),
          child: Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              for (final option in const [
                (width: 1280, height: 832),
                (width: 1920, height: 1200),
                (width: 2560, height: 1600),
              ])
                ChoiceChip(
                  key: ValueKey('desktop-settings-resolution-${option.width}'),
                  label: Text('${option.width}×${option.height}'),
                  selected:
                      settings.width == option.width &&
                      settings.height == option.height,
                  onSelected: (_) => onChanged(
                    settings.copyWith(
                      width: option.width,
                      height: option.height,
                    ),
                  ),
                ),
            ],
          ),
        ),
        _Section(
          title: anyttyText(context, en: 'Frame rate', zh: '帧率'),
          subtitle: anyttyText(context, en: '30 fps default', zh: '默认 30 fps'),
          child: Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              for (final fps in supportedFrameRates)
                ChoiceChip(
                  key: ValueKey('desktop-settings-fps-$fps'),
                  label: Text('$fps fps'),
                  selected: settings.fps == fps,
                  onSelected: (_) => onChanged(settings.copyWith(fps: fps)),
                ),
            ],
          ),
        ),
        if (audio != null) _AudioSettings(audio: audio!),
        _Switch(
          title: anyttyText(context, en: 'Performance HUD', zh: '实时性能 HUD'),
          value: showPerformanceHud,
          onChanged: onShowPerformanceHudChanged,
        ),
        _Section(
          title: anyttyText(context, en: 'Current stream', zh: '当前串流'),
          child: Text(
            '${codec?.toUpperCase() ?? 'AUTO'} · ${stats.resolutionLabel} · '
            '${stats.fpsLabel} · ${stats.bitrateLabel}',
            style: TextStyle(color: palette.muted, fontSize: 11.5),
          ),
        ),
      ],
    );
  }
}

final class _InputSettings extends StatelessWidget {
  const _InputSettings({
    required this.touchMode,
    required this.remoteOsProfile,
    required this.naturalScroll,
    required this.threeFingerDrag,
    required this.controlMode,
    required this.zoom,
    required this.onTouchModeChanged,
    required this.onRemoteOsProfileChanged,
    required this.onNaturalScrollChanged,
    required this.onThreeFingerDragChanged,
    required this.onControlModeChanged,
    required this.onResetZoom,
  });

  final DesktopTouchMode touchMode;
  final DesktopRemoteOsProfile remoteOsProfile;
  final bool naturalScroll;
  final bool threeFingerDrag;
  final DesktopControlMode controlMode;
  final double zoom;
  final ValueChanged<DesktopTouchMode> onTouchModeChanged;
  final ValueChanged<DesktopRemoteOsProfile> onRemoteOsProfileChanged;
  final ValueChanged<bool> onNaturalScrollChanged;
  final ValueChanged<bool> onThreeFingerDragChanged;
  final ValueChanged<DesktopControlMode> onControlModeChanged;
  final VoidCallback onResetZoom;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _Section(
          title: anyttyText(context, en: 'Mouse mode', zh: '鼠标模式'),
          subtitle: anyttyText(
            context,
            en: 'Trackpad is the default',
            zh: '默认触摸板',
          ),
          child: SegmentedButton<DesktopTouchMode>(
            segments: [
              ButtonSegment(
                value: DesktopTouchMode.trackpad,
                label: Text(anyttyText(context, en: 'Touchpad', zh: '触摸板')),
              ),
              ButtonSegment(
                value: DesktopTouchMode.direct,
                label: Text(
                  anyttyText(context, en: 'Direct touch', zh: '直接点击'),
                ),
              ),
            ],
            selected: {touchMode},
            onSelectionChanged: (value) => onTouchModeChanged(value.first),
          ),
        ),
        _Section(
          title: anyttyText(context, en: 'Remote OS', zh: '远端系统'),
          child: Wrap(
            spacing: 8,
            children: [
              for (final profile in DesktopRemoteOsProfile.values)
                ChoiceChip(
                  label: Text(switch (profile) {
                    DesktopRemoteOsProfile.macOS => 'macOS',
                    DesktopRemoteOsProfile.windows => 'Windows',
                    DesktopRemoteOsProfile.custom => anyttyText(
                      context,
                      en: 'Custom',
                      zh: '自定义',
                    ),
                  }),
                  selected: remoteOsProfile == profile,
                  onSelected: (_) => onRemoteOsProfileChanged(profile),
                ),
            ],
          ),
        ),
        _Switch(
          title: anyttyText(context, en: 'Natural scrolling', zh: '自然滚动'),
          value: naturalScroll,
          onChanged: onNaturalScrollChanged,
        ),
        _Switch(
          title: anyttyText(context, en: 'Three-finger drag', zh: '三指拖拽'),
          value: threeFingerDrag,
          onChanged: onThreeFingerDragChanged,
        ),
        _Switch(
          title: anyttyText(context, en: 'Remote control', zh: '远程控制'),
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
                style: TextStyle(color: palette.text, fontSize: 13),
              ),
            ),
            Text(
              '${zoom.toStringAsFixed(1)}×',
              style: TextStyle(
                color: palette.accent,
                fontFamily: 'JetBrainsMonoNerd',
                fontSize: 12,
              ),
            ),
            TextButton(
              key: const ValueKey('desktop-settings-zoom-reset'),
              onPressed: zoom > 1.01 ? onResetZoom : null,
              child: Text(anyttyText(context, en: 'Reset', zh: '重置')),
            ),
          ],
        ),
      ],
    );
  }
}

final class _DisplaySettings extends StatelessWidget {
  const _DisplaySettings({
    required this.landscape,
    required this.fit,
    required this.fullscreen,
    required this.debugOverlay,
    required this.localCursorEnabled,
    required this.onLandscapeChanged,
    required this.onFitChanged,
    required this.onFullscreenChanged,
    required this.onDebugOverlayChanged,
    required this.onLocalCursorChanged,
  });

  final bool landscape;
  final BoxFit fit;
  final bool fullscreen;
  final bool debugOverlay;
  final bool localCursorEnabled;
  final ValueChanged<bool> onLandscapeChanged;
  final ValueChanged<BoxFit> onFitChanged;
  final ValueChanged<bool> onFullscreenChanged;
  final ValueChanged<bool> onDebugOverlayChanged;
  final ValueChanged<bool> onLocalCursorChanged;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      _Section(
        title: anyttyText(context, en: 'Orientation', zh: '屏幕方向'),
        child: SegmentedButton<bool>(
          segments: [
            ButtonSegment(
              value: true,
              label: Text(anyttyText(context, en: 'Landscape', zh: '横屏')),
            ),
            ButtonSegment(
              value: false,
              label: Text(anyttyText(context, en: 'Portrait', zh: '竖屏')),
            ),
          ],
          selected: {landscape},
          onSelectionChanged: (value) => onLandscapeChanged(value.first),
        ),
      ),
      _Section(
        title: anyttyText(context, en: 'Video fit', zh: '画面适配'),
        child: SegmentedButton<BoxFit>(
          segments: [
            ButtonSegment(
              value: BoxFit.contain,
              label: Text(anyttyText(context, en: 'Fit', zh: '适应')),
            ),
            ButtonSegment(
              value: BoxFit.cover,
              label: Text(anyttyText(context, en: 'Crop', zh: '裁切')),
            ),
          ],
          selected: {fit},
          onSelectionChanged: (value) => onFitChanged(value.first),
        ),
      ),
      _Switch(
        title: anyttyText(context, en: 'Fullscreen', zh: '全屏'),
        value: fullscreen,
        onChanged: onFullscreenChanged,
      ),
      _Switch(
        title: anyttyText(context, en: 'Debug overlay', zh: '调试浮窗'),
        value: debugOverlay,
        onChanged: onDebugOverlayChanged,
      ),
      _Switch(
        title: anyttyText(context, en: 'Local cursor', zh: '本地光标'),
        value: localCursorEnabled,
        onChanged: onLocalCursorChanged,
      ),
    ],
  );
}

final class _AudioSettings extends StatelessWidget {
  const _AudioSettings({required this.audio});

  final DesktopAudioControls audio;

  @override
  Widget build(BuildContext context) =>
      ValueListenableBuilder<DesktopAudioState>(
        valueListenable: audio.audioState,
        builder: (context, state, _) {
          final palette = AnyttyPalette.of(context);
          if (!state.supported) {
            return _Section(
              title: anyttyText(context, en: 'Audio', zh: '声音'),
              child: Text(
                anyttyText(context, en: 'No audio sink', zh: '当前没有音频输出'),
                style: TextStyle(color: palette.faint, fontSize: 12),
              ),
            );
          }
          return _Section(
            title: anyttyText(context, en: 'Audio', zh: '声音'),
            subtitle: state.hasError
                ? state.error
                : state.playing
                ? anyttyText(context, en: 'Playing', zh: '播放中')
                : anyttyText(
                    context,
                    en: 'Waiting for host audio',
                    zh: '等待主机音频',
                  ),
            child: Row(
              children: [
                IconButton(
                  onPressed: () => unawaited(audio.setAudioMuted(!state.muted)),
                  icon: Icon(state.muted ? Icons.volume_off : Icons.volume_up),
                ),
                Expanded(
                  child: Slider(
                    value: state.volume.clamp(0, 1).toDouble(),
                    onChanged: (value) =>
                        unawaited(audio.setAudioVolume(value)),
                  ),
                ),
              ],
            ),
          );
        },
      );
}

final class _Section extends StatelessWidget {
  const _Section({required this.title, this.subtitle, this.child});

  final String title;
  final String? subtitle;
  final Widget? child;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    return Padding(
      padding: const EdgeInsets.only(bottom: 16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            title,
            style: TextStyle(
              color: palette.text,
              fontSize: 13,
              fontWeight: FontWeight.w700,
            ),
          ),
          if (subtitle != null) ...[
            const SizedBox(height: 2),
            Text(
              subtitle!,
              style: TextStyle(color: palette.faint, fontSize: 11),
            ),
          ],
          if (child != null) ...[const SizedBox(height: 8), child!],
        ],
      ),
    );
  }
}

final class _Switch extends StatelessWidget {
  const _Switch({required this.title, required this.value, this.onChanged});

  final String title;
  final bool value;
  final ValueChanged<bool>? onChanged;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    return SwitchListTile.adaptive(
      contentPadding: EdgeInsets.zero,
      title: Text(title, style: TextStyle(color: palette.text, fontSize: 13)),
      value: value,
      onChanged: onChanged,
    );
  }
}

final class _ApplyBar extends StatelessWidget {
  const _ApplyBar({required this.onApply, required this.palette});

  final VoidCallback? onApply;
  final AnyttyPalette palette;

  @override
  Widget build(BuildContext context) => Padding(
    padding: EdgeInsets.fromLTRB(
      18,
      8,
      (MediaQuery.sizeOf(context).width * 0.16).clamp(24.0, 144.0),
      12,
    ),
    child: FilledButton(
      key: const ValueKey('desktop-settings-apply'),
      onPressed: onApply,
      child: Text(anyttyText(context, en: 'Apply & reconnect', zh: '应用并重连')),
    ),
  );
}
