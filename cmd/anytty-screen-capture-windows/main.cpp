// AnyTTY Windows native screen capture + Intel oneVPL encoder.
//
// This helper is intentionally a separate process: the Go endpoint host owns
// transport and input injection, while this process owns DXGI Desktop
// Duplication and hardware HEVC encoding. It writes framed Annex-B access
// units to stdout when -framed is set.
//
// The first revision captures with DXGI and converts BGRA to NV12 in system
// memory before handing frames to the Intel Media SDK/oneVPL encoder. The
// capture and encode timestamps are logged so the latency can be split into
// capture, encode, and transport without a stopwatch.

#define WIN32_LEAN_AND_MEAN
#define ONEVPL_EXPERIMENTAL 1
#include <windows.h>
#include <d3d10.h>
#include <d3d11.h>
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
        params.mfx.RateControlMethod = MFX_RATECONTROL_CBR;
        params.mfx.TargetKbps = options.bitrateKbps;
        params.mfx.BufferSizeInKB = std::max(256, options.bitrateKbps / 8);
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
        bitstream.MaxLength = static_cast<mfxU32>(std::max(2 * 1024 * 1024, options.bitrateKbps * 1000));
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
        params.mfx.RateControlMethod = MFX_RATECONTROL_CBR;
        params.mfx.TargetKbps = options.bitrateKbps;
        params.mfx.BufferSizeInKB = std::max(256, options.bitrateKbps / 8);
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
        if (status < 0) {
            error = "encode init failed";
            return false;
        }
        surface = pool.surfaces[0];
        surface.Info = params.mfx.FrameInfo;
        bitstream.MaxLength = static_cast<mfxU32>(std::max(2 * 1024 * 1024, options.bitrateKbps * 1000));
        bitstream.Data = static_cast<mfxU8 *>(calloc(bitstream.MaxLength, 1));
        if (!bitstream.Data) {
            error = "bitstream allocation failed";
            return false;
        }
        ready = true;
        return true;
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
        D3D11_TEXTURE2D_DESC textureDesc = {};
        textureDesc.Width = width;
        textureDesc.Height = height;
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
    options.codec = options.codec == "hevc" || options.codec == "h265" ? "hevc" : "h264";
    if (options.codec != "hevc" && options.codec != "h264") {
        error = "unsupported codec";
        return false;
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
            dstY[x] = static_cast<uint8_t>(((66 * r + 129 * g + 25 * b + 128) >> 8) + 16);
            if ((x & 1) == 0) {
                int u = ((-38 * r - 74 * g + 112 * b + 128) >> 8) + 128;
                int v = ((112 * r - 94 * g - 18 * b + 128) >> 8) + 128;
                dstUV[x] = static_cast<uint8_t>(u < 0 ? 0 : (u > 255 ? 255 : u));
                dstUV[x + 1] = static_cast<uint8_t>(v < 0 ? 0 : (v > 255 ? 255 : v));
            }
        }
    }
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
    std::thread keyframeReader([&forceKeyframe, &capture]() {
        std::string line;
        while (std::getline(std::cin, line)) {
            if (line.find("keyframe") != std::string::npos) {
                forceKeyframe.store(true);
            } else if (line.find("cursor ") != std::string::npos) {
                capture.drawHostCursor.store(line.find("cursor on") != std::string::npos);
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
    fprintf(stderr,
            "anytty-screen-capture-windows capture_ready src=%dx%d out=%dx%d fps=%d bitrate=%d codec=%s\n",
            capture.outputWidth, capture.outputHeight, options.width, options.height,
            options.fps, options.bitrateKbps, options.codec.c_str());
    if (!capture.InitVideo(options.width, options.height, options.fps, error)) {
        fprintf(stderr, "anytty-screen-capture-windows: D3D11 video setup failed: %s\n", error.c_str());
        return 14;
    }
    MfxDirect legacyDirect;
    if (legacyDirect.Configure(options, capture.device, capture.nv12EncoderTexture, error)) {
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
    params.mfx.RateControlMethod = MFX_RATECONTROL_CBR;
    params.mfx.TargetKbps = options.bitrateKbps;
    params.mfx.BufferSizeInKB = std::max(256, options.bitrateKbps / 8);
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
    bitstream.MaxLength = static_cast<mfxU32>(std::max(2 * 1024 * 1024, options.bitrateKbps * 1000));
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
    std::thread keyframeReader([&forceKeyframe, &capture]() {
        std::string line;
        while (std::getline(std::cin, line)) {
            if (line.find("keyframe") != std::string::npos) {
                forceKeyframe.store(true);
            } else if (line.find("cursor ") != std::string::npos) {
                capture.drawHostCursor.store(line.find("cursor on") != std::string::npos);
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

        const auto encodeStart = Clock::now();
        int index = static_cast<int>(frameIndex % response.NumFrameActual);
        mfxFrameSurface1 *surface = static_cast<mfxFrameSurface1 *>(response.mids[index]);
        memcpy(surface->Data.Y, nv12.data(),
               static_cast<size_t>(options.width) * options.height);
        memcpy(surface->Data.UV, nv12.data() + static_cast<size_t>(options.width) * options.height,
               static_cast<size_t>(options.width) * options.height / 2);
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
