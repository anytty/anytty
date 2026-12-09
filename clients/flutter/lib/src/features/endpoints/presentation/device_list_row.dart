part of 'device_list_screen.dart';

final class _DeviceRow extends ConsumerWidget {
  const _DeviceRow({
    required this.endpoint,
    required this.isDefault,
    required this.searchQuery,
    required this.onActions,
  });

  final EndpointConfigV1 endpoint;
  final bool isDefault;
  final String searchQuery;
  final VoidCallback onActions;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final palette = AnyttyPalette.of(context);
    final isDark = Theme.of(context).brightness == Brightness.dark;
    final label = endpoint.label.trim().isEmpty
        ? endpoint.endpointId
        : endpoint.label.trim();
    final authorizationRequired = _authorizationRequired(endpoint);
    final presence = _cloudPresenceFor(ref, endpoint);
    final visualState = _deviceVisualState(endpoint, presence);
    final onlineGroup = _isEndpointOnlineGroup(endpoint, visualState);
    final isDirectFallbackOnline = onlineGroup && !visualState.online;
    final statusLabel = isDirectFallbackOnline
        ? anyttyText(context, en: 'Direct ready', zh: '直连可用')
        : _deviceStateLabel(context, visualState.kind);
    final routeTag = _primaryRouteTag(context, endpoint);
    final coverWidth = MediaQuery.sizeOf(context).width < 360 ? 96.0 : 116.0;

