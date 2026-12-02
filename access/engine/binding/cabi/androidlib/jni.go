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
		(*env)->ThrowNew(env, cls, "desktop video closed");
	}
}
*/
import "C"

import (
	"context"
	"errors"
	"time"
	"unsafe"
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

func emptyJByteArray() C.jbyteArray {
	var value C.jbyteArray
	return value
}
