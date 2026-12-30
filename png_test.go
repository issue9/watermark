// SPDX-FileCopyrightText: 2026 caixw
//
// SPDX-License-Identifier: MIT

package watermark

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/issue9/assert/v6"
	"github.com/spf13/pngn"
)

func encodeAPNG(w io.Writer, p *pngn.PNG) error { return pngn.EncodeAll(w, p) }
func decodeAPNG(r io.Reader) (*pngn.PNG, error) { return pngn.DecodeAll(r) }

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
		encodeAPNG, decodeAPNG,
	)
	a.Length(out.Delay, len(bg.Delay))
	for i := range bg.Delay {
		a.InDelta(out.Delay[i], bg.Delay[i], 1e-9)
	}
	a.Equal(out.LoopCount, bg.LoopCount)
	a.Equal(len(out.Image), len(bg.Image))

	for i, frame := range out.Image { // 水印帧循环使用，透明处仍显示原图。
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
	w, err := New(&buf, ".png", WithPadding(0), WithPosition(TopLeft))
	a.NotError(err).NotNil(w)
	a.Nil(w.apngImg)

	f, err := os.CreateTemp(t.TempDir(), "*.apng")
	a.NotError(err)
	defer f.Close()
	a.NotError(pngn.EncodeAll(f, bg))
	_, err = f.Seek(0, io.SeekStart)
	a.NotError(err)
	_, err = w.Mark(f, ".apng")
	a.NotError(err)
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
	w, err := New(&markBuf, ".APNG", WithPadding(0), WithPosition(TopLeft))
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
	_, err = w.Mark(f, ".png")
	a.NotError(err)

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

	w, err := New(strings.NewReader("not a png"), ".apng", WithPadding(0), WithPosition(TopLeft))
	a.Error(err).Nil(w)

	red := color.NRGBA{R: 0xff, A: 0xff}
	mark := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	mark.SetNRGBA(0, 0, red)
	var buf bytes.Buffer
	a.NotError(png.Encode(&buf, mark))
	w, err = New(&buf, ".png", WithPadding(10), WithPosition(BottomRight))
	a.NotError(err)

	bg := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	f, err := os.CreateTemp(t.TempDir(), "*.apng")
	a.NotError(err)
	defer f.Close()
	a.NotError(pngn.EncodeAll(f, &pngn.PNG{Image: []image.Image{bg}, Delay: []float64{0}}))
	_, err = f.Seek(0, io.SeekStart)
	a.NotError(err)
	_, err = w.Mark(f, ".apng")
	a.Equal(err, ErrTooLarge())

	// 非法的 APNG 背景
	bad, err := os.CreateTemp(t.TempDir(), "*.apng")
	a.NotError(err)
	defer bad.Close()
	_, err = bad.WriteString("not a png")
	a.NotError(err)
	_, err = bad.Seek(0, io.SeekStart)
	a.NotError(err)
	_, err = w.Mark(bad, ".apng")
	a.Error(err)
}

// 静态 PNG 输出应与原图保持相同位深，避免 8 位图片被强制写成 16 位。
func TestMark_PNGBitDepth(t *testing.T) {
	a := assert.New(t, true)
	red := color.NRGBA{R: 0xff, A: 0xff}
	mark := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	mark.SetNRGBA(0, 0, red)
	var markBuf bytes.Buffer
	a.NotError(png.Encode(&markBuf, mark))
	w, err := New(&markBuf, ".png", WithPadding(0), WithPosition(TopLeft))
	a.NotError(err)

	check := func(name string, bg image.Image, wantDepth byte) {
		t.Run(name, func(t *testing.T) {
			a := assert.New(t, true)
			f, err := os.CreateTemp(t.TempDir(), "*.png")
			a.NotError(err)
			defer f.Close()
			a.NotError(png.Encode(f, bg))

			_, err = w.Mark(f, ".png")
			a.NotError(err)

			_, err = f.Seek(0, io.SeekStart)
			a.NotError(err)
			var header [25]byte // signature + length + IHDR + bit depth
			_, err = io.ReadFull(f, header[:])
			a.NotError(err)
			a.Equal(header[24], wantDepth)

			_, err = f.Seek(0, io.SeekStart)
			a.NotError(err)
			out, err := png.Decode(f)
			a.NotError(err)
			a.Equal(color.NRGBAModel.Convert(out.At(0, 0)), red)
		})
	}

	check("8-bit", image.NewNRGBA(image.Rect(0, 0, 2, 2)), 8)
	bg16 := image.NewNRGBA64(image.Rect(0, 0, 2, 2))
	bg16.SetNRGBA64(0, 0, color.NRGBA64{R: 0xffff, A: 0xffff})
	check("16-bit", bg16, 16)
}

