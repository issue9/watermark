// SPDX-FileCopyrightText: 2026 caixw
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
	"strings"
	"testing"

	"github.com/issue9/assert/v6"
	"github.com/spf13/pngn"
)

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
	w, err := New(&markBuf, ext, 0, pos)
	a.NotError(err).NotNil(w)

	bgFile, err := os.CreateTemp(t.TempDir(), "*"+ext)
	a.NotError(err)
	defer bgFile.Close()
	a.NotError(encode(bgFile, bg))
	_, err = bgFile.Seek(0, io.SeekStart)
	a.NotError(err)

	a.NotError(w.Mark(bgFile, ext))
	_, err = bgFile.Seek(0, io.SeekStart)
	a.NotError(err)

	out, err := decode(bgFile)
	a.NotError(err)
	return out
}

func TestWatermark_APNGFrames(t *testing.T) {
	a := assert.New(t, true)
	black := color.NRGBA{A: 0xff}
	white := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	transparent := color.NRGBA{}
	bgFrame := image.NewNRGBA(image.Rect(0, 0, 6, 1))
	for x, c := range []color.NRGBA{black, white, transparent, black, white, transparent} {
		bgFrame.SetNRGBA(x, 0, c)
	}
	bg := &pngn.PNG{
		Image:     []image.Image{bgFrame, bgFrame, bgFrame},
		Delay:     []float64{0.1, 0.2, 0.3},
		LoopCount: 4,
	}

	red := color.NRGBA{R: 0xff, A: 0xff}
	green := color.NRGBA{G: 0xff, A: 0xff}
	blue := color.NRGBA{B: 0xff, A: 0xff}
	yellow := color.NRGBA{R: 0xff, G: 0xff, A: 0xff}
	first := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	first.SetNRGBA(0, 0, red)
	first.SetNRGBA(2, 0, green)
	second := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	second.SetNRGBA(0, 0, blue)
	second.SetNRGBA(2, 0, yellow)
	mark := &pngn.PNG{Image: []image.Image{first, second}, Delay: []float64{0.1, 0.1}}

	out := markAndDecodeAnimate(t,
		bg, mark,
		".apng",
		TopRight,
		func(w io.Writer, p *pngn.PNG) error { return pngn.EncodeAll(w, p) },
		func(r io.Reader) (*pngn.PNG, error) { return pngn.DecodeAll(r) },
	)
	a.Length(out.Delay, len(bg.Delay))
	for i := range bg.Delay {
		a.InDelta(out.Delay[i], bg.Delay[i], 1e-9)
	}
	a.Equal(out.LoopCount, bg.LoopCount)
	a.Equal(len(out.Image), len(bg.Image))

	for i, frame := range out.Image {
		// 水印帧循环使用，透明处仍显示原图。
		want := mark.Image[i%len(mark.Image)]
		for x, c := range []color.Color{black, white, transparent, want.At(0, 0), white, want.At(2, 0)} {
			a.Equal(color.NRGBAModel.Convert(frame.At(x, 0)), color.NRGBAModel.Convert(c), "frame %d, x=%d", i, x)
		}
	}
}

func TestWatermark_APNGStaticMark(t *testing.T) {
	a := assert.New(t, true)
	black := color.NRGBA{A: 0xff}
	white := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	first := image.NewNRGBA(image.Rect(0, 0, 4, 1))
	second := image.NewNRGBA(image.Rect(0, 0, 4, 1))
	for x := range 4 {
		first.SetNRGBA(x, 0, black)
		second.SetNRGBA(x, 0, white)
	}
	bg := &pngn.PNG{Image: []image.Image{first, second}, Delay: []float64{0.1, 0.2}}

	red := color.NRGBA{R: 0xff, A: 0xff}
	mark := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	mark.SetNRGBA(0, 0, red)
	var buf bytes.Buffer
	a.NotError(png.Encode(&buf, mark))
	w, err := New(&buf, ".png", 0, TopLeft)
	a.NotError(err).NotNil(w)
	a.Nil(w.apngImg)

	f, err := os.CreateTemp(t.TempDir(), "*.apng")
	a.NotError(err)
	defer f.Close()
	a.NotError(pngn.EncodeAll(f, bg))
	_, err = f.Seek(0, io.SeekStart)
	a.NotError(err)
	a.NotError(w.Mark(f, ".apng"))
	_, err = f.Seek(0, io.SeekStart)
	a.NotError(err)
	out, err := pngn.DecodeAll(f)
	a.NotError(err)

	a.Length(out.Image, 2)
	a.InDelta(out.Delay[0], 0.1, 1e-9)
	a.InDelta(out.Delay[1], 0.2, 1e-9)
	for i, rest := range []color.NRGBA{black, white} {
		a.Equal(color.NRGBAModel.Convert(out.Image[i].At(0, 0)), red, "frame %d", i)
		for x := 1; x < 4; x++ {
			a.Equal(color.NRGBAModel.Convert(out.Image[i].At(x, 0)), rest, "frame %d, x=%d", i, x)
		}
	}
}

