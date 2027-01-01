package driver

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/shader/wgsl"
)

// structMarchSrc marches a ray 64 steps, each through a helper that takes a struct and returns one, as a ray-marching impostor shader does (#5821).
const structMarchSrc = `
struct Ray { pos: vec3<f32>, dir: vec3<f32>, t: f32 }
fn advance(r: Ray, k: f32) -> Ray {
	var o = r;
	let d = length(r.pos) - 0.5;
	o.pos = r.pos + r.dir * d * k;
	o.t = r.t + d * k;
	return o;
}
@fragment
fn fs_main(@builtin(position) pos: vec4<f32>) -> @location(0) vec4<f32> {
	var r = Ray(vec3<f32>(pos.xy * 0.01, -2.0), vec3<f32>(0.0, 0.0, 1.0), 0.0);
	for (var i = 0; i < 64; i = i + 1) {
		r = advance(r, 0.5);
	}
	return vec4<f32>(r.pos, r.t);
}
`

func compileSoftFragment(tb testing.TB, src string) *softDrawCtx {
	tb.Helper()
	p, err := wgsl.CompilePipeline(src)
	if err != nil {
		tb.Fatal(err)
	}
	block := p.IR.FragmentFunc.Block
	return &softDrawCtx{
		prog:       p.IR,
		sp:         newSoftProgram(p.IR),
		fragLocals: make([]irVal, block.LocalVarIndexOffset+len(block.LocalVars)),
	}
}

// BenchmarkGPUSoftwareStructHelper shades one fragment, so its allocations are a pixel's.
func BenchmarkGPUSoftwareStructHelper(b *testing.B) {
	ctx := compileSoftFragment(b, structMarchSrc)
	pos := [4]float32{1, 1, 0, 1}
	ctx.runFragment(pos, nil, true)
	b.ReportAllocs()
	for b.Loop() {
		ctx.runFragment(pos, nil, true)
	}
}

