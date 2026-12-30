// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package watermark

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/issue9/assert/v6"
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
// waterExt 表示水印图片的扩展名。
func output(a *assert.Assertion, pos Pos, bgExt string) {
	waters := []string{
		"./testdata/watermark.gif", "./testdata/watermark-a.gif",
		"./testdata/watermark.jpg",
		"./testdata/watermark.png",
		"./testdata/watermark.apng", "./testdata/watermark.webp",
	}
	src := "./testdata/background" + bgExt

	for _, water := range waters {
		w, err := NewFromFile(water, WithPadding(10), WithPosition(pos))
		a.NotError(err).NotNil(w)

		// dest 同时也要作用于 w.MarkFile，所以后缀名一定要正确
		dest := "./testdata/output/" + filepath.Base(water) + "--bg" + bgExt
		copyBackgroundFile(a, dest, src)

		a.NotError(w.MarkFile(dest))
	}
}

func TestNewFromFile(t *testing.T) {
	a := assert.New(t, false)

	w, err := NewFromFile("./testdata/watermark.unsupported", WithPadding(10), WithPosition(TopLeft))
	a.Equal(err, ErrUnsupportedWatermarkType).Nil(w)

	a.Panic(func() {
		w, err = NewFromFile("./testdata/watermark.png", WithPadding(10), WithPosition(-1))
	})

	src := "./testdata/background.unsupported"
	dest := "./testdata/output/unsupported.unsupported"
	copyBackgroundFile(a, dest, src)

	w, err = NewFromFile("./testdata/watermark.png", WithPadding(10), WithPosition(TopLeft))
	a.NotError(err).NotNil(w)
	err = w.MarkFile(dest)
	a.Equal(err, ErrUnsupportedWatermarkType)
}

func TestNewOptions(t *testing.T) {
	a := assert.New(t, true)

	w, err := NewFromFile("./testdata/watermark.png")
	a.NotError(err).NotNil(w)
	a.Equal(w.padding, 0).Equal(w.pos, TopLeft)

	w, err = NewFromFile("./testdata/watermark.png", WithPadding(10), WithPosition(BottomRight))
	a.NotError(err).NotNil(w)
	a.Equal(w.padding, 10).Equal(w.pos, BottomRight)
}

func TestMarkOptions(t *testing.T) {
	a := assert.New(t, true)

	mark := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	mark.SetNRGBA(0, 0, color.NRGBA{R: 0xff, A: 0xff})
	var markBuf bytes.Buffer
	a.NotError(png.Encode(&markBuf, mark))
	w, err := New(&markBuf, ".png")
	a.NotError(err).NotNil(w)

	newBackground := func() *os.File {
		f, err := os.CreateTemp(t.TempDir(), "*.png")
		a.NotError(err)
		bg := image.NewNRGBA(image.Rect(0, 0, 5, 3))
		for y := range 3 {
			for x := range 5 {
				bg.SetNRGBA(x, y, color.NRGBA{A: 0xff})
			}
		}
		a.NotError(png.Encode(f, bg))
		_, err = f.Seek(0, io.SeekStart)
		a.NotError(err)
		return f
	}

	f := newBackground()
	_, err = w.Mark(f, ".png", WithPadding(1), WithPosition(BottomRight))
	a.NotError(err)
	_, err = f.Seek(0, io.SeekStart)
	a.NotError(err)
	out, err := png.Decode(f)
	a.NotError(err)
	a.Equal(color.NRGBAModel.Convert(out.At(3, 1)), color.NRGBA{R: 0xff, A: 0xff})
	a.Equal(color.NRGBAModel.Convert(out.At(1, 1)), color.NRGBA{A: 0xff})
	a.NotError(f.Close())

	f = newBackground()
	path := f.Name()
	a.NotError(f.Close())
	a.NotError(w.MarkFile(path, WithPadding(1), WithPosition(TopLeft)))
	f, err = os.Open(path)
	a.NotError(err)
	defer f.Close()
	out, err = png.Decode(f)
	a.NotError(err)
	a.Equal(color.NRGBAModel.Convert(out.At(1, 1)), color.NRGBA{R: 0xff, A: 0xff})
	a.Equal(color.NRGBAModel.Convert(out.At(3, 1)), color.NRGBA{A: 0xff})

	a.Equal(w.padding, 0).Equal(w.pos, TopLeft)
}

func TestWatermark_MarkFile(t *testing.T) {
	a := assert.New(t, false)

	output(a, TopLeft, ".jpg")
	output(a, BottomLeft, ".png")
	output(a, BottomLeft, ".apng")
	output(a, BottomLeft, ".gif")
	output(a, BottomLeft, ".webp")
}

func TestIsAllowExt(t *testing.T) {
	a := assert.New(t, false)

	a.True(IsAllowExt(".jpg")).
		True(IsAllowExt(".JPeG")).
		True(IsAllowExt(".png")).
		True(IsAllowExt(".Gif")).
		True(IsAllowExt(".apng")).
		True(IsAllowExt(".APNG")).
		True(IsAllowExt(".webp")).
		True(IsAllowExt(".WebP"))

	a.Panic(func() { IsAllowExt("") })
	a.Panic(func() { IsAllowExt("gif") })
}

func TestWater_checkTooLarge(t *testing.T) {
	a := assert.New(t, false)

	w, err := NewFromFile("./testdata/watermark.png", WithPadding(10), WithPosition(BottomRight))
	a.NotError(err).NotNil(w)
	opt := options{padding: w.padding, pos: w.pos}
	dst := image.Rect(0, 0, w.image.Bounds().Dx(), w.image.Bounds().Dy())
	a.Equal(w.checkTooLarge(image.Point{X: 0, Y: 0}, dst, opt), ErrWatermarkTooLarge)

	// padding 为 0 正好 1：1 覆盖
	opt.padding = 0
	dst = image.Rect(0, 0, w.image.Bounds().Dx(), w.image.Bounds().Dy())
	a.NotError(w.checkTooLarge(image.Point{X: 0, Y: 0}, dst, opt))
}

// 将水印 mark 并入 bg 写入文件之后再读取并返回
func markAndDecodeAnimate[T any](
	t *testing.T,
	bg, mark T,
	ext string,
	pos Pos,
	encode func(io.Writer, T) error,
	decode func(io.Reader) (T, error),
) T {
	t.Helper()
	a := assert.New(t, true)

	var markBuf bytes.Buffer
	a.NotError(encode(&markBuf, mark))
	w, err := New(&markBuf, ext, WithPadding(0), WithPosition(pos))
	a.NotError(err).NotNil(w)

	bgFile, err := os.CreateTemp(t.TempDir(), "*"+ext)
	a.NotError(err)
	defer bgFile.Close()
	a.NotError(encode(bgFile, bg))
	_, err = bgFile.Seek(0, io.SeekStart)
	a.NotError(err)

	_, err = w.Mark(bgFile, ext)
	a.NotError(err)
	_, err = bgFile.Seek(0, io.SeekStart)
	a.NotError(err)

	out, err := decode(bgFile)
	a.NotError(err)
	return out
}
