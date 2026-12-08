#include <vulkan/vulkan.h>
#include "pyrowave.h"
// AnyTTY Windows native screen capture + Intel oneVPL / PyroWave encoder.
//
// This helper is intentionally a separate process: the Go endpoint host owns
// transport and input injection, while this process owns DXGI Desktop
// Duplication and hardware encoding. It writes framed Annex-B access units to
// stdout when -framed is set.
//
// H.264/H.265 keep the existing D3D11 video-processor + oneVPL zero-copy path.
// PyroWave has a capability-gated GPU path (D3D11 NV12 -> R8 plane split ->
// Vulkan import -> pyrowave_encoder_encode_gpu), an NV12 staging readback
// fallback, and the original BGRA CPU conversion as a last resort. The capture
// and encode timestamps are logged so latency can be split without a stopwatch.

#define WIN32_LEAN_AND_MEAN
#define ONEVPL_EXPERIMENTAL 1
#include <windows.h>
#include <d3d10.h>
#include <d3d11.h>
#include <d3d11_4.h>
#include <d3dcompiler.h>
#include <dxgi1_2.h>
#include <fcntl.h>
#include <io.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>

#include <algorithm>
#include <atomic>
#include <chrono>
#include <iostream>
#include <string>
#include <thread>
#include <vector>

#include "mfxmemory.h"
#include "mfxdispatcher.h"
#include "mfxvideo.h"

#ifndef MFX_VERSION_MAJOR
#define MFX_VERSION_MAJOR 1
#endif

namespace {

bool gFramedOutput = false;

using Clock = std::chrono::steady_clock;

uint64_t UnixMicros() {
    return static_cast<uint64_t>(std::chrono::duration_cast<std::chrono::microseconds>(
        std::chrono::system_clock::now().time_since_epoch()).count());
}

struct Options {
    int width = 1280;
    int height = 720;
    int fps = 30;
    int bitrateKbps = 4000;
    int displayID = 0;
    int durationSeconds = 0;
    std::string codec = "h264";
    bool framed = false;
    bool forceLegacy = false;
    bool pyroBgra = false;
    bool pyroCpu = false;
    bool pyroDirectNv12 = false;
};

struct MfxApi {
    HMODULE dll = nullptr;
    decltype(&MFXInit) init = nullptr;
    decltype(&MFXClose) close = nullptr;
    decltype(&MFXQueryVersion) queryVersion = nullptr;
    decltype(&MFXQueryIMPL) queryIMPL = nullptr;
    decltype(&MFXVideoCORE_SetHandle) setHandle = nullptr;
    decltype(&MFXVideoCORE_SetFrameAllocator) setFrameAllocator = nullptr;
    decltype(&MFXVideoCORE_SyncOperation) syncOperation = nullptr;
    decltype(&MFXVideoENCODE_Query) encodeQuery = nullptr;
    decltype(&MFXVideoENCODE_QueryIOSurf) queryIOSurf = nullptr;
    decltype(&MFXVideoENCODE_Init) encodeInit = nullptr;
    decltype(&MFXVideoENCODE_Reset) encodeReset = nullptr;
    decltype(&MFXVideoENCODE_EncodeFrameAsync) encodeFrame = nullptr;
    decltype(&MFXVideoENCODE_Close) encodeClose = nullptr;

    bool Load() {
        dll = LoadLibraryA("libmfxhw64.dll");
        if (!dll) {
            dll = LoadLibraryA("libmfx.dll");
        }
        if (!dll) {
            return false;
        }
        init = reinterpret_cast<decltype(init)>(GetProcAddress(dll, "MFXInit"));
        close = reinterpret_cast<decltype(close)>(GetProcAddress(dll, "MFXClose"));
        queryVersion = reinterpret_cast<decltype(queryVersion)>(GetProcAddress(dll, "MFXQueryVersion"));
        queryIMPL = reinterpret_cast<decltype(queryIMPL)>(GetProcAddress(dll, "MFXQueryIMPL"));
        setHandle = reinterpret_cast<decltype(setHandle)>(GetProcAddress(dll, "MFXVideoCORE_SetHandle"));
        setFrameAllocator = reinterpret_cast<decltype(setFrameAllocator)>(GetProcAddress(dll, "MFXVideoCORE_SetFrameAllocator"));
        syncOperation = reinterpret_cast<decltype(syncOperation)>(GetProcAddress(dll, "MFXVideoCORE_SyncOperation"));
        encodeQuery = reinterpret_cast<decltype(encodeQuery)>(GetProcAddress(dll, "MFXVideoENCODE_Query"));
        queryIOSurf = reinterpret_cast<decltype(queryIOSurf)>(GetProcAddress(dll, "MFXVideoENCODE_QueryIOSurf"));
        encodeInit = reinterpret_cast<decltype(encodeInit)>(GetProcAddress(dll, "MFXVideoENCODE_Init"));
        encodeReset = reinterpret_cast<decltype(encodeReset)>(GetProcAddress(dll, "MFXVideoENCODE_Reset"));
        encodeFrame = reinterpret_cast<decltype(encodeFrame)>(GetProcAddress(dll, "MFXVideoENCODE_EncodeFrameAsync"));
        encodeClose = reinterpret_cast<decltype(encodeClose)>(GetProcAddress(dll, "MFXVideoENCODE_Close"));
        return init && close && queryVersion && queryIMPL && setHandle && setFrameAllocator &&
               syncOperation && encodeQuery && queryIOSurf && encodeInit && encodeFrame && encodeClose;
    }
    ~MfxApi() {
        if (dll) {
            FreeLibrary(dll);
        }
    }
};

struct VplApi {
    HMODULE dll = nullptr;
    decltype(&MFXLoad) load = nullptr;
    decltype(&MFXUnload) unload = nullptr;
    decltype(&MFXCreateConfig) createConfig = nullptr;
    decltype(&MFXSetConfigFilterProperty) setConfig = nullptr;
    decltype(&MFXCreateSession) createSession = nullptr;
    decltype(&MFXClose) close = nullptr;
    decltype(&MFXVideoCORE_SetHandle) setHandle = nullptr;
    decltype(&MFXVideoCORE_GetHandle) getHandle = nullptr;
    decltype(&MFXVideoCORE_SyncOperation) syncOperation = nullptr;
    decltype(&MFXVideoENCODE_Query) encodeQuery = nullptr;
    decltype(&MFXVideoENCODE_Init) encodeInit = nullptr;
    decltype(&MFXVideoENCODE_EncodeFrameAsync) encodeFrame = nullptr;
    decltype(&MFXVideoENCODE_Close) encodeClose = nullptr;

    bool Load() {
        dll = LoadLibraryA("libvpl.dll");
        if (!dll) {
            return false;
        }
        load = reinterpret_cast<decltype(load)>(GetProcAddress(dll, "MFXLoad"));
        unload = reinterpret_cast<decltype(unload)>(GetProcAddress(dll, "MFXUnload"));
        createConfig = reinterpret_cast<decltype(createConfig)>(GetProcAddress(dll, "MFXCreateConfig"));
        setConfig = reinterpret_cast<decltype(setConfig)>(GetProcAddress(dll, "MFXSetConfigFilterProperty"));
        createSession = reinterpret_cast<decltype(createSession)>(GetProcAddress(dll, "MFXCreateSession"));
        close = reinterpret_cast<decltype(close)>(GetProcAddress(dll, "MFXClose"));
        setHandle = reinterpret_cast<decltype(setHandle)>(GetProcAddress(dll, "MFXVideoCORE_SetHandle"));
        getHandle = reinterpret_cast<decltype(getHandle)>(GetProcAddress(dll, "MFXVideoCORE_GetHandle"));
        syncOperation = reinterpret_cast<decltype(syncOperation)>(GetProcAddress(dll, "MFXVideoCORE_SyncOperation"));
        encodeQuery = reinterpret_cast<decltype(encodeQuery)>(GetProcAddress(dll, "MFXVideoENCODE_Query"));
        encodeInit = reinterpret_cast<decltype(encodeInit)>(GetProcAddress(dll, "MFXVideoENCODE_Init"));
        encodeFrame = reinterpret_cast<decltype(encodeFrame)>(GetProcAddress(dll, "MFXVideoENCODE_EncodeFrameAsync"));
        encodeClose = reinterpret_cast<decltype(encodeClose)>(GetProcAddress(dll, "MFXVideoENCODE_Close"));
        return load && unload && createConfig && setConfig && createSession && close && setHandle &&
               getHandle && syncOperation && encodeQuery && encodeInit && encodeFrame && encodeClose;
    }
    ~VplApi() {
        if (dll) {
            FreeLibrary(dll);
        }
    }
};

struct SysFramePool {
    mfxFrameAllocator allocator = {};
    std::vector<mfxFrameSurface1> surfaces;
    std::vector<std::vector<uint8_t>> buffers;
    std::vector<mfxMemId> mids;

    SysFramePool() {
        allocator.pthis = this;
        allocator.Alloc = &SysFramePool::Alloc;
        allocator.Lock = &SysFramePool::Lock;
        allocator.Unlock = &SysFramePool::Unlock;
        allocator.GetHDL = &SysFramePool::GetHDL;
        allocator.Free = &SysFramePool::Free;
    }

    static SysFramePool *Self(mfxHDL pthis) {
        return reinterpret_cast<SysFramePool *>(pthis);
    }

    static mfxStatus MFX_CDECL Alloc(mfxHDL pthis, mfxFrameAllocRequest *request, mfxFrameAllocResponse *response) {
        auto *self = Self(pthis);
        if (!self || !request || !response) {
            return MFX_ERR_NULL_PTR;
        }
        if ((request->Type & MFX_MEMTYPE_SYSTEM_MEMORY) == 0) {
            return MFX_ERR_UNSUPPORTED;
        }
        uint16_t count = request->NumFrameSuggested;
        if (count == 0) {
            count = request->NumFrameMin;
        }
        if (count == 0) {
            count = 1;
        }
        self->surfaces.assign(count, mfxFrameSurface1{});
        self->buffers.assign(count, {});
        self->mids.assign(count, nullptr);
        uint16_t pitch = request->Info.Width;
        if (pitch < request->Info.CropW) {
            pitch = request->Info.CropW;
        }
        size_t lumaSize = static_cast<size_t>(pitch) * request->Info.Height;
        size_t bufferSize = lumaSize + lumaSize / 2;
        for (uint16_t i = 0; i < count; ++i) {
            self->buffers[i].assign(bufferSize, 0);
            mfxFrameSurface1 &surface = self->surfaces[i];
            surface = {};
            surface.Info = request->Info;
            surface.Info.Width = pitch;
            surface.Data.Y = self->buffers[i].data();
            surface.Data.UV = self->buffers[i].data() + lumaSize;
            surface.Data.Pitch = pitch;
            surface.Data.MemId = &self->surfaces[i];
            self->mids[i] = &self->surfaces[i];
        }
        response->AllocId = request->AllocId;
        response->mids = self->mids.data();
        response->NumFrameActual = count;
        return MFX_ERR_NONE;
    }

    static mfxStatus MFX_CDECL Lock(mfxHDL, mfxMemId mid, mfxFrameData *ptr) {
        if (!mid || !ptr) {
            return MFX_ERR_NULL_PTR;
        }
        *ptr = reinterpret_cast<mfxFrameSurface1 *>(mid)->Data;
        return MFX_ERR_NONE;
    }

    static mfxStatus MFX_CDECL Unlock(mfxHDL, mfxMemId, mfxFrameData *) {
        return MFX_ERR_NONE;
    }

    static mfxStatus MFX_CDECL GetHDL(mfxHDL, mfxMemId, mfxHDL *) {
        return MFX_ERR_UNSUPPORTED;
    }

    static mfxStatus MFX_CDECL Free(mfxHDL pthis, mfxFrameAllocResponse *response) {
        auto *self = Self(pthis);
        if (!self) {
            return MFX_ERR_NULL_PTR;
        }
        self->surfaces.clear();
        self->buffers.clear();
        self->mids.clear();
        if (response) {
            response->mids = nullptr;
            response->NumFrameActual = 0;
        }
        return MFX_ERR_NONE;
    }
};

// Configure Intel Media SDK / oneVPL CBR rate control without overflowing the
// 16-bit TargetKbps / MaxKbps / BufferSizeInKB fields above 65,535 kbps.
void ConfigureRateControl(mfxInfoMFX &mfx, int bitrateKbps) {
    const uint32_t clamped = static_cast<uint32_t>(std::clamp(bitrateKbps, 500, 100000));
    const uint32_t multiplier = clamped > 65535u ? ((clamped + 65534u) / 65535u) : 1u;
    const uint32_t scaledKbps = std::clamp<uint32_t>(clamped / multiplier, 1u, 65535u);
    const uint32_t rawBufKB = std::min<uint32_t>(16000u, std::max<uint32_t>(256u, clamped / 4u));
    const uint32_t scaledBufKB = std::clamp<uint32_t>(rawBufKB / multiplier, 1u, 65535u);
    mfx.RateControlMethod = MFX_RATECONTROL_CBR;
    mfx.BRCParamMultiplier = static_cast<mfxU16>(multiplier);
    mfx.TargetKbps = static_cast<mfxU16>(scaledKbps);
    mfx.MaxKbps = static_cast<mfxU16>(scaledKbps);
    mfx.BufferSizeInKB = static_cast<mfxU16>(scaledBufKB);
}

mfxU32 BitstreamBufferCapacity(int bitrateKbps) {
    const size_t clamped = static_cast<size_t>(std::clamp(bitrateKbps, 500, 100000));
    const size_t bytes = std::clamp<size_t>(clamped * 250u, 2u * 1024u * 1024u, 16u * 1024u * 1024u);
    return static_cast<mfxU32>(bytes);
}

bool GrowBitstream(mfxBitstream &bitstream) {
    constexpr mfxU32 kMaxBitstreamBytes = 16u * 1024u * 1024u;
    if (bitstream.MaxLength >= kMaxBitstreamBytes) {
        return false;
    }
    const mfxU32 nextLen = std::min<mfxU32>(kMaxBitstreamBytes, std::max<mfxU32>(bitstream.MaxLength * 2u, 4u * 1024u * 1024u));
    auto *grown = static_cast<mfxU8 *>(calloc(nextLen, 1));
    if (!grown) {
        return false;
    }
    free(bitstream.Data);
    bitstream.Data = grown;
    bitstream.MaxLength = nextLen;
    bitstream.DataOffset = 0;
    bitstream.DataLength = 0;
    return true;
}

int ParseBitrateCommand(const std::string &line) {
    const size_t pos = line.find("bitrate ");
    if (pos == std::string::npos) {
        return 0;
    }
    const int value = atoi(line.c_str() + pos + 8);
    return value > 0 ? std::clamp(value, 500, 100000) : 0;
}

void EnableDpiAwareness() {
    HMODULE user32 = GetModuleHandleA("user32.dll");
    if (user32) {
        using SetDpiAwarenessContextFn = BOOL(WINAPI *)(HANDLE);
        auto setContext = reinterpret_cast<SetDpiAwarenessContextFn>(
            GetProcAddress(user32, "SetProcessDpiAwarenessContext"));
        if (setContext) {
            // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = (DPI_AWARENESS_CONTEXT)-4
            if (setContext(reinterpret_cast<HANDLE>(static_cast<intptr_t>(-4)))) {
                return;
            }
        }
    }
    SetProcessDPIAware();
}

void CopyNV12ToSurface(const std::vector<uint8_t> &nv12, int width, int height, mfxFrameSurface1 *surface) {
    const size_t pitch = surface->Data.Pitch > 0 ? static_cast<size_t>(surface->Data.Pitch) : static_cast<size_t>(width);
    const size_t rowBytes = static_cast<size_t>(width);
    const uint8_t *srcY = nv12.data();
    uint8_t *dstY = surface->Data.Y;
    for (int y = 0; y < height; ++y) {
        memcpy(dstY + static_cast<size_t>(y) * pitch, srcY + static_cast<size_t>(y) * rowBytes, rowBytes);
    }
    const uint8_t *srcUV = nv12.data() + rowBytes * static_cast<size_t>(height);
    uint8_t *dstUV = surface->Data.UV;
    const int uvHeight = height / 2;
    for (int y = 0; y < uvHeight; ++y) {
        memcpy(dstUV + static_cast<size_t>(y) * pitch, srcUV + static_cast<size_t>(y) * rowBytes, rowBytes);
    }
}

struct VplDirect {
    VplApi api;
    mfxLoader loader = nullptr;
    mfxSession session = nullptr;
    mfxMemoryInterface *memory = nullptr;
    mfxVideoParam params = {};
    mfxBitstream bitstream = {};
    bool ready = false;

    ~VplDirect() {
        if (bitstream.Data) {
            free(bitstream.Data);
        }
        if (session) {
            api.encodeClose(session);
        }
        if (loader) {
            api.unload(loader);
        }
    }

