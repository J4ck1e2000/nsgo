package shader

import "testing"

const benchKageFragment = `package main

var Time float
var Tint vec4

func Fragment(dst vec4, pos vec2) vec4 {
	sz := image0Size()
	uv := pos / max(rectSize(), vec2(1))
	c0 := image0At(uv * sz)
	c1 := image0At((uv + vec2(0.01, 0.0)) * sz)
	wave := 0.5 + 0.5*sin(Time + uv.x*6.2831853)
	return mix(c0, c1, wave) * Tint
}
`

func BenchmarkImagesOf(b *testing.B) {
	src := []byte(benchKageFragment)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		n, err := imagesOf(src)
		if err != nil || n != 1 {
			b.Fatalf("imagesOf: n=%d err=%v", n, err)
		}
	}
}

func BenchmarkCompileFragment(b *testing.B) {
	src := []byte(benchKageFragment)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := CompileFragment(src); err != nil {
			b.Fatal(err)
		}
	}
}

func TestImagesOfParity(t *testing.T) {
	cases := []struct {
		src     string
		want    int
		wantErr bool
	}{
		{"package main\nfunc Fragment(dst vec4) vec4 { return vec4(1) }", 0, false},
		{"image0At(p)", 1, false},
		{"image0Size() + image2At(p)", 3, false},
		{"image3Size()", 4, false},
		{"myimage3At(p) image1At_extra(p) image0At2(p)", 0, false},
		{"foo.image1Size()", 2, false},
		{"image4At(p)", 0, true},
		{"image9Size()", 0, true},
	}
	for _, tc := range cases {
		got, err := imagesOf([]byte(tc.src))
		if tc.wantErr {
			if err == nil {
				t.Errorf("imagesOf(%q): expected error, got %d", tc.src, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("imagesOf(%q): got (%d, %v), want (%d, nil)", tc.src, got, err, tc.want)
		}
	}
}
