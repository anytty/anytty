package com.anytty.app

import android.media.MediaCodec
import android.media.MediaFormat
import android.os.Build
import android.util.Log
import android.view.Surface
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit

/**
 * Decodes Annex-B H.264 access units with MediaCodec into a Flutter surface.
 *
 * The Dart frame pump only enqueues complete access units; a dedicated thread
 * owns all MediaCodec calls. Frames are dropped when the decoder falls behind
 * so latency stays bounded, matching the Go engine's own frame queue policy.
 */
internal class H264SurfaceDecoder(
    private val surface: Surface,
    private val width: Int,
    private val height: Int,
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

    /** Enqueues one Annex-B access unit, dropping the oldest frame if full. */
    fun offer(frame: ByteArray) {
        if (!running || frame.isEmpty()) return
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
        val info = MediaCodec.BufferInfo()
        var presentationTimeUs = 0L
        try {
            val format = MediaFormat.createVideoFormat(
                MediaFormat.MIMETYPE_VIDEO_AVC,
                width,
                height,
            )
            format.setInteger(MediaFormat.KEY_MAX_INPUT_SIZE, MAX_INPUT_BYTES)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                format.setInteger(MediaFormat.KEY_LOW_LATENCY, 1)
            }
            codec = MediaCodec.createDecoderByType(MediaFormat.MIMETYPE_VIDEO_AVC)
            codec.configure(format, surface, null, 0)
            codec.start()

            while (running) {
                drainOutput(codec, info)
                if (!running) break
                val frame = try {
                    queue.poll(POLL_TIMEOUT_MILLIS, TimeUnit.MILLISECONDS)
                } catch (error: InterruptedException) {
                    null
                } ?: continue

                val index = codec.dequeueInputBuffer(DEQUEUE_TIMEOUT_US)
                if (index < 0) {
                    // The codec is briefly full. Drop this access unit instead
                    // of building latency; the next keyframe recovers.
                    continue
                }
                val buffer = codec.getInputBuffer(index)
                if (buffer == null) continue
                buffer.clear()
                buffer.put(frame)
                codec.queueInputBuffer(
                    index,
                    0,
                    frame.size,
                    presentationTimeUs,
                    0,
                )
                presentationTimeUs += FRAME_DURATION_US
                drainOutput(codec, info)
            }
        } catch (error: Throwable) {
            if (running) {
                Log.e(TAG, "MediaCodec decode loop failed", error)
            }
        } finally {
            try {
                codec?.stop()
            } catch (error: Throwable) {
                if (running) Log.w(TAG, "MediaCodec stop failed", error)
            }
            try {
                codec?.release()
            } catch (error: Throwable) {
                Log.w(TAG, "MediaCodec release failed", error)
            }
        }
    }

    private fun drainOutput(codec: MediaCodec, info: MediaCodec.BufferInfo) {
        while (true) {
            val index = codec.dequeueOutputBuffer(info, 0)
            when {
                index >= 0 -> {
                    codec.releaseOutputBuffer(index, info.size > 0)
                    if ((info.flags and MediaCodec.BUFFER_FLAG_END_OF_STREAM) != 0) {
                        return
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
                else -> return
            }
        }
    }

    companion object {
        private const val TAG = "AnyTTYDesktopDecoder"
        private const val MAX_QUEUED_FRAMES = 12
        private const val MAX_INPUT_BYTES = 2 * 1024 * 1024
        private const val POLL_TIMEOUT_MILLIS = 8L
        private const val DEQUEUE_TIMEOUT_US = 10_000L
        private const val FRAME_DURATION_US = 33_333L
        private const val STOP_TIMEOUT_MILLIS = 2_000L
    }
}
