part of 'device_list_screen.dart';

AsyncValue<EndpointCloudPresenceGetResult>? _cloudPresenceFor(
  WidgetRef ref,
  EndpointConfigV1 endpoint,
) {
  if (!endpoint.enabled ||
      _authorizationRequired(endpoint) ||
      !_hasEnabledCloudRoute(endpoint)) {
    return null;
  }
  return ref.watch(endpointCloudPresenceProvider(endpoint.endpointId));
}

final class _DevicesTopHeader extends StatelessWidget {
  const _DevicesTopHeader({
    required this.refreshing,
    required this.enabled,
    required this.onScan,
    required this.onAdd,
  });

  final bool refreshing;
  final bool enabled;
  final VoidCallback onScan;
  final VoidCallback onAdd;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final isDark = Theme.of(context).brightness == Brightness.dark;
    return SafeArea(
      bottom: false,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(20, 12, 16, 10),
        child: Row(
          children: [
            Expanded(
              child: Row(
                children: [
                  Flexible(
                    child: Text(
                      anyttyText(context, en: 'Devices', zh: '可控设备'),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: palette.text,
                        fontSize: 24,
                        fontWeight: FontWeight.w700,
                        height: 1.15,
                      ),
                    ),
                  ),
                  if (refreshing) ...[
                    const SizedBox(width: 10),
                    SizedBox.square(
                      dimension: 14,
                      child: CircularProgressIndicator(
                        key: const ValueKey('header-sync-spinner'),
                        strokeWidth: 2,
                        color: palette.accent,
                      ),
                    ),
                  ],
                ],
              ),
            ),
            const SizedBox(width: 8),
            _HeaderCircleAction(
              key: const ValueKey('header-scan-button'),
              icon: Icons.qr_code_scanner_rounded,
              tooltip: anyttyText(context, en: 'Scan QR', zh: '扫一扫'),
              enabled: enabled,
              onTap: onScan,
              isDark: isDark,
            ),
            const SizedBox(width: 8),
            _HeaderCircleAction(
              key: const ValueKey('header-add-button'),
              icon: Icons.add_rounded,
              tooltip: anyttyText(context, en: 'Add device', zh: '添加设备'),
              enabled: enabled,
              primary: true,
              onTap: onAdd,
              isDark: isDark,
            ),
          ],
        ),
      ),
    );
  }
}

final class _HeaderCircleAction extends StatelessWidget {
  const _HeaderCircleAction({
    super.key,
    required this.icon,
    required this.tooltip,
    required this.enabled,
    required this.onTap,
    required this.isDark,
    this.primary = false,
  });

