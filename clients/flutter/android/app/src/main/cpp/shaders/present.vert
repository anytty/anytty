#version 450

// Fullscreen triangle. No vertex buffers: the three vertices are generated
// from gl_VertexIndex so the presenter needs no vertex input state.
layout(location = 0) out vec2 v_uv;

void main()
{
    vec2 uv = vec2(float((gl_VertexIndex << 1) & 2), float(gl_VertexIndex & 2));
    v_uv = uv;
    gl_Position = vec4(uv * 2.0 - 1.0, 0.0, 1.0);
}
