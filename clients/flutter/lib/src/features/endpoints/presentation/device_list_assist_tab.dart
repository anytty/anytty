part of 'device_list_screen.dart';

final RegExp _plainAssistCodePattern = RegExp(r'^[A-Z0-9]{4}-[A-Z0-9]{4}$');

final class _AssistHubTab extends ConsumerStatefulWidget {
  const _AssistHubTab({required this.onScanQr, required this.onDevicePaired});

  final VoidCallback onScanQr;
  final VoidCallback onDevicePaired;

  @override
  ConsumerState<_AssistHubTab> createState() => _AssistHubTabState();
}

final class _AssistHubTabState extends ConsumerState<_AssistHubTab> {
  final _codeController = TextEditingController();
  bool _submitting = false;
  String? _error;

  @override
  void dispose() {
    _codeController.dispose();
    super.dispose();
  }

  Future<void> _pasteFromClipboard() async {
    final data = await Clipboard.getData(Clipboard.kTextPlain);
    final text = data?.text?.trim() ?? '';
    if (!mounted) return;
    if (text.isEmpty) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            anyttyText(context, en: 'Clipboard is empty', zh: '剪贴板为空'),
          ),
        ),
      );
      return;
    }
    setState(() {
      _codeController.text = text;
      _error = null;
    });
  }

  Future<void> _submit() async {
    if (_submitting) return;
    final raw = _codeController.text.trim();
    if (raw.isEmpty) {
      setState(() {
        _error = anyttyText(
          context,
          en: 'Enter an assist code or pairing payload.',
          zh: '请输入协助码或配对码。',
        );
      });
      return;
    }
    FocusManager.instance.primaryFocus?.unfocus();
    final container = ProviderScope.containerOf(context, listen: false);
    setState(() {
      _submitting = true;
      _error = null;
    });
    try {
      var accountStatus = container
          .read(cloudAccountStatusProvider)
          .valueOrNull;
      if (accountStatus == null) {
        try {
          accountStatus = await container.read(
            cloudAccountStatusProvider.future,
          );
        } catch (_) {
          accountStatus = null;
        }
      }
      if (!mounted) return;
      final activeOrigin = resolveActiveCloudOrigin(accountStatus);
      final parsedQrCode = parseCloudDeviceLoginCode(
        raw,
        expectedOrigin: activeOrigin,
      );
      final normalizedPlain = raw.toUpperCase();
      final loginCode =
          parsedQrCode ??
          (_plainAssistCodePattern.hasMatch(normalizedPlain)
              ? normalizedPlain
              : null);
      if (loginCode != null) {
        final handled = await handleCloudDeviceLoginQr(
          context,
          container,
          loginCode,
          isWebClient: parsedQrCode != null && isWebClientLoginQr(raw),
        );
        if (!mounted) return;
        setState(() {
          _submitting = false;
          if (handled) _codeController.clear();
        });
        return;
      }

      final runtime = await container.read(anyttyRuntimeProvider.future);
      final result = await EndpointRepository(runtime).importPairing(raw);
      if (!mounted) return;
      final label = result.endpoint.label.trim().isEmpty
          ? result.endpoint.endpointId
          : result.endpoint.label.trim();
      container.invalidate(endpointRegistryProvider);
      setState(() {
        _submitting = false;
        _codeController.clear();
      });
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            result.authorizationRequired
                ? anyttyText(
                    context,
                    en: '$label still requires authorization',
                    zh: '$label 仍需重新授权',
                  )
                : anyttyText(context, en: '$label paired', zh: '$label 已配对'),
          ),
        ),
      );
      widget.onDevicePaired();
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _submitting = false;
        _error = error is AnyttyOperationException
            ? error.message
            : error.toString();
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final isDark = Theme.of(context).brightness == Brightness.dark;
    final cardDecoration = BoxDecoration(
      color: palette.surface,
      border: Border.all(
        color: isDark
            ? palette.border
            : palette.border.withValues(alpha: 0.75),
      ),
      borderRadius: BorderRadius.circular(16),
      boxShadow: isDark
          ? null
          : const [
              BoxShadow(
                color: Color(0x0A0F172A),
                blurRadius: 12,
                offset: Offset(0, 4),
              ),
            ],
    );

    return SafeArea(
      bottom: false,
      child: ListView(
        padding: const EdgeInsets.fromLTRB(16, 12, 16, 32),
        children: [
          Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 576),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Padding(
                    padding: const EdgeInsets.fromLTRB(4, 4, 4, 6),
                    child: Text(
                      anyttyText(context, en: 'Remote Assist', zh: '远程协助'),
                      style: const TextStyle(
                        fontSize: 24,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ),
                  Padding(
                    padding: const EdgeInsets.fromLTRB(4, 0, 4, 16),
                    child: Text(
                      anyttyText(
                        context,
                        en: 'Pair a computer offline or authorize a device code without signing in.',
                        zh: '输入配对码、设备授权码或直接扫码，离线免登录也能快速协助与配对。',
                      ),
                      style: TextStyle(
                        color: palette.muted,
                        fontSize: 13,
                        height: 1.4,
                      ),
                    ),
                  ),
                  Container(
                    padding: const EdgeInsets.all(18),
                    decoration: cardDecoration,
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        Row(
                          children: [
                            Container(
                              width: 38,
                              height: 38,
                              alignment: Alignment.center,
                              decoration: BoxDecoration(
                                color: palette.accent.withValues(alpha: 0.12),
                                borderRadius: BorderRadius.circular(12),
                              ),
                              child: Icon(
                                Icons.support_agent_rounded,
                                color: palette.accent,
                                size: 20,
                              ),
                            ),
                            const SizedBox(width: 12),
                            Expanded(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text(
                                    anyttyText(
                                      context,
                                      en: 'Assist or Pairing Code',
                                      zh: '输入协助码 / 配对码',
                                    ),
                                    style: const TextStyle(
                                      fontSize: 16,
                                      fontWeight: FontWeight.w700,
                                    ),
                                  ),
                                  const SizedBox(height: 2),
                                  Text(
                                    anyttyText(
                                      context,
                                      en: 'Supports portable pairing payloads & confirmation codes',
                                      zh: '支持离线配对字符串或 8 位设备确认码',
                                    ),
                                    style: TextStyle(
                                      color: palette.muted,
                                      fontSize: 12,
                                    ),
                                  ),
                                ],
                              ),
                            ),
                          ],
                        ),
                        const SizedBox(height: 16),
                        TextField(
                          key: const ValueKey('assist-code-input'),
                          controller: _codeController,
                          enabled: !_submitting,
                          minLines: 2,
                          maxLines: 4,
                          autocorrect: false,
                          enableSuggestions: false,
                          onChanged: (_) {
                            if (_error != null) setState(() => _error = null);
                          },
                          decoration: InputDecoration(
                            hintText: anyttyText(
                              context,
                              en: 'Paste pairing payload or ABCD-1234',
                              zh: '粘贴配对码或输入 ABCD-1234',
                            ),
                            errorText: _error,
                            errorMaxLines: 3,
                            suffixIcon: IconButton(
                              tooltip: anyttyText(
                                context,
                                en: 'Paste from clipboard',
                                zh: '从剪贴板粘贴',
                              ),
                              onPressed: _submitting
                                  ? null
                                  : _pasteFromClipboard,
                              icon: const Icon(
                                Icons.content_paste_rounded,
                                size: 19,
                              ),
                            ),
                          ),
                        ),
                        const SizedBox(height: 14),
                        FilledButton.icon(
                          key: const ValueKey('assist-connect-button'),
                          onPressed: _submitting ? null : _submit,
                          icon: _submitting
                              ? const SizedBox.square(
                                  dimension: 17,
                                  child: CircularProgressIndicator(
                                    strokeWidth: 2,
                                  ),
                                )
                              : const Icon(Icons.bolt_rounded, size: 19),
                          label: Text(
                            _submitting
                                ? anyttyText(
                                    context,
                                    en: 'Connecting…',
                                    zh: '正在处理…',
                                  )
                                : anyttyText(
                                    context,
                                    en: 'Connect / Pair',
                                    zh: '立即连接 / 配对',
                                  ),
                          ),
                        ),
                      ],
                    ),
                  ),
                  const SizedBox(height: 14),
                  Container(
                    clipBehavior: Clip.antiAlias,
                    decoration: cardDecoration,
                    child: Material(
                      type: MaterialType.transparency,
                      child: Column(
                        children: [
                          ListTile(
                            key: const ValueKey('assist-scan-qr-tile'),
                            contentPadding: const EdgeInsets.symmetric(
                              horizontal: 16,
                              vertical: 6,
                            ),
                            leading: Container(
                              width: 40,
                              height: 40,
                              alignment: Alignment.center,
                              decoration: BoxDecoration(
                                color: palette.accent.withValues(alpha: 0.12),
                                borderRadius: BorderRadius.circular(12),
                              ),
                              child: Icon(
                                Icons.qr_code_scanner_rounded,
                                color: palette.accent,
                                size: 20,
                              ),
                            ),
                            title: Text(
                              anyttyText(
                                context,
                                en: 'Scan QR Code',
                                zh: '扫码快速配对 / 协助',
                              ),
                              style: const TextStyle(
                                fontSize: 15,
                                fontWeight: FontWeight.w600,
                              ),
                            ),
                            subtitle: Text(
                              anyttyText(
                                context,
                                en: 'Pair over local network or authorize desktop login',
                                zh: '局域网离线直连配对，或扫码授权电脑端登录',
                              ),
                              style: TextStyle(
                                color: palette.muted,
                                fontSize: 12,
                              ),
                            ),
                            trailing: Icon(
                              Icons.chevron_right_rounded,
                              color: palette.faint,
                            ),
                            onTap: widget.onScanQr,
                          ),
                          Divider(height: 1, color: palette.border),
                          ListTile(
                            key: const ValueKey('assist-transfer-center-tile'),
                            contentPadding: const EdgeInsets.symmetric(
                              horizontal: 16,
                              vertical: 6,
                            ),
                            leading: Container(
                              width: 40,
                              height: 40,
                              alignment: Alignment.center,
                              decoration: BoxDecoration(
                                color: palette.surfaceRaised,
                                borderRadius: BorderRadius.circular(12),
                                border: Border.all(color: palette.border),
                              ),
                              child: Icon(
                                Icons.swap_vert_rounded,
                                color: palette.muted,
                                size: 20,
                              ),
                            ),
                            title: Text(
                              anyttyText(
                                context,
                                en: 'Transfer center',
                                zh: '文件传输记录',
                              ),
                              style: const TextStyle(
                                fontSize: 15,
                                fontWeight: FontWeight.w600,
                              ),
                            ),
                            subtitle: Text(
                              anyttyText(
                                context,
                                en: 'View active and recent file downloads or uploads',
                                zh: '查看进行中与最近的文件上传和下载任务',
                              ),
                              style: TextStyle(
                                color: palette.muted,
                                fontSize: 12,
                              ),
                            ),
                            trailing: FileTransferCenterAction(
                              controller: ref.read(
                                fileTransferControllerProvider,
                              ),
                              showWhenEmpty: true,
                              dimension: 40,
                              iconSize: 20,
                            ),
                            onTap: () => showFileTransferCenter(
                              context,
                              ref.read(fileTransferControllerProvider),
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}
