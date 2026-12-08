#include <jni.h>
#include <android/log.h>
#include <android/native_window.h>
#include <android/native_window_jni.h>
#include <vulkan/vulkan.h>
#include <cstdint>
#include <cstring>
#include <vector>

#include "pyrowave.h"
#include "pyrowave_gpu.h"

#define LOG_TAG "AnyTTY/PyroWave"
#define LOGE(...) __android_log_print(ANDROID_LOG_ERROR, LOG_TAG, __VA_ARGS__)
#define LOGI(...) __android_log_print(ANDROID_LOG_INFO, LOG_TAG, __VA_ARGS__)
#define LOGW(...) __android_log_print(ANDROID_LOG_WARN, LOG_TAG, __VA_ARGS__)

namespace {
constexpr const char *kMagic = "PYW1";

struct Packet {
  const uint8_t *data;
  size_t size;
};

struct Decoder {
  int width = 0;
  int height = 0;
  ANativeWindow *window = nullptr;
  anytty::PyroWaveGpuPresenter *gpu = nullptr;

  // CPU fallback state. Kept lazy so a healthy GPU session never allocates a
  // second PyroWave device.
  pyrowave_device device = nullptr;
  pyrowave_decoder decoder = nullptr;
  std::vector<uint8_t> y;
  std::vector<uint8_t> cb;
  std::vector<uint8_t> cr;
  bool cpu_ready = false;
  bool gpu_attempted = false;
};

uint32_t read_be32(const uint8_t *p) {
  return (uint32_t(p[0]) << 24) | (uint32_t(p[1]) << 16) |
         (uint32_t(p[2]) << 8) | uint32_t(p[3]);
}

Decoder *from_handle(jlong handle) {
  return reinterpret_cast<Decoder *>(handle);
}

bool parse_envelope(const uint8_t *data, size_t size, std::vector<Packet> &packets) {
  if (size < 8 || std::memcmp(data, kMagic, 4) != 0) return false;
  const uint32_t packet_count = read_be32(data + 4);
  if (packet_count == 0 || packet_count > 100000) return false;
  packets.clear();
  packets.reserve(packet_count);
  size_t offset = 8;
  for (uint32_t i = 0; i < packet_count; ++i) {
    if (offset + 4 > size) return false;
    const uint32_t packet_size = read_be32(data + offset);
    offset += 4;
    if (packet_size == 0 || offset + packet_size > size) return false;
    packets.push_back({data + offset, packet_size});
    offset += packet_size;
  }
  return true;
}

inline uint8_t clamp_u8(int v) {
  if (v < 0) return 0;
  if (v > 255) return 255;
  return static_cast<uint8_t>(v);
}

void yuv420_to_rgba(const uint8_t *y, const uint8_t *cb, const uint8_t *cr,
                    int width, int height, uint8_t *out, int outStrideBytes) {
  for (int row = 0; row < height; ++row) {
    const uint8_t *yp = y + static_cast<size_t>(row) * width;
    const uint8_t *cp = cb + static_cast<size_t>(row / 2) * (width / 2);
    const uint8_t *rp = cr + static_cast<size_t>(row / 2) * (width / 2);
    uint8_t *dst = out + static_cast<size_t>(row) * outStrideBytes;
    for (int col = 0; col < width; ++col) {
      const int c = int(yp[col]);
      const int u = int(cp[col / 2]) - 128;
      const int v = int(rp[col / 2]) - 128;
      const int r = c + ((359 * v) >> 8);
      const int g = c - ((88 * u + 183 * v) >> 8);
      const int b = c + ((454 * u) >> 8);
      // Android window / Bitmap native N32 surfaces store RGBA bytes.
      dst[0] = clamp_u8(r);
      dst[1] = clamp_u8(g);
      dst[2] = clamp_u8(b);
      dst[3] = 255;
      dst += 4;
    }
  }
}

bool present_rgba(ANativeWindow *window, const Decoder *state,
                  const uint8_t *y, const uint8_t *cb, const uint8_t *cr) {
  if (!window) return false;
  bool ok = false;
  if (ANativeWindow_setBuffersGeometry(window, state->width, state->height,
                                       WINDOW_FORMAT_RGBA_8888) == 0) {
    ANativeWindow_Buffer buffer = {};
    if (ANativeWindow_lock(window, &buffer, nullptr) == 0) {
      if (buffer.bits && buffer.width >= state->width && buffer.height >= state->height) {
        yuv420_to_rgba(y, cb, cr, state->width, state->height,
                       static_cast<uint8_t *>(buffer.bits), buffer.stride * 4);
        ok = true;
      }
      ANativeWindow_unlockAndPost(window);
    }
  }
  return ok;
}

bool init_cpu(Decoder *state) {
  if (state->cpu_ready) return true;
  if (pyrowave_create_default_device(&state->device) != PYROWAVE_SUCCESS ||
      !state->device) {
    LOGE("CPU fallback device create failed");
    return false;
  }
  pyrowave_decoder_create_info info = {};
  info.device = state->device;
  info.width = state->width;
  info.height = state->height;
  info.chroma = PYROWAVE_CHROMA_SUBSAMPLING_420;
  info.fragment_path = pyrowave_decoder_device_prefers_fragment_path(state->device);
  if (pyrowave_decoder_create(&info, &state->decoder) != PYROWAVE_SUCCESS ||
      !state->decoder) {
    LOGE("CPU fallback decoder create failed");
    pyrowave_device_destroy(state->device);
    state->device = nullptr;
    return false;
  }
  state->y.resize(static_cast<size_t>(state->width) * state->height);
  state->cb.resize(static_cast<size_t>(state->width) * state->height / 4);
  state->cr.resize(static_cast<size_t>(state->width) * state->height / 4);
  state->cpu_ready = true;
  LOGI("CPU fallback decoder ready %dx%d fragment=%d", state->width, state->height,
       info.fragment_path ? 1 : 0);
  return true;
}

void destroy_cpu(Decoder *state) {
  if (state->decoder) {
    pyrowave_decoder_destroy(state->decoder);
    state->decoder = nullptr;
  }
  if (state->device) {
    pyrowave_device_destroy(state->device);
    state->device = nullptr;
  }
  state->cpu_ready = false;
  state->y.clear();
  state->cb.clear();
  state->cr.clear();
}

void destroy_gpu(Decoder *state) {
  if (state->gpu) {
    anytty::PyroWaveGpuDestroy(state->gpu);
    state->gpu = nullptr;
  }
}

int decode_cpu(Decoder *state, const std::vector<Packet> &packets,
               ANativeWindow *window) {
  if (!init_cpu(state)) return -10;
  for (const auto &packet : packets) {
    if (pyrowave_decoder_push_packet(state->decoder, packet.data, packet.size) !=
        PYROWAVE_SUCCESS) {
      return -7;
    }
  }
  if (!pyrowave_decoder_decode_is_ready(state->decoder, false)) return -8;

  pyrowave_cpu_buffer cpu = {};
  cpu.format = PYROWAVE_CPU_BUFFER_FORMAT_YUV420P;
  cpu.width = state->width;
  cpu.height = state->height;
  cpu.data[0] = state->y.data();
  cpu.data[1] = state->cb.data();
  cpu.data[2] = state->cr.data();
  cpu.row_stride_in_bytes[0] = state->width;
  cpu.row_stride_in_bytes[1] = state->width / 2;
  cpu.row_stride_in_bytes[2] = state->width / 2;
  cpu.plane_size_in_bytes[0] = state->y.size();
  cpu.plane_size_in_bytes[1] = state->cb.size();
  cpu.plane_size_in_bytes[2] = state->cr.size();
  if (pyrowave_decoder_decode_cpu_buffer_synchronous(state->decoder, &cpu) !=
      PYROWAVE_SUCCESS) {
    return -9;
  }
  if (!window) return 0;
  return present_rgba(window, state, state->y.data(), state->cb.data(),
                      state->cr.data())
             ? 0
             : -10;
}

const char *backend_name(const Decoder *state) {
  if (state->gpu) {
    return anytty::PyroWaveGpuUsesFragmentPath(state->gpu) ? "vulkan-fragment"
                                                           : "vulkan-compute";
  }
  return state->cpu_ready ? "cpu" : "none";
}
}  // namespace

