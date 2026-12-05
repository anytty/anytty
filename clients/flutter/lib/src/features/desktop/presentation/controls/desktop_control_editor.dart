import 'package:flutter/material.dart';

import '../../../../app/anytty_localizations.dart';
import '../../../../app/anytty_theme.dart';
import 'desktop_control_config.dart';

const _commonKeys = <int>[
  0x04,
  0x05,
  0x06,
  0x07,
  0x08,
  0x09,
  0x0a,
  0x0b,
  0x0c,
  0x0d,
  0x0e,
  0x0f,
  0x10,
  0x11,
  0x12,
  0x13,
  0x14,
  0x15,
  0x16,
  0x17,
  0x18,
  0x19,
  0x1a,
  0x1b,
  0x1c,
  0x1d,
  0x28,
  0x29,
  0x2a,
  0x2b,
  0x2c,
  0x2d,
  0x2e,
  0x2f,
  0x33,
  0x34,
  0x35,
  0x36,
  0x37,
  0x38,
  0x4f,
  0x50,
  0x51,
  0x52,
  0x3a,
  0x3b,
  0x3c,
  0x3d,
  0x3e,
  0x3f,
  0x40,
  0x41,
  0x42,
  0x43,
  0x44,
  0x45,
];

/// Full-screen editor for joystick directions and virtual buttons.
final class DesktopControlEditor extends StatefulWidget {
  const DesktopControlEditor({
    super.key,
    required this.config,
    required this.onChanged,
    required this.onClose,
  });

  final DesktopControlConfig config;
  final ValueChanged<DesktopControlConfig> onChanged;
  final VoidCallback onClose;

  @override
  State<DesktopControlEditor> createState() => _DesktopControlEditorState();
}

final class _DesktopControlEditorState extends State<DesktopControlEditor> {
  late DesktopControlConfig _config = widget.config;

  void _update(DesktopControlConfig value) {
    setState(() => _config = value);
    widget.onChanged(value);
  }

  Future<void> _editJoystick(String direction) async {
    final current = switch (direction) {
      'up' => _config.joystick.up,
      'down' => _config.joystick.down,
      'left' => _config.joystick.left,
      _ => _config.joystick.right,
    };
    final action = await _showActionDialog(
      context,
      title: anyttyText(context, en: 'Joystick $direction', zh: '摇杆$direction'),
      initial: current,
      keysOnly: true,
    );
    if (action == null) return;
    _update(
      _config.copyWith(
        joystick: _config.joystick.copyWith(
          up: direction == 'up' ? action : null,
          down: direction == 'down' ? action : null,
          left: direction == 'left' ? action : null,
          right: direction == 'right' ? action : null,
        ),
      ),
    );
  }

  Future<void> _editButton(DesktopControlButton button) async {
    final result = await showDialog<_ButtonEditResult>(
      context: context,
      builder: (context) => _ButtonEditorDialog(button: button),
    );
    if (result == null) return;
    _update(
      _config.withButton(
        button.copyWith(
          label: result.label,
          action: result.action,
          width: result.width,
          height: result.height,
          shape: result.shape,
        ),
      ),
    );
  }

