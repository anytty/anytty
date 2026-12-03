import 'package:flutter/material.dart';

import '../../../app/anytty_localizations.dart';
import '../domain/desktop_display.dart';

/// Standalone host-display picker for desktop connection/session settings.
///
/// It deliberately takes a plain catalog and selection value so the same widget
/// can be used by the mobile settings sheet, a future pre-connect screen, or a
/// desktop shell. Selection is applied by the caller, normally by reopening the
/// endpoint session with `DesktopStreamSettings.displayId`.
///
/// A zero selection keeps endpoint default behavior (the primary display),
/// which is also the wire value sent by clients that never choose a display.
final class DesktopDisplayPicker extends StatelessWidget {
  const DesktopDisplayPicker({
    super.key,
    required this.displays,
    required this.selectedDisplayId,
    required this.onSelected,
    this.enabled = true,
  });

  final List<DesktopDisplay> displays;
  final int selectedDisplayId;
  final ValueChanged<int> onSelected;
  final bool enabled;

  @override
  Widget build(BuildContext context) {
    if (displays.isEmpty) return const SizedBox.shrink();
    final theme = Theme.of(context);
    final muted = theme.colorScheme.onSurfaceVariant;
    // A stale/unknown id (the display was unplugged) shows as Automatic. The
    // endpoint performs the same primary-display fallback.
    final knownSelection =
        selectedDisplayId == 0 ||
        displays.any((display) => display.id == selectedDisplayId);
    final groupValue = knownSelection ? selectedDisplayId : 0;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          anyttyText(context, en: 'Display', zh: '显示器'),
          style: TextStyle(
            color: muted,
            fontSize: 11,
            fontWeight: FontWeight.w600,
          ),
        ),
        const SizedBox(height: 2),
        Text(
          anyttyText(
            context,
            en: 'Choose which host display this session captures. Applying reconnects the desktop; input follows the selected screen.',
            zh: '选择本次会话采集的主机显示器。应用后会重新连接，鼠标输入会映射到所选屏幕。',
          ),
          style: TextStyle(color: muted, fontSize: 10, height: 1.35),
        ),
        const SizedBox(height: 4),
        IgnorePointer(
          ignoring: !enabled,
          // ListTile paints its ink on the nearest Material. The context panel
          // uses a decorated Container for the sheet, which would otherwise
          // trigger the "ink splashes may be invisible" assertion.
          child: Material(
            type: MaterialType.transparency,
            child: RadioGroup<int>(
              groupValue: groupValue,
              onChanged: (value) => onSelected(value ?? 0),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  RadioListTile<int>(
                    key: const ValueKey('desktop-display-default'),
                    value: 0,
                    dense: true,
                    contentPadding: EdgeInsets.zero,
                    visualDensity: VisualDensity.compact,
                    title: Text(
                      anyttyText(
                        context,
                        en: 'Automatic (primary display)',
                        zh: '自动（主显示器）',
                      ),
                      style: const TextStyle(fontSize: 12),
                    ),
                  ),
                  for (final display in displays)
                    RadioListTile<int>(
                      key: ValueKey('desktop-display-${display.id}'),
                      value: display.id,
                      dense: true,
                      contentPadding: EdgeInsets.zero,
                      visualDensity: VisualDensity.compact,
                      title: Text(
                        display.label,
                        style: const TextStyle(fontSize: 12),
                      ),
                      subtitle: Text(
                        '${display.resolutionLabel} · ${display.width}×${display.height} pt',
                        style: TextStyle(color: muted, fontSize: 10),
                      ),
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
