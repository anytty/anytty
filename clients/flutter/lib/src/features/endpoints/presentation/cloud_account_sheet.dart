import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../app/anytty_localizations.dart';
import '../../../app/anytty_theme.dart';
import '../../../app/providers.dart';
import '../../../generated/proto/bindingpb/client_binding.pb.dart';
import '../data/cloud_account_repository.dart';
import '../data/endpoint_repository.dart' show AnyttyOperationException;

const String defaultCloudControllerOrigin = 'https://cloud.anytty.com';

final Uri cloudRegisterUri = Uri.parse(
  'https://cloud.anytty.com/login?mode=register',
);
final Uri cloudForgotPasswordUri = Uri.parse(
  'https://cloud.anytty.com/forgot-password',
);
final Uri cloudSubscriptionUri = Uri.parse(
  'https://cloud.anytty.com/app/subscription',
);

final RegExp _controlCharsPattern = RegExp(r'[\x00-\x1f\x7f]');
final RegExp _strictHyphenCodePattern = RegExp(r'^[A-Z0-9]{4}-[A-Z0-9]{4}$');
final RegExp _generalDeviceCodePattern = RegExp(
  r'^[A-Z0-9][A-Z0-9-]{4,18}[A-Z0-9]$',
);

bool _isLoopbackHost(String host) {
  final normalized = host.trim().toLowerCase();
  return normalized == 'localhost' ||
      normalized == '127.0.0.1' ||
      normalized == '::1';
}

/// Returns the active Cloud Controller origin for the signed-in account, or
/// [defaultCloudControllerOrigin] when signed out or unset.
String resolveActiveCloudOrigin(CloudAccountStatusResult? status) {
  final origin = status?.signedIn == true
      ? status!.controllerOrigin.trim()
      : '';
  return origin.isNotEmpty ? origin : defaultCloudControllerOrigin;
}

Uri? _parseAllowedOrigin(String rawOrigin) {
  final trimmed = rawOrigin.trim();
  if (trimmed.isEmpty) return null;
  final uri = Uri.tryParse(trimmed);
  if (uri == null || uri.userInfo.isNotEmpty || uri.host.trim().isEmpty) {
    return null;
  }
  final scheme = uri.scheme.toLowerCase();
  if (scheme == 'https') return uri;
  if (scheme == 'http' && _isLoopbackHost(uri.host)) return uri;
  return null;
}

/// Parses a Cloud Device Code login QR payload such as
/// `https://cloud.anytty.com/app/activate?code=ABCD-EFGH` or
/// `anytty://activate?code=ABCD-EFGH`.
///
/// For `https://` (or loopback `http://`) URIs, `uri.origin` MUST exactly match
/// [expectedOrigin] (defaulting to `https://cloud.anytty.com`); arbitrary
/// third-party hosts are rejected.
///
/// Returns the normalized uppercase confirmation code, or `null` if [raw] is
/// not a valid Cloud device-login QR URI for [expectedOrigin].
String? parseCloudDeviceLoginCode(
  String raw, {
  String expectedOrigin = defaultCloudControllerOrigin,
}) {
  if (raw.isEmpty || _controlCharsPattern.hasMatch(raw)) {
    return null;
  }
  final trimmed = raw.trim();
  if (trimmed.isEmpty) return null;

  final expectedUri = _parseAllowedOrigin(expectedOrigin);
  if (expectedUri == null) return null;

  final uri = Uri.tryParse(trimmed);
  if (uri == null || uri.userInfo.isNotEmpty) return null;

  final scheme = uri.scheme.toLowerCase();
  if (scheme == 'https' || (scheme == 'http' && _isLoopbackHost(uri.host))) {
    if (uri.host.trim().isEmpty) return null;
    if (uri.origin != expectedUri.origin) return null;
    final path = uri.path.endsWith('/') && uri.path.length > 1
        ? uri.path.substring(0, uri.path.length - 1)
        : uri.path;
    if (path != '/app/activate') return null;
  } else if (scheme == 'anytty') {
    if (uri.host.toLowerCase() != 'activate') return null;
    if (uri.path.isNotEmpty && uri.path != '/') return null;
  } else {
    return null;
  }

  final codes = uri.queryParametersAll['code'];
  if (codes == null || codes.length != 1) return null;
  final candidate = codes.single;
  if (candidate.isEmpty ||
      _controlCharsPattern.hasMatch(candidate) ||
      candidate != candidate.trim() ||
      RegExp(r'\s').hasMatch(candidate)) {
    return null;
  }
  final normalized = candidate.toUpperCase();
  if (normalized.contains('--')) return null;
  if (!_strictHyphenCodePattern.hasMatch(normalized) &&
      !_generalDeviceCodePattern.hasMatch(normalized)) {
    return null;
  }
  return normalized;
}