    bool Configure(const Options &options, ID3D11Device *device, std::string &error) {
        if (!api.Load()) {
            error = "libvpl.dll unavailable";
            return false;
        }
        loader = api.load();
        if (!loader) {
            error = "MFXLoad failed";
            return false;
        }
        auto addFilter = [&](const char *name, mfxU32 value) -> bool {
            mfxConfig config = api.createConfig(loader);
            if (!config) {
                return false;
            }
            mfxVariant variant = {};
            variant.Type = MFX_VARIANT_TYPE_U32;
            variant.Data.U32 = value;
            return api.setConfig(config, reinterpret_cast<const mfxU8 *>(name), variant) >= 0;
        };
        if (!addFilter("mfxImplDescription.Impl", MFX_IMPL_TYPE_HARDWARE) ||
            !addFilter("mfxImplDescription.mfxEncoderDescription.encoder.CodecID",
                       options.codec == "hevc" ? MFX_CODEC_HEVC : MFX_CODEC_AVC) ||
            !addFilter("mfxImplDescription.ApiVersion.Version", MFX_VERSION) ||
            !addFilter("mfxImplDescription.AccelerationMode", MFX_ACCEL_MODE_VIA_D3D11) ||
            !addFilter("mfxSurfaceTypesSupported.surftype.SurfaceType", MFX_SURFACE_TYPE_D3D11_TEX2D) ||
            !addFilter("mfxSurfaceTypesSupported.surftype.surfcomp.SurfaceComponent",
                       MFX_SURFACE_COMPONENT_ENCODE) ||
            !addFilter("mfxSurfaceTypesSupported.surftype.surfcomp.SurfaceFlags",
                       MFX_SURFACE_FLAG_IMPORT_SHARED)) {
            error = "VPL D3D11 surface filters unavailable";
            return false;
        }
        if (api.createSession(loader, 0, &session) < 0 || !session) {
            error = "MFXCreateSession failed";
            return false;
        }
        if (api.setHandle(session, MFX_HANDLE_D3D11_DEVICE, device) < 0) {
            error = "VPL SetHandle(D3D11) failed";
            return false;
        }
        params.IOPattern = MFX_IOPATTERN_IN_VIDEO_MEMORY;
        params.AsyncDepth = 1;
        params.mfx.CodecId = options.codec == "hevc" ? MFX_CODEC_HEVC : MFX_CODEC_AVC;
        params.mfx.CodecProfile = options.codec == "hevc" ? MFX_PROFILE_HEVC_MAIN : MFX_PROFILE_AVC_HIGH;
        params.mfx.TargetUsage = MFX_TARGETUSAGE_7;
        ConfigureRateControl(params.mfx, options.bitrateKbps);
        params.mfx.GopPicSize = options.fps * 5;
        params.mfx.GopRefDist = 1;
        params.mfx.NumRefFrame = 1;
        params.mfx.LowPower = MFX_CODINGOPTION_ON;
        params.mfx.FrameInfo.FourCC = MFX_FOURCC_NV12;
        params.mfx.FrameInfo.ChromaFormat = MFX_CHROMAFORMAT_YUV420;
        params.mfx.FrameInfo.FrameRateExtN = options.fps;
        params.mfx.FrameInfo.FrameRateExtD = 1;
        params.mfx.FrameInfo.Width = static_cast<uint16_t>((options.width + 15) & ~15);
        params.mfx.FrameInfo.Height = static_cast<uint16_t>((options.height + 15) & ~15);
        params.mfx.FrameInfo.CropW = static_cast<uint16_t>(options.width);
        params.mfx.FrameInfo.CropH = static_cast<uint16_t>(options.height);
        params.mfx.FrameInfo.PicStruct = MFX_PICSTRUCT_PROGRESSIVE;
        mfxStatus status = api.encodeQuery(session, &params, &params);
        if (status < 0 && status != MFX_WRN_INCOMPATIBLE_VIDEO_PARAM) {
            error = "VPL encode query failed";
            return false;
        }
        status = api.encodeInit(session, &params);
        if (status < 0) {
            error = "VPL encode init failed";
            return false;
        }
        if (api.getHandle(session, MFX_HANDLE_MEMORY_INTERFACE,
                          reinterpret_cast<mfxHDL *>(&memory)) < 0 ||
            !memory) {
            error = "VPL memory interface unavailable";
            return false;
        }
        bitstream.MaxLength = BitstreamBufferCapacity(options.bitrateKbps);
        bitstream.Data = static_cast<mfxU8 *>(calloc(bitstream.MaxLength, 1));
        if (!bitstream.Data) {
            error = "VPL bitstream allocation failed";
            return false;
        }
        ready = true;
        return true;
    }

    bool Encode(mfxFrameSurface1 *surface, mfxSyncPoint &sync, size_t &size) {
        bitstream.DataOffset = 0;
        bitstream.DataLength = 0;
        mfxStatus status = api.encodeFrame(session, nullptr, surface, &bitstream, &sync);
        if (status < 0 && status != MFX_ERR_MORE_DATA) {
            return false;
        }
        size = 0;
        return true;
    }

    bool Import(ID3D11Texture2D *texture, mfxFrameSurface1 **surface, std::string &error) {
        mfxSurfaceD3D11Tex2D external = {};
        external.SurfaceInterface.Header.SurfaceType = MFX_SURFACE_TYPE_D3D11_TEX2D;
        external.SurfaceInterface.Header.SurfaceFlags = MFX_SURFACE_FLAG_IMPORT_SHARED;
        external.SurfaceInterface.Header.StructSize = sizeof(external);
        external.texture2D = texture;
        mfxStatus status = memory->ImportFrameSurface(
            memory, MFX_SURFACE_COMPONENT_ENCODE, &external.SurfaceInterface.Header, surface);
        if (status < 0 || !*surface) {
            error = "ImportFrameSurface failed";
            return false;
        }
        return true;
    }
};

struct D3D11FramePool {
    ID3D11Device *device = nullptr;
    ID3D11Texture2D *firstTexture = nullptr;
    std::vector<ID3D11Texture2D *> textures;
    std::vector<bool> owned;
    std::vector<mfxHDLPair> pairs;
    std::vector<mfxFrameSurface1> surfaces;
    std::vector<mfxMemId> mids;
    mfxFrameAllocator allocator = {};

    D3D11FramePool() {
        allocator.pthis = this;
        allocator.Alloc = &D3D11FramePool::Alloc;
        allocator.Lock = &D3D11FramePool::Lock;
        allocator.Unlock = &D3D11FramePool::Unlock;
        allocator.GetHDL = &D3D11FramePool::GetHDL;
        allocator.Free = &D3D11FramePool::Free;
    }
    ~D3D11FramePool() {
        Release();
    }
    void Release() {
        for (size_t i = 0; i < textures.size(); ++i) {
            if (i < owned.size() && owned[i] && textures[i]) {
                textures[i]->Release();
            }
        }
        textures.clear();
        owned.clear();
        pairs.clear();
        surfaces.clear();
        mids.clear();
    }
    static D3D11FramePool *Self(mfxHDL pthis) {
        return reinterpret_cast<D3D11FramePool *>(pthis);
    }
    static mfxStatus MFX_CDECL Alloc(mfxHDL pthis, mfxFrameAllocRequest *request,
                                      mfxFrameAllocResponse *response) {
        auto *self = Self(pthis);
        if (!self || !request || !response || !self->device) {
            return MFX_ERR_NULL_PTR;
        }
        uint16_t count = request->NumFrameSuggested;
        if (count < request->NumFrameMin) {
            count = request->NumFrameMin;
        }
        if (count == 0) {
            count = 2;
        }
        self->Release();
        self->textures.resize(count, nullptr);
        self->owned.resize(count, false);
        self->pairs.resize(count);
        self->surfaces.resize(count);
        self->mids.resize(count);
        D3D11_TEXTURE2D_DESC desc = {};
        desc.Width = request->Info.Width;
        desc.Height = request->Info.Height;
        desc.MipLevels = 1;
        desc.ArraySize = 1;
        desc.Format = DXGI_FORMAT_NV12;
        desc.SampleDesc.Count = 1;
        desc.Usage = D3D11_USAGE_DEFAULT;
        desc.BindFlags = D3D11_BIND_DECODER | D3D11_BIND_VIDEO_ENCODER |
                         D3D11_BIND_SHADER_RESOURCE;
        desc.MiscFlags = D3D11_RESOURCE_MISC_SHARED;
        for (uint16_t i = 0; i < count; ++i) {
            if (i == 0 && self->firstTexture) {
                self->textures[i] = self->firstTexture;
            } else {
                HRESULT hr = self->device->CreateTexture2D(&desc, nullptr, &self->textures[i]);
                if (FAILED(hr) || !self->textures[i]) {
                    return MFX_ERR_MEMORY_ALLOC;
                }
                self->owned[i] = true;
            }
            self->pairs[i].first = self->textures[i];
            self->pairs[i].second = 0;
            self->surfaces[i] = {};
            self->surfaces[i].Info = request->Info;
            self->surfaces[i].Data.MemId = &self->pairs[i];
            self->mids[i] = &self->pairs[i];
        }
        response->AllocId = request->AllocId;
        response->mids = self->mids.data();
        response->NumFrameActual = count;
        return MFX_ERR_NONE;
    }
    static mfxStatus MFX_CDECL Lock(mfxHDL, mfxMemId, mfxFrameData *) {
        return MFX_ERR_UNSUPPORTED;
    }
    static mfxStatus MFX_CDECL Unlock(mfxHDL, mfxMemId, mfxFrameData *) {
        return MFX_ERR_NONE;
    }
    static mfxStatus MFX_CDECL GetHDL(mfxHDL, mfxMemId mid, mfxHDL *handle) {
        if (!handle || !mid) {
            return MFX_ERR_NULL_PTR;
        }
        auto *dst = reinterpret_cast<mfxHDLPair *>(handle);
        auto *src = reinterpret_cast<mfxHDLPair *>(mid);
        dst->first = src->first;
        dst->second = src->second;
        return MFX_ERR_NONE;
    }
    static mfxStatus MFX_CDECL Free(mfxHDL pthis, mfxFrameAllocResponse *response) {
        auto *self = Self(pthis);
        if (self) {
            self->Release();
        }
        if (response) {
            response->mids = nullptr;
            response->NumFrameActual = 0;
        }
        return MFX_ERR_NONE;
    }
};

struct MfxDirect {
    MfxApi api;
    mfxSession session = nullptr;
    mfxVideoParam params = {};
    mfxBitstream bitstream = {};
    D3D11FramePool pool;
    mfxFrameSurface1 surface = {};
    bool ready = false;

    ~MfxDirect() {
        if (bitstream.Data) {
            free(bitstream.Data);
        }
        if (session) {
            api.encodeClose(session);
            api.close(session);
        }
    }

    bool Configure(const Options &options, ID3D11Device *device, ID3D11Texture2D *texture,
                   std::string &error) {
        if (!api.Load()) {
            error = "legacy Media SDK unavailable";
            return false;
        }
        mfxVersion version = {{0, 1}};
        mfxStatus status = api.init(MFX_IMPL_HARDWARE_ANY | MFX_IMPL_VIA_D3D11, &version, &session);
        if (status < 0 || !session) {
            error = "MFXInit failed";
            return false;
        }
        status = api.setHandle(session, MFX_HANDLE_D3D11_DEVICE, device);
        if (status < 0) {
            error = "SetHandle(D3D11) failed";
            return false;
        }
        params.IOPattern = MFX_IOPATTERN_IN_VIDEO_MEMORY;
        params.AsyncDepth = 1;
        params.mfx.CodecId = options.codec == "hevc" ? MFX_CODEC_HEVC : MFX_CODEC_AVC;
        params.mfx.CodecProfile = options.codec == "hevc" ? MFX_PROFILE_HEVC_MAIN : MFX_PROFILE_AVC_HIGH;
        params.mfx.TargetUsage = MFX_TARGETUSAGE_7;
        ConfigureRateControl(params.mfx, options.bitrateKbps);
        params.mfx.GopPicSize = options.fps * 5;
        params.mfx.GopRefDist = 1;
        params.mfx.NumRefFrame = 1;
        params.mfx.FrameInfo.FourCC = MFX_FOURCC_NV12;
        params.mfx.FrameInfo.ChromaFormat = MFX_CHROMAFORMAT_YUV420;
        params.mfx.FrameInfo.FrameRateExtN = options.fps;
        params.mfx.FrameInfo.FrameRateExtD = 1;
        params.mfx.FrameInfo.Width = static_cast<uint16_t>((options.width + 15) & ~15);
        params.mfx.FrameInfo.Height = static_cast<uint16_t>((options.height + 15) & ~15);
        params.mfx.FrameInfo.CropW = static_cast<uint16_t>(options.width);
        params.mfx.FrameInfo.CropH = static_cast<uint16_t>(options.height);
        params.mfx.FrameInfo.PicStruct = MFX_PICSTRUCT_PROGRESSIVE;
        status = api.encodeQuery(session, &params, &params);
        if (status < 0 && status != MFX_WRN_INCOMPATIBLE_VIDEO_PARAM) {
            error = "encode query failed";
            return false;
        }
        mfxFrameAllocRequest request = {};
        status = api.queryIOSurf(session, &params, &request);
        if (status < 0) {
            error = "QueryIOSurf failed";
            return false;
        }
        pool.device = device;
        pool.firstTexture = texture;
        mfxFrameAllocResponse response = {};
        status = pool.Alloc(&pool, &request, &response);
        if (status < 0 || response.NumFrameActual == 0) {
            error = "D3D11 frame pool allocation failed";
            return false;
        }
        status = api.setFrameAllocator(session, &pool.allocator);
        if (status < 0) {
            error = "SetFrameAllocator failed";
            return false;
        }
        status = api.encodeInit(session, &params);
        if (status < 0 && params.mfx.CodecProfile != MFX_PROFILE_UNKNOWN) {
            params.mfx.CodecProfile = MFX_PROFILE_UNKNOWN;
            params.mfx.CodecLevel = MFX_LEVEL_UNKNOWN;
            (void)api.encodeQuery(session, &params, &params);
            status = api.encodeInit(session, &params);
        }
        if (status < 0) {
            error = "encode init failed (status=" + std::to_string(static_cast<int>(status)) + ")";
            return false;
        }
        surface = pool.surfaces[0];
        surface.Info = params.mfx.FrameInfo;
        bitstream.MaxLength = BitstreamBufferCapacity(options.bitrateKbps);
        bitstream.Data = static_cast<mfxU8 *>(calloc(bitstream.MaxLength, 1));
        if (!bitstream.Data) {
            error = "bitstream allocation failed";
            return false;
        }
        ready = true;
        return true;
    }

    bool UpdateBitrate(int bitrateKbps) {
        if (!ready || !api.encodeReset) {
            return false;
        }
        mfxVideoParam updated = params;
        ConfigureRateControl(updated.mfx, bitrateKbps);
        mfxStatus status = api.encodeReset(session, &updated);
        if (status >= MFX_ERR_NONE) {
            params = updated;
            fprintf(stderr, "anytty-screen-capture-windows: bitrate updated to %d kbps\n", bitrateKbps);
            return true;
        }
        fprintf(stderr, "anytty-screen-capture-windows: bitrate reset ignored status=%d\n", static_cast<int>(status));
        return false;
    }

    bool Encode(bool forceKeyframe, mfxSyncPoint &sync, size_t &size) {
        mfxEncodeCtrl control = {};
        mfxEncodeCtrl *controlPtr = nullptr;
        if (forceKeyframe) {
            control.FrameType = MFX_FRAMETYPE_I | MFX_FRAMETYPE_IDR;
            controlPtr = &control;
        }
        bitstream.DataOffset = 0;
        bitstream.DataLength = 0;
        mfxStatus status = api.encodeFrame(session, controlPtr, &surface, &bitstream, &sync);
        if (status == MFX_ERR_NOT_ENOUGH_BUFFER && GrowBitstream(bitstream)) {
            status = api.encodeFrame(session, controlPtr, &surface, &bitstream, &sync);
        }
        if (status < 0 && status != MFX_ERR_MORE_DATA) {
            return false;
        }
        size = 0;
        return true;
    }
};


// Minimal cursor PNG encoder. Cursor bitmaps are small (typically <= 64x64),
// so a stored-deflate PNG avoids pulling a full image codec into the helper.
uint32_t Crc32(const uint8_t *data, size_t size) {
    uint32_t crc = 0xffffffffu;
    for (size_t i = 0; i < size; ++i) {
        crc ^= data[i];
        for (int bit = 0; bit < 8; ++bit) {
            crc = (crc >> 1) ^ (0xedb88320u & (0u - (crc & 1u)));
        }
    }
    return crc ^ 0xffffffffu;
}

uint32_t Adler32(const uint8_t *data, size_t size) {
    uint32_t a = 1;
    uint32_t b = 0;
    for (size_t i = 0; i < size; ++i) {
        a = (a + data[i]) % 65521u;
        b = (b + a) % 65521u;
    }
    return (b << 16) | a;
}

void AppendBE32(std::vector<uint8_t> &out, uint32_t value) {
    out.push_back(static_cast<uint8_t>((value >> 24) & 0xff));
    out.push_back(static_cast<uint8_t>((value >> 16) & 0xff));
    out.push_back(static_cast<uint8_t>((value >> 8) & 0xff));
    out.push_back(static_cast<uint8_t>(value & 0xff));
}

void AppendPNGChunk(std::vector<uint8_t> &png, const char type[4],
                    const std::vector<uint8_t> &data) {
    AppendBE32(png, static_cast<uint32_t>(data.size()));
    const size_t typeOffset = png.size();
    png.insert(png.end(), type, type + 4);
    png.insert(png.end(), data.begin(), data.end());
    AppendBE32(png, Crc32(png.data() + typeOffset, 4 + data.size()));
}

std::vector<uint8_t> EncodeCursorPNG(int width, int height,
                                     const std::vector<uint8_t> &rgba) {
    std::vector<uint8_t> png = {0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a};
    std::vector<uint8_t> ihdr;
    AppendBE32(ihdr, static_cast<uint32_t>(width));
    AppendBE32(ihdr, static_cast<uint32_t>(height));
    ihdr.push_back(8);   // bit depth
    ihdr.push_back(6);   // RGBA
    ihdr.push_back(0);   // compression
    ihdr.push_back(0);   // filter
    ihdr.push_back(0);   // interlace
    AppendPNGChunk(png, "IHDR", ihdr);

    std::vector<uint8_t> raw;
    raw.reserve(static_cast<size_t>(height) * (1 + width * 4));
    for (int y = 0; y < height; ++y) {
        raw.push_back(0);  // filter: None
        const size_t row = static_cast<size_t>(y) * static_cast<size_t>(width) * 4;
        raw.insert(raw.end(), rgba.begin() + row, rgba.begin() + row + static_cast<size_t>(width) * 4);
    }

    std::vector<uint8_t> zlib = {0x78, 0x01};
    size_t offset = 0;
    while (offset < raw.size()) {
        const size_t chunk = std::min<size_t>(65535, raw.size() - offset);
        const bool final = offset + chunk >= raw.size();
        zlib.push_back(final ? 1 : 0);
        zlib.push_back(static_cast<uint8_t>(chunk & 0xff));
        zlib.push_back(static_cast<uint8_t>((chunk >> 8) & 0xff));
        const uint16_t inverse = static_cast<uint16_t>(~chunk);
        zlib.push_back(static_cast<uint8_t>(inverse & 0xff));
        zlib.push_back(static_cast<uint8_t>((inverse >> 8) & 0xff));
        zlib.insert(zlib.end(), raw.begin() + offset, raw.begin() + offset + chunk);
        offset += chunk;
    }
    AppendBE32(zlib, Adler32(raw.data(), raw.size()));
    AppendPNGChunk(png, "IDAT", zlib);
    AppendPNGChunk(png, "IEND", {});
    return png;
}

std::string Base64Encode(const std::vector<uint8_t> &data) {
    static const char alphabet[] =
        "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
    std::string out;
    out.reserve((data.size() + 2) / 3 * 4);
    for (size_t i = 0; i < data.size(); i += 3) {
        const uint32_t a = data[i];
        const uint32_t b = i + 1 < data.size() ? data[i + 1] : 0;
        const uint32_t c = i + 2 < data.size() ? data[i + 2] : 0;
        const uint32_t value = (a << 16) | (b << 8) | c;
        out.push_back(alphabet[(value >> 18) & 0x3f]);
        out.push_back(alphabet[(value >> 12) & 0x3f]);
        out.push_back(i + 1 < data.size() ? alphabet[(value >> 6) & 0x3f] : '=');
        out.push_back(i + 2 < data.size() ? alphabet[value & 0x3f] : '=');
    }
    return out;
}

struct Capture {
    IDXGIFactory1 *factory = nullptr;
    IDXGIAdapter1 *adapter = nullptr;
    IDXGIOutput1 *output = nullptr;
    ID3D11Device *device = nullptr;
    ID3D11DeviceContext *context = nullptr;
    IDXGIOutputDuplication *duplication = nullptr;
    ID3D11Texture2D *staging = nullptr;
    ID3D11VideoDevice *videoDevice = nullptr;
    ID3D11VideoContext *videoContext = nullptr;
    ID3D11VideoProcessorEnumerator *videoEnumerator = nullptr;
    ID3D11VideoProcessor *videoProcessor = nullptr;
    ID3D11Texture2D *nv12Texture = nullptr;
    ID3D11Texture2D *nv12EncoderTexture = nullptr;
    ID3D11VideoProcessorOutputView *videoOutputView = nullptr;
    ID3D11Texture2D *pyroTexture = nullptr;
    ID3D11Texture2D *pyroStaging = nullptr;
    ID3D11VideoProcessorOutputView *pyroOutputView = nullptr;
    bool pyroTextureShared = false;
    bool pyroStagingMapped = false;
    D3D11_MAPPED_SUBRESOURCE pyroMapped = {};
    int pyroWidth = 0;
    int pyroHeight = 0;
    int videoWidth = 0;
    int videoHeight = 0;
    DXGI_OUTPUT_DESC outputDesc = {};
    int outputWidth = 0;
    int outputHeight = 0;
    std::vector<uint8_t> pointerShape;
    DXGI_OUTDUPL_POINTER_SHAPE_INFO pointerInfo = {};
    bool pointerShapeValid = false;
    std::atomic<bool> drawHostCursor{true};
    uint64_t lastCursorStyleHash = 0;
    Clock::time_point lastCursorStyleAt = Clock::time_point::min();

