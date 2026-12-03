package com.anytty.app

import android.content.Context
import android.media.AudioAttributes
import android.media.AudioFocusRequest
import android.media.AudioFormat
import android.media.AudioManager
import android.media.AudioTrack
import android.os.Build
import android.os.Process
import android.util.Log

/**
 * Low-latency Android playback for decoded desktop system audio.
 *
 * RTP depacketization, the 40 ms Opus jitter buffer and Opus decoding live in
 * the Go/Pion client. This class only pulls 20 ms 48 kHz stereo s16 PCM frames
 * through JNI and writes them to an [AudioTrack] built for low-latency output.
 *
 * Mute is applied with [AudioTrack.setVolume] rather than by stopping the
 * reader: the Go audio queue must keep draining so a momentary mute cannot
 * create a stale backlog. Audio focus loss pauses/flushes the track and resume
 * starts from the newest frame.
 */
class DesktopAudioPlayer(
    context: Context,
    private val engineHandle: Long,
) {
    private val appContext = context.applicationContext
    private val audioManager =
        appContext.getSystemService(Context.AUDIO_SERVICE) as? AudioManager

    @Volatile
    private var running = false
    @Volatile
    private var muted = false
    @Volatile
    private var userVolume = 1.0f
    @Volatile
    private var ducked = false
    @Volatile
    private var pausedForFocus = false
    @Volatile
    private var lastError: String? = null
    @Volatile
    private var framesWritten = 0L
    @Volatile
    private var bytesWritten = 0L
    @Volatile
    private var writeErrors = 0L
    @Volatile
    private var sawPCM = false

    private var track: AudioTrack? = null
    private var thread: Thread? = null
    private var focusRequest: AudioFocusRequest? = null

    private val focusLock = Any()
    private val trackLock = Any()
    private val focusListener = AudioManager.OnAudioFocusChangeListener { change ->
        when (change) {
            AudioManager.AUDIOFOCUS_GAIN -> {
                ducked = false
                pausedForFocus = false
                synchronized(trackLock) {
                    try {
                        track?.play()
                    } catch (error: Throwable) {
                        setError("AudioTrack resume failed: ${error.message}")
                    }
                }
                applyVolume()
                Log.i(TAG, "audio focus gained; playback resumed")
            }
            AudioManager.AUDIOFOCUS_LOSS_TRANSIENT_CAN_DUCK -> {
                ducked = true
                applyVolume()
                Log.i(TAG, "audio focus ducked")
            }
            AudioManager.AUDIOFOCUS_LOSS_TRANSIENT -> {
                pauseForFocus("transient focus loss")
            }
            AudioManager.AUDIOFOCUS_LOSS -> {
                pauseForFocus("audio focus loss")
            }
        }
    }

    fun start(): Boolean {
        if (running) return true
        val manager = audioManager
        if (manager == null) {
            setError("AudioManager is unavailable")
            return false
        }
        val attributes = AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_MEDIA)
            .setContentType(AudioAttributes.CONTENT_TYPE_MOVIE)
            .build()
        val format = AudioFormat.Builder()
            .setEncoding(AudioFormat.ENCODING_PCM_16BIT)
            .setSampleRate(SAMPLE_RATE)
            .setChannelMask(AudioFormat.CHANNEL_OUT_STEREO)
            .build()
        val minBuffer = AudioTrack.getMinBufferSize(
            SAMPLE_RATE,
            AudioFormat.CHANNEL_OUT_STEREO,
            AudioFormat.ENCODING_PCM_16BIT,
        )
        if (minBuffer <= 0) {
            setError("AudioTrack.getMinBufferSize returned $minBuffer")
            return false
        }
        // Two 20 ms frames keep the AudioTrack side near 40 ms. Together with
        // the Go receiver's 40 ms jitter cushion this matches the video path's
        // 1-2 frame playout instead of putting speech visibly behind motion.
        val bufferBytes = maxOf(minBuffer, PCM_FRAME_BYTES * 2)
        return try {
            val builder = AudioTrack.Builder()
                .setAudioAttributes(attributes)
                .setAudioFormat(format)
                .setBufferSizeInBytes(bufferBytes)
                .setTransferMode(AudioTrack.MODE_STREAM)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                builder.setPerformanceMode(AudioTrack.PERFORMANCE_MODE_LOW_LATENCY)
            }
            val created = builder.build()
            synchronized(trackLock) {
                track = created
            }
            created.play()
            applyVolume()
            requestFocus()
            running = true
            thread = Thread({
                Process.setThreadPriority(Process.THREAD_PRIORITY_URGENT_AUDIO)
                audioLoop()
            }, "anytty-desktop-audio").apply {
                isDaemon = true
                start()
            }
            val bufferMs = bufferBytes * 1000L / (SAMPLE_RATE * 4L)
            Log.i(
                TAG,
                "audio output started rate=$SAMPLE_RATE channels=2 " +
                    "buffer=${bufferBytes}B bufferMs=$bufferMs " +
                    "lowLatency=${Build.VERSION.SDK_INT >= Build.VERSION_CODES.O}",
            )
            true
        } catch (error: Throwable) {
            setError("AudioTrack start failed: ${error.message}")
            releaseTrack()
            false
        }
    }

    private fun audioLoop() {
        while (running) {
            if (pausedForFocus) {
                sleepBriefly()
                continue
            }
            val pcm = try {
                nativeNextDesktopAudio(engineHandle, 20)
            } catch (error: Throwable) {
                if (running) {
                    setError("audio frame read failed: ${error.message}")
                }
                return
            }
            if (pcm == null || pcm.isEmpty()) {
                continue
            }
            sawPCM = true
            if (pausedForFocus) {
                // Do not write while paused: AudioTrack would block or return
                // zero, and the Go queue correctly drops stale frames instead.
                continue
            }
            val output = synchronized(trackLock) { track } ?: return
            val written = try {
                output.write(pcm, 0, pcm.size)
            } catch (error: Throwable) {
                writeErrors += 1
                setError("AudioTrack.write failed: ${error.message}")
                continue
            }
            if (written < 0) {
                writeErrors += 1
                if (writeErrors <= 3) {
                    setError("AudioTrack.write returned $written")
                }
                continue
            }
            framesWritten += 1
            bytesWritten += written.toLong()
        }
    }

    fun setMuted(value: Boolean) {
        muted = value
        applyVolume()
    }

    fun setVolume(value: Float) {
        userVolume = value.coerceIn(0f, 1f)
        applyVolume()
    }

    private fun applyVolume() {
        val gain = when {
            muted -> 0f
            ducked -> userVolume * 0.2f
            else -> userVolume
        }
        synchronized(trackLock) {
            try {
                track?.setVolume(gain)
            } catch (error: Throwable) {
                setError("AudioTrack.setVolume failed: ${error.message}")
            }
        }
    }

    private fun requestFocus() {
        val manager = audioManager ?: return
        val result = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val request = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN)
                .setAudioAttributes(
                    AudioAttributes.Builder()
                        .setUsage(AudioAttributes.USAGE_MEDIA)
                        .setContentType(AudioAttributes.CONTENT_TYPE_MOVIE)
                        .build(),
                )
                .setWillPauseWhenDucked(false)
                .setOnAudioFocusChangeListener(focusListener)
                .build()
            focusRequest = request
            manager.requestAudioFocus(request)
        } else {
            @Suppress("DEPRECATION")
            manager.requestAudioFocus(
                focusListener,
                AudioManager.STREAM_MUSIC,
                AudioManager.AUDIOFOCUS_GAIN,
            )
        }
        if (result != AudioManager.AUDIOFOCUS_REQUEST_GRANTED) {
            setError("Audio focus was not granted (result=$result); audio paused")
            pauseForFocus("audio focus denied")
        }
    }

    private fun pauseForFocus(reason: String) {
        pausedForFocus = true
        synchronized(trackLock) {
            try {
                track?.pause()
                track?.flush()
            } catch (error: Throwable) {
                setError("AudioTrack pause failed: ${error.message}")
            }
        }
        Log.i(TAG, "audio paused: $reason")
    }

    fun stop() {
        if (!running && thread == null && track == null) return
        running = false
        thread?.interrupt()
        try {
            thread?.join(300)
        } catch (_: InterruptedException) {
            Thread.currentThread().interrupt()
        }
        thread = null
        abandonFocus()
        releaseTrack()
        Log.i(
            TAG,
            "audio output stopped frames=$framesWritten bytes=$bytesWritten errors=$writeErrors",
        )
    }

    private fun abandonFocus() {
        val manager = audioManager ?: return
        synchronized(focusLock) {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                focusRequest?.let { manager.abandonAudioFocusRequest(it) }
            } else {
                @Suppress("DEPRECATION")
                manager.abandonAudioFocus(focusListener)
            }
            focusRequest = null
        }
    }

    private fun releaseTrack() {
        synchronized(trackLock) {
            val current = track
            track = null
            try {
                current?.pause()
                current?.flush()
                current?.release()
            } catch (error: Throwable) {
                Log.w(TAG, "AudioTrack release failed: ${error.message}")
            }
        }
    }

    fun stats(): Map<String, Any> = mapOf(
        "audioStarted" to running,
        "audioPlaying" to (running && !pausedForFocus),
        "audioMuted" to muted,
        "audioVolume" to userVolume,
        "audioFramesPlayed" to framesWritten,
        "audioBytesPlayed" to bytesWritten,
        "audioWriteErrors" to writeErrors,
        "audioSawPCM" to sawPCM,
        "audioOutputError" to (lastError ?: ""),
    )

    private fun setError(message: String) {
        lastError = message
        Log.w(TAG, message)
    }

    private fun sleepBriefly() {
        try {
            Thread.sleep(10)
        } catch (_: InterruptedException) {
            Thread.currentThread().interrupt()
        }
    }

    private external fun nativeNextDesktopAudio(
        engineHandle: Long,
        timeoutMillis: Int,
    ): ByteArray?

    companion object {
        init {
            System.loadLibrary("anytty_client")
        }

        private const val TAG = "AnyTTYDesktopAudio"
        private const val SAMPLE_RATE = 48_000
        private const val PCM_FRAME_BYTES = 960 * 2 * 2
    }
}