extern "C" JNIEXPORT jboolean JNICALL
Java_com_anytty_app_PyroWaveDecoder_nativeIsSupported(JNIEnv *, jclass) {
  pyrowave_device device = nullptr;
  if (pyrowave_create_default_device(&device) != PYROWAVE_SUCCESS || !device) {
    return JNI_FALSE;
  }
  pyrowave_decoder_create_info info = {};
  info.device = device;
  info.width = 64;
  info.height = 64;
  info.chroma = PYROWAVE_CHROMA_SUBSAMPLING_420;
  info.fragment_path = pyrowave_decoder_device_prefers_fragment_path(device);
  pyrowave_decoder decoder = nullptr;
  const bool supported =
      pyrowave_decoder_create(&info, &decoder) == PYROWAVE_SUCCESS &&
      decoder != nullptr;
  if (decoder) pyrowave_decoder_destroy(decoder);
  pyrowave_device_destroy(device);
  return supported ? JNI_TRUE : JNI_FALSE;
}

extern "C" JNIEXPORT jlong JNICALL
Java_com_anytty_app_PyroWaveDecoder_nativeCreate(JNIEnv *env, jclass,
                                                 jint width, jint height,
                                                 jobject surface) {
  if (width <= 0 || height <= 0 || (width & 1) || (height & 1)) return 0;
  auto *state = new Decoder();
  state->width = width;
  state->height = height;

  if (surface) {
    ANativeWindow *window = ANativeWindow_fromSurface(env, surface);
    if (window) {
      state->window = window;
      state->gpu_attempted = true;
      state->gpu = anytty::PyroWaveGpuCreate(width, height, window);
      if (state->gpu) {
        LOGI("GPU Vulkan PyroWave decoder ready %dx%d", width, height);
        return reinterpret_cast<jlong>(state);
      }
      LOGW("GPU Vulkan path unavailable; using CPU ANativeWindow fallback");
    }
  }

  if (!init_cpu(state)) {
    if (state->window) ANativeWindow_release(state->window);
    delete state;
    return 0;
  }
  return reinterpret_cast<jlong>(state);
}

