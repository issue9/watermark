// SPDX-FileCopyrightText: 2026 caixw
//
// SPDX-License-Identifier: MIT

package watermark

import (
	"image"
	"image/color"
	"image/gif"
	"testing"
	"time"

	"github.com/issue9/assert/v6"
	"github.com/spf13/pngn"
)

func TestWatermark_GIFPalette(t *testing.T) {
	a := assert.New(t, true)
	bg := image.NewPaletted(image.Rect(0, 0, 6, 1), color.Palette{color.Black, color.White, color.Transparent})
	copy(bg.Pix, []uint8{0, 1, 2, 0, 1, 0})
	red, green := color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}
	blue, yellow := color.RGBA{B: 255, A: 255}, color.RGBA{R: 255, G: 255, A: 255}
	first := image.NewPaletted(image.Rect(0, 0, 3, 1), color.Palette{red, color.Transparent, green})
	second := image.NewPaletted(first.Bounds(), color.Palette{blue, color.Transparent, yellow})
	copy(first.Pix, []uint8{0, 1, 2})
	copy(second.Pix, first.Pix)

	src := &gif.GIF{Image: []*image.Paletted{bg, bg, bg}, Delay: []int{1, 2, 3}, LoopCount: 4}
	mark := &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{1, 1}}
	out := markAndDecodeAnimate(t, src, mark, ".gif", TopRight, gif.EncodeAll, gif.DecodeAll)
	a.Equal(out.Delay, src.Delay).Equal(out.LoopCount, src.LoopCount)
	a.Equal(len(out.Image), len(src.Image))

	for i, frame := range out.Image { // 水印帧循环使用，透明处仍显示原图。
		want := mark.Image[i%len(mark.Image)]
		for x, c := range []color.Color{color.Black, color.White, color.Transparent, want.At(0, 0), color.White, want.At(2, 0)} {
			a.Equal(color.RGBAModel.Convert(frame.At(x, 0)), color.RGBAModel.Convert(c), "frame %d, x=%d", i, x)
		}
	}
}

func TestWatermark_GIFPartialFrames(t *testing.T) {
	a := assert.New(t, true)
	p := color.Palette{color.Black, color.White}
	bg := image.NewPaletted(image.Rect(0, 0, 4, 1), p)
	left := image.NewPaletted(image.Rect(1, 0, 2, 1), p)
	right := image.NewPaletted(image.Rect(2, 0, 4, 1), p)
	left.Pix[0], right.Pix[0] = 1, 1
	red := color.RGBA{R: 255, A: 255}
	mark := image.NewPaletted(image.Rect(0, 0, 1, 1), color.Palette{red})
	out := markAndDecodeAnimate(t,
		&gif.GIF{Image: []*image.Paletted{bg, left, right}, Delay: []int{1, 2, 3}},
		&gif.GIF{Image: []*image.Paletted{mark}, Delay: []int{0}},
		".gif",
		TopRight,
		gif.EncodeAll, gif.DecodeAll,
	)
	a.Equal(out.Image[1].Bounds(), left.Bounds())
	a.Equal(out.Image[2].Bounds(), right.Bounds())
	a.Equal(color.RGBAModel.Convert(out.Image[1].At(1, 0)), color.RGBAModel.Convert(color.White))
	a.Equal(color.RGBAModel.Convert(out.Image[2].At(2, 0)), color.RGBAModel.Convert(color.White))
	a.Equal(color.RGBAModel.Convert(out.Image[2].At(3, 0)), red)
}

func TestWatermark_GIFLogicalCanvas(t *testing.T) {
	a := assert.New(t, true)
	palette := color.Palette{color.Black, color.RGBA{R: 0xff, A: 0xff}}
	first := image.NewPaletted(image.Rect(0, 0, 2, 2), palette)
	second := image.NewPaletted(image.Rect(5, 2, 8, 4), palette)
	for i := range second.Pix {
		second.Pix[i] = 0
	}
	bg := &gif.GIF{
		Image: []*image.Paletted{first, second},
		Delay: []int{1, 1},
		Config: image.Config{
			ColorModel: palette,
			Width:      8,
			Height:     4,
		},
	}

	markFrame := image.NewPaletted(image.Rect(0, 0, 3, 1), color.Palette{color.RGBA{B: 0xff, A: 0xff}})
	mark := &gif.GIF{Image: []*image.Paletted{markFrame}, Delay: []int{0}}
	out := markAndDecodeAnimate(t, bg, mark, ".gif", BottomRight, gif.EncodeAll, gif.DecodeAll)

	a.Equal(out.Config.Width, 8).Equal(out.Config.Height, 4)
	a.Equal(out.Image[0].Bounds(), first.Bounds())
	a.Equal(out.Image[1].Bounds(), second.Bounds())
	for x := 5; x < 8; x++ {
		a.Equal(color.RGBAModel.Convert(out.Image[1].At(x, 3)), color.RGBAModel.Convert(color.RGBA{B: 0xff, A: 0xff}))
	}
}

