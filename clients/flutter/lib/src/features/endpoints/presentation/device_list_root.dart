part of 'device_list_screen.dart';

final class DeviceListScreen extends ConsumerStatefulWidget {
  const DeviceListScreen({super.key});

  @override
  ConsumerState<DeviceListScreen> createState() => _DeviceListScreenState();
}

final class _DeviceListScreenState extends ConsumerState<DeviceListScreen> {
  final _searchController = TextEditingController();
  final _searchFocusNode = FocusNode(debugLabel: 'device-search');
  int _selectedTab = 0;
  bool _refreshing = false;
  bool _searchOpen = false;
  bool _onlineExpanded = true;
  bool _offlineExpanded = true;
  bool _startupCloudSyncTriggered = false;

  @override
  void initState() {
    super.initState();
    _searchController.addListener(_handleSearchChanged);
  }

  @override
  void dispose() {
    _searchController
      ..removeListener(_handleSearchChanged)
      ..dispose();
    _searchFocusNode.dispose();
    super.dispose();
  }

  void _handleSearchChanged() => setState(() {});

  void _openSearch() {
    if (_searchOpen) return;
    setState(() => _searchOpen = true);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted && _searchOpen) _searchFocusNode.requestFocus();
    });
  }

  void _closeSearch() {
    _searchFocusNode.unfocus();
    _searchController.clear();
    if (mounted) setState(() => _searchOpen = false);
  }

  @override
  Widget build(BuildContext context) {
    final registry = ref.watch(endpointRegistryProvider);
    final cloudAccount = ref.watch(cloudAccountStatusProvider);
    final signedIn = cloudAccount.valueOrNull?.signedIn ?? false;
    if (signedIn && !_startupCloudSyncTriggered) {
      _startupCloudSyncTriggered = true;
      unawaited(_syncCloudDevicesInBackground());
    } else if (!signedIn && _startupCloudSyncTriggered) {
      _startupCloudSyncTriggered = false;
    }

    final body = switch (_selectedTab) {
      1 => _AssistHubTab(
        onScanQr: () => _showPairingSheet(context),
        onDevicePaired: () => setState(() => _selectedTab = 0),
      ),
      2 => const ProfileSettingsTab(),
      _ => _buildDevicesTab(context, registry: registry, signedIn: signedIn),
    };

    final screen = Scaffold(
      body: body,
      bottomNavigationBar: _HomeBottomNavBar(
        selectedIndex: _selectedTab,
        onSelect: (index) {
          if (index != 0 && _searchOpen) {
            _closeSearch();
          }
          setState(() => _selectedTab = index);
        },
      ),
    );
    return PopScope<Object?>(
      canPop: !_searchOpen,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop && _searchOpen) _closeSearch();
      },
      child: screen,
    );
  }

  Widget _buildDevicesTab(
    BuildContext context, {
    required AsyncValue<EndpointRegistryV1> registry,
    required bool signedIn,
  }) {
    final startupDiagnostics = ref.watch(startupDiagnosticsProvider);
    final endpoints =
        registry.valueOrNull?.endpoints ?? const <EndpointConfigV1>[];
    final visibleEndpoints = searchEndpoints(endpoints, _searchController.text);

    final onlineEndpoints = <EndpointConfigV1>[];
    final offlineEndpoints = <EndpointConfigV1>[];
    for (final endpoint in visibleEndpoints) {
      final presence = _cloudPresenceFor(ref, endpoint);
      final visualState = _deviceVisualState(endpoint, presence);
      if (_isEndpointOnlineGroup(endpoint, visualState)) {
        onlineEndpoints.add(endpoint);
      } else {
        offlineEndpoints.add(endpoint);
      }
    }

    final palette = AnyttyPalette.of(context);
    final compactSearchIcon = _searchOpen || endpoints.length > 3
        ? null
        : SizedBox.square(
            dimension: 36,
            child: IconButton(
              tooltip: anyttyText(context, en: 'Search devices', zh: '搜索设备'),
              onPressed: _openSearch,
              padding: EdgeInsets.zero,
              icon: Icon(Icons.search_rounded, size: 19, color: palette.muted),
            ),
          );

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _DevicesTopHeader(
          refreshing: registry.isLoading || _refreshing,
          enabled: registry.hasValue,
          onScan: () => _showPairingSheet(context),
          onAdd: () => _showAddDeviceSheet(
            context,
            signedIn: signedIn,
            onScanQr: () => _showPairingSheet(context),
            onPastePayload: () =>
                _showPairingSheet(context, initialPasteOpen: true),
            onCloudAction: () => _openCloudAccount(context, signedIn: signedIn),
          ),
        ),
        Expanded(
          child: registry.when(
            loading: () => const _DeviceLoading(),
            error: (_, _) => _RegistryError(
              message: startupDiagnostics.safeFailureMessage,
              busy: _refreshing,
              onRetry: _retryStartup,
              onCopyDiagnostics: _copyStartupDiagnostics,
              onReset: _confirmLocalReset,
            ),
            data: (value) => RefreshIndicator(
              onRefresh: _refreshDevices,
              child: value.endpoints.isEmpty
                  ? ListView(
                      physics: const AlwaysScrollableScrollPhysics(),
                      padding: const EdgeInsets.fromLTRB(16, 20, 16, 32),
                      children: [
                        Center(
                          child: ConstrainedBox(
                            constraints: const BoxConstraints(maxWidth: 576),
                            child: _EmptyDevices(
                              signedIn: signedIn,
                              onPair: () => _showPairingSheet(context),
                              onCloudAction: () => signedIn
                                  ? _refreshDevices()
                                  : _openCloudAccount(context, signedIn: false),
                            ),
                          ),
                        ),
                      ],
                    )
                  : ListView(
                      physics: const AlwaysScrollableScrollPhysics(),
                      padding: const EdgeInsets.fromLTRB(16, 4, 16, 32),
                      children: [
                        Center(
                          child: ConstrainedBox(
                            constraints: const BoxConstraints(maxWidth: 576),
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.stretch,
                              children: [
                                if (_searchOpen) ...[
                                  _DeviceSearchField(
                                    controller: _searchController,
                                    focusNode: _searchFocusNode,
                                    onClose: _closeSearch,
                                  ),
                                  const SizedBox(height: 12),
                                ] else if (value.endpoints.length > 3) ...[
                                  _CompactSearchPill(onTap: _openSearch),
                                  const SizedBox(height: 12),
                                ],
                                if (visibleEndpoints.isEmpty)
                                  const _NoMatchingDevices()
                                else ...[
                                  if (onlineEndpoints.isNotEmpty)
                                    _CollapsibleDeviceSection(
                                      headerKey: const ValueKey(
                                        'device-section-online',
                                      ),
                                      title: anyttyText(
                                        context,
                                        en: 'Online',
                                        zh: '在线设备',
                                      ),
                                      count: onlineEndpoints.length,
                                      expanded: _onlineExpanded,
                                      onToggle: () => setState(
                                        () =>
                                            _onlineExpanded = !_onlineExpanded,
                                      ),
                                      endpoints: onlineEndpoints,
                                      defaultEndpointId:
                                          value.defaultEndpointId,
                                      searchQuery: _searchController.text,
                                      trailingAction: compactSearchIcon,
                                      onActions: (endpoint) =>
                                          _showDeviceActionsSheet(
                                            context,
                                            endpoint: endpoint,
                                            isDefault:
                                                endpoint.endpointId ==
                                                value.defaultEndpointId,
                                          ),
                                    ),
                                  if (onlineEndpoints.isNotEmpty &&
                                      offlineEndpoints.isNotEmpty)
                                    const SizedBox(height: 18),
                                  if (offlineEndpoints.isNotEmpty)
                                    _CollapsibleDeviceSection(
                                      headerKey: const ValueKey(
                                        'device-section-offline',
                                      ),
                                      title: anyttyText(
                                        context,
                                        en: 'Offline',
                                        zh: '离线设备',
                                      ),
                                      count: offlineEndpoints.length,
                                      expanded: _offlineExpanded,
                                      onToggle: () => setState(
                                        () => _offlineExpanded =
                                            !_offlineExpanded,
                                      ),
                                      endpoints: offlineEndpoints,
                                      defaultEndpointId:
                                          value.defaultEndpointId,
                                      searchQuery: _searchController.text,
                                      trailingAction: onlineEndpoints.isEmpty
                                          ? compactSearchIcon
                                          : null,
                                      onActions: (endpoint) =>
                                          _showDeviceActionsSheet(
                                            context,
                                            endpoint: endpoint,
                                            isDefault:
                                                endpoint.endpointId ==
                                                value.defaultEndpointId,
                                          ),
                                    ),
                                ],
                              ],
                            ),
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

  Future<void> _openCloudAccount(
    BuildContext context, {
    required bool signedIn,
  }) async {
    if (signedIn) {
      await showCloudAccountPanelSheet(context);
      return;
    }
    final approved = await showCloudAccountLoginSheet(context);
    if (approved && context.mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            anyttyText(
              context,
              en: 'Signed in to AnyTTY Cloud. Syncing devices in the background…',
              zh: '已登录 AnyTTY Cloud，正在后台同步设备…',
            ),
          ),
        ),
      );
    }
  }

  Future<void> _syncCloudDevicesInBackground() async {
    final container = ProviderScope.containerOf(context, listen: false);
    try {
      final repo = await container.read(cloudAccountRepositoryProvider.future);
      final result = await repo.syncDevices();
      if (result.pairedCount > 0 || result.alreadySyncedCount > 0) {
        container.invalidate(endpointRegistryProvider);
      }
      container.invalidate(cloudAccountStatusProvider);
    } catch (_) {
      // Non-blocking background sync must never interrupt offline LAN/QR use.
    }
  }

  Future<void> _refreshDevices() async {
    if (_refreshing) return;
    final container = ProviderScope.containerOf(context, listen: false);
    setState(() => _refreshing = true);
    try {
      final signedIn =
          container.read(cloudAccountStatusProvider).valueOrNull?.signedIn ??
          false;
      if (signedIn) {
        try {
          final repo = await container.read(
            cloudAccountRepositoryProvider.future,
          );
          await repo.syncDevices();
          container.invalidate(cloudAccountStatusProvider);
        } catch (_) {
          // Offline or Controller unreachable: keep refreshing local registry.
        }
      }
      final registry = await container.refresh(endpointRegistryProvider.future);
      await Future.wait<void>([
        for (final endpoint in registry.endpoints)
          if (_hasEnabledCloudRoute(endpoint))
            container
                .refresh(
                  endpointCloudPresenceProvider(endpoint.endpointId).future,
                )
                .then<void>((_) {}, onError: (_, _) {}),
      ]);
    } finally {
      if (mounted) setState(() => _refreshing = false);
    }
  }

  Future<void> _retryStartup() async {
    if (_refreshing) return;
    setState(() => _refreshing = true);
    ref.invalidate(endpointRegistryProvider);
    ref.invalidate(anyttyRuntimeProvider);
    try {
      await ref.read(endpointRegistryProvider.future);
    } catch (_) {
      // The recovery panel renders the new allowlisted failure category.
    } finally {
      if (mounted) setState(() => _refreshing = false);
    }
  }

  Future<void> _copyStartupDiagnostics() async {
    final report = ref.read(startupDiagnosticsProvider).buildRedactedReport();
    await Clipboard.setData(ClipboardData(text: report));
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      const SnackBar(content: Text('Redacted startup diagnostics copied')),
    );
  }

  Future<void> _confirmLocalReset() async {
    if (_refreshing) return;
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Reset saved devices?'),
        content: const Text(
          'This clears the local device registry on this phone. It does not change remote terminals.',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, true),
            child: const Text('Reset'),
          ),
        ],
      ),
    );
    if (confirmed != true || !mounted) return;
    setState(() => _refreshing = true);
    try {
      await ref.read(startupLocalResetProvider).reset();
      ref.read(startupDiagnosticsProvider).recordLocalReset();
      ref.invalidate(endpointRegistryProvider);
      ref.invalidate(anyttyRuntimeProvider);
      await ref.read(endpointRegistryProvider.future);
    } catch (_) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Local reset could not be completed')),
        );
      }
    } finally {
      if (mounted) setState(() => _refreshing = false);
    }
  }
}
