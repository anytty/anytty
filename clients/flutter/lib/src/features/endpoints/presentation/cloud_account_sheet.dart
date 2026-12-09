import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../app/anytty_localizations.dart';
import '../../../app/anytty_theme.dart';
import '../../../app/providers.dart';
import '../../../generated/proto/bindingpb/client_binding.pb.dart';
import '../../../native/binding_operation.dart'
    show BindingOperationCancelledException;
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

/// Returns true when [uri] is a safe Cloud verification or OAuth authorize URL
/// (`https://` with non-empty host, or loopback `http://`, with no userInfo or
/// control characters).
bool isAllowedVerificationUri(Uri uri) {
  final raw = uri.toString();
  if (raw.isEmpty || _controlCharsPattern.hasMatch(raw)) return false;
  if (uri.userInfo.isNotEmpty || uri.host.trim().isEmpty) return false;
  final scheme = uri.scheme.toLowerCase();
  if (scheme == 'https') return true;
  if (scheme == 'http' && _isLoopbackHost(uri.host)) return true;
  return false;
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
  late final AppLifecycleListener _lifecycleListener;

  bool _obscurePassword = true;
  bool _submitting = false;
  bool _startingOAuth = false;
  bool _pollingNow = false;
  bool _pollingPaused = false;
  String? _error;

  String? _oauthProvider;
  String? _oauthDeviceCode;
  String? _oauthUserCode;
  String? _oauthControllerOrigin;
  Uri? _oauthAuthorizeUri;
  Timer? _pollTimer;
  Completer<void>? _pollCancel;
  int _oauthBaseIntervalSeconds = 2;
  int _pollIntervalSeconds = 2;
  int _consecutiveTransientErrors = 0;
  int _oauthAttemptGeneration = 0;

  static const int _maxPollIntervalSeconds = 15;
  static const int _maxTransientPollErrors = 5;

  bool get _busy => _submitting || _startingOAuth;

  @override
  void initState() {
    super.initState();
    _lifecycleListener = AppLifecycleListener(
      onResume: _handleAppResumed,
      onPause: _handleAppPaused,
      onHide: _handleAppPaused,
      onInactive: _handleAppPaused,
    );
  }

  @override
  void dispose() {
    _cancelOAuthResources();
    _lifecycleListener.dispose();
    _emailController.dispose();
    _passwordController.dispose();
    _passwordFocusNode.dispose();
    super.dispose();
  }

  void _cancelOAuthResources() {
    _oauthAttemptGeneration += 1;
    _pollTimer?.cancel();
    _pollTimer = null;
    final cancel = _pollCancel;
    _pollCancel = null;
    _pollingNow = false;
    _pollingPaused = false;
    if (cancel != null && !cancel.isCompleted) {
      cancel.complete();
    }
  }

  void _cancelOAuth({String? errorMessage}) {
    _cancelOAuthResources();
    if (!mounted) return;
    setState(() {
      _startingOAuth = false;
      _oauthProvider = null;
      _oauthDeviceCode = null;
      _oauthUserCode = null;
      _oauthControllerOrigin = null;
      _oauthAuthorizeUri = null;
      _oauthBaseIntervalSeconds = 2;
      _pollIntervalSeconds = 2;
      _consecutiveTransientErrors = 0;
      _error = errorMessage;
    });
  }

  void _handleAppPaused() {
    if (_oauthProvider == null) return;
    _pollingPaused = true;
    _pollTimer?.cancel();
    _pollTimer = null;
    final cancel = _pollCancel;
    _pollCancel = null;
    _pollingNow = false;
    if (cancel != null && !cancel.isCompleted) {
      cancel.complete();
    }
  }

  void _handleAppResumed() {
    _pollingPaused = false;
    if (!mounted || _oauthProvider == null || _pollingNow) return;
    _pollTimer?.cancel();
    _pollTimer = null;
    unawaited(_pollOnce());
  }

  void _scheduleNextPoll() {
    _pollTimer?.cancel();
    if (!mounted || _oauthProvider == null || _pollingPaused) return;
    final generation = _oauthAttemptGeneration;
    _pollTimer = Timer(Duration(seconds: _pollIntervalSeconds), () {
      if (!mounted ||
          generation != _oauthAttemptGeneration ||
          _pollingPaused) {
        return;
      }
      unawaited(_pollOnce());
    });
  }

  Future<void> _startOAuth(String provider) async {
    if (_busy || _oauthProvider != null) return;
    FocusManager.instance.primaryFocus?.unfocus();
    final container = ProviderScope.containerOf(context, listen: false);
    final generation = ++_oauthAttemptGeneration;
    setState(() {
      _startingOAuth = true;
      _error = null;
    });
    try {
      final repo = await container.read(cloudAccountRepositoryProvider.future);
      final started = await repo.startLogin();
      if (!mounted || generation != _oauthAttemptGeneration) return;
      final origin = started.controllerOrigin.trim().isNotEmpty
          ? started.controllerOrigin.trim()
          : defaultCloudControllerOrigin;
      final parsedOrigin = _parseAllowedOrigin(origin);
      final authorizeUri = parsedOrigin?.replace(
        path: '/api/auth/$provider/authorize',
        queryParameters: {'user_code': started.userCode},
      );
      if (authorizeUri == null || !isAllowedVerificationUri(authorizeUri)) {
        throw AnyttyOperationException(
          anyttyText(
            context,
            en: 'Authorization URL is not allowed.',
            zh: '授权地址不受支持。',
          ),
        );
      }
      final baseInterval = math.min(
        _maxPollIntervalSeconds,
        math.max(2, started.intervalSeconds),
      );
      await container.read(externalUriLauncherProvider).open(authorizeUri);
      if (!mounted || generation != _oauthAttemptGeneration) return;
      setState(() {
        _startingOAuth = false;
        _pollingPaused = false;
        _oauthProvider = provider;
        _oauthDeviceCode = started.deviceCode;
        _oauthUserCode = started.userCode;
        _oauthControllerOrigin = parsedOrigin!.origin;
        _oauthAuthorizeUri = authorizeUri;
        _oauthBaseIntervalSeconds = baseInterval;
        _pollIntervalSeconds = baseInterval;
        _consecutiveTransientErrors = 0;
      });
      _scheduleNextPoll();
    } catch (error) {
      if (!mounted || generation != _oauthAttemptGeneration) return;
      setState(() {
        _startingOAuth = false;
        _error = error is AnyttyOperationException
            ? error.message
            : error.toString();
      });
    }
  }

  Future<void> _pollOnce() async {
    if (!mounted || _oauthProvider == null || _pollingNow || _pollingPaused) {
      return;
    }
    final deviceCode = _oauthDeviceCode;
    if (deviceCode == null || deviceCode.isEmpty) return;
    final origin = _oauthControllerOrigin ?? '';
    final generation = _oauthAttemptGeneration;
    final container = ProviderScope.containerOf(context, listen: false);
    final cancel = Completer<void>();
    _pollCancel = cancel;
    _pollingNow = true;
    try {
      final repo = await container.read(cloudAccountRepositoryProvider.future);
      if (!mounted ||
          generation != _oauthAttemptGeneration ||
          !identical(_pollCancel, cancel)) {
        return;
      }
      final result = await repo.pollLogin(
        deviceCode: deviceCode,
        controllerOrigin: origin,
        cancelWhen: cancel.future,
      );
      if (!mounted ||
          generation != _oauthAttemptGeneration ||
          !identical(_pollCancel, cancel)) {
        return;
      }
      _pollCancel = null;
      _pollingNow = false;
      final status = result.status.trim().toLowerCase();
      switch (status) {
        case 'approved':
          _cancelOAuthResources();
          container.invalidate(cloudAccountStatusProvider);
          unawaited(_backgroundSyncAfterLogin(container, repo));
          if (mounted) {
            Navigator.of(context).pop(true);
          }
        case 'slow_down':
          _consecutiveTransientErrors = 0;
          final requested = result.intervalSeconds > 0
              ? result.intervalSeconds
              : _pollIntervalSeconds + 2;
          _pollIntervalSeconds = math.min(
            _maxPollIntervalSeconds,
            math.max(_pollIntervalSeconds + 2, requested),
          );
          _scheduleNextPoll();
        case 'pending' || '':
          _consecutiveTransientErrors = 0;
          _pollIntervalSeconds = _oauthBaseIntervalSeconds;
          _scheduleNextPoll();
        case 'denied':
          _cancelOAuth(
            errorMessage: anyttyText(
              context,
              en: 'Sign-in request was denied. Please try again.',
              zh: '授权请求已被拒绝，请重试。',
            ),
          );
        case 'expired':
          _cancelOAuth(
            errorMessage: anyttyText(
              context,
              en: 'Sign-in session expired. Please try again.',
              zh: '登录授权已过期，请重试。',
            ),
          );
        default:
          _cancelOAuth(
            errorMessage: anyttyText(
              context,
              en: 'Sign-in could not be completed ($status).',
              zh: '登录未能完成（$status）。',
            ),
          );
      }
    } on BindingOperationCancelledException {
      if (generation == _oauthAttemptGeneration &&
          identical(_pollCancel, cancel)) {
        _pollCancel = null;
        _pollingNow = false;
      }
    } catch (error) {
      if (!mounted ||
          generation != _oauthAttemptGeneration ||
          !identical(_pollCancel, cancel)) {
        return;
      }
      _pollCancel = null;
      _pollingNow = false;
      if (_consecutiveTransientErrors < _maxTransientPollErrors) {
        _consecutiveTransientErrors += 1;
        _pollIntervalSeconds = math.min(
          _maxPollIntervalSeconds,
          math.max(_oauthBaseIntervalSeconds, _pollIntervalSeconds + 2),
        );
        _scheduleNextPoll();
        return;
      }
      _cancelOAuth(
        errorMessage: error is AnyttyOperationException
            ? error.message
            : error.toString(),
      );
    }
  }

  Future<void> _submit() async {
    if (_busy || _oauthProvider != null) return;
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

  String _providerLabel(String provider) => switch (provider) {
    'github' => 'GitHub',
    'google' => 'Google',
    _ => provider,
  };

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final isDark = Theme.of(context).brightness == Brightness.dark;
    if (_oauthProvider != null) {
      final providerName = _providerLabel(_oauthProvider!);
      return SingleChildScrollView(
        padding: EdgeInsets.fromLTRB(
          20,
          8,
          20,
          24 + MediaQuery.viewInsetsOf(context).bottom,
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            const SizedBox(height: 8),
            Center(
              child: Container(
                width: 60,
                height: 60,
                alignment: Alignment.center,
                decoration: BoxDecoration(
                  color: palette.surfaceRaised,
                  shape: BoxShape.circle,
                  border: Border.all(color: palette.border),
                ),
                child: _oauthProvider == 'github'
                    ? _GitHubMark(color: palette.text, size: 28)
                    : const _GoogleMark(size: 26),
              ),
            ),
            const SizedBox(height: 18),
            Text(
              anyttyText(
                context,
                en: 'Waiting for $providerName sign-in…',
                zh: '正在等待 $providerName 授权返回…',
              ),
              key: const ValueKey('cloud-login-oauth-waiting-title'),
              textAlign: TextAlign.center,
              style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w700),
            ),
            if (_oauthUserCode != null && _oauthUserCode!.isNotEmpty) ...[
              const SizedBox(height: 14),
              Container(
                padding: const EdgeInsets.symmetric(
                  horizontal: 16,
                  vertical: 12,
                ),
                decoration: BoxDecoration(
                  color: palette.surfaceRaised,
                  borderRadius: BorderRadius.circular(12),
                  border: Border.all(color: palette.border),
                ),
                child: Text(
                  _oauthUserCode!,
                  key: const ValueKey('cloud-login-oauth-user-code'),
                  textAlign: TextAlign.center,
                  style: const TextStyle(
                    fontFamily: 'JetBrainsMonoNerd',
                    fontSize: 22,
                    fontWeight: FontWeight.w700,
                    letterSpacing: 2,
                  ),
                ),
              ),
            ],
            const SizedBox(height: 10),
            Text(
              (_oauthUserCode != null && _oauthUserCode!.isNotEmpty)
                  ? anyttyText(
                      context,
                      en: 'Confirm code ${_oauthUserCode!} in your browser to finish signing in.',
                      zh: '请在浏览器中核对确认码 ${_oauthUserCode!} 并点击确认登录。',
                    )
                  : anyttyText(
                      context,
                      en: 'Finish authorizing in your browser. AnyTTY will complete sign-in automatically when you return.',
                      zh: '请在打开的浏览器页面中完成授权，返回 AnyTTY 后将自动完成登录。',
                    ),
              textAlign: TextAlign.center,
              style: TextStyle(
                color: palette.muted,
                fontSize: 13,
                height: 1.45,
              ),
            ),
            const SizedBox(height: 22),
            Center(
              child: SizedBox.square(
                dimension: 24,
                child: CircularProgressIndicator(
                  strokeWidth: 2.5,
                  color: palette.accent,
                ),
              ),
            ),
            const SizedBox(height: 22),
            if (_oauthAuthorizeUri != null)
              OutlinedButton.icon(
                key: const ValueKey('cloud-login-oauth-reopen'),
                onPressed: () => _openExternal(_oauthAuthorizeUri!),
                icon: const Icon(Icons.open_in_browser_rounded, size: 18),
                label: Text(
                  anyttyText(context, en: 'Reopen browser', zh: '重新打开浏览器'),
                ),
              ),
            const SizedBox(height: 8),
            TextButton(
              key: const ValueKey('cloud-login-oauth-cancel'),
              onPressed: () => _cancelOAuth(),
              child: Text(anyttyText(context, en: 'Cancel', zh: '取消')),
            ),
          ],
        ),
      );
    }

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
              enabled: !_busy,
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
              enabled: !_busy,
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
                  onPressed: _busy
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
              onPressed: _busy ? null : _submit,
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
                  onPressed: _busy
                      ? null
                      : () => _openExternal(cloudRegisterUri),
                  child: Text(
                    anyttyText(context, en: 'Create account', zh: '注册账号'),
                  ),
                ),
                TextButton(
                  key: const ValueKey('cloud-login-forgot-password-link'),
                  onPressed: _busy
                      ? null
                      : () => _openExternal(cloudForgotPasswordUri),
                  child: Text(
                    anyttyText(context, en: 'Forgot password?', zh: '忘记密码'),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 10),
            Row(
              children: [
                Expanded(child: Divider(color: palette.border)),
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 12),
                  child: Text(
                    anyttyText(
                      context,
                      en: 'or continue with',
                      zh: '或使用第三方账号',
                    ),
                    style: TextStyle(
                      color: palette.muted,
                      fontSize: 12,
                      fontWeight: FontWeight.w500,
                    ),
                  ),
                ),
                Expanded(child: Divider(color: palette.border)),
              ],
            ),
            const SizedBox(height: 14),
            FilledButton(
              key: const ValueKey('cloud-login-github-button'),
              onPressed: _busy ? null : () => _startOAuth('github'),
              style: FilledButton.styleFrom(
                backgroundColor: isDark
                    ? const Color(0xFF2B3137)
                    : const Color(0xFF1F2328),
                foregroundColor: Colors.white,
                minimumSize: const Size(double.infinity, 48),
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(12),
                  side: isDark
                      ? BorderSide(color: palette.borderStrong)
                      : BorderSide.none,
                ),
              ),
              child: Row(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  const _GitHubMark(color: Colors.white, size: 19),
                  const SizedBox(width: 10),
                  Text(
                    anyttyText(
                      context,
                      en: 'Continue with GitHub',
                      zh: '使用 GitHub 登录',
                    ),
                    style: const TextStyle(fontWeight: FontWeight.w600),
                  ),
                ],
              ),
            ),
            const SizedBox(height: 10),
            OutlinedButton(
              key: const ValueKey('cloud-login-google-button'),
              onPressed: _busy ? null : () => _startOAuth('google'),
              style: OutlinedButton.styleFrom(
                backgroundColor: isDark ? palette.surfaceRaised : Colors.white,
                foregroundColor: isDark
                    ? palette.text
                    : const Color(0xFF1F1F1F),
                minimumSize: const Size(double.infinity, 48),
                side: BorderSide(
                  color: isDark
                      ? palette.borderStrong
                      : const Color(0xFFDADCE0),
                ),
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(12),
                ),
              ),
              child: Row(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  const _GoogleMark(size: 18),
                  const SizedBox(width: 10),
                  Text(
                    anyttyText(
                      context,
                      en: 'Continue with Google',
                      zh: '使用 Google 登录',
                    ),
                    style: const TextStyle(fontWeight: FontWeight.w600),
                  ),
                ],
              ),
            ),
            const SizedBox(height: 8),
            TextButton(
              key: const ValueKey('cloud-login-cancel'),
              onPressed: _busy ? null : () => Navigator.of(context).pop(false),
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

final class _GitHubMark extends StatelessWidget {
  const _GitHubMark({required this.color, this.size = 18});

  final Color color;
  final double size;

  @override
  Widget build(BuildContext context) => SizedBox.square(
    dimension: size,
    child: CustomPaint(painter: _GitHubMarkPainter(color)),
  );
}

final class _GitHubMarkPainter extends CustomPainter {
  const _GitHubMarkPainter(this.color);

  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final s = size.width / 24.0;
    final paint = Paint()
      ..color = color
      ..style = PaintingStyle.fill
      ..isAntiAlias = true;
    final path = Path()
      ..moveTo(12 * s, 2 * s)
      ..cubicTo(6.48 * s, 2 * s, 2 * s, 6.58 * s, 2 * s, 12.24 * s)
      ..cubicTo(2 * s, 16.77 * s, 4.87 * s, 20.6 * s, 8.84 * s, 21.96 * s)
      ..cubicTo(9.34 * s, 22.05 * s, 9.52 * s, 21.74 * s, 9.52 * s, 21.47 * s)
      ..cubicTo(9.52 * s, 21.23 * s, 9.51 * s, 20.43 * s, 9.51 * s, 19.57 * s)
      ..cubicTo(6.73 * s, 20.19 * s, 6.14 * s, 18.2 * s, 6.14 * s, 18.2 * s)
      ..cubicTo(5.68 * s, 17.02 * s, 5.03 * s, 16.7 * s, 5.03 * s, 16.7 * s)
      ..cubicTo(4.12 * s, 16.07 * s, 5.1 * s, 16.08 * s, 5.1 * s, 16.08 * s)
      ..cubicTo(6.1 * s, 16.15 * s, 6.63 * s, 17.14 * s, 6.63 * s, 17.14 * s)
      ..cubicTo(7.52 * s, 18.7 * s, 8.97 * s, 18.25 * s, 9.54 * s, 17.99 * s)
      ..cubicTo(9.63 * s, 17.33 * s, 9.89 * s, 16.88 * s, 10.17 * s, 16.63 * s)
      ..cubicTo(7.95 * s, 16.37 * s, 5.62 * s, 15.5 * s, 5.62 * s, 11.58 * s)
      ..cubicTo(5.62 * s, 10.46 * s, 6.01 * s, 9.55 * s, 6.65 * s, 8.84 * s)
      ..cubicTo(6.55 * s, 8.58 * s, 6.2 * s, 7.54 * s, 6.75 * s, 6.13 * s)
      ..cubicTo(6.75 * s, 6.13 * s, 7.59 * s, 5.85 * s, 9.5 * s, 7.17 * s)
      ..cubicTo(10.3 * s, 6.94 * s, 11.15 * s, 6.83 * s, 12 * s, 6.83 * s)
      ..cubicTo(12.85 * s, 6.83 * s, 13.7 * s, 6.94 * s, 14.5 * s, 7.17 * s)
      ..cubicTo(16.41 * s, 5.85 * s, 17.25 * s, 6.13 * s, 17.25 * s, 6.13 * s)
      ..cubicTo(17.8 * s, 7.54 * s, 17.45 * s, 8.58 * s, 17.35 * s, 8.84 * s)
      ..cubicTo(17.99 * s, 9.55 * s, 18.38 * s, 10.46 * s, 18.38 * s, 11.58 * s)
      ..cubicTo(18.38 * s, 15.51 * s, 16.04 * s, 16.37 * s, 13.82 * s, 16.62 * s)
      ..cubicTo(14.18 * s, 16.94 * s, 14.5 * s, 17.56 * s, 14.5 * s, 18.52 * s)
      ..cubicTo(14.5 * s, 19.89 * s, 14.49 * s, 21.11 * s, 14.49 * s, 21.47 * s)
      ..cubicTo(14.49 * s, 21.74 * s, 14.67 * s, 22.06 * s, 15.17 * s, 21.96 * s)
      ..cubicTo(19.14 * s, 20.6 * s, 22 * s, 16.77 * s, 22 * s, 12.24 * s)
      ..cubicTo(22 * s, 6.58 * s, 17.52 * s, 2 * s, 12 * s, 2 * s)
      ..close();
    canvas.drawPath(path, paint);
  }

  @override
  bool shouldRepaint(_GitHubMarkPainter oldDelegate) =>
      oldDelegate.color != color;
}

