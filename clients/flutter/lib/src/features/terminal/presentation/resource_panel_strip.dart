part of 'terminal_resource_panel.dart';


List<TerminalResourceUsage> terminalResourceSamples(TerminalInfo terminal) {
  final samples = terminal.resourceHistory
      .map((sample) => sample.deepCopy())
      .toList();
  if (terminal.hasResources()) {
    final current = terminal.resources;
    final duplicate =
        samples.isNotEmpty &&
        current.sampledAtUnixNano == samples.last.sampledAtUnixNano &&
        current.pid == samples.last.pid &&
        current.cpuPercentX100 == samples.last.cpuPercentX100 &&
        current.memoryBytes == samples.last.memoryBytes;
    if (!duplicate) samples.add(current.deepCopy());
  }
  return List.unmodifiable(samples);
}

typedef TerminalResourceTotals = ({
  int cpuX100,
  int memoryBytes,
  int reportingCount,
  int runningCount,
});

TerminalResourceTotals? terminalResourceTotals(
  Iterable<TerminalInfo> terminals,
) {
  final running = terminals
      .where(
        (terminal) => terminal.state == TerminalState.TERMINAL_STATE_RUNNING,
      )
      .toList(growable: false);
  final current = <TerminalResourceUsage>[
    for (final terminal in running) ?_currentTerminalResource(terminal),
  ];
  if (current.isEmpty) return null;
  return (
    cpuX100: current.fold<int>(
      0,
      (sum, sample) => sum + math.max(0, sample.cpuPercentX100),
    ),
    memoryBytes: current.fold<int>(
      0,
      (sum, sample) => sum + math.max(0, sample.memoryBytes.toInt()),
    ),
    reportingCount: current.length,
    runningCount: running.length,
  );
}

typedef TerminalResourceSeries = ({
  List<double> cpuPercent,
  List<double> memoryBytes,
});

TerminalResourceSeries terminalAggregateResourceSeries(
  Iterable<TerminalInfo> terminals,
) {
  final histories = terminals
      .where(
        (terminal) => terminal.state == TerminalState.TERMINAL_STATE_RUNNING,
      )
      .map(terminalResourceSamples)
      .where((samples) => samples.isNotEmpty)
      .toList(growable: false);
  final sampleCount = histories.fold<int>(
    0,
    (largest, samples) => math.max(largest, samples.length),
  );
  final cpu = <double>[];
  final memory = <double>[];
  for (var position = 0; position < sampleCount; position++) {
    final distanceFromLatest = sampleCount - position;
    var cpuTotal = 0.0;
    var memoryTotal = 0.0;
    for (final samples in histories) {
      final index = samples.length - distanceFromLatest;
      if (index < 0) continue;
      cpuTotal += math.max(0, samples[index].cpuPercentX100) / 100;
      memoryTotal += math.max(0, samples[index].memoryBytes.toInt()).toDouble();
    }
    cpu.add(cpuTotal);
    memory.add(memoryTotal);
  }
  return (
    cpuPercent: List.unmodifiable(cpu),
    memoryBytes: List.unmodifiable(memory),
  );
}

TerminalResourceUsage? _currentTerminalResource(TerminalInfo terminal) {
  final samples = terminalResourceSamples(terminal);
  return samples.isEmpty ? null : samples.last;
}

enum TerminalResourceMetric { cpu, memory }

final class TerminalResourceStrip extends StatelessWidget {
  const TerminalResourceStrip({super.key, required this.terminals});

