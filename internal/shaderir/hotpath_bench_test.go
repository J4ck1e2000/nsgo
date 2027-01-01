package shaderir_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/shader/wgsl"
	"github.com/nsgo-dev/nsgo/internal/shaderir"
)

const benchIRPipelineSrc = `
struct Camera {
	view_proj: mat4x4<f32>,
	eye: vec3<f32>,
	time: f32,
}

struct Light {
	pos: vec3<f32>,
	intensity: f32,
	color: vec3<f32>,
	radius: f32,
}

struct VertexIn {
	@location(0) pos: vec3<f32>,
	@location(1) normal: vec3<f32>,
	@location(2) uv: vec2<f32>,
}

struct VertexOut {
	@builtin(position) clip: vec4<f32>,
	@location(0) world_pos: vec3<f32>,
	@location(1) normal: vec3<f32>,
	@location(2) uv: vec2<f32>,
}

@group(0) @binding(0) var<uniform> cam: Camera;
@group(0) @binding(1) var<storage, read> lights: array<Light>;
@group(0) @binding(2) var albedo_tex: texture_2d<f32>;
@group(0) @binding(3) var albedo_samp: sampler;

fn fresnel(c: f32, f0: vec3<f32>) -> vec3<f32> {
	let x = clamp(1.0 - c, 0.0, 1.0);
	let x2 = x * x;
	return f0 + (vec3<f32>(1.0) - f0) * (x2 * x2 * x);
}

@vertex
fn vs_main(in: VertexIn) -> VertexOut {
	var out: VertexOut;
	out.clip = cam.view_proj * vec4<f32>(in.pos, 1.0);
	out.world_pos = in.pos;
	out.normal = normalize(in.normal);
	out.uv = in.uv;
	return out;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let tex = textureSample(albedo_tex, albedo_samp, in.uv);
	let n = normalize(in.normal);
	let v = normalize(cam.eye - in.world_pos);
	var lo = vec3<f32>(0.0);
	let count = min(arrayLength(&lights), 8u);
	for (var i = 0u; i < count; i = i + 1u) {
		let l = lights[i];
		let d = l.pos - in.world_pos;
		let dist2 = max(dot(d, d), 0.001);
		let ld = d * inverseSqrt(dist2);
		let ndl = max(dot(n, ld), 0.0);
		let f = fresnel(max(dot(normalize(v + ld), v), 0.0), vec3<f32>(0.04));
		lo += (tex.rgb * 0.31830989 + f * 0.25) * l.color * (l.intensity / dist2) * ndl;
	}
	return vec4<f32>(lo, tex.a);
}
`

func BenchmarkMarshalShader(b *testing.B) {
	pp, err := wgsl.CompilePipeline(benchIRPipelineSrc)
	if err != nil {
		b.Fatal(err)
	}
	cs := &shaderir.CompiledShader{
		Kind:            shaderir.KindPipeline,
		Program:         pp.IR,
		VertexEntries:   pp.VertexEntries,
		FragmentEntries: pp.FragmentEntries,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := shaderir.MarshalShader(cs); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkUnmarshalShader(b *testing.B) {
	pp, err := wgsl.CompilePipeline(benchIRPipelineSrc)
	if err != nil {
		b.Fatal(err)
	}
	cs := &shaderir.CompiledShader{
		Kind:            shaderir.KindPipeline,
		Program:         pp.IR,
		VertexEntries:   pp.VertexEntries,
		FragmentEntries: pp.FragmentEntries,
	}
	data, err := shaderir.MarshalShader(cs)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := shaderir.UnmarshalShader(data); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkTypeStringStruct(b *testing.B) {
	st := shaderir.Type{
		Main: shaderir.Struct,
		Sub: []shaderir.Type{
			{Main: shaderir.Mat4},
			{Main: shaderir.Vec3},
			{Main: shaderir.Float},
			{Main: shaderir.Array, Length: 4, Sub: []shaderir.Type{{Main: shaderir.Vec4}}},
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = st.String()
	}
}

func BenchmarkSourceIDString(b *testing.B) {
	id := shaderir.CalcSourceID([]byte(benchIRPipelineSrc))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = id.String()
	}
}
