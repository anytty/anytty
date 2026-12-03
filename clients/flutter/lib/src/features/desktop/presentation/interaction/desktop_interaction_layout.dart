import 'dart:math' as math;

import 'package:flutter/widgets.dart';

/// Fixed anchor diameter used by the interaction mock and the real session.
const double kDesktopAnchorDiameter = 54;

/// Petal button diameter.
const double kDesktopPetalDiameter = 64;

/// Radius of the petal arc around the anchor puck.
const double kDesktopPetalRadius = 124;

/// Android system-gesture bands that local controls must never occupy.
///
/// These are intentionally fixed instead of derived from `MediaQuery.padding`:
/// immersive mode hides the status/navigation bars but the OS still reserves
/// the swipe gesture bands.
const double kDesktopSafeTop = 34;
const double kDesktopSafeBottom = 26;
const double kDesktopSafeSide = 18;

/// System gesture insets for the remote-desktop surface.
final class DesktopSafeInsets {
  const DesktopSafeInsets({
    this.top = kDesktopSafeTop,
    this.bottom = kDesktopSafeBottom,
    this.left = kDesktopSafeSide,
    this.right = kDesktopSafeSide,
  });

  static const system = DesktopSafeInsets();

  final double top;
  final double bottom;
  final double left;
  final double right;

  @override
  bool operator ==(Object other) =>
      other is DesktopSafeInsets &&
      other.top == top &&
      other.bottom == bottom &&
      other.left == left &&
      other.right == right;

  @override
  int get hashCode => Object.hash(top, bottom, left, right);
}

/// Letterbox-aware layout for the remote desktop interaction surface.
///
/// Video content is fitted with [applyBoxFit] exactly like the renderer, so the
/// unused letterbox strips are known before any control is positioned. Controls
/// prefer those strips (left/right rails in landscape, top/bottom bars in
/// portrait) and fall back to an overlay when the content fills the viewport.
final class DesktopInteractionLayout {
  DesktopInteractionLayout({
    required this.viewport,
    required this.videoSize,
    this.fit = BoxFit.contain,
    this.safeInsets = DesktopSafeInsets.system,
  });

  final Size viewport;
  final Size videoSize;
  final BoxFit fit;
  final DesktopSafeInsets safeInsets;

  FittedSizes get fittedSizes {
    if (viewport.isEmpty || videoSize.isEmpty) {
      return FittedSizes(Size.zero, Size.zero);
    }
    return applyBoxFit(fit, videoSize, viewport);
  }

  /// The painted video rectangle in viewport coordinates, without local zoom.
  Rect get contentRect {
    final destination = fittedSizes.destination;
    if (destination.isEmpty) return Rect.zero;
    return Alignment.center.inscribe(destination, Offset.zero & viewport);
  }

  /// Region safe from Android system gestures.
  Rect get safeRect {
    final left = safeInsets.left.clamp(0.0, viewport.width);
    final top = safeInsets.top.clamp(0.0, viewport.height);
    final right = (viewport.width - safeInsets.right).clamp(
      0.0,
      viewport.width,
    );
    final bottom = (viewport.height - safeInsets.bottom).clamp(
      0.0,
      viewport.height,
    );
    return Rect.fromLTRB(
      math.min(left, right),
      math.min(top, bottom),
      math.max(left, right),
      math.max(top, bottom),
    );
  }

  bool get isPortrait => viewport.height > viewport.width;

  /// Unused strip left of the video, clipped to the safe region.
  Rect? get leftRail => _rail(
    Rect.fromLTRB(
      safeRect.left,
      safeRect.top,
      math.max(safeRect.left, contentRect.left),
      safeRect.bottom,
    ),
  );

  /// Unused strip right of the video, clipped to the safe region.
  Rect? get rightRail => _rail(
    Rect.fromLTRB(
      math.min(safeRect.right, contentRect.right),
      safeRect.top,
      safeRect.right,
      safeRect.bottom,
    ),
  );

  /// Unused strip above the video, clipped to the safe region.
  Rect? get topBar => _rail(
    Rect.fromLTRB(
      safeRect.left,
      safeRect.top,
      safeRect.right,
      math.max(safeRect.top, contentRect.top),
    ),
  );

