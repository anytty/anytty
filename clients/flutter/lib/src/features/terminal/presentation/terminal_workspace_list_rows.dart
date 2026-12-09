part of 'terminal_workspace_screen.dart';

final class _WorkspaceFeatureDock extends StatelessWidget {
  const _WorkspaceFeatureDock({
    required this.onOpenFiles,
    required this.onOpenBrowser,
    required this.onOpenRemoteDesktop,
  });

  final VoidCallback onOpenFiles;
  final VoidCallback onOpenBrowser;
  final VoidCallback onOpenRemoteDesktop;

  @override
  Widget build(BuildContext context) {
    final dark = Theme.of(context).brightness == Brightness.dark;
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 4, 16, 12),
      child: Row(
        children: [
          Expanded(
            child: _WorkspaceFeatureTile(
              tileKey: const ValueKey('terminal-list-files'),
              icon: Icons.folder_rounded,
              label: anyttyText(context, en: 'Files', zh: '文件'),
              subtitle: anyttyText(context, en: 'Browse', zh: '浏览传输'),
              tooltip: anyttyText(context, en: 'Files', zh: '文件管理'),
              iconColor: dark
                  ? const Color(0xFFFBBF24)
                  : const Color(0xFFEA580C),
              badgeColors: dark
                  ? [
                      const Color(0xFFF59E0B).withValues(alpha: 0.22),
                      const Color(0xFFF59E0B).withValues(alpha: 0.10),
                    ]
                  : const [Color(0xFFFFF7ED), Color(0xFFFFEDD5)],
              onTap: onOpenFiles,
            ),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: _WorkspaceFeatureTile(
              tileKey: const ValueKey('terminal-list-browser'),
              icon: Icons.language_rounded,
              label: anyttyText(context, en: 'Browser', zh: '浏览器'),
              subtitle: anyttyText(context, en: 'Remote', zh: '远程网页'),
              tooltip: anyttyText(context, en: 'Web', zh: 'Web 浏览器'),
              iconColor: dark
                  ? const Color(0xFF34D399)
                  : const Color(0xFF059669),
              badgeColors: dark
                  ? [
                      const Color(0xFF10B981).withValues(alpha: 0.22),
                      const Color(0xFF10B981).withValues(alpha: 0.10),
                    ]
                  : const [Color(0xFFECFDF5), Color(0xFFD1FAE5)],
              onTap: onOpenBrowser,
            ),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: _WorkspaceFeatureTile(
              tileKey: const ValueKey('terminal-list-remote-desktop'),
              icon: Icons.desktop_windows_rounded,
              label: anyttyText(context, en: 'Desktop', zh: '远程桌面'),
              subtitle: anyttyText(context, en: 'Screen', zh: '高清控屏'),
              tooltip: anyttyText(context, en: 'Remote desktop', zh: '远程桌面'),
              iconColor: dark
                  ? const Color(0xFF60A5FA)
                  : const Color(0xFF1A73E8),
              badgeColors: dark
                  ? [
                      const Color(0xFF3B82F6).withValues(alpha: 0.24),
                      const Color(0xFF3B82F6).withValues(alpha: 0.10),
                    ]
                  : const [Color(0xFFEFF6FF), Color(0xFFDBEAFE)],
              onTap: onOpenRemoteDesktop,
            ),
          ),
        ],
      ),
    );
  }
}

final class _WorkspaceFeatureTile extends StatelessWidget {
  const _WorkspaceFeatureTile({
    required this.tileKey,
    required this.icon,
    required this.label,
    required this.subtitle,
    required this.tooltip,
    required this.iconColor,
    required this.badgeColors,
    required this.onTap,
  });