    ~Capture() {
        if (pyroStagingMapped && context && pyroStaging) {
            context->Unmap(pyroStaging, 0);
            pyroStagingMapped = false;
        }
        if (pyroOutputView) pyroOutputView->Release();
        if (pyroStaging) pyroStaging->Release();
        if (pyroTexture) pyroTexture->Release();
        if (videoOutputView) videoOutputView->Release();
        if (nv12EncoderTexture) nv12EncoderTexture->Release();
        if (nv12Texture) nv12Texture->Release();
        if (videoProcessor) videoProcessor->Release();
        if (videoEnumerator) videoEnumerator->Release();
        if (videoContext) videoContext->Release();
        if (videoDevice) videoDevice->Release();
        if (duplication) duplication->Release();
        if (staging) staging->Release();
        if (context) context->Release();
        if (device) device->Release();
        if (output) output->Release();
        if (adapter) adapter->Release();
        if (factory) factory->Release();
    }

    bool Init(int displayID, std::string &error) {
        HRESULT hr = CreateDXGIFactory1(__uuidof(IDXGIFactory1), reinterpret_cast<void **>(&factory));
        if (FAILED(hr)) {
            error = "CreateDXGIFactory1 failed";
            return false;
        }
        // Prefer the Intel adapter. GameViewer installs a virtual display
        // adapter, so adapter 0 is not necessarily the desktop output.
        IDXGIAdapter1 *fallback = nullptr;
        for (UINT index = 0; factory->EnumAdapters1(index, &adapter) != DXGI_ERROR_NOT_FOUND; ++index) {
            DXGI_ADAPTER_DESC1 desc = {};
            adapter->GetDesc1(&desc);
            bool hasOutput = false;
            IDXGIOutput *candidate = nullptr;
            if (adapter->EnumOutputs(0, &candidate) == S_OK && candidate) {
                hasOutput = true;
                candidate->Release();
            }
            if (desc.VendorId == 0x8086 && hasOutput) {
                break;
            }
            if (hasOutput && !fallback) {
                fallback = adapter;
                adapter = nullptr;
            } else {
                adapter->Release();
                adapter = nullptr;
            }
        }
        if (!adapter) {
            adapter = fallback;
        } else if (fallback) {
            fallback->Release();
        }
        if (!adapter) {
            error = "no DXGI adapter with a desktop output";
            return false;
        }
        DXGI_ADAPTER_DESC1 adapterDesc = {};
        adapter->GetDesc1(&adapterDesc);
        IDXGIOutput *rawOutput = nullptr;
        UINT outputIndex = 0;
        if (displayID > 0) {
            outputIndex = static_cast<UINT>(displayID - 1);
        }
        hr = adapter->EnumOutputs(outputIndex, &rawOutput);
        if (FAILED(hr) || !rawOutput) {
            // Fall back to the first output when a stale display id arrives.
            if (outputIndex != 0) {
                hr = adapter->EnumOutputs(0, &rawOutput);
            }
        }
        if (FAILED(hr) || !rawOutput) {
            error = "no DXGI output";
            return false;
        }
        hr = rawOutput->QueryInterface(__uuidof(IDXGIOutput1), reinterpret_cast<void **>(&output));
        rawOutput->Release();
        if (FAILED(hr) || !output) {
            error = "IDXGIOutput1 is unavailable";
            return false;
        }
        output->GetDesc(&outputDesc);
        outputWidth = static_cast<int>(outputDesc.DesktopCoordinates.right - outputDesc.DesktopCoordinates.left);
        outputHeight = static_cast<int>(outputDesc.DesktopCoordinates.bottom - outputDesc.DesktopCoordinates.top);

        D3D_FEATURE_LEVEL levels[] = {D3D_FEATURE_LEVEL_11_0, D3D_FEATURE_LEVEL_10_1};
        D3D_FEATURE_LEVEL level = D3D_FEATURE_LEVEL_11_0;
        hr = D3D11CreateDevice(
            adapter,
            D3D_DRIVER_TYPE_UNKNOWN,
            nullptr,
            D3D11_CREATE_DEVICE_BGRA_SUPPORT | D3D11_CREATE_DEVICE_VIDEO_SUPPORT,
            levels,
            _countof(levels),
            D3D11_SDK_VERSION,
            &device,
            &level,
            &context);
        if (FAILED(hr) || !device) {
            error = "D3D11CreateDevice failed";
            return false;
        }
        ID3D10Multithread *multithread = nullptr;
        if (SUCCEEDED(context->QueryInterface(__uuidof(ID3D10Multithread), reinterpret_cast<void **>(&multithread))) &&
            multithread) {
            multithread->SetMultithreadProtected(TRUE);
            multithread->Release();
        }
        hr = output->DuplicateOutput(device, &duplication);
        if (FAILED(hr) || !duplication) {
            error = "DuplicateOutput failed";
            return false;
        }
        D3D11_TEXTURE2D_DESC stagingDesc = {};
        stagingDesc.Width = outputWidth;
        stagingDesc.Height = outputHeight;
        stagingDesc.MipLevels = 1;
        stagingDesc.ArraySize = 1;
        stagingDesc.Format = DXGI_FORMAT_B8G8R8A8_UNORM;
        stagingDesc.SampleDesc.Count = 1;
        stagingDesc.Usage = D3D11_USAGE_STAGING;
        stagingDesc.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
        hr = device->CreateTexture2D(&stagingDesc, nullptr, &staging);
        if (FAILED(hr)) {
            error = "staging texture creation failed";
            return false;
        }
        return true;
    }

    bool InitVideo(int width, int height, int fps, std::string &error) {
        videoWidth = width;
        videoHeight = height;
        HRESULT hr = device->QueryInterface(__uuidof(ID3D11VideoDevice), reinterpret_cast<void **>(&videoDevice));
        if (FAILED(hr) || !videoDevice) {
            error = "ID3D11VideoDevice unavailable";
            return false;
        }
        hr = context->QueryInterface(__uuidof(ID3D11VideoContext), reinterpret_cast<void **>(&videoContext));
        if (FAILED(hr) || !videoContext) {
            error = "ID3D11VideoContext unavailable";
            return false;
        }
        D3D11_VIDEO_PROCESSOR_CONTENT_DESC content = {};
        content.InputFrameFormat = D3D11_VIDEO_FRAME_FORMAT_PROGRESSIVE;
        content.InputWidth = outputWidth;
        content.InputHeight = outputHeight;
        content.OutputWidth = width;
        content.OutputHeight = height;
        content.Usage = D3D11_VIDEO_USAGE_PLAYBACK_NORMAL;
        content.InputFrameRate.Numerator = fps;
        content.InputFrameRate.Denominator = 1;
        content.OutputFrameRate.Numerator = fps;
        content.OutputFrameRate.Denominator = 1;
        hr = videoDevice->CreateVideoProcessorEnumerator(&content, &videoEnumerator);
        if (FAILED(hr) || !videoEnumerator) {
            error = "CreateVideoProcessorEnumerator failed";
            return false;
        }
        hr = videoDevice->CreateVideoProcessor(videoEnumerator, 0, &videoProcessor);
        if (FAILED(hr) || !videoProcessor) {
            error = "CreateVideoProcessor failed";
            return false;
        }
        // Allocate NV12 surfaces at 16-pixel-aligned dimensions to match
        // Intel Media SDK / oneVPL FrameInfo.Width/Height (CropW/CropH stay
        // at the exact videoWidth x videoHeight). Non-16-aligned resolutions
        // like 1920x1080 (1080 -> 1088) or 1366x768 otherwise mismatch the
        // encoder's expected surface geometry.
        const UINT alignedWidth = static_cast<UINT>((width + 15) & ~15);
        const UINT alignedHeight = static_cast<UINT>((height + 15) & ~15);
        D3D11_TEXTURE2D_DESC textureDesc = {};
        textureDesc.Width = alignedWidth;
        textureDesc.Height = alignedHeight;
        textureDesc.MipLevels = 1;
        textureDesc.ArraySize = 1;
        textureDesc.Format = DXGI_FORMAT_NV12;
        textureDesc.SampleDesc.Count = 1;
        textureDesc.Usage = D3D11_USAGE_DEFAULT;
        textureDesc.BindFlags = D3D11_BIND_RENDER_TARGET | D3D11_BIND_VIDEO_ENCODER |
                                D3D11_BIND_SHADER_RESOURCE;
        textureDesc.MiscFlags = D3D11_RESOURCE_MISC_SHARED;
        hr = device->CreateTexture2D(&textureDesc, nullptr, &nv12Texture);
        if (FAILED(hr) || !nv12Texture) {
            error = "NV12 output texture creation failed";
            return false;
        }
        textureDesc.BindFlags = D3D11_BIND_DECODER | D3D11_BIND_VIDEO_ENCODER |
                                D3D11_BIND_SHADER_RESOURCE;
        hr = device->CreateTexture2D(&textureDesc, nullptr, &nv12EncoderTexture);
        if (FAILED(hr) || !nv12EncoderTexture) {
            error = "NV12 encoder texture creation failed";
            return false;
        }
        D3D11_VIDEO_PROCESSOR_OUTPUT_VIEW_DESC outputDescView = {};
        outputDescView.ViewDimension = D3D11_VPOV_DIMENSION_TEXTURE2D;
        outputDescView.Texture2D.MipSlice = 0;
        hr = videoDevice->CreateVideoProcessorOutputView(
            nv12Texture, videoEnumerator, &outputDescView, &videoOutputView);
        if (FAILED(hr) || !videoOutputView) {
            error = "CreateVideoProcessorOutputView failed";
            return false;
        }
        return true;
    }

    // PyroWave's CPU input path needs exact-size NV12 frames. Converting the
    // captured BGRA frame with the D3D11 video processor keeps scaling and
    // color conversion on the GPU; only NV12 is read back to the CPU. The
    // previous fallback read back BGRA and converted it pixel by pixel.
    bool InitPyroVideo(int width, int height, std::string &error) {
        if (!videoDevice || !videoProcessor || !videoEnumerator) {
            error = "video processor unavailable";
            return false;
        }
        pyroWidth = width;
        pyroHeight = height;
        D3D11_TEXTURE2D_DESC textureDesc = {};
        textureDesc.Width = static_cast<UINT>(width);
        textureDesc.Height = static_cast<UINT>(height);
        textureDesc.MipLevels = 1;
        textureDesc.ArraySize = 1;
        textureDesc.Format = DXGI_FORMAT_NV12;
        textureDesc.SampleDesc.Count = 1;
        textureDesc.Usage = D3D11_USAGE_DEFAULT;
        textureDesc.BindFlags = D3D11_BIND_RENDER_TARGET | D3D11_BIND_SHADER_RESOURCE;
        textureDesc.MiscFlags = D3D11_RESOURCE_MISC_SHARED | D3D11_RESOURCE_MISC_SHARED_NTHANDLE;
        HRESULT hr = device->CreateTexture2D(&textureDesc, nullptr, &pyroTexture);
        if (SUCCEEDED(hr) && pyroTexture) {
            pyroTextureShared = true;
        } else {
            // Sharing is only needed for the optional direct-NV12 Vulkan
            // import. The R8 plane-split and CPU staging paths still work
            // with a plain texture.
            pyroTexture = nullptr;
            textureDesc.MiscFlags = 0;
            hr = device->CreateTexture2D(&textureDesc, nullptr, &pyroTexture);
            if (FAILED(hr) || !pyroTexture) {
                // Some drivers reject NV12 shader-resource textures but still
                // support video-processor output plus staging readback.
                pyroTexture = nullptr;
                textureDesc.BindFlags = D3D11_BIND_RENDER_TARGET;
                hr = device->CreateTexture2D(&textureDesc, nullptr, &pyroTexture);
                if (FAILED(hr) || !pyroTexture) {
                    error = "PyroWave NV12 output texture creation failed";
                    return false;
                }
            }
            pyroTextureShared = false;
        }
        D3D11_TEXTURE2D_DESC stagingDesc = textureDesc;
        stagingDesc.Usage = D3D11_USAGE_STAGING;
        stagingDesc.BindFlags = 0;
        stagingDesc.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
        stagingDesc.MiscFlags = 0;
        hr = device->CreateTexture2D(&stagingDesc, nullptr, &pyroStaging);
        if (FAILED(hr) || !pyroStaging) {
            error = "PyroWave NV12 staging texture creation failed";
            return false;
        }
        D3D11_VIDEO_PROCESSOR_OUTPUT_VIEW_DESC outputDescView = {};
        outputDescView.ViewDimension = D3D11_VPOV_DIMENSION_TEXTURE2D;
        outputDescView.Texture2D.MipSlice = 0;
        hr = videoDevice->CreateVideoProcessorOutputView(
            pyroTexture, videoEnumerator, &outputDescView, &pyroOutputView);
        if (FAILED(hr) || !pyroOutputView) {
            error = "PyroWave CreateVideoProcessorOutputView failed";
            return false;
        }
        return true;
    }

    HANDLE CreatePyroSharedHandle(std::string &error) {
        if (!pyroTexture || !pyroTextureShared) {
            error = "PyroWave NV12 texture is not shareable";
            return nullptr;
        }
        IDXGIResource1 *resource = nullptr;
        HRESULT hr = pyroTexture->QueryInterface(
            __uuidof(IDXGIResource1), reinterpret_cast<void **>(&resource));
        if (FAILED(hr) || !resource) {
            error = "PyroWave IDXGIResource1 unavailable";
            return nullptr;
        }
        HANDLE handle = nullptr;
        hr = resource->CreateSharedHandle(nullptr, GENERIC_ALL, nullptr, &handle);
        resource->Release();
        if (FAILED(hr) || !handle) {
            error = "PyroWave CreateSharedHandle failed";
            return nullptr;
        }
        return handle;
    }

    bool BlitToPyroNV12(ID3D11Texture2D *input, std::string &error) {
        if (!pyroOutputView) {
            error = "PyroWave output view unavailable";
            return false;
        }
        D3D11_VIDEO_PROCESSOR_INPUT_VIEW_DESC inputDesc = {};
        inputDesc.FourCC = 0;
        inputDesc.ViewDimension = D3D11_VPIV_DIMENSION_TEXTURE2D;
        inputDesc.Texture2D.MipSlice = 0;
        ID3D11VideoProcessorInputView *inputView = nullptr;
        HRESULT hr = videoDevice->CreateVideoProcessorInputView(
            input, videoEnumerator, &inputDesc, &inputView);
        if (FAILED(hr) || !inputView) {
            error = "PyroWave CreateVideoProcessorInputView failed";
            return false;
        }
        RECT sourceRect = {0, 0, outputWidth, outputHeight};
        RECT destRect = {0, 0, pyroWidth, pyroHeight};
        videoContext->VideoProcessorSetStreamFrameFormat(
            videoProcessor, 0, D3D11_VIDEO_FRAME_FORMAT_PROGRESSIVE);
        videoContext->VideoProcessorSetStreamSourceRect(videoProcessor, 0, TRUE, &sourceRect);
        videoContext->VideoProcessorSetStreamDestRect(videoProcessor, 0, TRUE, &destRect);
        // PyroWave's CPU input and the Android YUV shader are full-range
        // BT.601. Make the video processor produce the same space instead of
        // its default studio-range output.
        D3D11_VIDEO_PROCESSOR_COLOR_SPACE streamColor = {};
        streamColor.RGB_Range = 0;
        streamColor.YCbCr_Matrix = 0;
        streamColor.Nominal_Range = D3D11_VIDEO_PROCESSOR_NOMINAL_RANGE_0_255;
        videoContext->VideoProcessorSetStreamColorSpace(videoProcessor, 0, &streamColor);
        D3D11_VIDEO_PROCESSOR_COLOR_SPACE outputColor = {};
        outputColor.RGB_Range = 0;
        outputColor.YCbCr_Matrix = 0;
        outputColor.YCbCr_xvYCC = 0;
        outputColor.Nominal_Range = D3D11_VIDEO_PROCESSOR_NOMINAL_RANGE_0_255;
        videoContext->VideoProcessorSetOutputColorSpace(videoProcessor, &outputColor);
        D3D11_VIDEO_PROCESSOR_STREAM stream = {};
        stream.Enable = TRUE;
        stream.pInputSurface = inputView;
        hr = videoContext->VideoProcessorBlt(videoProcessor, pyroOutputView, 0, 1, &stream);
        inputView->Release();
        context->Flush();
        if (FAILED(hr)) {
            error = "PyroWave VideoProcessorBlt failed";
            return false;
        }
        return true;
    }

    // Capture one frame and convert it to NV12 on the GPU. When mapStaging is
    // true the NV12 texture is copied to a staging texture and mapped for the
    // CPU encode path; the GPU path leaves everything on the GPU.
    bool AcquirePyro(UINT timeoutMs, bool mapStaging,
                     DXGI_OUTDUPL_FRAME_INFO &frameInfo, std::string &error) {
        IDXGIResource *resource = nullptr;
        DXGI_OUTDUPL_FRAME_INFO info = {};
        HRESULT hr = duplication->AcquireNextFrame(timeoutMs, &info, &resource);
        if (hr == DXGI_ERROR_WAIT_TIMEOUT) {
            return false;
        }
        if (FAILED(hr)) {
            error = "AcquireNextFrame failed";
            return false;
        }
        ID3D11Texture2D *texture = nullptr;
        if (resource) {
            resource->QueryInterface(__uuidof(ID3D11Texture2D), reinterpret_cast<void **>(&texture));
            resource->Release();
        }
        if (!texture) {
            duplication->ReleaseFrame();
            error = "duplicated frame is not a D3D11 texture";
            return false;
        }
        RefreshPointerShape(info);
        if (!BlitToPyroNV12(texture, error)) {
            texture->Release();
            duplication->ReleaseFrame();
            return false;
        }
        texture->Release();
        duplication->ReleaseFrame();
        frameInfo = info;
        if (!mapStaging) {
            return true;
        }
        UnmapPyroNV12();
        context->CopyResource(pyroStaging, pyroTexture);
        context->Flush();
        return MapPyroNV12(error);
    }