// 将 mark 水印并入 bg 写入文件之后再读取并返回，两者格式可以不同。
func markAndDecodeCross[T, M any](
	t *testing.T,
	bg T, bgExt string, encodeBg func(io.Writer, T) error, decodeBg func(io.Reader) (T, error),
	mark M, markExt string, encodeMark func(io.Writer, M) error,
	pos Pos,
) T {
	t.Helper()
	a := assert.New(t, true)

	var markBuf bytes.Buffer
	a.NotError(encodeMark(&markBuf, mark))
	w, err := New(&markBuf, markExt, WithPadding(0), WithPosition(pos))
	a.NotError(err).NotNil(w)

	bgFile, err := os.CreateTemp(t.TempDir(), "*"+bgExt)
	a.NotError(err)
	defer bgFile.Close()
	a.NotError(encodeBg(bgFile, bg))
	_, err = bgFile.Seek(0, io.SeekStart)
	a.NotError(err)
	_, err = w.Mark(bgFile, bgExt)
	a.NotError(err)
	_, err = bgFile.Seek(0, io.SeekStart)
	a.NotError(err)

	out, err := decodeBg(bgFile)
	a.NotError(err)
	return out
}

func TestWatermark_APNGMarkOnGIF(t *testing.T) {
	a := assert.New(t, true)
	bgFrame := image.NewPaletted(image.Rect(0, 0, 6, 1), color.Palette{color.Black, color.Transparent})
	bg := &gif.GIF{Image: []*image.Paletted{bgFrame, bgFrame, bgFrame}, Delay: []int{1, 2, 3}, LoopCount: 4}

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

	out := markAndDecodeCross(t, bg, ".gif", gif.EncodeAll, gif.DecodeAll, mark, ".apng", encodeAPNG, TopRight)
	a.Equal(out.Delay, bg.Delay).Equal(out.LoopCount, bg.LoopCount)
	a.Equal(len(out.Image), len(bg.Image))
	for i, frame := range out.Image {
		want := mark.Image[i%len(mark.Image)]
		for x, c := range []color.Color{color.Black, color.Black, color.Black, want.At(0, 0), color.Black, want.At(2, 0)} {
			a.Equal(color.RGBAModel.Convert(frame.At(x, 0)), color.RGBAModel.Convert(c), "frame %d, x=%d", i, x)
		}
	}
}

func TestWebP_APNGMarkOnWebP(t *testing.T) {
	a := assert.New(t, true)
	black := color.NRGBA{A: 0xff}
	white := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	bg := &webPTestAnim{
		frames: []image.Image{
			solidNRGBA(image.Rect(0, 0, 6, 1), black),
			solidNRGBA(image.Rect(0, 0, 6, 1), white),
		},
		durations: []time.Duration{webPDuration(100), webPDuration(200)},
		loopCount: 2,
	}

	red := color.NRGBA{R: 0xff, A: 0xff}
	blue := color.NRGBA{B: 0xff, A: 0xff}
	first := solidNRGBA(image.Rect(0, 0, 3, 1), black)
	first.SetNRGBA(0, 0, red)
	second := solidNRGBA(image.Rect(0, 0, 3, 1), black)
	second.SetNRGBA(0, 0, blue)
	mark := &pngn.PNG{Image: []image.Image{first, second}, Delay: []float64{0.1, 0.1}}

	out := markAndDecodeCross(t, bg, ".webp", encodeWebPTestAnim, decodeWebPTestAnim, mark, ".apng", encodeAPNG, TopRight)
	a.Equal(out.loopCount, bg.loopCount)
	a.Equal(out.durations, bg.durations)
	a.Length(out.frames, len(bg.frames))
	a.Equal(color.NRGBAModel.Convert(out.frames[0].At(3, 0)), red)
	a.Equal(color.NRGBAModel.Convert(out.frames[1].At(3, 0)), blue)
}
