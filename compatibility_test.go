package gowebper_test

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/eringen/gowebper"
	"github.com/eringen/gowebper/internal/vp8ldec"
)

type compatibilityCase struct {
	name string
	img  image.Image
}

func compatibilityImages() []compatibilityCase {
	noise := func(flatGreen, alpha bool) *image.NRGBA {
		rng := rand.New(rand.NewSource(1))
		img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
		for y := 0; y < 64; y++ {
			for x := 0; x < 64; x++ {
				c := color.NRGBA{R: uint8(rng.Intn(256)), B: uint8(rng.Intn(256)), A: 255}
				if !flatGreen {
					c.G = uint8(rng.Intn(256))
				}
				if alpha {
					c.A = uint8(rng.Intn(256))
				}
				img.SetNRGBA(x, y, c)
			}
		}
		return img
	}
	cases := []compatibilityCase{
		{"gradient32", makeGradient(32, 32)},
		{"gradient64", makeGradient(64, 64)},
		{"noise", noise(false, false)},
		{"alpha", noise(false, true)},
		// A constant green channel produces a two-symbol green Huffman tree
		// containing a backward-reference symbol above 255.
		{"flat_green", noise(true, false)},
	}
	// Exercise every palette packing boundary, including partial bytes at
	// the right edge and nonzero RGB values under fully transparent pixels.
	for _, size := range []int{1, 2, 3, 4, 5, 16, 17, 256} {
		img := image.NewNRGBA(image.Rect(0, 0, 33, 17))
		for y := 0; y < 17; y++ {
			for x := 0; x < 33; x++ {
				i := uint8((x + 33*y) % size)
				img.SetNRGBA(x, y, color.NRGBA{R: i, G: i*11 + 7, B: i*17 + 31, A: i * 19})
			}
		}
		cases = append(cases, compatibilityCase{fmt.Sprintf("palette%d", size), img})
	}
	// Repeating a random prefix at distance 6*64+4 exercises spatial code
	// 81; the old table encoded it as 75 (a different row in libwebp).
	base := noise(false, false)
	repeated := image.NewNRGBA(image.Rect(0, 0, 64, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 64; x++ {
			i := (y*64 + x) % 388
			repeated.SetNRGBA(x, y, base.NRGBAAt(i%64, i/64))
		}
	}
	cases = append(cases, compatibilityCase{"spatial_distance", repeated})
	// Check the input's stride and bounds as well as decoded pixel values.
	cases = append(cases, compatibilityCase{"subimage", base.SubImage(image.Rect(3, 5, 44, 38))})
	return cases
}

func forCompatibilityEncodings(t *testing.T, check func(*testing.T, image.Image, []byte)) {
	t.Helper()
	for _, tc := range compatibilityImages() {
		t.Run(tc.name, func(t *testing.T) {
			for level := -1; level <= 9; level++ {
				name := fmt.Sprintf("level%d", level)
				var opts *gowebper.Options
				if level < 0 {
					name = "default"
				} else {
					opts = &gowebper.Options{Level: level}
				}
				t.Run(name, func(t *testing.T) {
					data, err := gowebper.EncodeToBytes(tc.img, opts)
					if err != nil {
						t.Fatal(err)
					}
					check(t, tc.img, data)
				})
			}
		})
	}
}

func compareExactPixels(t *testing.T, want, got image.Image) {
	t.Helper()
	wb, gb := want.Bounds(), got.Bounds()
	if wb.Size() != gb.Size() {
		t.Fatalf("size: want %v, got %v", wb.Size(), gb.Size())
	}
	for y := 0; y < wb.Dy(); y++ {
		for x := 0; x < wb.Dx(); x++ {
			// RGBA() compares premultiplied colors and hides changes under
			// zero alpha. NRGBA comparison preserves all four channel bytes.
			w := color.NRGBAModel.Convert(want.At(wb.Min.X+x, wb.Min.Y+y)).(color.NRGBA)
			g := color.NRGBAModel.Convert(got.At(gb.Min.X+x, gb.Min.Y+y)).(color.NRGBA)
			if w != g {
				t.Fatalf("pixel (%d,%d): want %v, got %v", x, y, w, g)
			}
		}
	}
}

func TestLosslessCompatibility(t *testing.T) {
	forCompatibilityEncodings(t, func(t *testing.T, want image.Image, data []byte) {
		got, err := vp8ldec.DecodeBytes(data)
		if err != nil {
			t.Fatal(err)
		}
		compareExactPixels(t, want, got)
	})
}

// This independent oracle is test-only. The encoder remains pure Go and has
// no dependency on libwebp. CI requires dwebp so this test cannot silently skip.
func TestLibwebpCompatibility(t *testing.T) {
	dwebp, err := exec.LookPath("dwebp")
	if err != nil {
		if os.Getenv("GOWEBPER_REQUIRE_LIBWEBP") == "1" {
			t.Fatal("dwebp is required by GOWEBPER_REQUIRE_LIBWEBP=1")
		}
		t.Skip("install libwebp's dwebp to run external compatibility checks")
	}
	forCompatibilityEncodings(t, func(t *testing.T, want image.Image, data []byte) {
		dir := t.TempDir()
		src, dst := filepath.Join(dir, "encoded.webp"), filepath.Join(dir, "decoded.png")
		if err := os.WriteFile(src, data, 0600); err != nil {
			t.Fatal(err)
		}
		output, err := exec.Command(dwebp, src, "-o", dst).CombinedOutput()
		if err != nil {
			t.Fatalf("libwebp rejected the output: %v\n%s", err, output)
		}
		f, err := os.Open(dst)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		got, err := png.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		compareExactPixels(t, want, got)
	})
}