/// Returns true when a validated Cloud device-login QR URI explicitly targets
/// browser/web sign-in (`client=web`).
bool isWebClientLoginQr(String raw) {
  final uri = Uri.tryParse(raw.trim());
  if (uri == null) return false;
  return (uri.queryParameters['client'] ?? '').trim().toLowerCase() == 'web';
}

/// Opens the native Email + Password login bottom sheet for optional AnyTTY
/// Cloud sign-in. Returns true if sign-in succeeded.
Future<bool> showCloudAccountLoginSheet(BuildContext context) async {
  final result = await showModalBottomSheet<bool>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    showDragHandle: true,
    builder: (context) => const CloudAccountLoginSheet(),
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

/// Handles a scanned Cloud device-login confirmation code.
///
/// Returns `true` when the user completed an approve or deny action, or `false`
/// if the flow was cancelled or dismissed without taking action.
Future<bool> handleCloudDeviceLoginQr(
  BuildContext context,
  ProviderContainer container,
  String userCode, {
  bool isWebClient = false,
}) async {
  final messenger = ScaffoldMessenger.maybeOf(context);
  var status = container.read(cloudAccountStatusProvider).valueOrNull;
  if (status == null || !status.signedIn) {
    try {
      status = await container.read(cloudAccountStatusProvider.future);
    } catch (_) {
      status = null;
    }
  }
  if (!context.mounted) return false;

  if (status == null || !status.signedIn) {
    final shouldSignIn = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        key: const ValueKey('cloud-device-sign-in-required-dialog'),
        title: Text(
          anyttyText(
            dialogContext,
            en: 'Sign in required',
            zh: '请先登录 AnyTTY Cloud',
          ),
        ),
        content: Text(
          anyttyText(
            dialogContext,
            en: 'Sign in to AnyTTY Cloud on this phone first to authorize device sign-in ($userCode).',
            zh: '请先在此手机上登录 AnyTTY Cloud 账号，再授权设备登录（确认码：$userCode）。',
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: Text(anyttyText(dialogContext, en: 'Cancel', zh: '取消')),
          ),
          FilledButton(
            key: const ValueKey('cloud-device-open-login'),
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: Text(anyttyText(dialogContext, en: 'Sign in', zh: '去登录')),
          ),
        ],
      ),
    );
    if (shouldSignIn != true || !context.mounted) return false;
    final loggedIn = await showCloudAccountLoginSheet(context);
    if (!loggedIn || !context.mounted) return false;
    try {
      status = await container.read(cloudAccountStatusProvider.future);
    } catch (_) {
      status = container.read(cloudAccountStatusProvider).valueOrNull;
    }
    if (!context.mounted) return false;
  }

  final accountDisplay = _formatCloudAccountSummary(status);
  final targetOrigin = resolveActiveCloudOrigin(status);

  final decision = await showDialog<bool>(
    context: context,
    builder: (dialogContext) {
      final palette = AnyttyPalette.of(dialogContext);
      return AlertDialog(
        key: const ValueKey('cloud-device-approve-dialog'),
        title: Text(
          isWebClient
              ? anyttyText(
                  dialogContext,
                  en: 'Authorize web sign-in?',
                  zh: '确认授权网页端登录？',
                )
              : anyttyText(
                  dialogContext,
                  en: 'Authorize device sign-in?',
                  zh: '确认授权设备登录？',
                ),
        ),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
              decoration: BoxDecoration(
                color: palette.surface,
                borderRadius: BorderRadius.circular(10),
                border: Border.all(color: palette.border),
              ),
              child: Text(
                userCode,
                key: const ValueKey('cloud-device-approve-code'),
                textAlign: TextAlign.center,
                style: const TextStyle(
                  fontFamily: 'JetBrainsMonoNerd',
                  fontSize: 22,
                  fontWeight: FontWeight.w700,
                  letterSpacing: 2,
                ),
              ),
            ),
            const SizedBox(height: 12),
            if (accountDisplay.isNotEmpty) ...[
              Text(
                anyttyText(
                  dialogContext,
                  en: 'Account: $accountDisplay',
                  zh: '登录账号：$accountDisplay',
                ),
                key: const ValueKey('cloud-device-approve-account'),
                style: const TextStyle(
                  fontSize: 13,
                  fontWeight: FontWeight.w600,
                ),
              ),
              const SizedBox(height: 4),
            ],
            Text(
              anyttyText(
                dialogContext,
                en: 'Cloud service: $targetOrigin',
                zh: '目标服务：$targetOrigin',
              ),
              key: const ValueKey('cloud-device-approve-origin'),
              style: TextStyle(color: palette.muted, fontSize: 12),
            ),
            const SizedBox(height: 10),
            Text(
              isWebClient
                  ? anyttyText(
                      dialogContext,
                      en: 'Only approve if you just scanned the QR code on the AnyTTY Cloud sign-in page.',
                      zh: '仅当您刚刚在浏览器打开 AnyTTY Cloud 登录页扫码时点击确认。',
                    )
                  : anyttyText(
                      dialogContext,
                      en: 'Only approve if you just ran `anytty cloud login` on your computer.',
                      zh: '仅当您刚刚在电脑上发起登录时点击确认。',
                    ),
              style: TextStyle(color: palette.muted, fontSize: 13, height: 1.4),
            ),
          ],
        ),
        actions: [
          TextButton(
            key: const ValueKey('cloud-device-deny-button'),
            style: TextButton.styleFrom(foregroundColor: palette.danger),
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: Text(anyttyText(dialogContext, en: 'Deny', zh: '拒绝')),
          ),
          FilledButton(
            key: const ValueKey('cloud-device-approve-button'),
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: Text(anyttyText(dialogContext, en: 'Approve', zh: '确认登录')),
          ),
        ],
      );
    },
  );
  if (decision == null || !context.mounted) return false;

  final approveMessage = isWebClient
      ? anyttyText(context, en: 'Web sign-in approved', zh: '已授权网页端登录')
      : anyttyText(context, en: 'Device sign-in approved', zh: '已授权该设备登录');
  final denyMessage = isWebClient
      ? anyttyText(context, en: 'Web sign-in denied', zh: '已拒绝网页端登录请求')
      : anyttyText(context, en: 'Device sign-in denied', zh: '已拒绝该登录请求');
  final repo = await container.read(cloudAccountRepositoryProvider.future);
  await repo.approveDeviceLogin(userCode: userCode, allow: decision);
  if (messenger != null && messenger.mounted) {
    messenger
      ..hideCurrentSnackBar()
      ..showSnackBar(
        SnackBar(content: Text(decision ? approveMessage : denyMessage)),
      );
  }
  return true;
}

