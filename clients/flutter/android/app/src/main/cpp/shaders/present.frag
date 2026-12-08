#version 450

// PyroWave's Vulkan decoder writes three R8 UNORM planes. This shader matches
// the full-range BT.601 conversion used by the CPU ANativeWindow fallback
// (R = Y + 1.402 V, G = Y - 0.344136 U - 0.714136 V, B = Y + 1.772 U), so the
// GPU path and the fallback produce the same colors. PyroWave's YCbCr planes
// are full-range by design; do not switch this to limited/video range.
layout(set = 0, binding = 0) uniform sampler2D u_luma;
layout(set = 0, binding = 1) uniform sampler2D u_cb;
layout(set = 0, binding = 2) uniform sampler2D u_cr;

layout(location = 0) in vec2 v_uv;
layout(location = 0) out vec4 o_color;

void main()
{
    float y = texture(u_luma, v_uv).r;
    float u = texture(u_cb, v_uv).r - (128.0 / 255.0);
    float v = texture(u_cr, v_uv).r - (128.0 / 255.0);

    vec3 rgb = vec3(
        y + 1.402000 * v,
        y - 0.344136 * u - 0.714136 * v,
        y + 1.772000 * u);
    o_color = vec4(clamp(rgb, 0.0, 1.0), 1.0);
}
