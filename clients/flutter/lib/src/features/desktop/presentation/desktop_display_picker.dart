import 'package:flutter/material.dart';
import 'package:lucide_icons_flutter/lucide_icons.dart';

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
    final colors = Theme.of(context).colorScheme;
    // A stale/unknown id (the display was unplugged) shows as Automatic. The
    // endpoint performs the same primary-display fallback.
    final knownSelection =
        selectedDisplayId == 0 ||
        displays.any((display) => display.id == selectedDisplayId);
    final groupValue = knownSelection ? selectedDisplayId : 0;
    final selected = groupValue == 0
        ? null
        : displays.firstWhere((display) => display.id == groupValue);
    final fieldLabel =
        selected?.label ??
        anyttyText(context, en: 'Automatic (primary display)', zh: '自动（主显示器）');

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        Row(
          crossAxisAlignment: CrossAxisAlignment.baseline,
          textBaseline: TextBaseline.alphabetic,
          children: [
            Text(
              anyttyText(context, en: 'Display', zh: '显示器'),
              style: TextStyle(
                color: colors.onSurface,
                fontSize: 13,
                fontWeight: FontWeight.w700,
              ),
            ),
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                anyttyText(context, en: 'Applied on reconnect', zh: '应用后重连'),
                textAlign: TextAlign.right,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(color: colors.onSurfaceVariant, fontSize: 11),
              ),
            ),
          ],
        ),
        const SizedBox(height: 6),
        Material(
          type: MaterialType.transparency,
          child: PopupMenuButton<int>(
            key: const ValueKey('desktop-display-picker'),
            enabled: enabled,
            initialValue: groupValue,
            tooltip: anyttyText(context, en: 'Choose display', zh: '选择显示器'),
            color: colors.surfaceContainerHigh,
            surfaceTintColor: Colors.transparent,
            elevation: 8,
            constraints: const BoxConstraints(minWidth: 280, maxWidth: 320),
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(8),
              side: BorderSide(color: colors.outlineVariant),
            ),
            onSelected: onSelected,
            itemBuilder: (context) => [
              PopupMenuItem<int>(
                key: const ValueKey('desktop-display-default'),
                value: 0,
                height: 48,
                child: Text(
                  anyttyText(
                    context,
                    en: 'Automatic (primary display)',
                    zh: '自动（主显示器）',
                  ),
                  style: const TextStyle(fontSize: 13),
                ),
              ),
              for (final display in displays)
                PopupMenuItem<int>(
                  key: ValueKey('desktop-display-${display.id}'),
                  value: display.id,
                  height: 56,
                  child: Row(
                    children: [
                      Icon(
                        LucideIcons.monitor,
                        size: 17,
                        color: colors.onSurfaceVariant,
                      ),
                      const SizedBox(width: 10),
                      Expanded(
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              display.label,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: const TextStyle(fontSize: 13),
                            ),
                            const SizedBox(height: 2),
                            Text(
                              '${display.resolutionLabel} · '
                              '${display.width}×${display.height} pt',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                color: colors.onSurfaceVariant,
                                fontFamily: 'JetBrainsMonoNerd',
                                fontSize: 10.5,
                              ),
                            ),
                          ],
                        ),
                      ),
                      if (display.id == groupValue) ...[
                        const SizedBox(width: 8),
                        Icon(
                          Icons.check_rounded,
                          size: 17,
                          color: colors.primary,
                        ),
                      ],
                    ],
                  ),
                ),
            ],
            child: Container(
              height: 44,
              padding: const EdgeInsets.symmetric(horizontal: 12),
              decoration: BoxDecoration(
                color: colors.surfaceContainerHigh,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: colors.outlineVariant),
              ),
              child: Row(
                children: [
                  Icon(
                    LucideIcons.monitor,
                    size: 17,
                    color: colors.onSurfaceVariant,
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Text(
                      fieldLabel,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: colors.onSurface,
                        fontSize: 13,
                        fontWeight: FontWeight.w500,
                      ),
                    ),
                  ),
                  Icon(
                    LucideIcons.chevronDown,
                    size: 17,
                    color: colors.onSurfaceVariant,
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