extern "C" JNIEXPORT jint JNICALL
Java_com_anytty_app_PyroWaveDecoder_nativeDecode(JNIEnv *env, jclass,
                                                 jlong handle,
                                                 jbyteArray frameArray,
                                                 jobject outBuffer) {
  Decoder *state = from_handle(handle);
  if (!state || !frameArray || !outBuffer) return -1;
  const jsize frameSize = env->GetArrayLength(frameArray);
  if (frameSize < 8) return -2;
  std::vector<uint8_t> frame(static_cast<size_t>(frameSize));
  env->GetByteArrayRegion(frameArray, 0, frameSize,
                          reinterpret_cast<jbyte *>(frame.data()));
  std::vector<Packet> packets;
  if (!parse_envelope(frame.data(), frame.size(), packets)) return -3;
  if (!init_cpu(state)) return -10;
  for (const auto &packet : packets) {
    if (pyrowave_decoder_push_packet(state->decoder, packet.data, packet.size) !=
        PYROWAVE_SUCCESS) {
      return -7;
    }
  }
  if (!pyrowave_decoder_decode_is_ready(state->decoder, false)) return -8;

  pyrowave_cpu_buffer cpu = {};
  cpu.format = PYROWAVE_CPU_BUFFER_FORMAT_YUV420P;
  cpu.width = state->width;
  cpu.height = state->height;
  cpu.data[0] = state->y.data();
  cpu.data[1] = state->cb.data();
  cpu.data[2] = state->cr.data();
  cpu.row_stride_in_bytes[0] = state->width;
  cpu.row_stride_in_bytes[1] = state->width / 2;
  cpu.row_stride_in_bytes[2] = state->width / 2;
  cpu.plane_size_in_bytes[0] = state->y.size();
  cpu.plane_size_in_bytes[1] = state->cb.size();
  cpu.plane_size_in_bytes[2] = state->cr.size();
  if (pyrowave_decoder_decode_cpu_buffer_synchronous(state->decoder, &cpu) !=
      PYROWAVE_SUCCESS) {
    return -9;
  }
  auto *out = static_cast<uint8_t *>(env->GetDirectBufferAddress(outBuffer));
  const jlong capacity = env->GetDirectBufferCapacity(outBuffer);
  const jlong required = static_cast<jlong>(state->width) * state->height * 4;
  if (!out || capacity < required) return -10;
  yuv420_to_rgba(state->y.data(), state->cb.data(), state->cr.data(), state->width,
                 state->height, out, state->width * 4);
  return 0;
}