    bool MapPyroNV12(std::string &error) {
        if (pyroStagingMapped) {
            return true;
        }
        if (!pyroStaging) {
            error = "PyroWave staging texture unavailable";
            return false;
        }
        D3D11_MAPPED_SUBRESOURCE mapped = {};
        HRESULT hr = context->Map(pyroStaging, 0, D3D11_MAP_READ, 0, &mapped);
        if (FAILED(hr)) {
            error = "PyroWave NV12 staging map failed";
            return false;
        }
        pyroMapped = mapped;
        pyroStagingMapped = true;
        return true;
    }

    void UnmapPyroNV12() {
        if (pyroStagingMapped) {
            context->Unmap(pyroStaging, 0);
            pyroStagingMapped = false;
            pyroMapped = {};
        }
    }

    bool WaitForGpu(std::string &error) {
        D3D11_QUERY_DESC queryDesc = {};
        queryDesc.Query = D3D11_QUERY_EVENT;
        ID3D11Query *query = nullptr;
        HRESULT hr = device->CreateQuery(&queryDesc, &query);
        if (FAILED(hr) || !query) {
            error = "D3D11 event query creation failed";
            return false;
        }
        context->End(query);
        context->Flush();
        HRESULT result = S_FALSE;
        while ((result = context->GetData(query, nullptr, 0, 0)) == S_FALSE) {
            Sleep(0);
        }
        query->Release();
        if (FAILED(result)) {
            error = "D3D11 event query wait failed";
            return false;
        }
        return true;
    }

    bool BlitToNV12(ID3D11Texture2D *input, std::string &error) {
        D3D11_VIDEO_PROCESSOR_INPUT_VIEW_DESC inputDesc = {};
        inputDesc.FourCC = 0;
        inputDesc.ViewDimension = D3D11_VPIV_DIMENSION_TEXTURE2D;
        inputDesc.Texture2D.MipSlice = 0;
        ID3D11VideoProcessorInputView *inputView = nullptr;
        HRESULT hr = videoDevice->CreateVideoProcessorInputView(
            input, videoEnumerator, &inputDesc, &inputView);
        if (FAILED(hr) || !inputView) {
            error = "CreateVideoProcessorInputView failed";
            return false;
        }
        RECT sourceRect = {0, 0, outputWidth, outputHeight};
        RECT destRect = {0, 0, videoWidth, videoHeight};
        videoContext->VideoProcessorSetStreamFrameFormat(
            videoProcessor, 0, D3D11_VIDEO_FRAME_FORMAT_PROGRESSIVE);
        videoContext->VideoProcessorSetStreamSourceRect(videoProcessor, 0, TRUE, &sourceRect);
        videoContext->VideoProcessorSetStreamDestRect(videoProcessor, 0, TRUE, &destRect);
        D3D11_VIDEO_PROCESSOR_STREAM stream = {};
        stream.Enable = TRUE;
        stream.pInputSurface = inputView;
        hr = videoContext->VideoProcessorBlt(videoProcessor, videoOutputView, 0, 1, &stream);
        inputView->Release();
        if (SUCCEEDED(hr)) {
            context->CopyResource(nv12EncoderTexture, nv12Texture);
        }
        context->Flush();
        if (FAILED(hr)) {
            error = "VideoProcessorBlt failed";
            return false;
        }
        return true;
    }

    void RefreshPointerShape(const DXGI_OUTDUPL_FRAME_INFO &frameInfo) {
        if (frameInfo.PointerShapeBufferSize == 0) {
            return;
        }
        pointerShape.resize(frameInfo.PointerShapeBufferSize);
        UINT required = 0;
        HRESULT hr = duplication->GetFramePointerShape(
            static_cast<UINT>(pointerShape.size()), pointerShape.data(), &required, &pointerInfo);
        if (hr == DXGI_ERROR_MORE_DATA) {
            pointerShape.resize(required);
            hr = duplication->GetFramePointerShape(
                static_cast<UINT>(pointerShape.size()), pointerShape.data(), &required, &pointerInfo);
        }
        pointerShapeValid = SUCCEEDED(hr);
        if (!pointerShapeValid) {
            pointerShape.clear();
        }
    }

    void DrawCursor(std::vector<uint8_t> &bgra, const DXGI_OUTDUPL_FRAME_INFO &frameInfo) const {
        if (!frameInfo.PointerPosition.Visible || !pointerShapeValid || pointerShape.empty()) {
            return;
        }
        const int originX = static_cast<int>(outputDesc.DesktopCoordinates.left);
        const int originY = static_cast<int>(outputDesc.DesktopCoordinates.top);
        int dstX = static_cast<int>(frameInfo.PointerPosition.Position.x) - originX;
        int dstY = static_cast<int>(frameInfo.PointerPosition.Position.y) - originY;
        const int shapeWidth = static_cast<int>(pointerInfo.Width);
        const int shapeHeight = static_cast<int>(pointerInfo.Height);
        if (shapeWidth <= 0 || shapeHeight <= 0) {
            return;
        }
        const int dstPitch = outputWidth * 4;
        auto blend = [&](int x, int y, int r, int g, int b, int a) {
            if (x < 0 || y < 0 || x >= outputWidth || y >= outputHeight || a <= 0) {
                return;
            }
            uint8_t *p = bgra.data() + static_cast<size_t>(y) * dstPitch + static_cast<size_t>(x) * 4;
            const int ia = 255 - a;
            p[0] = static_cast<uint8_t>((b * a + p[0] * ia) / 255);
            p[1] = static_cast<uint8_t>((g * a + p[1] * ia) / 255);
            p[2] = static_cast<uint8_t>((r * a + p[2] * ia) / 255);
            p[3] = 255;
        };
        if (pointerInfo.Type == DXGI_OUTDUPL_POINTER_SHAPE_TYPE_COLOR ||
            pointerInfo.Type == DXGI_OUTDUPL_POINTER_SHAPE_TYPE_MASKED_COLOR) {
            const int pitch = static_cast<int>(pointerInfo.Pitch);
            for (int y = 0; y < shapeHeight; ++y) {
                const uint8_t *row = pointerShape.data() + static_cast<size_t>(y) * pitch;
                for (int x = 0; x < shapeWidth; ++x) {
                    const uint8_t *p = row + static_cast<size_t>(x) * 4;
                    int alpha = p[3];
                    if (pointerInfo.Type == DXGI_OUTDUPL_POINTER_SHAPE_TYPE_MASKED_COLOR) {
                        alpha = p[3] == 0 ? 0 : 255;
                    }
                    blend(dstX + x, dstY + y, p[2], p[1], p[0], alpha);
                }
            }
            return;
        }
        if (pointerInfo.Type == DXGI_OUTDUPL_POINTER_SHAPE_TYPE_MONOCHROME) {
            const int maskHeight = shapeHeight / 2;
            const int pitch = static_cast<int>(pointerInfo.Pitch);
            for (int y = 0; y < maskHeight; ++y) {
                const uint8_t *andRow = pointerShape.data() + static_cast<size_t>(y) * pitch;
                const uint8_t *xorRow = pointerShape.data() + static_cast<size_t>(y + maskHeight) * pitch;
                for (int x = 0; x < shapeWidth; ++x) {
                    const int byte = x / 8;
                    const int bit = 7 - (x % 8);
                    const bool andBit = (andRow[byte] >> bit) & 1;
                    const bool xorBit = (xorRow[byte] >> bit) & 1;
                    if (andBit && !xorBit) {
                        continue;
                    }
                    const int px = dstX + x;
                    const int py = dstY + y;
                    if (px < 0 || py < 0 || px >= outputWidth || py >= outputHeight) {
                        continue;
                    }
                    uint8_t *p = bgra.data() + static_cast<size_t>(py) * dstPitch + static_cast<size_t>(px) * 4;
                    if (andBit && xorBit) {
                        p[0] = static_cast<uint8_t>(255 - p[0]);
                        p[1] = static_cast<uint8_t>(255 - p[1]);
                        p[2] = static_cast<uint8_t>(255 - p[2]);
                    } else {
                        const uint8_t value = xorBit ? 255 : 0;
                        p[0] = value;
                        p[1] = value;
                        p[2] = value;
                    }
                    p[3] = 255;
                }
            }
        }
    }

    std::vector<uint8_t> CursorRGBA() const {
        const int width = static_cast<int>(pointerInfo.Width);
        const int sourceHeight = static_cast<int>(pointerInfo.Height);
        const int height = pointerInfo.Type == DXGI_OUTDUPL_POINTER_SHAPE_TYPE_MONOCHROME
            ? sourceHeight / 2
            : sourceHeight;
        std::vector<uint8_t> rgba(static_cast<size_t>(width) * height * 4, 0);
        if (width <= 0 || height <= 0) return rgba;
        const int pitch = static_cast<int>(pointerInfo.Pitch);
        if (pointerInfo.Type == DXGI_OUTDUPL_POINTER_SHAPE_TYPE_COLOR ||
            pointerInfo.Type == DXGI_OUTDUPL_POINTER_SHAPE_TYPE_MASKED_COLOR) {
            for (int y = 0; y < height; ++y) {
                const uint8_t *row = pointerShape.data() + static_cast<size_t>(y) * pitch;
                for (int x = 0; x < width; ++x) {
                    const uint8_t *p = row + static_cast<size_t>(x) * 4;
                    uint8_t alpha = p[3];
                    if (pointerInfo.Type == DXGI_OUTDUPL_POINTER_SHAPE_TYPE_MASKED_COLOR) {
                        alpha = p[3] == 0 ? 0 : 255;
                    }
                    uint8_t *out = rgba.data() + (static_cast<size_t>(y) * width + x) * 4;
                    out[0] = p[2];
                    out[1] = p[1];
                    out[2] = p[0];
                    out[3] = alpha;
                }
            }
            return rgba;
        }
        if (pointerInfo.Type == DXGI_OUTDUPL_POINTER_SHAPE_TYPE_MONOCHROME) {
            const int maskHeight = sourceHeight / 2;
            for (int y = 0; y < maskHeight; ++y) {
                const uint8_t *andRow = pointerShape.data() + static_cast<size_t>(y) * pitch;
                const uint8_t *xorRow = pointerShape.data() + static_cast<size_t>(y + maskHeight) * pitch;
                for (int x = 0; x < width; ++x) {
                    const int byte = x / 8;
                    const int bit = 7 - (x % 8);
                    const bool andBit = (andRow[byte] >> bit) & 1;
                    const bool xorBit = (xorRow[byte] >> bit) & 1;
                    uint8_t *out = rgba.data() + (static_cast<size_t>(y) * width + x) * 4;
                    if (andBit && !xorBit) {
                        out[3] = 0;
                        continue;
                    }
                    const uint8_t value = xorBit ? 255 : 0;
                    out[0] = value;
                    out[1] = value;
                    out[2] = value;
                    out[3] = 255;
                }
            }
        }
        return rgba;
    }

    bool MaybeSendCursorStyle(const DXGI_OUTDUPL_FRAME_INFO &frameInfo) {
        (void)frameInfo;
        if (!gFramedOutput || !pointerShapeValid || pointerShape.empty() ||
            pointerInfo.Width == 0 || pointerInfo.Height == 0) {
            return false;
        }
        const auto now = Clock::now();
        const auto rgba = CursorRGBA();
        uint64_t hash = 1469598103934665603ull;
        for (uint8_t value : rgba) {
            hash = (hash ^ value) * 1099511628211ull;
        }
        hash ^= static_cast<uint64_t>(pointerInfo.Width) << 32;
        hash ^= static_cast<uint64_t>(pointerInfo.Height);
        hash ^= static_cast<uint64_t>(pointerInfo.HotSpot.x + 10000) << 16;
        hash ^= static_cast<uint64_t>(pointerInfo.HotSpot.y + 10000);
        if (hash == lastCursorStyleHash &&
            std::chrono::duration_cast<std::chrono::seconds>(now - lastCursorStyleAt).count() < 3) {
            return false;
        }
        const int cursorHeight = pointerInfo.Type == DXGI_OUTDUPL_POINTER_SHAPE_TYPE_MONOCHROME
            ? static_cast<int>(pointerInfo.Height) / 2
            : static_cast<int>(pointerInfo.Height);
        const auto png = EncodeCursorPNG(static_cast<int>(pointerInfo.Width),
                                          cursorHeight, rgba);
        if (png.empty()) return false;
        const std::string image = Base64Encode(png);
        std::string json = "{\"type\":\"cursorStyle\",\"width\":" +
            std::to_string(pointerInfo.Width) + ",\"height\":" +
            std::to_string(cursorHeight) + ",\"hotspotX\":" +
            std::to_string(pointerInfo.HotSpot.x) + ",\"hotspotY\":" +
            std::to_string(pointerInfo.HotSpot.y) + ",\"desktopWidth\":" +
            std::to_string(outputWidth) + ",\"desktopHeight\":" +
            std::to_string(outputHeight) + ",\"image\":\"" + image + "\"}";
        const std::string payload = "ATCU" + json;
        uint8_t header[4] = {
            static_cast<uint8_t>((payload.size() >> 24) & 0xff),
            static_cast<uint8_t>((payload.size() >> 16) & 0xff),
            static_cast<uint8_t>((payload.size() >> 8) & 0xff),
            static_cast<uint8_t>(payload.size() & 0xff),
        };
        if (fwrite(header, 1, 4, stdout) != 4 ||
            fwrite(payload.data(), 1, payload.size(), stdout) != payload.size()) {
            return false;
        }
        fflush(stdout);
        lastCursorStyleHash = hash;
        lastCursorStyleAt = now;
        fprintf(stderr, "anytty-screen-capture-windows: cursor style %ux%u hotspot=%ld,%ld png=%zu\n",
                pointerInfo.Width, pointerInfo.Height,
                static_cast<long>(pointerInfo.HotSpot.x),
                static_cast<long>(pointerInfo.HotSpot.y), png.size());
        return true;
    }