func TestWatermark_APNGMarkOnPNG(t *testing.T) {
	a := assert.New(t, true)
	red := color.NRGBA{R: 0xff, A: 0xff}
	blue := color.NRGBA{B: 0xff, A: 0xff}
	first := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	first.SetNRGBA(0, 0, red)
	second := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	second.SetNRGBA(0, 0, blue)
	var markBuf bytes.Buffer
	a.NotError(pngn.EncodeAll(&markBuf, &pngn.PNG{
		Image: []image.Image{first, second},
		Delay: []float64{0.1, 0.1},
	}))
	w, err := New(&markBuf, ".APNG", 0, TopLeft)
	a.NotError(err).NotNil(w).NotNil(w.apngImg)

	black := color.NRGBA{A: 0xff}
	bg := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	bg.SetNRGBA(0, 0, black)
	bg.SetNRGBA(1, 0, black)
	f, err := os.CreateTemp(t.TempDir(), "*.png")
	a.NotError(err)
	defer f.Close()
	a.NotError(png.Encode(f, bg))
	_, err = f.Seek(0, io.SeekStart)
	a.NotError(err)
	a.NotError(w.Mark(f, ".png"))

	_, err = f.Seek(0, io.SeekStart)
	a.NotError(err)
	animated, err := pngn.Animated(f)
	a.NotError(err).False(animated)

	_, err = f.Seek(0, io.SeekStart)
	a.NotError(err)
	out, err := png.Decode(f)
	a.NotError(err)
	a.Equal(color.NRGBAModel.Convert(out.At(0, 0)), red) // 只取 APNG 水印的第一帧
	a.Equal(color.NRGBAModel.Convert(out.At(1, 0)), black)
}

func TestAPNG_Errors(t *testing.T) {
	a := assert.New(t, false)

	w, err := New(strings.NewReader("not a png"), ".apng", 0, TopLeft)
	a.Error(err).Nil(w)

	red := color.NRGBA{R: 0xff, A: 0xff}
	mark := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	mark.SetNRGBA(0, 0, red)
	var buf bytes.Buffer
	a.NotError(png.Encode(&buf, mark))
	w, err = New(&buf, ".png", 10, BottomRight)
	a.NotError(err)

	bg := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	f, err := os.CreateTemp(t.TempDir(), "*.apng")
	a.NotError(err)
	defer f.Close()
	a.NotError(pngn.EncodeAll(f, &pngn.PNG{Image: []image.Image{bg}, Delay: []float64{0}}))
	_, err = f.Seek(0, io.SeekStart)
	a.NotError(err)
	a.Equal(w.Mark(f, ".apng"), ErrTooLarge())

	// 非法的 APNG 背景
	bad, err := os.CreateTemp(t.TempDir(), "*.apng")
	a.NotError(err)
	defer bad.Close()
	_, err = bad.WriteString("not a png")
	a.NotError(err)
	_, err = bad.Seek(0, io.SeekStart)
	a.NotError(err)
	a.Error(w.Mark(bad, ".apng"))
}

func TestIsBit16(t *testing.T) {
	a := assert.New(t, true)
	red := color.NRGBA{R: 0xff, A: 0xff}
	mark := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	mark.SetNRGBA(0, 0, red)
	var markBuf bytes.Buffer
	a.NotError(png.Encode(&markBuf, mark))
	w, err := New(&markBuf, ".png", 0, TopLeft)
	a.NotError(err)

	check := func(name string, frame image.Image, wantDepth byte) {
		t.Run(name, func(t *testing.T) {
			a := assert.New(t, true)
			f, err := os.CreateTemp(t.TempDir(), "*.apng")
			a.NotError(err)
			defer f.Close()
			a.NotError(pngn.EncodeAll(f, &pngn.PNG{
				Image: []image.Image{frame},
				Delay: []float64{0.1},
			}))
			_, err = f.Seek(0, io.SeekStart)
			a.NotError(err)
			a.NotError(w.Mark(f, ".apng"))

			_, err = f.Seek(0, io.SeekStart)
			a.NotError(err)
			var header [25]byte // signature + length + IHDR + bit depth
			_, err = io.ReadFull(f, header[:])
			a.NotError(err)
			a.Equal(header[24], wantDepth)
		})
	}

	check("8-bit", image.NewNRGBA(image.Rect(0, 0, 2, 2)), 8)
	frame16 := image.NewNRGBA64(image.Rect(0, 0, 2, 2))
	frame16.SetNRGBA64(0, 0, color.NRGBA64{R: 0xffff, A: 0xffff})
	check("16-bit", frame16, 16)
}
