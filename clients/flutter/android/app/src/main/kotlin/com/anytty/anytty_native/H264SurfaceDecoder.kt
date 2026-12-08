package com.anytty.app

import android.media.MediaCodec
import android.media.MediaCodecList
import android.media.MediaFormat
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.util.Log
import android.view.Choreographer
import android.view.Surface
import java.nio.ByteBuffer
import java.util.ArrayDeque
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit

/**
 * Decodes Annex-B H.264 or H.265 access units with MediaCodec into a Flutter
 * surface.
 *
 * The Go/Pion stream repeats parameter sets on the first keyframe, so Annex-B
 * input is self-describing: the decoder configures only after it sees a
 * random-access picture, feeds the complete access unit, and relies on the
 * host's keyframes to recover from packet loss. A codec that stops producing
 * output is torn down and rebuilt at the next keyframe instead of leaving a
 * frozen or gray texture on screen.
 */
internal class H264SurfaceDecoder(
    private val surface: Surface,
    private val width: Int,
    private val height: Int,
    private val codec: String,
    private val onRecoveryNeeded: () -> Unit = {},
    private val onFrameAvailable: () -> Unit,
) {
    private val hevc = codec.equals("h265", ignoreCase = true) ||
        codec.equals("hevc", ignoreCase = true)
    private val queue = LinkedBlockingQueue<Frame>(MAX_QUEUED_FRAMES)
    private val inputTimes = HashMap<Long, Long>()
    private var lastPresentationTimeUs = 0L
    private val parameterSetLock = Any()
    private var cachedVps: ByteArray? = null
    private var cachedSps: ByteArray? = null
    private var cachedPps: ByteArray? = null

    @Volatile
    var lastHostTiming: HostTiming? = null
        private set
    @Volatile
    var droppedFrames: Long = 0L
        private set
    @Volatile
    var codecName: String? = null
        private set
    @Volatile
    var fusedKeyframes: Long = 0L
        private set
    @Volatile
    var lateDrops: Long = 0L
        private set
    @Volatile
    var decoderFrames: Long = 0L
        private set
    @Volatile
    var decoderInputFrames: Long = 0L
        private set
    @Volatile
    var decoderInputDrops: Long = 0L
        private set
    @Volatile
    var decoderInputTimeouts: Long = 0L
        private set
    @Volatile
    var keyframeCount: Long = 0L
        private set
    @Volatile
    var lastKeyframeAtMs: Long = 0L
        private set
    @Volatile
    var presentedFrames: Long = 0L
        private set
    @Volatile
    var presentationDrops: Long = 0L
        private set
    @Volatile
    var lastCodecDecodeMs: Long = -1L
        private set
    @Volatile
    var lastReleaseMs: Long = -1L
        private set

    val queuedFrames: Int
        get() = queue.size
    val presentationDepth: Int
        get() = synchronized(presentationLock) { pendingPresentation.size }
    private var thread: Thread? = null

    private val presentationLock = Any()
    private val pendingPresentation = ArrayDeque<PendingFrame>()
    private var presentationCodec: MediaCodec? = null
    private var presentationScheduled = false
    // INVARIANT: release decoded frames immediately. The old Choreographer
    // queue waited for the next display vsync on the UI thread and then let
    // Flutter schedule another frame, which added a full extra composition
    // cycle to every frame. The SurfaceTexture/Flutter pipeline already
    // presents at vsync; only fall back to explicit pacing if a device proves
    // it cannot keep up, and measure glass-to-photon before enabling it.
    @Volatile
    private var presentationPacingEnabled = false
    private val mainHandler = Handler(Looper.getMainLooper())
    private val choreographer: Choreographer? = try {
        Choreographer.getInstance()
    } catch (_: Throwable) {
        null
    }

    @Volatile
    private var running = true
    @Volatile
    private var lowLatencyConfigsEnabled = true
    @Volatile
    private var damageRequested = false

    private data class PendingFrame(
        val index: Int,
        val presentationTimeUs: Long,
    )

    private val frameCallback = object : Choreographer.FrameCallback {
        override fun doFrame(frameTimeNanos: Long) {
            present(frameTimeNanos)
        }
    }

    fun markDamaged(reason: String) {
        damageRequested = true
        Log.w(TAG, "decoder damage requested: $reason")
        onRecoveryNeeded()
    }

    fun start() {
        val worker = Thread({ runDecoder() }, "anytty-desktop-decoder")
        worker.start()
        thread = worker
    }

    /**
     * Enqueues one Annex-B access unit without parsing it.
     *
     * This runs on the native JNI feeder thread. Parameter-set caching and SEI
     * parsing walk the whole access unit (a screen IDR is ~270 KB), so doing
     * that work on the UI/platform thread would block frame scheduling. The
     * decoder worker parses the unit instead.
     */
    fun offer(frame: ByteArray) {
        if (!running || frame.isEmpty()) return
        // Use the Choreographer/releaseOutputBuffer clock for presentation
        // timestamps so the pacer can compare against frameTimeNanos.
        val now = System.nanoTime() / 1_000L
        val presentationTimeUs = if (now > lastPresentationTimeUs) {
            now
        } else {
            lastPresentationTimeUs + 1L
        }
        lastPresentationTimeUs = presentationTimeUs
        val queued = Frame(frame, presentationTimeUs)
        // INVARIANT: backpressure, never trim an encoded reference frame.
        // Dropping a compressed P-frame breaks the reference chain and leaves
        // persistent mosaic. The feeder thread may block here while MediaCodec
        // drains; the Go queue then forces an IDR only if the whole bounded
        // pipeline is genuinely stuck.
        try {
            while (running) {
                if (queue.offer(queued, 50, TimeUnit.MILLISECONDS)) return
            }
        } catch (_: InterruptedException) {
            Thread.currentThread().interrupt()
        }
    }

    fun stop() {
        running = false
        val worker = thread ?: return
        worker.interrupt()
        try {
            worker.join(STOP_TIMEOUT_MILLIS)
        } catch (error: InterruptedException) {
            Thread.currentThread().interrupt()
        }
        if (worker.isAlive) {
            Log.w(TAG, "MediaCodec thread did not stop within ${STOP_TIMEOUT_MILLIS}ms")
        }
        thread = null
    }

    private fun runDecoder() {
        android.os.Process.setThreadPriority(
            android.os.Process.THREAD_PRIORITY_DISPLAY,
        )
        var codec: MediaCodec? = null
        var pending: Frame? = null
        var codecStartedAt = 0L
        var lastOutputAt = 0L
        var waitingForKeyframe = true
        var lastBackpressureLogAt = 0L
        val info = MediaCodec.BufferInfo()
        try {
            while (running) {
                if (damageRequested) {
                    damageRequested = false
                    val dropped = queue.size
                    queue.clear()
                    pending = null
                    inputTimes.clear()
                    decoderInputDrops += dropped.toLong()
                    droppedFrames += dropped
                    val active = codec
                    if (active != null) {
                        synchronized(presentationLock) {
                            for (frame in pendingPresentation) {
                                try {
                                    active.releaseOutputBuffer(frame.index, false)
                                } catch (_: Throwable) {
                                    // The codec is stopping.
                                }
                            }
                            pendingPresentation.clear()
                            presentationScheduled = false
                        }
                        codec = release(active)
                    }
                    waitingForKeyframe = true
                    Log.w(
                        TAG,
                        "decoder marked damaged; dropped=$dropped waiting for IDR",
                    )
                    continue
                }
                val current = codec
                if (current != null) {
                    val rendered = drainOutput(current, info)
                    val now = SystemClock.elapsedRealtime()
                    if (rendered > 0) lastOutputAt = now
                    if (rendered == 0 &&
                        queue.isNotEmpty() &&
                        now - lastOutputAt > 100 &&
                        now - lastBackpressureLogAt > 500
                    ) {
                        lastBackpressureLogAt = now
                        Log.w(
                            TAG,
                            "decoder backpressure: queue=${queue.size} " +
                                "sinceOutput=${now - lastOutputAt}ms",
                        )
                    }
                    if (inputTimes.isNotEmpty() &&
                        now - lastOutputAt > OUTPUT_STALL_MILLIS &&
                        now - codecStartedAt > OUTPUT_STALL_GRACE_MILLIS
                    ) {
                        Log.w(TAG, "decoder produced no frames with ${inputTimes.size} pending inputs; waiting for next IDR")
                        lowLatencyConfigsEnabled = false
                        codec = release(current)
                        waitingForKeyframe = true
                        pending = null
                        inputTimes.clear()
                        onRecoveryNeeded()
                        continue
                    }
                }

                if (!running) break
                val queuedFrame = pending ?: try {
                    queue.poll(POLL_TIMEOUT_MILLIS, TimeUnit.MILLISECONDS)
                } catch (error: InterruptedException) {
                    null
                } ?: continue
                pending = queuedFrame
                val accessUnit = queuedFrame.data
                cacheParameterSets(accessUnit)
                parseHostTiming(accessUnit)

                val isKeyframe = containsIdr(accessUnit)
                if (isKeyframe) {
                    keyframeCount += 1
                    lastKeyframeAtMs = SystemClock.elapsedRealtime()
                }
                if (isKeyframe && hasParameterSets(accessUnit)) {
                    fusedKeyframes += 1
                    Log.d(TAG, "fused IDR/config access unit")
                }
                var createdCodec = false
                if (codec == null) {
                    if (!isKeyframe) {
                        dropInputFrame("non-keyframe before decoder")
                        pending = null
                        continue
                    }
                    val created = createCodec()
                    if (created == null) {
                        dropInputFrame("decoder unavailable")
                        pending = null
                        continue
                    }
                    codec = created
                    createdCodec = true
                    codecStartedAt = SystemClock.elapsedRealtime()
                    lastOutputAt = codecStartedAt
                    waitingForKeyframe = false
                } else if (waitingForKeyframe) {
                    if (!isKeyframe) {
                        dropInputFrame("waiting for recovery IDR")
                        pending = null
                        continue
                    }
                    waitingForKeyframe = false
                }

                val active = codec ?: continue
                val index = active.dequeueInputBuffer(DEQUEUE_TIMEOUT_US)
                if (index < 0) {
                    // Keep the access unit pending. A short vendor input
                    // timeout must not silently discard a reference frame.
                    decoderInputTimeouts += 1
                    if (decoderInputTimeouts % 50 == 0L) {
                        onRecoveryNeeded()
                    }
                    continue
                }
                val buffer = active.getInputBuffer(index)
                if (buffer == null) {
                    decoderInputTimeouts += 1
                    continue
                }
                buffer.clear()
                val input = if (
                    createdCodec &&
                    isKeyframe &&
                    !hasParameterSets(accessUnit)
                ) {
                    withCachedParameterSets(accessUnit)
                } else {
                    accessUnit
                }
                if (input.size > buffer.remaining()) {
                    Log.w(
                        TAG,
                        "MediaCodec input buffer too small: frame=${input.size} cap=${buffer.remaining()}",
                    )
                    try {
                        active.queueInputBuffer(index, 0, 0, 0, 0)
                    } catch (_: Throwable) {
                    }
                    dropInputFrame("frame exceeds decoder input buffer")
                    pending = null
                    waitingForKeyframe = true
                    continue
                }
                try {
                    val inputAt = SystemClock.elapsedRealtime()
                    buffer.put(input)
                    active.queueInputBuffer(
                        index,
                        0,
                        input.size,
                        queuedFrame.presentationTimeUs,
                        if (isKeyframe) MediaCodec.BUFFER_FLAG_KEY_FRAME else 0,
                    )
                    inputTimes[queuedFrame.presentationTimeUs] = inputAt
                    decoderInputFrames += 1
                    pending = null
                } catch (error: Throwable) {
                    Log.w(TAG, "MediaCodec input rejected: ${error.message}")
                    dropInputFrame("input buffer rejected")
                    pending = null
                    codec = release(active)
                    waitingForKeyframe = true
                    continue
                }
                drainOutput(active, info)
            }
        } catch (error: Throwable) {
            if (running) {
                Log.e(TAG, "MediaCodec decode loop failed", error)
                lowLatencyConfigsEnabled = false
                onRecoveryNeeded()
            }
        } finally {
            codec?.let { release(it) }
        }
    }

    private fun dropInputFrame(reason: String) {
        decoderInputDrops += 1
        droppedFrames += 1
        Log.w(TAG, "decoder input drop: $reason")
        onRecoveryNeeded()
    }

    private data class CodecConfig(
        val label: String,
        val lowLatency: Boolean = false,
        val mtkLowLatency: Boolean = false,
        val qtiLowLatency: Boolean = false,
        val operatingRate: Boolean = false,
        val includeCsd: Boolean = true,
    )

    private fun createCodec(): MediaCodec? {
        for (name in codecCandidates()) {
            for (config in codecConfigs(name)) {
                val started = tryStartCodec(name, config)
                if (started != null) return started
            }
        }
        // createDecoderByType is the last resort, including on vendors whose
        // MediaCodecList is incomplete.
        return tryStartCodec(null, CodecConfig("default"))
    }

    private fun codecConfigs(name: String?): List<CodecConfig> {
        val lower = name?.lowercase().orEmpty()
        val mtk = lower.contains("mtk") || lower.contains("mediatek")
        val qti = lower.contains("qti") || lower.contains("qcom")
        val hardware = name != null && isHardware(name, name)
        val configs = mutableListOf<CodecConfig>()
        // Ordered Moonlight-style fallback. Each attempt creates a fresh codec,
        // so an unsupported vendor key cannot poison the next configuration.
        // A codec that starts but stalls disables these hints for the rebuild.
        if (lowLatencyConfigsEnabled) {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                configs += CodecConfig("key-low-latency", lowLatency = true)
            }
            if (mtk) configs += CodecConfig("mtk-vdec-lowlatency", mtkLowLatency = true)
            if (qti) configs += CodecConfig("qti-low-latency", qtiLowLatency = true)
            if (hardware) {
                configs += CodecConfig("operating-rate-high-priority", operatingRate = true)
            }
        }
        configs += CodecConfig("base")
        // Some vendor decoders reject csd-0 even though they accept in-band
        // parameter sets. Retry the same codec without CSD before moving on.
        configs += CodecConfig("in-band", includeCsd = false)
        return configs
    }

    private fun mimeType(): String =
        if (hevc) MediaFormat.MIMETYPE_VIDEO_HEVC else MediaFormat.MIMETYPE_VIDEO_AVC

    private fun tryStartCodec(name: String?, config: CodecConfig): MediaCodec? {
        var codec: MediaCodec? = null
        return try {
            val format = MediaFormat.createVideoFormat(
                mimeType(),
                width,
                height,
            )
            format.setInteger(MediaFormat.KEY_MAX_INPUT_SIZE, MAX_INPUT_BYTES)
            if (config.lowLatency && Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                format.setInteger(MediaFormat.KEY_LOW_LATENCY, 1)
            }
            if (config.mtkLowLatency) {
                format.setInteger("vdec-lowlatency", 1)
            }
            if (config.qtiLowLatency) {
                // Known Qualcomm extension. A driver that does not support it
                // rejects this attempt and the next config is tried.
                format.setInteger("vendor.qti-ext-dec-low-latency.enable", 1)
            }
            if (config.operatingRate) {
                format.setInteger(MediaFormat.KEY_OPERATING_RATE, Short.MAX_VALUE.toInt())
                format.setInteger(MediaFormat.KEY_PRIORITY, 0)
            }
            if (config.includeCsd) {
                addCodecSpecificData(format)
            }
            val created = if (name == null) {
                MediaCodec.createDecoderByType(mimeType())
            } else {
                MediaCodec.createByCodecName(name)
            }
            codec = created
            created.configure(format, surface, null, 0)
            created.start()
            codecName = created.name
            Log.i(
                TAG,
                "decoder=${created.name} hardware=${isHardware(created.name, name)} " +
                    "config=${config.label}",
            )
            created
        } catch (error: Throwable) {
            try {
                codec?.release()
            } catch (_: Throwable) {}
            Log.w(
                TAG,
                "decoder candidate ${name ?: "default"} config=${config.label} " +
                    "failed: ${error.message}",
            )
            null
        }
    }

    /**
     * Supplies VPS/SPS/PPS as codec-specific data when the first keyframe has
     * already been parsed. Some vendor decoders otherwise re-run sequence
     * setup for every in-band parameter-set repeat, which shows up as a
     * periodic output pause at the keyframe cadence.
     */
    private fun addCodecSpecificData(format: MediaFormat) {
        val (vps, sps, pps) = synchronized(parameterSetLock) {
            Triple(cachedVps, cachedSps, cachedPps)
        }
        if (sps == null || pps == null || (hevc && vps == null)) return
        val sets = if (hevc) listOfNotNull(vps, sps, pps) else listOf(sps, pps)
        val size = sets.sumOf { 4 + it.size }
        val data = ByteBuffer.allocateDirect(size)
        for (set in sets) {
            data.put(0)
            data.put(0)
            data.put(0)
            data.put(1)
            data.put(set)
        }
        data.flip()
        format.setByteBuffer("csd-0", data)
        Log.i(TAG, "MediaFormat csd-0 hevc=$hevc bytes=$size")
    }

    private fun codecCandidates(): List<String> {
        val infos = try {
            MediaCodecList(MediaCodecList.REGULAR_CODECS).codecInfos.filter { info ->
                !info.isEncoder &&
                    info.supportedTypes.any {
                        it.equals(mimeType(), true)
                    }
            }
        } catch (error: Throwable) {
            return emptyList()
        }
        val names = LinkedHashSet<String>()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            // Qualcomm's low-latency HEVC decoder is the variant UURemote
            // selects on this class of device. Try it before the generic
            // hardware decoder; configuration failures fall through cleanly.
            infos.filter { info ->
                info.name.contains("low_latency", true) &&
                    try {
                        info.isHardwareAccelerated
                    } catch (_: Throwable) {
                        false
                    }
            }.forEach { names.add(it.name) }
            infos.filter { info ->
                try {
                    info.isHardwareAccelerated
                } catch (_: Throwable) {
                    false
                }
            }.forEach { names.add(it.name) }
        }
        infos.filter { info -> VENDOR_MARKERS.any { info.name.contains(it, true) } }
            .forEach { names.add(it.name) }
        infos.filterNot { info -> SOFTWARE_MARKERS.any { info.name.contains(it, true) } }
            .forEach { names.add(it.name) }
        infos.forEach { names.add(it.name) }
        return names.toList().also { candidates ->
            Log.i(TAG, "decoder candidates for ${mimeType()}: ${candidates.joinToString()}")
        }
    }

    private fun isHardware(name: String, requested: String?): Boolean {
        if (name.contains("software", true) ||
            SOFTWARE_MARKERS.any { name.contains(it, true) }
        ) {
            return false
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            return try {
                MediaCodecList(MediaCodecList.REGULAR_CODECS).codecInfos
                    .firstOrNull { it.name == name }?.isHardwareAccelerated == true
            } catch (_: Throwable) {
                false
            }
        }
        return requested != null
    }

    private fun enqueuePresentation(
        codec: MediaCodec,
        index: Int,
        presentationTimeUs: Long,
    ) {
        val scheduler = choreographer
        if (scheduler == null || !presentationPacingEnabled) {
            val outputAt = SystemClock.elapsedRealtime()
            inputTimes.remove(presentationTimeUs)?.let { queuedAt ->
                lastCodecDecodeMs = outputAt - queuedAt
            }
            val releaseAt = SystemClock.elapsedRealtime()
            codec.releaseOutputBuffer(index, true)
            lastReleaseMs = SystemClock.elapsedRealtime() - releaseAt
            onFrameAvailable()
            return
        }
        synchronized(presentationLock) {
            presentationCodec = codec
            while (pendingPresentation.size >= MAX_PRESENTATION_QUEUE) {
                val dropped = pendingPresentation.removeFirst()
                try {
                    codec.releaseOutputBuffer(dropped.index, false)
                    lateDrops += 1
                    presentationDrops += 1
                } catch (_: Throwable) {
                    // The codec may be stopping; the next IDR rebuilds.
                }
            }
            pendingPresentation.addLast(PendingFrame(index, presentationTimeUs))
            if (presentationScheduled) return
            presentationScheduled = true
        }
        mainHandler.post { scheduler.postFrameCallback(frameCallback) }
    }

    private fun present(frameTimeNanos: Long) {
        var codec: MediaCodec?
        var frame: PendingFrame?
        synchronized(presentationLock) {
            codec = presentationCodec
            frame = pendingPresentation.pollFirst()
            if (codec == null || frame == null) {
                presentationScheduled = false
                return
            }
        }
        val activeCodec = codec ?: return
        val pending = frame ?: return
        val late = pending.presentationTimeUs * 1_000L <
            frameTimeNanos - LATE_FRAME_NANOS
        try {
            if (late) {
                activeCodec.releaseOutputBuffer(pending.index, false)
                lateDrops += 1
            } else {
                activeCodec.releaseOutputBuffer(pending.index, frameTimeNanos)
                onFrameAvailable()
                presentedFrames += 1
            }
        } catch (error: Throwable) {
            Log.w(TAG, "present release failed: ${error.message}")
            synchronized(presentationLock) {
                presentationScheduled = false
            }
            return
        }
        // If the display cannot keep up, stop adding presentation latency
        // and fall back to immediate release. This keeps the stable 3112 path
        // available on devices whose SurfaceFlinger cadence is unknown.
        if (lateDrops >= 10 && lateDrops * 3 > presentedFrames) {
            disablePresentationPacing()
            return
        }
        var more = false
        synchronized(presentationLock) {
            more = pendingPresentation.isNotEmpty()
            if (!more) presentationScheduled = false
        }
        if (more) {
            mainHandler.post { choreographer?.postFrameCallback(frameCallback) }
        }
    }

    private fun disablePresentationPacing() {
        val frames: List<PendingFrame>
        val activeCodec: MediaCodec?
        synchronized(presentationLock) {
            if (!presentationPacingEnabled) return
            presentationPacingEnabled = false
            presentationScheduled = false
            activeCodec = presentationCodec
            frames = ArrayList(pendingPresentation)
            pendingPresentation.clear()
        }
        Log.w(TAG, "presentation pacing disabled after ${lateDrops} late frames")
        if (activeCodec != null) {
            for (frame in frames) {
                try {
                    activeCodec.releaseOutputBuffer(frame.index, true)
                    onFrameAvailable()
                } catch (_: Throwable) {
                    // The codec is stopping.
                }
            }
        }
    }

    private fun release(codec: MediaCodec): MediaCodec? {
        synchronized(presentationLock) {
            if (presentationCodec === codec) {
                presentationCodec = null
                presentationScheduled = false
                while (pendingPresentation.isNotEmpty()) {
                    val frame = pendingPresentation.removeFirst()
                    try {
                        codec.releaseOutputBuffer(frame.index, false)
                    } catch (_: Throwable) {
                        // The codec may already be stopping.
                    }
                }
            }
        }
        try {
            codec.stop()
        } catch (error: Throwable) {
            Log.w(TAG, "MediaCodec stop failed", error)
        }
        try {
            codec.release()
        } catch (error: Throwable) {
            Log.w(TAG, "MediaCodec release failed", error)
        }
        return null
    }

    private fun drainOutput(codec: MediaCodec, info: MediaCodec.BufferInfo): Int {
        var rendered = 0
        while (true) {
            val index = codec.dequeueOutputBuffer(info, 0)
            when {
                index >= 0 -> {
                    decoderFrames += 1
                    // Keep at most two decoded buffers pending and release
                    // them on Choreographer vsync. Late buffers are dropped
                    // instead of accumulating an unbounded presentation queue.
                    enqueuePresentation(codec, index, info.presentationTimeUs)
                    rendered += 1
                    if ((info.flags and MediaCodec.BUFFER_FLAG_END_OF_STREAM) != 0) {
                        return rendered
                    }
                }
                index == MediaCodec.INFO_OUTPUT_FORMAT_CHANGED -> {
                    val output = codec.outputFormat
                    Log.i(
                        TAG,
                        "MediaCodec output ${output.getInteger(MediaFormat.KEY_WIDTH)}x" +
                            "${output.getInteger(MediaFormat.KEY_HEIGHT)}",
                    )
                }
                else -> return rendered
            }
        }
    }

    /** Returns NAL unit payloads (without Annex-B start codes). */
    private fun annexBNals(data: ByteArray): List<ByteArray> {
        val starts = ArrayList<IntArray>()
        var index = 0
        while (index + 3 < data.size) {
            if (data[index] == 0.toByte() &&
                data[index + 1] == 0.toByte() &&
                data[index + 2] == 0.toByte() &&
                data[index + 3] == 1.toByte()
            ) {
                starts.add(intArrayOf(index, 4))
                index += 4
            } else if (data[index] == 0.toByte() &&
                data[index + 1] == 0.toByte() &&
                data[index + 2] == 1.toByte()
            ) {
                starts.add(intArrayOf(index, 3))
                index += 3
            } else {
                index += 1
            }
        }
        val nals = ArrayList<ByteArray>(starts.size)
        for (position in starts.indices) {
            val start = starts[position][0] + starts[position][1]
            val end = if (position + 1 < starts.size) starts[position + 1][0] else data.size
            if (start < end) {
                nals.add(data.copyOfRange(start, end))
            }
        }
        return nals
    }

    private fun parseHostTiming(data: ByteArray) {
        for (nal in annexBNals(data)) {
            val seiType = if (hevc) 39 else 6
            if (nal.size < 3 || nalType(nal) != seiType) continue
            var index = if (hevc) 2 else 1
            if (index >= nal.size) continue
            val payloadType = nal[index].toInt() and 0xFF
            index += 1
            var payloadSize = 0
            while (index < nal.size && (nal[index].toInt() and 0xFF) == 0xFF) {
                payloadSize += 255
                index += 1
            }
            if (index >= nal.size) continue
            payloadSize += nal[index].toInt() and 0xFF
            index += 1
            if (payloadType != 5 || payloadSize < 32 || index + 32 > nal.size) {
                continue
            }
            val uuid = nal.copyOfRange(index, index + 16)
            if (!uuid.contentEquals(TIMING_UUID)) continue
            val buffer = ByteBuffer.wrap(nal, index + 16, 16)
            val capture = buffer.long
            val encode = buffer.long
            if (capture > 0 && encode > 0) {
                lastHostTiming = HostTiming(capture, encode)
            }
        }
    }

    private fun nalType(nal: ByteArray): Int {
        if (nal.isEmpty()) return -1
        if (hevc) {
            if (nal.size < 2) return -1
            return (nal[0].toInt() shr 1) and 0x3F
        }
        return nal[0].toInt() and 0x1F
    }

    private fun cacheParameterSets(data: ByteArray) {
        var vps: ByteArray? = null
        var sps: ByteArray? = null
        var pps: ByteArray? = null
        for (nal in annexBNals(data)) {
            when (nalType(nal)) {
                // H.264 SPS/PPS
                7 -> sps = nal.copyOf()
                8 -> pps = nal.copyOf()
                // H.265 VPS/SPS/PPS
                32 -> vps = nal.copyOf()
                33 -> sps = nal.copyOf()
                34 -> pps = nal.copyOf()
            }
        }
        if (vps == null && sps == null && pps == null) return
        synchronized(parameterSetLock) {
            if (vps != null) cachedVps = vps
            if (sps != null) cachedSps = sps
            if (pps != null) cachedPps = pps
        }
    }

    private fun hasParameterSets(data: ByteArray): Boolean {
        var hasVps = !hevc
        var hasSps = false
        var hasPps = false
        for (nal in annexBNals(data)) {
            when (nalType(nal)) {
                7, 33 -> hasSps = true
                8, 34 -> hasPps = true
                32 -> hasVps = true
            }
        }
        return hasVps && hasSps && hasPps
    }

    private fun withCachedParameterSets(data: ByteArray): ByteArray {
        val (vps, sps, pps) = synchronized(parameterSetLock) {
            Triple(cachedVps, cachedSps, cachedPps)
        }
        if (sps == null || pps == null) return data
        if (hevc && vps == null) return data
        val sets = if (hevc) listOfNotNull(vps, sps, pps) else listOf(sps, pps)
        val out = ByteArray(sets.sumOf { 4 + it.size } + data.size)
        var offset = 0
        for (set in sets) {
            out[offset++] = 0
            out[offset++] = 0
            out[offset++] = 0
            out[offset++] = 1
            set.copyInto(out, offset)
            offset += set.size
        }
        data.copyInto(out, offset)
        return out
    }

    private fun containsIdr(data: ByteArray): Boolean {
        for (nal in annexBNals(data)) {
            val type = nalType(nal)
            if (hevc) {
                // BLA_W_LP(16)..CRA(21) are random-access pictures.
                if (type in 16..21) return true
            } else if (type == 5) {
                return true
            }
        }
        return false
    }

    data class HostTiming(
        val captureWallUs: Long,
        val encodeWallUs: Long,
    )

    private data class Frame(
        val data: ByteArray,
        val presentationTimeUs: Long,
    )

    companion object {
        private const val TAG = "AnyTTYDesktopDecoder"
        private const val MAX_QUEUED_FRAMES = 24
        // INVARIANT: 1-2 frame playout, never the old 20-frame buffer. One
        // pending frame was measured to drop roughly 2.5 decoded frames per
        // second at 30 fps because MediaCodec can emit just ahead of the next
        // vsync. Keep the measured-safe 2-frame cushion until a per-frame
        // scanout clock proves 1 is safe.
        private const val MAX_PRESENTATION_QUEUE = 2
        private const val LATE_FRAME_NANOS = 100_000_000L
        private const val MAX_INPUT_BYTES = 6 * 1024 * 1024
        // INVARIANT: keep the output-drain cadence shorter than one display
        // refresh. The decoder worker blocks in queue.poll() when no new access
        // unit is pending; an 8 ms timeout added up to 8 ms to every decoded
        // frame even though the codec had already produced it (Airhand's async
        // callback path reports ~7 ms, our 8 ms sync poll reported 11-15 ms).
        // 1 ms closed the gap; raising it reintroduces that latency.
        private const val POLL_TIMEOUT_MILLIS = 1L
        private const val DEQUEUE_TIMEOUT_US = 10_000L
        private const val OUTPUT_STALL_MILLIS = 2_000L
        private const val OUTPUT_STALL_GRACE_MILLIS = 3_000L
        private const val STOP_TIMEOUT_MILLIS = 2_000L
        private val TIMING_UUID = "AnyTTYDESKTOP01\u0000".encodeToByteArray()
        private val VENDOR_MARKERS = listOf(
            "qti", "qcom", "mtk", "mediatek", "exynos", "hisi", "kirin", "nvidia", "intel",
        )
        private val SOFTWARE_MARKERS = listOf(
            "c2.android", "omx.google", "software", "sw.decoder", "ffmpeg",
        )
    }
}