    bool Acquire(std::vector<uint8_t> &bgra, UINT timeoutMs, bool gpu, bool &gpuFrame,
                 DXGI_OUTDUPL_FRAME_INFO &frameInfo, std::string &error) {
        gpuFrame = false;
        IDXGIResource *resource = nullptr;
        DXGI_OUTDUPL_FRAME_INFO info = {};
        HRESULT hr = duplication->AcquireNextFrame(timeoutMs, &info, &resource);
        if (hr == DXGI_ERROR_WAIT_TIMEOUT) {
            return false;
        }
        if (FAILED(hr)) {
            error = "AcquireNextFrame failed";
            return false;
        }
        ID3D11Texture2D *texture = nullptr;
        if (resource) {
            resource->QueryInterface(__uuidof(ID3D11Texture2D), reinterpret_cast<void **>(&texture));
            resource->Release();
        }
        if (!texture) {
            duplication->ReleaseFrame();
            error = "duplicated frame is not a D3D11 texture";
            return false;
        }
        RefreshPointerShape(info);
        if (gpu && BlitToNV12(texture, error)) {
            texture->Release();
            duplication->ReleaseFrame();
            frameInfo = info;
            gpuFrame = true;
            return true;
        }
        error.clear();
        context->CopyResource(staging, texture);
        texture->Release();
        duplication->ReleaseFrame();
        D3D11_MAPPED_SUBRESOURCE mapped = {};
        hr = context->Map(staging, 0, D3D11_MAP_READ, 0, &mapped);
        if (FAILED(hr)) {
            error = "staging map failed";
            return false;
        }
        const int srcWidth = outputWidth;
        const int srcHeight = outputHeight;
        bgra.resize(static_cast<size_t>(srcWidth) * srcHeight * 4);
        const uint32_t pitch = static_cast<uint32_t>(srcWidth * 4);
        const auto *src = static_cast<const uint8_t *>(mapped.pData);
        for (int y = 0; y < srcHeight; ++y) {
            memcpy(bgra.data() + static_cast<size_t>(y) * pitch,
                   src + static_cast<size_t>(y) * mapped.RowPitch,
                   static_cast<size_t>(srcWidth) * 4);
        }
        context->Unmap(staging, 0);
        frameInfo = info;
        if (drawHostCursor.load()) {
            DrawCursor(bgra, frameInfo);
        }
        return true;
    }
};

bool ParseArgs(int argc, char **argv, Options &options, std::string &error) {
    for (int i = 1; i < argc; ++i) {
        std::string arg = argv[i];
        auto value = [&](const char *name) -> const char * {
            if (arg == name && i + 1 < argc) {
                return argv[++i];
            }
            return nullptr;
        };
        if (const char *v = value("-width")) {
            options.width = atoi(v);
        } else if (const char *v = value("-height")) {
            options.height = atoi(v);
        } else if (const char *v = value("-fps")) {
            options.fps = atoi(v);
        } else if (const char *v = value("-bitrate")) {
            options.bitrateKbps = atoi(v);
        } else if (const char *v = value("-codec")) {
            options.codec = v;
        } else if (const char *v = value("-display-id")) {
            options.displayID = atoi(v);
        } else if (const char *v = value("-duration")) {
            options.durationSeconds = atoi(v);
        } else if (arg == "-framed") {
            options.framed = true;
        } else if (arg == "-legacy") {
            options.forceLegacy = true;
        } else if (arg == "-pyro-bgra") {
            options.pyroBgra = true;
        } else if (arg == "-pyro-cpu") {
            options.pyroCpu = true;
        } else if (arg == "-pyro-direct-nv12") {
            options.pyroDirectNv12 = true;
        } else if (arg == "-audio") {
            // Video-only helper for now.
        } else {
            error = "unknown argument: " + arg;
            return false;
        }
    }
    if (options.width <= 0 || options.height <= 0 || options.fps <= 0 || options.bitrateKbps <= 0) {
        error = "width, height, fps and bitrate must be positive";
        return false;
    }
    options.width = std::max(2, options.width & ~1);
    options.height = std::max(2, options.height & ~1);
    if (options.codec == "pyrowave" || options.codec == "pyro") {
        options.codec = "pyrowave";
    } else {
        options.codec = options.codec == "hevc" || options.codec == "h265" ? "hevc" : "h264";
        if (options.codec != "hevc" && options.codec != "h264") {
            error = "unsupported codec";
            return false;
        }
    }
    return true;
}

void ConvertBGRAtoNV12(const std::vector<uint8_t> &bgra, int srcWidth, int srcHeight, uint32_t srcPitch,
                       std::vector<uint8_t> &nv12, int dstWidth, int dstHeight) {
    nv12.resize(static_cast<size_t>(dstWidth) * dstHeight * 3 / 2);
    uint8_t *yPlane = nv12.data();
    uint8_t *uvPlane = yPlane + static_cast<size_t>(dstWidth) * dstHeight;
    std::vector<int> xMap(static_cast<size_t>(dstWidth));
    for (int x = 0; x < dstWidth; ++x) {
        xMap[x] = std::min(srcWidth - 1, x * srcWidth / dstWidth);
    }
    for (int y = 0; y < dstHeight; ++y) {
        const int sy = std::min(srcHeight - 1, y * srcHeight / dstHeight);
        const uint8_t *row = bgra.data() + static_cast<size_t>(sy) * srcPitch;
        uint8_t *dstY = yPlane + static_cast<size_t>(y) * dstWidth;
        uint8_t *dstUV = uvPlane + static_cast<size_t>(y / 2) * (dstWidth & ~1);
        for (int x = 0; x < dstWidth; ++x) {
            const uint8_t *p = row + static_cast<size_t>(xMap[x]) * 4;
            const int b = p[0];
            const int g = p[1];
            const int r = p[2];
            // PyroWave's CPU input is full-range YCbCr. Keep this in the
            // same full-range BT.601 space as the Android decoder; the old
            // limited-range conversion produced washed-out and shifted colors.
            dstY[x] = static_cast<uint8_t>((77 * r + 150 * g + 29 * b + 128) >> 8);
            if ((x & 1) == 0) {
                int u = ((-43 * r - 85 * g + 128 * b + 128) >> 8) + 128;
                int v = ((128 * r - 107 * g - 21 * b + 128) >> 8) + 128;
                dstUV[x] = static_cast<uint8_t>(u < 0 ? 0 : (u > 255 ? 255 : u));
                dstUV[x + 1] = static_cast<uint8_t>(v < 0 ? 0 : (v > 255 ? 255 : v));
            }
        }
    }
}




struct GpuCapabilities {
    VkPhysicalDeviceType deviceType = VK_PHYSICAL_DEVICE_TYPE_OTHER;
    uint32_t vendorId = 0;
    uint32_t driverVersion = 0;
    char deviceName[256] = {};
    char driverName[256] = {};
    bool nv12D3D11Import = false;
    bool r8D3D11Import = false;
    bool bgraD3D11Import = false;
    bool nv12D3D12Import = false;
    bool d3d11Fence = false;
    bool d3d12FenceSemaphore = false;
    bool opaqueWin32Semaphore = false;
};

struct VulkanFunctions {
    HMODULE loader = nullptr;
    PFN_vkGetInstanceProcAddr getInstanceProcAddr = nullptr;
    PFN_vkGetDeviceProcAddr getDeviceProcAddr = nullptr;
    PFN_vkGetPhysicalDeviceImageFormatProperties2 getImageFormatProperties2 = nullptr;
    PFN_vkGetPhysicalDeviceExternalSemaphoreProperties getExternalSemaphoreProperties = nullptr;
    PFN_vkEnumerateDeviceExtensionProperties enumerateDeviceExtensions = nullptr;
    VkInstance instance = nullptr;
    VkPhysicalDevice physical = nullptr;
    VkDevice device = nullptr;
};

bool LoadVulkanFunctions(pyrowave_device pyroDevice, VulkanFunctions &vk) {
    pyrowave_device_get_vk_device_handles(
        pyroDevice, &vk.instance, &vk.physical, &vk.device);
    if (!vk.instance || !vk.physical || !vk.device) {
        return false;
    }
    vk.loader = GetModuleHandleA("vulkan-1.dll");
    if (!vk.loader) {
        vk.loader = LoadLibraryA("vulkan-1.dll");
    }
    if (!vk.loader) {
        return false;
    }
    vk.getInstanceProcAddr = reinterpret_cast<PFN_vkGetInstanceProcAddr>(
        GetProcAddress(vk.loader, "vkGetInstanceProcAddr"));
    if (!vk.getInstanceProcAddr) {
        return false;
    }
    vk.getDeviceProcAddr = reinterpret_cast<PFN_vkGetDeviceProcAddr>(
        vk.getInstanceProcAddr(vk.instance, "vkGetDeviceProcAddr"));
    vk.getImageFormatProperties2 =
        reinterpret_cast<PFN_vkGetPhysicalDeviceImageFormatProperties2>(
            vk.getInstanceProcAddr(vk.instance, "vkGetPhysicalDeviceImageFormatProperties2"));
    vk.getExternalSemaphoreProperties =
        reinterpret_cast<PFN_vkGetPhysicalDeviceExternalSemaphoreProperties>(
            vk.getInstanceProcAddr(vk.instance, "vkGetPhysicalDeviceExternalSemaphoreProperties"));
    vk.enumerateDeviceExtensions = reinterpret_cast<PFN_vkEnumerateDeviceExtensionProperties>(
        vk.getInstanceProcAddr(vk.instance, "vkEnumerateDeviceExtensionProperties"));
    return vk.getImageFormatProperties2 != nullptr;
}

VkExternalMemoryFeatureFlags QueryExternalMemoryFeatures(
    const VulkanFunctions &vk, VkFormat format, VkImageUsageFlags usage,
    VkImageCreateFlags flags, VkExternalMemoryHandleTypeFlagBits handleType,
    VkExternalMemoryProperties *outProperties = nullptr) {
    if (!vk.getImageFormatProperties2) {
        return 0;
    }
    VkPhysicalDeviceExternalImageFormatInfo externalInfo = {};
    externalInfo.sType = VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_EXTERNAL_IMAGE_FORMAT_INFO;
    externalInfo.handleType = handleType;
    VkPhysicalDeviceImageFormatInfo2 formatInfo = {};
    formatInfo.sType = VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_IMAGE_FORMAT_INFO_2;
    formatInfo.format = format;
    formatInfo.type = VK_IMAGE_TYPE_2D;
    formatInfo.tiling = VK_IMAGE_TILING_OPTIMAL;
    formatInfo.usage = usage;
    formatInfo.flags = flags;
    formatInfo.pNext = &externalInfo;
    VkExternalImageFormatProperties externalProps = {};
    externalProps.sType = VK_STRUCTURE_TYPE_EXTERNAL_IMAGE_FORMAT_PROPERTIES;
    VkImageFormatProperties2 formatProps = {};
    formatProps.sType = VK_STRUCTURE_TYPE_IMAGE_FORMAT_PROPERTIES_2;
    formatProps.pNext = &externalProps;
    if (vk.getImageFormatProperties2(vk.physical, &formatInfo, &formatProps) != VK_SUCCESS) {
        return 0;
    }
    if (outProperties) {
        *outProperties = externalProps.externalMemoryProperties;
    }
    return externalProps.externalMemoryProperties.externalMemoryFeatures;
}

VkExternalSemaphoreFeatureFlags QueryExternalSemaphoreFeatures(
    const VulkanFunctions &vk, VkExternalSemaphoreHandleTypeFlagBits handleType,
    VkSemaphoreType semaphoreType, bool withTimelineTypeInfo) {
    if (!vk.getExternalSemaphoreProperties) {
        return 0;
    }
    VkSemaphoreTypeCreateInfo typeInfo = {};
    typeInfo.sType = VK_STRUCTURE_TYPE_SEMAPHORE_TYPE_CREATE_INFO;
    typeInfo.semaphoreType = semaphoreType;
    typeInfo.initialValue = 0;
    VkPhysicalDeviceExternalSemaphoreInfo info = {};
    info.sType = VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_EXTERNAL_SEMAPHORE_INFO;
    info.handleType = handleType;
    if (withTimelineTypeInfo) {
        info.pNext = &typeInfo;
    }
    VkExternalSemaphoreProperties props = {};
    props.sType = VK_STRUCTURE_TYPE_EXTERNAL_SEMAPHORE_PROPERTIES;
    vk.getExternalSemaphoreProperties(vk.physical, &info, &props);
    return props.externalSemaphoreFeatures;
}

bool DetectD3D11SharedFenceSupport(ID3D11Device *d3dDevice) {
    ID3D11Device5 *device5 = nullptr;
    if (FAILED(d3dDevice->QueryInterface(
            __uuidof(ID3D11Device5), reinterpret_cast<void **>(&device5))) || !device5) {
        return false;
    }
    ID3D11Fence *fence = nullptr;
    const HRESULT hr = device5->CreateFence(
        0, D3D11_FENCE_FLAG_SHARED, __uuidof(ID3D11Fence),
        reinterpret_cast<void **>(&fence));
    const bool created = SUCCEEDED(hr) && fence != nullptr;
    if (fence) {
        fence->Release();
    }
    device5->Release();
    return created;
}

GpuCapabilities DetectGpuCapabilities(pyrowave_device pyroDevice, ID3D11Device *d3dDevice) {
    GpuCapabilities caps;
    VulkanFunctions vk;
    if (!LoadVulkanFunctions(pyroDevice, vk)) {
        fprintf(stderr,
                "anytty-screen-capture-windows: GPU capability probe could not load Vulkan functions\n");
        return caps;
    }
    auto getProps = reinterpret_cast<PFN_vkGetPhysicalDeviceProperties>(
        vk.getInstanceProcAddr(vk.instance, "vkGetPhysicalDeviceProperties"));
    auto getProps2 = reinterpret_cast<PFN_vkGetPhysicalDeviceProperties2>(
        vk.getInstanceProcAddr(vk.instance, "vkGetPhysicalDeviceProperties2"));
    if (getProps) {
        VkPhysicalDeviceProperties props = {};
        getProps(vk.physical, &props);
        caps.deviceType = props.deviceType;
        caps.vendorId = props.vendorID;
        caps.driverVersion = props.driverVersion;
        snprintf(caps.deviceName, sizeof(caps.deviceName), "%s", props.deviceName);
        snprintf(caps.driverName, sizeof(caps.driverName), "%s", "Vulkan");
    }
    if (getProps2) {
        VkPhysicalDeviceDriverProperties driverProps = {};
        driverProps.sType = VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_DRIVER_PROPERTIES;
        VkPhysicalDeviceProperties2 props2 = {};
        props2.sType = VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_PROPERTIES_2;
        props2.pNext = &driverProps;
        getProps2(vk.physical, &props2);
        snprintf(caps.driverName, sizeof(caps.driverName), "%s", driverProps.driverName);
    }

    // PyroWave only samples the planes. Requesting the minimum usage makes
    // the import capability check match the actual encoder path (and avoids
    // Intel's NV12 transfer-usage crash).
    const VkImageUsageFlags planeUsage = VK_IMAGE_USAGE_SAMPLED_BIT;
    const VkImageUsageFlags colorUsage = VK_IMAGE_USAGE_SAMPLED_BIT |
                                         VK_IMAGE_USAGE_TRANSFER_SRC_BIT |
                                         VK_IMAGE_USAGE_TRANSFER_DST_BIT;
    caps.nv12D3D11Import =
        (QueryExternalMemoryFeatures(vk, VK_FORMAT_G8_B8R8_2PLANE_420_UNORM,
                                     planeUsage, VK_IMAGE_CREATE_MUTABLE_FORMAT_BIT,
                                     VK_EXTERNAL_MEMORY_HANDLE_TYPE_D3D11_TEXTURE_BIT) &
         VK_EXTERNAL_MEMORY_FEATURE_IMPORTABLE_BIT) != 0;
    caps.r8D3D11Import =
        (QueryExternalMemoryFeatures(vk, VK_FORMAT_R8_UNORM, planeUsage, 0,
                                     VK_EXTERNAL_MEMORY_HANDLE_TYPE_D3D11_TEXTURE_BIT) &
         VK_EXTERNAL_MEMORY_FEATURE_IMPORTABLE_BIT) != 0;
    caps.bgraD3D11Import =
        (QueryExternalMemoryFeatures(vk, VK_FORMAT_B8G8R8A8_UNORM, colorUsage, 0,
                                     VK_EXTERNAL_MEMORY_HANDLE_TYPE_D3D11_TEXTURE_BIT) &
         VK_EXTERNAL_MEMORY_FEATURE_IMPORTABLE_BIT) != 0;
    caps.nv12D3D12Import =
        (QueryExternalMemoryFeatures(vk, VK_FORMAT_G8_B8R8_2PLANE_420_UNORM,
                                     planeUsage, VK_IMAGE_CREATE_MUTABLE_FORMAT_BIT,
                                     VK_EXTERNAL_MEMORY_HANDLE_TYPE_D3D12_RESOURCE_BIT) &
         VK_EXTERNAL_MEMORY_FEATURE_IMPORTABLE_BIT) != 0;
    caps.d3d11Fence = DetectD3D11SharedFenceSupport(d3dDevice);
    // Match Granite/PyroWave: D3D12_FENCE is queried without timeline type
    // info because the handle type predates timeline semaphores on Windows.
    caps.d3d12FenceSemaphore =
        (QueryExternalSemaphoreFeatures(
             vk, VK_EXTERNAL_SEMAPHORE_HANDLE_TYPE_D3D12_FENCE_BIT,
             VK_SEMAPHORE_TYPE_TIMELINE, false) &
         VK_EXTERNAL_SEMAPHORE_FEATURE_IMPORTABLE_BIT) != 0;
    caps.opaqueWin32Semaphore =
        (QueryExternalSemaphoreFeatures(
             vk, VK_EXTERNAL_SEMAPHORE_HANDLE_TYPE_OPAQUE_WIN32_BIT,
             VK_SEMAPHORE_TYPE_TIMELINE, true) &
         VK_EXTERNAL_SEMAPHORE_FEATURE_IMPORTABLE_BIT) != 0;

    fprintf(stderr,
            "anytty-screen-capture-windows: GPU probe device=\"%s\" driver=\"%s\" type=%d vendor=0x%04x "
            "d3d11-nv12=%d d3d11-r8=%d d3d11-bgra=%d d3d12-nv12=%d d3d11-fence=%d d3d12-fence-sem=%d opaque-sem=%d pyrowave-interop=%d\n",
            caps.deviceName, caps.driverName, static_cast<int>(caps.deviceType), caps.vendorId,
            caps.nv12D3D11Import ? 1 : 0, caps.r8D3D11Import ? 1 : 0,
            caps.bgraD3D11Import ? 1 : 0, caps.nv12D3D12Import ? 1 : 0,
            caps.d3d11Fence ? 1 : 0, caps.d3d12FenceSemaphore ? 1 : 0,
            caps.opaqueWin32Semaphore ? 1 : 0,
            pyrowave_device_confirm_interop_support(pyroDevice) ? 1 : 0);
    if (vk.enumerateDeviceExtensions) {
        uint32_t count = 0;
        if (vk.enumerateDeviceExtensions(vk.physical, nullptr, &count, nullptr) == VK_SUCCESS && count > 0) {
            std::vector<VkExtensionProperties> extensions(count);
            if (vk.enumerateDeviceExtensions(vk.physical, nullptr, &count, extensions.data()) == VK_SUCCESS) {
                bool memoryWin32 = false;
                bool semaphoreWin32 = false;
                for (const auto &ext : extensions) {
                    if (strcmp(ext.extensionName, "VK_KHR_external_memory_win32") == 0) {
                        memoryWin32 = true;
                    } else if (strcmp(ext.extensionName, "VK_KHR_external_semaphore_win32") == 0) {
                        semaphoreWin32 = true;
                    }
                }
                fprintf(stderr,
                        "anytty-screen-capture-windows: GPU probe extensions external_memory_win32=%d external_semaphore_win32=%d\n",
                        memoryWin32 ? 1 : 0, semaphoreWin32 ? 1 : 0);
            }
        }
    }
    return caps;
}

// Generic D3D11/D3D12 NV12 -> Vulkan/PyroWave GPU encoder.
//
// The default path splits the video-processor NV12 output into three R8
// textures with a D3D11 compute shader, then imports those R8 textures into
// Vulkan. R8 imports are the most widely supported Windows external-memory
// path in PyroWave and avoid the Intel NV12-import driver crash. An optional
// direct NV12 import path is available for future drivers that can prove
// import safety (enable with -pyro-direct-nv12).
struct PyroWaveGpuEncoder {
    enum class Mode {
        None,
        DirectNv12,
        R8Planes,
    };

    pyrowave_device device = nullptr;
    pyrowave_encoder encoder = nullptr;
    Mode mode = Mode::None;
    pyrowave_image images[3] = {};
    pyrowave_gpu_buffers buffers = {};
    pyrowave_sync_object sync = nullptr;
    ID3D11Device5 *device5 = nullptr;
    ID3D11Fence *fence = nullptr;
    ID3D11DeviceContext4 *context4 = nullptr;
    ID3D11Texture2D *planes[3] = {};
    ID3D11UnorderedAccessView *uavs[3] = {};
    ID3D11ShaderResourceView *lumaSrv = nullptr;
    ID3D11ShaderResourceView *chromaSrv = nullptr;
    ID3D11ComputeShader *convertShader = nullptr;
    ID3D11Buffer *convertParams = nullptr;
    int width = 0;
    int height = 0;
    uint64_t fenceValue = 0;
    bool explicitWait = true;
    bool fenceSignaled = false;

    ~PyroWaveGpuEncoder() {
        Shutdown();
    }

    void Shutdown() {
        for (auto &image : images) {
            if (image) {
                pyrowave_image_destroy(image);
                image = nullptr;
            }
        }
        if (sync) {
            pyrowave_sync_object_destroy(sync);
            sync = nullptr;
        }
        for (auto &uav : uavs) {
            if (uav) {
                uav->Release();
                uav = nullptr;
            }
        }
        for (auto &plane : planes) {
            if (plane) {
                plane->Release();
                plane = nullptr;
            }
        }
        if (lumaSrv) {
            lumaSrv->Release();
            lumaSrv = nullptr;
        }
        if (chromaSrv) {
            chromaSrv->Release();
            chromaSrv = nullptr;
        }
        if (convertShader) {
            convertShader->Release();
            convertShader = nullptr;
        }
        if (convertParams) {
            convertParams->Release();
            convertParams = nullptr;
        }
        if (fence) {
            fence->Release();
            fence = nullptr;
        }
        if (context4) {
            context4->Release();
            context4 = nullptr;
        }
        if (device5) {
            device5->Release();
            device5 = nullptr;
        }
        mode = Mode::None;
        fenceValue = 0;
        explicitWait = true;
        fenceSignaled = false;
        device = nullptr;
        encoder = nullptr;
        width = 0;
        height = 0;
    }