    return Material(
      color: Colors.transparent,
      borderRadius: BorderRadius.circular(16),
      child: Ink(
        decoration: BoxDecoration(
          color: palette.surface,
          border: isDark
              ? Border.all(color: palette.border)
              : Border.all(color: palette.border.withValues(alpha: 0.65)),
          borderRadius: BorderRadius.circular(16),
          boxShadow: isDark
              ? [
                  BoxShadow(
                    color: Colors.black.withValues(alpha: 0.2),
                    blurRadius: 14,
                    offset: const Offset(0, 4),
                  ),
                ]
              : const [
                  BoxShadow(
                    color: Color(0x0A0F172A),
                    blurRadius: 12,
                    offset: Offset(0, 4),
                  ),
                ],
        ),
        child: InkWell(
          key: ValueKey('device-card-${endpoint.endpointId}'),
          borderRadius: BorderRadius.circular(16),
          onLongPress: onActions,
          onTap: () {
            HapticFeedback.selectionClick();
            if (authorizationRequired) {
              _showPairingSheet(context, reauthorizeEndpoint: endpoint);
            } else {
              context.go(
                '/terminal/${Uri.encodeComponent(endpoint.endpointId)}'
                '?label=${Uri.encodeQueryComponent(label)}',
              );
            }
          },
          child: Padding(
            padding: const EdgeInsets.fromLTRB(10, 10, 4, 10),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.center,
              children: [
                Opacity(
                  opacity: onlineGroup ? 1.0 : 0.68,
                  child: _DeviceWallpaperCover(
                    width: coverWidth,
                    height: 74,
                    platform: endpoint.platform,
                    visualState: visualState,
                    onlineGroup: onlineGroup,
                    statusLabel: statusLabel,
                  ),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Opacity(
                    opacity: onlineGroup ? 1.0 : 0.68,
                    child: Column(
                      mainAxisSize: MainAxisSize.min,
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        FuzzyHighlightText(
                          label,
                          query: searchQuery,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: palette.text,
                            fontSize: 16,
                            fontWeight: FontWeight.w700,
                            height: 1.25,
                          ),
                        ),
                        const SizedBox(height: 8),
                        Row(
                          children: [
                            _OsIconBadge(platform: endpoint.platform),
                            if (routeTag != null) ...[
                              const SizedBox(width: 6),
                              Flexible(
                                child: _RouteTagPill(
                                  label: routeTag.label,
                                  color: routeTag.color(palette),
                                ),
                              ),
                            ],
                            if (isDefault) ...[
                              const SizedBox(width: 6),
                              Tooltip(
                                message: anyttyText(
                                  context,
                                  en: 'Default device',
                                  zh: '默认设备',
                                ),
                                child: Icon(
                                  Icons.star_rounded,
                                  size: 15,
                                  color: palette.warning,
                                ),
                              ),
                            ],
                          ],
                        ),
                        if (authorizationRequired) ...[
                          const SizedBox(height: 6),
                          Semantics(
                            label: statusLabel,
                            child: Container(
                              padding: const EdgeInsets.symmetric(
                                horizontal: 7,
                                vertical: 2,
                              ),
                              decoration: BoxDecoration(
                                color: palette.warning.withValues(alpha: 0.14),
                                borderRadius: BorderRadius.circular(6),
                              ),
                              child: Text(
                                statusLabel,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: TextStyle(
                                  color: palette.warning,
                                  fontSize: 10,
                                  fontWeight: FontWeight.w700,
                                ),
                              ),
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                ),
                const SizedBox(width: 2),
                SizedBox(
                  width: 36,
                  height: 44,
                  child: IconButton(
                    tooltip: 'More actions for $label',
                    padding: EdgeInsets.zero,
                    constraints: const BoxConstraints(
                      minWidth: 36,
                      minHeight: 44,
                    ),
                    onPressed: onActions,
                    icon: Icon(
                      Icons.more_horiz_rounded,
                      size: 19,
                      color: palette.muted,
                    ),
                  ),
                ),
                Padding(
                  padding: const EdgeInsets.only(right: 4),
                  child: Icon(
                    Icons.chevron_right_rounded,
                    size: 18,
                    color: palette.faint,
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

final class _DeviceWallpaperCover extends StatelessWidget {
  const _DeviceWallpaperCover({
    required this.width,
    required this.height,
    required this.platform,
    required this.visualState,
    required this.onlineGroup,
    required this.statusLabel,
  });

  final double width;
  final double height;
  final String platform;
  final _DeviceVisualState visualState;
  final bool onlineGroup;
  final String statusLabel;

  @override
  Widget build(BuildContext context) {
    final kind = _osVisualKind(platform);
    final pillText = switch (visualState.kind) {
      _DeviceStateKind.authorizationRequired => anyttyText(
        context,
        en: 'Auth',
        zh: '需授权',
      ),
      _ => statusLabel,
    };
    final dotColor = switch (visualState.kind) {
      _DeviceStateKind.online || _DeviceStateKind.ready =>
        const Color(0xFF22C55E),
      _DeviceStateKind.authorizationRequired => const Color(0xFFF59E0B),
      _ => onlineGroup ? const Color(0xFF22C55E) : const Color(0xFF94A3B8),
    };

    return Semantics(
      label: statusLabel,
      child: ClipRRect(
        borderRadius: BorderRadius.circular(12),
        child: SizedBox(
          width: width,
          height: height,
          child: Stack(
            fit: StackFit.expand,
            children: [
              CustomPaint(
                painter: _OsWallpaperPainter(
                  kind: kind,
                  muted: !onlineGroup,
                ),
              ),
              Positioned(
                left: 6,
                top: 6,
                child: ConstrainedBox(
                  constraints: BoxConstraints(maxWidth: width - 12),
                  child: Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 7,
                      vertical: 3,
                    ),
                    decoration: BoxDecoration(
                      color: const Color(0x9E0F172A),
                      borderRadius: BorderRadius.circular(999),
                    ),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Container(
                          width: 6,
                          height: 6,
                          decoration: BoxDecoration(
                            color: dotColor,
                            shape: BoxShape.circle,
                          ),
                        ),
                        const SizedBox(width: 4),
                        Flexible(
                          child: Text(
                            pillText,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            textScaler: TextScaler.noScaling,
                            style: const TextStyle(
                              color: Colors.white,
                              fontSize: 10,
                              fontWeight: FontWeight.w600,
                              height: 1.1,
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

enum _OsVisualKind { macos, windows, linux, other }

_OsVisualKind _osVisualKind(String platform) => switch (platform.toLowerCase()) {
  'darwin' || 'macos' => _OsVisualKind.macos,
  'windows' => _OsVisualKind.windows,
  'linux' => _OsVisualKind.linux,
  _ => _OsVisualKind.other,
};

final class _OsWallpaperPainter extends CustomPainter {
  const _OsWallpaperPainter({required this.kind, required this.muted});

  final _OsVisualKind kind;
  final bool muted;

  @override
  void paint(Canvas canvas, Size size) {
    final rect = Offset.zero & size;
    final colors = switch (kind) {
      _OsVisualKind.macos => const [
        Color(0xFF1E3A5F),
        Color(0xFF3B82F6),
        Color(0xFF93C5FD),
      ],
      _OsVisualKind.windows => const [
        Color(0xFF075985),
        Color(0xFF0EA5E9),
        Color(0xFFBAE6FD),
      ],
      _OsVisualKind.linux => const [
        Color(0xFF0F3D3E),
        Color(0xFF0F766E),
        Color(0xFF2DD4BF),
      ],
      _OsVisualKind.other => const [
        Color(0xFF334155),
        Color(0xFF64748B),
        Color(0xFFCBD5E1),
      ],
    };

    final bgPaint = Paint()
      ..shader = LinearGradient(
        begin: Alignment.topLeft,
        end: Alignment.bottomRight,
        colors: colors,
      ).createShader(rect);
    canvas.drawRect(rect, bgPaint);

    switch (kind) {
      case _OsVisualKind.macos:
        final backRidge = Path()
          ..moveTo(0, size.height * 0.72)
          ..quadraticBezierTo(
            size.width * 0.34,
            size.height * 0.36,
            size.width * 0.68,
            size.height * 0.62,
          )
          ..quadraticBezierTo(
            size.width * 0.86,
            size.height * 0.74,
            size.width,
            size.height * 0.54,
          )
          ..lineTo(size.width, size.height)
          ..lineTo(0, size.height)
          ..close();
        canvas.drawPath(
          backRidge,
          Paint()..color = const Color(0xFF0F172A).withValues(alpha: 0.24),
        );
        final frontWave = Path()
          ..moveTo(0, size.height * 0.84)
          ..quadraticBezierTo(
            size.width * 0.48,
            size.height * 0.58,
            size.width,
            size.height * 0.78,
          )
          ..lineTo(size.width, size.height)
          ..lineTo(0, size.height)
          ..close();
        canvas.drawPath(
          frontWave,
          Paint()..color = const Color(0xFF0F172A).withValues(alpha: 0.32),
        );
        // Subtle macOS-style dock pill
        final dockRect = RRect.fromRectAndRadius(
          Rect.fromCenter(
            center: Offset(size.width * 0.5, size.height - 6.5),
            width: size.width * 0.42,
            height: 4.5,
          ),
          const Radius.circular(3),
        );
        canvas.drawRRect(
          dockRect,
          Paint()..color = Colors.white.withValues(alpha: 0.45),
        );
      case _OsVisualKind.windows:
        // Soft glassmorphic bloom + subtle 4-pane window motif
        canvas.drawCircle(
          Offset(size.width * 0.76, size.height * 0.42),
          size.height * 0.44,
          Paint()..color = Colors.white.withValues(alpha: 0.16),
        );
        canvas.drawCircle(
          Offset(size.width * 0.56, size.height * 0.72),
          size.height * 0.34,
          Paint()..color = const Color(0xFF0369A1).withValues(alpha: 0.3),
        );
        final panePaint = Paint()..color = Colors.white.withValues(alpha: 0.28);
        const gap = 2.5;
        const paneSize = 9.0;
        final originX = size.width - 28;
        final originY = size.height - 26;
        for (var row = 0; row < 2; row++) {
          for (var col = 0; col < 2; col++) {
            canvas.drawRRect(
              RRect.fromRectAndRadius(
                Rect.fromLTWH(
                  originX + col * (paneSize + gap),
                  originY + row * (paneSize + gap),
                  paneSize,
                  paneSize,
                ),
                const Radius.circular(1.8),
              ),
              panePaint,
            );
          }
        }
      case _OsVisualKind.linux:
        // Subtle warm amber glow + mini terminal chevron prompt
        canvas.drawCircle(
          Offset(size.width * 0.84, size.height * 0.24),
          size.height * 0.34,
          Paint()..color = const Color(0xFFF59E0B).withValues(alpha: 0.28),
        );
        final promptPaint = Paint()
          ..color = Colors.white.withValues(alpha: 0.52)
          ..style = PaintingStyle.stroke
          ..strokeWidth = 1.8
          ..strokeCap = StrokeCap.round
          ..strokeJoin = StrokeJoin.round;
        final chevron = Path()
          ..moveTo(size.width - 28, size.height - 19)
          ..lineTo(size.width - 22, size.height - 14.5)
          ..lineTo(size.width - 28, size.height - 10);
        canvas.drawPath(chevron, promptPaint);
        canvas.drawLine(
          Offset(size.width - 18, size.height - 10),
          Offset(size.width - 10, size.height - 10),
          promptPaint,
        );
      case _OsVisualKind.other:
        final horizon = Path()
          ..moveTo(0, size.height * 0.72)
          ..quadraticBezierTo(
            size.width * 0.5,
            size.height * 0.55,
            size.width,
            size.height * 0.7,
          )
          ..lineTo(size.width, size.height)
          ..lineTo(0, size.height)
          ..close();
        canvas.drawPath(
          horizon,
          Paint()..color = const Color(0xFF0F172A).withValues(alpha: 0.22),
        );
    }

    if (muted) {
      canvas.drawRect(
        rect,
        Paint()..color = const Color(0xFF64748B).withValues(alpha: 0.36),
      );
    }
  }

  @override
  bool shouldRepaint(_OsWallpaperPainter oldDelegate) =>
      oldDelegate.kind != kind || oldDelegate.muted != muted;
}

final class _OsIconBadge extends StatelessWidget {
  const _OsIconBadge({required this.platform});

  final String platform;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final kind = _osVisualKind(platform);
    final tint = switch (kind) {
      _OsVisualKind.macos => const Color(0xFF2563EB),
      _OsVisualKind.windows => const Color(0xFF0284C7),
      _OsVisualKind.linux => const Color(0xFF0D9488),
      _OsVisualKind.other => palette.muted,
    };
    final icon = switch (kind) {
      _OsVisualKind.macos => Icons.laptop_mac_rounded,
      _OsVisualKind.windows => Icons.window_rounded,
      _OsVisualKind.linux => Icons.terminal_rounded,
      _OsVisualKind.other => Icons.computer_rounded,
    };
    final semanticPlatform = platform.trim().isEmpty
        ? anyttyText(context, en: 'Computer', zh: '电脑')
        : platform.trim();
    return Semantics(
      label: semanticPlatform,
      child: Container(
        width: 22,
        height: 22,
        alignment: Alignment.center,
        decoration: BoxDecoration(
          color: tint.withValues(alpha: 0.12),
          borderRadius: BorderRadius.circular(6),
        ),
        child: Icon(icon, size: 13, color: tint),
      ),
    );
  }
}

final class _RouteTagInfo {
  const _RouteTagInfo({required this.label, required this.color});

  final String label;
  final Color Function(AnyttyPalette palette) color;
}

_RouteTagInfo? _primaryRouteTag(BuildContext context, EndpointConfigV1 endpoint) {
  final enabled = <EndpointRouteConfigV1_Route>{};
  for (final route in endpoint.routes) {
    final kind = route.whichRoute();
    if (kind == EndpointRouteConfigV1_Route.notSet) continue;
    if (route.enabled) enabled.add(kind);
  }
  final preferred = switch (endpoint.selectionPolicy.routePreference) {
    EndpointRoutePreference.ENDPOINT_ROUTE_PREFERENCE_DIRECT =>
      EndpointRouteConfigV1_Route.directQuic,
    EndpointRoutePreference.ENDPOINT_ROUTE_PREFERENCE_SSH =>
      EndpointRouteConfigV1_Route.sshTcp,
    EndpointRoutePreference.ENDPOINT_ROUTE_PREFERENCE_MANAGED_CLOUD =>
      EndpointRouteConfigV1_Route.cloudQuic,
    _ => null,
  };
  final chosen = preferred != null && enabled.contains(preferred)
      ? preferred
      : enabled.contains(EndpointRouteConfigV1_Route.localUnix)
      ? EndpointRouteConfigV1_Route.localUnix
      : enabled.contains(EndpointRouteConfigV1_Route.directQuic)
      ? EndpointRouteConfigV1_Route.directQuic
      : enabled.contains(EndpointRouteConfigV1_Route.cloudQuic)
      ? EndpointRouteConfigV1_Route.cloudQuic
      : enabled.contains(EndpointRouteConfigV1_Route.sshTcp)
      ? EndpointRouteConfigV1_Route.sshTcp
      : null;

  if (chosen == null) return null;
  return switch (chosen) {
    EndpointRouteConfigV1_Route.localUnix => _RouteTagInfo(
      label: anyttyText(context, en: 'LAN', zh: '局域网'),
      color: (p) => p.success,
    ),
    EndpointRouteConfigV1_Route.directQuic => _RouteTagInfo(
      label: anyttyText(context, en: 'Direct', zh: '直连'),
      color: (p) => p.success,
    ),
    EndpointRouteConfigV1_Route.cloudQuic => _RouteTagInfo(
      label: anyttyText(context, en: 'Cloud', zh: '云端'),
      color: (p) => p.accent,
    ),
    EndpointRouteConfigV1_Route.sshTcp => _RouteTagInfo(
      label: 'SSH',
      color: (p) => p.muted,
    ),
    EndpointRouteConfigV1_Route.notSet => null,
  };
}

final class _RouteTagPill extends StatelessWidget {
  const _RouteTagPill({required this.label, required this.color});

  final String label;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 2),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.11),
        borderRadius: BorderRadius.circular(6),
      ),
      child: Text(
        label,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(
          color: color,
          fontSize: 11,
          fontWeight: FontWeight.w600,
          height: 1.2,
        ),
      ),
    );
  }
}

bool _hasEnabledCloudRoute(EndpointConfigV1 endpoint) {
  return endpoint.routes.any(
    (route) =>
        route.enabled &&
        route.whichRoute() == EndpointRouteConfigV1_Route.cloudQuic,
  );
}

bool _hasDirectOrLocalOrSshRoute(EndpointConfigV1 endpoint) {
  return endpoint.routes.any(
    (route) =>
        route.enabled &&
        (route.whichRoute() == EndpointRouteConfigV1_Route.directQuic ||
            route.whichRoute() == EndpointRouteConfigV1_Route.sshTcp ||
            route.whichRoute() == EndpointRouteConfigV1_Route.localUnix),
  );
}

bool _isEndpointOnlineGroup(
  EndpointConfigV1 endpoint,
  _DeviceVisualState visualState,
) {
  if (!endpoint.enabled || _authorizationRequired(endpoint)) return false;
  if (visualState.online) return true;
  return _hasDirectOrLocalOrSshRoute(endpoint);
}

bool _authorizationRequired(EndpointConfigV1 endpoint) {
  final remoteRoutes = endpoint.routes.where(
    (route) =>
        route.enabled &&
        route.whichRoute() != EndpointRouteConfigV1_Route.localUnix &&
        route.whichRoute() != EndpointRouteConfigV1_Route.notSet,
  );
  return remoteRoutes.isNotEmpty &&
      remoteRoutes.every((route) => route.credentialRef.trim().isEmpty);
}

enum _DeviceStateKind {
  online,
  ready,
  offline,
  paused,
  authorizationRequired,
  checking,
  unavailable,
}

final class _DeviceVisualState {
  const _DeviceVisualState({
    required this.kind,
    required this.online,
    required this.icon,
  });

  final _DeviceStateKind kind;
  final bool online;
  final IconData icon;

  Color color(AnyttyPalette palette) => switch (kind) {
    _DeviceStateKind.online || _DeviceStateKind.ready => palette.success,
    _DeviceStateKind.authorizationRequired => palette.warning,
    _DeviceStateKind.checking => palette.muted,
    _ => palette.faint,
  };
}

_DeviceVisualState _deviceVisualState(
  EndpointConfigV1 endpoint,
  AsyncValue<EndpointCloudPresenceGetResult>? presence,
) {
  if (_authorizationRequired(endpoint)) {
    return const _DeviceVisualState(
      kind: _DeviceStateKind.authorizationRequired,
      online: false,
      icon: Icons.shield_outlined,
    );
  }
  if (!endpoint.enabled) {
    return const _DeviceVisualState(
      kind: _DeviceStateKind.paused,
      online: false,
      icon: Icons.pause_circle_outline_rounded,
    );
  }
  if (presence == null) {
    return const _DeviceVisualState(
      kind: _DeviceStateKind.ready,
      online: true,
      icon: Icons.check_circle_outline_rounded,
    );
  }
  if (presence.isLoading && presence.valueOrNull == null) {
    return const _DeviceVisualState(
      kind: _DeviceStateKind.checking,
      online: false,
      icon: Icons.sync_rounded,
    );
  }
  if (presence.hasError && presence.valueOrNull == null) {
    return const _DeviceVisualState(
      kind: _DeviceStateKind.unavailable,
      online: false,
      icon: Icons.cloud_off_outlined,
    );
  }
  if (presence.valueOrNull?.online == true) {
    return const _DeviceVisualState(
      kind: _DeviceStateKind.online,
      online: true,
      icon: Icons.check_circle_outline_rounded,
    );
  }
  return const _DeviceVisualState(
    kind: _DeviceStateKind.offline,
    online: false,
    icon: Icons.cloud_off_outlined,
  );
}

String _deviceStateLabel(BuildContext context, _DeviceStateKind kind) =>
    switch (kind) {
      _DeviceStateKind.online => anyttyText(context, en: 'Online', zh: '在线'),
      _DeviceStateKind.ready => anyttyText(context, en: 'Ready', zh: '就绪'),
      _DeviceStateKind.offline => anyttyText(context, en: 'Offline', zh: '离线'),
      _DeviceStateKind.paused => anyttyText(context, en: 'Paused', zh: '已暂停'),
      _DeviceStateKind.authorizationRequired => anyttyText(
        context,
        en: 'Authorization required',
        zh: '需授权',
      ),
      _DeviceStateKind.checking => anyttyText(
        context,
        en: 'Checking',
        zh: '检查中',
      ),
      _DeviceStateKind.unavailable => anyttyText(
        context,
        en: 'Unavailable',
        zh: '离线',
      ),
    };

Future<void> _showDeviceActionsSheet(
  BuildContext context, {
  required EndpointConfigV1 endpoint,
  required bool isDefault,
}) async {
  await showModalBottomSheet<void>(
    context: context,
    sheetAnimationStyle: AnimationStyle.noAnimation,
    useSafeArea: true,
    isScrollControlled: true,
    showDragHandle: true,
    builder: (_) =>
        _DeviceActionsSheet(endpoint: endpoint, isDefault: isDefault),
  );
}
