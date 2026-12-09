part of 'settings_screen.dart';

final class _ProfileHeroAccountCard extends ConsumerStatefulWidget {
  const _ProfileHeroAccountCard();

  @override
  ConsumerState<_ProfileHeroAccountCard> createState() =>
      _ProfileHeroAccountCardState();
}

final class _ProfileHeroAccountCardState
    extends ConsumerState<_ProfileHeroAccountCard> {
  bool _syncing = false;
  bool _signingOut = false;

  Future<void> _signIn() async {
    final approved = await showCloudAccountLoginSheet(context);
    if (approved && mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            anyttyText(
              context,
              en: 'Signed in to AnyTTY Cloud. Syncing devices…',
              zh: '已登录 AnyTTY Cloud，正在同步设备…',
            ),
          ),
        ),
      );
    }
  }

  Future<void> _syncNow() async {
    if (_syncing || _signingOut) return;
    final container = ProviderScope.containerOf(context, listen: false);
    setState(() => _syncing = true);
    try {
      final repo = await container.read(cloudAccountRepositoryProvider.future);
      final result = await repo.syncDevices();
      container.invalidate(endpointRegistryProvider);
      container.invalidate(cloudAccountStatusProvider);
      if (!mounted) return;
      final totalSynced = result.pairedCount + result.alreadySyncedCount;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            anyttyText(
              context,
              en: 'Synced $totalSynced device(s) (${result.pairedCount} new, ${result.offlineCount} offline)',
              zh: '已同步 $totalSynced 台设备（新增 ${result.pairedCount} 台，离线 ${result.offlineCount} 台）',
            ),
          ),
        ),
      );
    } catch (error) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            '${anyttyText(context, en: 'Sync failed', zh: '同步失败')}: $error',
          ),
        ),
      );
    } finally {
      if (mounted) setState(() => _syncing = false);
    }
  }

  Future<void> _manageSubscription() async {
    final container = ProviderScope.containerOf(context, listen: false);
    try {
      await container
          .read(externalUriLauncherProvider)
          .open(cloudSubscriptionUri);
    } catch (error) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            '${anyttyText(context, en: 'Could not open browser', zh: '无法打开浏览器')}: $error',
          ),
        ),
      );
    }
  }

  Future<void> _signOut() async {
    if (_signingOut || _syncing) return;
    final container = ProviderScope.containerOf(context, listen: false);
    setState(() => _signingOut = true);
    try {
      final repo = await container.read(cloudAccountRepositoryProvider.future);
      final result = await repo.logout();
      container.invalidate(cloudAccountStatusProvider);
      container.invalidate(endpointRegistryProvider);
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            anyttyText(
              context,
              en: 'Signed out (${result.removedEndpoints} Cloud device(s) cleared; offline pairings kept)',
              zh: '已退出登录（已清理 ${result.removedEndpoints} 台 Cloud 设备，离线配对已保留）',
            ),
          ),
        ),
      );
    } catch (error) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            '${anyttyText(context, en: 'Sign out failed', zh: '退出登录失败')}: $error',
          ),
        ),
      );
    } finally {
      if (mounted) setState(() => _signingOut = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final statusAsync = ref.watch(cloudAccountStatusProvider);
    final status = statusAsync.valueOrNull;
    final signedIn = status?.signedIn ?? false;
    final primaryName = (status?.displayName.trim().isNotEmpty ?? false)
        ? status!.displayName.trim()
        : (status?.email.trim().isNotEmpty ?? false)
        ? status!.email.trim()
        : (status?.accountId ?? '');
    final email = status?.email.trim() ?? '';
    final initial = primaryName.isNotEmpty
        ? primaryName.characters.first.toUpperCase()
        : 'A';

    return Container(
      key: const ValueKey('profile-cloud-hero-card'),
      padding: const EdgeInsets.all(18),
      decoration: _settingsCardDecoration(context, palette),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Container(
                width: 52,
                height: 52,
                alignment: Alignment.center,
                decoration: BoxDecoration(
                  color: signedIn
                      ? palette.accent.withValues(alpha: 0.14)
                      : palette.surfaceRaised,
                  shape: BoxShape.circle,
                  border: Border.all(
                    color: signedIn
                        ? palette.accent.withValues(alpha: 0.35)
                        : palette.border,
                  ),
                ),
                child: signedIn
                    ? Text(
                        initial,
                        style: TextStyle(
                          color: palette.accent,
                          fontSize: 20,
                          fontWeight: FontWeight.w700,
                        ),
                      )
                    : Icon(
                        Icons.person_outline_rounded,
                        color: palette.muted,
                        size: 26,
                      ),
              ),
              const SizedBox(width: 14),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      signedIn
                          ? primaryName
                          : anyttyText(
                              context,
                              en: 'AnyTTY Cloud',
                              zh: '登录 AnyTTY Cloud',
                            ),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        fontSize: 17,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                    const SizedBox(height: 3),
                    if (signedIn && email.isNotEmpty && email != primaryName)
                      Text(
                        email,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(color: palette.muted, fontSize: 12),
                      )
                    else
                      Text(
                        signedIn
                            ? anyttyText(
                                context,
                                en: 'Cloud sync enabled',
                                zh: '云端设备同步已开启',
                              )
                            : anyttyText(
                                context,
                                en: 'Sync your computers across devices. Offline LAN & QR always work.',
                                zh: '登录后自动同步同账号设备；局域网和扫码离线配对免登录可用。',
                              ),
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: palette.muted,
                          fontSize: 12,
                          height: 1.35,
                        ),
                      ),
                  ],
                ),
              ),
            ],
          ),
          if (signedIn && status != null) ...[
            const SizedBox(height: 12),
            Wrap(
              spacing: 8,
              runSpacing: 6,
              children: [
                Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 10,
                    vertical: 4,
                  ),
                  decoration: BoxDecoration(
                    color: palette.success.withValues(alpha: 0.12),
                    borderRadius: BorderRadius.circular(999),
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Container(
                        width: 6,
                        height: 6,
                        decoration: BoxDecoration(
                          color: palette.success,
                          shape: BoxShape.circle,
                        ),
                      ),
                      const SizedBox(width: 6),
                      Text(
                        anyttyText(
                          context,
                          en: '${status.syncedDeviceCount} synced',
                          zh: '已同步 ${status.syncedDeviceCount} 台',
                        ),
                        style: TextStyle(
                          color: palette.success,
                          fontSize: 11,
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                    ],
                  ),
                ),
                Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 10,
                    vertical: 4,
                  ),
                  decoration: BoxDecoration(
                    color: palette.surfaceRaised,
                    borderRadius: BorderRadius.circular(999),
                    border: Border.all(color: palette.border),
                  ),
                  child: Text(
                    anyttyText(
                      context,
                      en: '${status.offlineDeviceCount} offline',
                      zh: '离线 ${status.offlineDeviceCount} 台',
                    ),
                    style: TextStyle(
                      color: palette.muted,
                      fontSize: 11,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 14),
            Row(
              children: [
                Expanded(
                  child: FilledButton.icon(
                    key: const ValueKey('profile-cloud-sync-button'),
                    onPressed: _syncing || _signingOut ? null : _syncNow,
                    icon: _syncing
                        ? const SizedBox.square(
                            dimension: 15,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Icons.sync_rounded, size: 17),
                    label: Text(
                      anyttyText(context, en: 'Sync now', zh: '立即同步'),
                    ),
                  ),
                ),
                const SizedBox(width: 10),
                OutlinedButton(
                  key: const ValueKey('profile-cloud-sign-out-button'),
                  onPressed: _syncing || _signingOut ? null : _signOut,
                  style: OutlinedButton.styleFrom(
                    foregroundColor: palette.danger,
                    side: BorderSide(
                      color: palette.danger.withValues(alpha: 0.4),
                    ),
                  ),
                  child: Text(anyttyText(context, en: 'Sign out', zh: '退出')),
                ),
              ],
            ),
            const SizedBox(height: 4),
            Align(
              alignment: Alignment.centerLeft,
              child: TextButton.icon(
                key: const ValueKey('profile-cloud-subscription-button'),
                onPressed: _syncing || _signingOut ? null : _manageSubscription,
                style: TextButton.styleFrom(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 4,
                    vertical: 6,
                  ),
                  minimumSize: Size.zero,
                  tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                ),
                icon: const Icon(Icons.open_in_new_rounded, size: 15),
                label: Text(
                  anyttyText(context, en: 'Manage subscription', zh: '管理订阅'),
                  style: const TextStyle(fontSize: 12),
                ),
              ),
            ),
          ] else ...[
            const SizedBox(height: 14),
            FilledButton.icon(
              key: const ValueKey('profile-cloud-sign-in-button'),
              onPressed: statusAsync.isLoading ? null : _signIn,
              icon: const Icon(Icons.login_rounded, size: 18),
              label: Text(
                anyttyText(
                  context,
                  en: 'Sign in to AnyTTY Cloud',
                  zh: '登录 AnyTTY Cloud',
                ),
              ),
            ),
          ],
        ],
      ),
    );
  }
}