extern "C" JNIEXPORT jint JNICALL
Java_com_anytty_app_PyroWaveDecoder_nativeDecodeAndPresent(
    JNIEnv *env, jclass, jlong handle, jbyteArray frameArray, jobject surface) {
  Decoder *state = from_handle(handle);
  if (!state || !frameArray) return -1;
  const jsize frameSize = env->GetArrayLength(frameArray);
  if (frameSize < 8) return -2;
  std::vector<uint8_t> frame(static_cast<size_t>(frameSize));
  env->GetByteArrayRegion(frameArray, 0, frameSize,
                          reinterpret_cast<jbyte *>(frame.data()));
  std::vector<Packet> packets;
  if (!parse_envelope(frame.data(), frame.size(), packets)) return -3;

  if (state->gpu) {
    std::vector<anytty::PyroWaveGpuPacket> gpu_packets;
    gpu_packets.reserve(packets.size());
    for (const auto &packet : packets) {
      gpu_packets.push_back({packet.data, packet.size});
    }
    const int result =
        anytty::PyroWaveGpuDecodeAndPresent(state->gpu, gpu_packets.data(),
                                             gpu_packets.size());
    if (result == 0) return 0;
    if (anytty::PyroWaveGpuHealthy(state->gpu)) {
      return result;
    }
    LOGW("GPU PyroWave path failed permanently; switching to CPU fallback");
    destroy_gpu(state);
    // Fall through and decode this same frame on the CPU.
  }

  ANativeWindow *window = state->window;
  ANativeWindow *temporary_window = nullptr;
  if (!window && surface) {
    temporary_window = ANativeWindow_fromSurface(env, surface);
    window = temporary_window;
  }
  const int result = decode_cpu(state, packets, window);
  if (temporary_window) ANativeWindow_release(temporary_window);
  return result;
}

extern "C" JNIEXPORT jstring JNICALL
Java_com_anytty_app_PyroWaveDecoder_nativeBackend(JNIEnv *env, jclass, jlong handle) {
  Decoder *state = from_handle(handle);
  if (!state) return env->NewStringUTF("none");
  return env->NewStringUTF(backend_name(state));
}

extern "C" JNIEXPORT jdouble JNICALL
Java_com_anytty_app_PyroWaveDecoder_nativeLastGpuMs(JNIEnv *, jclass, jlong handle) {
  Decoder *state = from_handle(handle);
  if (!state || !state->gpu) return -1.0;
  return anytty::PyroWaveGpuLastGpuMs(state->gpu);
}

extern "C" JNIEXPORT void JNICALL
Java_com_anytty_app_PyroWaveDecoder_nativeDestroy(JNIEnv *, jclass, jlong handle) {
  Decoder *state = from_handle(handle);
  if (!state) return;
  destroy_gpu(state);
  destroy_cpu(state);
  if (state->window) {
    ANativeWindow_release(state->window);
    state->window = nullptr;
  }
  delete state;
}
