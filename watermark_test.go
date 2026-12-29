// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package watermark

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"io"
	"os"
	"testing"

	"github.com/issue9/assert/v5"
)

// 复制文件到 output 目录下，并重命名。
func copyBackgroundFile(a *assert.Assertion, dest, src string) {
	destFile, err := os.Create(dest)
	a.NotError(err).NotNil(destFile)

	srcFile, err := os.Open(src)
	a.NotError(err).NotNil(srcFile)

	n, err := io.Copy(destFile, srcFile)
	a.NotError(err).True(n >= 0)

	destFile.Close()
	srcFile.Close()
}

// 输出各种组合的水印图片。
// bgExt 表示背景图片的扩展名。
// water 表示水印图片的扩展名。
func output(a *assert.Assertion, pos Pos, bgExt, waterExt string) {
	water := "./testdata/watermark" + waterExt
	src := "./testdata/background" + bgExt
	dest := "./testdata/output/" + waterExt[1:] + bgExt

	copyBackgroundFile(a, dest, src)

	// 添加水印
	w, err := NewFromFile(water, 10, pos)
	a.NotError(err).NotNil(w)
	a.NotError(w.MarkFile(dest))
}

func TestNewFromFile(t *testing.T) {
	a := assert.New(t, false)

	w, err := NewFromFile("./testdata/watermark.unsupported", 10, TopLeft)
	a.Equal(err, ErrUnsupportedWatermarkType).Nil(w)

	a.Panic(func() {
		w, err = NewFromFile("./testdata/watermark.png", 10, -1)
	})

	src := "./testdata/background.unsupported"
	dest := "./testdata/output/unsupported.unsupported"
	copyBackgroundFile(a, dest, src)

	w, err = NewFromFile("./testdata/watermark.png", 10, TopLeft)
	a.NotError(err).NotNil(w)
	err = w.MarkFile(dest)
	a.Equal(err, ErrUnsupportedWatermarkType)
}

func TestWatermark_MarkFile(t *testing.T) {
	a := assert.New(t, false)

	output(a, TopLeft, ".jpg", ".jpg")
	output(a, TopRight, ".jpg", ".png")
	output(a, Center, ".jpg", ".gif")

	output(a, BottomLeft, ".png", ".jpg")
	output(a, BottomRight, ".png", ".png")
	output(a, Center, ".png", ".gif")

	output(a, BottomLeft, ".gif", ".jpg")
	output(a, BottomRight, ".gif", ".png")
	output(a, Center, ".gif", ".gif")
}

func markAndDecodeGIF(t *testing.T, bg, mark *gif.GIF) *gif.GIF {
	t.Helper()
	a := assert.New(t, true)
	var buf bytes.Buffer
	a.NotError(gif.EncodeAll(&buf, mark))
	w, err := New(&buf, ".gif", 0, TopRight)
	a.NotError(err)
	f, err := os.CreateTemp(t.TempDir(), "*.gif")
	a.NotError(err)
	defer f.Close()
	a.NotError(gif.EncodeAll(f, bg))
	_, err = f.Seek(0, io.SeekStart)
	a.NotError(err)
	a.NotError(w.Mark(f, ".gif"))
	_, err = f.Seek(0, io.SeekStart)
	a.NotError(err)
	out, err := gif.DecodeAll(f)
	a.NotError(err)
	return out
}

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
	out := markAndDecodeGIF(t, src, mark)
	a.Equal(out.Delay, src.Delay).Equal(out.LoopCount, src.LoopCount)
	a.Equal(len(out.Image), len(src.Image))
	for i, frame := range out.Image {
		// 水印帧循环使用，透明处仍显示原图。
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
	out := markAndDecodeGIF(t,
		&gif.GIF{Image: []*image.Paletted{bg, left, right}, Delay: []int{1, 2, 3}},
		&gif.GIF{Image: []*image.Paletted{mark}, Delay: []int{0}},
	)
	a.Equal(out.Image[1].Bounds(), left.Bounds())
	a.Equal(out.Image[2].Bounds(), right.Bounds())
	a.Equal(color.RGBAModel.Convert(out.Image[1].At(1, 0)), color.RGBAModel.Convert(color.White))
	a.Equal(color.RGBAModel.Convert(out.Image[2].At(2, 0)), color.RGBAModel.Convert(color.White))
	a.Equal(color.RGBAModel.Convert(out.Image[2].At(3, 0)), red)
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
	out := markAndDecodeGIF(t,
		&gif.GIF{Image: []*image.Paletted{bg}, Delay: []int{0}},
		&gif.GIF{Image: []*image.Paletted{mark}, Delay: []int{0}},
	)
	frame := out.Image[0]
	a.Equal(color.RGBAModel.Convert(frame.At(256, 0)), red)
	a.Equal(color.RGBAModel.Convert(frame.At(255, 0)), color.RGBA{})
	for x := range 255 {
		c := color.RGBAModel.Convert(frame.At(x, 0)).(color.RGBA)
		a.True(c.A == 255 && c.R == c.G && c.G == c.B && int(c.R) >= x-1 && int(c.R) <= x+1)
	}
}

func TestIsAllowExt(t *testing.T) {
	a := assert.New(t, false)

	a.True(IsAllowExt(".jpg"))
	a.True(IsAllowExt(".JPeG"))
	a.True(IsAllowExt(".png"))
	a.True(IsAllowExt(".Gif"))

	a.Panic(func() { IsAllowExt("") })
	a.Panic(func() { IsAllowExt("gif") })
}

func TestWater_checkTooLarge(t *testing.T) {
	a := assert.New(t, false)

	w, err := NewFromFile("./testdata/watermark.png", 10, BottomRight)
	a.NotError(err).NotNil(w)
	dst := image.Rect(0, 0, w.image.Bounds().Dx(), w.image.Bounds().Dy())
	a.Equal(w.checkTooLarge(image.Point{X: 0, Y: 0}, dst), ErrWatermarkTooLarge)

	// padding 为 0 正好 1：1 覆盖
	w.padding = 0
	dst = image.Rect(0, 0, w.image.Bounds().Dx(), w.image.Bounds().Dy())
	a.NotError(w.checkTooLarge(image.Point{X: 0, Y: 0}, dst))
}
