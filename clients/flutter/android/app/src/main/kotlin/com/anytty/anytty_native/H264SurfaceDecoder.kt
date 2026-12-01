package com.anytty.app

import android.media.MediaCodec
import android.media.MediaFormat
import android.os.SystemClock
import android.util.Log
import android.view.Surface
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit

/**
 * Decodes Annex-B H.264 access units with MediaCodec into a Flutter surface.
 *
 * The Go/Pion stream repeats SPS/PPS on every access unit, so Annex-B input is
 * self-describing: the decoder configures only after it sees an IDR, feeds the
 * complete access unit, and relies on the host's periodic IDR to recover from
 * packet loss. A codec that stops producing output is torn down and rebuilt at
 * the next IDR instead of leaving a frozen or gray texture on screen.
 */
internal class H264SurfaceDecoder(
    private val surface: Surface,
    private val width: Int,
    private val height: Int,
    private val onFrameAvailable: () -> Unit,
) {
    private val queue = LinkedBlockingQueue<ByteArray>(MAX_QUEUED_FRAMES)
    private var thread: Thread? = null

    @Volatile
    private var running = true

    fun start() {
        val worker = Thread({ runDecoder() }, "anytty-desktop-decoder")
        worker.start()
        thread = worker
    }

    /**
     * Enqueues one Annex-B access unit. A keyframe clears older frames so a
     * recovery IDR can never be dropped behind a backlog of stale P frames.
     */
    fun offer(frame: ByteArray) {
        if (!running || frame.isEmpty()) return
        if (containsIdr(frame)) {
            queue.clear()
            queue.offer(frame)
            return
        }
        if (queue.offer(frame)) return
        queue.poll()
        queue.offer(frame)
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
        var codec: MediaCodec? = null
        var presentationTimeUs = 0L
        var codecStartedAt = 0L
        var lastOutputAt = 0L
        var waitingForKeyframe = true
        val info = MediaCodec.BufferInfo()
        try {
            while (running) {
                val current = codec
                if (current != null) {
                    val rendered = drainOutput(current, info)
                    val now = SystemClock.elapsedRealtime()
                    if (rendered > 0) lastOutputAt = now
                    if (now - lastOutputAt > OUTPUT_STALL_MILLIS &&
                        now - codecStartedAt > OUTPUT_STALL_GRACE_MILLIS
                    ) {
                        Log.w(TAG, "decoder produced no frames; waiting for next IDR")
                        codec = release(current)
                        waitingForKeyframe = true
                        queue.clear()
                        continue
                    }
                }

                if (!running) break
                val accessUnit = try {
                    queue.poll(POLL_TIMEOUT_MILLIS, TimeUnit.MILLISECONDS)
                } catch (error: InterruptedException) {
                    null
                } ?: continue

                val isKeyframe = containsIdr(accessUnit)
                if (codec == null) {
                    if (!isKeyframe) continue
                    codec = createCodec() ?: continue
                    codecStartedAt = SystemClock.elapsedRealtime()
                    lastOutputAt = codecStartedAt
                    waitingForKeyframe = false
                    presentationTimeUs = 0L
                } else if (waitingForKeyframe) {
                    if (!isKeyframe) continue
                    waitingForKeyframe = false
                }

                val active = codec ?: continue
                val index = active.dequeueInputBuffer(DEQUEUE_TIMEOUT_US)
                if (index < 0) {
                    // Input buffers are exhausted while the codec is stalled.
                    // The stall timer above will rebuild it if output stops.
                    continue
                }
                val buffer = active.getInputBuffer(index) ?: continue
                buffer.clear()
                buffer.put(accessUnit)
                active.queueInputBuffer(
                    index,
                    0,
                    accessUnit.size,
                    presentationTimeUs,
                    if (isKeyframe) MediaCodec.BUFFER_FLAG_KEY_FRAME else 0,
                )
                presentationTimeUs += FRAME_DURATION_US
                drainOutput(active, info)
                if (presentationTimeUs > RESET_PTS_AFTER_US) {
                    presentationTimeUs = 0L
                }
            }
        } catch (error: Throwable) {
            if (running) {
                Log.e(TAG, "MediaCodec decode loop failed", error)
            }
        } finally {
            codec?.let { release(it) }
        }
    }

    private fun createCodec(): MediaCodec? {
        return try {
            val format = MediaFormat.createVideoFormat(
                MediaFormat.MIMETYPE_VIDEO_AVC,
                width,
                height,
            )
            format.setInteger(MediaFormat.KEY_MAX_INPUT_SIZE, MAX_INPUT_BYTES)
            val codec = MediaCodec.createDecoderByType(MediaFormat.MIMETYPE_VIDEO_AVC)
            codec.configure(format, surface, null, 0)
            codec.start()
            codec
        } catch (error: Throwable) {
            Log.e(TAG, "MediaCodec configure failed", error)
            null
        }
    }

    private fun release(codec: MediaCodec): MediaCodec? {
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
                    // A surface output should always be rendered: info.size is
                    // not a reliable "has a frame" signal for all decoders.
                    codec.releaseOutputBuffer(index, true)
                    onFrameAvailable()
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

    private fun containsIdr(data: ByteArray): Boolean {
        for (nal in annexBNals(data)) {
            if (nal.isNotEmpty() && (nal[0].toInt() and 0x1F) == 5) return true
        }
        return false
    }

    companion object {
        private const val TAG = "AnyTTYDesktopDecoder"
        private const val MAX_QUEUED_FRAMES = 12
        private const val MAX_INPUT_BYTES = 6 * 1024 * 1024
        private const val POLL_TIMEOUT_MILLIS = 8L
        private const val DEQUEUE_TIMEOUT_US = 10_000L
        private const val FRAME_DURATION_US = 33_333L
        private const val RESET_PTS_AFTER_US = 24L * 60L * 60L * 1_000_000L
        private const val OUTPUT_STALL_MILLIS = 2_000L
        private const val OUTPUT_STALL_GRACE_MILLIS = 3_000L
        private const val STOP_TIMEOUT_MILLIS = 2_000L
    }
}