  /// Unused strip below the video, clipped to the safe region.
  Rect? get bottomBar => _rail(
    Rect.fromLTRB(
      safeRect.left,
      math.min(safeRect.bottom, contentRect.bottom),
      safeRect.right,
      safeRect.bottom,
    ),
  );

  static Rect? _rail(Rect rect) {
    if (rect.width <= 0.5 || rect.height <= 0.5) return null;
    return rect;
  }

  /// True when the fitted video does not leave a usable letterbox strip.
  bool get contentFills =>
      leftRail == null &&
      rightRail == null &&
      topBar == null &&
      bottomBar == null;

  /// Default anchor position: the centre of the first usable letterbox strip,
  /// otherwise a bottom-centre overlay inside the safe region.
  ///
  /// Centring the puck along the strip's long axis leaves the full petal ring
  /// room to open on the side facing the video, even when the strip is narrow.
  Offset get defaultAnchor {
    final radius = kDesktopAnchorDiameter / 2;
    final candidates = <Rect>[
      if (isPortrait) ...[
        ?bottomBar,
        ?topBar,
        ?leftRail,
        ?rightRail,
      ] else ...[
        ?leftRail,
        ?rightRail,
        ?bottomBar,
        ?topBar,
      ],
    ];
    for (final strip in candidates) {
      if (strip.width >= kDesktopAnchorDiameter + 4 &&
          strip.height >= kDesktopAnchorDiameter + 4) {
        return clampAnchor(
          strip.width > strip.height
              ? Offset(safeRect.center.dx, strip.center.dy)
              : Offset(strip.center.dx, safeRect.center.dy),
        );
      }
    }
    // With no letterbox strip the petals open over the video. Keep enough
    // vertical room below the puck for the ring instead of putting it in a
    // corner where half the petals would be clamped on top of each other.
    final clearance = kDesktopPetalRadius + kDesktopPetalDiameter / 2 + 10;
    final y = math.max(safeRect.top + radius, safeRect.bottom - clearance);
    return clampAnchor(Offset(safeRect.center.dx, y));
  }

  /// Bounds of an anchor puck centred at [center].
  Rect anchorRect(Offset center, {double diameter = kDesktopAnchorDiameter}) =>
      Rect.fromCenter(center: center, width: diameter, height: diameter);

  /// Clamps an anchor centre so the whole puck stays inside the safe region and
  /// out of the top system-gesture band.
  Offset clampAnchor(
    Offset center, {
    double diameter = kDesktopAnchorDiameter,
  }) {
    final radius = diameter / 2;
    final minX = safeRect.left + radius;
    final maxX = safeRect.right - radius;
    final minY = safeRect.top + radius;
    final maxY = safeRect.bottom - radius;
    if (maxX < minX || maxY < minY) {
      return safeRect.center;
    }
    return Offset(center.dx.clamp(minX, maxX), center.dy.clamp(minY, maxY));
  }

  /// Petal centres arranged on an arc that points away from the nearest edge.
  ///
  /// Each centre is clamped so the 58 dp petal stays inside the safe region.
  /// A short relaxation pass separates petals that clamping pushed together,
  /// which keeps the menu usable after the anchor is dragged into a corner.
  List<Offset> petalCenters(
    Offset anchor, {
    int count = 5,
    double radius = kDesktopPetalRadius,
    double spread = math.pi * 0.72,
  }) {
    if (count <= 0) return const [];
    final viewportCenter = viewport.center(Offset.zero);
    var base = math.atan2(
      viewportCenter.dy - anchor.dy,
      viewportCenter.dx - anchor.dx,
    );
    if ((viewportCenter - anchor).distance < 30) {
      base = -math.pi / 2;
    }
    final petalRadius = kDesktopPetalDiameter / 2;
    final minX = safeRect.left + petalRadius;
    final maxX = safeRect.right - petalRadius;
    final minY = safeRect.top + petalRadius;
    final maxY = safeRect.bottom - petalRadius;
    final centers = List<Offset>.generate(count, (index) {
      final angle = count == 1
          ? base
          : base + (index - (count - 1) / 2) * (spread / (count - 1));
      final raw = anchor + Offset(math.cos(angle), math.sin(angle)) * radius;
      if (maxX < minX || maxY < minY) return raw;
      return Offset(raw.dx.clamp(minX, maxX), raw.dy.clamp(minY, maxY));
    }, growable: false);
    if (maxX < minX || maxY < minY) return centers;
    _separatePetals(
      centers,
      anchor,
      minX: minX,
      maxX: maxX,
      minY: minY,
      maxY: maxY,
    );
    return centers;
  }

