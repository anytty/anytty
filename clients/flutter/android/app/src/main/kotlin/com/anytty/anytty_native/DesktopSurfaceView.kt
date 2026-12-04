package com.anytty.app

import android.content.Context
import android.os.Build
import android.view.Surface
import android.view.SurfaceHolder
import android.view.SurfaceView
import io.flutter.plugin.common.StandardMessageCodec
import io.flutter.plugin.platform.PlatformView
import io.flutter.plugin.platform.PlatformViewFactory

/** Flutter platform-view type for the direct MediaCodec surface. */
const val DESKTOP_SURFACE_VIEW_TYPE = "anytty.app/desktop_surface"

/**
 * A native SurfaceView embedded below Flutter's overlay widgets. MediaCodec
 * renders directly into this surface, so video does not take the
 * SurfaceProducer -> Flutter texture -> compositor path. Flutter still owns
 * pointer gestures, HUD, gamepad overlays and custom shortcuts above it.
 */
class DesktopSurfaceViewFactory(
    private val bridge: DesktopTextureBridge,
) : PlatformViewFactory(StandardMessageCodec.INSTANCE) {
    override fun create(
        context: Context,
        viewId: Int,
        args: Any?,
    ): PlatformView {
        val params = args as? Map<*, *> ?: emptyMap<Any?, Any?>()
        return DesktopSurfacePlatformView(context, bridge, viewId, params)
    }
}

private class DesktopSurfacePlatformView(
    context: Context,
    private val bridge: DesktopTextureBridge,
    private val viewId: Int,
    params: Map<*, *>,
) : PlatformView, SurfaceHolder.Callback {
    private val engineHandle = (params["engineHandle"] as? Number)?.toLong() ?: 0L
    private val codec = params["codec"] as? String ?: "h264"
    private val width = (params["width"] as? Number)?.toInt() ?: 1280
    private val height = (params["height"] as? Number)?.toInt() ?: 720
    private val fps = (params["fps"] as? Number)?.toInt() ?: 30
    private val surfaceView = SurfaceView(context).apply {
        setZOrderMediaOverlay(false)
        holder.addCallback(this@DesktopSurfacePlatformView)
        holder.setFixedSize(width, height)
    }
    private var started = false

    override fun getView(): SurfaceView = surfaceView

    override fun surfaceCreated(holder: SurfaceHolder) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R && fps >= 90) {
            // Only 90/120 Hz sessions need an explicit mode hint. Pinning a
            // 30 fps SurfaceView to a 30 Hz mode makes UI/presentation worse.
            try {
                holder.surface.setFrameRate(
                    fps.toFloat(),
                    Surface.FRAME_RATE_COMPATIBILITY_FIXED_SOURCE,
                )
            } catch (_: Throwable) {
                // Some vendor display modes reject explicit cadence hints.
            }
        }
        if (started || engineHandle == 0L) return
        started = true
        bridge.startDirectSurface(
            viewId = viewId,
            surface = holder.surface,
            engineHandle = engineHandle,
            codec = codec,
            width = width,
            height = height,
            fps = fps,
        )
    }

    override fun surfaceChanged(holder: SurfaceHolder, format: Int, width: Int, height: Int) {
        // The decoder is sized from the negotiated stream dimensions; the
        // SurfaceView scales those buffers to this viewport.
    }

    override fun surfaceDestroyed(holder: SurfaceHolder) {
        if (!started) return
        started = false
        bridge.stopDirectSurface(viewId)
    }

    override fun dispose() {
        if (started) {
            started = false
            bridge.stopDirectSurface(viewId)
        }
        surfaceView.holder.removeCallback(this)
    }
}