final class _CloudAccountSettingsSection extends ConsumerStatefulWidget {
  const _CloudAccountSettingsSection();

  @override
  ConsumerState<_CloudAccountSettingsSection> createState() =>
      _CloudAccountSettingsSectionState();
}

final class _CloudAccountSettingsSectionState
    extends ConsumerState<_CloudAccountSettingsSection> {
  bool _syncing = false;
  bool _signingOut = false;

  Future<void> _signIn() async {
    final approved = await showCloudAccountLoginSheet(context);
    if (approved && mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            anyttyText(
              context,
              en: 'Signed in to AnyTTY Cloud. Syncing devices…',
              zh: '已登录 AnyTTY Cloud，正在同步设备…',
            ),
          ),
        ),
      );
    }
  }

  Future<void> _syncNow() async {
    if (_syncing || _signingOut) return;
    final container = ProviderScope.containerOf(context, listen: false);
    setState(() => _syncing = true);
    try {
      final repo = await container.read(cloudAccountRepositoryProvider.future);
      final result = await repo.syncDevices();
      container.invalidate(endpointRegistryProvider);
      container.invalidate(cloudAccountStatusProvider);
      if (!mounted) return;
      final totalSynced = result.pairedCount + result.alreadySyncedCount;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            anyttyText(
              context,
              en: 'Synced $totalSynced device(s) (${result.pairedCount} new, ${result.offlineCount} offline)',
              zh: '已同步 $totalSynced 台设备（新增 ${result.pairedCount} 台，离线 ${result.offlineCount} 台）',
            ),
          ),
        ),
      );
    } catch (error) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            '${anyttyText(context, en: 'Sync failed', zh: '同步失败')}: $error',
          ),
        ),
      );
    } finally {
      if (mounted) setState(() => _syncing = false);
    }
  }

  Future<void> _manageSubscription() async {
    final container = ProviderScope.containerOf(context, listen: false);
    try {
      await container
          .read(externalUriLauncherProvider)
          .open(cloudSubscriptionUri);
    } catch (error) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            '${anyttyText(context, en: 'Could not open browser', zh: '无法打开浏览器')}: $error',
          ),
        ),
      );
    }
  }

  Future<void> _signOut() async {
    if (_signingOut || _syncing) return;
    final container = ProviderScope.containerOf(context, listen: false);
    setState(() => _signingOut = true);
    try {
      final repo = await container.read(cloudAccountRepositoryProvider.future);
      final result = await repo.logout();
      container.invalidate(cloudAccountStatusProvider);
      container.invalidate(endpointRegistryProvider);
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            anyttyText(
              context,
              en: 'Signed out (${result.removedEndpoints} Cloud device(s) cleared; offline pairings kept)',
              zh: '已退出登录（已清理 ${result.removedEndpoints} 台 Cloud 设备，离线配对已保留）',
            ),
          ),
        ),
      );
    } catch (error) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            '${anyttyText(context, en: 'Sign out failed', zh: '退出登录失败')}: $error',
          ),
        ),
      );
    } finally {
      if (mounted) setState(() => _signingOut = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final statusAsync = ref.watch(cloudAccountStatusProvider);
    final status = statusAsync.valueOrNull;
    final signedIn = status?.signedIn ?? false;
    final primaryName = (status?.displayName.trim().isNotEmpty ?? false)
        ? status!.displayName.trim()
        : (status?.email.trim().isNotEmpty ?? false)
        ? status!.email.trim()
        : (status?.accountId ?? '');

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          anyttyText(
            context,
            en: 'ANYTTY CLOUD ACCOUNT',
            zh: 'ANYTTY CLOUD 账号',
          ),
          style: TextStyle(
            color: palette.muted,
            fontSize: 11,
            fontWeight: FontWeight.w600,
          ),
        ),
        const SizedBox(height: 8),
        Container(
          key: const ValueKey('settings-cloud-account-card'),
          padding: const EdgeInsets.all(16),
          decoration: _settingsCardDecoration(context, palette),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  Icon(
                    signedIn
                        ? Icons.cloud_done_rounded
                        : Icons.cloud_outlined,
                    size: 20,
                    color: signedIn ? palette.success : palette.muted,
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          signedIn
                              ? primaryName
                              : anyttyText(
                                  context,
                                  en: 'Not signed in (optional)',
                                  zh: '未登录（可选）',
                                ),
                          style: const TextStyle(
                            fontSize: 14,
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                        const SizedBox(height: 2),
                        Text(
                          signedIn && status != null
                              ? anyttyText(
                                  context,
                                  en: '${status.syncedDeviceCount} synced · ${status.offlineDeviceCount} offline',
                                  zh: '已同步 ${status.syncedDeviceCount} 台 · 离线 ${status.offlineDeviceCount} 台',
                                )
                              : anyttyText(
                                  context,
                                  en: 'Offline LAN and QR pairings work without an account.',
                                  zh: '离线局域网与扫码配对无需登录即可使用。',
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
              const SizedBox(height: 12),
              if (!signedIn)
                FilledButton.icon(
                  key: const ValueKey('settings-cloud-sign-in-button'),
                  onPressed: statusAsync.isLoading ? null : _signIn,
                  icon: const Icon(Icons.login_rounded, size: 18),
                  label: Text(
                    anyttyText(
                      context,
                      en: 'Sign in to AnyTTY Cloud',
                      zh: '登录 AnyTTY Cloud',
                    ),
                  ),
                )
              else ...[
                Row(
                  children: [
                    Expanded(
                      child: FilledButton.icon(
                        key: const ValueKey('settings-cloud-sync-button'),
                        onPressed: _syncing || _signingOut ? null : _syncNow,
                        icon: _syncing
                            ? const SizedBox.square(
                                dimension: 15,
                                child: CircularProgressIndicator(
                                  strokeWidth: 2,
                                ),
                              )
                            : const Icon(Icons.sync_rounded, size: 17),
                        label: Text(
                          anyttyText(
                            context,
                            en: 'Sync now',
                            zh: '立即同步设备',
                          ),
                        ),
                      ),
                    ),
                    const SizedBox(width: 10),
                    OutlinedButton.icon(
                      key: const ValueKey('settings-cloud-sign-out-button'),
                      onPressed: _syncing || _signingOut ? null : _signOut,
                      style: OutlinedButton.styleFrom(
                        foregroundColor: palette.danger,
                        side: BorderSide(
                          color: palette.danger.withValues(alpha: 0.45),
                        ),
                      ),
                      icon: const Icon(Icons.logout_rounded, size: 17),
                      label: Text(
                        anyttyText(context, en: 'Sign out', zh: '退出登录'),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 6),
                Align(
                  alignment: Alignment.centerLeft,
                  child: TextButton.icon(
                    key: const ValueKey(
                      'settings-cloud-manage-subscription-button',
                    ),
                    onPressed: _syncing || _signingOut
                        ? null
                        : _manageSubscription,
                    style: TextButton.styleFrom(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 4,
                        vertical: 4,
                      ),
                      minimumSize: Size.zero,
                      tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                    ),
                    icon: const Icon(Icons.open_in_new_rounded, size: 15),
                    label: Text(
                      anyttyText(
                        context,
                        en: 'Manage subscription',
                        zh: '管理订阅',
                      ),
                      style: const TextStyle(fontSize: 12),
                    ),
                  ),
                ),
                const SizedBox(height: 6),
                Text(
                  anyttyText(
                    context,
                    en: 'Signing out keeps offline LAN and QR paired devices.',
                    zh: '退出登录仅移除 Cloud 同步设备，保留离线局域网和扫码配对设备。',
                  ),
                  style: TextStyle(color: palette.muted, fontSize: 11),
                ),
              ],
            ],
          ),
        ),
      ],
    );
  }
}

final class _SelfRelaySettingsSection extends ConsumerStatefulWidget {
  const _SelfRelaySettingsSection();

  @override
  ConsumerState<_SelfRelaySettingsSection> createState() =>
      _SelfRelaySettingsSectionState();
}

final class _SelfRelaySettingsSectionState
    extends ConsumerState<_SelfRelaySettingsSection> {
  final _endpointController = TextEditingController();
  final _tokenController = TextEditingController();
  bool _enabled = false;
  bool _initialized = false;
  bool _saving = false;
  bool _obscureToken = true;
  String? _errorText;

  @override
  void dispose() {
    _endpointController.dispose();
    _tokenController.dispose();
    super.dispose();
  }

  void _hydrateFrom(SelfRelayConfig config) {
    if (_initialized) return;
    _initialized = true;
    _enabled = config.enabled;
    _endpointController.text = config.endpoint;
    _tokenController.text = config.token;
  }

  Future<void> _save() async {
    if (_saving) return;
    final container = ProviderScope.containerOf(context, listen: false);
    setState(() {
      _saving = true;
      _errorText = null;
    });
    try {
      final repo = await container.read(cloudAccountRepositoryProvider.future);
      final saved = await repo.setSelfRelayConfig(
        SelfRelayConfig(
          enabled: _enabled,
          endpoint: _endpointController.text.trim(),
          token: _tokenController.text.trim(),
        ),
      );
      container.invalidate(selfRelayConfigProvider);
      if (!mounted) return;
      setState(() {
        _enabled = saved.enabled;
        _endpointController.text = saved.endpoint;
        _tokenController.text = saved.token;
      });
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            anyttyText(
              context,
              en: 'Self-hosted relay configuration saved',
              zh: '自建中转服务器配置已保存',
            ),
          ),
        ),
      );
    } catch (error) {
      if (!mounted) return;
      setState(() => _errorText = error.toString());
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  Future<void> _clear() async {
    if (_saving) return;
    final container = ProviderScope.containerOf(context, listen: false);
    setState(() {
      _saving = true;
      _errorText = null;
    });
    try {
      final repo = await container.read(cloudAccountRepositoryProvider.future);
      await repo.setSelfRelayConfig(
        SelfRelayConfig(enabled: false, endpoint: '', token: ''),
      );
      container.invalidate(selfRelayConfigProvider);
      if (!mounted) return;
      setState(() {
        _enabled = false;
        _endpointController.clear();
        _tokenController.clear();
      });
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            anyttyText(
              context,
              en: 'Self-hosted relay configuration cleared',
              zh: '已清除自建中转服务器配置',
            ),
          ),
        ),
      );
    } catch (error) {
      if (!mounted) return;
      setState(() => _errorText = error.toString());
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final configAsync = ref.watch(selfRelayConfigProvider);
    final loaded = configAsync.valueOrNull;
    if (loaded != null) {
      _hydrateFrom(loaded);
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          anyttyText(
            context,
            en: 'SELF-HOSTED RELAY',
            zh: '自建中转服务器 (Self-Hosted Relay)',
          ),
          style: TextStyle(
            color: palette.muted,
            fontSize: 11,
            fontWeight: FontWeight.w600,
          ),
        ),
        const SizedBox(height: 8),
        Container(
          key: const ValueKey('settings-self-relay-card'),
          clipBehavior: Clip.antiAlias,
          decoration: _settingsCardDecoration(context, palette),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              _SettingsRow(
                label: anyttyText(
                  context,
                  en: 'Enable self-hosted relay',
                  zh: '启用自建中转服务器',
                ),
                excludeLabelSemantics: true,
                child: Semantics(
                  label: anyttyText(
                    context,
                    en: 'Enable self-hosted relay',
                    zh: '启用自建中转服务器',
                  ),
                  child: Switch.adaptive(
                    key: const ValueKey('self-relay-enabled-switch'),
                    value: _enabled,
                    activeTrackColor: palette.accent,
                    onChanged: _saving
                        ? null
                        : (value) => setState(() {
                            _enabled = value;
                            _errorText = null;
                          }),
                  ),
                ),
              ),
              _SettingsDivider(color: palette.border),
              Padding(
                padding: const EdgeInsets.all(16),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    TextField(
                      key: const ValueKey('self-relay-endpoint-field'),
                      controller: _endpointController,
                      enabled: !_saving,
                      keyboardType: TextInputType.url,
                      autocorrect: false,
                      decoration: InputDecoration(
                        labelText: anyttyText(
                          context,
                          en: 'Relay endpoint (host:port)',
                          zh: '中转地址 (host:port)',
                        ),
                        hintText: 'relay.example.com:41102',
                        isDense: true,
                        border: const OutlineInputBorder(),
                      ),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      key: const ValueKey('self-relay-token-field'),
                      controller: _tokenController,
                      enabled: !_saving,
                      obscureText: _obscureToken,
                      autocorrect: false,
                      enableSuggestions: false,
                      decoration: InputDecoration(
                        labelText: anyttyText(
                          context,
                          en: 'Bearer token (optional)',
                          zh: '访问令牌 Token（可选）',
                        ),
                        isDense: true,
                        border: const OutlineInputBorder(),
                        suffixIcon: IconButton(
                          tooltip: _obscureToken
                              ? anyttyText(context, en: 'Show token', zh: '显示令牌')
                              : anyttyText(context, en: 'Hide token', zh: '隐藏令牌'),
                          onPressed: () =>
                              setState(() => _obscureToken = !_obscureToken),
                          icon: Icon(
                            _obscureToken
                                ? Icons.visibility_outlined
                                : Icons.visibility_off_outlined,
                            size: 18,
                          ),
                        ),
                      ),
                    ),
                    const SizedBox(height: 8),
                    Text(
                      'anytty relay serve --listen :41102 --token <token>',
                      style: TextStyle(
                        fontFamily: 'JetBrainsMonoNerd',
                        color: palette.muted,
                        fontSize: 11,
                      ),
                    ),
                    if (_errorText != null) ...[
                      const SizedBox(height: 8),
                      Text(
                        _errorText!,
                        key: const ValueKey('self-relay-error-text'),
                        style: TextStyle(color: palette.danger, fontSize: 12),
                      ),
                    ],
                    const SizedBox(height: 12),
                    Row(
                      children: [
                        Expanded(
                          child: FilledButton(
                            key: const ValueKey('self-relay-save-button'),
                            onPressed: _saving ? null : _save,
                            child: Text(
                              anyttyText(context, en: 'Save', zh: '保存'),
                            ),
                          ),
                        ),
                        const SizedBox(width: 10),
                        OutlinedButton(
                          key: const ValueKey('self-relay-clear-button'),
                          onPressed: _saving ? null : _clear,
                          child: Text(
                            anyttyText(context, en: 'Clear', zh: '清除'),
                          ),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}