  final List<TerminalInfo> terminals;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final totals = terminalResourceTotals(terminals);
    final runningCount = terminals
        .where(
          (terminal) => terminal.state == TerminalState.TERMINAL_STATE_RUNNING,
        )
        .length;
    final canOpen = totals != null;
    final cpuPercent = totals == null ? 0.0 : totals.cpuX100 / 100.0;
    final cpu = totals == null ? '--' : '${cpuPercent.toStringAsFixed(1)}%';
    final memory = totals == null
        ? '--'
        : formatResourceBytes(totals.memoryBytes);
    final cpuColor = _cpuMetricColor(palette, cpuPercent);
    return Container(
      margin: const EdgeInsets.fromLTRB(16, 0, 16, 12),
      padding: const EdgeInsets.symmetric(vertical: 10, horizontal: 4),
      decoration: anyttyCardDecoration(context, radius: 18),
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: 48),
        child: IntrinsicHeight(
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Expanded(
                child: _ResourceStripCell(
                  label: anyttyText(context, en: 'Running', zh: '运行中'),
                  value: '$runningCount',
                  dotColor: runningCount > 0 ? palette.success : palette.faint,
                ),
              ),
              VerticalDivider(
                width: 1,
                indent: 6,
                endIndent: 6,
                color: palette.border,
              ),
              Expanded(
                child: _ResourceStripCell(
                  key: const ValueKey('terminal-resource-strip-cpu'),
                  label: 'CPU',
                  value: cpu,
                  dotColor: canOpen ? cpuColor : palette.faint,
                  enabled: canOpen,
                  onTap: () => showTerminalAggregateResourceDetails(
                    context,
                    terminals,
                    initialMetric: TerminalResourceMetric.cpu,
                  ),
                ),
              ),
              VerticalDivider(
                width: 1,
                indent: 6,
                endIndent: 6,
                color: palette.border,
              ),
              Expanded(
                child: _ResourceStripCell(
                  key: const ValueKey('terminal-resource-strip-memory'),
                  label: anyttyText(context, en: 'Memory', zh: '内存'),
                  value: memory,
                  dotColor: canOpen ? palette.warning : palette.faint,
                  enabled: canOpen,
                  onTap: () => showTerminalAggregateResourceDetails(
                    context,
                    terminals,
                    initialMetric: TerminalResourceMetric.memory,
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

Color _cpuMetricColor(AnyttyPalette palette, double cpuPercent) {
  if (cpuPercent >= 80) return palette.danger;
  if (cpuPercent >= 50) return palette.warning;
  return palette.accent;
}

final class _ResourceStripCell extends StatelessWidget {
  const _ResourceStripCell({
    super.key,
    required this.label,
    required this.value,
    required this.dotColor,
    this.enabled = false,
    this.onTap,
  });

  final String label;
  final String value;
  final Color dotColor;
  final bool enabled;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final content = Padding(
      padding: const EdgeInsets.symmetric(horizontal: 6),
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          Row(
            mainAxisAlignment: MainAxisAlignment.center,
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
              const SizedBox(width: 5),
              Flexible(
                child: Text(
                  label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: palette.muted,
                    fontSize: 10.5,
                    fontWeight: FontWeight.w600,
                    height: 1.1,
                  ),
                ),
              ),
              if (enabled) ...[
                const SizedBox(width: 2),
                Icon(
                  Icons.chevron_right_rounded,
                  size: 12,
                  color: palette.faint,
                ),
              ],
            ],
          ),
          const SizedBox(height: 5),
          Text(
            value,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: palette.text,
              fontFamily: 'JetBrainsMonoNerd',
              fontSize: 14,
              fontWeight: FontWeight.w700,
              height: 1.1,
              fontFeatures: const [FontFeature.tabularFigures()],
            ),
          ),
        ],
      ),
    );
    if (!enabled || onTap == null) return content;
    return Semantics(
      button: true,
      label: '$label $value',
      child: Material(
        color: Colors.transparent,
        child: InkWell(
          onTap: onTap,
          borderRadius: BorderRadius.circular(12),
          child: content,
        ),
      ),
    );
  }
}

final class TerminalResourceInlineSummary extends StatelessWidget {
  const TerminalResourceInlineSummary({
    super.key,
    required this.terminal,
    required this.onTap,
  });

  final TerminalInfo terminal;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    final dark = Theme.of(context).brightness == Brightness.dark;
    final samples = terminalResourceSamples(terminal);
    final current = _currentTerminalResource(terminal);
    final cpuPercent = current == null ? 0.0 : current.cpuPercentX100 / 100.0;
    final cpu = current == null ? '--' : '${cpuPercent.toStringAsFixed(1)}%';
    final memory = current == null
        ? '--'
        : formatResourceBytes(current.memoryBytes.toInt());
    final cpuColor = current == null
        ? palette.muted
        : _cpuMetricColor(palette, cpuPercent);
    final memoryColor = current == null ? palette.muted : palette.warning;
    final cpuSamples = samples
        .map((sample) => math.max(0, sample.cpuPercentX100) / 100)
        .toList(growable: false);
    final memorySamples = samples
        .map((sample) => math.max(0, sample.memoryBytes.toInt()).toDouble())
        .toList(growable: false);
    return LayoutBuilder(
      builder: (context, constraints) {
        final compact = constraints.maxWidth < 210;
        return Semantics(
          button: current != null,
          label: current == null
              ? 'Resource snapshot unavailable'
              : 'Resource snapshot, $cpu CPU, $memory memory',
          child: Material(
            color: dark
                ? palette.surfaceRaised
                : const Color(0xFFF6F8FC),
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(12),
              side: BorderSide(
                color: dark
                    ? palette.border
                    : palette.border.withValues(alpha: 0.72),
              ),
            ),
            child: InkWell(
              key: ValueKey('resources-${terminal.ref.terminalId}'),
              borderRadius: BorderRadius.circular(12),
              onTap: current == null ? null : onTap,
              child: Padding(
                padding: EdgeInsets.symmetric(
                  horizontal: compact ? 6 : 10,
                  vertical: compact ? 4 : 7,
                ),
                child: Row(
                  children: [
                    Expanded(
                      child: _InlineMetric(
                        label: 'CPU',
                        value: cpu,
                        color: cpuColor,
                        samples: cpuSamples,
                        compact: compact,
                        chartKey: ValueKey(
                          'terminal-resource-sparkline-cpu-${terminal.ref.terminalId}',
                        ),
                      ),
                    ),
                    Container(
                      width: 1,
                      height: compact ? 18 : 22,
                      margin: EdgeInsets.symmetric(
                        horizontal: compact ? 6 : 10,
                      ),
                      color: palette.border,
                    ),
                    Expanded(
                      child: _InlineMetric(
                        label: 'RAM',
                        value: memory,
                        color: memoryColor,
                        samples: memorySamples,
                        compact: compact,
                        chartKey: ValueKey(
                          'terminal-resource-sparkline-memory-${terminal.ref.terminalId}',
                        ),
                      ),
                    ),
                    if (!compact && current != null) ...[
                      const SizedBox(width: 2),
                      Icon(
                        Icons.chevron_right_rounded,
                        size: 15,
                        color: palette.faint,
                      ),
                    ],
                  ],
                ),
              ),
            ),
          ),
        );
      },
    );
  }
}

