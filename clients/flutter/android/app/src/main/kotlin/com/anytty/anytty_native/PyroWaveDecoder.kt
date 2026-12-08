package com.anytty.app

import android.util.Log
import android.view.Surface
import java.nio.ByteBuffer
import java.util.concurrent.atomic.AtomicBoolean
import kotlin.math.roundToInt

/**
 * Vulkan PyroWave decoder used by the LAN codec path.
 *
 * The native layer consumes the host's [PYW1] envelope (packet-count plus
 * length-prefixed PyroWave packets). On devices where an Android-surface
 * Vulkan device can be created, PyroWave decodes into GPU R8 images and an
 * AnyTTY shader converts full-range BT.601 YUV to RGBA directly into the
 * SurfaceView swapchain. That path has no CPU YUV readback and no Bitmap /
 * Canvas hop.
 *
 * Devices without a usable Vulkan 1.3 surface device keep the previous CPU
 * fallback: PyroWave decodes to CPU YUV420, converts to RGBA and writes to the
 * ANativeWindow. [backendLabel] reports which path is active.
 */
class PyroWaveDecoder private constructor(
    private val width: Int,
    private val height: Int,
    private val surface: Surface,
    private val onFrame: (Long) -> Unit,
    private val onFailure: (() -> Unit)? = null,
) {
    private val handle: Long = nativeCreate(width, height, surface)
    private val stopped = AtomicBoolean(false)
    private val failureNotified = AtomicBoolean(false)
    private var consecutiveRejects = 0

    init {
        check(handle != 0L) { "PyroWave decoder creation failed" }
    }

    /** "vulkan-fragment", "vulkan-compute", "cpu" or "none". */
    @Volatile
    var backendLabel: String = if (handle != 0L) nativeBackend(handle) else "none"
        private set

    @Volatile
    var lastDecodeMs: Long = -1
        private set

    @Volatile
    var lastDecodeUs: Long = -1
        private set

    @Volatile
    var lastGpuMs: Double = -1.0
        private set

    @Volatile
    var measuredFps: Int = 0
        private set

    @Volatile
    var droppedFrames: Long = 0
        private set

    private var windowStartNanos = System.nanoTime()
    private var windowFrames = 0

    // Serializes the native decode call with nativeDestroy(). A surface can be
    // torn down while the feeder thread is inside vkAcquireNextImageKHR; the
    // lock prevents destroying the Vulkan device underneath that call.
    private val nativeLock = Any()

    private fun refreshBackendLabelLocked() {
        if (stopped.get()) return
        backendLabel = try {
            nativeBackend(handle)
        } catch (_: Throwable) {
            backendLabel
        }
    }

    fun offer(frame: ByteArray) {
        if (stopped.get() || frame.isEmpty()) return
        val started = System.nanoTime()
        val result = synchronized(nativeLock) {
            if (stopped.get()) return
            try {
                nativeDecodeAndPresent(handle, frame, surface)
            } catch (error: Throwable) {
                Log.e(TAG, "PyroWave decode/present failed", error)
                -1
            }
        }
        if (result != 0) {
            droppedFrames += 1
            consecutiveRejects += 1
            synchronized(nativeLock) { refreshBackendLabelLocked() }
            Log.w(
                TAG,
                "PyroWave frame rejected status=$result bytes=${frame.size} " +
                    "backend=$backendLabel",
            )
            // A malformed/partial stream or a broken Vulkan path can reject
            // every frame forever. Hand the session back to the transport so
            // it can renegotiate H.265 instead of leaving a black surface.
            if (consecutiveRejects >= 30 && failureNotified.compareAndSet(false, true)) {
                onFailure?.invoke()
            }
            return
        }
        consecutiveRejects = 0
        val elapsedUs = (System.nanoTime() - started) / 1_000L
        lastDecodeUs = elapsedUs
        lastDecodeMs = (elapsedUs + 500L) / 1_000L
        lastGpuMs = synchronized(nativeLock) {
            if (stopped.get()) {
                -1.0
            } else {
                try {
                    nativeLastGpuMs(handle)
                } catch (_: Throwable) {
                    -1.0
                }
            }
        }
        windowFrames += 1
        val now = System.nanoTime()
        val windowNanos = now - windowStartNanos
        if (windowNanos >= 2_000_000_000L) {
            measuredFps = (windowFrames * 1_000_000_000.0 / windowNanos).roundToInt()
            windowFrames = 0
            windowStartNanos = now
            synchronized(nativeLock) { refreshBackendLabelLocked() }
            Log.i(
                TAG,
                "backend=$backendLabel fps=$measuredFps codecDecUs=$lastDecodeUs " +
                    "gpuMs=$lastGpuMs dropped=$droppedFrames",
            )
        }
        onFrame(lastDecodeMs)
    }

    fun stop() {
        synchronized(nativeLock) {
            if (!stopped.compareAndSet(false, true)) return
            nativeDestroy(handle)
        }
    }

    companion object {
        private const val TAG = "AnyTTY/PyroWave"

        @Volatile
        private var available: Boolean? = null

        fun isAvailable(): Boolean {
            available?.let { return it }
            synchronized(this) {
                available?.let { return it }
                val result = try {
                    System.loadLibrary("pyrowave-shared")
                    System.loadLibrary("anytty_pyrowave")
                    nativeIsSupported()
                } catch (error: Throwable) {
                    Log.w(TAG, "PyroWave native library unavailable: ${error.message}")
                    false
                }
                available = result
                return result
            }
        }

        fun create(
            width: Int,
            height: Int,
            surface: Surface,
            onFrame: (Long) -> Unit,
            onFailure: (() -> Unit)? = null,
        ): PyroWaveDecoder = PyroWaveDecoder(width, height, surface, onFrame, onFailure)

        @JvmStatic
        private external fun nativeIsSupported(): Boolean

        @JvmStatic
        private external fun nativeCreate(width: Int, height: Int, surface: Surface): Long

        @JvmStatic
        private external fun nativeDecode(handle: Long, frame: ByteArray, out: ByteBuffer): Int

        @JvmStatic
        private external fun nativeDecodeAndPresent(
            handle: Long,
            frame: ByteArray,
            surface: Surface,
        ): Int

        @JvmStatic
        private external fun nativeBackend(handle: Long): String

        @JvmStatic
        private external fun nativeLastGpuMs(handle: Long): Double

        @JvmStatic
        private external fun nativeDestroy(handle: Long)
    }
}
