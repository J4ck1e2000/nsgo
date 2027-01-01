package driver

import (
	"bytes"
	"fmt"
	"runtime"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/shader/wgsl"
)

// fullscreenVS covers the target with one triangle.
const fullscreenVS = `
@vertex
fn vs_main(@builtin(vertex_index) i: u32) -> @builtin(position) vec4<f32> {
	return vec4<f32>(f32(i32(i) & 1) * 4.0 - 1.0, f32(i32(i) >> 1u) * 4.0 - 1.0, 0.5, 1.0);
}
`

const flatFS = fullscreenVS + `
@fragment
fn fs_main(@builtin(position) pos: vec4<f32>) -> @location(0) vec4<f32> {
	return vec4<f32>(0.5, 0.25, 0.125, 1.0);
}
`

// marchFS marches a ray to a sphere, as a shader that bakes an impostor atlas does (#5822). Its loop ends where the ray hits, so its fragments cost differently.
const marchFS = fullscreenVS + `
fn sphere(p: vec3<f32>) -> f32 { return length(p) - 0.7 + sin(p.x * 9.0) * 0.02; }
@fragment
fn fs_main(@builtin(position) pos: vec4<f32>) -> @location(0) vec4<f32> {
	let uv = pos.xy / 32.0 - vec2<f32>(1.0, 1.0);
	var p = vec3<f32>(uv, -2.0);
	for (var i = 0; i < 48; i = i + 1) {
		let d = sphere(p);
		if (d < 0.001) { return vec4<f32>(normalize(p) * 0.5 + vec3<f32>(0.5, 0.5, 0.5), 1.0); }
		p = p + vec3<f32>(0.0, 0.0, d * 0.5);
	}
	return vec4<f32>(fract(p.z), uv * 0.5 + vec2<f32>(0.5, 0.5), 0.5);
}
`

// fullscreenDraw returns a w x h device and a frame that draws src over it, blended over an earlier draw of it.
func fullscreenDraw(tb testing.TB, src string, w, h int, setup ...GPUCommand) (*GPUSoftwareDevice, GPUFrame) {
	tb.Helper()
	p, err := wgsl.CompilePipeline(src)
	if err != nil {
		tb.Fatal(err)
	}
	dev := NewGPUSoftwareDevice(w, h, GPUViewConfig{ColorFormat: GPUFormatRGBA8Unorm})
	tb.Cleanup(dev.Close)
	blend := GPUBlendComponent{SrcFactor: GPUBlendSrcAlpha, DstFactor: GPUBlendOneMinusSrcAlpha, Operation: GPUBlendAdd}
	if _, err := dev.Submit(GPUFrame{Ops: []GPUResourceOp{{Kind: GPUOpCreatePipeline, ID: 1, Pipeline: &GPUPipelineDesc{
		Vertex:   GPUShaderStage{IR: p.IR, EntryPoint: "vs_main"},
		Fragment: GPUShaderStage{IR: p.IR, EntryPoint: "fs_main"},
		Targets:  []GPUColorTargetState{{Format: GPUFormatRGBA8Unorm, WriteMask: GPUColorWriteAll, Blend: &GPUBlendState{Color: blend, Alpha: blend}}},
	}}}}); err != nil {
		tb.Fatal(err)
	}
	return dev, GPUFrame{Passes: []GPUPass{{
		ColorAttachments: []GPUColorAttachment{{LoadOp: GPULoadClear, StoreOp: GPUStoreStore}},
		Commands: append(setup, []GPUCommand{
			{Kind: GPUCmdSetPipeline, ID: 1},
			{Kind: GPUCmdDraw, U0: 3},
			{Kind: GPUCmdDraw, U0: 3},
		}...),
	}}}
}

// TestGPUSoftwareRasterWorkersFollowFragmentCost draws small targets, whose shader decides how many workers share them (#5822).
func TestGPUSoftwareRasterWorkersFollowFragmentCost(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(8))
	for _, c := range []struct {
		name   string
		src    string
		size   int
		setup  []GPUCommand
		writes bool
		want   int
	}{
		{name: "cheap", src: flatFS, size: 32, want: 0},
		{name: "costly", src: marchFS, size: 64, want: 8},
		{name: "costly and writing storage", src: marchFS, size: 64, writes: true, want: 0},
		{name: "costly on few pixels", src: marchFS, size: 4, want: 0},
		{name: "costly on few rows", src: marchFS, size: 16, want: 4},
		{name: "costly in a small scissor", src: marchFS, size: 64, setup: []GPUCommand{{Kind: GPUCmdSetScissor, I0: 8, I1: 8, I2: 4, I3: 4}}, want: 0},
		{name: "costly in a small viewport", src: marchFS, size: 64, setup: []GPUCommand{{Kind: GPUCmdSetViewport, F0: 8, F1: 8, F2: 4, F3: 4, F5: 1}}, want: 0},
		{name: "cheap on a large target", src: flatFS, size: 128, want: 8},
	} {
		t.Run(c.name, func(t *testing.T) {
			dev, frame := fullscreenDraw(t, c.src, c.size, c.size, c.setup...)
			dev.pipelines[1].prog.writes = c.writes
			if _, err := dev.Submit(frame); err != nil {
				t.Fatal(err)
			}
			got := 0
			if dev.rasterPool != nil {
				got = len(dev.rasterPool.workers)
			}
			if got != c.want {
				t.Errorf("%d workers, want %d", got, c.want)
			}
		})
	}
}

