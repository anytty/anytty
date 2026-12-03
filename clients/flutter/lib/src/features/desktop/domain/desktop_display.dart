/// One display the endpoint can capture.
///
/// [width]/[height] are host point bounds used for normalized input mapping;
/// [pixelWidth]/[pixelHeight] are the capture aspect reported to the video
/// pipeline. [id] is opaque to the client and is sent back as `displayId` when
/// opening or reconnecting a desktop session.
final class DesktopDisplay {
  const DesktopDisplay({
    required this.id,
    required this.name,
    this.x = 0,
    this.y = 0,
    required this.width,
    required this.height,
    int? pixelWidth,
    int? pixelHeight,
    this.primary = false,
    this.scale = 1,
  }) : pixelWidth = pixelWidth ?? width,
       pixelHeight = pixelHeight ?? height;

  final int id;
  final String name;
  final int x;
  final int y;
  final int width;
  final int height;
  final int pixelWidth;
  final int pixelHeight;
  final bool primary;
  final double scale;

  /// Parser for the development HTTP harness. Production offers come through
  /// the typed access protobuf and are converted in EndpointDesktopSignaling.
  factory DesktopDisplay.fromJson(Map<String, Object?> json) {
    int intValue(String key, [int fallback = 0]) {
      final value = json[key];
      return value is num ? value.toInt() : fallback;
    }

    final width = intValue('width');
    final height = intValue('height');
    return DesktopDisplay(
      id: intValue('id'),
      name: json['name'] is String && (json['name'] as String).isNotEmpty
          ? json['name'] as String
          : 'Display ${intValue('id')}',
      x: intValue('x'),
      y: intValue('y'),
      width: width,
      height: height,
      pixelWidth: intValue('pixelWidth', width),
      pixelHeight: intValue('pixelHeight', height),
      primary: json['primary'] == true,
      scale: json['scale'] is num ? (json['scale'] as num).toDouble() : 1,
    );
  }

  double get aspectRatio => pixelHeight > 0 ? pixelWidth / pixelHeight : 16 / 9;

  String get resolutionLabel => '$pixelWidth×$pixelHeight';

  String get label => primary ? '$name · Primary' : name;

  @override
  bool operator ==(Object other) =>
      other is DesktopDisplay &&
      other.id == id &&
      other.name == name &&
      other.x == x &&
      other.y == y &&
      other.width == width &&
      other.height == height &&
      other.pixelWidth == pixelWidth &&
      other.pixelHeight == pixelHeight &&
      other.primary == primary &&
      other.scale == scale;

  @override
  int get hashCode => Object.hash(
    id,
    name,
    x,
    y,
    width,
    height,
    pixelWidth,
    pixelHeight,
    primary,
    scale,
  );

  @override
  String toString() => 'DesktopDisplay($id, $name, $resolutionLabel)';
}