// TestSoftwareStructCopiesAreValues checks that an aggregate argument, return value and assignment is a copy, whatever its source and destination share.
func TestSoftwareStructCopiesAreValues(t *testing.T) {
	const decls = `
struct Inner { v: vec2<f32>, k: f32 }
struct Outer { a: Inner, b: Inner, list: array<Inner, 3> }
var<private> g: Outer;
var<private> calls: i32;
fn make(x: f32) -> Outer {
	var o: Outer;
	o.a = Inner(vec2<f32>(x, x + 1.0), x + 2.0);
	o.b = Inner(vec2<f32>(x + 3.0, x + 4.0), x + 5.0);
	for (var i = 0; i < 3; i = i + 1) {
		o.list[i] = Inner(vec2<f32>(x + 10.0 * f32(i), 0.0), f32(i));
	}
	return o;
}
fn bump(o: Outer) -> Outer { var c = o; c.a.k = c.a.k + 100.0; c.list[1].k = 50.0; return c; }
fn swapped(o: Outer) -> Outer { return Outer(o.b, o.a, o.list); }
fn getG() -> Outer { return g; }
fn pick(o: Outer, i: i32) -> Inner { return o.list[i]; }
fn setG(x: f32) -> i32 { g = make(x); calls = calls + 1; return 1; }
fn sum(p: Outer, q: Outer) -> f32 { return p.a.k * 1000.0 + q.a.k; }
fn viaPtr(p: ptr<function, Outer>) -> Outer { let old = *p; (*p).a.k = 7.0; (*p).b = (*p).a; return old; }
fn deep(o: Outer, x: f32) -> Outer { return bump(bump(swapped(make(o.a.k + x)))); }
`
	for _, c := range []struct {
		name, body string
		want       [4]float32
	}{
		{"argument", `var o = make(1.0); let n = bump(o); return vec4<f32>(o.a.k, n.a.k, o.list[1].k, n.list[1].k);`, [4]float32{3, 103, 1, 50}},
		{"assignment", `var o = make(1.0); var n = o; n.a.k = 9.0; n.list[2] = n.a; n.a.k = 8.0; return vec4<f32>(o.a.k, n.a.k, n.list[2].k, o.list[2].k);`, [4]float32{3, 8, 9, 2}},
		{"swap in place", `var o = make(1.0); o = Outer(o.b, o.a, o.list); return vec4<f32>(o.a.k, o.b.k, o.a.v.x, o.b.v.x);`, [4]float32{6, 3, 4, 1}},
		{"swap by call", `var o = make(1.0); o = swapped(o); o = swapped(swapped(swapped(o))); return vec4<f32>(o.a.k, o.b.k, o.a.v.x, o.list[2].v.x);`, [4]float32{3, 6, 1, 21}},
		{"rotate elements", `var o = make(1.0); let t = o.list[0]; o.list[0] = o.list[1]; o.list[1] = o.list[2]; o.list[2] = t; return vec4<f32>(o.list[0].k, o.list[1].k, o.list[2].k, t.v.x);`, [4]float32{1, 2, 0, 1}},
		{"self", `var o = make(1.0); o = o; o.list = o.list; o.a = o.a; return vec4<f32>(o.a.k, o.list[1].k, o.b.k, 0.0);`, [4]float32{3, 1, 6, 0}},
		{"two calls in one expression", `return vec4<f32>(sum(make(1.0), make(2.0)), sum(bump(make(1.0)), swapped(make(2.0))), make(4.0).a.k, pick(make(5.0), 2).v.x);`, [4]float32{3004, 103007, 6, 25}},
		{"nested calls", `let o = deep(make(1.0), 2.0); return vec4<f32>(o.a.k, o.b.k, o.list[1].k, o.list[2].k);`, [4]float32{210, 7, 50, 2}},
		{"private returned then changed", `g = make(1.0); let old = getG(); g.a.k = 40.0; let now = getG(); return vec4<f32>(old.a.k, now.a.k, g.b.k, 0.0);`, [4]float32{3, 40, 6, 0}},
		{"a later argument changes an earlier one", `g = make(1.0); let k = sum(g, make(f32(setG(5.0)))); return vec4<f32>(k, g.a.k, f32(calls), 0.0);`, [4]float32{3003, 7, 1, 0}},
		{"the index changes the value assigned", `g = make(1.0); var l: array<Outer, 2>; l[setG(5.0)] = g; return vec4<f32>(l[1].a.k, g.a.k, l[0].a.k, f32(calls));`, [4]float32{7, 7, 0, 1}},
		{"pointer", `var o = make(1.0); let old = viaPtr(&o); return vec4<f32>(old.a.k, o.a.k, old.b.k, o.b.k);`, [4]float32{3, 7, 6, 7}},
		{"declared in a loop", `var s = 0.0; for (var i = 0; i < 3; i = i + 1) { var o: Outer; s = s + o.a.k; o = make(1.0); s = s + o.a.k; } return vec4<f32>(s, 0.0, 0.0, 0.0);`, [4]float32{9, 0, 0, 0}},
		{"kept across a loop of calls", `var o = make(1.0); var p = o; for (var i = 0; i < 70; i = i + 1) { o = bump(o); if (i == 3) { p = o; } } return vec4<f32>(o.a.k, p.a.k, p.list[1].k, o.b.k);`, [4]float32{7003, 403, 50, 6}},
		{"out of range element", `var o = make(1.0); var i = 5; o.a = pick(o, i); let k = o.a.k; o.a = o.b; return vec4<f32>(k, o.a.k, o.a.v.x, 0.0);`, [4]float32{2, 6, 4, 0}},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := compileSoftFragment(t, decls+"@fragment fn fs_main() -> @location(0) vec4<f32> {\n"+c.body+"\n}\n")
			// Again, as a second fragment reuses what the first one left.
			for range 2 {
				outs, _, discarded := ctx.runFragment([4]float32{}, nil, true)
				if discarded || outs[0] != c.want {
					t.Fatalf("got %v, want %v", outs[0], c.want)
				}
			}
		})
	}
}

// TestSoftwareStructCopiesDoNotAllocate shades a fragment whose struct arguments, returns and assignments run in a loop: once warm it allocates nothing, and the stack of temporaries stays as large as one pass needs, however many run.
func TestSoftwareStructCopiesDoNotAllocate(t *testing.T) {
	ctx := compileSoftFragment(t, structMarchSrc)
	pos := [4]float32{1, 1, 0, 1}
	ctx.runFragment(pos, nil, true)
	if n := testing.AllocsPerRun(10, func() { ctx.runFragment(pos, nil, true) }); n != 0 {
		t.Errorf("a warm fragment made %v allocations, want none", n)
	}
	if n := len(ctx.temps.buf); n > 64 {
		t.Errorf("64 passes of a loop left a stack of %d temporaries, want at most one pass's", n)
	}
}
