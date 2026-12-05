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
import 'desktop_control_config.dart';

enum DesktopSettingsTab { stream, input, display, controls }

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
    required this.controlConfig,
    required this.canControl,
    required this.onTabChanged,
    required this.onClose,
    required this.onStreamSettingsChanged,
    required this.onDisplaySelected,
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
    required this.onControlConfigChanged,
    required this.onEditControls,
    required this.onEditLayout,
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
  final DesktopControlConfig controlConfig;
  final bool canControl;
  final ValueChanged<DesktopSettingsTab> onTabChanged;
  final VoidCallback onClose;
  final ValueChanged<DesktopStreamSettings> onStreamSettingsChanged;
  final ValueChanged<int> onDisplaySelected;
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
  final ValueChanged<DesktopControlConfig> onControlConfigChanged;
  final VoidCallback onEditControls;
  final VoidCallback onEditLayout;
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
                          onChanged: onStreamSettingsChanged,
                          onDisplaySelected: onDisplaySelected,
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
                        DesktopSettingsTab.controls => _ControlSettings(
                          config: controlConfig,
                          canControl: canControl,
                          onChanged: onControlConfigChanged,
                          onEditControls: onEditControls,
                          onEditLayout: onEditLayout,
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
      DesktopSettingsTab.controls: ('Controls', '控制'),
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
    required this.onChanged,
    required this.onDisplaySelected,
  });

  final DesktopStreamSettings settings;
  final DesktopSessionStats stats;
  final String? codec;
  final DesktopAudioControls? audio;
  final List<DesktopDisplay> displays;
  final int selectedDisplayId;
  final List<int> supportedFrameRates;
  final ValueChanged<DesktopStreamSettings> onChanged;
  final ValueChanged<int> onDisplaySelected;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final mbps = (settings.bitrateKbps / 1000).clamp(2.0, 30.0);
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
            en: 'Default 8 Mbps · GCC adapts',
            zh: '默认 8 Mbps · GCC 动态调整',
          ),
          child: Row(
            children: [
              Expanded(
                child: Slider(
                  key: const ValueKey('desktop-settings-bitrate'),
                  min: 2,
                  max: 30,
                  divisions: 28,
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
          subtitle: anyttyText(
            context,
            en: 'H.265 preferred, H.264 fallback',
            zh: 'H.265 优先，H.264 回退',
          ),
          child: SegmentedButton<DesktopVideoCodecPreference>(
            segments: const [
              ButtonSegment(
                value: DesktopVideoCodecPreference.auto,
                label: Text('Auto'),
              ),
              ButtonSegment(
                value: DesktopVideoCodecPreference.h264,
                label: Text('H.264'),
              ),
            ],
            selected: {settings.codecPreference},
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

final class _ControlSettings extends StatelessWidget {
  const _ControlSettings({
    required this.config,
    required this.canControl,
    required this.onChanged,
    required this.onEditControls,
    required this.onEditLayout,
  });

  final DesktopControlConfig config;
  final bool canControl;
  final ValueChanged<DesktopControlConfig> onChanged;
  final VoidCallback onEditControls;
  final VoidCallback onEditLayout;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _Section(
          title: anyttyText(context, en: 'Gamepad preset', zh: '手柄预设'),
          subtitle: anyttyText(
            context,
            en: 'Layout only; the host still receives HID keys',
            zh: '仅布局；主机仍接收 HID 键盘事件',
          ),
          child: Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              for (final preset in const ['custom', 'xbox', 'ps5'])
                ChoiceChip(
                  key: ValueKey('desktop-settings-preset-$preset'),
                  label: Text(switch (preset) {
                    'xbox' => 'Xbox',
                    'ps5' => 'PS5',
                    _ => anyttyText(context, en: 'Custom', zh: '自定义'),
                  }),
                  selected: config.preset == preset,
                  onSelected: (_) =>
                      onChanged(desktopControlPreset(preset, base: config)),
                ),
            ],
          ),
        ),
        _Switch(
          key: const ValueKey('desktop-settings-show-gamepad'),
          title: anyttyText(context, en: 'Show gamepad', zh: '显示游戏手柄'),
          value: config.showGamepad,
          onChanged: canControl
              ? (value) => onChanged(config.copyWith(showGamepad: value))
              : null,
        ),
        _Switch(
          key: const ValueKey('desktop-settings-show-mouse'),
          title: anyttyText(context, en: 'Show mouse buttons', zh: '显示鼠标按键'),
          value: config.showMouseButtons,
          onChanged: canControl
              ? (value) => onChanged(config.copyWith(showMouseButtons: value))
              : null,
        ),
        _Section(
          title: anyttyText(context, en: 'Mouse rail size', zh: '鼠标按键大小'),
          subtitle: anyttyText(
            context,
            en: 'Normalized to the full phone surface',
            zh: '按整个手机屏幕归一化',
          ),
          child: Column(
            children: [
              _ControlSlider(
                label: anyttyText(context, en: 'Left width', zh: '左键宽度'),
                value: config.leftMouseWidth,
                min: 0.03,
                max: 0.98,
                onChanged: (value) =>
                    onChanged(config.copyWith(leftMouseWidth: value)),
              ),
              _ControlSlider(
                label: anyttyText(context, en: 'Left height', zh: '左键高度'),
                value: config.leftMouseHeight,
                min: 0.03,
                max: 0.98,
                onChanged: (value) =>
                    onChanged(config.copyWith(leftMouseHeight: value)),
              ),
              _ControlSlider(
                label: anyttyText(context, en: 'Right width', zh: '右键宽度'),
                value: config.rightMouseWidth,
                min: 0.03,
                max: 0.98,
                onChanged: (value) =>
                    onChanged(config.copyWith(rightMouseWidth: value)),
              ),
              _ControlSlider(
                label: anyttyText(context, en: 'Right height', zh: '右键高度'),
                value: config.rightMouseHeight,
                min: 0.03,
                max: 0.98,
                onChanged: (value) =>
                    onChanged(config.copyWith(rightMouseHeight: value)),
              ),
              const SizedBox(height: 4),
              Row(
                children: [
                  Expanded(
                    child: _ShapePicker(
                      label: anyttyText(context, en: 'Left shape', zh: '左键形状'),
                      value: config.leftMouseShape,
                      onChanged: (value) =>
                          onChanged(config.copyWith(leftMouseShape: value)),
                    ),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: _ShapePicker(
                      label: anyttyText(context, en: 'Right shape', zh: '右键形状'),
                      value: config.rightMouseShape,
                      onChanged: (value) =>
                          onChanged(config.copyWith(rightMouseShape: value)),
                    ),
                  ),
                ],
              ),
            ],
          ),
        ),
        _Section(
          title: anyttyText(context, en: 'Joystick', zh: '摇杆'),
          child: Column(
            children: [
              _ControlSlider(
                label: anyttyText(context, en: 'Size', zh: '大小'),
                value: config.stickSize,
                min: 80,
                max: 180,
                onChanged: (value) =>
                    onChanged(config.copyWith(stickSize: value)),
              ),
              _ControlSlider(
                label: anyttyText(context, en: 'Dead zone', zh: '死区'),
                value: config.stickDeadZone,
                min: 0.05,
                max: 0.55,
                onChanged: (value) =>
                    onChanged(config.copyWith(stickDeadZone: value)),
              ),
              SegmentedButton<DesktopStickType>(
                segments: [
                  ButtonSegment(
                    value: DesktopStickType.joystick,
                    label: Text(anyttyText(context, en: 'Joystick', zh: '摇杆')),
                  ),
                  ButtonSegment(
                    value: DesktopStickType.dpad,
                    label: Text(anyttyText(context, en: 'D-pad', zh: '十字键')),
                  ),
                ],
                selected: {config.stickType},
                onSelectionChanged: (value) =>
                    onChanged(config.copyWith(stickType: value.first)),
              ),
            ],
          ),
        ),
        const SizedBox(height: 10),
        FilledButton.icon(
          key: const ValueKey('desktop-settings-edit-controls'),
          onPressed: canControl ? onEditControls : null,
          icon: const Icon(Icons.tune_rounded, size: 18),
          label: Text(anyttyText(context, en: 'Edit bindings', zh: '编辑按键绑定')),
        ),
        const SizedBox(height: 8),
        OutlinedButton.icon(
          key: const ValueKey('desktop-settings-edit-layout'),
          onPressed: canControl ? onEditLayout : null,
          icon: const Icon(Icons.open_with_rounded, size: 18),
          label: Text(
            anyttyText(context, en: 'Drag control positions', zh: '拖动控件位置'),
          ),
        ),
        const SizedBox(height: 12),
        _Section(
          title: anyttyText(context, en: 'Bindings', zh: '按键绑定'),
          subtitle: anyttyText(
            context,
            en:
                'Joystick: ${config.joystick.up.summary} / '
                '${config.joystick.left.summary} / '
                '${config.joystick.down.summary} / '
                '${config.joystick.right.summary}',
            zh:
                '摇杆：${config.joystick.up.summary} / '
                '${config.joystick.left.summary} / '
                '${config.joystick.down.summary} / '
                '${config.joystick.right.summary}',
          ),
          child: Text(
            '${config.buttons.length} ${anyttyText(context, en: 'buttons', zh: '个按钮')}',
            style: TextStyle(color: palette.muted, fontSize: 12),
          ),
        ),
      ],
    );
  }
}

