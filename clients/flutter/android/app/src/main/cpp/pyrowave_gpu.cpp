// Full-GPU PyroWave presentation for Android.
//
// Design notes:
// - pyrowave_create_default_device() creates a Vulkan instance without surface
//   extensions, so it cannot own an Android swapchain. This file creates its
//   own VkInstance/VkDevice (VK_KHR_surface, VK_KHR_android_surface,
//   VK_KHR_swapchain) and gives that device to PyroWave through
//   pyrowave_create_device(). PyroWave then records compute/render work into an
//   AnyTTY command buffer via pyrowave_device_set_command_buffer().
// - The decoder writes three R8 UNORM images (luma + two chroma planes) on the
//   GPU. A fullscreen triangle samples them with the same full-range BT.601
//   conversion as the CPU fallback and renders directly into the SurfaceView
//   swapchain. There is no CPU YUV readback and no RGBA staging buffer.
// - Two frame contexts (two sets of plane images + command buffers) let the
//   CPU stay one frame ahead while fences protect resource reuse.
// - Any initialization failure returns nullptr; the JNI layer then uses the
//   existing CPU path.

#include "pyrowave_gpu.h"

#include <android/log.h>
#include <dlfcn.h>
#include <vulkan/vulkan.h>
#include <vulkan/vulkan_android.h>

#include <algorithm>
#include <cstring>
#include <string>
#include <vector>

#include "pyrowave.h"
#include "shaders/present_shaders.h"

#define LOG_TAG "AnyTTY/PyroWaveGpu"
#define LOGI(...) __android_log_print(ANDROID_LOG_INFO, LOG_TAG, __VA_ARGS__)
#define LOGW(...) __android_log_print(ANDROID_LOG_WARN, LOG_TAG, __VA_ARGS__)
#define LOGE(...) __android_log_print(ANDROID_LOG_ERROR, LOG_TAG, __VA_ARGS__)

