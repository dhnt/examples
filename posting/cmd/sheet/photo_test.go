package main

import (
	"image"
	"image/color"
	"testing"
)

func TestAllOrientations(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 3, 2))
	copy(src.Pix, "abcdef")
	for i, want := range []string{"abcdef", "cbafed", "fedcba", "defabc", "adbecf", "daebfc", "fcebda", "cfbead"} {
		got := upright(src, i+1)
		var pixels []byte
		for y := 0; y < got.Bounds().Dy(); y++ {
			for x := 0; x < got.Bounds().Dx(); x++ {
				pixels = append(pixels, color.GrayModel.Convert(got.At(x, y)).(color.Gray).Y)
			}
		}
		if string(pixels) != want {
			t.Errorf("orientation %d gave %q, want %q", i+1, pixels, want)
		}
	}
}