    static bool CreateR8Plane(ID3D11Device *d3dDevice, int planeWidth, int planeHeight,
                              ID3D11Texture2D **texture, ID3D11UnorderedAccessView **uav,
                              std::string &error) {
        D3D11_TEXTURE2D_DESC desc = {};
        desc.Width = static_cast<UINT>(planeWidth);
        desc.Height = static_cast<UINT>(planeHeight);
        desc.MipLevels = 1;
        desc.ArraySize = 1;
        desc.Format = DXGI_FORMAT_R8_UNORM;
        desc.SampleDesc.Count = 1;
        desc.Usage = D3D11_USAGE_DEFAULT;
        desc.BindFlags = D3D11_BIND_UNORDERED_ACCESS | D3D11_BIND_SHADER_RESOURCE;
        desc.MiscFlags = D3D11_RESOURCE_MISC_SHARED | D3D11_RESOURCE_MISC_SHARED_NTHANDLE;
        HRESULT hr = d3dDevice->CreateTexture2D(&desc, nullptr, texture);
        if (FAILED(hr) || !*texture) {
            error = "PyroWave R8 plane texture creation failed";
            return false;
        }
        D3D11_UNORDERED_ACCESS_VIEW_DESC uavDesc = {};
        uavDesc.Format = DXGI_FORMAT_R8_UNORM;
        uavDesc.ViewDimension = D3D11_UAV_DIMENSION_TEXTURE2D;
        uavDesc.Texture2D.MipSlice = 0;
        hr = d3dDevice->CreateUnorderedAccessView(*texture, &uavDesc, uav);
        if (FAILED(hr) || !*uav) {
            error = "PyroWave R8 plane UAV creation failed";
            return false;
        }
        return true;
    }

    static bool CompileSplitShader(ID3D11Device *d3dDevice, ID3D11ComputeShader **shader,
                                   std::string &error) {
        static const char kShader[] = R"(
cbuffer Params : register(b0)
{
    uint width;
    uint height;
    uint pad0;
    uint pad1;
};
Texture2D<float> luma : register(t0);
Texture2D<float2> chroma : register(t1);
RWTexture2D<float> outY : register(u0);
RWTexture2D<float> outCb : register(u1);
RWTexture2D<float> outCr : register(u2);

[numthreads(8, 8, 1)]
void main(uint3 tid : SV_DispatchThreadID)
{
    uint2 p = tid.xy;
    if (p.x >= width || p.y >= height)
        return;
    outY[p] = luma.Load(int3(p, 0));
    if (((p.x | p.y) & 1u) == 0u)
    {
        float2 uv = chroma.Load(int3(p.x >> 1, p.y >> 1, 0));
        outCb[p >> 1] = uv.x;
        outCr[p >> 1] = uv.y;
    }
}
)";
        HMODULE compiler = LoadLibraryA("d3dcompiler_47.dll");
        if (!compiler) {
            error = "d3dcompiler_47.dll unavailable";
            return false;
        }
        auto compile = reinterpret_cast<decltype(&D3DCompile)>(
            GetProcAddress(compiler, "D3DCompile"));
        if (!compile) {
            FreeLibrary(compiler);
            error = "D3DCompile unavailable";
            return false;
        }
        ID3DBlob *code = nullptr;
        ID3DBlob *messages = nullptr;
        HRESULT hr = compile(kShader, sizeof(kShader) - 1, "pyrowave_split_nv12",
                             nullptr, nullptr, "main", "cs_5_0",
                             D3DCOMPILE_OPTIMIZATION_LEVEL3, 0, &code, &messages);
        if (FAILED(hr) || !code) {
            if (messages) {
                fprintf(stderr,
                        "anytty-screen-capture-windows: PyroWave split shader compile failed: %.*s\n",
                        static_cast<int>(messages->GetBufferSize()),
                        static_cast<const char *>(messages->GetBufferPointer()));
                messages->Release();
            }
            if (code) code->Release();
            FreeLibrary(compiler);
            error = "PyroWave split compute shader compile failed";
            return false;
        }
        if (messages) messages->Release();
        hr = d3dDevice->CreateComputeShader(
            code->GetBufferPointer(), code->GetBufferSize(), nullptr, shader);
        code->Release();
        FreeLibrary(compiler);
        if (FAILED(hr) || !*shader) {
            error = "PyroWave split compute shader creation failed";
            return false;
        }
        return true;
    }

    bool ImportSharedImage(HANDLE sharedHandle, VkExternalMemoryHandleTypeFlagBits handleType,
                           VkFormat format, VkImageUsageFlags usage, VkImageCreateFlags flags,
                           int planeWidth, int planeHeight, int index,
                           VkImageAspectFlagBits aspect, bool directNv12,
                           std::string &error) {
        VkImageCreateInfo imageInfo = {};
        imageInfo.sType = VK_STRUCTURE_TYPE_IMAGE_CREATE_INFO;
        imageInfo.imageType = VK_IMAGE_TYPE_2D;
        imageInfo.extent = {static_cast<uint32_t>(planeWidth), static_cast<uint32_t>(planeHeight), 1};
        imageInfo.mipLevels = 1;
        imageInfo.arrayLayers = 1;
        imageInfo.format = format;
        imageInfo.tiling = VK_IMAGE_TILING_OPTIMAL;
        imageInfo.initialLayout = VK_IMAGE_LAYOUT_UNDEFINED;
        imageInfo.usage = usage;
        imageInfo.sharingMode = VK_SHARING_MODE_EXCLUSIVE;
        imageInfo.samples = VK_SAMPLE_COUNT_1_BIT;
        imageInfo.flags = flags;
        VulkanFunctions vk;
        if (!LoadVulkanFunctions(device, vk)) {
            error = "Vulkan function load failed";
            return false;
        }
        const VkExternalMemoryFeatureFlags features = QueryExternalMemoryFeatures(
            vk, format, usage, flags, handleType);
        if (!(features & VK_EXTERNAL_MEMORY_FEATURE_IMPORTABLE_BIT)) {
            error = "Vulkan driver does not report external texture import support";
            return false;
        }
        pyrowave_image_create_info createInfo = {};
        createInfo.device = device;
        createInfo.external_handle = reinterpret_cast<pyrowave_os_handle>(sharedHandle);
        createInfo.handle_type = handleType;
        createInfo.image_create_info = &imageInfo;
        pyrowave_result result = pyrowave_image_create(&createInfo, &images[index]);
        if (result != PYROWAVE_SUCCESS || !images[index]) {
            CloseHandle(sharedHandle);
            images[index] = nullptr;
            error = "PyroWave image import failed status=" + std::to_string(result);
            return false;
        }
        if (directNv12) {
            const VkImageAspectFlagBits aspects[3] = {
                VK_IMAGE_ASPECT_PLANE_0_BIT,
                VK_IMAGE_ASPECT_PLANE_1_BIT,
                VK_IMAGE_ASPECT_PLANE_2_BIT,
            };
            for (int plane = 0; plane < 3; ++plane) {
                result = pyrowave_image_get_image_view(
                    images[index], aspects[plane], VK_IMAGE_USAGE_SAMPLED_BIT,
                    &buffers.planes[plane]);
                if (result != PYROWAVE_SUCCESS) {
                    error = "PyroWave NV12 plane view failed status=" + std::to_string(result);
                    return false;
                }
            }
        } else {
            result = pyrowave_image_get_image_view(
                images[index], aspect, VK_IMAGE_USAGE_SAMPLED_BIT, &buffers.planes[index]);
            if (result != PYROWAVE_SUCCESS) {
                error = "PyroWave R8 image view failed status=" + std::to_string(result);
                return false;
            }
        }
        return true;
    }

    bool ImportImage(ID3D11Texture2D *texture, VkFormat format, VkImageUsageFlags usage,
                     VkImageCreateFlags flags, int planeWidth, int planeHeight, int index,
                     VkImageAspectFlagBits aspect, bool directNv12, std::string &error) {
        IDXGIResource1 *resource = nullptr;
        HRESULT hr = texture->QueryInterface(
            __uuidof(IDXGIResource1), reinterpret_cast<void **>(&resource));
        if (FAILED(hr) || !resource) {
            error = "PyroWave IDXGIResource1 unavailable";
            return false;
        }
        HANDLE sharedHandle = nullptr;
        hr = resource->CreateSharedHandle(nullptr, GENERIC_ALL, nullptr, &sharedHandle);
        resource->Release();
        if (FAILED(hr) || !sharedHandle) {
            error = "PyroWave CreateSharedHandle failed";
            return false;
        }
        // A future D3D12 capture path can bypass this method and call
        // ImportSharedImage() directly with a handle from
        // ID3D12Device::CreateSharedHandle() and
        // VK_EXTERNAL_MEMORY_HANDLE_TYPE_D3D12_RESOURCE_BIT.
        return ImportSharedImage(sharedHandle, VK_EXTERNAL_MEMORY_HANDLE_TYPE_D3D11_TEXTURE_BIT,
                                 format, usage, flags, planeWidth, planeHeight, index,
                                 aspect, directNv12, error);
    }

    // TODO(d3d12): wire this into a future D3D12 capture source. The handle
    // must come from ID3D12Device::CreateSharedHandle() on a committed NV12
    // resource created with D3D12_HEAP_FLAG_SHARED; PyroWave takes ownership
    // of the NT handle. The D3D11 capture path does not call this yet.
    bool ImportD3D12Nv12(HANDLE sharedHandle, int frameWidth, int frameHeight,
                         std::string &error) {
        return ImportSharedImage(
            sharedHandle, VK_EXTERNAL_MEMORY_HANDLE_TYPE_D3D12_RESOURCE_BIT,
            VK_FORMAT_G8_B8R8_2PLANE_420_UNORM, VK_IMAGE_USAGE_SAMPLED_BIT,
            VK_IMAGE_CREATE_MUTABLE_FORMAT_BIT, frameWidth, frameHeight, 0,
            VK_IMAGE_ASPECT_COLOR_BIT, true, error);
    }

    bool InitFence(Capture &capture, const GpuCapabilities &caps) {
        if (!caps.d3d11Fence || !caps.d3d12FenceSemaphore) {
            fprintf(stderr,
                    "anytty-screen-capture-windows: PyroWave GPU fence unavailable (d3d11=%d vulkan=%d); using explicit GPU wait\n",
                    caps.d3d11Fence ? 1 : 0, caps.d3d12FenceSemaphore ? 1 : 0);
            return false;
        }
        HRESULT device5Hr = capture.device->QueryInterface(
            __uuidof(ID3D11Device5), reinterpret_cast<void **>(&device5));
        HRESULT fenceHr = (SUCCEEDED(device5Hr) && device5)
            ? device5->CreateFence(0, D3D11_FENCE_FLAG_SHARED,
                                   __uuidof(ID3D11Fence),
                                   reinterpret_cast<void **>(&fence))
            : device5Hr;
        if (FAILED(device5Hr) || !device5 || FAILED(fenceHr) || !fence) {
            fprintf(stderr,
                    "anytty-screen-capture-windows: D3D11.4 shared fence unavailable qi=0x%08lx fence=0x%08lx; using explicit GPU wait\n",
                    static_cast<unsigned long>(device5Hr),
                    static_cast<unsigned long>(fenceHr));
            return false;
        }
        HANDLE fenceHandle = nullptr;
        HRESULT shareHr = fence->CreateSharedHandle(
            nullptr, GENERIC_ALL, nullptr, &fenceHandle);
        if (FAILED(shareHr) || !fenceHandle) {
            fprintf(stderr,
                    "anytty-screen-capture-windows: D3D11 fence CreateSharedHandle failed hr=0x%08lx; using explicit GPU wait\n",
                    static_cast<unsigned long>(shareHr));
            return false;
        }
        pyrowave_sync_object_create_info syncInfo = {};
        syncInfo.device = device;
        syncInfo.external_handle = reinterpret_cast<pyrowave_os_handle>(fenceHandle);
        syncInfo.handle_type = VK_EXTERNAL_SEMAPHORE_HANDLE_TYPE_D3D12_FENCE_BIT;
        syncInfo.semaphore_type = VK_SEMAPHORE_TYPE_TIMELINE;
        const pyrowave_result syncResult = pyrowave_sync_object_create(&syncInfo, &sync);
        if (syncResult != PYROWAVE_SUCCESS) {
            CloseHandle(fenceHandle);
            sync = nullptr;
            fprintf(stderr,
                    "anytty-screen-capture-windows: PyroWave fence import failed status=%d; using explicit GPU wait\n",
                    static_cast<int>(syncResult));
            return false;
        }
        if (FAILED(capture.context->QueryInterface(
                __uuidof(ID3D11DeviceContext4), reinterpret_cast<void **>(&context4))) ||
            !context4) {
            fprintf(stderr,
                    "anytty-screen-capture-windows: ID3D11DeviceContext4 unavailable; using explicit GPU wait\n");
            return false;
        }
        explicitWait = false;
        return true;
    }

    bool Init(Capture &capture, pyrowave_device pyroDevice, pyrowave_encoder pyroEncoder,
              int frameWidth, int frameHeight, const GpuCapabilities &caps,
              bool allowDirectNv12, std::string &error) {
        device = pyroDevice;
        encoder = pyroEncoder;
        width = frameWidth;
        height = frameHeight;
        explicitWait = true;
        InitFence(capture, caps);

        // TODO(interop): Intel's UHD 630 Windows Vulkan driver advertises
        // NV12 D3D11 import but crashes in vkBindImageMemory (0xC0000005).
        // Keep direct NV12 opt-in and discrete-only until a driver/version
        // allowlist or a safe probe process exists. The R8 plane-split path
        // below is the generic, validated default.
        if (allowDirectNv12 && caps.nv12D3D11Import && capture.pyroTextureShared &&
            caps.deviceType == VK_PHYSICAL_DEVICE_TYPE_DISCRETE_GPU) {
            fprintf(stderr,
                    "anytty-screen-capture-windows: PyroWave trying opt-in direct NV12 import\n");
            if (ImportImage(capture.pyroTexture, VK_FORMAT_G8_B8R8_2PLANE_420_UNORM,
                            VK_IMAGE_USAGE_SAMPLED_BIT,
                            VK_IMAGE_CREATE_MUTABLE_FORMAT_BIT,
                            width, height, 0, VK_IMAGE_ASPECT_COLOR_BIT, true, error)) {
                mode = Mode::DirectNv12;
                fprintf(stderr,
                        "anytty-screen-capture-windows: PyroWave direct NV12 import ready\n");
                return true;
            }
            fprintf(stderr,
                    "anytty-screen-capture-windows: PyroWave direct NV12 import failed (%s); using R8 split\n",
                    error.c_str());
            error.clear();
            if (images[0]) {
                pyrowave_image_destroy(images[0]);
                images[0] = nullptr;
            }
        } else if (allowDirectNv12) {
            fprintf(stderr,
                    "anytty-screen-capture-windows: PyroWave direct NV12 not attempted (import=%d shared-texture=%d discrete=%d)\n",
                    caps.nv12D3D11Import ? 1 : 0, capture.pyroTextureShared ? 1 : 0,
                    caps.deviceType == VK_PHYSICAL_DEVICE_TYPE_DISCRETE_GPU ? 1 : 0);
        }

        if (!caps.r8D3D11Import) {
            error = "R8 D3D11 texture import is not supported";
            return false;
        }
        const int planeWidths[3] = {width, width / 2, width / 2};
        const int planeHeights[3] = {height, height / 2, height / 2};
        for (int i = 0; i < 3; ++i) {
            if (!CreateR8Plane(capture.device, planeWidths[i], planeHeights[i],
                               &planes[i], &uavs[i], error)) {
                return false;
            }
        }
        D3D11_SHADER_RESOURCE_VIEW_DESC srvDesc = {};
        srvDesc.ViewDimension = D3D11_SRV_DIMENSION_TEXTURE2D;
        srvDesc.Texture2D.MipLevels = 1;
        srvDesc.Format = DXGI_FORMAT_R8_UNORM;
        HRESULT hr = capture.device->CreateShaderResourceView(
            capture.pyroTexture, &srvDesc, &lumaSrv);
        if (FAILED(hr) || !lumaSrv) {
            error = "PyroWave NV12 luma SRV creation failed";
            return false;
        }
        srvDesc.Format = DXGI_FORMAT_R8G8_UNORM;
        hr = capture.device->CreateShaderResourceView(
            capture.pyroTexture, &srvDesc, &chromaSrv);
        if (FAILED(hr) || !chromaSrv) {
            error = "PyroWave NV12 chroma SRV creation failed";
            return false;
        }
        if (!CompileSplitShader(capture.device, &convertShader, error)) {
            return false;
        }
        D3D11_BUFFER_DESC paramsDesc = {};
        paramsDesc.ByteWidth = 16;
        paramsDesc.Usage = D3D11_USAGE_DYNAMIC;
        paramsDesc.BindFlags = D3D11_BIND_CONSTANT_BUFFER;
        paramsDesc.CPUAccessFlags = D3D11_CPU_ACCESS_WRITE;
        hr = capture.device->CreateBuffer(&paramsDesc, nullptr, &convertParams);
        if (FAILED(hr) || !convertParams) {
            error = "PyroWave split constant buffer creation failed";
            return false;
        }
        for (int i = 0; i < 3; ++i) {
            if (!ImportImage(planes[i], VK_FORMAT_R8_UNORM, VK_IMAGE_USAGE_SAMPLED_BIT, 0,
                             planeWidths[i], planeHeights[i], i,
                             VK_IMAGE_ASPECT_COLOR_BIT, false, error)) {
                return false;
            }
        }
        mode = Mode::R8Planes;
        fprintf(stderr,
                "anytty-screen-capture-windows: PyroWave R8 plane-split GPU path ready %dx%d\n",
                width, height);
        return true;
    }

    bool Signal(Capture &capture, std::string &error) {
        fenceSignaled = false;
        if (!explicitWait && fence && context4) {
            const uint64_t next = fenceValue + 1;
            HRESULT hr = context4->Signal(fence, next);
            capture.context->Flush();
            if (SUCCEEDED(hr)) {
                fenceValue = next;
                fenceSignaled = true;
                return true;
            }
            fprintf(stderr,
                    "anytty-screen-capture-windows: PyroWave D3D11 fence Signal failed hr=0x%08lx; using explicit GPU wait\n",
                    static_cast<unsigned long>(hr));
            explicitWait = true;
        }
        return capture.WaitForGpu(error);
    }

    bool Convert(Capture &capture, std::string &error) {
        if (mode == Mode::DirectNv12) {
            return Signal(capture, error);
        }
        if (mode != Mode::R8Planes || !convertShader || !convertParams ||
            !lumaSrv || !chromaSrv) {
            error = "PyroWave split compute pass unavailable";
            return false;
        }
        D3D11_MAPPED_SUBRESOURCE mapped = {};
        HRESULT hr = capture.context->Map(
            convertParams, 0, D3D11_MAP_WRITE_DISCARD, 0, &mapped);
        if (FAILED(hr)) {
            error = "PyroWave split constant buffer map failed";
            return false;
        }
        struct Params {
            uint32_t width;
            uint32_t height;
            uint32_t pad0;
            uint32_t pad1;
        } params = {static_cast<uint32_t>(width), static_cast<uint32_t>(height), 0, 0};
        memcpy(mapped.pData, &params, sizeof(params));
        capture.context->Unmap(convertParams, 0);
        ID3D11ShaderResourceView *srvs[2] = {lumaSrv, chromaSrv};
        ID3D11UnorderedAccessView *views[3] = {uavs[0], uavs[1], uavs[2]};
        capture.context->CSSetShader(convertShader, nullptr, 0);
        capture.context->CSSetConstantBuffers(0, 1, &convertParams);
        capture.context->CSSetShaderResources(0, 2, srvs);
        capture.context->CSSetUnorderedAccessViews(0, 3, views, nullptr);
        capture.context->Dispatch(
            static_cast<UINT>((width + 7) / 8), static_cast<UINT>((height + 7) / 8), 1);
        ID3D11ShaderResourceView *nullSrvs[2] = {};
        ID3D11UnorderedAccessView *nullViews[3] = {};
        capture.context->CSSetShaderResources(0, 2, nullSrvs);
        capture.context->CSSetUnorderedAccessViews(0, 3, nullViews, nullptr);
        capture.context->CSSetShader(nullptr, nullptr, 0);
        capture.context->Flush();
        return Signal(capture, error);
    }