  final IconData icon;
  final String tooltip;
  final bool enabled;
  final VoidCallback onTap;
  final bool isDark;
  final bool primary;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final bg = primary
        ? palette.accent.withValues(alpha: isDark ? 0.22 : 0.12)
        : palette.surface;
    final fg = primary ? palette.accent : palette.text;
    return Tooltip(
      message: tooltip,
      child: Semantics(
        button: true,
        enabled: enabled,
        label: tooltip,
        child: Container(
          decoration: BoxDecoration(
            color: enabled ? bg : bg.withValues(alpha: 0.5),
            borderRadius: BorderRadius.circular(13),
            border: Border.all(
              color: primary
                  ? palette.accent.withValues(alpha: isDark ? 0.35 : 0.22)
                  : (isDark
                        ? palette.border
                        : palette.border.withValues(alpha: 0.72)),
            ),
            boxShadow: isDark || primary
                ? null
                : const [
                    BoxShadow(
                      color: Color(0x0A0F172A),
                      blurRadius: 10,
                      offset: Offset(0, 3),
                    ),
                  ],
          ),
          child: Material(
            color: Colors.transparent,
            borderRadius: BorderRadius.circular(13),
            child: InkWell(
              borderRadius: BorderRadius.circular(13),
              onTap: enabled
                  ? () {
                      HapticFeedback.selectionClick();
                      onTap();
                    }
                  : null,
              child: SizedBox(
                width: 40,
                height: 40,
                child: Icon(
                  icon,
                  size: 20,
                  color: enabled ? fg : palette.faint,
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

final class _DeviceSearchField extends StatelessWidget {
  const _DeviceSearchField({
    required this.controller,
    required this.focusNode,
    required this.onClose,
  });

  final TextEditingController controller;
  final FocusNode focusNode;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    return SizedBox(
      height: 44,
      child: Focus(
        onKeyEvent: (node, event) {
          if (event is KeyDownEvent &&
              event.logicalKey == LogicalKeyboardKey.escape) {
            onClose();
            return KeyEventResult.handled;
          }
          return KeyEventResult.ignored;
        },
        child: TextField(
          key: const ValueKey('device-search-field'),
          controller: controller,
          focusNode: focusNode,
          textInputAction: TextInputAction.search,
          decoration: InputDecoration(
            hintText: anyttyText(context, en: 'Search devices', zh: '搜索设备'),
            prefixIcon: Icon(
              Icons.search_rounded,
              color: palette.muted,
              size: 19,
            ),
            suffixIcon: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                if (controller.text.isNotEmpty)
                  IconButton(
                    tooltip: anyttyText(
                      context,
                      en: 'Clear search',
                      zh: '清除搜索',
                    ),
                    onPressed: controller.clear,
                    icon: const Icon(Icons.backspace_outlined, size: 17),
                  ),
                IconButton(
                  tooltip: anyttyText(context, en: 'Close search', zh: '关闭搜索'),
                  onPressed: onClose,
                  icon: const Icon(Icons.close_rounded, size: 18),
                ),
              ],
            ),
            filled: true,
            fillColor: palette.surface,
            contentPadding: const EdgeInsets.symmetric(vertical: 10),
            enabledBorder: OutlineInputBorder(
              borderRadius: BorderRadius.circular(14),
              borderSide: BorderSide(color: palette.border),
            ),
            focusedBorder: OutlineInputBorder(
              borderRadius: BorderRadius.circular(14),
              borderSide: BorderSide(color: palette.accent, width: 1.5),
            ),
          ),
        ),
      ),
    );
  }
}

final class _CompactSearchPill extends StatelessWidget {
  const _CompactSearchPill({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    return Tooltip(
      message: anyttyText(context, en: 'Search devices', zh: '搜索设备'),
      child: Semantics(
        button: true,
        label: anyttyText(context, en: 'Search devices', zh: '搜索设备'),
        child: Material(
          color: palette.surface,
          borderRadius: BorderRadius.circular(12),
          child: InkWell(
            borderRadius: BorderRadius.circular(12),
            onTap: onTap,
            child: Container(
              height: 40,
              padding: const EdgeInsets.symmetric(horizontal: 14),
              decoration: BoxDecoration(
                borderRadius: BorderRadius.circular(12),
                border: Border.all(color: palette.border),
              ),
              child: Row(
                children: [
                  Icon(Icons.search_rounded, size: 18, color: palette.faint),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      anyttyText(context, en: 'Search devices', zh: '搜索设备'),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: palette.faint,
                        fontSize: 13,
                        fontWeight: FontWeight.w500,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

final class _NoMatchingDevices extends StatelessWidget {
  const _NoMatchingDevices();

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 36),
      child: Column(
        children: [
          Icon(Icons.search_off_rounded, color: palette.muted, size: 30),
          const SizedBox(height: 10),
          Text(
            anyttyText(context, en: 'No matching devices', zh: '没有匹配的设备'),
            style: TextStyle(color: palette.muted, fontWeight: FontWeight.w600),
          ),
        ],
      ),
    );
  }
}

final class _CollapsibleDeviceSection extends StatelessWidget {
  const _CollapsibleDeviceSection({
    required this.headerKey,
    required this.title,
    required this.count,
    required this.expanded,
    required this.onToggle,
    required this.endpoints,
    required this.defaultEndpointId,
    required this.searchQuery,
    required this.onActions,
    this.trailingAction,
  });

  final Key headerKey;
  final String title;
  final int count;
  final bool expanded;
  final VoidCallback onToggle;
  final List<EndpointConfigV1> endpoints;
  final String defaultEndpointId;
  final String searchQuery;
  final ValueChanged<EndpointConfigV1> onActions;
  final Widget? trailingAction;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Expanded(
              child: InkWell(
                key: headerKey,
                borderRadius: BorderRadius.circular(10),
                onTap: onToggle,
                child: Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 4,
                    vertical: 6,
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Flexible(
                        child: Text(
                          title,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: palette.muted,
                            fontSize: 13,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                      ),
                      const SizedBox(width: 6),
                      Text(
                        '$count',
                        style: TextStyle(
                          color: palette.faint,
                          fontSize: 12,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                      const SizedBox(width: 4),
                      AnimatedRotation(
                        turns: expanded ? 0 : -0.25,
                        duration: AnyttyMotion.resolve(
                          context,
                          AnyttyMotion.quick,
                        ),
                        child: Icon(
                          Icons.keyboard_arrow_down_rounded,
                          size: 18,
                          color: palette.faint,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
            ?trailingAction,
          ],
        ),
        if (expanded) ...[
          const SizedBox(height: 8),
          _DeviceListPanel(
            endpoints: endpoints,
            defaultEndpointId: defaultEndpointId,
            searchQuery: searchQuery,
            onActions: onActions,
          ),
        ],
      ],
    );
  }
}

final class _DeviceListPanel extends StatelessWidget {
  const _DeviceListPanel({
    required this.endpoints,
    required this.defaultEndpointId,
    required this.searchQuery,
    required this.onActions,
  });

  final List<EndpointConfigV1> endpoints;
  final String defaultEndpointId;
  final String searchQuery;
  final ValueChanged<EndpointConfigV1> onActions;

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        for (var index = 0; index < endpoints.length; index++) ...[
          _DeviceRow(
            endpoint: endpoints[index],
            isDefault: endpoints[index].endpointId == defaultEndpointId,
            searchQuery: searchQuery,
            onActions: () => onActions(endpoints[index]),
          ),
          if (index != endpoints.length - 1) const SizedBox(height: 12),
        ],
      ],
    );
  }
}

final class _HomeBottomNavBar extends StatelessWidget {
  const _HomeBottomNavBar({
    required this.selectedIndex,
    required this.onSelect,
  });

  final int selectedIndex;
  final ValueChanged<int> onSelect;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final dark = Theme.of(context).brightness == Brightness.dark;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: palette.surface,
        border: Border(
          top: BorderSide(
            color: dark
                ? palette.border
                : palette.border.withValues(alpha: 0.72),
          ),
        ),
        boxShadow: dark
            ? null
            : const [
                BoxShadow(
                  color: Color(0x0A0F172A),
                  blurRadius: 16,
                  offset: Offset(0, -4),
                ),
              ],
      ),
      child: SafeArea(
        top: false,
        child: SizedBox(
          height: 64,
          child: Row(
            children: [
              Expanded(
                child: _BottomNavItem(
                  key: const ValueKey('nav-tab-devices'),
                  selected: selectedIndex == 0,
                  activeIcon: Icons.devices_rounded,
                  inactiveIcon: Icons.devices_outlined,
                  label: anyttyText(context, en: 'Devices', zh: '我的设备'),
                  onTap: () => onSelect(0),
                ),
              ),
              Expanded(
                child: _BottomNavItem(
                  key: const ValueKey('nav-tab-assist'),
                  selected: selectedIndex == 1,
                  activeIcon: Icons.support_agent_rounded,
                  inactiveIcon: Icons.support_agent_outlined,
                  label: anyttyText(context, en: 'Assist', zh: '远程协助'),
                  onTap: () => onSelect(1),
                ),
              ),
              Expanded(
                child: _BottomNavItem(
                  key: const ValueKey('nav-tab-profile'),
                  selected: selectedIndex == 2,
                  activeIcon: Icons.person_rounded,
                  inactiveIcon: Icons.person_outlined,
                  label: anyttyText(context, en: 'Me', zh: '我的'),
                  onTap: () => onSelect(2),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

final class _BottomNavItem extends StatelessWidget {
  const _BottomNavItem({
    super.key,
    required this.selected,
    required this.activeIcon,
    required this.inactiveIcon,
    required this.label,
    required this.onTap,
  });

  final bool selected;
  final IconData activeIcon;
  final IconData inactiveIcon;
  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final dark = Theme.of(context).brightness == Brightness.dark;
    final color = selected ? palette.accent : palette.muted;
    return Semantics(
      button: true,
      selected: selected,
      label: label,
      child: InkWell(
        onTap: () {
          HapticFeedback.selectionClick();
          onTap();
        },
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            AnimatedContainer(
              duration: AnyttyMotion.resolve(context, AnyttyMotion.quick),
              curve: AnyttyMotion.emphasized,
              width: 54,
              height: 30,
              alignment: Alignment.center,
              decoration: BoxDecoration(
                color: selected
                    ? palette.accent.withValues(alpha: dark ? 0.22 : 0.12)
                    : Colors.transparent,
                borderRadius: BorderRadius.circular(15),
              ),
              child: Icon(
                selected ? activeIcon : inactiveIcon,
                size: 21,
                color: color,
              ),
            ),
            const SizedBox(height: 3),
            Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              textScaler: TextScaler.noScaling,
              style: TextStyle(
                color: color,
                fontSize: 11,
                fontWeight: selected ? FontWeight.w700 : FontWeight.w500,
              ),
            ),
          ],
        ),
      ),
    );
  }
}
