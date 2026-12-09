part of 'device_list_screen.dart';

final class _PairingSheet extends ConsumerStatefulWidget {
  const _PairingSheet({
    this.reauthorizeEndpoint,
    this.initialPasteOpen = false,
  });

  final EndpointConfigV1? reauthorizeEndpoint;
  final bool initialPasteOpen;

  @override
  ConsumerState<_PairingSheet> createState() => _PairingSheetState();
}

final class _PairingSheetState extends ConsumerState<_PairingSheet> {
  final _controller = TextEditingController();
  final _scanner = MobileScannerController();
  bool _submitting = false;
  bool _scanAccepted = false;
  late bool _pasteOpen;
  String? _error;
  String? _lastDismissedQrValue;
  DateTime? _lastDismissedQrUntil;

  @override
  void initState() {
    super.initState();
    _pasteOpen = widget.initialPasteOpen;
  }

  @override
  void dispose() {
    _controller.dispose();
    _scanner.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final reauthorizeEndpoint = widget.reauthorizeEndpoint;
    final reauthorizeLabel = reauthorizeEndpoint == null
        ? null
        : reauthorizeEndpoint.label.trim().isEmpty
        ? reauthorizeEndpoint.endpointId
        : reauthorizeEndpoint.label.trim();
    return Scaffold(
      appBar: AppBar(
        leading: Padding(
          padding: EdgeInsets.only(left: 12),
          child: Icon(
            reauthorizeEndpoint == null
                ? Icons.qr_code_scanner_rounded
                : Icons.shield_outlined,
            size: 20,
          ),
        ),
        leadingWidth: 44,
        titleSpacing: 0,
        title: Text(
          reauthorizeEndpoint == null ? 'Pair device' : 'Authorize device',
          style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w600),
        ),
        actions: [
          IconButton(
            tooltip: 'Close',
            onPressed: _submitting ? null : () => Navigator.pop(context),
            icon: const Icon(Icons.close_rounded),
          ),
        ],
      ),
      body: SingleChildScrollView(
              padding: EdgeInsets.fromLTRB(
                16,
                20,
                16,
                24 + MediaQuery.viewInsetsOf(context).bottom,
              ),
              child: Center(
                child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 448),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      if (reauthorizeLabel != null) ...[
                        _ReauthorizationTarget(
                          endpoint: reauthorizeEndpoint!,
                          label: reauthorizeLabel,
                        ),
                        const SizedBox(height: 12),
                      ],
                      Container(
                        height: 336,
                        padding: const EdgeInsets.all(8),
                        decoration: BoxDecoration(
                          color: const Color(0xff09090b),
                          border: Border.all(color: const Color(0xff27272a)),
                          borderRadius: BorderRadius.circular(12),
                        ),
                        child: ClipRRect(
                          borderRadius: BorderRadius.circular(8),
                          child: Stack(
                            fit: StackFit.expand,
                            children: [
                              MobileScanner(
                                controller: _scanner,
                                onDetect: _handleBarcode,
                              ),
                              Center(
                                child: IgnorePointer(
                                  child: Container(
                                    width: 216,
                                    height: 216,
                                    decoration: BoxDecoration(
                                      border: Border.all(
                                        color: Colors.white.withValues(
                                          alpha: 0.72,
                                        ),
                                        width: 2,
                                      ),
                                      borderRadius: BorderRadius.circular(8),
                                    ),
                                  ),
                                ),
                              ),
                              Positioned(
                                top: 4,
                                right: 4,
                                child: IconButton(
                                  tooltip: 'Toggle flashlight',
                                  color: Colors.white,
                                  style: IconButton.styleFrom(
                                    backgroundColor: Colors.black54,
                                  ),
                                  onPressed: _submitting
                                      ? null
                                      : _scanner.toggleTorch,
                                  icon: const Icon(
                                    Icons.flashlight_on_outlined,
                                    size: 20,
                                  ),
                                ),
                              ),
                              if (_submitting)
                                const ColoredBox(
                                  color: Color(0x9909090b),
                                  child: Center(
                                    child: CircularProgressIndicator(
                                      color: Colors.white,
                                      strokeWidth: 2,
                                    ),
                                  ),
                                ),
                            ],
                          ),
                        ),
                      ),
                      const SizedBox(height: 16),
                      OutlinedButton(
                        onPressed: _submitting
                            ? null
                            : () => setState(() => _pasteOpen = !_pasteOpen),
                        style: OutlinedButton.styleFrom(
                          minimumSize: const Size.fromHeight(48),
                          padding: const EdgeInsets.symmetric(horizontal: 12),
                        ),
                        child: Row(
                          children: [
                            const Icon(Icons.content_paste_rounded, size: 17),
                            const SizedBox(width: 8),
                            const Expanded(
                              child: Text(
                                'Paste pairing payload',
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                              ),
                            ),
                            AnimatedRotation(
                              turns: _pasteOpen ? 0.5 : 0,
                              duration: const Duration(milliseconds: 200),
                              child: const Icon(
                                Icons.keyboard_arrow_down_rounded,
                                size: 18,
                              ),
                            ),
                          ],
                        ),
                      ),
                      if (_pasteOpen) ...[
                        const SizedBox(height: 16),
                        const Text(
                          'Pairing payload',
                          style: TextStyle(
                            fontSize: 14,
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                        const SizedBox(height: 8),
                        TextField(
                          controller: _controller,
                          minLines: 4,
                          maxLines: 7,
                          enabled: !_submitting,
                          autocorrect: false,
                          decoration: InputDecoration(
                            hintText: 'Paste the pairing payload',
                            alignLabelWithHint: true,
                            errorText: _error,
                            errorMaxLines: 4,
                          ),
                          onChanged: (_) => setState(() => _error = null),
                        ),
                        const SizedBox(height: 12),
                        SizedBox(
                          height: 48,
                          child: FilledButton(
                            onPressed:
                                _submitting || _controller.text.trim().isEmpty
                                ? null
                                : _submit,
                            child: _submitting
                                ? const SizedBox.square(
                                    dimension: 18,
                                    child: CircularProgressIndicator(
                                      strokeWidth: 2,
                                    ),
                                  )
                                : const Text('Continue'),
                          ),
                        ),
                      ],
                    ],
                  ),
                ),
              ),
            ),
    );
  }

  void _handleBarcode(BarcodeCapture capture) {
    if (_scanAccepted || _submitting) return;
    final now = DateTime.now();
    for (final barcode in capture.barcodes) {
      final value = barcode.rawValue?.trim();
      if (value == null || value.isEmpty) continue;
      if (_lastDismissedQrValue == value &&
          _lastDismissedQrUntil != null &&
          now.isBefore(_lastDismissedQrUntil!)) {
        continue;
      }
      _scanAccepted = true;
      _controller.text = value;
      setState(() => _error = null);
      _submit();
      return;
    }
  }

  Future<void> _submit() async {
    FocusManager.instance.primaryFocus?.unfocus();
    final container = ProviderScope.containerOf(context, listen: false);
    final input = _controller.text.trim();
    var accountStatus = container.read(cloudAccountStatusProvider).valueOrNull;
    if (accountStatus == null) {
      try {
        accountStatus = await container.read(cloudAccountStatusProvider.future);
      } catch (_) {
        accountStatus = null;
      }
    }
    if (!mounted) return;
    final activeOrigin = resolveActiveCloudOrigin(accountStatus);
    final deviceLoginCode = parseCloudDeviceLoginCode(
      input,
      expectedOrigin: activeOrigin,
    );
    if (deviceLoginCode != null) {
      setState(() {
        _submitting = true;
        _error = null;
      });
      try {
        await _scanner.stop();
      } catch (_) {}
      if (!mounted) return;
      try {
        final handled = await handleCloudDeviceLoginQr(
          context,
          container,
          deviceLoginCode,
          isWebClient: isWebClientLoginQr(input),
        );
        if (!mounted) return;
        if (handled) {
          Navigator.pop(context);
          return;
        }
        _lastDismissedQrValue = input;
        _lastDismissedQrUntil = DateTime.now().add(const Duration(seconds: 2));
        setState(() {
          _submitting = false;
          _scanAccepted = false;
        });
        unawaited(_scanner.start().catchError((_) {}));
      } catch (error) {
        if (!mounted) return;
        _lastDismissedQrValue = input;
        _lastDismissedQrUntil = DateTime.now().add(const Duration(seconds: 2));
        setState(() {
          _submitting = false;
          _scanAccepted = false;
          _error = error is AnyttyOperationException
              ? error.message
              : error.toString();
          _pasteOpen = true;
        });
        unawaited(_scanner.start().catchError((_) {}));
      }
      return;
    }

    setState(() {
      _submitting = true;
      _error = null;
    });
    try {
      final runtime = await ref.read(anyttyRuntimeProvider.future);
      final repository = EndpointRepository(runtime);
      final result = await repository.importPairing(
        input,
        expectedEndpointId: widget.reauthorizeEndpoint?.endpointId,
      );
      if (!mounted) return;
      final messenger = ScaffoldMessenger.of(context);
      final label = result.endpoint.label.trim().isEmpty
          ? result.endpoint.endpointId
          : result.endpoint.label.trim();
      ref.invalidate(endpointRegistryProvider);
      Navigator.pop(context);
      messenger.showSnackBar(
        SnackBar(
          content: Text(
            result.authorizationRequired
                ? '$label still requires authorization'
                : widget.reauthorizeEndpoint == null
                ? '$label paired'
                : '$label authorized',
          ),
        ),
      );
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _submitting = false;
        _scanAccepted = false;
        _error = error.toString();
        _pasteOpen = true;
      });
    }
  }
}

final class _ReauthorizationTarget extends StatelessWidget {
  const _ReauthorizationTarget({required this.endpoint, required this.label});

  final EndpointConfigV1 endpoint;
  final String label;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    return Semantics(
      label: '$label, authorization required',
      child: Container(
        padding: const EdgeInsets.all(12),
        decoration: BoxDecoration(
          color: palette.surfaceRaised,
          border: Border.all(color: palette.border),
          borderRadius: BorderRadius.circular(8),
        ),
        child: Row(
          children: [
            Icon(
              _platformIcon(endpoint.platform),
              color: palette.text,
              size: 22,
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      fontSize: 14,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                  Text(
                    endpoint.endpointId,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(color: palette.muted, fontSize: 11),
                  ),
                ],
              ),
            ),
            const SizedBox(width: 10),
            Text(
              'FRESH PAIRING',
              style: TextStyle(
                color: palette.warning,
                fontSize: 10,
                fontWeight: FontWeight.w700,
              ),
            ),
          ],
        ),
      ),
    );
  }
}