  Future<void> _addButton() async {
    final index = _config.buttons.length + 1;
    final button = DesktopControlButton(
      id: 'custom_${DateTime.now().microsecondsSinceEpoch}',
      label: 'B$index',
      action: const DesktopControlAction.key(0x2c),
      position: Offset(
        (0.55 + (index % 3) * 0.12).clamp(0.04, 0.96),
        (0.45 + (index % 4) * 0.11).clamp(0.04, 0.96),
      ),
    );
    final result = await showDialog<_ButtonEditResult>(
      context: context,
      builder: (context) => _ButtonEditorDialog(button: button),
    );
    if (result == null) return;
    _update(
      _config.addButton(
        button.copyWith(
          label: result.label,
          action: result.action,
          width: result.width,
          height: result.height,
          shape: result.shape,
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    return Material(
      color: palette.background,
      child: SafeArea(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(18, 10, 10, 8),
              child: Row(
                children: [
                  Expanded(
                    child: Text(
                      anyttyText(context, en: 'Bindings & layout', zh: '按键与布局'),
                      style: TextStyle(
                        color: palette.text,
                        fontSize: 18,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ),
                  TextButton(
                    onPressed: widget.onClose,
                    child: Text(anyttyText(context, en: 'Done', zh: '完成')),
                  ),
                ],
              ),
            ),
            Expanded(
              child: ListView(
                padding: const EdgeInsets.fromLTRB(18, 4, 18, 28),
                children: [
                  _label(context, 'Preset / 预设'),
                  Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: [
                      for (final preset in const ['custom', 'xbox', 'ps5'])
                        ChoiceChip(
                          key: ValueKey('desktop-editor-preset-$preset'),
                          label: Text(switch (preset) {
                            'xbox' => 'Xbox',
                            'ps5' => 'PS5',
                            _ => anyttyText(context, en: 'Custom', zh: '自定义'),
                          }),
                          selected: _config.preset == preset,
                          onSelected: (_) => _update(
                            desktopControlPreset(preset, base: _config),
                          ),
                        ),
                    ],
                  ),
                  const SizedBox(height: 18),
                  _label(context, 'Stick / 摇杆'),
                  for (final direction in const ['up', 'down', 'left', 'right'])
                    _ActionRow(
                      label: anyttyText(
                        context,
                        en: direction,
                        zh: switch (direction) {
                          'up' => '上',
                          'down' => '下',
                          'left' => '左',
                          _ => '右',
                        },
                      ),
                      action: switch (direction) {
                        'up' => _config.joystick.up,
                        'down' => _config.joystick.down,
                        'left' => _config.joystick.left,
                        _ => _config.joystick.right,
                      },
                      onTap: () => _editJoystick(direction),
                    ),
                  const SizedBox(height: 18),
                  Row(
                    children: [
                      Expanded(child: _label(context, 'Buttons / 按键')),
                      TextButton.icon(
                        key: const ValueKey('desktop-editor-add-button'),
                        onPressed: _addButton,
                        icon: const Icon(Icons.add_rounded, size: 17),
                        label: Text(anyttyText(context, en: 'Add', zh: '添加')),
                      ),
                    ],
                  ),
                  for (final button in _config.buttons)
                    _ActionRow(
                      key: ValueKey('desktop-editor-button-${button.id}'),
                      label: button.label,
                      action: button.action,
                      onTap: () => _editButton(button),
                      onDelete: () => _update(_config.removeButton(button.id)),
                    ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _label(BuildContext context, String text) => Padding(
    padding: const EdgeInsets.only(bottom: 7),
    child: Text(
      text,
      style: TextStyle(
        color: AnyttyPalette.of(context).text,
        fontSize: 13,
        fontWeight: FontWeight.w700,
      ),
    ),
  );
}

final class _ActionRow extends StatelessWidget {
  const _ActionRow({
    super.key,
    required this.label,
    required this.action,
    required this.onTap,
    this.onDelete,
  });

  final String label;
  final DesktopControlAction action;
  final VoidCallback onTap;
  final VoidCallback? onDelete;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    return Card(
      color: palette.surfaceRaised,
      margin: const EdgeInsets.only(bottom: 7),
      child: ListTile(
        onTap: onTap,
        dense: true,
        title: Text(
          label,
          style: TextStyle(color: palette.text, fontWeight: FontWeight.w700),
        ),
        subtitle: Text(
          action.summary,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(
            color: palette.muted,
            fontFamily: 'JetBrainsMonoNerd',
            fontSize: 11,
          ),
        ),
        trailing: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(Icons.edit_outlined, size: 17, color: palette.muted),
            if (onDelete != null) ...[
              const SizedBox(width: 4),
              IconButton(
                onPressed: onDelete,
                icon: Icon(
                  Icons.delete_outline,
                  size: 18,
                  color: palette.danger,
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

final class _ButtonEditResult {
  const _ButtonEditResult(
    this.label,
    this.action, {
    required this.width,
    required this.height,
    required this.shape,
  });

  final String label;
  final DesktopControlAction action;
  final double width;
  final double height;
  final DesktopControlShape shape;
}

final class _ButtonEditorDialog extends StatefulWidget {
  const _ButtonEditorDialog({required this.button});

  final DesktopControlButton button;

  @override
  State<_ButtonEditorDialog> createState() => _ButtonEditorDialogState();
}

final class _ButtonEditorDialogState extends State<_ButtonEditorDialog> {
  late final TextEditingController _label = TextEditingController(
    text: widget.button.label,
  );
  late DesktopControlAction _action = widget.button.action;
  late double _width = widget.button.width;
  late double _height = widget.button.height;
  late DesktopControlShape _shape = widget.button.shape;

  @override
  void dispose() {
    _label.dispose();
    super.dispose();
  }

  Future<void> _editAction() async {
    final action = await _showActionDialog(
      context,
      title: anyttyText(context, en: 'Button action', zh: '按键动作'),
      initial: _action,
    );
    if (action != null) setState(() => _action = action);
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: Text(anyttyText(context, en: 'Edit button', zh: '编辑按键')),
    content: Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        TextField(
          controller: _label,
          decoration: InputDecoration(
            labelText: anyttyText(context, en: 'Label', zh: '名称'),
          ),
        ),
        const SizedBox(height: 12),
        OutlinedButton(
          onPressed: _editAction,
          child: Text(
            '${anyttyText(context, en: 'Action', zh: '动作')}: ${_action.summary}',
          ),
        ),
        const SizedBox(height: 12),
        Text(
          anyttyText(context, en: 'Width', zh: '宽度'),
          style: const TextStyle(fontSize: 11),
        ),
        Slider(
          min: 28,
          max: 220,
          value: _width,
          onChanged: (value) => setState(() => _width = value),
        ),
        Text(
          anyttyText(context, en: 'Height', zh: '高度'),
          style: const TextStyle(fontSize: 11),
        ),
        Slider(
          min: 28,
          max: 220,
          value: _height,
          onChanged: (value) => setState(() => _height = value),
        ),
        DropdownButton<DesktopControlShape>(
          isExpanded: true,
          value: _shape,
          items: const [
            DropdownMenuItem(
              value: DesktopControlShape.circle,
              child: Text('Circle'),
            ),
            DropdownMenuItem(
              value: DesktopControlShape.roundedRect,
              child: Text('Rounded rectangle'),
            ),
            DropdownMenuItem(
              value: DesktopControlShape.rect,
              child: Text('Rectangle'),
            ),
          ],
          onChanged: (value) {
            if (value != null) setState(() => _shape = value);
          },
        ),
      ],
    ),
    actions: [
      TextButton(
        onPressed: () => Navigator.of(context).pop(),
        child: Text(anyttyText(context, en: 'Cancel', zh: '取消')),
      ),
      FilledButton(
        onPressed: () => Navigator.of(context).pop(
          _ButtonEditResult(
            _label.text.trim().isEmpty ? '?' : _label.text.trim(),
            _action,
            width: _width,
            height: _height,
            shape: _shape,
          ),
        ),
        child: Text(anyttyText(context, en: 'Save', zh: '保存')),
      ),
    ],
  );
}

Future<DesktopControlAction?> _showActionDialog(
  BuildContext context, {
  required String title,
  required DesktopControlAction initial,
  bool keysOnly = false,
}) => showDialog<DesktopControlAction>(
  context: context,
  builder: (context) =>
      _ActionDialog(title: title, initial: initial, keysOnly: keysOnly),
);

final class _ActionDialog extends StatefulWidget {
  const _ActionDialog({
    required this.title,
    required this.initial,
    this.keysOnly = false,
  });

  final String title;
  final DesktopControlAction initial;
  final bool keysOnly;

  @override
  State<_ActionDialog> createState() => _ActionDialogState();
}

final class _ActionDialogState extends State<_ActionDialog> {
  late DesktopControlActionKind _kind = widget.keysOnly
      ? DesktopControlActionKind.key
      : widget.initial.kind;
  late final TextEditingController _key = TextEditingController(
    text: widget.initial.isKey
        ? '0x${widget.initial.keyCode.toRadixString(16)}'
        : '0x2c',
  );
  late final TextEditingController _text = TextEditingController(
    text: widget.initial.isText ? widget.initial.text : '',
  );
  late final TextEditingController _macro = TextEditingController(
    text: widget.initial.isMacro
        ? widget.initial.macroKeys
              .map((key) => '0x${key.toRadixString(16)}')
              .join(', ')
        : '',
  );
  final Set<int> _modifiers = <int>{};

  @override
  void initState() {
    super.initState();
    _modifiers.addAll(widget.initial.modifiers);
  }

  @override
  void dispose() {
    _key.dispose();
    _text.dispose();
    _macro.dispose();
    super.dispose();
  }

  int? _parse(String value) {
    final trimmed = value.trim();
    if (trimmed.isEmpty) return null;
    final lower = trimmed.toLowerCase();
    if (lower.startsWith('0x')) {
      return int.tryParse(lower.substring(2), radix: 16);
    }
    return int.tryParse(trimmed);
  }

  DesktopControlAction? _buildAction() {
    switch (_kind) {
      case DesktopControlActionKind.key:
        final code = _parse(_key.text);
        return code == null
            ? null
            : DesktopControlAction.key(code, modifiers: _modifiers.toList());
      case DesktopControlActionKind.text:
        return _text.text.isEmpty
            ? null
            : DesktopControlAction.text(_text.text);
      case DesktopControlActionKind.macro:
        final keys = _macro.text
            .split(',')
            .map(_parse)
            .whereType<int>()
            .toList();
        return keys.isEmpty ? null : DesktopControlAction.macro(keys);
    }
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: Text(widget.title),
    content: SingleChildScrollView(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (!widget.keysOnly) ...[
            SegmentedButton<DesktopControlActionKind>(
              segments: [
                ButtonSegment(
                  value: DesktopControlActionKind.key,
                  label: Text(anyttyText(context, en: 'Key', zh: '按键')),
                ),
                ButtonSegment(
                  value: DesktopControlActionKind.text,
                  label: Text(anyttyText(context, en: 'Text', zh: '文本')),
                ),
                ButtonSegment(
                  value: DesktopControlActionKind.macro,
                  label: Text(anyttyText(context, en: 'Macro', zh: '宏')),
                ),
              ],
              selected: {_kind},
              onSelectionChanged: (value) =>
                  setState(() => _kind = value.first),
            ),
            const SizedBox(height: 12),
          ],
          if (_kind == DesktopControlActionKind.key) ...[
            DropdownButtonFormField<int>(
              initialValue: _commonKeys.contains(_parse(_key.text))
                  ? _parse(_key.text)
                  : null,
              decoration: InputDecoration(
                labelText: anyttyText(context, en: 'Common keys', zh: '常用按键'),
              ),
              items: [
                for (final code in _commonKeys)
                  DropdownMenuItem(
                    value: code,
                    child: Text(desktopHidKeyName(code)),
                  ),
              ],
              onChanged: (value) {
                if (value != null) {
                  _key.text = '0x${value.toRadixString(16)}';
                }
              },
            ),
            const SizedBox(height: 8),
            TextField(
              controller: _key,
              decoration: InputDecoration(
                labelText: anyttyText(
                  context,
                  en: 'HID key code (hex)',
                  zh: 'HID 键码（十六进制）',
                ),
              ),
            ),
            const SizedBox(height: 8),
            Wrap(
              spacing: 6,
              children: [
                for (final item in const [
                  (0xe0, 'Ctrl'),
                  (0xe1, 'Shift'),
                  (0xe2, 'Alt'),
                  (0xe3, 'Meta'),
                ])
                  FilterChip(
                    label: Text(item.$2),
                    selected: _modifiers.contains(item.$1),
                    onSelected: (selected) => setState(() {
                      if (selected) {
                        _modifiers.add(item.$1);
                      } else {
                        _modifiers.remove(item.$1);
                      }
                    }),
                  ),
              ],
            ),
          ] else if (_kind == DesktopControlActionKind.text)
            TextField(
              controller: _text,
              minLines: 1,
              maxLines: 4,
              decoration: InputDecoration(
                labelText: anyttyText(context, en: 'Text to send', zh: '发送的文本'),
              ),
            )
          else
            TextField(
              controller: _macro,
              decoration: InputDecoration(
                labelText: anyttyText(
                  context,
                  en: 'Key sequence (comma separated, hex)',
                  zh: '按键序列（逗号分隔，十六进制）',
                ),
              ),
            ),
        ],
      ),
    ),
    actions: [
      TextButton(
        onPressed: () => Navigator.of(context).pop(),
        child: Text(anyttyText(context, en: 'Cancel', zh: '取消')),
      ),
      FilledButton(
        onPressed: () {
          final action = _buildAction();
          if (action != null) Navigator.of(context).pop(action);
        },
        child: Text(anyttyText(context, en: 'OK', zh: '确定')),
      ),
    ],
  );
}

/// Quick binding sheet opened directly from a control long-press / edit tap.
///
/// This avoids a trip through Settings for the common "bind this button to a
/// key" workflow. Advanced text/macro actions still open the full action dialog.
Future<DesktopControlAction?> showDesktopQuickBinding(
  BuildContext context, {
  required String title,
  required DesktopControlAction initial,
}) => showModalBottomSheet<DesktopControlAction>(
  context: context,
  useSafeArea: true,
  isScrollControlled: true,
  builder: (context) => _QuickBindingSheet(title: title, initial: initial),
);

const _quickKeys = <(int, String)>[
  (0x1a, 'W'),
  (0x04, 'A'),
  (0x16, 'S'),
  (0x07, 'D'),
  (0x52, '↑'),
  (0x51, '↓'),
  (0x50, '←'),
  (0x4f, '→'),
  (0x0b, 'H'),
  (0x0d, 'J'),
  (0x0e, 'K'),
  (0x0f, 'L'),
  (0x28, 'Enter'),
  (0x29, 'Esc'),
  (0x2c, 'Space'),
  (0x2b, 'Tab'),
  (0xe1, 'Shift'),
  (0xe0, 'Ctrl'),
  (0xe2, 'Alt'),
  (0x14, 'Q'),
  (0x08, 'E'),
  (0x1d, 'Z'),
  (0x06, 'C'),
  (0x19, 'V'),
];

final class _QuickBindingSheet extends StatelessWidget {
  const _QuickBindingSheet({required this.title, required this.initial});

  final String title;
  final DesktopControlAction initial;

  Future<void> _advanced(BuildContext context) async {
    final action = await showDesktopActionDialog(
      context,
      title: title,
      initial: initial,
    );
    if (action != null && context.mounted) {
      Navigator.of(context).pop(action);
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(18, 16, 18, 20),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    title,
                    style: TextStyle(
                      color: palette.text,
                      fontSize: 16,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ),
                Text(
                  initial.summary,
                  style: TextStyle(
                    color: palette.accent,
                    fontFamily: 'JetBrainsMonoNerd',
                    fontSize: 11,
                  ),
                ),
              ],
            ),
            const SizedBox(height: 12),
            Text(
              anyttyText(
                context,
                en: 'Tap a key to bind immediately',
                zh: '点击下面的按键立即绑定',
              ),
              style: TextStyle(color: palette.muted, fontSize: 12),
            ),
            const SizedBox(height: 10),
            Wrap(
              spacing: 7,
              runSpacing: 7,
              children: [
                for (final entry in _quickKeys)
                  ActionChip(
                    key: ValueKey('desktop-quick-bind-${entry.$1}'),
                    label: Text(entry.$2),
                    onPressed: () =>
                        Navigator.of(context)
                            .pop(DesktopControlAction.key(entry.$1)),
                  ),
              ],
            ),
            const SizedBox(height: 10),
            OutlinedButton.icon(
              key: const ValueKey('desktop-quick-bind-advanced'),
              onPressed: () => _advanced(context),
              icon: const Icon(Icons.more_horiz_rounded, size: 18),
              label: Text(
                anyttyText(
                  context,
                  en: 'Text / macro / modifiers',
                  zh: '文本 / 宏 / 组合键',
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// Public advanced action dialog used by the quick binder and editor.
Future<DesktopControlAction?> showDesktopActionDialog(
  BuildContext context, {
  required String title,
  required DesktopControlAction initial,
  bool keysOnly = false,
}) => _showActionDialog(
  context,
  title: title,
  initial: initial,
  keysOnly: keysOnly,
);