    bool Encode(const pyrowave_rate_control &rate, std::string &error) {
        if (mode == Mode::None || !encoder) {
            error = "PyroWave GPU images unavailable";
            return false;
        }
        const int numImages = mode == Mode::DirectNv12 ? 1 : 3;
        pyrowave_gpu_external_reference refs[3] = {};
        for (int i = 0; i < numImages; ++i) {
            if (!images[i]) {
                error = "PyroWave GPU image unavailable";
                return false;
            }
            refs[i] = {images[i], VK_QUEUE_FAMILY_EXTERNAL};
        }
        pyrowave_gpu_sync_operation acquire = {};
        pyrowave_gpu_sync_operation release = {};
        acquire.num_images = numImages;
        acquire.images = refs;
        release.num_images = numImages;
        release.images = refs;
        if (fenceSignaled && sync) {
            acquire.sync.semaphore = pyrowave_sync_object_get_semaphore(sync);
            acquire.sync.value = fenceValue;
        }
        const pyrowave_result result =
            pyrowave_encoder_encode_gpu(encoder, &acquire, &release, &buffers, &rate);
        fenceSignaled = false;
        if (result != PYROWAVE_SUCCESS) {
            error = "PyroWave GPU encode failed status=" + std::to_string(result);
            return false;
        }
        return true;
    }
};

static int RunPyroWaveLoop(Capture &capture, const Options &options) {
    pyrowave_device device = nullptr;
    if (pyrowave_create_default_device(&device) != PYROWAVE_SUCCESS || !device) {
        fprintf(stderr, "anytty-screen-capture-windows: PyroWave device create failed\n");
        return 20;
    }
    pyrowave_encoder_create_info encoderInfo = {};
    encoderInfo.device = device;
    encoderInfo.width = options.width;
    encoderInfo.height = options.height;
    encoderInfo.chroma = PYROWAVE_CHROMA_SUBSAMPLING_420;
    pyrowave_encoder encoder = nullptr;
    if (pyrowave_encoder_create(&encoderInfo, &encoder) != PYROWAVE_SUCCESS || !encoder) {
        fprintf(stderr, "anytty-screen-capture-windows: PyroWave encoder create failed\n");
        pyrowave_device_destroy(device);
        return 21;
    }

    enum class CapturePath {
        Bgra,
        Nv12Staging,
        Gpu,
    };
    CapturePath path = CapturePath::Bgra;
    PyroWaveGpuEncoder gpu;
    {
        std::string setupError;
        if (options.pyroBgra) {
            fprintf(stderr,
                    "anytty-screen-capture-windows: PyroWave BGRA CPU conversion forced by -pyro-bgra\n");
        } else if (!capture.InitVideo(options.width, options.height, options.fps, setupError)) {
            fprintf(stderr,
                    "anytty-screen-capture-windows: PyroWave D3D11 video setup failed (%s); using BGRA CPU conversion\n",
                    setupError.c_str());
        } else if (!capture.InitPyroVideo(options.width, options.height, setupError)) {
            fprintf(stderr,
                    "anytty-screen-capture-windows: PyroWave NV12 setup failed (%s); using BGRA CPU conversion\n",
                    setupError.c_str());
        } else {
            path = CapturePath::Nv12Staging;
            if (!options.pyroCpu) {
                const GpuCapabilities caps = DetectGpuCapabilities(device, capture.device);
                std::string gpuError;
                if (gpu.Init(capture, device, encoder, options.width, options.height,
                             caps, options.pyroDirectNv12, gpuError)) {
                    path = CapturePath::Gpu;
                    fprintf(stderr,
                            "anytty-screen-capture-windows: PyroWave GPU path ready %dx%d mode=%s\n",
                            options.width, options.height,
                            gpu.mode == PyroWaveGpuEncoder::Mode::DirectNv12
                                ? "direct-nv12" : "r8-plane-split");
                } else {
                    gpu.Shutdown();
                    fprintf(stderr,
                            "anytty-screen-capture-windows: PyroWave GPU path unavailable (%s); using NV12 staging readback\n",
                            gpuError.c_str());
                }
            } else {
                fprintf(stderr,
                        "anytty-screen-capture-windows: PyroWave GPU path disabled by -pyro-cpu; using NV12 staging readback\n");
            }
            if (path == CapturePath::Nv12Staging) {
                fprintf(stderr,
                        "anytty-screen-capture-windows: PyroWave NV12 staging path ready (no BGRA->NV12 CPU conversion)\n");
            }
        }
    }
    const char *pathName = path == CapturePath::Gpu
        ? (gpu.mode == PyroWaveGpuEncoder::Mode::DirectNv12 ? "gpu-direct-nv12" : "gpu-r8-split")
        : (path == CapturePath::Nv12Staging ? "nv12-staging" : "bgra");

    if (options.framed) {
        if (fwrite("ATF1", 1, 4, stdout) != 4) {
            gpu.Shutdown();
            pyrowave_encoder_destroy(encoder);
            pyrowave_device_destroy(device);
            return 22;
        }
        fflush(stdout);
    }

    std::atomic<bool> forceKeyframe{false};
    std::atomic<int> pendingBitrateKbps{0};
    std::thread keyframeReader([&forceKeyframe, &pendingBitrateKbps, &capture]() {
        std::string line;
        while (std::getline(std::cin, line)) {
            if (line.find("keyframe") != std::string::npos) {
                forceKeyframe.store(true);
            } else if (line.find("cursor ") != std::string::npos) {
                capture.drawHostCursor.store(line.find("cursor on") != std::string::npos);
            } else if (int kbps = ParseBitrateCommand(line); kbps > 0) {
                pendingBitrateKbps.store(kbps);
            }
        }
    });
    keyframeReader.detach();

    const auto frameDuration = std::chrono::microseconds(1000000 / std::max(1, options.fps));
    const UINT captureWaitMs = 100;
    const auto startedAt = Clock::now();
    auto nextEncodeAt = Clock::now();
    auto lastCaptureAt = Clock::now();
    auto lastEncodeAt = Clock::now();
    auto lastStatsAt = Clock::now();
    uint64_t frameIndex = 0;
    uint64_t statsFrames = 0;
    bool haveFrame = false;
    bool dirtyFrame = false;
    std::vector<uint8_t> bgra;
    std::vector<uint8_t> nv12;
    const size_t packetBoundary = 4 << 20;
    int bitrateKbps = std::max(1, options.bitrateKbps);

    while (true) {
        const auto loopStart = Clock::now();
        if (options.durationSeconds > 0 &&
            loopStart - startedAt >= std::chrono::seconds(options.durationSeconds)) {
            break;
        }
        DXGI_OUTDUPL_FRAME_INFO frameInfo = {};
        bool captured = false;
        bool gpuFrame = false;
        std::string error;
        try {
            if (path == CapturePath::Gpu) {
                captured = capture.AcquirePyro(captureWaitMs, false, frameInfo, error);
            } else if (path == CapturePath::Nv12Staging) {
                captured = capture.AcquirePyro(captureWaitMs, true, frameInfo, error);
            } else {
                captured = capture.Acquire(bgra, captureWaitMs, false, gpuFrame, frameInfo, error);
            }
        } catch (...) {
            captured = false;
        }
        if (captured) {
            (void)capture.MaybeSendCursorStyle(frameInfo);
        }
        const auto now = Clock::now();
        const bool changed = captured && frameInfo.LastPresentTime.QuadPart != 0;
        if (changed) {
            lastCaptureAt = now;
            if (path == CapturePath::Gpu) {
                std::string convertError;
                if (!gpu.Convert(capture, convertError)) {
                    fprintf(stderr,
                            "anytty-screen-capture-windows: PyroWave GPU conversion failed: %s\n",
                            convertError.c_str());
                    break;
                }
            } else if (path == CapturePath::Bgra) {
                ConvertBGRAtoNV12(bgra, capture.outputWidth, capture.outputHeight,
                                  static_cast<uint32_t>(capture.outputWidth * 4),
                                  nv12, options.width, options.height);
            }
            haveFrame = true;
            dirtyFrame = true;
        } else if (!error.empty()) {
            fprintf(stderr, "anytty-screen-capture-windows: PyroWave capture error: %s\n", error.c_str());
            error.clear();
        }
        if (!haveFrame) {
            continue;
        }
        (void)forceKeyframe.exchange(false);
        const bool changeDue = dirtyFrame && now >= nextEncodeAt;
        const bool heartbeatDue = !dirtyFrame && now - lastEncodeAt >= std::chrono::seconds(1);
        if (!changeDue && !heartbeatDue) {
            continue;
        }
        if (heartbeatDue) {
            lastCaptureAt = now;
        }
        if (int next = pendingBitrateKbps.exchange(0); next > 0) {
            bitrateKbps = std::clamp(next, 500, 100000);
        }
        const int bytesPerFrame = (bitrateKbps * 1000 / 8) / std::max(1, options.fps);
        const size_t maximumBitstreamSize = static_cast<size_t>(
            std::clamp(bytesPerFrame * 2, 64 * 1024, 4 * 1024 * 1024));
        pyrowave_rate_control rate = {maximumBitstreamSize};

        const auto encodeStart = Clock::now();
        if (path == CapturePath::Gpu) {
            if (!gpu.Encode(rate, error)) {
                fprintf(stderr, "anytty-screen-capture-windows: %s\n", error.c_str());
                break;
            }
        } else {
            pyrowave_cpu_buffer buffer = {};
            buffer.format = PYROWAVE_CPU_BUFFER_FORMAT_NV12;
            buffer.width = options.width;
            buffer.height = options.height;
            if (path == CapturePath::Nv12Staging) {
                if (!capture.MapPyroNV12(error)) {
                    fprintf(stderr, "anytty-screen-capture-windows: %s\n", error.c_str());
                    break;
                }
                const size_t lumaStride = capture.pyroMapped.RowPitch;
                buffer.data[0] = capture.pyroMapped.pData;
                buffer.data[1] = static_cast<uint8_t *>(capture.pyroMapped.pData) +
                                  lumaStride * static_cast<size_t>(options.height);
                buffer.row_stride_in_bytes[0] = lumaStride;
                buffer.row_stride_in_bytes[1] = lumaStride;
                buffer.plane_size_in_bytes[0] = lumaStride * static_cast<size_t>(options.height);
                buffer.plane_size_in_bytes[1] =
                    lumaStride * static_cast<size_t>(options.height / 2);
            } else {
                buffer.data[0] = nv12.data();
                buffer.data[1] = nv12.data() + static_cast<size_t>(options.width) * options.height;
                buffer.row_stride_in_bytes[0] = options.width;
                buffer.row_stride_in_bytes[1] = options.width;
                buffer.plane_size_in_bytes[0] = static_cast<size_t>(options.width) * options.height;
                buffer.plane_size_in_bytes[1] =
                    static_cast<size_t>(options.width) * options.height / 2;
            }
            const pyrowave_result cpuResult = pyrowave_encoder_encode_cpu(encoder, &buffer, &rate);
            if (path == CapturePath::Nv12Staging) {
                capture.UnmapPyroNV12();
            }
            if (cpuResult != PYROWAVE_SUCCESS) {
                fprintf(stderr, "anytty-screen-capture-windows: PyroWave encode failed status=%d\n",
                        static_cast<int>(cpuResult));
                break;
            }
        }
        size_t packetCount = 0;
        if (pyrowave_encoder_compute_num_packets(encoder, packetBoundary, &packetCount) != PYROWAVE_SUCCESS ||
            packetCount == 0) {
            fprintf(stderr, "anytty-screen-capture-windows: PyroWave packet count failed\n");
            break;
        }
        std::vector<uint8_t> bitstream(packetCount * packetBoundary + 4096);
        std::vector<pyrowave_packet> packets(packetCount);
        size_t outPackets = packetCount;
        if (pyrowave_encoder_packetize(encoder, packets.data(), packetBoundary, &outPackets,
                                       bitstream.data(), bitstream.size()) != PYROWAVE_SUCCESS ||
            outPackets == 0) {
            fprintf(stderr, "anytty-screen-capture-windows: PyroWave packetize failed\n");
            break;
        }
        std::vector<uint8_t> payload;
        payload.reserve(16 + outPackets * 1200);
        payload.insert(payload.end(), {'P', 'Y', 'W', '1'});
        AppendBE32(payload, static_cast<uint32_t>(outPackets));
        size_t payloadBytes = 0;
        for (size_t i = 0; i < outPackets; ++i) {
            const auto &packet = packets[i];
            if (packet.size == 0 || packet.offset + packet.size > bitstream.size()) {
                fprintf(stderr, "anytty-screen-capture-windows: invalid PyroWave packet\n");
                outPackets = 0;
                break;
            }
            AppendBE32(payload, static_cast<uint32_t>(packet.size));
            payload.insert(payload.end(), bitstream.begin() + packet.offset,
                           bitstream.begin() + packet.offset + packet.size);
            payloadBytes += packet.size;
        }
        if (outPackets == 0) {
            break;
        }
        if (options.framed) {
            uint8_t len[4] = {
                static_cast<uint8_t>((payload.size() >> 24) & 0xff),
                static_cast<uint8_t>((payload.size() >> 16) & 0xff),
                static_cast<uint8_t>((payload.size() >> 8) & 0xff),
                static_cast<uint8_t>(payload.size() & 0xff),
            };
            if (fwrite(len, 1, 4, stdout) != 4) break;
        }
        if (fwrite(payload.data(), 1, payload.size(), stdout) != payload.size()) break;
        fflush(stdout);
        const auto wroteAt = Clock::now();
        ++frameIndex;
        ++statsFrames;
        if (wroteAt - lastStatsAt >= std::chrono::seconds(2)) {
            fprintf(stderr,
                    "anytty-screen-capture-windows PyroWave frame=%llu fps=%.1f bytes=%zu packets=%zu "
                    "path=%s capture_to_encode_us=%lld encode_us=%lld\n",
                    static_cast<unsigned long long>(frameIndex),
                    static_cast<double>(statsFrames) /
                        std::max(0.001, std::chrono::duration<double>(wroteAt - lastStatsAt).count()),
                    payloadBytes, outPackets, pathName,
                    static_cast<long long>(std::chrono::duration_cast<std::chrono::microseconds>(
                        encodeStart - lastCaptureAt).count()),
                    static_cast<long long>(std::chrono::duration_cast<std::chrono::microseconds>(
                        wroteAt - encodeStart).count()));
            statsFrames = 0;
            lastStatsAt = wroteAt;
        }
        lastEncodeAt = encodeStart;
        nextEncodeAt = lastCaptureAt + frameDuration;
        dirtyFrame = false;
    }

    capture.UnmapPyroNV12();
    gpu.Shutdown();
    pyrowave_encoder_destroy(encoder);
    pyrowave_device_destroy(device);
    return 0;
}

bool WriteFrame(const uint8_t *data, size_t size, bool framed);
std::vector<uint8_t> BuildTimedFrame(const uint8_t *data, size_t size, bool hevc,
                                     uint64_t captureWallUs, uint64_t encodeWallUs);
bool WriteTimedFrame(const uint8_t *data, size_t size, bool framed, bool hevc,
                     uint64_t captureWallUs, uint64_t encodeWallUs);

int RunDirectLoop(Capture &capture, MfxDirect &encoder, const Options &options) {
    if (options.framed) {
        if (fwrite("ATF1", 1, 4, stdout) != 4) {
            return 13;
        }
        fflush(stdout);
    }
    std::atomic<bool> forceKeyframe{false};
    std::atomic<int> pendingBitrateKbps{0};
    std::thread keyframeReader([&forceKeyframe, &pendingBitrateKbps, &capture]() {
        std::string line;
        while (std::getline(std::cin, line)) {
            if (line.find("keyframe") != std::string::npos) {
                forceKeyframe.store(true);
            } else if (line.find("cursor ") != std::string::npos) {
                capture.drawHostCursor.store(line.find("cursor on") != std::string::npos);
            } else if (int kbps = ParseBitrateCommand(line); kbps > 0) {
                pendingBitrateKbps.store(kbps);
            }
        }
    });
    keyframeReader.detach();

    std::vector<uint8_t> unusedBgra;
    const auto frameDuration = std::chrono::microseconds(1000000 / std::max(1, options.fps));
    const auto startedAt = Clock::now();
    auto nextEncodeAt = Clock::now();
    auto lastCaptureAt = Clock::now();
    auto lastEncodeAt = Clock::now();
    uint64_t lastCaptureWallUs = 0;
    bool haveFrame = false;
    uint64_t frameIndex = 0;

    while (true) {
        const auto loopStart = Clock::now();
        if (options.durationSeconds > 0 &&
            loopStart - startedAt >= std::chrono::seconds(options.durationSeconds)) {
            break;
        }
        DXGI_OUTDUPL_FRAME_INFO frameInfo = {};
        bool captured = false;
        bool gpuFrame = false;
        std::string error;
        try {
            captured = capture.Acquire(unusedBgra, 100, true, gpuFrame, frameInfo, error);
        } catch (...) {
            captured = false;
        }
        if (captured) {
            (void)capture.MaybeSendCursorStyle(frameInfo);
        }
        const auto now = Clock::now();
        const bool changed = captured && gpuFrame && frameInfo.LastPresentTime.QuadPart != 0;
        if (changed) {
            lastCaptureAt = now;
            lastCaptureWallUs = UnixMicros();
            haveFrame = true;
        } else if (!error.empty()) {
            fprintf(stderr, "anytty-screen-capture-windows direct capture error: %s\n", error.c_str());
        }
        if (!haveFrame) {
            continue;
        }
        const bool keyframeDue = forceKeyframe.exchange(false);
        const bool changeDue = changed && now >= nextEncodeAt;
        const bool heartbeatDue = !changed && !keyframeDue &&
            now - lastEncodeAt >= std::chrono::seconds(1);
        if (!changeDue && !heartbeatDue && !keyframeDue) {
            // The latest changed texture stays on the GPU; encode it at the
            // next permitted frame, or immediately on a keyframe request.
            continue;
        }
        if (heartbeatDue) {
            // A 1 fps idle heartbeat keeps the Android decoder from treating a
            // static desktop as a stalled stream. It is not a 30 fps duplicate
            // stream and does not consume meaningful bandwidth.
            lastCaptureAt = now;
            lastCaptureWallUs = UnixMicros();
        }
        if (int nextBitrate = pendingBitrateKbps.exchange(0); nextBitrate > 0) {
            (void)encoder.UpdateBitrate(nextBitrate);
        }
        const auto encodeStart = Clock::now();
        mfxSyncPoint sync = nullptr;
        size_t size = 0;
        if (!encoder.Encode(keyframeDue, sync, size)) {
            fprintf(stderr, "anytty-screen-capture-windows: direct EncodeFrameAsync failed\n");
            break;
        }
        if (sync) {
            mfxStatus status = MFX_ERR_NONE;
            do {
                status = encoder.api.syncOperation(encoder.session, sync, 1000);
            } while (status == MFX_WRN_IN_EXECUTION);
            if (status < 0) {
                fprintf(stderr, "anytty-screen-capture-windows: direct SyncOperation failed status=%d\n",
                        static_cast<int>(status));
                break;
            }
            const auto encodedAt = Clock::now();
            const uint64_t encodeWallUs = UnixMicros();
            size = encoder.bitstream.DataLength;
            if (size > 0 &&
                !WriteTimedFrame(encoder.bitstream.Data + encoder.bitstream.DataOffset, size,
                                 options.framed, options.codec == "hevc",
                                 lastCaptureWallUs, encodeWallUs)) {
                break;
            }
            const auto wroteAt = Clock::now();
            fprintf(stderr,
                    "anytty-screen-capture-windows direct frame=%llu bytes=%zu since_capture_us=%lld encode_us=%lld write_us=%lld\n",
                    static_cast<unsigned long long>(frameIndex),
                    size,
                    static_cast<long long>(std::chrono::duration_cast<std::chrono::microseconds>(encodeStart - lastCaptureAt).count()),
                    static_cast<long long>(std::chrono::duration_cast<std::chrono::microseconds>(encodedAt - encodeStart).count()),
                    static_cast<long long>(std::chrono::duration_cast<std::chrono::microseconds>(wroteAt - encodedAt).count()));
            fflush(stdout);
        }
        ++frameIndex;
        lastEncodeAt = encodeStart;
        nextEncodeAt = lastCaptureAt + frameDuration;
    }
    return 0;
}

