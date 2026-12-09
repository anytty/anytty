import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../app/anytty_localizations.dart';
import '../../../app/anytty_theme.dart';
import '../../../app/providers.dart';
import '../../../generated/proto/bindingpb/client_binding.pb.dart';
import '../../../native/binding_operation.dart';
import '../data/cloud_account_repository.dart';

/// Opens the Device Code login bottom sheet for optional AnyTTY Cloud sign-in.
/// Returns true if sign-in succeeded.
Future<bool> showCloudAccountLoginSheet(
  BuildContext context, {
  Duration? pollIntervalOverride,
}) async {
  final result = await showModalBottomSheet<bool>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    showDragHandle: true,
    builder: (context) =>
        CloudAccountLoginSheet(pollIntervalOverride: pollIntervalOverride),
  );
  return result == true;
}

/// Opens the signed-in AnyTTY Cloud account management bottom sheet.
Future<void> showCloudAccountPanelSheet(BuildContext context) {
  return showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    showDragHandle: true,
    builder: (context) => const CloudAccountPanelSheet(),
  );
}

final class CloudAccountLoginSheet extends ConsumerStatefulWidget {
  const CloudAccountLoginSheet({super.key, this.pollIntervalOverride});

  final Duration? pollIntervalOverride;

  @override
  ConsumerState<CloudAccountLoginSheet> createState() =>
      _CloudAccountLoginSheetState();
}