  /// Pushes overlapping petals apart while keeping every centre in the safe
  /// region and outside the anchor puck.
  static void _separatePetals(
    List<Offset> centers,
    Offset anchor, {
    required double minX,
    required double maxX,
    required double minY,
    required double maxY,
  }) {
    final petalGap = kDesktopPetalDiameter + 6;
    final anchorGap = (kDesktopAnchorDiameter + kDesktopPetalDiameter) / 2 + 4;
    for (var pass = 0; pass < 24; pass++) {
      var moved = false;
      for (var i = 0; i < centers.length; i++) {
        for (var j = i + 1; j < centers.length; j++) {
          final delta = centers[j] - centers[i];
          final distance = delta.distance;
          if (distance >= petalGap) continue;
          final direction = distance < 0.001
              ? Offset(math.cos(i * 2.4), math.sin(i * 2.4))
              : delta / distance;
          final push = (petalGap - distance) / 2 + 0.1;
          centers[i] = _clampInside(
            centers[i] - direction * push,
            minX,
            maxX,
            minY,
            maxY,
          );
          centers[j] = _clampInside(
            centers[j] + direction * push,
            minX,
            maxX,
            minY,
            maxY,
          );
          moved = true;
        }
        // Keep the puck itself clear so petals never cover the anchor.
        final fromAnchor = centers[i] - anchor;
        final anchorDistance = fromAnchor.distance;
        if (anchorDistance < anchorGap) {
          final direction = anchorDistance < 0.001
              ? const Offset(1, 0)
              : fromAnchor / anchorDistance;
          centers[i] = _clampInside(
            anchor + direction * anchorGap,
            minX,
            maxX,
            minY,
            maxY,
          );
          moved = true;
        }
      }
      if (!moved) return;
    }
  }

  static Offset _clampInside(
    Offset value,
    double minX,
    double maxX,
    double minY,
    double maxY,
  ) => Offset(value.dx.clamp(minX, maxX), value.dy.clamp(minY, maxY));

  /// Mapping between viewport coordinates and normalized remote coordinates.
  ///
  /// [zoom] and [pan] mirror the local pinch-to-zoom transform, so direct taps
  /// and trackpad deltas keep working while the view is magnified.
  DesktopPointerSurface pointerSurface({
    double zoom = 1,
    Offset pan = Offset.zero,
  }) {
    return DesktopPointerSurface(
      contentRect: contentRect,
      zoom: zoom <= 0 ? 1 : zoom,
      pan: pan,
    );
  }
}

/// Coordinate mapper for direct taps and relative trackpad movement.
final class DesktopPointerSurface {
  const DesktopPointerSurface({
    required this.contentRect,
    this.zoom = 1,
    this.pan = Offset.zero,
  });

  final Rect contentRect;
  final double zoom;
  final Offset pan;

  bool get isEmpty => contentRect.width <= 0 || contentRect.height <= 0;

  Offset? toNormalized(Offset local) {
    if (isEmpty) return null;
    final center = contentRect.center;
    final untransformed = center + (local - pan - center) / zoom;
    if (untransformed.dx < contentRect.left ||
        untransformed.dx > contentRect.right ||
        untransformed.dy < contentRect.top ||
        untransformed.dy > contentRect.bottom) {
      return null;
    }
    return Offset(
      ((untransformed.dx - contentRect.left) / contentRect.width).clamp(
        0.0,
        1.0,
      ),
      ((untransformed.dy - contentRect.top) / contentRect.height).clamp(
        0.0,
        1.0,
      ),
    );
  }

  Offset? toLocal(Offset normalized) {
    if (isEmpty) return null;
    final base = Offset(
      contentRect.left + normalized.dx * contentRect.width,
      contentRect.top + normalized.dy * contentRect.height,
    );
    final center = contentRect.center;
    return center + (base - center) * zoom + pan;
  }

  /// Converts a viewport pixel delta into normalized video units.
  Offset normalizedDelta(Offset delta) {
    if (isEmpty) return Offset.zero;
    return Offset(
      delta.dx / contentRect.width / zoom,
      delta.dy / contentRect.height / zoom,
    );
  }
}
