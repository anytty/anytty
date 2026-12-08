#pragma once

#include <android/native_window.h>
#include <cstddef>
#include <cstdint>

namespace anytty {

// One length-delimited PyroWave packet inside a PYW1 frame envelope.
struct PyroWaveGpuPacket {
    const uint8_t* data;
    size_t size;
};

// Full-GPU PyroWave presentation path.
//
// The presenter creates its own Vulkan instance/device (with VK_KHR_surface +
// VK_KHR_android_surface + VK_KHR_swapchain), hands that device to PyroWave via
// pyrowave_create_device(), decodes into R8 plane images and samples them with
// a full-range BT.601 shader into the SurfaceView swapchain. No CPU YUV readback
// and no RGBA conversion happen in this path.
//
// The type is opaque so the JNI layer does not need the Vulkan headers.
struct PyroWaveGpuPresenter;

// Returns nullptr if the GPU path cannot be initialized on this device. The
// window reference is not owned by the presenter; the caller must keep it alive
// until PyroWaveGpuDestroy().
PyroWaveGpuPresenter* PyroWaveGpuCreate(int width, int height, ANativeWindow* window);

void PyroWaveGpuDestroy(PyroWaveGpuPresenter* presenter);

// Pushes the packets for one envelope, decodes on the GPU, renders into the
// swapchain and presents. Returns 0 on success, or a negative value on a
// protocol/decode/presentation error. A presenter that reports !healthy() must
// be destroyed and replaced by the CPU fallback.
int PyroWaveGpuDecodeAndPresent(PyroWaveGpuPresenter* presenter,
                                const PyroWaveGpuPacket* packets,
                                size_t packet_count);

bool PyroWaveGpuHealthy(const PyroWaveGpuPresenter* presenter);
bool PyroWaveGpuUsesFragmentPath(const PyroWaveGpuPresenter* presenter);

// Most recent GPU timestamp interval (decode + YUV->RGB + present) in
// milliseconds, or a negative value when timestamps are unavailable.
double PyroWaveGpuLastGpuMs(const PyroWaveGpuPresenter* presenter);

}  // namespace anytty
