//go:build android && cgo

package main

/*
#include <jni.h>
#include <stdlib.h>

static jbyteArray anytty_make_byte_array(JNIEnv *env, const void *data, jsize length) {
	jbyteArray array = (*env)->NewByteArray(env, length);
	if (array == NULL) {
		return NULL;
	}
	(*env)->SetByteArrayRegion(env, array, 0, length, (const jbyte *)data);
	return array;
}

static void anytty_throw_desktop_closed(JNIEnv *env) {
	jclass cls = (*env)->FindClass(env, "java/lang/IllegalStateException");
	if (cls != NULL) {
		(*env)->ThrowNew(env, cls, "desktop session closed");
	}
}

static const char *anytty_get_utf(JNIEnv *env, jstring value) {
	if (value == NULL) {
		return NULL;
	}
	return (*env)->GetStringUTFChars(env, value, NULL);
}

static void anytty_release_utf(JNIEnv *env, jstring value, const char *chars) {
	if (value != NULL && chars != NULL) {
		(*env)->ReleaseStringUTFChars(env, value, chars);
	}
}

static jstring anytty_new_utf(JNIEnv *env, const char *value) {
	if (value == NULL) {
		return NULL;
	}
	return (*env)->NewStringUTF(env, value);
}
*/
import "C"

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unsafe"

	"github.com/anytty/anytty/access/desktop"
)

// Java_com_anytty_app_DesktopTextureBridge_nativeNextDesktopVideo is the JNI
// entry point used by the Android desktop texture bridge. It returns one
// Annex-B access unit as a Java byte[] (or null on timeout), avoiding a Dart
// MethodChannel hop for every decoded frame. The Go engine remains the owner of
// the session and the Pion video queue.
//
//export Java_com_anytty_app_DesktopTextureBridge_nativeNextDesktopVideo
func Java_com_anytty_app_DesktopTextureBridge_nativeNextDesktopVideo(
	env *C.JNIEnv,
	_ C.jobject,
	engine C.jlong,
	timeoutMillis C.jint,
) C.jbyteArray {
	host := androidEngineHost(uint64(engine))
	if host == nil {
		C.anytty_throw_desktop_closed(env)
		return emptyJByteArray()
	}
	ctx := context.Background()
	cancel := func() {}
	if timeoutMillis > 0 {
		ctx, cancel = context.WithTimeout(ctx, time.Duration(timeoutMillis)*time.Millisecond)
	}
	defer cancel()
	frame, err := host.NextDesktopVideo(ctx)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return emptyJByteArray()
		}
		C.anytty_throw_desktop_closed(env)
		return emptyJByteArray()
	}
	if len(frame) == 0 {
		return emptyJByteArray()
	}
	return C.anytty_make_byte_array(env, unsafe.Pointer(&frame[0]), C.jsize(len(frame)))
}

// Java_com_anytty_app_DesktopAudioPlayer_nativeNextDesktopAudio is the JNI
// entry point used by the Android AudioTrack writer. It blocks for at most
// timeoutMillis and returns one decoded 20 ms stereo s16 PCM frame (or null on
// timeout). Audio decoding happens in the Go/Pion client so the native side
// only owns the low-latency output device.
//
//export Java_com_anytty_app_DesktopAudioPlayer_nativeNextDesktopAudio
func Java_com_anytty_app_DesktopAudioPlayer_nativeNextDesktopAudio(
	env *C.JNIEnv,
	_ C.jobject,
	engine C.jlong,
	timeoutMillis C.jint,
) C.jbyteArray {
	host := androidEngineHost(uint64(engine))
	if host == nil {
		C.anytty_throw_desktop_closed(env)
		return emptyJByteArray()
	}
	ctx := context.Background()
	cancel := func() {}
	if timeoutMillis > 0 {
		ctx, cancel = context.WithTimeout(ctx, time.Duration(timeoutMillis)*time.Millisecond)
	}
	defer cancel()
	pcm, err := host.NextDesktopAudio(ctx)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return emptyJByteArray()
		}
		C.anytty_throw_desktop_closed(env)
		return emptyJByteArray()
	}
	if len(pcm) == 0 {
		return emptyJByteArray()
	}
	return C.anytty_make_byte_array(env, unsafe.Pointer(&pcm[0]), C.jsize(len(pcm)))
}

func emptyJByteArray() C.jbyteArray {
	var value C.jbyteArray
	return value
}

// Java_com_anytty_app_DesktopTextureBridge_nativeRequestKeyframe asks the
// host for one recovery IDR. Kotlin coalesces these requests before calling
// JNI so a dropped encoded frame cannot create a keyframe storm.
//
//export Java_com_anytty_app_DesktopTextureBridge_nativeRequestKeyframe
func Java_com_anytty_app_DesktopTextureBridge_nativeRequestKeyframe(
	env *C.JNIEnv,
	_ C.jobject,
	engine C.jlong,
) C.jboolean {
	host := androidEngineHost(uint64(engine))
	if host == nil {
		return C.jboolean(0)
	}
	if err := host.SendDesktopInput([]byte(`{"type":"keyframe"}`)); err != nil {
		return C.jboolean(0)
	}
	return C.jboolean(1)
}