final class _InlineMetric extends StatelessWidget {
  const _InlineMetric({
    required this.label,
    required this.value,
    required this.color,
    required this.samples,
    required this.compact,
    required this.chartKey,
  });

  final String label;
  final String value;
  final Color color;
  final List<double> samples;
  final bool compact;
  final Key chartKey;

  @override
  Widget build(BuildContext context) {
    final palette = AnyttyPalette.of(context);
    return LayoutBuilder(
      builder: (context, constraints) {
        final chartWidth = compact
            ? (constraints.maxWidth * 0.28).clamp(18.0, 26.0)
            : (constraints.maxWidth * 0.32).clamp(32.0, 48.0);
        return Row(
          children: [
            SizedBox(
              key: chartKey,
              width: chartWidth,
              height: compact ? 16 : 22,
              child: CustomPaint(
                painter: _InlineSparklinePainter(
                  values: samples,
                  color: color,
                  baselineColor: palette.border,
                ),
              ),
            ),
            SizedBox(width: compact ? 4 : 8),
            Expanded(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                mainAxisAlignment: MainAxisAlignment.center,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: color,
                      fontSize: compact ? 8 : 9.5,
                      height: 1.05,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                  const SizedBox(height: 2),
                  Text(
                    value,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: palette.text,
                      fontFamily: 'JetBrainsMonoNerd',
                      fontSize: compact ? 9.5 : 12,
                      height: 1.05,
                      fontWeight: FontWeight.w700,
                      fontFeatures: const [FontFeature.tabularFigures()],
                    ),
                  ),
                ],
              ),
            ),
          ],
        );
      },
    );
  }
}

final class _InlineSparklinePainter extends CustomPainter {
  const _InlineSparklinePainter({
    required this.values,
    required this.color,
    required this.baselineColor,
  });

  final List<double> values;
  final Color color;
  final Color baselineColor;

  @override
  void paint(Canvas canvas, Size size) {
    final baselinePaint = Paint()
      ..color = baselineColor.withValues(alpha: 0.7)
      ..strokeWidth = 1;
    canvas.drawLine(
      Offset(0, size.height - 1),
      Offset(size.width, size.height - 1),
      baselinePaint,
    );
    if (values.isEmpty) return;

    final minimum = values.reduce(math.min);
    final maximum = values.reduce(math.max);
    final range = maximum - minimum;
    final path = Path();
    for (var index = 0; index < values.length; index++) {
      final x = values.length == 1
          ? size.width / 2
          : size.width * index / (values.length - 1);
      final normalized = range == 0 ? 0.5 : (values[index] - minimum) / range;
      final y = size.height - 2.5 - normalized * (size.height - 5.5);
      if (index == 0) {
        path.moveTo(x, y);
      } else {
        path.lineTo(x, y);
      }
    }

    final linePaint = Paint()
      ..color = color
      ..style = PaintingStyle.stroke
      ..strokeWidth = 1.7
      ..strokeCap = StrokeCap.round
      ..strokeJoin = StrokeJoin.round;
    if (values.length == 1) {
      final y = size.height / 2;
      canvas.drawLine(Offset(0, y), Offset(size.width, y), linePaint);
    } else {
      final fill = Paint()
        ..shader = LinearGradient(
          begin: Alignment.topCenter,
          end: Alignment.bottomCenter,
          colors: [color.withValues(alpha: 0.22), color.withValues(alpha: 0)],
        ).createShader(Offset.zero & size)
        ..style = PaintingStyle.fill;
      final area = Path.from(path)
        ..lineTo(size.width, size.height - 1)
        ..lineTo(0, size.height - 1)
        ..close();
      canvas.drawPath(area, fill);
      canvas.drawPath(path, linePaint);
    }
  }

  @override
  bool shouldRepaint(covariant _InlineSparklinePainter oldDelegate) {
    if (oldDelegate.color != color ||
        oldDelegate.baselineColor != baselineColor ||
        oldDelegate.values.length != values.length) {
      return true;
    }
    for (var index = 0; index < values.length; index++) {
      if (oldDelegate.values[index] != values[index]) return true;
    }
    return false;
  }
}
