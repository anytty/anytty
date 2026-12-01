package com.anytty.app

import android.content.Context
import android.media.MediaCodecList
import android.media.MediaFormat
import android.net.wifi.WifiManager
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.util.Log
import android.view.Surface
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import io.flutter.plugin.common.StandardMethodCodec
import io.flutter.view.TextureRegistry
import java.util.concurrent.atomic.AtomicLong
import java.util.Arrays

/**
 * Flutter texture + MediaCodec bridge for the Android desktop client.
 *
 * The Go/Pion engine owns signaling, ICE, the video RTP stream and the input
 * data channel. Dart polls Annex-B access units through FFI and sends each one
 * to [decodeFrame]. This class only decodes into a `SurfaceProducer`; input is
 * deliberately not handled here because it must stay on the Go data channel.
 */
class DesktopTextureBridge(
    private val textures: TextureRegistry,
    messenger: BinaryMessenger,
    context: Context,
) : MethodChannel.MethodCallHandler {
    private val channel = MethodChannel(messenger, CHANNEL_NAME)
    // Frame delivery must not share the Android main thread with Flutter's
    // UI isolate: a 150 ms UI/GC pause otherwise starves MediaCodec input even
    // though the Go engine keeps producing 60 samples per second.
    private val frameChannel = MethodChannel(
        messenger,
        FRAME_CHANNEL_NAME,
        StandardMethodCodec.INSTANCE,
        messenger.makeBackgroundTaskQueue(),
    )
    private val mainHandler = Handler(Looper.getMainLooper())
    private val lock = Any()
    private val wifiManager =
        context.applicationContext.getSystemService(Context.WIFI_SERVICE) as? WifiManager
    private var wifiLock: WifiManager.WifiLock? = null

    @Volatile
    private var producer: TextureRegistry.SurfaceProducer? = null
    private var decoder: H264SurfaceDecoder? = null
    private var decoderRequested = false
    private var decoderCodec = "h264"
    private var frameWidth = 1280
    private var frameHeight = 720
    @Volatile
    private var released = false
    private val decodedFrames = AtomicLong(0)
    private val frameIntervals = LongArray(MAX_FRAME_INTERVALS)
    private var frameIntervalCount = 0
    private var frameIntervalIndex = 0
    @Volatile
    private var lastFrameAtMs = 0L
    @Volatile
    private var decodeStartedAtMs = 0L
    @Volatile
    private var lastDecodeMs = -1L
    @Volatile
    private var lastHostEncodeMs = -1L
    @Volatile
    private var lastTransportMs = -1L

    init {
        channel.setMethodCallHandler(this)
        frameChannel.setMethodCallHandler { call, result ->
            // The task-queue thread is otherwise a normal-priority background
            // thread; under power saving it can be scheduled hundreds of
            // milliseconds late even though the producer is keeping up.
            android.os.Process.setThreadPriority(
                android.os.Process.THREAD_PRIORITY_DISPLAY,
            )
            when (call.method) {
                "decodeFrames" -> decodeFrames(call, result)
                "decodeFrame" -> decodeFrame(call, result)
                else -> result.notImplemented()
            }
        }
    }

    override fun onMethodCall(call: MethodCall, result: MethodChannel.Result) {
        when (call.method) {
            "supportedCodecs" -> result.success(supportedCodecs())
            "createTexture" -> createTexture(call, result)
            "startDecoder" -> startDecoder(call, result)
            "decodeFrame" -> decodeFrame(call, result)
            "decodeFrames" -> decodeFrames(call, result)
            "stats" -> {
                val stats = buildStats()
                Log.i(TAG, "stats ${statsSummary(stats)}")
                result.success(stats)
            }
            "stop" -> {
                releaseSession()
                result.success(null)
            }
            "sendInput" -> result.error(
                "desktop_input_unsupported",
                "Android desktop input is sent over the Go data channel",
                null,
            )
            else -> result.notImplemented()
        }
    }

    /**
     * Releases the decoder and texture.
     *
     * Keep the method-channel handler installed: the retained FlutterEngine
     * can deliver a frame that was already queued when the activity was
     * destroyed. Such frames are dropped by [decodeFrame] instead of raising a
     * MissingPluginException in Dart.
     */
    fun close() {
        released = true
        releaseSession()
        frameChannel.setMethodCallHandler(null)
    }

    private fun createTexture(call: MethodCall, result: MethodChannel.Result) {
        val width = call.argument<Int>("width") ?: frameWidth
        val height = call.argument<Int>("height") ?: frameHeight
        if (released) {
            result.error("desktop_texture_closed", "Desktop texture bridge is closed", null)
            return
        }
        if (width <= 0 || height <= 0) {
            result.error("desktop_texture_size", "Desktop video size is invalid", null)
            return
        }
        releaseSession()
        frameWidth = width
        frameHeight = height
        decodedFrames.set(0)
        synchronized(frameIntervals) {
            frameIntervalCount = 0
            frameIntervalIndex = 0
            lastFrameAtMs = 0L
        }

        acquireWifiLock()
        val created = textures.createSurfaceProducer()
        created.setSize(width, height)
        created.setCallback(object : TextureRegistry.SurfaceProducer.Callback {
            override fun onSurfaceAvailable() {
                mainHandler.post {
                    if (!released && decoderRequested && decoder == null) {
                        startDecoderInternal()
                    }
                }
            }

            override fun onSurfaceCleanup() {
                mainHandler.post {
                    if (!released && decoder != null) {
                        Log.w(TAG, "SurfaceProducer was cleaned up; stopping decoder")
                        releaseDecoderLocked()
                    }
                }
            }
        })
        producer = created
        result.success(mapOf("textureId" to created.id()))
    }

    private fun startDecoder(call: MethodCall, result: MethodChannel.Result) {
        val width = call.argument<Int>("width") ?: frameWidth
        val height = call.argument<Int>("height") ?: frameHeight
        val requestedCodec = call.argument<String>("codec") ?: "h264"
        if (producer == null) {
            result.error("desktop_texture_missing", "Desktop texture is not created", null)
            return
        }
        decoderCodec = when (requestedCodec.lowercase()) {
            "h265", "hevc" -> "h265"
            else -> "h264"
        }
        frameWidth = width
        frameHeight = height
        decoderRequested = true
        releaseDecoderLocked()
        startDecoderInternal()
        if (decoder == null) {
            result.error("desktop_decoder_unavailable", "MediaCodec could not be started", null)
            return
        }
        result.success(null)
    }

    private fun startDecoderInternal() {
        val currentProducer = producer ?: return
        val currentDecoder = H264SurfaceDecoder(
            surface = currentProducer.surface,
            width = frameWidth,
            height = frameHeight,
            codec = decoderCodec,
        ) {
            // Measure pacing on the decoder thread. Posting the whole stats
            // update to the UI thread made ordinary Flutter main-thread work
            // look like a decoder stall. Only scheduleFrame is @UiThread.
            val now = android.os.SystemClock.elapsedRealtime()
            val previous = lastFrameAtMs
            if (previous > 0) {
                val gap = now - previous
                synchronized(frameIntervals) {
                    frameIntervals[frameIntervalIndex] = gap
                    frameIntervalIndex =
                        (frameIntervalIndex + 1) % frameIntervals.size
                    if (frameIntervalCount < frameIntervals.size) {
                        frameIntervalCount += 1
                    }
                }
            }
            lastFrameAtMs = now
            if (decodeStartedAtMs > 0) {
                lastDecodeMs = now - decodeStartedAtMs
                decodeStartedAtMs = 0
            }
            decoder?.lastHostTiming?.let { timing ->
                lastHostEncodeMs = maxOf(
                    0L,
                    (timing.encodeWallUs - timing.captureWallUs) / 1000,
                )
                lastTransportMs =
                    System.currentTimeMillis() * 1000 - timing.encodeWallUs
            }
            decodedFrames.incrementAndGet()
            mainHandler.post {
                if (!released) producer?.scheduleFrame()
            }
        }
        decoder = currentDecoder
        currentDecoder.start()
    }

    private fun decodeFrames(call: MethodCall, result: MethodChannel.Result) {
        val frames = call.arguments as? List<*>
        if (frames == null) {
            result.error(
                "desktop_frames_invalid",
                "decodeFrames requires a list of byte payloads",
                null,
            )
            return
        }
        if (frames.isNotEmpty()) {
            decodeStartedAtMs = android.os.SystemClock.elapsedRealtime()
        }
        for (item in frames) {
            val frame = item as? ByteArray
            if (frame != null && frame.isNotEmpty()) {
                decoder?.offer(frame)
            }
        }
        result.success(null)
    }

    private fun decodeFrame(call: MethodCall, result: MethodChannel.Result) {
        val frame = call.arguments as? ByteArray
        if (frame == null || frame.isEmpty()) {
            result.error("desktop_frame_invalid", "decodeFrame requires a byte payload", null)
            return
        }
        // A frame can already be queued in the Flutter event loop when the
        // app backgrounds or the route closes. Dropping it is normal; the
        // surface callback restarts the decoder when the app returns.
        decoder?.offer(frame)
        result.success(null)
    }

    private fun buildStats(): Map<String, Any> = synchronized(frameIntervals) {
        val intervals = LongArray(frameIntervalCount)
        for (index in 0 until frameIntervalCount) {
            intervals[index] = frameIntervals[index]
        }
        Arrays.sort(intervals)
        val p95 = if (intervals.isEmpty()) {
            0L
        } else {
            intervals[(intervals.size * 95 / 100).coerceAtMost(intervals.size - 1)]
        }
        mapOf(
            "decodedFrames" to decodedFrames.get(),
            "p95FrameIntervalMs" to p95,
            "maxFrameIntervalMs" to (intervals.lastOrNull() ?: 0L),
            "jankFrames" to intervals.count { it > JANK_INTERVAL_MS },
            "decodeMs" to lastDecodeMs,
            "hostEncodeMs" to lastHostEncodeMs,
            "transportMs" to lastTransportMs,
            "droppedFrames" to (decoder?.droppedFrames ?: 0L),
        )
    }

    private fun statsSummary(stats: Map<String, Any?>): String =
        "p95=${stats["p95FrameIntervalMs"]} " +
            "max=${stats["maxFrameIntervalMs"]} " +
            "jank=${stats["jankFrames"]} " +
            "decode=${stats["decodeMs"]} " +
            "hostEnc=${stats["hostEncodeMs"]} " +
            "transport=${stats["transportMs"]} " +
            "decoded=${stats["decodedFrames"]} " +
            "drop=${stats["droppedFrames"]}"

    private fun releaseSession() {
        synchronized(lock) {
            val hadSession = producer != null || decoder != null
            decoderRequested = false
            releaseDecoderLocked()
            producer?.release()
            producer = null
            releaseWifiLock()
            if (hadSession) {
                Log.i(TAG, "Released desktop decoder and texture")
            }
        }
    }

    /**
     * Desktop video is a continuous 60 fps UDP stream. Hold a high-performance
     * Wi-Fi lock for the lifetime of the session so Android power save does not
     * add avoidable latency to the media path.
     */
    private fun acquireWifiLock() {
        val manager = wifiManager ?: return
        try {
            val lock = wifiLock ?: manager.createWifiLock(
                WifiManager.WIFI_MODE_FULL_HIGH_PERF,
                "anytty:desktop",
            ).also { wifiLock = it }
            if (!lock.isHeld) {
                lock.acquire()
                Log.i(TAG, "Acquired high-performance Wi-Fi lock")
            }
        } catch (error: Throwable) {
            Log.w(TAG, "Could not acquire Wi-Fi lock: ${error.message}")
        }
    }

    private fun releaseWifiLock() {
        val lock = wifiLock ?: return
        try {
            if (lock.isHeld) {
                lock.release()
                Log.i(TAG, "Released high-performance Wi-Fi lock")
            }
        } catch (error: Throwable) {
            Log.w(TAG, "Could not release Wi-Fi lock: ${error.message}")
        }
    }

    private fun releaseDecoderLocked() {
        decoder?.stop()
        decoder = null
    }

    private fun supportedCodecs(): List<String> {
        val codecs = mutableListOf<String>()
        if (hasVideoDecoder(MediaFormat.MIMETYPE_VIDEO_HEVC)) {
            codecs.add("h265")
        }
        // H.264 is the baseline fallback; keep it even if the codec list is
        // incomplete on a vendor device. The decoder start will surface a
        // real failure instead of hiding it behind capability probing.
        codecs.add("h264")
        return codecs
    }

    private fun hasVideoDecoder(mimeType: String): Boolean {
        return try {
            MediaCodecList(MediaCodecList.REGULAR_CODECS).codecInfos.any { info ->
                if (info.isEncoder) return@any false
                if (!info.supportedTypes.any { it.equals(mimeType, true) }) {
                    return@any false
                }
                val name = info.name.lowercase()
                if (SOFTWARE_CODEC_MARKERS.any { name.contains(it) }) {
                    return@any false
                }
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    try {
                        info.isHardwareAccelerated
                    } catch (_: Throwable) {
                        true
                    }
                } else {
                    true
                }
            }
        } catch (_: Throwable) {
            false
        }
    }

    companion object {
        private const val TAG = "AnyTTYDesktopTexture"
        private const val CHANNEL_NAME = "com.anytty.app/desktop-texture"
        private const val FRAME_CHANNEL_NAME = "com.anytty.app/desktop-texture-frames"
        private const val MAX_FRAME_INTERVALS = 120
        private const val JANK_INTERVAL_MS = 50L
        private val SOFTWARE_CODEC_MARKERS = listOf(
            "c2.android.", "omx.google.", "goldfish", "software", "sw.decoder",
        )
    }
}