final class _GoogleMark extends StatelessWidget {
  const _GoogleMark({this.size = 18});

  final double size;

  @override
  Widget build(BuildContext context) => SizedBox.square(
    dimension: size,
    child: const CustomPaint(painter: _GoogleMarkPainter()),
  );
}

final class _GoogleMarkPainter extends CustomPainter {
  const _GoogleMarkPainter();

  @override
  void paint(Canvas canvas, Size size) {
    final center = Offset(size.width / 2, size.height / 2);
    final stroke = size.width * 0.21;
    final radius = (size.width - stroke) / 2;
    final rect = Rect.fromCircle(center: center, radius: radius);

    Paint arcPaint(Color color) => Paint()
      ..color = color
      ..style = PaintingStyle.stroke
      ..strokeWidth = stroke
      ..strokeCap = StrokeCap.butt
      ..isAntiAlias = true;

    // Red top arc
    canvas.drawArc(
      rect,
      -math.pi * 0.78,
      math.pi * 0.56,
      false,
      arcPaint(const Color(0xFFEA4335)),
    );
    // Yellow left arc
    canvas.drawArc(
      rect,
      math.pi * 0.78,
      math.pi * 0.44,
      false,
      arcPaint(const Color(0xFFFBBC05)),
    );
    // Green bottom arc
    canvas.drawArc(
      rect,
      math.pi * 0.22,
      math.pi * 0.56,
      false,
      arcPaint(const Color(0xFF34A853)),
    );
    // Blue right arc
    canvas.drawArc(
      rect,
      -math.pi * 0.04,
      math.pi * 0.30,
      false,
      arcPaint(const Color(0xFF4285F4)),
    );
    // Blue horizontal bar
    final barPaint = Paint()
      ..color = const Color(0xFF4285F4)
      ..style = PaintingStyle.fill
      ..isAntiAlias = true;
    canvas.drawRect(
      Rect.fromLTWH(
        center.dx,
        center.dy - stroke * 0.48,
        radius + stroke * 0.45,
        stroke * 0.96,
      ),
      barPaint,
    );
  }

  @override
  bool shouldRepaint(covariant CustomPainter oldDelegate) => false;
}