final class _ControlSlider extends StatelessWidget {
  const _ControlSlider({
    required this.label,
    required this.value,
    required this.min,
    required this.max,
    required this.onChanged,
  });

  final String label;
  final double value;
  final double min;
  final double max;
  final ValueChanged<double> onChanged;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    return Row(
      children: [
        SizedBox(
          width: 84,
          child: Text(
            label,
            style: TextStyle(color: palette.muted, fontSize: 11.5),
          ),
        ),
        Expanded(
          child: Slider(
            min: min,
            max: max,
            value: value.clamp(min, max),
            onChanged: onChanged,
          ),
        ),
        SizedBox(
          width: 42,
          child: Text(
            value.toStringAsFixed(2),
            textAlign: TextAlign.right,
            style: TextStyle(
              color: palette.accent,
              fontFamily: 'JetBrainsMonoNerd',
              fontSize: 10.5,
            ),
          ),
        ),
      ],
    );
  }
}

final class _ShapePicker extends StatelessWidget {
  const _ShapePicker({
    required this.label,
    required this.value,
    required this.onChanged,
  });

  final String label;
  final DesktopControlShape value;
  final ValueChanged<DesktopControlShape> onChanged;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          label,
          style: TextStyle(
            color: AnyttyPalette.of(context).muted,
            fontSize: 10.5,
          ),
        ),
        DropdownButton<DesktopControlShape>(
          isExpanded: true,
          value: value,
          items: const [
            DropdownMenuItem(
              value: DesktopControlShape.circle,
              child: Text('Circle'),
            ),
            DropdownMenuItem(
              value: DesktopControlShape.roundedRect,
              child: Text('Rounded'),
            ),
            DropdownMenuItem(
              value: DesktopControlShape.rect,
              child: Text('Rect'),
            ),
          ],
          onChanged: (next) {
            if (next != null) onChanged(next);
          },
        ),
      ],
    );
  }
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
  const _Switch({
    super.key,
    required this.title,
    required this.value,
    this.onChanged,
  });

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