final class _CloudAccountLoginSheetState
    extends ConsumerState<CloudAccountLoginSheet> {
  CloudAccountLoginStartResult? _start;
  String? _error;
  String _pollState = 'starting';
  bool _busy = true;
  Completer<void>? _cancelPoll;
  Timer? _pollTimer;
  Completer<void>? _pollWait;
  bool _disposed = false;

  @override
  void initState() {
    super.initState();
    unawaited(_beginLogin());
  }

  @override
  void dispose() {
    _disposed = true;
    _cancelActivePoll();
    super.dispose();
  }

  void _cancelActivePoll() {
    _pollTimer?.cancel();
    _pollTimer = null;
    final wait = _pollWait;
    if (wait != null && !wait.isCompleted) {
      wait.complete();
    }
    _pollWait = null;
    final cancel = _cancelPoll;
    if (cancel != null && !cancel.isCompleted) {
      cancel.complete();
    }
    _cancelPoll = null;
  }

  Future<void> _waitPollInterval(Duration interval, Completer<void> cancel) {
    if (_disposed || cancel.isCompleted) return Future<void>.value();
    final wait = Completer<void>();
    _pollWait = wait;
    _pollTimer?.cancel();
    _pollTimer = Timer(interval, () {
      _pollTimer = null;
      if (identical(_pollWait, wait)) _pollWait = null;
      if (!wait.isCompleted) wait.complete();
    });
    return wait.future;
  }

  Future<void> _beginLogin() async {
    _cancelActivePoll();
    if (!mounted) return;
    final container = ProviderScope.containerOf(context, listen: false);
    setState(() {
      _busy = true;
      _error = null;
      _start = null;
      _pollState = 'starting';
    });
    try {
      final repo = await container.read(cloudAccountRepositoryProvider.future);
      final started = await repo.startLogin();
      if (!mounted || _disposed) return;
      setState(() {
        _start = started;
        _busy = false;
        _pollState = 'pending';
      });
      unawaited(_pollLoop(container, repo, started));
    } catch (error) {
      if (!mounted || _disposed) return;
      setState(() {
        _busy = false;
        _error = error.toString();
        _pollState = 'error';
      });
    }
  }

  Future<void> _pollLoop(
    ProviderContainer container,
    CloudAccountRepositoryApi repo,
    CloudAccountLoginStartResult started,
  ) async {
    final cancel = Completer<void>();
    _cancelPoll = cancel;
    var interval =
        widget.pollIntervalOverride ??
        Duration(
          seconds: started.intervalSeconds > 0 ? started.intervalSeconds : 5,
        );

    while (!_disposed && mounted && !cancel.isCompleted) {
      await _waitPollInterval(interval, cancel);
      if (_disposed || !mounted || cancel.isCompleted) return;
      try {
        final poll = await repo.pollLogin(
          deviceCode: started.deviceCode,
          controllerOrigin: started.controllerOrigin,
          cancelWhen: cancel.future,
        );
        if (_disposed || !mounted || cancel.isCompleted) return;
        switch (poll.status) {
          case 'pending':
            if (widget.pollIntervalOverride == null &&
                poll.intervalSeconds > 0) {
              interval = Duration(seconds: poll.intervalSeconds);
            }
          case 'slow_down':
            if (widget.pollIntervalOverride == null) {
              final nextSeconds = poll.intervalSeconds > 0
                  ? poll.intervalSeconds
                  : (interval.inSeconds + 5);
              interval = Duration(seconds: nextSeconds);
            }
          case 'approved':
            setState(() => _pollState = 'approved');
            container.invalidate(cloudAccountStatusProvider);
            // Trigger non-blocking background pre-sync of same-account devices
            // using the captured ProviderContainer so disposal of this sheet
            // never triggers a WidgetRef-after-dispose error.
            unawaited(_backgroundSyncAfterLogin(container, repo));
            if (mounted) {
              Navigator.of(context).pop(true);
            }
            return;
          case 'denied':
            setState(() {
              _pollState = 'denied';
              _error = anyttyText(
                context,
                en: 'Login request was denied in the browser.',
                zh: '浏览器中已拒绝此次登录授权。',
              );
            });
            return;
          case 'expired':
            setState(() {
              _pollState = 'expired';
              _error = anyttyText(
                context,
                en: 'Authorization code expired. Please try again.',
                zh: '授权码已过期，请重试。',
              );
            });
            return;
          default:
            break;
        }
      } on BindingOperationCancelledException {
        return;
      } catch (error) {
        if (_disposed || !mounted || cancel.isCompleted) return;
        setState(() {
          _pollState = 'error';
          _error = error.toString();
        });
        return;
      }
    }
  }

  static Future<void> _backgroundSyncAfterLogin(
    ProviderContainer container,
    CloudAccountRepositoryApi repo,
  ) async {
    try {
      await repo.syncDevices();
    } catch (_) {
      // Non-blocking best-effort sync; user can also retry manually.
    } finally {
      container.invalidate(endpointRegistryProvider);
      container.invalidate(cloudAccountStatusProvider);
    }
  }

  Future<void> _copyCode(String code) async {
    await Clipboard.setData(ClipboardData(text: code));
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(
          anyttyText(
            context,
            en: 'Confirmation code copied',
            zh: '已复制确认码',
          ),
        ),
      ),
    );
  }

  static bool isAllowedVerificationUri(Uri uri) {
    final scheme = uri.scheme.toLowerCase();
    final host = uri.host.trim().toLowerCase();
    if (host.isEmpty || uri.userInfo.isNotEmpty) return false;
    if (scheme == 'https') return true;
    if (scheme == 'http') {
      return host == 'localhost' || host == '127.0.0.1' || host == '::1';
    }
    return false;
  }

  Future<void> _openBrowser(String rawUri) async {
    final container = ProviderScope.containerOf(context, listen: false);
    try {
      final uri = Uri.parse(rawUri.trim());
      if (!isAllowedVerificationUri(uri)) {
        throw const FormatException(
          'Verification URI must use https (or http on loopback only)',
        );
      }
      await container.read(externalUriLauncherProvider).open(uri);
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

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final started = _start;
    return SingleChildScrollView(
      padding: EdgeInsets.fromLTRB(
        20,
        4,
        20,
        24 + MediaQuery.viewInsetsOf(context).bottom,
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Icon(Icons.cloud_outlined, color: palette.accent, size: 22),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  anyttyText(
                    context,
                    en: 'Sign in to AnyTTY Cloud',
                    zh: '登录 AnyTTY Cloud',
                  ),
                  style: const TextStyle(
                    fontSize: 18,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 6),
          Text(
            anyttyText(
              context,
              en: 'Optional. Automatically sync devices under your account while keeping offline LAN and QR pairings.',
              zh: '可选登录。自动同步同账号在线设备并预缓存离线凭据，不影响局域网和扫码配对。',
            ),
            style: TextStyle(color: palette.muted, fontSize: 13, height: 1.35),
          ),
          const SizedBox(height: 18),
          if (_busy) ...[
            const Padding(
              padding: EdgeInsets.symmetric(vertical: 28),
              child: Center(child: CircularProgressIndicator()),
            ),
          ] else if (started != null && _error == null) ...[
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 16),
              decoration: BoxDecoration(
                color: palette.surface,
                borderRadius: BorderRadius.circular(12),
                border: Border.all(color: palette.border),
              ),
              child: Column(
                children: [
                  Text(
                    anyttyText(
                      context,
                      en: 'Confirmation code',
                      zh: '确认码',
                    ),
                    style: TextStyle(
                      color: palette.muted,
                      fontSize: 12,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                  const SizedBox(height: 8),
                  Row(
                    mainAxisAlignment: MainAxisAlignment.center,
                    children: [
                      SelectableText(
                        started.userCode,
                        key: const ValueKey('cloud-login-user-code'),
                        style: const TextStyle(
                          fontFamily: 'JetBrainsMonoNerd',
                          fontSize: 24,
                          fontWeight: FontWeight.w700,
                          letterSpacing: 2,
                        ),
                      ),
                      const SizedBox(width: 8),
                      IconButton(
                        key: const ValueKey('cloud-login-copy-code'),
                        tooltip: anyttyText(
                          context,
                          en: 'Copy code',
                          zh: '复制确认码',
                        ),
                        onPressed: () => _copyCode(started.userCode),
                        icon: const Icon(Icons.copy_rounded, size: 19),
                      ),
                    ],
                  ),
                  const SizedBox(height: 6),
                  Text(
                    started.verificationUri,
                    textAlign: TextAlign.center,
                    style: TextStyle(
                      color: palette.muted,
                      fontSize: 12,
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(height: 14),
            FilledButton.icon(
              key: const ValueKey('cloud-login-open-browser'),
              onPressed: () => _openBrowser(started.verificationUri),
              icon: const Icon(Icons.open_in_browser_rounded, size: 19),
              label: Text(
                anyttyText(
                  context,
                  en: 'Open browser to authorize',
                  zh: '在浏览器中打开授权',
                ),
              ),
            ),
            const SizedBox(height: 14),
            Row(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                SizedBox.square(
                  dimension: 15,
                  child: CircularProgressIndicator(
                    strokeWidth: 2,
                    color: palette.accent,
                  ),
                ),
                const SizedBox(width: 8),
                Text(
                  _pollState == 'approved'
                      ? anyttyText(
                          context,
                          en: 'Approved! Syncing devices…',
                          zh: '授权成功，正在同步设备…',
                        )
                      : anyttyText(
                          context,
                          en: 'Waiting for browser authorization…',
                          zh: '等待浏览器完成授权…',
                        ),
                  style: TextStyle(color: palette.muted, fontSize: 12),
                ),
              ],
            ),
          ] else ...[
            Container(
              padding: const EdgeInsets.all(14),
              decoration: BoxDecoration(
                color: palette.surface,
                borderRadius: BorderRadius.circular(10),
                border: Border.all(color: palette.danger.withValues(alpha: 0.5)),
              ),
              child: Text(
                _error ??
                    anyttyText(
                      context,
                      en: 'Could not start Cloud login.',
                      zh: '无法发起 Cloud 登录。',
                    ),
                style: TextStyle(color: palette.danger, fontSize: 13),
              ),
            ),
            const SizedBox(height: 12),
            FilledButton(
              key: const ValueKey('cloud-login-retry'),
              onPressed: _beginLogin,
              child: Text(anyttyText(context, en: 'Try again', zh: '重试')),
            ),
          ],
          const SizedBox(height: 10),
          TextButton(
            key: const ValueKey('cloud-login-cancel'),
            onPressed: () {
              _cancelActivePoll();
              Navigator.of(context).pop(false);
            },
            child: Text(anyttyText(context, en: 'Cancel', zh: '取消')),
          ),
        ],
      ),
    );
  }
}

final class CloudAccountPanelSheet extends ConsumerStatefulWidget {
  const CloudAccountPanelSheet({super.key});

  @override
  ConsumerState<CloudAccountPanelSheet> createState() =>
      _CloudAccountPanelSheetState();
}

final class _CloudAccountPanelSheetState
    extends ConsumerState<CloudAccountPanelSheet> {
  bool _syncing = false;
  bool _signingOut = false;
  String? _syncMessage;

  Future<void> _syncNow() async {
    if (_syncing || _signingOut) return;
    final container = ProviderScope.containerOf(context, listen: false);
    setState(() {
      _syncing = true;
      _syncMessage = null;
    });
    try {
      final repo = await container.read(cloudAccountRepositoryProvider.future);
      final result = await repo.syncDevices();
      container.invalidate(endpointRegistryProvider);
      container.invalidate(cloudAccountStatusProvider);
      if (!mounted) return;
      final totalSynced = result.pairedCount + result.alreadySyncedCount;
      setState(() {
        _syncMessage = anyttyText(
          context,
          en: 'Synced $totalSynced device(s) (${result.pairedCount} new, ${result.offlineCount} offline)',
          zh: '已同步 $totalSynced 台设备（新增 ${result.pairedCount} 台，离线 ${result.offlineCount} 台）',
        );
      });
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _syncMessage =
            '${anyttyText(context, en: 'Sync failed', zh: '同步失败')}: $error';
      });
    } finally {
      if (mounted) setState(() => _syncing = false);
    }
  }

  Future<void> _signOut() async {
    if (_signingOut || _syncing) return;
    final container = ProviderScope.containerOf(context, listen: false);
    final messenger = ScaffoldMessenger.maybeOf(context);
    setState(() => _signingOut = true);
    try {
      final repo = await container.read(cloudAccountRepositoryProvider.future);
      final result = await repo.logout();
      container.invalidate(cloudAccountStatusProvider);
      container.invalidate(endpointRegistryProvider);
      if (!mounted) return;
      final message = anyttyText(
        context,
        en: 'Signed out (${result.removedEndpoints} Cloud device(s) cleared; offline pairings kept)',
        zh: '已退出登录（已清理 ${result.removedEndpoints} 台 Cloud 设备，离线配对已保留）',
      );
      Navigator.of(context).pop();
      messenger?.showSnackBar(SnackBar(content: Text(message)));
    } catch (error) {
      if (!mounted) return;
      messenger?.showSnackBar(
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
    final status = ref.watch(cloudAccountStatusProvider).valueOrNull;
    final primaryName = (status?.displayName.trim().isNotEmpty ?? false)
        ? status!.displayName.trim()
        : (status?.email.trim().isNotEmpty ?? false)
        ? status!.email.trim()
        : (status?.accountId ?? '');
    final email = status?.email.trim() ?? '';

    return SingleChildScrollView(
      padding: EdgeInsets.fromLTRB(
        20,
        4,
        20,
        24 + MediaQuery.viewInsetsOf(context).bottom,
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Icon(Icons.cloud_done_rounded, color: palette.success, size: 22),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  anyttyText(
                    context,
                    en: 'AnyTTY Cloud Account',
                    zh: 'AnyTTY Cloud 账号',
                  ),
                  style: const TextStyle(
                    fontSize: 18,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 14),
          Container(
            padding: const EdgeInsets.all(14),
            decoration: BoxDecoration(
              color: palette.surface,
              borderRadius: BorderRadius.circular(12),
              border: Border.all(color: palette.border),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  primaryName,
                  key: const ValueKey('cloud-account-primary-name'),
                  style: const TextStyle(
                    fontSize: 15,
                    fontWeight: FontWeight.w700,
                  ),
                ),
                if (email.isNotEmpty && email != primaryName) ...[
                  const SizedBox(height: 2),
                  Text(
                    email,
                    style: TextStyle(color: palette.muted, fontSize: 13),
                  ),
                ],
                const SizedBox(height: 10),
                Wrap(
                  spacing: 12,
                  runSpacing: 6,
                  children: [
                    _StatusChip(
                      label: anyttyText(
                        context,
                        en: 'Synced: ${status?.syncedDeviceCount ?? 0}',
                        zh: '已同步：${status?.syncedDeviceCount ?? 0} 台',
                      ),
                      color: palette.success,
                    ),
                    _StatusChip(
                      label: anyttyText(
                        context,
                        en: 'Offline: ${status?.offlineDeviceCount ?? 0}',
                        zh: '离线：${status?.offlineDeviceCount ?? 0} 台',
                      ),
                      color: palette.muted,
                    ),
                  ],
                ),
              ],
            ),
          ),
          if (_syncMessage != null) ...[
            const SizedBox(height: 10),
            Text(
              _syncMessage!,
              key: const ValueKey('cloud-account-sync-message'),
              style: TextStyle(color: palette.muted, fontSize: 12),
            ),
          ],
          const SizedBox(height: 14),
          FilledButton.icon(
            key: const ValueKey('cloud-account-sync-now'),
            onPressed: _syncing || _signingOut ? null : _syncNow,
            icon: _syncing
                ? const SizedBox.square(
                    dimension: 16,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : const Icon(Icons.sync_rounded, size: 19),
            label: Text(
              _syncing
                  ? anyttyText(context, en: 'Syncing devices…', zh: '正在同步设备…')
                  : anyttyText(context, en: 'Sync devices now', zh: '立即同步设备'),
            ),
          ),
          const SizedBox(height: 10),
          OutlinedButton.icon(
            key: const ValueKey('cloud-account-sign-out'),
            onPressed: _syncing || _signingOut ? null : _signOut,
            style: OutlinedButton.styleFrom(
              foregroundColor: palette.danger,
              side: BorderSide(color: palette.danger.withValues(alpha: 0.45)),
            ),
            icon: _signingOut
                ? const SizedBox.square(
                    dimension: 16,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : const Icon(Icons.logout_rounded, size: 18),
            label: Text(
              anyttyText(context, en: 'Sign out', zh: '退出登录'),
            ),
          ),
          const SizedBox(height: 8),
          Text(
            anyttyText(
              context,
              en: 'Signing out removes Cloud-synced devices only. Offline LAN and QR pairings are kept.',
              zh: '退出登录仅移除 Cloud 同步设备，离线局域网与扫码配对的设备将被完整保留。',
            ),
            textAlign: TextAlign.center,
            style: TextStyle(color: palette.muted, fontSize: 12, height: 1.35),
          ),
        ],
      ),
    );
  }
}

final class _StatusChip extends StatelessWidget {
  const _StatusChip({required this.label, required this.color});

  final String label;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
      decoration: BoxDecoration(
        color: palette.background,
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: palette.border),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Container(
            width: 7,
            height: 7,
            decoration: BoxDecoration(color: color, shape: BoxShape.circle),
          ),
          const SizedBox(width: 6),
          Text(
            label,
            style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w600),
          ),
        ],
      ),
    );
  }
}