  final Key tileKey;
  final IconData icon;
  final String label;
  final String subtitle;
  final String tooltip;
  final Color iconColor;
  final List<Color> badgeColors;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final dark = Theme.of(context).brightness == Brightness.dark;
    return Tooltip(
      message: tooltip,
      child: Semantics(
        button: true,
        label: tooltip,
        excludeSemantics: true,
        child: Container(
          decoration: anyttyCardDecoration(context, radius: 18),
          clipBehavior: Clip.antiAlias,
          child: Material(
            color: Colors.transparent,
            child: InkWell(
              key: tileKey,
              borderRadius: BorderRadius.circular(18),
              onTap: () {
                HapticFeedback.selectionClick();
                onTap();
              },
              child: Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: 8,
                  vertical: 14,
                ),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Container(
                      width: 48,
                      height: 48,
                      alignment: Alignment.center,
                      decoration: BoxDecoration(
                        gradient: LinearGradient(
                          begin: Alignment.topLeft,
                          end: Alignment.bottomRight,
                          colors: badgeColors,
                        ),
                        borderRadius: BorderRadius.circular(15),
                        border: Border.all(
                          color: iconColor.withValues(
                            alpha: dark ? 0.28 : 0.14,
                          ),
                        ),
                      ),
                      child: Icon(icon, size: 25, color: iconColor),
                    ),
                    const SizedBox(height: 9),
                    Text(
                      label,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: palette.text,
                        fontSize: 13.5,
                        fontWeight: FontWeight.w700,
                        height: 1.15,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      subtitle,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: palette.muted,
                        fontSize: 10.5,
                        fontWeight: FontWeight.w500,
                        height: 1.15,
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

final class _TerminalRow extends StatelessWidget {
  const _TerminalRow({
    required this.terminal,
    required this.pinned,
    required this.canMoveUp,
    required this.canMoveDown,
    required this.searchQuery,
    required this.selected,
    required this.selectionMode,
    required this.onTap,
    required this.onLongPress,
    required this.onToggleSelected,
    required this.onAction,
  });

  final TerminalInfo terminal;
  final bool pinned;
  final bool canMoveUp;
  final bool canMoveDown;
  final String searchQuery;
  final bool selected;
  final bool selectionMode;
  final VoidCallback onTap;
  final VoidCallback onLongPress;
  final VoidCallback onToggleSelected;
  final ValueChanged<_TerminalRowAction> onAction;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final dark = Theme.of(context).brightness == Brightness.dark;
    final name = terminal.name.trim().isEmpty
        ? terminal.ref.terminalId
        : terminal.name.trim();
    final program = terminalProgramName(terminal);
    final details = <String>[
      if (program.isNotEmpty) program,
      if (terminal.liveCwd.trim().isNotEmpty)
        terminal.liveCwd.trim()
      else if (terminal.cwd.trim().isNotEmpty)
        terminal.cwd.trim(),
      if (program.isEmpty && terminal.command.isNotEmpty)
        terminal.command.join(' '),
    ];
    final outputQuiet = terminalOutputQuietDuration(terminal);
    final outputTone = terminalOutputActivityTone(terminal);
    final stateColor = _terminalStateColor(context, terminal.state);
    final running = terminal.state == TerminalState.TERMINAL_STATE_RUNNING;
    return Container(
      key: ValueKey('terminal-row-${terminal.ref.terminalId}'),
      decoration: anyttyCardDecoration(
        context,
        radius: 18,
        borderColor: selected ? palette.accent : null,
      ),
      clipBehavior: Clip.antiAlias,
      child: Material(
        color: Colors.transparent,
        child: InkWell(
          borderRadius: BorderRadius.circular(18),
          onTap: () {
            HapticFeedback.selectionClick();
            if (selectionMode) {
              onToggleSelected();
            } else {
              onTap();
            }
          },
          onLongPress: onLongPress,
          child: Padding(
            padding: const EdgeInsets.fromLTRB(12, 12, 6, 12),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Row(
                  crossAxisAlignment: CrossAxisAlignment.center,
                  children: [
                    if (selectionMode) ...[
                      SizedBox(
                        width: 36,
                        height: 36,
                        child: Checkbox(
                          key: ValueKey(
                            'terminal-select-${terminal.ref.terminalId}',
                          ),
                          value: selected,
                          onChanged: (_) => onToggleSelected(),
                          materialTapTargetSize:
                              MaterialTapTargetSize.shrinkWrap,
                        ),
                      ),
                      const SizedBox(width: 4),
                    ],
                    Stack(
                      clipBehavior: Clip.none,
                      children: [
                        Container(
                          width: 42,
                          height: 42,
                          alignment: Alignment.center,
                          decoration: BoxDecoration(
                            color: running
                                ? palette.accent.withValues(
                                    alpha: dark ? 0.16 : 0.09,
                                  )
                                : palette.surfaceRaised,
                            borderRadius: BorderRadius.circular(13),
                          ),
                          child: Icon(
                            terminalProgramIcon(terminal),
                            size: 20,
                            color: running ? palette.accent : palette.muted,
                          ),
                        ),
                        Positioned(
                          right: -2,
                          bottom: -2,
                          child: Container(
                            width: 11,
                            height: 11,
                            decoration: BoxDecoration(
                              color: stateColor,
                              shape: BoxShape.circle,
                              border: Border.all(
                                color: palette.surface,
                                width: 2,
                              ),
                            ),
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Column(
                        mainAxisSize: MainAxisSize.min,
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(
                            children: [
                              Expanded(
                                child: FuzzyHighlightText(
                                  name,
                                  query: searchQuery,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: TextStyle(
                                    color: palette.text,
                                    fontSize: 15,
                                    fontWeight: FontWeight.w700,
                                    height: 1.2,
                                  ),
                                ),
                              ),
                              if (pinned) ...[
                                const SizedBox(width: 4),
                                Icon(
                                  LucideIcons.pin,
                                  size: 13,
                                  color: palette.warning,
                                ),
                              ],
                            ],
                          ),
                          const SizedBox(height: 3),
                          FuzzyHighlightText(
                            details.isEmpty
                                ? terminal.ref.terminalId
                                : details.join(' · '),
                            query: searchQuery,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              color: palette.muted,
                              fontFamily: 'JetBrainsMonoNerd',
                              fontSize: 11,
                              height: 1.2,
                            ),
                          ),
                        ],
                      ),
                    ),
                    const SizedBox(width: 6),
                    if (outputQuiet != null)
                      Semantics(
                        container: true,
                        label: _terminalOutputActivitySemantics(
                          context,
                          outputQuiet,
                        ),
                        excludeSemantics: true,
                        child: Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 7,
                            vertical: 4,
                          ),
                          decoration: BoxDecoration(
                            color: _terminalOutputActivityColor(
                              palette,
                              outputTone,
                            ).withValues(alpha: dark ? 0.16 : 0.10),
                            borderRadius: BorderRadius.circular(8),
                          ),
                          child: Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              Icon(
                                LucideIcons.clock3,
                                size: 10,
                                color: _terminalOutputActivityColor(
                                  palette,
                                  outputTone,
                                ),
                              ),
                              const SizedBox(width: 3),
                              Text(
                                _terminalOutputActivityLabel(
                                  context,
                                  outputQuiet,
                                ),
                                maxLines: 1,
                                overflow: TextOverflow.clip,
                                style: TextStyle(
                                  color: _terminalOutputActivityColor(
                                    palette,
                                    outputTone,
                                  ),
                                  fontFamily: 'JetBrainsMonoNerd',
                                  fontSize: 10,
                                  fontWeight: FontWeight.w700,
                                  height: 1,
                                ),
                              ),
                            ],
                          ),
                        ),
                      ),
                    PopupMenuButton<_TerminalRowAction>(
                      tooltip: 'Terminal actions',
                      onSelected: onAction,
                      padding: EdgeInsets.zero,
                      constraints: const BoxConstraints(
                        minWidth: 36,
                        minHeight: 36,
                      ),
                      icon: Icon(
                        Icons.more_horiz_rounded,
                        size: 20,
                        color: palette.muted,
                      ),
                      itemBuilder: (context) => [
                        PopupMenuItem(
                          value: _TerminalRowAction.rename,
                          child: ListTile(
                            dense: true,
                            leading: const Icon(Icons.edit_rounded, size: 19),
                            title: Text(
                              anyttyText(context, en: 'Rename', zh: '重命名'),
                            ),
                          ),
                        ),
                        PopupMenuItem(
                          value: pinned
                              ? _TerminalRowAction.unpin
                              : _TerminalRowAction.pin,
                          child: ListTile(
                            dense: true,
                            leading: Icon(
                              pinned
                                  ? Icons.push_pin_outlined
                                  : Icons.push_pin_rounded,
                              size: 19,
                            ),
                            title: Text(
                              pinned
                                  ? anyttyText(
                                      context,
                                      en: 'Unpin',
                                      zh: '取消置顶',
                                    )
                                  : anyttyText(context, en: 'Pin', zh: '置顶'),
                            ),
                          ),
                        ),
                        if (pinned && canMoveUp)
                          PopupMenuItem(
                            value: _TerminalRowAction.moveUp,
                            child: ListTile(
                              dense: true,
                              leading: const Icon(
                                Icons.arrow_upward_rounded,
                                size: 19,
                              ),
                              title: Text(
                                anyttyText(
                                  context,
                                  en: 'Move pinned up',
                                  zh: '上移',
                                ),
                              ),
                            ),
                          ),
                        if (pinned && canMoveDown)
                          PopupMenuItem(
                            value: _TerminalRowAction.moveDown,
                            child: ListTile(
                              dense: true,
                              leading: const Icon(
                                Icons.arrow_downward_rounded,
                                size: 19,
                              ),
                              title: Text(
                                anyttyText(
                                  context,
                                  en: 'Move pinned down',
                                  zh: '下移',
                                ),
                              ),
                            ),
                          ),
                        if (terminal.state ==
                            TerminalState.TERMINAL_STATE_EXITED)
                          PopupMenuItem(
                            value: _TerminalRowAction.restart,
                            child: ListTile(
                              dense: true,
                              leading: const Icon(
                                Icons.restart_alt_rounded,
                                size: 19,
                              ),
                              title: Text(
                                anyttyText(context, en: 'Restart', zh: '重启'),
                              ),
                            ),
                          ),
                        if (terminal.state ==
                                TerminalState.TERMINAL_STATE_RUNNING ||
                            terminal.state ==
                                TerminalState.TERMINAL_STATE_CREATED)
                          PopupMenuItem(
                            value: _TerminalRowAction.end,
                            child: ListTile(
                              dense: true,
                              leading: const Icon(
                                Icons.stop_circle_outlined,
                                size: 19,
                              ),
                              title: Text(
                                anyttyText(
                                  context,
                                  en: 'End process',
                                  zh: '结束进程',
                                ),
                              ),
                            ),
                          ),
                        if (terminal.state ==
                            TerminalState.TERMINAL_STATE_EXITED)
                          PopupMenuItem(
                            value: _TerminalRowAction.remove,
                            child: ListTile(
                              dense: true,
                              leading: Icon(
                                Icons.delete_outline_rounded,
                                size: 19,
                                color: palette.danger,
                              ),
                              title: Text(
                                anyttyText(
                                  context,
                                  en: 'Delete record',
                                  zh: '删除记录',
                                ),
                                style: TextStyle(color: palette.danger),
                              ),
                            ),
                          ),
                      ],
                    ),
                  ],
                ),
                const SizedBox(height: 10),
                Padding(
                  padding: const EdgeInsets.only(right: 6),
                  child: TerminalResourceInlineSummary(
                    terminal: terminal,
                    onTap: () => showTerminalResourceDetails(context, terminal),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

final class _TerminalSelectionBar extends StatelessWidget {
  const _TerminalSelectionBar({
    required this.selectedCount,
    required this.totalCount,
    required this.canEnd,
    required this.canDelete,
    required this.busy,
    required this.onSelectAll,
    required this.onEnd,
    required this.onDelete,
    required this.onClose,
  });

  final int selectedCount;
  final int totalCount;
  final bool canEnd;
  final bool canDelete;
  final bool busy;
  final VoidCallback onSelectAll;
  final VoidCallback onEnd;
  final VoidCallback onDelete;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final allSelected = totalCount > 0 && selectedCount == totalCount;
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
      child: Container(
        height: 48,
        padding: const EdgeInsets.symmetric(horizontal: 6),
        decoration: anyttyCardDecoration(context, radius: 14),
        child: Row(
          children: [
            IconButton(
              tooltip: anyttyText(context, en: 'Close selection', zh: '关闭选择'),
              onPressed: busy ? null : onClose,
              icon: const Icon(Icons.close_rounded, size: 19),
            ),
            Expanded(
              child: Text(
                anyttyText(
                  context,
                  en: '$selectedCount selected',
                  zh: '已选择 $selectedCount 个',
                ),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  fontSize: 13,
                  fontWeight: FontWeight.w700,
                ),
              ),
            ),
            IconButton(
              tooltip: allSelected
                  ? anyttyText(context, en: 'Clear selection', zh: '清除选择')
                  : anyttyText(context, en: 'Select all', zh: '全选'),
              onPressed: busy ? null : onSelectAll,
              icon: Icon(
                allSelected
                    ? Icons.indeterminate_check_box_outlined
                    : Icons.select_all_rounded,
                size: 20,
              ),
            ),
            IconButton(
              tooltip: anyttyText(context, en: 'End processes', zh: '结束进程'),
              onPressed: busy || !canEnd ? null : onEnd,
              icon: const Icon(Icons.stop_circle_outlined, size: 20),
            ),
            IconButton(
              tooltip: anyttyText(context, en: 'Delete records', zh: '删除记录'),
              onPressed: busy || !canDelete ? null : onDelete,
              color: palette.danger,
              icon: const Icon(Icons.delete_outline_rounded, size: 20),
            ),
          ],
        ),
      ),
    );
  }
}

final class _TerminalSearchField extends StatelessWidget {
  const _TerminalSearchField({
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
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16),
      child: SizedBox(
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
            key: const ValueKey('terminal-list-search-field'),
            controller: controller,
            focusNode: focusNode,
            textInputAction: TextInputAction.search,
            decoration: InputDecoration(
              hintText: anyttyText(context, en: 'Search terminals', zh: '搜索终端'),
              prefixIcon: Icon(
                Icons.search_rounded,
                color: palette.muted,
                size: 18,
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
                    tooltip: anyttyText(
                      context,
                      en: 'Close search',
                      zh: '关闭搜索',
                    ),
                    onPressed: onClose,
                    icon: const Icon(Icons.close_rounded, size: 17),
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
      ),
    );
  }
}

final class _TerminalFilterBar extends StatelessWidget {
  const _TerminalFilterBar({
    required this.status,
    required this.runningCount,
    required this.exitedCount,
    required this.totalCount,
    required this.selectedTagCount,
    required this.tagsAvailable,
    required this.onStatusChanged,
    required this.onTags,
    required this.onSearch,
  });

  final TerminalStatusFilter status;
  final int runningCount;
  final int exitedCount;
  final int totalCount;
  final int selectedTagCount;
  final bool tagsAvailable;
  final ValueChanged<TerminalStatusFilter> onStatusChanged;
  final VoidCallback onTags;
  final VoidCallback onSearch;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final dark = Theme.of(context).brightness == Brightness.dark;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16),
      child: SizedBox(
        height: 54,
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Expanded(
              child: Container(
                padding: const EdgeInsets.all(3),
                decoration: BoxDecoration(
                  color: dark
                      ? palette.surface
                      : const Color(0xFFE9EEF5),
                  borderRadius: BorderRadius.circular(13),
                  border: dark ? Border.all(color: palette.border) : null,
                ),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    _TerminalFilterOption(
                      label: anyttyText(context, en: 'Running', zh: '运行中'),
                      count: runningCount,
                      selected: status == TerminalStatusFilter.running,
                      onPressed: () =>
                          onStatusChanged(TerminalStatusFilter.running),
                    ),
                    const SizedBox(width: 3),
                    _TerminalFilterOption(
                      label: anyttyText(context, en: 'Exited', zh: '已退出'),
                      count: exitedCount,
                      selected: status == TerminalStatusFilter.exited,
                      onPressed: () =>
                          onStatusChanged(TerminalStatusFilter.exited),
                    ),
                    const SizedBox(width: 3),
                    _TerminalFilterOption(
                      label: anyttyText(context, en: 'All', zh: '全部'),
                      count: totalCount,
                      selected: status == TerminalStatusFilter.all,
                      onPressed: () =>
                          onStatusChanged(TerminalStatusFilter.all),
                    ),
                  ],
                ),
              ),
            ),
            if (tagsAvailable) ...[
              const SizedBox(width: 8),
              Semantics(
                button: true,
                selected: selectedTagCount > 0,
                label: anyttyText(
                  context,
                  en: selectedTagCount == 0
                      ? 'Filter by tags'
                      : 'Filter by tags, $selectedTagCount selected',
                  zh: selectedTagCount == 0
                      ? '按标签筛选'
                      : '按标签筛选，已选 $selectedTagCount 个',
                ),
                child: Container(
                  decoration: selectedTagCount > 0
                      ? BoxDecoration(
                          color: palette.accent,
                          borderRadius: BorderRadius.circular(13),
                        )
                      : anyttyCardDecoration(context, radius: 13),
                  child: Material(
                    color: Colors.transparent,
                    borderRadius: BorderRadius.circular(13),
                    child: InkWell(
                      borderRadius: BorderRadius.circular(13),
                      onTap: onTags,
                      child: SizedBox(
                        width: 48,
                        height: 52,
                        child: Icon(
                          LucideIcons.listFilter,
                          size: 19,
                          color: selectedTagCount > 0
                              ? palette.accentText
                              : palette.muted,
                        ),
                      ),
                    ),
                  ),
                ),
              ),
            ],
            const SizedBox(width: 8),
            Container(
              decoration: anyttyCardDecoration(context, radius: 13),
              child: Material(
                color: Colors.transparent,
                borderRadius: BorderRadius.circular(13),
                child: SizedBox(
                  width: 48,
                  height: 52,
                  child: IconButton(
                    tooltip: anyttyText(
                      context,
                      en: 'Search terminals',
                      zh: '搜索终端',
                    ),
                    padding: EdgeInsets.zero,
                    onPressed: onSearch,
                    icon: Icon(
                      Icons.search_rounded,
                      size: 20,
                      color: palette.muted,
                    ),
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

final class _TerminalFilterOption extends StatelessWidget {
  const _TerminalFilterOption({
    required this.label,
    required this.selected,
    required this.onPressed,
    this.count,
  });

  final String label;
  final int? count;
  final bool selected;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final dark = Theme.of(context).brightness == Brightness.dark;
    return Expanded(
      child: Semantics(
        button: true,
        selected: selected,
        enabled: true,
        label: count == null ? label : '$label, $count terminals',
        onTap: onPressed,
        excludeSemantics: true,
        child: Container(
          decoration: selected
              ? BoxDecoration(
                  color: dark ? palette.surfaceRaised : palette.surface,
                  borderRadius: BorderRadius.circular(10),
                  border: dark ? Border.all(color: palette.border) : null,
                  boxShadow: dark
                      ? null
                      : const [
                          BoxShadow(
                            color: Color(0x0E0F172A),
                            blurRadius: 6,
                            offset: Offset(0, 2),
                          ),
                        ],
                )
              : null,
          child: Material(
            color: Colors.transparent,
            borderRadius: BorderRadius.circular(10),
            child: InkWell(
              borderRadius: BorderRadius.circular(10),
              onTap: () {
                HapticFeedback.selectionClick();
                onPressed();
              },
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 4),
                child: Center(
                  child: FittedBox(
                    fit: BoxFit.scaleDown,
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      mainAxisAlignment: MainAxisAlignment.center,
                      children: [
                        Text(
                          label,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: selected ? palette.text : palette.muted,
                            fontSize: 12.5,
                            fontWeight: selected
                                ? FontWeight.w700
                                : FontWeight.w500,
                          ),
                        ),
                        if (count != null) ...[
                          const SizedBox(width: 4),
                          Text(
                            '$count',
                            style: TextStyle(
                              color: selected ? palette.accent : palette.faint,
                              fontSize: 11.5,
                              fontWeight: FontWeight.w700,
                              fontFeatures: const [
                                FontFeature.tabularFigures(),
                              ],
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

final class _TerminalTagFilterSheet extends StatefulWidget {
  const _TerminalTagFilterSheet({
    required this.options,
    required this.selected,
    required this.totalCount,
    required this.resultCount,
    required this.onChanged,
  });

  final List<TerminalTagOption> options;
  final Set<String> selected;
  final int totalCount;
  final int Function(Set<String> selected) resultCount;
  final ValueChanged<Set<String>> onChanged;

  @override
  State<_TerminalTagFilterSheet> createState() =>
      _TerminalTagFilterSheetState();
}

final class _TerminalTagFilterSheetState
    extends State<_TerminalTagFilterSheet> {
  late Set<String> _selected;

  @override
  void initState() {
    super.initState();
    _selected = {...widget.selected};
  }

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final shown = widget.resultCount(_selected);
    return SafeArea(
      top: false,
      child: ConstrainedBox(
        constraints: BoxConstraints(
          maxHeight: MediaQuery.sizeOf(context).height * 0.85,
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            SizedBox(
              height: 64,
              child: Stack(
                children: [
                  Positioned(
                    top: 8,
                    left: 0,
                    right: 0,
                    child: Center(
                      child: Container(
                        width: 48,
                        height: 4,
                        decoration: BoxDecoration(
                          color: palette.borderStrong,
                          borderRadius: BorderRadius.circular(2),
                        ),
                      ),
                    ),
                  ),
                  const Positioned(
                    left: 20,
                    top: 27,
                    child: Text(
                      'Terminal tags',
                      style: TextStyle(
                        fontSize: 17,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ),
                  Positioned(
                    right: 4,
                    top: 16,
                    child: IconButton(
                      tooltip: 'Close terminal tags',
                      onPressed: () => Navigator.pop(context),
                      icon: const Icon(Icons.close_rounded, size: 20),
                    ),
                  ),
                ],
              ),
            ),
            const Divider(height: 1),
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 12, 16, 4),
              child: Row(
                children: [
                  Expanded(
                    child: Text(
                      'Showing $shown of ${widget.totalCount} terminals',
                      style: TextStyle(
                        color: palette.muted,
                        fontSize: 12,
                        fontFeatures: const [FontFeature.tabularFigures()],
                      ),
                    ),
                  ),
                  if (_selected.isNotEmpty)
                    TextButton(
                      onPressed: _clear,
                      style: TextButton.styleFrom(
                        minimumSize: const Size(0, 48),
                        padding: const EdgeInsets.symmetric(horizontal: 8),
                      ),
                      child: const Text(
                        'Reset tags',
                        style: TextStyle(
                          fontSize: 12,
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                    ),
                ],
              ),
            ),
            Flexible(
              child: ListView.separated(
                shrinkWrap: true,
                padding: const EdgeInsets.symmetric(horizontal: 16),
                itemCount: widget.options.length,
                separatorBuilder: (_, _) =>
                    Divider(height: 1, color: palette.border),
                itemBuilder: (context, index) {
                  final option = widget.options[index];
                  final checked = _selected.contains(option.id);
                  return Semantics(
                    button: true,
                    checked: checked,
                    child: InkWell(
                      onTap: () => _toggle(option.id),
                      child: ConstrainedBox(
                        constraints: const BoxConstraints(minHeight: 48),
                        child: Row(
                          children: [
                            Icon(
                              Icons.tag_rounded,
                              size: 16,
                              color: palette.muted,
                            ),
                            const SizedBox(width: 12),
                            Expanded(
                              child: Text(
                                option.label,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: const TextStyle(
                                  fontSize: 14,
                                  fontWeight: FontWeight.w500,
                                ),
                              ),
                            ),
                            const SizedBox(width: 12),
                            Text(
                              option.count.toString(),
                              style: TextStyle(
                                color: palette.muted,
                                fontSize: 12,
                                fontFeatures: const [
                                  FontFeature.tabularFigures(),
                                ],
                              ),
                            ),
                            const SizedBox(width: 12),
                            Container(
                              width: 20,
                              height: 20,
                              decoration: BoxDecoration(
                                color: checked
                                    ? palette.accent
                                    : Colors.transparent,
                                border: Border.all(
                                  color: checked
                                      ? palette.accent
                                      : palette.borderStrong,
                                ),
                                borderRadius: BorderRadius.circular(4),
                              ),
                              child: checked
                                  ? Icon(
                                      Icons.check_rounded,
                                      size: 14,
                                      color: palette.accentText,
                                    )
                                  : null,
                            ),
                          ],
                        ),
                      ),
                    ),
                  );
                },
              ),
            ),
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 8, 16, 16),
              child: SizedBox(
                height: 48,
                width: double.infinity,
                child: FilledButton.icon(
                  onPressed: () => Navigator.pop(context),
                  icon: const Icon(Icons.filter_list_rounded, size: 17),
                  label: Text(
                    'Show $shown ${shown == 1 ? 'terminal' : 'terminals'}',
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  void _toggle(String id) {
    setState(() {
      if (!_selected.add(id)) _selected.remove(id);
    });
    widget.onChanged(Set.unmodifiable(_selected));
  }

  void _clear() {
    setState(_selected.clear);
    widget.onChanged(const {});
  }
}

String _terminalDisplayName(TerminalInfo terminal) {
  if (terminal.name.trim().isNotEmpty) return terminal.name.trim();
  if (terminal.foregroundProcess.trim().isNotEmpty) {
    return terminal.foregroundProcess.trim();
  }
  if (terminal.command.isNotEmpty && terminal.command.first.trim().isNotEmpty) {
    return terminal.command.first.trim();
  }
  return terminal.ref.terminalId;
}

Color _terminalStateColor(BuildContext context, TerminalState state) {
  final palette = AnyttyPalette.of(context);
  return switch (state) {
    TerminalState.TERMINAL_STATE_CREATED => palette.warning,
    TerminalState.TERMINAL_STATE_RUNNING => palette.success,
    TerminalState.TERMINAL_STATE_EXITED => palette.muted,
    TerminalState.TERMINAL_STATE_REMOVED => palette.danger,
    _ => palette.muted,
  };
}

String _terminalOutputActivityLabel(BuildContext context, Duration quiet) {
  if (quiet < const Duration(seconds: 5)) {
    return anyttyText(context, en: 'now', zh: '刚刚');
  }
  if (quiet < const Duration(minutes: 1)) {
    final seconds = quiet.inSeconds;
    return anyttyText(
      context,
      en: _terminalOutputCompactDuration(seconds, 's'),
      zh: '$seconds秒',
    );
  }
  if (quiet < const Duration(hours: 1)) {
    final minutes = quiet.inMinutes;
    return anyttyText(
      context,
      en: _terminalOutputCompactDuration(minutes, 'm'),
      zh: '$minutes分',
    );
  }
  final hours = quiet.inHours;
  return anyttyText(
    context,
    en: _terminalOutputCompactDuration(hours, 'h'),
    zh: '$hours时',
  );
}

String _terminalOutputCompactDuration(int value, String unit) => '$value$unit';

String _terminalOutputActivitySemantics(BuildContext context, Duration quiet) {
  if (quiet < const Duration(seconds: 5)) {
    return anyttyText(context, en: 'Last output just now', zh: '最近刚有输出');
  }
  if (quiet < const Duration(minutes: 1)) {
    final seconds = quiet.inSeconds;
    return anyttyText(
      context,
      en: 'Last output $seconds seconds ago',
      zh: '最近输出于 $seconds 秒前',
    );
  }
  if (quiet < const Duration(hours: 1)) {
    final minutes = quiet.inMinutes;
    return anyttyText(
      context,
      en: 'Last output $minutes minutes ago',
      zh: '最近输出于 $minutes 分钟前',
    );
  }
  final hours = quiet.inHours;
  return anyttyText(
    context,
    en: 'Last output $hours hours ago',
    zh: '最近输出于 $hours 小时前',
  );
}

Color _terminalOutputActivityColor(
  AnyttyPalette palette,
  TerminalOutputActivityTone tone,
) {
  return switch (tone) {
    TerminalOutputActivityTone.fresh ||
    TerminalOutputActivityTone.recent => palette.accent,
    TerminalOutputActivityTone.idle ||
    TerminalOutputActivityTone.stale => palette.muted,
    TerminalOutputActivityTone.none => palette.faint,
  };
}
