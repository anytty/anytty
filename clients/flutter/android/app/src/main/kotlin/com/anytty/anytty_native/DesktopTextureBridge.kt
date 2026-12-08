package com.anytty.app

import android.app.Activity
import android.content.Context
import android.hardware.input.InputManager
import android.media.MediaCodecList
import android.media.MediaFormat
import android.net.wifi.WifiManager
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.util.Log
import android.view.Choreographer
import android.view.InputDevice
import android.view.MotionEvent
import android.view.PointerIcon
import android.view.Surface
import android.view.View
import io.flutter.embedding.android.FlutterView
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import org.json.JSONObject
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong
import java.util.Arrays

/**
 * MediaCodec + SurfaceView bridge for the Android desktop client.
 *
 * The Go/Pion engine owns signaling, ICE, the video RTP stream and the input
 * data channel. On Android a native JNI reader thread pulls Annex-B access
 * units directly from the Go queue and feeds [H264SurfaceDecoder]; there is no
 * per-frame Dart/MethodChannel hop. Video renders directly into the
 * platform-view SurfaceView; input deliberately stays on the Go data channel.
 */
class DesktopTextureBridge(
    messenger: BinaryMessenger,
    private val activity: Activity,
) : MethodChannel.MethodCallHandler {
    private val channel = MethodChannel(messenger, CHANNEL_NAME)
    private val mainHandler = Handler(Looper.getMainLooper())
    private val lock = Any()
    private val wifiManager =
        activity.applicationContext.getSystemService(Context.WIFI_SERVICE) as? WifiManager
    private var wifiLock: WifiManager.WifiLock? = null
    private val pointerExecutor: ExecutorService =
        Executors.newSingleThreadExecutor { runnable ->
            Thread(runnable, "anytty-desktop-pointer")
        }
    private var pointerView: View? = null
    private var pointerEnabled = false
    private var pointerEngineHandle = 0L
    private var pointerSensitivity = 1.0
    private var pointerInputManager: InputManager? = null
    private val pointerInputListener = object : InputManager.InputDeviceListener {
        override fun onInputDeviceAdded(deviceId: Int) = refreshPointerCapture()
        override fun onInputDeviceRemoved(deviceId: Int) = refreshPointerCapture()
        override fun onInputDeviceChanged(deviceId: Int) = refreshPointerCapture()
    }

    @Volatile
    private var directViewId = -1
    @Volatile
    private var directSurface: Surface? = null
    @Volatile
    private var appResumed = true
    private var decoderRequestedAtMs = 0L
    private var lastRecoveryAtMs = 0L
    private var watchdogStarted = false
    private var decoder: H264SurfaceDecoder? = null
    private var pyroDecoder: PyroWaveDecoder? = null
    private var audioPlayer: DesktopAudioPlayer? = null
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
    private var lastPresentMs = -1L
    private var presentProbeScheduled = false
    @Volatile
    private var lastHostEncodeMs = -1L
    @Volatile
    private var clockOffsetUs = 0L
    @Volatile
    private var clockSynced = false
    @Volatile
    private var lastTransportMs = -1L
    @Volatile
    private var lastCaptureToLocalMs = -1L
    @Volatile
    private var nativeEngineHandle = 0L
    @Volatile
    private var frameFPS = 30
    @Volatile
    private var jitterDrops = 0L
    @Volatile
    private var lastKeyframeRequestAtMs = 0L
    private val keyframeRequestLock = Any()
    @Volatile
    private var jitterTargetFrames = JITTER_TARGET_FRAMES
    private var pyroFallbackNotified = false
    private var nativeReader: Thread? = null
    private var nativeFeeder: Thread? = null
    private var nativeJitterQueue: LinkedBlockingQueue<ByteArray>? = null
    private var cursorStylePoller: Thread? = null
    @Volatile
    private var lastCursorStyleJson: String? = null
    private val nativeReaderClosed = AtomicBoolean(false)
    private val nativeSourceFrames = AtomicLong(0)
    private val nativeSourceBytes = AtomicLong(0)
    @Volatile
    private var nativeSourceIntervalNanos = 16_666_667L
    private val nativeCloseNotified = AtomicBoolean(false)

    init {
        channel.setMethodCallHandler(this)
    }

    override fun onMethodCall(call: MethodCall, result: MethodChannel.Result) {
        when (call.method) {
            "supportedCodecs" -> result.success(
                supportedCodecs(
                    call.argument<Number>("engineHandle")?.toLong() ?: 0L,
                ),
            )
            "displayRefreshRates" -> result.success(displayRefreshRates())
            "startAudio" -> startAudio(call, result)
            "stopAudio" -> {
                stopAudio()
                result.success(null)
            }
            "setAudioMuted" -> {
                val muted = call.argument<Boolean>("muted") ?: false
                audioPlayer?.setMuted(muted)
                result.success(null)
            }
            "setAudioVolume" -> {
                val volume = (call.argument<Number>("volume") ?: 1.0).toFloat()
                audioPlayer?.setVolume(volume)
                result.success(null)
            }
            "stats" -> {
                val stats = buildStats()
                Log.i(TAG, "stats ${statsSummary(stats)}")
                result.success(stats)
            }
            "stop" -> {
                releaseSession()
                result.success(null)
            }
            "setPointerCapture" -> setPointerCapture(call, result)
            "sendInput" -> result.error(
                "desktop_input_unsupported",
                "Android desktop input is sent over the Go data channel",
                null,
            )
            else -> result.notImplemented()
        }
    }

    /**
     * Releases the decoder and surface.
     *
     * The retained FlutterEngine can outlive the activity; stopping the decoder
     * here prevents a dead session from remaining active in the Go peer.
     */
    fun close() {
        released = true
        releasePointerCapture()
        pointerExecutor.shutdownNow()
        releaseSession()
    }

    private fun displayRefreshRates(): List<Int> {
        val display = activity.display ?: return listOf(60)
        val rates = try {
            display.supportedModes
                .map { Math.round(it.refreshRate).toInt() }
                .filter { it >= 30 }
                .distinct()
                .sorted()
        } catch (_: Throwable) {
            emptyList()
        }
        // Keep 60 Hz even if a vendor display reports only its current mode;
        // the endpoint can still negotiate a lower cadence on any device.
        return (rates + listOf(30, 60)).distinct().sorted()
    }

    /**
     * Starts the AudioTrack writer for the negotiated Opus track.
     *
     * Audio decoding, RTP depacketization and the jitter buffer live in the
     * Go/Pion client; this thread only pulls 20 ms PCM frames through JNI. The
     * caller starts it only when the host offer contains an audio m-line, so a
     * video-only `test`/`ffmpeg-screen` session does not take audio focus.
     */
    private fun startAudio(call: MethodCall, result: MethodChannel.Result) {
        if (released) {
            result.error("desktop_audio_closed", "Desktop bridge is closed", null)
            return
        }
        val handle = call.argument<Number>("engineHandle")?.toLong()
            ?: nativeEngineHandle
        if (handle == 0L) {
            result.error(
                "desktop_audio_engine_missing",
                "Desktop audio requires the native engine handle",
                null,
            )
            return
        }
        stopAudio()
        val player = DesktopAudioPlayer(activity, handle)
        if (!player.start()) {
            result.success(false)
            return
        }
        audioPlayer = player
        result.success(true)
    }

    private fun stopAudio() {
        val player = audioPlayer
        audioPlayer = null
        player?.stop()
    }

    private val decoderWatchdog = object : Runnable {
        override fun run() {
            if (released) return
            mainHandler.postDelayed(this, 1000)
            if (!appResumed) return
            val surface = synchronized(lock) {
                if (!decoderRequested) return
                lastDirectSurfaceForWatchdog()
            } ?: return
            if (!surface.isValid) return
            val now = android.os.SystemClock.elapsedRealtime()
            val lastFrame = lastFrameAtMs
            val age = if (lastFrame > 0) now - lastFrame else now - decoderRequestedAtMs
            val needsRebuild = (decoder == null && pyroDecoder == null) || age > 8000
            val needsKeyframe = !needsRebuild && age > 3000 && pyroDecoder == null
            if (!needsRebuild && !needsKeyframe) return
            if (now - lastRecoveryAtMs < 3000) return
            synchronized(lock) {
                if (released || !decoderRequested) return
                lastRecoveryAtMs = now
                if (needsKeyframe) {
                    Log.w(TAG, "video stream quiet for ${age}ms; requesting keyframe")
                    requestKeyframe("decoder watchdog")
                    return
                }
                Log.w(TAG, "decoder watchdog restarting video pipeline (age=${age}ms)")
                releaseDecoderLocked()
                lastFrameAtMs = 0
                decoderRequestedAtMs = now
                startDecoderInternal(surfaceOverride = surface)
                requestKeyframe("decoder watchdog")
            }
        }
    }

    private fun lastDirectSurfaceForWatchdog(): Surface? =
        directSurface

    private fun startDecoderWatchdog() {
        if (watchdogStarted) return
        watchdogStarted = true
        mainHandler.postDelayed(decoderWatchdog, 1000)
    }

    fun onActivityResumed() {
        appResumed = true
        synchronized(lock) {
            if (!decoderRequested) return
            val surface = directSurface
            if (surface == null || !surface.isValid) return
            if (decoder == null && pyroDecoder == null) {
                Log.i(TAG, "restarting decoder on activity resume")
                decoderRequestedAtMs = android.os.SystemClock.elapsedRealtime()
                startDecoderInternal(surfaceOverride = surface)
                requestKeyframe("activity resume")
            }
        }
    }

    fun onActivityPaused() {
        appResumed = false
    }

    private fun notifyPyroWaveFailure() {
        if (pyroFallbackNotified) return
        pyroFallbackNotified = true
        Log.w(TAG, "PyroWave frame stream rejected; requesting H.26x reconnect")
        // Decoder callbacks run on the feeder thread; Flutter MethodChannel is
        // @UiThread and throws if invoked off the main looper.
        mainHandler.post {
            channel.invokeMethod(
                "nativeEvent",
                mapOf(
                    "reason" to "failed",
                    "message" to "PyroWave frame stream rejected; retrying H.265/H.264",
                ),
            )
        }
    }

    private fun startDecoderInternal(surfaceOverride: Surface? = null) {
        val surface = surfaceOverride ?: directSurface ?: run {
            Log.w(TAG, "startDecoderInternal: no surface")
            return
        }
        if (decoderCodec == "pyrowave") {
            decoder?.stop()
            decoder = null
            pyroDecoder?.stop()
            pyroDecoder = null
            decoderRequestedAtMs = android.os.SystemClock.elapsedRealtime()
            lastFrameAtMs = 0
            val current = try {
                PyroWaveDecoder.create(
                    width = frameWidth,
                    height = frameHeight,
                    surface = surface,
                    onFrame = { decodeMs ->
                        lastFrameAtMs = android.os.SystemClock.elapsedRealtime()
                        lastDecodeMs = maxOf(0L, decodeMs)
                        decodedFrames.incrementAndGet()
                    },
                    onFailure = { notifyPyroWaveFailure() },
                )
            } catch (error: Throwable) {
                Log.e(TAG, "PyroWave decoder start failed", error)
                null
            }
            if (current != null) {
                pyroDecoder = current
                pyroFallbackNotified = false
                startNativeReader()
                startCursorStylePoller()
                startDecoderWatchdog()
                return
            }
            // Do not feed PyroWave frames into a MediaCodec H.264/H.265
            // decoder: that produces a permanently black session. Tell
            // Flutter to reconnect without PyroWave instead; the transport
            // will negotiate H.265 and retain H.264 as its fallback.
            if (!pyroFallbackNotified) {
                pyroFallbackNotified = true
                Log.w(TAG, "PyroWave decoder unavailable; requesting H.26x reconnect")
                channel.invokeMethod(
                    "nativeEvent",
                    mapOf(
                        "reason" to "failed",
                        "message" to "PyroWave decoder unavailable; retrying H.265/H.264",
                    ),
                )
            }
            return
        }
        val currentDecoder = H264SurfaceDecoder(
            surface = surface,
            width = frameWidth,
            height = frameHeight,
            codec = decoderCodec,
            onRecoveryNeeded = { requestKeyframe("decoder input") },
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
                if (clockSynced && timing.captureWallUs > 0 && timing.encodeWallUs > 0) {
                    val nowWallUs = System.currentTimeMillis() * 1000L
                    lastCaptureToLocalMs = maxOf(
                        0L,
                        (nowWallUs - (timing.captureWallUs - clockOffsetUs)) / 1000L,
                    )
                    lastTransportMs = maxOf(
                        0L,
                        (nowWallUs - (timing.encodeWallUs - clockOffsetUs)) / 1000L,
                    )
                }
            }
            decodedFrames.incrementAndGet()
            // Choreographer.frameTimeNanos uses System.nanoTime(), which
            // excludes deep sleep. elapsedRealtimeNanos() includes it and can
            // make presentation deltas negative after the device has slept.
            val decodedAtNanos = System.nanoTime()
            mainHandler.post {
                if (!released) schedulePresentProbe(decodedAtNanos)
            }
        }
        decoder = currentDecoder
        decoderRequestedAtMs = android.os.SystemClock.elapsedRealtime()
        lastFrameAtMs = 0
        currentDecoder.start()
        startNativeReader()
        startCursorStylePoller()
        startDecoderWatchdog()
    }

    /**
     * The decoder callback runs before Flutter has composited the surface.
     * Post a Choreographer callback and record the next vsync as the upper
     * bound for local presentation. This separates display handoff from
     * MediaCodec output and makes the remaining glass-to-glass gap visible in
     * the HUD instead of guessing that it belongs to the encoder.
     */
    private fun schedulePresentProbe(decodedAtNanos: Long) {
        if (presentProbeScheduled) return
        presentProbeScheduled = true
        // A SurfaceView is its own compositor layer; its next vsync is the
        // display handoff.
        Choreographer.getInstance().postFrameCallback { frameTimeNanos ->
            presentProbeScheduled = false
            lastPresentMs = ((frameTimeNanos - decodedAtNanos) / 1_000_000L)
                .coerceAtLeast(0L)
        }
    }

    /**
     * Polls the Go/Pion desktop queue directly through JNI on a dedicated
     * thread. This replaces the Dart frame-pump MethodChannel for Android:
     * platform-channel delivery was periodically delayed 150-250 ms even
     * though the Go receiver produced 60 samples/s.
     */
    private fun startNativeReader() {
        stopNativeReader()
        val handle = nativeEngineHandle
        if (released || handle == 0L) return
        nativeReaderClosed.set(false)
        nativeCloseNotified.set(false)
        nativeSourceFrames.set(0)
        nativeSourceBytes.set(0)
        val jitter = LinkedBlockingQueue<ByteArray>(JITTER_QUEUE_CAPACITY)
        nativeJitterQueue = jitter

        val feeder = Thread({
            android.os.Process.setThreadPriority(
                android.os.Process.THREAD_PRIORITY_DISPLAY,
            )
            var primed = false
            var primeStartedAt = 0L
            var lastFedAt = 0L
            while (!released && !nativeReaderClosed.get()) {
                val now = android.os.SystemClock.elapsedRealtime()
                if (!primed) {
                    if (primeStartedAt == 0L) primeStartedAt = now
                    if (jitter.size < jitterTargetFrames &&
                        now - primeStartedAt < JITTER_PRIME_TIMEOUT_MILLIS
                    ) {
                        try {
                            Thread.sleep(5)
                        } catch (_: InterruptedException) {
                            return@Thread
                        }
                        continue
                    }
                    primed = true
                }
                val frame = try {
                    jitter.poll(50, TimeUnit.MILLISECONDS)
                } catch (_: InterruptedException) {
                    return@Thread
                }
                val fedAt = android.os.SystemClock.elapsedRealtime()
                if (frame == null) {
                    // A static desktop intentionally falls back to a 1 fps
                    // heartbeat, so sub-second gaps are expected. Only report
                    // gaps that are long enough to indicate a real stall.
                    if (lastFedAt > 0 && fedAt - lastFedAt > 1_500) {
                        Log.w(
                            TAG,
                            "feeder underrun ${fedAt - lastFedAt}ms " +
                                "jitter=${jitter.size}",
                        )
                    }
                    continue
                }
                if (lastFedAt > 0 && fedAt - lastFedAt > 1_500) {
                    Log.w(
                        TAG,
                        "feeder gap ${fedAt - lastFedAt}ms jitter=${jitter.size}",
                    )
                }
                lastFedAt = fedAt
                decodeStartedAtMs = android.os.SystemClock.elapsedRealtime()
                decoder?.offer(frame) ?: pyroDecoder?.offer(frame)
                // Feed on arrival instead of pacing to the negotiated frame
                // rate. Pacing held every frame until the next 33 ms slot even
                // when the encoded frame was already in hand, adding up to a
                // full frame of avoidable glass-to-glass latency. The jitter
                // target still provides a one-frame startup cushion; decoder
                // backpressure handles a burst without trimming reference
                // frames.
            }
        }, "anytty-desktop-feeder").apply {
            isDaemon = true
            start()
        }

        var lastSourceAt = 0L
        var lastSourceAtNanos = 0L
        val worker = Thread({
            android.os.Process.setThreadPriority(
                android.os.Process.THREAD_PRIORITY_DISPLAY,
            )
            while (!released && !nativeReaderClosed.get()) {
                try {
                    val frame = nativeNextDesktopVideo(handle, 50)
                    if (frame != null &&
                        frame.size == 4 &&
                        frame[0] == 'A'.code.toByte() &&
                        frame[1] == 'T'.code.toByte() &&
                        frame[2] == 'D'.code.toByte() &&
                        frame[3] == 'R'.code.toByte()
                    ) {
                        Log.w(TAG, "encoded pipeline damaged; waiting for IDR")
                        // The Go queue was full, which usually means this
                        // cushion is full too. Drop the stale encoded backlog
                        // explicitly and request an IDR; keeping it would keep
                        // the reader blocked and cause repeated engine drops.
                        val stale = ArrayList<ByteArray>()
                        jitter.drainTo(stale)
                        if (stale.isNotEmpty()) {
                            jitterDrops += stale.size
                            Log.w(
                                TAG,
                                "cleared ${stale.size} stale encoded frames " +
                                    "after engine drop",
                            )
                        }
                        decoder?.markDamaged("engine queue drop")
                        pyroDecoder?.let { pyroDecoder = null; it.stop() }
                        requestKeyframe("engine queue drop")
                        continue
                    }
                    if (frame != null && frame.isNotEmpty()) {
                        val now = android.os.SystemClock.elapsedRealtime()
                        val nowNanos = android.os.SystemClock.elapsedRealtimeNanos()
                        if (lastSourceAt > 0 && now - lastSourceAt > 1_500) {
                            Log.w(TAG, "native source gap ${now - lastSourceAt}ms")
                        }
                        lastSourceAt = now
                        lastSourceAtNanos = nowNanos
                        nativeSourceFrames.incrementAndGet()
                        nativeSourceBytes.addAndGet(frame.size.toLong())
                        // INVARIANT: encoded access units are never trimmed.
                        // Dropping a compressed P-frame breaks the reference
                        // chain and produces persistent mosaic. Block this
                        // reader when the bound is full; the Go queue drop path
                        // requests an IDR if backpressure reaches it.
                        var accepted = false
                        while (!released && !nativeReaderClosed.get()) {
                            if (jitter.offer(frame, 50, TimeUnit.MILLISECONDS)) {
                                accepted = true
                                break
                            }
                        }
                        if (!accepted) {
                            jitterDrops += 1
                            return@Thread
                        }
                    }
                } catch (error: Throwable) {
                    if (!released && nativeReaderClosed.compareAndSet(false, true)) {
                        Log.i(TAG, "native desktop reader closed: ${error.message}")
                        mainHandler.post { notifyNativeClosed() }
                    }
                    return@Thread
                }
            }
        }, "anytty-desktop-native-reader").apply {
            isDaemon = true
            start()
        }
        nativeReader = worker
        nativeFeeder = feeder
        Log.i(TAG, "native desktop frame reader started")
    }

    private fun stopNativeReader() {
        nativeReaderClosed.set(true)
        stopCursorStylePoller()
        val worker = nativeReader
        val feeder = nativeFeeder
        nativeReader = null
        nativeFeeder = null
        nativeJitterQueue?.clear()
        nativeJitterQueue = null
        worker?.interrupt()
        feeder?.interrupt()
        try {
            worker?.join(200)
            feeder?.join(200)
        } catch (_: InterruptedException) {
            Thread.currentThread().interrupt()
        }
    }

    /**
     * Cursor artwork changes at human speed, so a 200 ms poll is enough. Keep
     * it off the video reader: base64 parsing on the frame path would add
     * jitter for a purely cosmetic update.
     */
    private fun startCursorStylePoller() {
        stopCursorStylePoller()
        val handle = nativeEngineHandle
        if (released || handle == 0L) return
        lastCursorStyleJson = null
        cursorStylePoller = Thread({
            while (!released && !nativeReaderClosed.get()) {
                val json = try {
                    nativeDesktopCursorStyle(handle)
                } catch (error: Throwable) {
                    Log.w(TAG, "native cursor style poll failed: ${error.message}")
                    null
                }
                if (!json.isNullOrEmpty() && json != "{}" && json != lastCursorStyleJson) {
                    lastCursorStyleJson = json
                    mainHandler.post {
                        if (!released) {
                            try {
                                channel.invokeMethod("cursorStyle", json)
                            } catch (error: Throwable) {
                                Log.w(TAG, "cursor style dispatch failed: ${error.message}")
                            }
                        }
                    }
                }
                try {
                    Thread.sleep(200)
                } catch (_: InterruptedException) {
                    return@Thread
                }
            }
        }, "anytty-desktop-cursor").apply {
            isDaemon = true
            start()
        }
    }

    private fun stopCursorStylePoller() {
        val poller = cursorStylePoller
        cursorStylePoller = null
        poller?.interrupt()
    }

    private fun notifyNativeClosed() {
        if (released || !nativeCloseNotified.compareAndSet(false, true)) return
        try {
            channel.invokeMethod(
                "nativeEvent",
                mapOf(
                    "reason" to "closed",
                    "message" to "The host closed the desktop session.",
                ),
            )
        } catch (error: Throwable) {
            Log.w(TAG, "native desktop close event failed: ${error.message}")
        }
    }

    private external fun nativeNextDesktopVideo(
        engineHandle: Long,
        timeoutMillis: Int,
    ): ByteArray?

    private external fun nativeCodecPreferences(
        engineHandle: Long,
        capabilities: String,
    ): String

    private external fun nativePlayoutTarget(
        engineHandle: Long,
        codec: String,
        fps: Int,
    ): Int

    private external fun nativePointerEvent(
        engineHandle: Long,
        payload: String,
    ): Boolean

    private external fun nativeDesktopMetrics(engineHandle: Long): String

    private external fun nativeDesktopCursorStyle(engineHandle: Long): String

    private external fun nativeRequestKeyframe(engineHandle: Long): Boolean

    private fun requestKeyframe(reason: String) {
        val handle = nativeEngineHandle
        if (handle == 0L) return
        val now = android.os.SystemClock.elapsedRealtime()
        synchronized(keyframeRequestLock) {
            if (now - lastKeyframeRequestAtMs < 500) return
            lastKeyframeRequestAtMs = now
        }
        val accepted = try {
            nativeRequestKeyframe(handle)
        } catch (error: Throwable) {
            Log.w(TAG, "keyframe request failed: ${error.message}")
            false
        }
        if (accepted) Log.i(TAG, "keyframe requested: $reason")
    }

    private fun readDesktopMetrics(): JSONObject? {
        val handle = nativeEngineHandle
        if (handle == 0L) return null
        return try {
            JSONObject(nativeDesktopMetrics(handle))
        } catch (_: Throwable) {
            null
        }
    }

    private fun decodeCodecMs(): Long =
        decoder?.lastCodecDecodeMs ?: pyroDecoder?.lastDecodeMs ?: -1L

    private fun decodeCodecName(): String =
        decoder?.codecName ?: pyroDecoder?.let { "PyroWave ${it.backendLabel}" } ?: ""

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
        val network = readDesktopMetrics()
        val timing = decoder?.lastHostTiming
        clockOffsetUs = network?.optLong("clockOffsetUs", 0L) ?: 0L
        clockSynced = network?.optBoolean("clockSynced", false) ?: false
        // These are sampled on the decoder callback, not at HUD poll time.
        // Poll-time subtraction measures the age of the last frame (including
        // the 1 fps idle heartbeat) and overstates active-frame latency.
        val captureToLocalMs = lastCaptureToLocalMs.toInt()
        val encodeToLocalMs = lastTransportMs.toInt()
        val packetsReceived = network?.optLong("packetsReceived", 0L) ?: 0L
        val packetsLost = network?.optLong("packetsLost", 0L) ?: 0L
        val rtpGapPackets = network?.optLong("rtpGapPackets", 0L) ?: 0L
        val duplicatePackets = network?.optLong("duplicatePackets", 0L) ?: 0L
        val fecPackets = network?.optLong("fecPackets", 0L) ?: 0L
        // Pion's PacketsLost is RTCP-derived and can stay at zero for a whole
        // session. The sequence-gap counter is what the video reader actually
        // observed and is the useful HUD loss estimate.
        // FEC and duplicate packets use remapped sequence numbers, so Pion's
        // RTCP-derived PacketsLost is not the media loss estimate here. Use the
        // exact sequence gaps observed by the video reader.
        val lossPackets = rtpGapPackets
        val mediaReceived = (packetsReceived - duplicatePackets - fecPackets).coerceAtLeast(0L)
        val totalPackets = mediaReceived + lossPackets
        val lossTenths = if (totalPackets > 0) {
            ((lossPackets * 1000L + totalPackets / 2) / totalPackets).toInt()
        } else {
            0
        }
        val clockRttMs = (
            (network?.optLong("clockRttUs", 0L) ?: 0L) / 1000L
            ).toInt()
        val transportMs = if (timing != null && clockSynced) {
            lastTransportMs.toInt()
        } else {
            -1
        }
        val decoderQueueDepth = decoder?.queuedFrames ?: 0
        val presentationDepth = decoder?.presentationDepth ?: 0
        val bufferFrames = (nativeJitterQueue?.size ?: 0) +
            decoderQueueDepth + presentationDepth
        val bufferMs = bufferFrames * 1000 / frameFPS.coerceAtLeast(1)
        val engineDrops = network?.optLong("engineVideoDrops", 0L) ?: 0L
        val jitterMs = (
            network?.optDouble("jitterMillis", 0.0) ?: 0.0
            ).toInt()
        val audioStats = readAudioStats(network)
        mapOf(
            "decodedFrames" to decodedFrames.get(),
            "p95FrameIntervalMs" to p95,
            "maxFrameIntervalMs" to (intervals.lastOrNull() ?: 0L),
            "jankFrames" to intervals.count { it > JANK_INTERVAL_MS },
            "decodeMs" to lastDecodeMs,
            "codecDecodeMs" to (decodeCodecMs()),
            "releaseMs" to (decoder?.lastReleaseMs ?: -1L),
            "presentMs" to lastPresentMs,
            "hostEncodeMs" to lastHostEncodeMs,
            "transportMs" to transportMs,
            "droppedFrames" to (decoder?.droppedFrames ?: 0L),
            "fusedKeyframes" to (decoder?.fusedKeyframes ?: 0L),
            "lateDrops" to (decoder?.lateDrops ?: 0L),
            "decoderFrames" to (decoder?.decoderFrames ?: 0L),
            "codecName" to decodeCodecName(),
            "sourceFrames" to nativeSourceFrames.get(),
            "sourceBytes" to nativeSourceBytes.get(),
            "jitterDepth" to (nativeJitterQueue?.size ?: 0),
            "packetLossTenths" to lossTenths,
            "packetsReceived" to packetsReceived,
            "packetsLost" to packetsLost,
            "rtpGapPackets" to rtpGapPackets,
            "duplicatePackets" to duplicatePackets,
            "fecPackets" to fecPackets,
            "duplicateRecovered" to (network?.optLong("duplicateRecovered", 0L) ?: 0L),
            "recoveredPackets" to (network?.optLong("recoveredPackets", 0L) ?: 0L),
            "nackRequests" to (network?.optLong("nackRequests", 0L) ?: 0L),
            "nackPackets" to (network?.optLong("nackPackets", 0L) ?: 0L),
            "fecRecovered" to (network?.optLong("fecRecovered", 0L) ?: 0L),
            "jitterMs" to jitterMs,
            "clockRttMs" to clockRttMs,
            "clockOffsetMs" to (clockOffsetUs / 1000L).toInt(),
            "captureToLocalMs" to captureToLocalMs,
            "encodeToLocalMs" to encodeToLocalMs,
            "bufferMs" to bufferMs,
            "bufferFrames" to bufferFrames,
            "frameFps" to frameFPS,
            "jitterDrops" to jitterDrops,
            "decoderInputFrames" to (decoder?.decoderInputFrames ?: 0L),
            "decoderInputDrops" to (decoder?.decoderInputDrops ?: 0L),
            "decoderInputTimeouts" to (decoder?.decoderInputTimeouts ?: 0L),
            "decoderQueueDepth" to decoderQueueDepth,
            "presentationDepth" to presentationDepth,
            "presentationDrops" to (decoder?.presentationDrops ?: 0L),
            "engineVideoDrops" to engineDrops,
            "presentedFrames" to (decoder?.presentedFrames ?: 0L),
            "keyframeCount" to (decoder?.keyframeCount ?: 0L),
            "lastKeyframeAgeMs" to if ((decoder?.keyframeCount ?: 0L) > 0) {
                android.os.SystemClock.elapsedRealtime() -
                    (decoder?.lastKeyframeAtMs ?: 0L)
            } else {
                -1L
            },
            "decoderFrames" to (decoder?.decoderFrames ?: 0L),
            "renderedFrames" to decodedFrames.get(),
            "lastFrameAgeMs" to if (lastFrameAtMs > 0) {
                android.os.SystemClock.elapsedRealtime() - lastFrameAtMs
            } else {
                -1L
            },
        ) + audioStats
    }

    private fun readAudioStats(network: JSONObject?): Map<String, Any> {
        val player = audioPlayer?.stats() ?: emptyMap()
        val received = network?.optLong("audioPacketsReceived", 0L) ?: 0L
        val lost = network?.optLong("audioPacketsLost", 0L) ?: 0L
        return mapOf(
            "audioTrackReceived" to (
                network?.optBoolean("audioTrackReceived", false) ?: false
                ),
            "audioPacketsReceived" to received,
            "audioPacketsLost" to lost,
            "audioPacketsLate" to (network?.optLong("audioPacketsLate", 0L) ?: 0L),
            "audioPacketsDropped" to (
                network?.optLong("audioPacketsDropped", 0L) ?: 0L
                ),
            "audioFramesDecoded" to (
                network?.optLong("audioFramesDecoded", 0L) ?: 0L
                ),
            "audioPlcFrames" to (network?.optLong("audioPlcFrames", 0L) ?: 0L),
            "audioDecodeErrors" to (
                network?.optLong("audioDecodeErrors", 0L) ?: 0L
                ),
            "audioJitterDepth" to (
                network?.optInt("audioJitterDepth", 0) ?: 0
                ),
            "audioJitterMs" to (network?.optInt("audioJitterMs", 0) ?: 0),
            "audioBytes" to (network?.optLong("audioBytes", 0L) ?: 0L),
            "audioBitrateKbps" to (
                network?.optInt("audioBitrateKbps", 0) ?: 0
                ),
            "audioClientError" to (
                network?.optString("audioError", "") ?: ""
                ),
            "engineAudioDrops" to (
                network?.optLong("engineAudioDrops", 0L) ?: 0L
                ),
        ) + player
    }

    private fun statsSummary(stats: Map<String, Any?>): String =
        "p95=${stats["p95FrameIntervalMs"]} " +
            "max=${stats["maxFrameIntervalMs"]} " +
            "jank=${stats["jankFrames"]} " +
            "decode=${stats["decodeMs"]} " +
            "codecDec=${stats["codecDecodeMs"]} " +
            "rel=${stats["releaseMs"]} " +
            "present=${stats["presentMs"]} " +
            "hostEnc=${stats["hostEncodeMs"]} " +
            "cap=${stats["captureToLocalMs"]} " +
            "transport=${stats["transportMs"]} " +
            "decoded=${stats["decodedFrames"]} " +
            "drop=${stats["droppedFrames"]} " +
            "jitter=${stats["jitterDepth"]} " +
            "late=${stats["lateDrops"]} " +
            "dframes=${stats["decoderFrames"]} " +
            "dinput=${stats["decoderInputFrames"]} " +
            "dropIn=${stats["decoderInputDrops"]} " +
            "inTimeout=${stats["decoderInputTimeouts"]} " +
            "jdrop=${stats["jitterDrops"]} " +
            "edrop=${stats["engineVideoDrops"]} " +
            "kf=${stats["keyframeCount"]}/${stats["lastKeyframeAgeMs"]}ms " +
            "codec=${stats["codecName"]} fused=${stats["fusedKeyframes"]} " +
            "audio=${stats["audioPlaying"]}/${stats["audioMuted"]} " +
            "abit=${stats["audioBitrateKbps"]}kbps " +
            "adec=${stats["audioFramesDecoded"]} " +
            "aplay=${stats["audioFramesPlayed"]} " +
            "ajit=${stats["audioJitterMs"]}ms/${stats["audioJitterDepth"]} " +
            "aloss=${stats["audioPacketsLost"]} " +
            "aerr=${stats["audioClientError"]}|${stats["audioOutputError"]}"

    private fun setPointerCapture(
        call: MethodCall,
        result: MethodChannel.Result,
    ) {
        val enabled = call.argument<Boolean>("enabled") ?: false
        if (!enabled || Build.VERSION.SDK_INT < Build.VERSION_CODES.O) {
            releasePointerCapture()
            result.success(false)
            return
        }
        val engineHandle = call.argument<Number>("engineHandle")?.toLong()
            ?: nativeEngineHandle
        if (engineHandle == 0L) {
            result.success(false)
            return
        }
        val view = findFlutterView(activity.window.decorView)
            ?: activity.window.decorView
        try {
            pointerEngineHandle = engineHandle
            pointerSensitivity = call.argument<Double>("sensitivity")
                ?.coerceIn(0.1, 4.0) ?: 1.0
            pointerEnabled = true
            pointerView = view
            view.isFocusableInTouchMode = true
            view.requestFocus()
            view.setOnCapturedPointerListener { _, event ->
                handleCapturedPointer(event)
            }
            view.setOnFocusChangeListener { focusedView, hasFocus ->
                if (hasFocus && pointerEnabled) {
                    focusedView.post { focusedView.requestPointerCapture() }
                }
            }
            view.requestPointerCapture()
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O &&
                !view.hasPointerCapture()
            ) {
                releasePointerCapture()
                result.success(false)
                return
            }
            view.pointerIcon = PointerIcon.getSystemIcon(
                view.context,
                PointerIcon.TYPE_NULL,
            )
            pointerInputManager = activity.getSystemService(Context.INPUT_SERVICE)
                as? InputManager
            pointerInputManager?.registerInputDeviceListener(
                pointerInputListener,
                mainHandler,
            )
            Log.i(TAG, "native relative pointer capture enabled")
            result.success(true)
        } catch (error: Throwable) {
            Log.w(TAG, "pointer capture failed: ${error.message}")
            releasePointerCapture()
            result.success(false)
        }
    }

    private fun refreshPointerCapture() {
        if (!pointerEnabled) return
        val manager = pointerInputManager ?: return
        val hasMouse = manager.inputDeviceIds.any { id ->
            manager.getInputDevice(id)?.supportsSource(InputDevice.SOURCE_MOUSE) == true
        }
        if (!hasMouse) {
            releasePointerCapture()
        }
    }

    private fun releasePointerCapture() {
        pointerEnabled = false
        pointerInputManager?.unregisterInputDeviceListener(pointerInputListener)
        pointerInputManager = null
        val view = pointerView
        pointerView = null
        if (view == null) return
        try {
            view.setOnCapturedPointerListener(null)
            view.setOnFocusChangeListener(null)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                view.releasePointerCapture()
            }
            view.pointerIcon = PointerIcon.getSystemIcon(
                view.context,
                PointerIcon.TYPE_DEFAULT,
            )
        } catch (error: Throwable) {
            Log.w(TAG, "release pointer capture failed: ${error.message}")
        }
    }

    private fun findFlutterView(view: View): View? {
        if (view is FlutterView) return view
        if (view is android.view.ViewGroup) {
            for (index in 0 until view.childCount) {
                findFlutterView(view.getChildAt(index))?.let { return it }
            }
        }
        return null
    }

    private fun handleCapturedPointer(event: MotionEvent): Boolean {
        if (!pointerEnabled || pointerEngineHandle == 0L) return false
        val view = pointerView ?: return false
        val viewportWidth = view.width.toDouble()
        val viewportHeight = view.height.toDouble()
        if (viewportWidth <= 0 || viewportHeight <= 0) return false
        when (event.actionMasked) {
            MotionEvent.ACTION_MOVE, MotionEvent.ACTION_HOVER_MOVE -> {
                for (index in 0 until event.historySize) {
                    sendRelativePointer(
                        event.getHistoricalAxisValue(
                            MotionEvent.AXIS_RELATIVE_X,
                            index,
                        ),
                        event.getHistoricalAxisValue(
                            MotionEvent.AXIS_RELATIVE_Y,
                            index,
                        ),
                        viewportWidth,
                        viewportHeight,
                        move = true,
                    )
                }
                sendRelativePointer(
                    event.getAxisValue(MotionEvent.AXIS_RELATIVE_X),
                    event.getAxisValue(MotionEvent.AXIS_RELATIVE_Y),
                    viewportWidth,
                    viewportHeight,
                    move = true,
                )
            }
            MotionEvent.ACTION_BUTTON_PRESS, MotionEvent.ACTION_BUTTON_RELEASE -> {
                sendRelativePointer(
                    0f,
                    0f,
                    viewportWidth,
                    viewportHeight,
                    move = false,
                    button = pointerButtonName(event.actionButton),
                    down = event.actionMasked == MotionEvent.ACTION_BUTTON_PRESS,
                )
            }
            MotionEvent.ACTION_SCROLL -> {
                sendPointerPayload(
                    JSONObject()
                        .put("mode", "relative")
                        .put("wheel", event.getAxisValue(MotionEvent.AXIS_VSCROLL))
                        .toString(),
                )
            }
        }
        return true
    }

    private fun sendRelativePointer(
        dx: Float,
        dy: Float,
        viewportWidth: Double,
        viewportHeight: Double,
        move: Boolean,
        button: String = "left",
        down: Boolean = false,
    ) {
        if (!move && dx == 0f && dy == 0f && !down) return
        sendPointerPayload(
            JSONObject()
                .put("mode", "relative")
                .put("dx", dx.toDouble() * pointerSensitivity)
                .put("dy", dy.toDouble() * pointerSensitivity)
                .put("viewportW", viewportWidth)
                .put("viewportH", viewportHeight)
                .put("button", button)
                .put("down", down)
                .put("move", move)
                .toString(),
        )
    }

    private fun sendPointerPayload(payload: String) {
        val handle = pointerEngineHandle
        if (handle == 0L) return
        // Stamp at capture time, before the executor/network can queue it. The
        // host expires stale mouse/key input after a wireless stall instead of
        // replaying a delayed burst.
        val timed = try {
            JSONObject(payload)
                .put("sentAt", System.currentTimeMillis())
                .toString()
        } catch (_: Throwable) {
            payload
        }
        pointerExecutor.execute {
            try {
                nativePointerEvent(handle, timed)
            } catch (error: Throwable) {
                Log.w(TAG, "native pointer event failed: ${error.message}")
            }
        }
    }

    private fun pointerButtonName(button: Int): String = when {
        button and MotionEvent.BUTTON_SECONDARY != 0 -> "right"
        button and MotionEvent.BUTTON_TERTIARY != 0 -> "middle"
        else -> "left"
    }

    /**
     * Starts MediaCodec directly against a native SurfaceView. The [viewId]
     * identifies the platform view so a stale surface callback cannot tear
     * down a newer session.
     */
    fun startDirectSurface(
        viewId: Int,
        surface: Surface,
        engineHandle: Long,
        codec: String,
        width: Int,
        height: Int,
        fps: Int,
    ) {
        if (released || viewId < 0 || engineHandle == 0L) return
        try {
        synchronized(lock) {
            if (
                directViewId == viewId &&
                decoder != null &&
                directSurface === surface
            ) return
            directViewId = viewId
            directSurface = surface
            releaseDecoderLocked()
            decoderCodec = when (codec.lowercase()) {
                "h265", "hevc" -> "h265"
                "pyrowave", "pyro" -> "pyrowave"
                else -> "h264"
            }
            pyroFallbackNotified = false
            frameWidth = width.coerceAtLeast(1)
            frameHeight = height.coerceAtLeast(1)
            decoderRequested = true
            nativeEngineHandle = engineHandle
            frameFPS = fps.coerceIn(1, 120)
            nativeSourceIntervalNanos = 1_000_000_000L / frameFPS
            jitterTargetFrames = try {
                nativePlayoutTarget(engineHandle, decoderCodec, frameFPS)
                    .coerceIn(1, JITTER_QUEUE_CAPACITY)
            } catch (error: Throwable) {
                Log.w(TAG, "playout policy failed, using default: ${error.message}")
                JITTER_TARGET_FRAMES
            }
            acquireWifiLock()
            startCursorStylePoller()
            startDecoderInternal(surfaceOverride = surface)
        }
        } catch (error: Throwable) {
            Log.e(TAG, "direct surface start failed", error)
        }
    }

    fun stopDirectSurface(viewId: Int) {
        synchronized(lock) {
            if (directViewId != viewId) return
            directViewId = -1
            directSurface = null
            releaseSession()
        }
    }

    private fun releaseSession() {
        synchronized(lock) {
            val hadSession = decoder != null || pyroDecoder != null
            directViewId = -1
            decoderRequested = false
            lastTransportMs = -1L
            lastCaptureToLocalMs = -1L
            lastPresentMs = -1L
            clockSynced = false
            clockOffsetUs = 0L
            releaseDecoderLocked()
            stopAudio()
            releaseWifiLock()
            if (hadSession) {
                Log.i(TAG, "Released desktop decoder and surface")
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
        stopNativeReader()
        decoder?.stop()
        decoder = null
        pyroDecoder?.stop()
        pyroDecoder = null
    }

    private fun supportedCodecs(engineHandle: Long): List<String> {
        val hevc = hasVideoDecoder(MediaFormat.MIMETYPE_VIDEO_HEVC)
        val capabilities = buildString {
            if (PyroWaveDecoder.isAvailable()) append("pyrowave:1:0:0,")
            append("h265:")
            append(if (hevc) "1" else "0")
            append(":0:0,h264:1:0:0")
        }
        if (engineHandle != 0L) {
            try {
                val ordered = nativeCodecPreferences(engineHandle, capabilities)
                    .split(",")
                    .map { it.trim() }
                    .filter { it == "pyrowave" || it == "h265" || it == "h264" }
                if (ordered.isNotEmpty()) return ordered
            } catch (error: Throwable) {
                Log.w(TAG, "codec policy failed, using local defaults: ${error.message}")
            }
        }
        // H.264 is the baseline fallback; keep it even if the codec list is
        // incomplete on a vendor device. The decoder start will surface a
        // real failure instead of hiding it behind capability probing.
        val pyrowave = PyroWaveDecoder.isAvailable()
        return when {
            pyrowave && hevc -> listOf("pyrowave", "h265", "h264")
            pyrowave -> listOf("pyrowave", "h264")
            hevc -> listOf("h265", "h264")
            else -> listOf("h264")
        }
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
        init {
            System.loadLibrary("anytty_client")
        }

        private const val TAG = "AnyTTYDesktopTexture"
        private const val CHANNEL_NAME = "com.anytty.app/desktop-texture"
        private const val MAX_FRAME_INTERVALS = 120
        private const val JANK_INTERVAL_MS = 50L
        // INVARIANT: playout target is 1-2 frames (Go's NewPlayoutPolicy
        // returns 1 at 30 fps and 2 at 60 fps). Never restore the old 20-frame
        // stability buffer: drops/freezes are preferable to hundreds of ms of
        // added latency. The capacity below is Wi-Fi burst headroom, not a
        // playout delay; the feeder drains immediately above the target.
        private const val JITTER_TARGET_FRAMES = 2
        private const val JITTER_QUEUE_CAPACITY = 8
        private const val JITTER_PRIME_TIMEOUT_MILLIS = 1500L
        private val SOFTWARE_CODEC_MARKERS = listOf(
            "c2.android.", "omx.google.", "goldfish", "software", "sw.decoder",
        )
    }
}