// TestGPUSoftwareSmallCostlyDrawMatchesSerial draws small targets with as many workers as their shaders ask for under several GOMAXPROCS, and compares every byte with a serial render.
func TestGPUSoftwareSmallCostlyDrawMatchesSerial(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(0))
	deriv, err := cachedRasterLitDerivProg()
	if err != nil {
		t.Fatal(err)
	}
	march := func(w, h, workers int) []byte {
		dev, frame := fullscreenDraw(t, marchFS, w, h)
		dev.rasterWorkers = workers
		if _, err := dev.Submit(frame); err != nil {
			t.Fatal(err)
		}
		return dev.SurfaceImage().Pix
	}
	for _, size := range [][2]int{{64, 64}, {61, 43}, {17, 90}} {
		w, h := size[0], size[1]
		wantMarch, wantLit, wantDeriv := march(w, h, 1), renderRasterLit(t, w, h, 1, 12), renderRasterLitProg(t, deriv, w, h, 1, 12)
		for _, procs := range []int{1, 2, 3, 7, 16, 32} {
			t.Run(fmt.Sprintf("%dx%d/procs=%d", w, h, procs), func(t *testing.T) {
				runtime.GOMAXPROCS(procs)
				if !bytes.Equal(march(w, h, 0), wantMarch) {
					t.Error("a loop that ends early differs from the serial render")
				}
				if !bytes.Equal(renderRasterLit(t, w, h, 0, 12), wantLit) {
					t.Error("the lit scene differs from the serial render")
				}
				if !bytes.Equal(renderRasterLitProg(t, deriv, w, h, 0, 12), wantDeriv) {
					t.Error("the lit scene with derivatives differs from the serial render")
				}
			})
		}
	}
}

// TestSoftwareFragmentCost checks how loops, calls and branches weigh in a fragment's estimated cost.
func TestSoftwareFragmentCost(t *testing.T) {
	cost := func(body string) float64 {
		p, err := wgsl.CompilePipeline(`
fn helper(x: f32) -> f32 { return sin(x) * 0.5 + cos(x) * 0.25; }
@fragment
fn fs_main(@builtin(position) pos: vec4<f32>) -> @location(0) vec4<f32> {
	var s = pos.x;
	` + body + `
	return vec4<f32>(s, s, s, 1.0);
}
`)
		if err != nil {
			t.Fatal(err)
		}
		return newSoftProgram(p.IR).fragCost
	}
	base := cost("")
	one := cost("s = helper(s);") - base
	if inline := cost("s = sin(s) * 0.5 + cos(s) * 0.25;") - base; one <= inline {
		t.Errorf("a call costs %v, want more than its body's %v", one, inline)
	}
	if two := cost("s = helper(s); s = helper(s);") - base; two != 2*one {
		t.Errorf("two calls cost %v, want %v", two, 2*one)
	}
	if loop := cost("for (var i = 0; i < 48; i = i + 1) { s = helper(s); }") - base; loop < softLoopPasses*one {
		t.Errorf("a loop of calls costs %v, want at least %v", loop, softLoopPasses*one)
	}
	if known := cost("for (var i = 10; i >= 0; i -= 2) { s = helper(s); }") - base; known < 6*one || known >= 7*one {
		t.Errorf("a loop of 6 passes costs %v, want about %v", known, 6*one)
	}
	cheap, both := cost("if (s > 1.0) { s = helper(s); }")-base, cost("if (s > 1.0) { s = helper(s); } else { s = 1.0; }")-base
	if cheap != both {
		t.Errorf("a cheaper else branch changes an if's cost from %v to %v", cheap, both)
	}
}

// BenchmarkGPUSoftwareSmallCostlyDraw draws a ray-marching shader over a small target serially and with the workers its cost asks for.
func BenchmarkGPUSoftwareSmallCostlyDraw(b *testing.B) {
	for _, workers := range []int{1, 0} {
		name := "serial"
		if workers == 0 {
			name = "default"
		}
		b.Run(name+"/64x64", func(b *testing.B) {
			dev, frame := fullscreenDraw(b, marchFS, 64, 64)
			dev.rasterWorkers = workers
			b.ReportAllocs()
			for b.Loop() {
				if _, err := dev.Submit(frame); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