namespace anytty {
namespace {

constexpr uint32_t kFramesInFlight = 2;

// Vulkan entry points. They are resolved through the loader at runtime so the
// APK still loads on Android versions that do not export Vulkan 1.3 symbols.
#define ANYTTY_VK_GLOBAL_FUNCS(X)          \
    X(vkCreateInstance)                    \
    X(vkEnumerateInstanceExtensionProperties) \
    X(vkEnumerateInstanceVersion)

#define ANYTTY_VK_INSTANCE_FUNCS(X)            \
    X(vkDestroyInstance)                       \
    X(vkEnumeratePhysicalDevices)              \
    X(vkEnumerateDeviceExtensionProperties)    \
    X(vkGetPhysicalDeviceProperties)           \
    X(vkGetPhysicalDeviceMemoryProperties)     \
    X(vkGetPhysicalDeviceQueueFamilyProperties) \
    X(vkGetPhysicalDeviceFeatures2)            \
    X(vkGetPhysicalDeviceSurfaceSupportKHR)    \
    X(vkGetPhysicalDeviceSurfaceCapabilitiesKHR) \
    X(vkGetPhysicalDeviceSurfaceFormatsKHR)    \
    X(vkGetPhysicalDeviceSurfacePresentModesKHR) \
    X(vkCreateDevice)                          \
    X(vkCreateAndroidSurfaceKHR)               \
    X(vkDestroySurfaceKHR)                     \
    X(vkGetDeviceProcAddr)

#define ANYTTY_VK_DEVICE_FUNCS(X)              \
    X(vkDestroyDevice)                         \
    X(vkGetDeviceQueue)                        \
    X(vkDeviceWaitIdle)                        \
    X(vkQueueWaitIdle)                         \
    X(vkCreateSwapchainKHR)                    \
    X(vkDestroySwapchainKHR)                   \
    X(vkGetSwapchainImagesKHR)                 \
    X(vkAcquireNextImageKHR)                   \
    X(vkQueuePresentKHR)                       \
    X(vkCreateSemaphore)                       \
    X(vkDestroySemaphore)                      \
    X(vkCreateFence)                           \
    X(vkDestroyFence)                          \
    X(vkWaitForFences)                         \
    X(vkResetFences)                           \
    X(vkQueueSubmit)                           \
    X(vkCreateCommandPool)                     \
    X(vkDestroyCommandPool)                    \
    X(vkAllocateCommandBuffers)                \
    X(vkResetCommandPool)                      \
    X(vkBeginCommandBuffer)                    \
    X(vkEndCommandBuffer)                      \
    X(vkCmdPipelineBarrier)                    \
    X(vkCreateImage)                           \
    X(vkDestroyImage)                          \
    X(vkGetImageMemoryRequirements)            \
    X(vkAllocateMemory)                        \
    X(vkFreeMemory)                            \
    X(vkBindImageMemory)                       \
    X(vkCreateImageView)                       \
    X(vkDestroyImageView)                      \
    X(vkCreateSampler)                         \
    X(vkDestroySampler)                        \
    X(vkCreateDescriptorSetLayout)             \
    X(vkDestroyDescriptorSetLayout)            \
    X(vkCreateDescriptorPool)                  \
    X(vkDestroyDescriptorPool)                 \
    X(vkAllocateDescriptorSets)                \
    X(vkUpdateDescriptorSets)                  \
    X(vkCreateShaderModule)                    \
    X(vkDestroyShaderModule)                   \
    X(vkCreatePipelineLayout)                  \
    X(vkDestroyPipelineLayout)                 \
    X(vkCreateGraphicsPipelines)               \
    X(vkDestroyPipeline)                       \
    X(vkCmdBeginRendering)                     \
    X(vkCmdEndRendering)                       \
    X(vkCmdBindPipeline)                       \
    X(vkCmdBindDescriptorSets)                 \
    X(vkCmdSetViewport)                        \
    X(vkCmdSetScissor)                         \
    X(vkCmdDraw)                               \
    X(vkCreateQueryPool)                       \
    X(vkDestroyQueryPool)                      \
    X(vkCmdResetQueryPool)                     \
    X(vkCmdWriteTimestamp)                     \
    X(vkGetQueryPoolResults)

struct VkApi {
#define ANYTTY_DECLARE(name) PFN_##name name = nullptr;
    ANYTTY_VK_GLOBAL_FUNCS(ANYTTY_DECLARE)
    ANYTTY_VK_INSTANCE_FUNCS(ANYTTY_DECLARE)
    ANYTTY_VK_DEVICE_FUNCS(ANYTTY_DECLARE)
#undef ANYTTY_DECLARE
};

bool load_global(VkApi& api, PFN_vkGetInstanceProcAddr gipa) {
#define ANYTTY_LOAD(name)                                             \
    api.name = reinterpret_cast<PFN_##name>(gipa(nullptr, #name));    \
    if (!api.name) {                                                  \
        LOGE("missing Vulkan entry point %s", #name);                 \
        return false;                                                 \
    }
    ANYTTY_VK_GLOBAL_FUNCS(ANYTTY_LOAD)
#undef ANYTTY_LOAD
    return true;
}

bool load_instance(VkApi& api, PFN_vkGetInstanceProcAddr gipa, VkInstance instance) {
#define ANYTTY_LOAD(name)                                                \
    api.name = reinterpret_cast<PFN_##name>(gipa(instance, #name));      \
    if (!api.name) {                                                     \
        LOGE("missing Vulkan instance entry point %s", #name);           \
        return false;                                                    \
    }
    ANYTTY_VK_INSTANCE_FUNCS(ANYTTY_LOAD)
#undef ANYTTY_LOAD
    return true;
}

bool load_device(VkApi& api, PFN_vkGetDeviceProcAddr gdpa, VkDevice device) {
#define ANYTTY_LOAD(name)                                              \
    api.name = reinterpret_cast<PFN_##name>(gdpa(device, #name));      \
    if (!api.name) {                                                   \
        LOGE("missing Vulkan device entry point %s", #name);           \
        return false;                                                  \
    }
    ANYTTY_VK_DEVICE_FUNCS(ANYTTY_LOAD)
#undef ANYTTY_LOAD
    return true;
}

uint32_t find_memory_type(const VkPhysicalDeviceMemoryProperties& props, uint32_t bits,
                          VkMemoryPropertyFlags required) {
    for (uint32_t i = 0; i < props.memoryTypeCount; ++i) {
        if ((bits & (1u << i)) &&
            (props.memoryTypes[i].propertyFlags & required) == required) {
            return i;
        }
    }
    return UINT32_MAX;
}

}  // namespace

struct PyroWaveGpuPresenter {
    int width = 0;
    int height = 0;
    ANativeWindow* window = nullptr;
    std::string last_error;

    void* vulkan_library = nullptr;
    PFN_vkGetInstanceProcAddr gipa = nullptr;
    VkApi api;

    // Create infos must stay alive for as long as the PyroWave device, which
    // keeps pointers into them.
    VkApplicationInfo app_info{};
    const char* instance_extensions[2] = {nullptr, nullptr};
    VkInstanceCreateInfo instance_ci{};
    VkPhysicalDeviceFeatures2 features2{};
    VkPhysicalDeviceVulkan11Features features11{};
    VkPhysicalDeviceVulkan12Features features12{};
    VkPhysicalDeviceVulkan13Features features13{};
    float queue_priority = 1.0f;
    VkDeviceQueueCreateInfo queue_ci{};
    const char* device_extensions[1] = {VK_KHR_SWAPCHAIN_EXTENSION_NAME};
    VkDeviceCreateInfo device_ci{};
    pyrowave_device_create_queue_info pyro_queue{};

    VkInstance instance = VK_NULL_HANDLE;
    VkPhysicalDevice physical_device = VK_NULL_HANDLE;
    VkDevice device = VK_NULL_HANDLE;
    VkSurfaceKHR surface = VK_NULL_HANDLE;
    uint32_t queue_family = 0;
    VkQueue queue = VK_NULL_HANDLE;
    VkPhysicalDeviceMemoryProperties memory_props{};
    VkPhysicalDeviceLimits limits{};
    uint32_t timestamp_valid_bits = 0;

    pyrowave_device pyro_device = nullptr;
    pyrowave_decoder decoder = nullptr;
    bool fragment_path = false;

    VkSwapchainKHR swapchain = VK_NULL_HANDLE;
    VkFormat swapchain_format = VK_FORMAT_UNDEFINED;
    VkColorSpaceKHR swapchain_color_space = VK_COLOR_SPACE_SRGB_NONLINEAR_KHR;
    VkExtent2D swapchain_extent{};
    VkPresentModeKHR present_mode = VK_PRESENT_MODE_FIFO_KHR;
    std::vector<VkImage> swapchain_images;
    std::vector<VkImageView> swapchain_views;

    VkSampler sampler = VK_NULL_HANDLE;
    VkDescriptorSetLayout descriptor_layout = VK_NULL_HANDLE;
    VkDescriptorPool descriptor_pool = VK_NULL_HANDLE;
    VkPipelineLayout pipeline_layout = VK_NULL_HANDLE;
    VkPipeline pipeline = VK_NULL_HANDLE;
    VkQueryPool query_pool = VK_NULL_HANDLE;

    struct Frame {
        VkCommandPool command_pool = VK_NULL_HANDLE;
        VkCommandBuffer command_buffer = VK_NULL_HANDLE;
        VkFence fence = VK_NULL_HANDLE;
        VkSemaphore acquire_semaphore = VK_NULL_HANDLE;
        VkSemaphore present_semaphore = VK_NULL_HANDLE;
        VkImage planes[3] = {VK_NULL_HANDLE, VK_NULL_HANDLE, VK_NULL_HANDLE};
        VkDeviceMemory plane_memory[3] = {
            VK_NULL_HANDLE, VK_NULL_HANDLE, VK_NULL_HANDLE};
        VkImageView plane_views[3] = {
            VK_NULL_HANDLE, VK_NULL_HANDLE, VK_NULL_HANDLE};
        VkDescriptorSet descriptor_set = VK_NULL_HANDLE;
        bool planes_initialized = false;
        bool query_pending = false;
    };
    Frame frames[kFramesInFlight];
    uint32_t frame_slot = 0;
    uint32_t plane_width[3] = {0, 0, 0};
    uint32_t plane_height[3] = {0, 0, 0};
    bool healthy = false;
    bool swapchain_dirty = false;
    // SurfaceView can change its transform (for example when the activity
    // enters immersive mode) after the initial frame.  Keep retrying a
    // recreate for a short grace period before declaring the GPU path dead.
    int swapchain_failures = 0;
    double last_gpu_ms = -1.0;
    uint64_t submitted_frames = 0;

    ~PyroWaveGpuPresenter();

    bool fail(const char* message) {
        last_error = message;
        LOGE("%s", message);
        return false;
    }

    bool init();
    bool create_instance();
    bool create_surface();
    bool pick_physical_device();
    bool create_device();
    bool create_pyrowave_device();
    bool create_decoder();
    bool create_swapchain();
    bool create_frame_resources(Frame& frame);
    bool create_plane_images(Frame& frame);
    bool create_descriptors();
    bool create_pipeline();
    bool create_sync_objects(Frame& frame);
    bool recreate_swapchain();
    bool present(const PyroWaveGpuPacket* packets, size_t packet_count);
    bool record_frame(uint32_t image_index, Frame& frame);
    bool submit_frame(uint32_t image_index, Frame& frame);
    void retire_frame(Frame& frame);
    void destroy_swapchain();
    void destroy_frame(Frame& frame);
    void destroy();
};

PyroWaveGpuPresenter::~PyroWaveGpuPresenter() { destroy(); }

bool PyroWaveGpuPresenter::init() {
    vulkan_library = dlopen("libvulkan.so.1", RTLD_NOW | RTLD_LOCAL);
    if (!vulkan_library) {
        vulkan_library = dlopen("libvulkan.so", RTLD_NOW | RTLD_LOCAL);
    }
    if (!vulkan_library) {
        return fail("libvulkan is unavailable");
    }
    gipa = reinterpret_cast<PFN_vkGetInstanceProcAddr>(
        dlsym(vulkan_library, "vkGetInstanceProcAddr"));
    if (!gipa) {
        return fail("vkGetInstanceProcAddr is unavailable");
    }
    if (!load_global(api, gipa)) {
        return fail("Vulkan global entry points are incomplete");
    }
    if (!create_instance()) return false;
    if (!create_surface()) return false;
    if (!create_device()) return false;
    if (!create_pyrowave_device()) return false;
    if (!create_decoder()) return false;
    if (!create_swapchain()) return false;
    for (auto& frame : frames) {
        if (!create_frame_resources(frame) || !create_sync_objects(frame)) return false;
    }
    if (!create_descriptors()) return false;
    if (!create_pipeline()) return false;
    healthy = true;
    LOGI("Vulkan PyroWave ready %dx%d fragment=%d swapchain=%dx%d format=%d mode=%d",
         width, height, fragment_path ? 1 : 0, swapchain_extent.width,
         swapchain_extent.height, static_cast<int>(swapchain_format),
         static_cast<int>(present_mode));
    return true;
}

bool PyroWaveGpuPresenter::create_instance() {
    app_info.sType = VK_STRUCTURE_TYPE_APPLICATION_INFO;
    app_info.pApplicationName = "AnyTTY PyroWave";
    app_info.applicationVersion = VK_MAKE_VERSION(1, 0, 0);
    app_info.pEngineName = "AnyTTY";
    app_info.engineVersion = VK_MAKE_VERSION(1, 0, 0);
    // Vulkan 1.3 is the minimum for PyroWave's subgroup-size control path.
    app_info.apiVersion = VK_API_VERSION_1_3;

    instance_extensions[0] = VK_KHR_SURFACE_EXTENSION_NAME;
    instance_extensions[1] = VK_KHR_ANDROID_SURFACE_EXTENSION_NAME;

    instance_ci = {};
    instance_ci.sType = VK_STRUCTURE_TYPE_INSTANCE_CREATE_INFO;
    instance_ci.pApplicationInfo = &app_info;
    instance_ci.enabledExtensionCount = 2;
    instance_ci.ppEnabledExtensionNames = instance_extensions;

    const VkResult result = api.vkCreateInstance(&instance_ci, nullptr, &instance);
    if (result != VK_SUCCESS) {
        LOGE("vkCreateInstance(Vulkan 1.3 + Android surface) failed: %d", result);
        return false;
    }
    if (!load_instance(api, gipa, instance)) {
        return fail("Vulkan instance entry points are incomplete");
    }
    return true;
}

bool PyroWaveGpuPresenter::pick_physical_device() {
    uint32_t count = 0;
    if (api.vkEnumeratePhysicalDevices(instance, &count, nullptr) != VK_SUCCESS || count == 0) {
        return fail("no Vulkan physical devices");
    }
    std::vector<VkPhysicalDevice> devices(count);
    if (api.vkEnumeratePhysicalDevices(instance, &count, devices.data()) != VK_SUCCESS) {
        return fail("vkEnumeratePhysicalDevices failed");
    }

    uint32_t chosen_family = UINT32_MAX;
    for (VkPhysicalDevice candidate : devices) {
        VkPhysicalDeviceProperties props{};
        api.vkGetPhysicalDeviceProperties(candidate, &props);
        if (props.apiVersion < VK_API_VERSION_1_3) {
            LOGW("skipping %s: Vulkan %u.%u < 1.3", props.deviceName,
                 VK_VERSION_MAJOR(props.apiVersion), VK_VERSION_MINOR(props.apiVersion));
            continue;
        }

        uint32_t family_count = 0;
        api.vkGetPhysicalDeviceQueueFamilyProperties(candidate, &family_count, nullptr);
        std::vector<VkQueueFamilyProperties> families(family_count);
        api.vkGetPhysicalDeviceQueueFamilyProperties(candidate, &family_count, families.data());

        uint32_t family = UINT32_MAX;
        for (uint32_t i = 0; i < family_count; ++i) {
            if ((families[i].queueFlags & VK_QUEUE_GRAPHICS_BIT) == 0 ||
                families[i].queueCount == 0) {
                continue;
            }
            VkBool32 present = VK_FALSE;
            if (api.vkGetPhysicalDeviceSurfaceSupportKHR(candidate, i, surface, &present) !=
                    VK_SUCCESS ||
                present != VK_TRUE) {
                continue;
            }
            family = i;
            break;
        }
        if (family == UINT32_MAX) {
            LOGW("skipping %s: no graphics+present queue family", props.deviceName);
            continue;
        }

        uint32_t ext_count = 0;
        api.vkEnumerateDeviceExtensionProperties(candidate, nullptr, &ext_count, nullptr);
        std::vector<VkExtensionProperties> extensions(ext_count);
        api.vkEnumerateDeviceExtensionProperties(candidate, nullptr, &ext_count,
                                                 extensions.data());
        bool has_swapchain = false;
        for (const auto& ext : extensions) {
            if (std::strcmp(ext.extensionName, VK_KHR_SWAPCHAIN_EXTENSION_NAME) == 0) {
                has_swapchain = true;
                break;
            }
        }
        if (!has_swapchain) {
            LOGW("skipping %s: VK_KHR_swapchain unavailable", props.deviceName);
            continue;
        }

        physical_device = candidate;
        chosen_family = family;
        api.vkGetPhysicalDeviceMemoryProperties(candidate, &memory_props);
        limits = props.limits;
        LOGI("selected Vulkan GPU %s (api %u.%u) family=%u", props.deviceName,
             VK_VERSION_MAJOR(props.apiVersion), VK_VERSION_MINOR(props.apiVersion), family);
        break;
    }
    if (physical_device == VK_NULL_HANDLE) {
        return fail("no Vulkan 1.3 GPU with Android surface support");
    }
    queue_family = chosen_family;

    // The Android surface itself must be created after the instance but before
    // queue-present queries.
    return true;
}

bool PyroWaveGpuPresenter::create_surface() {
    // The SurfaceView is laid out in Flutter logical pixels, which can be much
    // larger than the video. Pin the native buffer geometry to the negotiated
    // stream size before WSI queries currentExtent so the swapchain does not
    // allocate 3.7K-class buffers for a 720p stream. SurfaceFlinger scales the
    // buffer to the platform-view bounds exactly like the MediaCodec path.
    LOGI("native window before geometry: %dx%d", ANativeWindow_getWidth(window),
         ANativeWindow_getHeight(window));
    ANativeWindow_setBuffersGeometry(window, width, height, WINDOW_FORMAT_RGBA_8888);
    LOGI("native window after geometry: %dx%d", ANativeWindow_getWidth(window),
         ANativeWindow_getHeight(window));

    VkAndroidSurfaceCreateInfoKHR surface_ci{};
    surface_ci.sType = VK_STRUCTURE_TYPE_ANDROID_SURFACE_CREATE_INFO_KHR;
    surface_ci.window = window;
    const VkResult result =
        api.vkCreateAndroidSurfaceKHR(instance, &surface_ci, nullptr, &surface);
    if (result != VK_SUCCESS) {
        LOGE("vkCreateAndroidSurfaceKHR failed: %d", result);
        return false;
    }
    return true;
}

bool PyroWaveGpuPresenter::create_device() {
    // Select a GPU now that queue-present support can be queried against the
    // Android surface.
    if (!pick_physical_device()) return false;

    VkResult result = VK_SUCCESS;
    uint32_t family_count = 0;
    api.vkGetPhysicalDeviceQueueFamilyProperties(physical_device, &family_count, nullptr);
    std::vector<VkQueueFamilyProperties> families(family_count);
    api.vkGetPhysicalDeviceQueueFamilyProperties(physical_device, &family_count, families.data());
    timestamp_valid_bits = families[queue_family].timestampValidBits;

    VkPhysicalDeviceFeatures2 supported_features{};
    supported_features.sType = VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_FEATURES_2;
    VkPhysicalDeviceVulkan11Features supported11{};
    supported11.sType = VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_VULKAN_1_1_FEATURES;
    VkPhysicalDeviceVulkan12Features supported12{};
    supported12.sType = VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_VULKAN_1_2_FEATURES;
    VkPhysicalDeviceVulkan13Features supported13{};
    supported13.sType = VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_VULKAN_1_3_FEATURES;
    supported_features.pNext = &supported11;
    supported11.pNext = &supported12;
    supported12.pNext = &supported13;
    api.vkGetPhysicalDeviceFeatures2(physical_device, &supported_features);

    if (supported13.subgroupSizeControl != VK_TRUE ||
        supported13.computeFullSubgroups != VK_TRUE) {
        return fail("GPU lacks Vulkan 1.3 subgroup size control");
    }
    if (supported13.dynamicRendering != VK_TRUE ||
        supported13.synchronization2 != VK_TRUE) {
        return fail("GPU lacks dynamic rendering/synchronization2");
    }

    // Enable the core feature set. PyroWave's decoder uses subgroup operations,
    // 8-bit storage for the compute path and R8 storage images; the fragment
    // path on Adreno uses color attachments. Keep robustBufferAccess off to
    // avoid overhead; nothing in this path depends on it.
    features2 = {};
    features2.sType = VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_FEATURES_2;
    features2.features = supported_features.features;
    features2.features.robustBufferAccess = VK_FALSE;

    features11 = {};
    features11.sType = VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_VULKAN_1_1_FEATURES;
    features11.storageBuffer16BitAccess = supported11.storageBuffer16BitAccess;
    features11.uniformAndStorageBuffer16BitAccess =
        supported11.uniformAndStorageBuffer16BitAccess;
    features11.storagePushConstant16 = supported11.storagePushConstant16;
    features11.shaderDrawParameters = supported11.shaderDrawParameters;

    features12 = {};
    features12.sType = VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_VULKAN_1_2_FEATURES;
    features12.storageBuffer8BitAccess = supported12.storageBuffer8BitAccess;
    features12.uniformAndStorageBuffer8BitAccess =
        supported12.uniformAndStorageBuffer8BitAccess;
    features12.shaderFloat16 = supported12.shaderFloat16;
    features12.shaderInt8 = supported12.shaderInt8;
    features12.scalarBlockLayout = supported12.scalarBlockLayout;
    features12.bufferDeviceAddress = supported12.bufferDeviceAddress;
    features12.timelineSemaphore = supported12.timelineSemaphore;

    features13 = {};
    features13.sType = VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_VULKAN_1_3_FEATURES;
    features13.subgroupSizeControl = VK_TRUE;
    features13.computeFullSubgroups = VK_TRUE;
    features13.synchronization2 = VK_TRUE;
    features13.dynamicRendering = VK_TRUE;
    features13.shaderDemoteToHelperInvocation =
        supported13.shaderDemoteToHelperInvocation;

    features2.pNext = &features11;
    features11.pNext = &features12;
    features12.pNext = &features13;
    features13.pNext = nullptr;

    queue_ci = {};
    queue_ci.sType = VK_STRUCTURE_TYPE_DEVICE_QUEUE_CREATE_INFO;
    queue_ci.queueFamilyIndex = queue_family;
    queue_ci.queueCount = 1;
    queue_ci.pQueuePriorities = &queue_priority;

    device_ci = {};
    device_ci.sType = VK_STRUCTURE_TYPE_DEVICE_CREATE_INFO;
    device_ci.pNext = &features2;
    device_ci.queueCreateInfoCount = 1;
    device_ci.pQueueCreateInfos = &queue_ci;
    device_ci.enabledExtensionCount = 1;
    device_ci.ppEnabledExtensionNames = device_extensions;

    result = api.vkCreateDevice(physical_device, &device_ci, nullptr, &device);
    if (result != VK_SUCCESS) {
        LOGE("vkCreateDevice failed: %d", result);
        return false;
    }
    if (!load_device(api, api.vkGetDeviceProcAddr, device)) {
        return fail("Vulkan device entry points are incomplete");
    }
    api.vkGetDeviceQueue(device, queue_family, 0, &queue);
    if (!queue) {
        return fail("vkGetDeviceQueue returned no queue");
    }
    return true;
}

bool PyroWaveGpuPresenter::create_pyrowave_device() {
    pyrowave_device_create_info info{};
    info.GetInstanceProcAddr = gipa;
    info.instance = instance;
    info.physical_device = physical_device;
    info.device = device;
    info.instance_create_info = &instance_ci;
    info.device_create_info = &device_ci;
    pyro_queue.queue = queue;
    pyro_queue.familyIndex = queue_family;
    pyro_queue.index = 0;
    info.queue_info = &pyro_queue;
    info.queue_info_count = 1;

    const pyrowave_result result = pyrowave_create_device(&info, &pyro_device);
    if (result != PYROWAVE_SUCCESS || !pyro_device) {
        LOGE("pyrowave_create_device failed: %d", result);
        return false;
    }
    pyrowave_device_set_queue_type(pyro_device, VK_QUEUE_GRAPHICS_BIT);
    return true;
}

bool PyroWaveGpuPresenter::create_decoder() {
    pyrowave_decoder_create_info info{};
    info.device = pyro_device;
    info.width = width;
    info.height = height;
    info.chroma = PYROWAVE_CHROMA_SUBSAMPLING_420;
    info.fragment_path = pyrowave_decoder_device_prefers_fragment_path(pyro_device);
    const pyrowave_result result = pyrowave_decoder_create(&info, &decoder);
    if (result != PYROWAVE_SUCCESS || !decoder) {
        LOGE("pyrowave_decoder_create on borrowed Vulkan device failed: %d", result);
        return false;
    }
    fragment_path = info.fragment_path;
    plane_width[0] = static_cast<uint32_t>(width);
    plane_height[0] = static_cast<uint32_t>(height);
    plane_width[1] = static_cast<uint32_t>(width / 2);
    plane_height[1] = static_cast<uint32_t>(height / 2);
    plane_width[2] = static_cast<uint32_t>(width / 2);
    plane_height[2] = static_cast<uint32_t>(height / 2);
    return true;
}

bool PyroWaveGpuPresenter::create_swapchain() {
    VkSurfaceCapabilitiesKHR caps{};
    VkResult result =
        api.vkGetPhysicalDeviceSurfaceCapabilitiesKHR(physical_device, surface, &caps);
    if (result != VK_SUCCESS) {
        LOGE("vkGetPhysicalDeviceSurfaceCapabilitiesKHR failed: %d", result);
        return false;
    }

    uint32_t format_count = 0;
    api.vkGetPhysicalDeviceSurfaceFormatsKHR(physical_device, surface, &format_count, nullptr);
    if (format_count == 0) {
        return fail("surface reports no Vulkan formats");
    }
    std::vector<VkSurfaceFormatKHR> formats(format_count);
    api.vkGetPhysicalDeviceSurfaceFormatsKHR(physical_device, surface, &format_count,
                                             formats.data());

    VkSurfaceFormatKHR chosen = formats[0];
    bool found = false;
    const VkFormat preferred[] = {
        VK_FORMAT_R8G8B8A8_UNORM,
        VK_FORMAT_B8G8R8A8_UNORM,
        VK_FORMAT_R8G8B8A8_SRGB,
        VK_FORMAT_B8G8R8A8_SRGB,
    };
    for (VkFormat wanted : preferred) {
        for (const auto& candidate : formats) {
            if (candidate.format == wanted) {
                chosen = candidate;
                found = true;
                break;
            }
        }
        if (found) break;
    }
    if (!found) {
        for (const auto& candidate : formats) {
            if (candidate.colorSpace == VK_COLOR_SPACE_SRGB_NONLINEAR_KHR) {
                chosen = candidate;
                found = true;
                break;
            }
        }
    }
    if (!found) chosen = formats[0];

    uint32_t mode_count = 0;
    api.vkGetPhysicalDeviceSurfacePresentModesKHR(physical_device, surface, &mode_count, nullptr);
    std::vector<VkPresentModeKHR> modes(mode_count);
    if (mode_count > 0) {
        api.vkGetPhysicalDeviceSurfacePresentModesKHR(physical_device, surface, &mode_count,
                                                      modes.data());
    }
    present_mode = VK_PRESENT_MODE_FIFO_KHR;
    for (VkPresentModeKHR mode : modes) {
        if (mode == VK_PRESENT_MODE_MAILBOX_KHR) {
            present_mode = mode;
            break;
        }
    }

    VkExtent2D extent = caps.currentExtent;
    LOGI("surface caps extent=%ux%u min=%ux%u max=%ux%u transform=0x%x transforms=0x%x",
         caps.currentExtent.width, caps.currentExtent.height, caps.minImageExtent.width,
         caps.minImageExtent.height, caps.maxImageExtent.width, caps.maxImageExtent.height,
         static_cast<unsigned>(caps.currentTransform),
         static_cast<unsigned>(caps.supportedTransforms));
    if (extent.width == UINT32_MAX || extent.height == UINT32_MAX) {
        extent.width = static_cast<uint32_t>(std::max(1, ANativeWindow_getWidth(window)));
        extent.height = static_cast<uint32_t>(std::max(1, ANativeWindow_getHeight(window)));
        extent.width = std::clamp(extent.width, caps.minImageExtent.width,
                                  caps.maxImageExtent.width);
        extent.height = std::clamp(extent.height, caps.minImageExtent.height,
                                   caps.maxImageExtent.height);
    }
    if (extent.width == 0 || extent.height == 0) {
        return fail("surface has a zero-sized swapchain extent");
    }

    uint32_t image_count = caps.minImageCount + 1;
    if (caps.maxImageCount > 0) image_count = std::min(image_count, caps.maxImageCount);
    // Two in-flight frames need at least two images; the SurfaceView usually
    // reports three. Ask for one more than the minimum to avoid stalls.
    image_count = std::max(image_count, kFramesInFlight);

    VkCompositeAlphaFlagBitsKHR composite = VK_COMPOSITE_ALPHA_OPAQUE_BIT_KHR;
    if ((caps.supportedCompositeAlpha & VK_COMPOSITE_ALPHA_OPAQUE_BIT_KHR) == 0) {
        composite = VK_COMPOSITE_ALPHA_INHERIT_BIT_KHR;
    }

    VkSwapchainCreateInfoKHR ci{};
    ci.sType = VK_STRUCTURE_TYPE_SWAPCHAIN_CREATE_INFO_KHR;
    ci.surface = surface;
    ci.minImageCount = image_count;
    ci.imageFormat = chosen.format;
    ci.imageColorSpace = chosen.colorSpace;
    ci.imageExtent = extent;
    ci.imageArrayLayers = 1;
    ci.imageUsage = VK_IMAGE_USAGE_COLOR_ATTACHMENT_BIT;
    ci.imageSharingMode = VK_SHARING_MODE_EXCLUSIVE;
    // The shader renders in the desktop's natural landscape orientation.  If
    // we ask WSI to apply SurfaceView's current rotation, Android composites
    // the already-landscape image sideways (and the aspect ratio looks
    // compressed).  Identity is supported by Adreno; fall back only when a
    // driver cannot present it.
    ci.preTransform =
        (caps.supportedTransforms & VK_SURFACE_TRANSFORM_IDENTITY_BIT_KHR)
            ? VK_SURFACE_TRANSFORM_IDENTITY_BIT_KHR
            : caps.currentTransform;
    ci.compositeAlpha = composite;
    ci.presentMode = present_mode;
    ci.clipped = VK_TRUE;
    ci.oldSwapchain = swapchain;
    ci.queueFamilyIndexCount = 1;
    ci.pQueueFamilyIndices = &queue_family;

    VkSwapchainKHR new_swapchain = VK_NULL_HANDLE;
    result = api.vkCreateSwapchainKHR(device, &ci, nullptr, &new_swapchain);
    if (result != VK_SUCCESS) {
        LOGE("vkCreateSwapchainKHR failed: %d", result);
        return false;
    }

    destroy_swapchain();
    swapchain = new_swapchain;
    swapchain_format = chosen.format;
    swapchain_color_space = chosen.colorSpace;
    swapchain_extent = extent;

    uint32_t actual_count = 0;
    api.vkGetSwapchainImagesKHR(device, swapchain, &actual_count, nullptr);
    swapchain_images.resize(actual_count);
    api.vkGetSwapchainImagesKHR(device, swapchain, &actual_count, swapchain_images.data());
    swapchain_views.resize(actual_count, VK_NULL_HANDLE);
    for (uint32_t i = 0; i < actual_count; ++i) {
        VkImageViewCreateInfo view_ci{};
        view_ci.sType = VK_STRUCTURE_TYPE_IMAGE_VIEW_CREATE_INFO;
        view_ci.image = swapchain_images[i];
        view_ci.viewType = VK_IMAGE_VIEW_TYPE_2D;
        view_ci.format = swapchain_format;
        view_ci.components = {
            VK_COMPONENT_SWIZZLE_IDENTITY, VK_COMPONENT_SWIZZLE_IDENTITY,
            VK_COMPONENT_SWIZZLE_IDENTITY, VK_COMPONENT_SWIZZLE_IDENTITY};
        view_ci.subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
        view_ci.subresourceRange.levelCount = 1;
        view_ci.subresourceRange.layerCount = 1;
        result = api.vkCreateImageView(device, &view_ci, nullptr, &swapchain_views[i]);
        if (result != VK_SUCCESS) {
            LOGE("swapchain vkCreateImageView failed: %d", result);
            return false;
        }
    }
    LOGI("swapchain %ux%u images=%u format=%d mode=%d", extent.width, extent.height,
         actual_count, static_cast<int>(swapchain_format), static_cast<int>(present_mode));
    return true;
}

bool PyroWaveGpuPresenter::create_plane_images(Frame& frame) {
    for (int plane = 0; plane < 3; ++plane) {
        VkImageCreateInfo ci{};
        ci.sType = VK_STRUCTURE_TYPE_IMAGE_CREATE_INFO;
        ci.imageType = VK_IMAGE_TYPE_2D;
        ci.format = VK_FORMAT_R8_UNORM;
        ci.extent = {plane_width[plane], plane_height[plane], 1};
        ci.mipLevels = 1;
        ci.arrayLayers = 1;
        ci.samples = VK_SAMPLE_COUNT_1_BIT;
        ci.tiling = VK_IMAGE_TILING_OPTIMAL;
        ci.usage = VK_IMAGE_USAGE_SAMPLED_BIT |
                   (fragment_path ? VK_IMAGE_USAGE_COLOR_ATTACHMENT_BIT
                                  : VK_IMAGE_USAGE_STORAGE_BIT);
        ci.sharingMode = VK_SHARING_MODE_EXCLUSIVE;
        ci.initialLayout = VK_IMAGE_LAYOUT_UNDEFINED;

        VkResult result = api.vkCreateImage(device, &ci, nullptr, &frame.planes[plane]);
        if (result != VK_SUCCESS) {
            LOGE("plane vkCreateImage(%d) failed: %d", plane, result);
            return false;
        }
        VkMemoryRequirements req{};
        api.vkGetImageMemoryRequirements(device, frame.planes[plane], &req);
        const uint32_t type = find_memory_type(memory_props, req.memoryTypeBits,
                                               VK_MEMORY_PROPERTY_DEVICE_LOCAL_BIT);
        if (type == UINT32_MAX) {
            return fail("no device-local memory type for PyroWave planes");
        }
        VkMemoryAllocateInfo alloc{};
        alloc.sType = VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO;
        alloc.allocationSize = req.size;
        alloc.memoryTypeIndex = type;
        result = api.vkAllocateMemory(device, &alloc, nullptr, &frame.plane_memory[plane]);
        if (result != VK_SUCCESS) {
            LOGE("plane vkAllocateMemory(%d) failed: %d", plane, result);
            return false;
        }
        result = api.vkBindImageMemory(device, frame.planes[plane], frame.plane_memory[plane], 0);
        if (result != VK_SUCCESS) {
            LOGE("plane vkBindImageMemory(%d) failed: %d", plane, result);
            return false;
        }

        VkImageViewCreateInfo view_ci{};
        view_ci.sType = VK_STRUCTURE_TYPE_IMAGE_VIEW_CREATE_INFO;
        view_ci.image = frame.planes[plane];
        view_ci.viewType = VK_IMAGE_VIEW_TYPE_2D;
        view_ci.format = VK_FORMAT_R8_UNORM;
        view_ci.components = {
            VK_COMPONENT_SWIZZLE_IDENTITY, VK_COMPONENT_SWIZZLE_IDENTITY,
            VK_COMPONENT_SWIZZLE_IDENTITY, VK_COMPONENT_SWIZZLE_IDENTITY};
        view_ci.subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
        view_ci.subresourceRange.levelCount = 1;
        view_ci.subresourceRange.layerCount = 1;
        result = api.vkCreateImageView(device, &view_ci, nullptr, &frame.plane_views[plane]);
        if (result != VK_SUCCESS) {
            LOGE("plane vkCreateImageView(%d) failed: %d", plane, result);
            return false;
        }
    }
    return true;
}

bool PyroWaveGpuPresenter::create_frame_resources(Frame& frame) {
    if (frame.command_pool != VK_NULL_HANDLE) return true;
    VkCommandPoolCreateInfo pool_ci{};
    pool_ci.sType = VK_STRUCTURE_TYPE_COMMAND_POOL_CREATE_INFO;
    pool_ci.flags = VK_COMMAND_POOL_CREATE_TRANSIENT_BIT;
    pool_ci.queueFamilyIndex = queue_family;
    VkResult result =
        api.vkCreateCommandPool(device, &pool_ci, nullptr, &frame.command_pool);
    if (result != VK_SUCCESS) {
        LOGE("vkCreateCommandPool failed: %d", result);
        return false;
    }
    VkCommandBufferAllocateInfo alloc{};
    alloc.sType = VK_STRUCTURE_TYPE_COMMAND_BUFFER_ALLOCATE_INFO;
    alloc.commandPool = frame.command_pool;
    alloc.level = VK_COMMAND_BUFFER_LEVEL_PRIMARY;
    alloc.commandBufferCount = 1;
    result = api.vkAllocateCommandBuffers(device, &alloc, &frame.command_buffer);
    if (result != VK_SUCCESS) {
        LOGE("vkAllocateCommandBuffers failed: %d", result);
        return false;
    }
    return create_plane_images(frame);
}

bool PyroWaveGpuPresenter::create_sync_objects(Frame& frame) {
    VkSemaphoreCreateInfo sem_ci{};
    sem_ci.sType = VK_STRUCTURE_TYPE_SEMAPHORE_CREATE_INFO;
    VkFenceCreateInfo fence_ci{};
    fence_ci.sType = VK_STRUCTURE_TYPE_FENCE_CREATE_INFO;
    // Start signaled: the first wait must not block before any submission.
    fence_ci.flags = VK_FENCE_CREATE_SIGNALED_BIT;
    VkResult result = api.vkCreateSemaphore(device, &sem_ci, nullptr, &frame.acquire_semaphore);
    if (result != VK_SUCCESS) {
        LOGE("vkCreateSemaphore(acquire) failed: %d", result);
        return false;
    }
    result = api.vkCreateSemaphore(device, &sem_ci, nullptr, &frame.present_semaphore);
    if (result != VK_SUCCESS) {
        LOGE("vkCreateSemaphore(present) failed: %d", result);
        return false;
    }
    result = api.vkCreateFence(device, &fence_ci, nullptr, &frame.fence);
    if (result != VK_SUCCESS) {
        LOGE("vkCreateFence failed: %d", result);
        return false;
    }
    return true;
}

bool PyroWaveGpuPresenter::create_descriptors() {
    VkSamplerCreateInfo sampler_ci{};
    sampler_ci.sType = VK_STRUCTURE_TYPE_SAMPLER_CREATE_INFO;
    sampler_ci.magFilter = VK_FILTER_LINEAR;
    sampler_ci.minFilter = VK_FILTER_LINEAR;
    sampler_ci.mipmapMode = VK_SAMPLER_MIPMAP_MODE_NEAREST;
    sampler_ci.addressModeU = VK_SAMPLER_ADDRESS_MODE_CLAMP_TO_EDGE;
    sampler_ci.addressModeV = VK_SAMPLER_ADDRESS_MODE_CLAMP_TO_EDGE;
    sampler_ci.addressModeW = VK_SAMPLER_ADDRESS_MODE_CLAMP_TO_EDGE;
    sampler_ci.maxLod = 0.0f;
    VkResult result = api.vkCreateSampler(device, &sampler_ci, nullptr, &sampler);
    if (result != VK_SUCCESS) {
        LOGE("vkCreateSampler failed: %d", result);
        return false;
    }

    VkDescriptorSetLayoutBinding bindings[3] = {};
    for (uint32_t i = 0; i < 3; ++i) {
        bindings[i].binding = i;
        bindings[i].descriptorType = VK_DESCRIPTOR_TYPE_COMBINED_IMAGE_SAMPLER;
        bindings[i].descriptorCount = 1;
        bindings[i].stageFlags = VK_SHADER_STAGE_FRAGMENT_BIT;
        bindings[i].pImmutableSamplers = nullptr;
    }
    VkDescriptorSetLayoutCreateInfo layout_ci{};
    layout_ci.sType = VK_STRUCTURE_TYPE_DESCRIPTOR_SET_LAYOUT_CREATE_INFO;
    layout_ci.bindingCount = 3;
    layout_ci.pBindings = bindings;
    result = api.vkCreateDescriptorSetLayout(device, &layout_ci, nullptr, &descriptor_layout);
    if (result != VK_SUCCESS) {
        LOGE("vkCreateDescriptorSetLayout failed: %d", result);
        return false;
    }

    VkDescriptorPoolSize pool_size{};
    pool_size.type = VK_DESCRIPTOR_TYPE_COMBINED_IMAGE_SAMPLER;
    pool_size.descriptorCount = kFramesInFlight * 3;
    VkDescriptorPoolCreateInfo pool_ci{};
    pool_ci.sType = VK_STRUCTURE_TYPE_DESCRIPTOR_POOL_CREATE_INFO;
    pool_ci.maxSets = kFramesInFlight;
    pool_ci.poolSizeCount = 1;
    pool_ci.pPoolSizes = &pool_size;
    result = api.vkCreateDescriptorPool(device, &pool_ci, nullptr, &descriptor_pool);
    if (result != VK_SUCCESS) {
        LOGE("vkCreateDescriptorPool failed: %d", result);
        return false;
    }

    for (auto& frame : frames) {
        VkDescriptorSetAllocateInfo alloc{};
        alloc.sType = VK_STRUCTURE_TYPE_DESCRIPTOR_SET_ALLOCATE_INFO;
        alloc.descriptorPool = descriptor_pool;
        alloc.descriptorSetCount = 1;
        alloc.pSetLayouts = &descriptor_layout;
        result = api.vkAllocateDescriptorSets(device, &alloc, &frame.descriptor_set);
        if (result != VK_SUCCESS) {
            LOGE("vkAllocateDescriptorSets failed: %d", result);
            return false;
        }
        VkDescriptorImageInfo images[3] = {};
        VkWriteDescriptorSet writes[3] = {};
        for (int i = 0; i < 3; ++i) {
            images[i].sampler = sampler;
            images[i].imageView = frame.plane_views[i];
            images[i].imageLayout = VK_IMAGE_LAYOUT_GENERAL;
            writes[i].sType = VK_STRUCTURE_TYPE_WRITE_DESCRIPTOR_SET;
            writes[i].dstSet = frame.descriptor_set;
            writes[i].dstBinding = static_cast<uint32_t>(i);
            writes[i].descriptorCount = 1;
            writes[i].descriptorType = VK_DESCRIPTOR_TYPE_COMBINED_IMAGE_SAMPLER;
            writes[i].pImageInfo = &images[i];
        }
        api.vkUpdateDescriptorSets(device, 3, writes, 0, nullptr);
    }
    return true;
}

bool PyroWaveGpuPresenter::create_pipeline() {
    VkShaderModule vert = VK_NULL_HANDLE;
    VkShaderModule frag = VK_NULL_HANDLE;
    VkShaderModuleCreateInfo shader_ci{};
    shader_ci.sType = VK_STRUCTURE_TYPE_SHADER_MODULE_CREATE_INFO;
    shader_ci.codeSize = pyrowave_shaders::kPresentVertSpvSize;
    shader_ci.pCode = pyrowave_shaders::kPresentVertSpv;
    VkResult result = api.vkCreateShaderModule(device, &shader_ci, nullptr, &vert);
    if (result != VK_SUCCESS) {
        LOGE("vkCreateShaderModule(vert) failed: %d", result);
        return false;
    }
    shader_ci.codeSize = pyrowave_shaders::kPresentFragSpvSize;
    shader_ci.pCode = pyrowave_shaders::kPresentFragSpv;
    result = api.vkCreateShaderModule(device, &shader_ci, nullptr, &frag);
    if (result != VK_SUCCESS) {
        api.vkDestroyShaderModule(device, vert, nullptr);
        LOGE("vkCreateShaderModule(frag) failed: %d", result);
        return false;
    }

    VkPipelineShaderStageCreateInfo stages[2] = {};
    stages[0].sType = VK_STRUCTURE_TYPE_PIPELINE_SHADER_STAGE_CREATE_INFO;
    stages[0].stage = VK_SHADER_STAGE_VERTEX_BIT;
    stages[0].module = vert;
    stages[0].pName = "main";
    stages[1].sType = VK_STRUCTURE_TYPE_PIPELINE_SHADER_STAGE_CREATE_INFO;
    stages[1].stage = VK_SHADER_STAGE_FRAGMENT_BIT;
    stages[1].module = frag;
    stages[1].pName = "main";

    VkPipelineVertexInputStateCreateInfo vertex_input{};
    vertex_input.sType = VK_STRUCTURE_TYPE_PIPELINE_VERTEX_INPUT_STATE_CREATE_INFO;

    VkPipelineInputAssemblyStateCreateInfo input_assembly{};
    input_assembly.sType = VK_STRUCTURE_TYPE_PIPELINE_INPUT_ASSEMBLY_STATE_CREATE_INFO;
    input_assembly.topology = VK_PRIMITIVE_TOPOLOGY_TRIANGLE_LIST;

    VkPipelineViewportStateCreateInfo viewport_state{};
    viewport_state.sType = VK_STRUCTURE_TYPE_PIPELINE_VIEWPORT_STATE_CREATE_INFO;
    viewport_state.viewportCount = 1;
    viewport_state.scissorCount = 1;

    VkPipelineRasterizationStateCreateInfo raster{};
    raster.sType = VK_STRUCTURE_TYPE_PIPELINE_RASTERIZATION_STATE_CREATE_INFO;
    raster.polygonMode = VK_POLYGON_MODE_FILL;
    raster.cullMode = VK_CULL_MODE_NONE;
    raster.frontFace = VK_FRONT_FACE_COUNTER_CLOCKWISE;
    raster.lineWidth = 1.0f;

    VkPipelineMultisampleStateCreateInfo multisample{};
    multisample.sType = VK_STRUCTURE_TYPE_PIPELINE_MULTISAMPLE_STATE_CREATE_INFO;
    multisample.rasterizationSamples = VK_SAMPLE_COUNT_1_BIT;

    VkPipelineColorBlendAttachmentState blend_attachment{};
    blend_attachment.colorWriteMask = VK_COLOR_COMPONENT_R_BIT | VK_COLOR_COMPONENT_G_BIT |
                                      VK_COLOR_COMPONENT_B_BIT | VK_COLOR_COMPONENT_A_BIT;
    blend_attachment.blendEnable = VK_FALSE;

    VkPipelineColorBlendStateCreateInfo blend{};
    blend.sType = VK_STRUCTURE_TYPE_PIPELINE_COLOR_BLEND_STATE_CREATE_INFO;
    blend.attachmentCount = 1;
    blend.pAttachments = &blend_attachment;

    VkDynamicState dynamic_states[] = {VK_DYNAMIC_STATE_VIEWPORT, VK_DYNAMIC_STATE_SCISSOR};
    VkPipelineDynamicStateCreateInfo dynamic{};
    dynamic.sType = VK_STRUCTURE_TYPE_PIPELINE_DYNAMIC_STATE_CREATE_INFO;
    dynamic.dynamicStateCount = 2;
    dynamic.pDynamicStates = dynamic_states;

    VkPipelineLayoutCreateInfo layout_ci{};
    layout_ci.sType = VK_STRUCTURE_TYPE_PIPELINE_LAYOUT_CREATE_INFO;
    layout_ci.setLayoutCount = 1;
    layout_ci.pSetLayouts = &descriptor_layout;
    result = api.vkCreatePipelineLayout(device, &layout_ci, nullptr, &pipeline_layout);
    if (result != VK_SUCCESS) {
        api.vkDestroyShaderModule(device, vert, nullptr);
        api.vkDestroyShaderModule(device, frag, nullptr);
        LOGE("vkCreatePipelineLayout failed: %d", result);
        return false;
    }

    VkPipelineRenderingCreateInfo rendering_ci{};
    rendering_ci.sType = VK_STRUCTURE_TYPE_PIPELINE_RENDERING_CREATE_INFO;
    rendering_ci.colorAttachmentCount = 1;
    rendering_ci.pColorAttachmentFormats = &swapchain_format;

    VkGraphicsPipelineCreateInfo pipeline_ci{};
    pipeline_ci.sType = VK_STRUCTURE_TYPE_GRAPHICS_PIPELINE_CREATE_INFO;
    pipeline_ci.pNext = &rendering_ci;
    pipeline_ci.stageCount = 2;
    pipeline_ci.pStages = stages;
    pipeline_ci.pVertexInputState = &vertex_input;
    pipeline_ci.pInputAssemblyState = &input_assembly;
    pipeline_ci.pViewportState = &viewport_state;
    pipeline_ci.pRasterizationState = &raster;
    pipeline_ci.pMultisampleState = &multisample;
    pipeline_ci.pColorBlendState = &blend;
    pipeline_ci.pDynamicState = &dynamic;
    pipeline_ci.layout = pipeline_layout;
    result = api.vkCreateGraphicsPipelines(device, VK_NULL_HANDLE, 1, &pipeline_ci, nullptr,
                                          &pipeline);
    api.vkDestroyShaderModule(device, vert, nullptr);
    api.vkDestroyShaderModule(device, frag, nullptr);
    if (result != VK_SUCCESS) {
        LOGE("vkCreateGraphicsPipelines failed: %d", result);
        return false;
    }

    if (timestamp_valid_bits > 0 && limits.timestampPeriod > 0.0f &&
        query_pool == VK_NULL_HANDLE) {
        VkQueryPoolCreateInfo query_ci{};
        query_ci.sType = VK_STRUCTURE_TYPE_QUERY_POOL_CREATE_INFO;
        query_ci.queryType = VK_QUERY_TYPE_TIMESTAMP;
        query_ci.queryCount = kFramesInFlight * 2;
        result = api.vkCreateQueryPool(device, &query_ci, nullptr, &query_pool);
        if (result != VK_SUCCESS) {
            LOGW("vkCreateQueryPool failed (%d); GPU timestamps disabled", result);
            query_pool = VK_NULL_HANDLE;
        }
    }
    return true;
}

bool PyroWaveGpuPresenter::recreate_swapchain() {
    if (!healthy) return false;
    api.vkDeviceWaitIdle(device);
    const VkFormat old_format = swapchain_format;
    // Keep the old swapchain alive while creating the replacement and pass it
    // as oldSwapchain.  Android may change the surface transform (for example
    // when the activity enters immersive mode); creating a second swapchain
    // without the old handle can return VK_ERROR_OUT_OF_DATE_KHR on some
    // Adreno drivers.
    if (!create_swapchain()) {
        ++swapchain_failures;
        LOGE("swapchain recreation failed (%d/120)", swapchain_failures);
        if (swapchain_failures >= 120) {
            destroy_swapchain();
            healthy = false;
        }
        return false;
    }
    swapchain_failures = 0;
    if (old_format != swapchain_format) {
        if (pipeline != VK_NULL_HANDLE) {
            api.vkDestroyPipeline(device, pipeline, nullptr);
            pipeline = VK_NULL_HANDLE;
        }
        if (pipeline_layout != VK_NULL_HANDLE) {
            api.vkDestroyPipelineLayout(device, pipeline_layout, nullptr);
            pipeline_layout = VK_NULL_HANDLE;
        }
        if (!create_pipeline()) {
            healthy = false;
            return false;
        }
    }
    swapchain_dirty = false;
    return true;
}

void PyroWaveGpuPresenter::retire_frame(Frame& frame) {
    if (frame.fence == VK_NULL_HANDLE) return;
    if (api.vkWaitForFences(device, 1, &frame.fence, VK_TRUE, 1'000'000'000ull) !=
        VK_SUCCESS) {
        LOGE("timed out waiting for PyroWave frame fence");
        healthy = false;
        return;
    }
    if (query_pool != VK_NULL_HANDLE && frame.query_pending) {
        uint64_t timestamps[2] = {0, 0};
        const VkResult result = api.vkGetQueryPoolResults(
            device, query_pool, frame_slot * 2, 2, sizeof(timestamps), timestamps,
            sizeof(uint64_t), VK_QUERY_RESULT_64_BIT);
        if (result == VK_SUCCESS && timestamps[1] > timestamps[0]) {
            last_gpu_ms = static_cast<double>(timestamps[1] - timestamps[0]) *
                          static_cast<double>(limits.timestampPeriod) / 1.0e6;
        }
        frame.query_pending = false;
    }
}

bool PyroWaveGpuPresenter::record_frame(uint32_t image_index, Frame& frame) {
    VkCommandBuffer cmd = frame.command_buffer;
    VkCommandBufferBeginInfo begin{};
    begin.sType = VK_STRUCTURE_TYPE_COMMAND_BUFFER_BEGIN_INFO;
    begin.flags = VK_COMMAND_BUFFER_USAGE_ONE_TIME_SUBMIT_BIT;
    VkResult result = api.vkBeginCommandBuffer(cmd, &begin);
    if (result != VK_SUCCESS) {
        LOGE("vkBeginCommandBuffer failed: %d", result);
        return false;
    }

    if (query_pool != VK_NULL_HANDLE) {
        api.vkCmdResetQueryPool(cmd, query_pool, frame_slot * 2, 2);
        api.vkCmdWriteTimestamp(cmd, VK_PIPELINE_STAGE_TOP_OF_PIPE_BIT, query_pool,
                                frame_slot * 2);
    }

    VkImageMemoryBarrier init_barriers[3] = {};
    uint32_t init_count = 0;
    if (!frame.planes_initialized) {
        for (int i = 0; i < 3; ++i) {
            auto& barrier = init_barriers[init_count++];
            barrier.sType = VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER;
            barrier.srcAccessMask = 0;
            barrier.dstAccessMask = VK_ACCESS_SHADER_READ_BIT;
            barrier.oldLayout = VK_IMAGE_LAYOUT_UNDEFINED;
            barrier.newLayout = VK_IMAGE_LAYOUT_GENERAL;
            barrier.srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
            barrier.dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
            barrier.image = frame.planes[i];
            barrier.subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
            barrier.subresourceRange.levelCount = 1;
            barrier.subresourceRange.layerCount = 1;
        }
        api.vkCmdPipelineBarrier(cmd, VK_PIPELINE_STAGE_TOP_OF_PIPE_BIT, VK_PIPELINE_STAGE_ALL_COMMANDS_BIT,
                                 0, 0, nullptr, 0, nullptr, init_count, init_barriers);
        frame.planes_initialized = true;
    }

    pyrowave_gpu_buffers buffers{};
    for (int i = 0; i < 3; ++i) {
        buffers.planes[i].image = frame.planes[i];
        buffers.planes[i].width = plane_width[i];
        buffers.planes[i].height = plane_height[i];
        buffers.planes[i].image_format = VK_FORMAT_R8_UNORM;
        buffers.planes[i].view_format = VK_FORMAT_R8_UNORM;
        buffers.planes[i].mip_level = 0;
        buffers.planes[i].layer = 0;
        buffers.planes[i].aspect = VK_IMAGE_ASPECT_COLOR_BIT;
        buffers.planes[i].swizzle = VK_COMPONENT_SWIZZLE_IDENTITY;
        buffers.planes[i].layout = VK_IMAGE_LAYOUT_GENERAL;
    }

    pyrowave_device_set_command_buffer(pyro_device, cmd);
    const pyrowave_result decode_result =
        pyrowave_decoder_decode_gpu_buffer(decoder, nullptr, nullptr, &buffers);
    pyrowave_device_set_command_buffer(pyro_device, VK_NULL_HANDLE);
    if (decode_result != PYROWAVE_SUCCESS) {
        LOGE("pyrowave_decoder_decode_gpu_buffer failed: %d", decode_result);
        return false;
    }

    // PyroWave's final pass leaves the planes in ATTACHMENT_OPTIMAL (fragment)
    // or GENERAL (compute). Make them GENERAL and visible to the sampling pass.
    VkImageMemoryBarrier sample_barriers[3] = {};
    for (int i = 0; i < 3; ++i) {
        auto& barrier = sample_barriers[i];
        barrier.sType = VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER;
        barrier.srcAccessMask = fragment_path ? VK_ACCESS_COLOR_ATTACHMENT_WRITE_BIT
                                              : VK_ACCESS_SHADER_WRITE_BIT;
        barrier.dstAccessMask = VK_ACCESS_SHADER_READ_BIT;
        barrier.oldLayout = fragment_path ? VK_IMAGE_LAYOUT_COLOR_ATTACHMENT_OPTIMAL
                                           : VK_IMAGE_LAYOUT_GENERAL;
        barrier.newLayout = VK_IMAGE_LAYOUT_GENERAL;
        barrier.srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
        barrier.dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
        barrier.image = frame.planes[i];
        barrier.subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
        barrier.subresourceRange.levelCount = 1;
        barrier.subresourceRange.layerCount = 1;
    }
    api.vkCmdPipelineBarrier(
        cmd,
        fragment_path ? VK_PIPELINE_STAGE_COLOR_ATTACHMENT_OUTPUT_BIT
                      : VK_PIPELINE_STAGE_COMPUTE_SHADER_BIT,
        VK_PIPELINE_STAGE_FRAGMENT_SHADER_BIT, 0, 0, nullptr, 0, nullptr, 3,
        sample_barriers);

    VkImageMemoryBarrier to_attachment{};
    to_attachment.sType = VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER;
    to_attachment.srcAccessMask = 0;
    to_attachment.dstAccessMask = VK_ACCESS_COLOR_ATTACHMENT_WRITE_BIT;
    to_attachment.oldLayout = VK_IMAGE_LAYOUT_UNDEFINED;
    to_attachment.newLayout = VK_IMAGE_LAYOUT_COLOR_ATTACHMENT_OPTIMAL;
    to_attachment.srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    to_attachment.dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    to_attachment.image = swapchain_images[image_index];
    to_attachment.subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
    to_attachment.subresourceRange.levelCount = 1;
    to_attachment.subresourceRange.layerCount = 1;
    api.vkCmdPipelineBarrier(cmd, VK_PIPELINE_STAGE_COLOR_ATTACHMENT_OUTPUT_BIT,
                             VK_PIPELINE_STAGE_COLOR_ATTACHMENT_OUTPUT_BIT, 0, 0,
                             nullptr, 0, nullptr, 1, &to_attachment);

    VkRenderingAttachmentInfo color_attachment{};
    color_attachment.sType = VK_STRUCTURE_TYPE_RENDERING_ATTACHMENT_INFO;
    color_attachment.imageView = swapchain_views[image_index];
    color_attachment.imageLayout = VK_IMAGE_LAYOUT_COLOR_ATTACHMENT_OPTIMAL;
    color_attachment.loadOp = VK_ATTACHMENT_LOAD_OP_CLEAR;
    color_attachment.storeOp = VK_ATTACHMENT_STORE_OP_STORE;
    color_attachment.clearValue.color = {{0.0f, 0.0f, 0.0f, 1.0f}};

    VkRenderingInfo rendering{};
    rendering.sType = VK_STRUCTURE_TYPE_RENDERING_INFO;
    rendering.renderArea.offset = {0, 0};
    rendering.renderArea.extent = swapchain_extent;
    rendering.layerCount = 1;
    rendering.colorAttachmentCount = 1;
    rendering.pColorAttachments = &color_attachment;

    api.vkCmdBeginRendering(cmd, &rendering);
    api.vkCmdBindPipeline(cmd, VK_PIPELINE_BIND_POINT_GRAPHICS, pipeline);
    VkViewport viewport{};
    viewport.width = static_cast<float>(swapchain_extent.width);
    viewport.height = static_cast<float>(swapchain_extent.height);
    viewport.maxDepth = 1.0f;
    api.vkCmdSetViewport(cmd, 0, 1, &viewport);
    VkRect2D scissor{{0, 0}, swapchain_extent};
    api.vkCmdSetScissor(cmd, 0, 1, &scissor);
    api.vkCmdBindDescriptorSets(cmd, VK_PIPELINE_BIND_POINT_GRAPHICS, pipeline_layout, 0, 1,
                                &frame.descriptor_set, 0, nullptr);
    api.vkCmdDraw(cmd, 3, 1, 0, 0);
    api.vkCmdEndRendering(cmd);

    VkImageMemoryBarrier to_present{};
    to_present.sType = VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER;
    to_present.srcAccessMask = VK_ACCESS_COLOR_ATTACHMENT_WRITE_BIT;
    to_present.dstAccessMask = 0;
    to_present.oldLayout = VK_IMAGE_LAYOUT_COLOR_ATTACHMENT_OPTIMAL;
    to_present.newLayout = VK_IMAGE_LAYOUT_PRESENT_SRC_KHR;
    to_present.srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    to_present.dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    to_present.image = swapchain_images[image_index];
    to_present.subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
    to_present.subresourceRange.levelCount = 1;
    to_present.subresourceRange.layerCount = 1;
    api.vkCmdPipelineBarrier(cmd, VK_PIPELINE_STAGE_COLOR_ATTACHMENT_OUTPUT_BIT,
                             VK_PIPELINE_STAGE_BOTTOM_OF_PIPE_BIT, 0, 0, nullptr, 0,
                             nullptr, 1, &to_present);

    if (query_pool != VK_NULL_HANDLE) {
        api.vkCmdWriteTimestamp(cmd, VK_PIPELINE_STAGE_BOTTOM_OF_PIPE_BIT, query_pool,
                                frame_slot * 2 + 1);
    }

    result = api.vkEndCommandBuffer(cmd);
    if (result != VK_SUCCESS) {
        LOGE("vkEndCommandBuffer failed: %d", result);
        return false;
    }
    return true;
}

bool PyroWaveGpuPresenter::submit_frame(uint32_t image_index, Frame& frame) {
    VkResult result = api.vkResetFences(device, 1, &frame.fence);
    if (result != VK_SUCCESS) {
        LOGE("vkResetFences failed: %d", result);
        return false;
    }

    VkPipelineStageFlags wait_stage = VK_PIPELINE_STAGE_COLOR_ATTACHMENT_OUTPUT_BIT;
    VkSubmitInfo submit{};
    submit.sType = VK_STRUCTURE_TYPE_SUBMIT_INFO;
    submit.waitSemaphoreCount = 1;
    submit.pWaitSemaphores = &frame.acquire_semaphore;
    submit.pWaitDstStageMask = &wait_stage;
    submit.commandBufferCount = 1;
    submit.pCommandBuffers = &frame.command_buffer;
    submit.signalSemaphoreCount = 1;
    submit.pSignalSemaphores = &frame.present_semaphore;
    result = api.vkQueueSubmit(queue, 1, &submit, frame.fence);
    if (result != VK_SUCCESS) {
        LOGE("vkQueueSubmit failed: %d", result);
        healthy = false;
        return false;
    }
    frame.query_pending = query_pool != VK_NULL_HANDLE;

    VkPresentInfoKHR present{};
    present.sType = VK_STRUCTURE_TYPE_PRESENT_INFO_KHR;
    present.waitSemaphoreCount = 1;
    present.pWaitSemaphores = &frame.present_semaphore;
    present.swapchainCount = 1;
    present.pSwapchains = &swapchain;
    present.pImageIndices = &image_index;
    result = api.vkQueuePresentKHR(queue, &present);
    if (result == VK_ERROR_OUT_OF_DATE_KHR) {
        swapchain_dirty = true;
        return true;
    }
    if (result == VK_SUBOPTIMAL_KHR) {
        // Expected with preTransform=IDENTITY while Android reports a rotated
        // SurfaceView.  The queued image is valid; do not tear down the GPU
        // path or rebuild the swapchain every frame.
        result = VK_SUCCESS;
    }
    if (result != VK_SUCCESS) {
        LOGE("vkQueuePresentKHR failed: %d", result);
        healthy = false;
        return false;
    }
    return true;
}

bool PyroWaveGpuPresenter::present(const PyroWaveGpuPacket* packets, size_t packet_count) {
    if (!healthy) return false;

    Frame& frame = frames[frame_slot];
    retire_frame(frame);
    if (!healthy) return false;

    for (size_t i = 0; i < packet_count; ++i) {
        if (pyrowave_decoder_push_packet(decoder, packets[i].data, packets[i].size) !=
            PYROWAVE_SUCCESS) {
            return false;
        }
    }
    if (!pyrowave_decoder_decode_is_ready(decoder, false)) {
        return false;
    }

    if (swapchain_dirty) {
        if (!recreate_swapchain()) return false;
    }

    uint32_t image_index = 0;
    VkResult result = api.vkAcquireNextImageKHR(
        device, swapchain, UINT64_MAX, frame.acquire_semaphore, VK_NULL_HANDLE, &image_index);
    if (result == VK_ERROR_OUT_OF_DATE_KHR) {
        swapchain_dirty = true;
        if (!recreate_swapchain()) return false;
        result = api.vkAcquireNextImageKHR(device, swapchain, UINT64_MAX,
                                           frame.acquire_semaphore, VK_NULL_HANDLE,
                                           &image_index);
    } else if (result == VK_SUBOPTIMAL_KHR) {
        // The semaphore is signaled and the image is usable.  With
        // preTransform=IDENTITY Android commonly reports SUBOPTIMAL on every
        // frame while the SurfaceView's transform is 90/270; rebuilding here
        // would recreate the swapchain every frame and destroy latency.
        result = VK_SUCCESS;
    }
    if (result != VK_SUCCESS) {
        LOGE("vkAcquireNextImageKHR failed: %d", result);
        healthy = false;
        return false;
    }

    // The pool was last used by this slot two frames ago and its fence has been
    // waited on above, so it is safe to reset and record again.
    result = api.vkResetCommandPool(device, frame.command_pool, 0);
    if (result != VK_SUCCESS) {
        LOGE("vkResetCommandPool failed: %d", result);
        healthy = false;
        return false;
    }
    if (!record_frame(image_index, frame)) {
        healthy = false;
        return false;
    }
    if (!submit_frame(image_index, frame)) {
        return false;
    }

    frame_slot = (frame_slot + 1) % kFramesInFlight;
    submitted_frames++;
    if (submitted_frames % 120 == 0) {
        LOGI("gpu frames=%llu lastGpuMs=%.2f slot=%u",
             static_cast<unsigned long long>(submitted_frames), last_gpu_ms, frame_slot);
    }
    return true;
}

void PyroWaveGpuPresenter::destroy_frame(Frame& frame) {
    if (device == VK_NULL_HANDLE) return;
    // destroy() already waited for the device to idle. Do not wait on fences
    // here: a failed submission can leave a fence permanently unsignaled.
    if (frame.acquire_semaphore != VK_NULL_HANDLE) {
        api.vkDestroySemaphore(device, frame.acquire_semaphore, nullptr);
        frame.acquire_semaphore = VK_NULL_HANDLE;
    }
    if (frame.present_semaphore != VK_NULL_HANDLE) {
        api.vkDestroySemaphore(device, frame.present_semaphore, nullptr);
        frame.present_semaphore = VK_NULL_HANDLE;
    }
    if (frame.fence != VK_NULL_HANDLE) {
        api.vkDestroyFence(device, frame.fence, nullptr);
        frame.fence = VK_NULL_HANDLE;
    }
    if (frame.command_pool != VK_NULL_HANDLE) {
        api.vkDestroyCommandPool(device, frame.command_pool, nullptr);
        frame.command_pool = VK_NULL_HANDLE;
        frame.command_buffer = VK_NULL_HANDLE;
    }
    for (int i = 0; i < 3; ++i) {
        if (frame.plane_views[i] != VK_NULL_HANDLE) {
            api.vkDestroyImageView(device, frame.plane_views[i], nullptr);
            frame.plane_views[i] = VK_NULL_HANDLE;
        }
        if (frame.planes[i] != VK_NULL_HANDLE) {
            api.vkDestroyImage(device, frame.planes[i], nullptr);
            frame.planes[i] = VK_NULL_HANDLE;
        }
        if (frame.plane_memory[i] != VK_NULL_HANDLE) {
            api.vkFreeMemory(device, frame.plane_memory[i], nullptr);
            frame.plane_memory[i] = VK_NULL_HANDLE;
        }
    }
    frame.descriptor_set = VK_NULL_HANDLE;
    frame.planes_initialized = false;
}

void PyroWaveGpuPresenter::destroy_swapchain() {
    if (device == VK_NULL_HANDLE) return;
    for (VkImageView view : swapchain_views) {
        if (view != VK_NULL_HANDLE) api.vkDestroyImageView(device, view, nullptr);
    }
    swapchain_views.clear();
    swapchain_images.clear();
    if (swapchain != VK_NULL_HANDLE) {
        api.vkDestroySwapchainKHR(device, swapchain, nullptr);
        swapchain = VK_NULL_HANDLE;
    }
}

void PyroWaveGpuPresenter::destroy() {
    healthy = false;
    if (device != VK_NULL_HANDLE && api.vkDeviceWaitIdle) {
        api.vkDeviceWaitIdle(device);
    }
    if (decoder) {
        pyrowave_decoder_destroy(decoder);
        decoder = nullptr;
    }
    if (pyro_device) {
        pyrowave_device_destroy(pyro_device);
        pyro_device = nullptr;
    }
    if (device != VK_NULL_HANDLE && api.vkDestroySemaphore && api.vkDestroyFence &&
        api.vkDestroyCommandPool && api.vkDestroyImageView && api.vkDestroyImage &&
        api.vkFreeMemory) {
        for (auto& frame : frames) destroy_frame(frame);
        if (query_pool != VK_NULL_HANDLE && api.vkDestroyQueryPool) {
            api.vkDestroyQueryPool(device, query_pool, nullptr);
            query_pool = VK_NULL_HANDLE;
        }
        if (pipeline != VK_NULL_HANDLE && api.vkDestroyPipeline) {
            api.vkDestroyPipeline(device, pipeline, nullptr);
            pipeline = VK_NULL_HANDLE;
        }
        if (pipeline_layout != VK_NULL_HANDLE && api.vkDestroyPipelineLayout) {
            api.vkDestroyPipelineLayout(device, pipeline_layout, nullptr);
            pipeline_layout = VK_NULL_HANDLE;
        }
        if (descriptor_pool != VK_NULL_HANDLE && api.vkDestroyDescriptorPool) {
            api.vkDestroyDescriptorPool(device, descriptor_pool, nullptr);
            descriptor_pool = VK_NULL_HANDLE;
        }
        if (descriptor_layout != VK_NULL_HANDLE && api.vkDestroyDescriptorSetLayout) {
            api.vkDestroyDescriptorSetLayout(device, descriptor_layout, nullptr);
            descriptor_layout = VK_NULL_HANDLE;
        }
        if (sampler != VK_NULL_HANDLE && api.vkDestroySampler) {
            api.vkDestroySampler(device, sampler, nullptr);
            sampler = VK_NULL_HANDLE;
        }
        if (api.vkDestroySwapchainKHR) destroy_swapchain();
    }
    if (device != VK_NULL_HANDLE && api.vkDestroyDevice) {
        api.vkDestroyDevice(device, nullptr);
        device = VK_NULL_HANDLE;
    }
    if (surface != VK_NULL_HANDLE && api.vkDestroySurfaceKHR) {
        api.vkDestroySurfaceKHR(instance, surface, nullptr);
        surface = VK_NULL_HANDLE;
    }
    if (instance != VK_NULL_HANDLE && api.vkDestroyInstance) {
        api.vkDestroyInstance(instance, nullptr);
        instance = VK_NULL_HANDLE;
    }
    if (vulkan_library) {
        dlclose(vulkan_library);
        vulkan_library = nullptr;
    }
}

PyroWaveGpuPresenter* PyroWaveGpuCreate(int width, int height, ANativeWindow* window) {
    if (width <= 0 || height <= 0 || (width & 1) || (height & 1) || !window) {
        return nullptr;
    }
    auto* presenter = new PyroWaveGpuPresenter();
    presenter->width = width;
    presenter->height = height;
    presenter->window = window;
    if (!presenter->init()) {
        LOGE("GPU presenter init failed: %s", presenter->last_error.c_str());
        delete presenter;
        return nullptr;
    }
    return presenter;
}

void PyroWaveGpuDestroy(PyroWaveGpuPresenter* presenter) { delete presenter; }

int PyroWaveGpuDecodeAndPresent(PyroWaveGpuPresenter* presenter,
                                const PyroWaveGpuPacket* packets,
                                size_t packet_count) {
    if (!presenter || !presenter->healthy) return -1;
    if (!presenter->present(packets, packet_count)) {
        return presenter->healthy ? -2 : -3;
    }
    return 0;
}

bool PyroWaveGpuHealthy(const PyroWaveGpuPresenter* presenter) {
    return presenter && presenter->healthy;
}

bool PyroWaveGpuUsesFragmentPath(const PyroWaveGpuPresenter* presenter) {
    return presenter && presenter->fragment_path;
}

double PyroWaveGpuLastGpuMs(const PyroWaveGpuPresenter* presenter) {
    return presenter ? presenter->last_gpu_ms : -1.0;
}

}  // namespace anytty