bool WriteFrame(const uint8_t *data, size_t size, bool framed) {
    if (framed) {
        uint8_t header[4] = {
            static_cast<uint8_t>((size >> 24) & 0xff),
            static_cast<uint8_t>((size >> 16) & 0xff),
            static_cast<uint8_t>((size >> 8) & 0xff),
            static_cast<uint8_t>(size & 0xff),
        };
        if (fwrite(header, 1, sizeof(header), stdout) != sizeof(header)) {
            return false;
        }
    }
    return fwrite(data, 1, size, stdout) == size;
}

std::vector<uint8_t> BuildTimedFrame(const uint8_t *data, size_t size, bool hevc,
                                     uint64_t captureWallUs, uint64_t encodeWallUs) {
    std::vector<uint8_t> output;
    if (captureWallUs == 0 || encodeWallUs == 0) {
        output.assign(data, data + size);
        return output;
    }
    static const uint8_t uuid[16] = {
        'A', 'n', 'y', 'T', 'T', 'Y', 'D', 'E',
        'S', 'K', 'T', 'O', 'P', '0', '1', 0,
    };
    output.reserve(size + 32);
    output.insert(output.end(), {0, 0, 0, 1});
    if (hevc) {
        output.push_back(0x4e);
        output.push_back(0x01);
    } else {
        output.push_back(0x06);
    }
    output.push_back(0x05);
    output.push_back(0x20);
    output.insert(output.end(), uuid, uuid + sizeof(uuid));
    for (int shift = 56; shift >= 0; shift -= 8) {
        output.push_back(static_cast<uint8_t>((captureWallUs >> shift) & 0xff));
    }
    for (int shift = 56; shift >= 0; shift -= 8) {
        output.push_back(static_cast<uint8_t>((encodeWallUs >> shift) & 0xff));
    }
    output.push_back(0x80);
    output.insert(output.end(), data, data + size);
    return output;
}

bool WriteTimedFrame(const uint8_t *data, size_t size, bool framed, bool hevc,
                     uint64_t captureWallUs, uint64_t encodeWallUs) {
    std::vector<uint8_t> output = BuildTimedFrame(data, size, hevc, captureWallUs, encodeWallUs);
    return WriteFrame(output.data(), output.size(), framed);
}

}  // namespace

int main(int argc, char **argv) {
    EnableDpiAwareness();
    _setmode(_fileno(stdout), _O_BINARY);
    _setmode(_fileno(stderr), _O_BINARY);
    if (argc == 2 && strcmp(argv[1], "-list-displays") == 0) {
        const int width = GetSystemMetrics(SM_CXSCREEN);
        const int height = GetSystemMetrics(SM_CYSCREEN);
        printf(
            "{\"displays\":[{\"id\":1,\"name\":\"Primary Display\",\"x\":0,\"y\":0,"
            "\"width\":%d,\"height\":%d,\"pixelWidth\":%d,\"pixelHeight\":%d,"
            "\"primary\":true,\"scale\":1}]}\n",
            width, height, width, height);
        return 0;
    }
    Options options;
    std::string error;
    if (!ParseArgs(argc, argv, options, error)) {
        fprintf(stderr, "anytty-screen-capture-windows: %s\n", error.c_str());
        return 2;
    }
    gFramedOutput = options.framed;

    Capture capture;
    if (!capture.Init(options.displayID, error)) {
        fprintf(stderr, "anytty-screen-capture-windows: %s\n", error.c_str());
        return 3;
    }
    if (capture.outputWidth > 0 && capture.outputHeight > 0 &&
        (options.width > capture.outputWidth || options.height > capture.outputHeight)) {
        const double scaleW = static_cast<double>(capture.outputWidth) / static_cast<double>(options.width);
        const double scaleH = static_cast<double>(capture.outputHeight) / static_cast<double>(options.height);
        const double scale = std::min(scaleW, scaleH);
        options.width = std::max(2, static_cast<int>(options.width * scale) & ~1);
        options.height = std::max(2, static_cast<int>(options.height * scale) & ~1);
    }
    fprintf(stderr,
            "anytty-screen-capture-windows capture_ready src=%dx%d out=%dx%d fps=%d bitrate=%d codec=%s\n",
            capture.outputWidth, capture.outputHeight, options.width, options.height,
            options.fps, options.bitrateKbps, options.codec.c_str());
    if (options.codec == "pyrowave") {
        return RunPyroWaveLoop(capture, options);
    }
    if (!capture.InitVideo(options.width, options.height, options.fps, error)) {
        fprintf(stderr, "anytty-screen-capture-windows: D3D11 video setup failed: %s\n", error.c_str());
        return 14;
    }
    MfxDirect legacyDirect;
    if (!options.forceLegacy &&
        legacyDirect.Configure(options, capture.device, capture.nv12EncoderTexture, error)) {
        fprintf(stderr, "anytty-screen-capture-windows: D3D11 direct zero-copy ready\n");
        return RunDirectLoop(capture, legacyDirect, options);
    }
    fprintf(stderr,
            "anytty-screen-capture-windows: D3D11 direct init failed (%s); falling back to system-memory encode\n",
            error.c_str());

    MfxApi mfx;
    if (!mfx.Load()) {
        fprintf(stderr, "anytty-screen-capture-windows: failed to load Intel Media SDK\n");
        return 4;
    }
    mfxVersion version = {{0, 1}};
    mfxSession session = nullptr;
    mfxIMPL impl = MFX_IMPL_HARDWARE_ANY | MFX_IMPL_VIA_D3D11;
    mfxStatus status = mfx.init(impl, &version, &session);
    if (status < MFX_ERR_NONE || !session) {
        fprintf(stderr, "anytty-screen-capture-windows: MFXInit failed status=%d\n", status);
        return 5;
    }
    mfxIMPL actualImpl = 0;
    mfx.queryIMPL(session, &actualImpl);
    mfx.queryVersion(session, &version);
    fprintf(stderr,
            "anytty-screen-capture-windows mfx_ready version=%d.%d impl=0x%x\n",
            version.Major, version.Minor, actualImpl);

    SysFramePool pool;
    mfx.setFrameAllocator(session, &pool.allocator);
    mfxVideoParam params = {};
    params.IOPattern = MFX_IOPATTERN_IN_SYSTEM_MEMORY;
    params.AsyncDepth = 1;
    params.mfx.CodecId = options.codec == "hevc" ? MFX_CODEC_HEVC : MFX_CODEC_AVC;
    params.mfx.CodecProfile = options.codec == "hevc" ? MFX_PROFILE_HEVC_MAIN : MFX_PROFILE_AVC_HIGH;
    params.mfx.TargetUsage = MFX_TARGETUSAGE_7;
    ConfigureRateControl(params.mfx, options.bitrateKbps);
    params.mfx.GopPicSize = options.fps * 5;
    params.mfx.GopRefDist = 1;
    params.mfx.NumRefFrame = 1;
    params.mfx.FrameInfo.FourCC = MFX_FOURCC_NV12;
    params.mfx.FrameInfo.ChromaFormat = MFX_CHROMAFORMAT_YUV420;
    params.mfx.FrameInfo.FrameRateExtN = options.fps;
    params.mfx.FrameInfo.FrameRateExtD = 1;
    params.mfx.FrameInfo.Width = static_cast<uint16_t>((options.width + 15) & ~15);
    params.mfx.FrameInfo.Height = static_cast<uint16_t>((options.height + 15) & ~15);
    params.mfx.FrameInfo.CropX = 0;
    params.mfx.FrameInfo.CropY = 0;
    params.mfx.FrameInfo.CropW = static_cast<uint16_t>(options.width);
    params.mfx.FrameInfo.CropH = static_cast<uint16_t>(options.height);
    params.mfx.FrameInfo.PicStruct = MFX_PICSTRUCT_PROGRESSIVE;

    status = mfx.encodeQuery(session, &params, &params);
    if (status == MFX_WRN_INCOMPATIBLE_VIDEO_PARAM) {
        status = MFX_ERR_NONE;
    }
    if (status < MFX_ERR_NONE) {
        fprintf(stderr, "anytty-screen-capture-windows: Query failed status=%d\n", status);
        mfx.close(session);
        return 8;
    }
    mfxFrameAllocRequest request = {};
    status = mfx.queryIOSurf(session, &params, &request);
    if (status < MFX_ERR_NONE) {
        fprintf(stderr, "anytty-screen-capture-windows: QueryIOSurf failed status=%d\n", status);
        mfx.close(session);
        return 9;
    }
    status = mfx.encodeInit(session, &params);
    if (status < MFX_ERR_NONE && params.mfx.CodecProfile != MFX_PROFILE_UNKNOWN) {
        params.mfx.CodecProfile = MFX_PROFILE_UNKNOWN;
        params.mfx.CodecLevel = MFX_LEVEL_UNKNOWN;
        (void)mfx.encodeQuery(session, &params, &params);
        status = mfx.encodeInit(session, &params);
    }
    if (status < MFX_ERR_NONE) {
        fprintf(stderr, "anytty-screen-capture-windows: EncodeInit failed status=%d\n", status);
        mfx.close(session);
        return 10;
    }

    request.Type = MFX_MEMTYPE_SYSTEM_MEMORY;
    if (request.NumFrameSuggested == 0) {
        request.NumFrameSuggested = 4;
    }
    if (request.NumFrameMin == 0) {
        request.NumFrameMin = 2;
    }
    mfxFrameAllocResponse response = {};
    if (pool.Alloc(&pool, &request, &response) < MFX_ERR_NONE || response.NumFrameActual == 0) {
        fprintf(stderr, "anytty-screen-capture-windows: frame allocation failed\n");
        mfx.encodeClose(session);
        mfx.close(session);
        return 11;
    }

    mfxBitstream bitstream = {};
    bitstream.MaxLength = BitstreamBufferCapacity(options.bitrateKbps);
    bitstream.Data = static_cast<mfxU8 *>(calloc(bitstream.MaxLength, 1));
    if (!bitstream.Data) {
        fprintf(stderr, "anytty-screen-capture-windows: bitstream allocation failed\n");
        mfx.encodeClose(session);
        mfx.close(session);
        return 12;
    }

    if (options.framed) {
        // Keep the access stream's framed-stream contract: the Go reader
        // checks for this magic before consuming length-prefixed units.
        if (fwrite("ATF1", 1, 4, stdout) != 4) {
            free(bitstream.Data);
            mfx.encodeClose(session);
            mfx.close(session);
            return 13;
        }
        fflush(stdout);
    }

    std::vector<uint8_t> bgra;
    std::vector<uint8_t> nv12;
    bool haveFrame = false;
    uint64_t frameIndex = 0;
    const auto frameDuration = std::chrono::microseconds(1000000 / options.fps);
    const UINT captureWaitMs = 100;
    const auto startedAt = Clock::now();

    std::atomic<bool> forceKeyframe{false};
    std::atomic<int> pendingBitrateKbps{0};
    std::thread keyframeReader([&forceKeyframe, &pendingBitrateKbps, &capture]() {
        std::string line;
        while (std::getline(std::cin, line)) {
            if (line.find("keyframe") != std::string::npos) {
                forceKeyframe.store(true);
            } else if (line.find("cursor ") != std::string::npos) {
                capture.drawHostCursor.store(line.find("cursor on") != std::string::npos);
            } else if (int kbps = ParseBitrateCommand(line); kbps > 0) {
                pendingBitrateKbps.store(kbps);
            }
        }
    });
    keyframeReader.detach();

    auto nextEncodeAt = Clock::now();
    auto lastCaptureAt = Clock::now();
    auto lastEncodeAt = Clock::now();
    uint64_t lastCaptureWallUs = 0;
    bool capturedThisPoll = false;

    while (true) {
        const auto loopStart = Clock::now();
        if (options.durationSeconds > 0 &&
            loopStart - startedAt >= std::chrono::seconds(options.durationSeconds)) {
            break;
        }
        DXGI_OUTDUPL_FRAME_INFO frameInfo = {};
        bool captured = false;
        bool gpuFrame = false;
        try {
            captured = capture.Acquire(bgra, captureWaitMs, false, gpuFrame, frameInfo, error);
        } catch (...) {
            captured = false;
        }
        capturedThisPoll = captured;
        if (captured) {
            (void)capture.MaybeSendCursorStyle(frameInfo);
        }
        const auto now = Clock::now();
        const bool changed = captured && frameInfo.LastPresentTime.QuadPart != 0;
        if (changed) {
            lastCaptureAt = now;
            lastCaptureWallUs = UnixMicros();
            ConvertBGRAtoNV12(bgra, capture.outputWidth, capture.outputHeight,
                              static_cast<uint32_t>(capture.outputWidth * 4),
                              nv12, options.width, options.height);
            haveFrame = true;
        } else if (!error.empty()) {
            fprintf(stderr, "anytty-screen-capture-windows: capture error: %s\n", error.c_str());
            error.clear();
        }
        if (!haveFrame) {
            continue;
        }
        const bool keyframeDue = forceKeyframe.exchange(false);
        const bool changeDue = changed && now >= nextEncodeAt;
        const bool heartbeatDue = !changed && !keyframeDue &&
            now - lastEncodeAt >= std::chrono::seconds(1);
        if (!changeDue && !heartbeatDue && !keyframeDue) {
            continue;
        }
        if (heartbeatDue) {
            lastCaptureAt = now;
            lastCaptureWallUs = UnixMicros();
        }

        if (int nextBitrate = pendingBitrateKbps.exchange(0); nextBitrate > 0 && mfx.encodeReset) {
            mfxVideoParam updated = params;
            ConfigureRateControl(updated.mfx, nextBitrate);
            if (mfx.encodeReset(session, &updated) >= MFX_ERR_NONE) {
                params = updated;
            }
        }
        const auto encodeStart = Clock::now();
        int index = static_cast<int>(frameIndex % response.NumFrameActual);
        mfxFrameSurface1 *surface = static_cast<mfxFrameSurface1 *>(response.mids[index]);
        CopyNV12ToSurface(nv12, options.width, options.height, surface);
        mfxSyncPoint sync = nullptr;
        mfxEncodeCtrl control = {};
        mfxEncodeCtrl *controlPtr = nullptr;
        if (keyframeDue) {
            control.FrameType = MFX_FRAMETYPE_I | MFX_FRAMETYPE_IDR;
            controlPtr = &control;
        }
        bitstream.DataOffset = 0;
        bitstream.DataLength = 0;
        status = mfx.encodeFrame(session, controlPtr, surface, &bitstream, &sync);
        if (status == MFX_ERR_NOT_ENOUGH_BUFFER && GrowBitstream(bitstream)) {
            status = mfx.encodeFrame(session, controlPtr, surface, &bitstream, &sync);
        }
        if (status < MFX_ERR_NONE && status != MFX_ERR_MORE_DATA) {
            fprintf(stderr, "anytty-screen-capture-windows: EncodeFrameAsync failed status=%d\n", status);
            break;
        }
        if (sync) {
            do {
                status = mfx.syncOperation(session, sync, 1000);
            } while (status == MFX_WRN_IN_EXECUTION);
            if (status < MFX_ERR_NONE) {
                fprintf(stderr, "anytty-screen-capture-windows: SyncOperation failed status=%d\n", status);
                break;
            }
            auto encodedAt = Clock::now();
            const uint64_t encodeWallUs = UnixMicros();
            size_t size = bitstream.DataLength;
            if (size > 0 &&
                !WriteTimedFrame(bitstream.Data + bitstream.DataOffset, size, options.framed,
                                 options.codec == "hevc", lastCaptureWallUs, encodeWallUs)) {
                break;
            }
            auto wroteAt = Clock::now();
            fprintf(stderr,
                    "anytty-screen-capture-windows frame=%llu bytes=%zu since_capture_us=%lld convert_to_encode_us=%lld encode_us=%lld write_us=%lld captured=%d\n",
                    static_cast<unsigned long long>(frameIndex),
                    size,
                    static_cast<long long>(std::chrono::duration_cast<std::chrono::microseconds>(encodeStart - lastCaptureAt).count()),
                    static_cast<long long>(std::chrono::duration_cast<std::chrono::microseconds>(encodeStart - now).count()),
                    static_cast<long long>(std::chrono::duration_cast<std::chrono::microseconds>(encodedAt - encodeStart).count()),
                    static_cast<long long>(std::chrono::duration_cast<std::chrono::microseconds>(wroteAt - encodedAt).count()),
                    capturedThisPoll ? 1 : 0);
            fflush(stdout);
        }
        ++frameIndex;
        lastEncodeAt = encodeStart;
        nextEncodeAt = lastCaptureAt + frameDuration;
    }

    free(bitstream.Data);
    mfx.encodeClose(session);
    mfx.close(session);
    return 0;
}