// Java_com_anytty_app_DesktopTextureBridge_nativeCodecPreferences applies the
// shared Go codec ordering policy to a native decoder capability list.
//
//export Java_com_anytty_app_DesktopTextureBridge_nativeCodecPreferences
func Java_com_anytty_app_DesktopTextureBridge_nativeCodecPreferences(
	env *C.JNIEnv,
	thiz C.jobject,
	engineHandle C.jlong,
	capabilities C.jstring,
) C.jstring {
	_ = thiz
	_ = engineHandle
	chars := C.anytty_get_utf(env, capabilities)
	if chars == nil {
		fallback := C.CString("h264")
		defer C.free(unsafe.Pointer(fallback))
		return C.anytty_new_utf(env, fallback)
	}
	defer C.anytty_release_utf(env, capabilities, chars)
	ordered := desktop.OrderClientCodecs(
		desktop.ParseDecoderCapabilities(C.GoString(chars)),
	)
	value := C.CString(strings.Join(ordered, ","))
	defer C.free(unsafe.Pointer(value))
	return C.anytty_new_utf(env, value)
}

// Java_com_anytty_app_DesktopTextureBridge_nativePlayoutTarget returns the
// bounded Go playout policy target for the negotiated frame rate.
//
//export Java_com_anytty_app_DesktopTextureBridge_nativePlayoutTarget
func Java_com_anytty_app_DesktopTextureBridge_nativePlayoutTarget(
	env *C.JNIEnv,
	thiz C.jobject,
	engineHandle C.jlong,
	codecName C.jstring,
	fps C.jint,
) C.jint {
	_ = env
	_ = thiz
	_ = engineHandle
	_ = codecName
	return C.jint(desktop.NewPlayoutPolicy(int(fps)).TargetFrames)
}

// Java_com_anytty_app_DesktopTextureBridge_nativePointerEvent applies the Go
// relative/absolute input model and returns whether the event was sent.
//
//export Java_com_anytty_app_DesktopTextureBridge_nativePointerEvent
func Java_com_anytty_app_DesktopTextureBridge_nativePointerEvent(
	env *C.JNIEnv,
	thiz C.jobject,
	engine C.jlong,
	payload C.jstring,
) C.jboolean {
	_ = thiz
	host := androidEngineHost(uint64(engine))
	if host == nil {
		return C.jboolean(0)
	}
	chars := C.anytty_get_utf(env, payload)
	if chars == nil {
		return C.jboolean(0)
	}
	defer C.anytty_release_utf(env, payload, chars)
	var event desktop.InputEvent
	if err := json.Unmarshal([]byte(C.GoString(chars)), &event); err != nil {
		return C.jboolean(0)
	}
	androidLibrary.Lock()
	policy := androidLibrary.desktopInput[uint64(engine)]
	if policy == nil {
		policy = desktop.NewInputPolicy(desktop.InputRelative, 0.5, 0.5)
		androidLibrary.desktopInput[uint64(engine)] = policy
	}
	androidLibrary.Unlock()
	message, send := policy.Apply(event)
	if !send {
		return C.jboolean(0)
	}
	if err := host.SendDesktopInput(message); err != nil {
		return C.jboolean(0)
	}
	return C.jboolean(1)
}

// Java_com_anytty_app_DesktopTextureBridge_nativeDesktopCursorStyle returns
// the latest host cursor artwork as JSON. It is polled by a low-rate native
// thread, separately from the video path and the HUD stats.
//
//export Java_com_anytty_app_DesktopTextureBridge_nativeDesktopCursorStyle
func Java_com_anytty_app_DesktopTextureBridge_nativeDesktopCursorStyle(
	env *C.JNIEnv,
	_ C.jobject,
	engine C.jlong,
) C.jstring {
	host := androidEngineHost(uint64(engine))
	payload := []byte(nil)
	if host != nil {
		type cursorHost interface {
			DesktopCursorStyle() []byte
		}
		if provider, ok := host.(cursorHost); ok {
			payload = provider.DesktopCursorStyle()
		}
	}
	value := C.CString(string(payload))
	defer C.free(unsafe.Pointer(value))
	return C.anytty_new_utf(env, value)
}

// Java_com_anytty_app_DesktopTextureBridge_nativeDesktopMetrics returns the
// latest Go client metrics (clock sync, Pion loss/NACK/jitter, sample count) as
// JSON. The native HUD consumes it once per stats poll, not per frame.
//
//export Java_com_anytty_app_DesktopTextureBridge_nativeDesktopMetrics
func Java_com_anytty_app_DesktopTextureBridge_nativeDesktopMetrics(
	env *C.JNIEnv,
	thiz C.jobject,
	engine C.jlong,
) C.jstring {
	_ = thiz
	host := androidEngineHost(uint64(engine))
	if host == nil {
		value := C.CString("{}")
		defer C.free(unsafe.Pointer(value))
		return C.anytty_new_utf(env, value)
	}
	type metricsHost interface {
		DesktopMetrics() desktop.ClientMetrics
	}
	provider, ok := host.(metricsHost)
	if !ok {
		value := C.CString("{}")
		defer C.free(unsafe.Pointer(value))
		return C.anytty_new_utf(env, value)
	}
	payload, err := json.Marshal(provider.DesktopMetrics())
	if err != nil {
		payload = []byte("{}")
	}
	value := C.CString(string(payload))
	defer C.free(unsafe.Pointer(value))
	return C.anytty_new_utf(env, value)
}