func TestWatermark_GIFFullPalette(t *testing.T) {
	a := assert.New(t, true)
	p := make(color.Palette, 256)
	bg := image.NewPaletted(image.Rect(0, 0, 257, 1), p)
	for i := range 255 {
		p[i] = color.Gray{Y: uint8(i)}
		bg.Pix[i] = uint8(i)
	}
	p[255] = color.Transparent
	bg.Pix[255] = 255
	red := color.RGBA{R: 255, A: 255}
	mark := image.NewPaletted(image.Rect(0, 0, 1, 1), color.Palette{red})
	out := markAndDecodeAnimate(t,
		&gif.GIF{Image: []*image.Paletted{bg}, Delay: []int{0}},
		&gif.GIF{Image: []*image.Paletted{mark}, Delay: []int{0}},
		".gif",
		TopRight,
		gif.EncodeAll, gif.DecodeAll,
	)
	frame := out.Image[0]
	a.Equal(color.RGBAModel.Convert(frame.At(256, 0)), red)
	a.Equal(color.RGBAModel.Convert(frame.At(255, 0)), color.RGBA{})
	for x := range 255 {
		c := color.RGBAModel.Convert(frame.At(x, 0)).(color.RGBA)
		a.True(c.A == 255 && c.R == c.G && c.G == c.B && int(c.R) >= x-1 && int(c.R) <= x+1)
	}
}

func TestWatermark_GIFMarkOnAPNG(t *testing.T) {
	a := assert.New(t, true)
	black := color.NRGBA{A: 0xff}
	white := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	transparent := color.NRGBA{}
	bgFrame := image.NewNRGBA(image.Rect(0, 0, 6, 1))
	for x, c := range []color.NRGBA{black, white, transparent, black, white, transparent} {
		bgFrame.SetNRGBA(x, 0, c)
	}
	bg := &pngn.PNG{Image: []image.Image{bgFrame, bgFrame, bgFrame}, Delay: []float64{0.1, 0.2, 0.3}, LoopCount: 4}

	red, green := color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}
	blue, yellow := color.RGBA{B: 255, A: 255}, color.RGBA{R: 255, G: 255, A: 255}
	first := image.NewPaletted(image.Rect(0, 0, 3, 1), color.Palette{red, color.Transparent, green})
	second := image.NewPaletted(first.Bounds(), color.Palette{blue, color.Transparent, yellow})
	copy(first.Pix, []uint8{0, 1, 2})
	copy(second.Pix, first.Pix)
	mark := &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{1, 1}}

	out := markAndDecodeCross(t, bg, ".apng", encodeAPNG, decodeAPNG, mark, ".gif", gif.EncodeAll, TopRight)
	a.Length(out.Delay, len(bg.Delay))
	for i := range bg.Delay {
		a.InDelta(out.Delay[i], bg.Delay[i], 1e-9)
	}
	a.Equal(out.LoopCount, bg.LoopCount)
	a.Equal(len(out.Image), len(bg.Image))
	for i, frame := range out.Image {
		want := mark.Image[i%len(mark.Image)]
		for x, c := range []color.Color{black, white, transparent, want.At(0, 0), white, want.At(2, 0)} {
			a.Equal(color.NRGBAModel.Convert(frame.At(x, 0)), color.NRGBAModel.Convert(c), "frame %d, x=%d", i, x)
		}
	}
}

func TestWebP_GIFMarkOnWebP(t *testing.T) {
	a := assert.New(t, true)
	black := color.NRGBA{A: 0xff}
	white := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	bg := &webPTestAnim{
		frames: []image.Image{
			solidNRGBA(image.Rect(0, 0, 6, 1), black),
			solidNRGBA(image.Rect(0, 0, 6, 1), white),
			solidNRGBA(image.Rect(0, 0, 6, 1), black),
		},
		durations: []time.Duration{webPDuration(100), webPDuration(200), webPDuration(300)},
		loopCount: 4,
	}

	red, green := color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}
	blue, yellow := color.RGBA{B: 255, A: 255}, color.RGBA{R: 255, G: 255, A: 255}
	first := image.NewPaletted(image.Rect(0, 0, 3, 1), color.Palette{red, color.Transparent, green})
	second := image.NewPaletted(first.Bounds(), color.Palette{blue, color.Transparent, yellow})
	copy(first.Pix, []uint8{0, 1, 2})
	copy(second.Pix, first.Pix)
	mark := &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{1, 1}}

	out := markAndDecodeCross(t, bg, ".webp", encodeWebPTestAnim, decodeWebPTestAnim, mark, ".gif", gif.EncodeAll, TopRight)
	a.Equal(out.loopCount, bg.loopCount)
	a.Equal(out.durations, bg.durations)
	a.Length(out.frames, len(bg.frames))
	for i, frame := range out.frames {
		want := mark.Image[i%len(mark.Image)]
		base := color.NRGBA{A: 0xff}
		if i == 1 {
			base = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
		}
		for x, c := range []color.Color{base, base, base, want.At(0, 0), base, want.At(2, 0)} {
			a.Equal(color.NRGBAModel.Convert(frame.At(x, 0)), color.NRGBAModel.Convert(c), "frame %d, x=%d", i, x)
		}
	}
}