String _formatCloudAccountSummary(CloudAccountStatusResult? status) {
  if (status == null) return '';
  final displayName = status.displayName.trim();
  final email = status.email.trim();
  if (displayName.isNotEmpty && email.isNotEmpty && displayName != email) {
    return '$displayName ($email)';
  }
  if (email.isNotEmpty) return email;
  if (displayName.isNotEmpty) return displayName;
  return status.accountId.trim();
}

final class CloudAccountLoginSheet extends ConsumerStatefulWidget {
  const CloudAccountLoginSheet({super.key});

  @override
  ConsumerState<CloudAccountLoginSheet> createState() =>
      _CloudAccountLoginSheetState();
}

final class _CloudAccountLoginSheetState
    extends ConsumerState<CloudAccountLoginSheet> {
  final _emailController = TextEditingController();
  final _passwordController = TextEditingController();
  final _passwordFocusNode = FocusNode(debugLabel: 'cloud-login-password');
  bool _obscurePassword = true;
  bool _submitting = false;
  String? _error;

  @override
  void dispose() {
    _emailController.dispose();
    _passwordController.dispose();
    _passwordFocusNode.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (_submitting) return;
    final login = _emailController.text.trim();
    final password = _passwordController.text;
    if (login.isEmpty || password.isEmpty) {
      setState(() {
        _error = anyttyText(
          context,
          en: 'Please enter both email and password.',
          zh: '请输入邮箱和密码。',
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
      final repo = await container.read(cloudAccountRepositoryProvider.future);
      await repo.loginWithPassword(login: login, password: password);
      container.invalidate(cloudAccountStatusProvider);
      // Trigger non-blocking background pre-sync of same-account devices using
      // the captured ProviderContainer so disposal of this sheet never triggers
      // a WidgetRef-after-dispose error.
      unawaited(_backgroundSyncAfterLogin(container, repo));
      if (mounted) {
        Navigator.of(context).pop(true);
      }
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

  Future<void> _openExternal(Uri uri) async {
    final container = ProviderScope.containerOf(context, listen: false);
    try {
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
    return SingleChildScrollView(
      padding: EdgeInsets.fromLTRB(
        20,
        4,
        20,
        24 + MediaQuery.viewInsetsOf(context).bottom,
      ),
      child: AutofillGroup(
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
            TextField(
              key: const ValueKey('cloud-login-email-field'),
              controller: _emailController,
              enabled: !_submitting,
              keyboardType: TextInputType.emailAddress,
              textInputAction: TextInputAction.next,
              autofillHints: const [AutofillHints.email],
              autocorrect: false,
              enableSuggestions: false,
              onChanged: (_) {
                if (_error != null) setState(() => _error = null);
              },
              onSubmitted: (_) => _passwordFocusNode.requestFocus(),
              decoration: InputDecoration(
                labelText: anyttyText(context, en: 'Email', zh: '邮箱'),
                hintText: 'you@example.com',
                border: const OutlineInputBorder(),
              ),
            ),
            const SizedBox(height: 12),
            TextField(
              key: const ValueKey('cloud-login-password-field'),
              controller: _passwordController,
              focusNode: _passwordFocusNode,
              enabled: !_submitting,
              obscureText: _obscurePassword,
              textInputAction: TextInputAction.done,
              autofillHints: const [AutofillHints.password],
              autocorrect: false,
              enableSuggestions: false,
              onChanged: (_) {
                if (_error != null) setState(() => _error = null);
              },
              onSubmitted: (_) => _submit(),
              decoration: InputDecoration(
                labelText: anyttyText(context, en: 'Password', zh: '密码'),
                border: const OutlineInputBorder(),
                suffixIcon: IconButton(
                  key: const ValueKey('cloud-login-password-toggle'),
                  tooltip: _obscurePassword
                      ? anyttyText(context, en: 'Show password', zh: '显示密码')
                      : anyttyText(context, en: 'Hide password', zh: '隐藏密码'),
                  onPressed: _submitting
                      ? null
                      : () =>
                            setState(() => _obscurePassword = !_obscurePassword),
                  icon: Icon(
                    _obscurePassword
                        ? Icons.visibility_outlined
                        : Icons.visibility_off_outlined,
                    size: 19,
                  ),
                ),
              ),
            ),
            if (_error != null) ...[
              const SizedBox(height: 12),
              Container(
                key: const ValueKey('cloud-login-error'),
                padding: const EdgeInsets.all(12),
                decoration: BoxDecoration(
                  color: palette.surface,
                  borderRadius: BorderRadius.circular(10),
                  border: Border.all(
                    color: palette.danger.withValues(alpha: 0.5),
                  ),
                ),
                child: Text(
                  _error!,
                  style: TextStyle(color: palette.danger, fontSize: 13),
                ),
              ),
            ],
            const SizedBox(height: 16),
            FilledButton(
              key: const ValueKey('cloud-login-submit'),
              onPressed: _submitting ? null : _submit,
              child: _submitting
                  ? const SizedBox.square(
                      dimension: 18,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : Text(anyttyText(context, en: 'Sign in', zh: '登录')),
            ),
            const SizedBox(height: 8),
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                TextButton(
                  key: const ValueKey('cloud-login-register-link'),
                  onPressed: _submitting
                      ? null
                      : () => _openExternal(cloudRegisterUri),
                  child: Text(
                    anyttyText(context, en: 'Create account', zh: '注册账号'),
                  ),
                ),
                TextButton(
                  key: const ValueKey('cloud-login-forgot-password-link'),
                  onPressed: _submitting
                      ? null
                      : () => _openExternal(cloudForgotPasswordUri),
                  child: Text(
                    anyttyText(context, en: 'Forgot password?', zh: '忘记密码'),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 4),
            TextButton(
              key: const ValueKey('cloud-login-cancel'),
              onPressed: _submitting
                  ? null
                  : () => Navigator.of(context).pop(false),
              child: Text(anyttyText(context, en: 'Cancel', zh: '取消')),
            ),
          ],
        ),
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
          const SizedBox(height: 8),
          TextButton.icon(
            key: const ValueKey('cloud-account-manage-subscription'),
            onPressed: _syncing || _signingOut ? null : _manageSubscription,
            icon: const Icon(Icons.open_in_new_rounded, size: 16),
            label: Text(
              anyttyText(context, en: 'Manage subscription', zh: '管理订阅'),
            ),
          ),
          const SizedBox(height: 6),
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
