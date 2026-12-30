// SPDX-FileCopyrightText: 2026 caixw
//
// SPDX-License-Identifier: MIT

package watermark

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/deepteams/webp"
	"github.com/deepteams/webp/animation"
	"github.com/issue9/assert/v6"
	"github.com/spf13/pngn"
)

type webPTestAnim struct {
	frames    []image.Image
	durations []time.Duration
	loopCount int
}

func encodeWebPTestAnim(w io.Writer, a *webPTestAnim) error {
	enc := animation.NewEncoder(w, a.frames[0].Bounds().Dx(), a.frames[0].Bounds().Dy(), &animation.EncodeOptions{
		LoopCount: a.loopCount,
		Lossless:  true,
		Quality:   75,
	})
	if enc == nil {
		return errors.New("invalid canvas")
	}
	for i, img := range a.frames {
		if err := enc.AddFrame(img, a.durations[i]); err != nil {
			return err
		}
	}
	return enc.Close()
}

func encodeWebP(w io.Writer, img *image.NRGBA) error {
	return webp.Encode(w, img, webpEncoderOptions)
}

func decodeWebP(r io.Reader) (*image.NRGBA, error) {
	img, err := webp.Decode(r)
	if err != nil {
		return nil, err
	}
	return img.(*image.NRGBA), nil
}

func decodeWebPTestAnim(r io.Reader) (*webPTestAnim, error) {
	decoded, err := readWebPAnimation(r)
	if err != nil {
		return nil, err
	}
	frames := make([]image.Image, len(decoded.images))
	for i, img := range decoded.images {
		frames[i] = img
	}
	return &webPTestAnim{
		frames:    frames,
		durations: decoded.durations,
		loopCount: decoded.anim.LoopCount,
	}, nil
}

func webPDuration(ms int) time.Duration { return time.Duration(ms) * time.Millisecond }

func TestWebP_Static(t *testing.T) {
	a := assert.New(t, true)
	black := color.NRGBA{A: 0xff}
	transparent := color.NRGBA{}
	red := color.NRGBA{R: 0xff, A: 0xff}

	bg := image.NewNRGBA(image.Rect(0, 0, 6, 1))
	for x, c := range []color.NRGBA{black, transparent, black, black, transparent, black} {
		bg.SetNRGBA(x, 0, c)
	}
	mark := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	mark.SetNRGBA(0, 0, red)
	mark.SetNRGBA(2, 0, color.NRGBA{G: 0xff, A: 0xff})

	out := markAndDecodeCross(t, bg, ".webp", encodeWebP, decodeWebP, mark, ".webp", encodeWebP, TopRight)
	a.Equal(out.Bounds(), bg.Bounds())
	for x, c := range []color.Color{black, transparent, black, red, transparent, color.NRGBA{G: 0xff, A: 0xff}} {
		a.Equal(color.NRGBAModel.Convert(out.At(x, 0)), color.NRGBAModel.Convert(c), "x=%d", x)
	}
}

func TestWebP_AnimatedFrames(t *testing.T) {
	a := assert.New(t, true)
	black := color.NRGBA{A: 0xff}
	white := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	transparent := color.NRGBA{}

	makeBgFrame := func(c color.NRGBA) *image.NRGBA {
		frame := image.NewNRGBA(image.Rect(0, 0, 6, 1))
		for x, v := range []color.NRGBA{black, white, transparent, black, white, transparent} {
			frame.SetNRGBA(x, 0, v)
		}
		frame.SetNRGBA(0, 0, c) // 保证每帧不同，避免编码器合并相同帧
		return frame
	}
	bg := &webPTestAnim{
		frames:    []image.Image{makeBgFrame(black), makeBgFrame(white), makeBgFrame(black)},
		durations: []time.Duration{webPDuration(100), webPDuration(200), webPDuration(300)},
		loopCount: 4,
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
	mark := &webPTestAnim{
		frames:    []image.Image{first, second},
		durations: []time.Duration{webPDuration(100), webPDuration(100)},
	}

	out := markAndDecodeCross(t, bg, ".webp", encodeWebPTestAnim, decodeWebPTestAnim, mark, ".webp", encodeWebPTestAnim, TopRight)
	a.Equal(out.loopCount, bg.loopCount)
	a.Equal(out.durations, bg.durations)
	a.Length(out.frames, len(bg.frames))
	for i, frame := range out.frames {
		want := mark.frames[i%len(mark.frames)]
		base := color.NRGBA{A: 0xff}
		if i == 1 {
			base = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
		}
		for x, c := range []color.Color{base, white, transparent, want.At(0, 0), white, want.At(2, 0)} {
			a.Equal(color.NRGBAModel.Convert(frame.At(x, 0)), color.NRGBAModel.Convert(c), "frame %d, x=%d", i, x)
		}
	}
}

func TestWebP_StaticMarkOnAnimated(t *testing.T) {
	a := assert.New(t, true)
	black := color.NRGBA{A: 0xff}
	white := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	bg := &webPTestAnim{
		frames: []image.Image{
			solidNRGBA(image.Rect(0, 0, 4, 1), black),
			solidNRGBA(image.Rect(0, 0, 4, 1), white),
		},
		durations: []time.Duration{webPDuration(100), webPDuration(200)},
		loopCount: 3,
	}

	red := color.NRGBA{R: 0xff, A: 0xff}
	mark := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	mark.SetNRGBA(0, 0, red)

	out := markAndDecodeCross(t, bg, ".webp", encodeWebPTestAnim, decodeWebPTestAnim, mark, ".webp", encodeWebP, TopLeft)
	a.Equal(out.loopCount, bg.loopCount)
	a.Equal(out.durations, bg.durations)
	a.Length(out.frames, len(bg.frames))
	for i, rest := range []color.NRGBA{black, white} {
		a.Equal(color.NRGBAModel.Convert(out.frames[i].At(0, 0)), red, "frame %d", i)
		for x := 1; x < 4; x++ {
			a.Equal(color.NRGBAModel.Convert(out.frames[i].At(x, 0)), rest, "frame %d, x=%d", i, x)
		}
	}
}

func TestWebP_AnimatedMarkOnStatic(t *testing.T) {
	a := assert.New(t, true)
	red := color.NRGBA{R: 0xff, A: 0xff}
	blue := color.NRGBA{B: 0xff, A: 0xff}
	mark := &webPTestAnim{
		frames: []image.Image{
			solidNRGBA(image.Rect(0, 0, 1, 1), red),
			solidNRGBA(image.Rect(0, 0, 1, 1), blue),
		},
		durations: []time.Duration{webPDuration(100), webPDuration(100)},
	}
	black := color.NRGBA{A: 0xff}
	bg := solidNRGBA(image.Rect(0, 0, 2, 1), black)

	out := markAndDecodeCross(t, bg, ".webp", encodeWebP, decodeWebP, mark, ".webp", encodeWebPTestAnim, TopLeft)
	a.Equal(color.NRGBAModel.Convert(out.At(0, 0)), red) // 只取动画水印的第一帧
	a.Equal(color.NRGBAModel.Convert(out.At(1, 0)), black)
}

func TestWebP_WebPMarkOnGIF(t *testing.T) {
	a := assert.New(t, true)
	p := color.Palette{color.Black, color.Transparent}
	bgFrame := image.NewPaletted(image.Rect(0, 0, 6, 1), p)
	bg := &gif.GIF{Image: []*image.Paletted{bgFrame, bgFrame, bgFrame}, Delay: []int{1, 2, 3}, LoopCount: 4}

	red := color.NRGBA{R: 0xff, A: 0xff}
	blue := color.NRGBA{B: 0xff, A: 0xff}
	mark := &webPTestAnim{
		frames: []image.Image{
			solidNRGBA(image.Rect(0, 0, 3, 1), color.NRGBA{A: 0xff}),
			solidNRGBA(image.Rect(0, 0, 3, 1), color.NRGBA{A: 0xff}),
		},
		durations: []time.Duration{webPDuration(100), webPDuration(100)},
	}
	mark.frames[0].(*image.NRGBA).SetNRGBA(0, 0, red)
	mark.frames[1].(*image.NRGBA).SetNRGBA(0, 0, blue)

	out := markAndDecodeCross(t, bg, ".gif", gif.EncodeAll, gif.DecodeAll, mark, ".webp", encodeWebPTestAnim, TopRight)
	a.Equal(out.Delay, bg.Delay).Equal(out.LoopCount, bg.LoopCount)
	a.Equal(len(out.Image), len(bg.Image))
	for i, frame := range out.Image {
		want := red
		if i%2 == 1 {
			want = blue
		}
		a.Equal(color.RGBAModel.Convert(frame.At(3, 0)), color.RGBAModel.Convert(want), "frame %d", i)
	}
}

func TestWebP_WebPMarkOnAPNG(t *testing.T) {
	a := assert.New(t, true)
	bgFrame := solidNRGBA(image.Rect(0, 0, 6, 1), color.NRGBA{A: 0xff})
	bg := &pngn.PNG{Image: []image.Image{bgFrame, bgFrame, bgFrame}, Delay: []float64{0.1, 0.2, 0.3}, LoopCount: 4}

	red := color.NRGBA{R: 0xff, A: 0xff}
	blue := color.NRGBA{B: 0xff, A: 0xff}
	first := solidNRGBA(image.Rect(0, 0, 3, 1), color.NRGBA{})
	first.SetNRGBA(0, 0, red)
	second := solidNRGBA(image.Rect(0, 0, 3, 1), color.NRGBA{})
	second.SetNRGBA(0, 0, blue)
	mark := &webPTestAnim{
		frames:    []image.Image{first, second},
		durations: []time.Duration{webPDuration(100), webPDuration(100)},
	}

	out := markAndDecodeCross(t, bg, ".apng", encodeAPNG, decodeAPNG, mark, ".webp", encodeWebPTestAnim, TopRight)
	a.Length(out.Delay, len(bg.Delay))
	a.Equal(out.LoopCount, bg.LoopCount)
	a.Equal(len(out.Image), len(bg.Image))
	for i, frame := range out.Image {
		want := red
		if i%2 == 1 {
			want = blue
		}
		a.Equal(color.NRGBAModel.Convert(frame.At(3, 0)), want, "frame %d", i)
	}
}

func TestWebP_Errors(t *testing.T) {
	a := assert.New(t, false)

	w, err := New(strings.NewReader("not a webp"), ".webp", WithPadding(0), WithPosition(TopLeft))
	a.Error(err).Nil(w)

	red := color.NRGBA{R: 0xff, A: 0xff}
	mark := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	mark.SetNRGBA(0, 0, red)
	var buf bytes.Buffer
	a.NotError(encodeWebP(&buf, mark))
	w, err = New(&buf, ".WEBP", WithPadding(10), WithPosition(BottomRight))
	a.NotError(err).NotNil(w).Nil(w.webpImg)

	bg := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	f, err := os.CreateTemp(t.TempDir(), "*.webp")
	a.NotError(err)
	defer f.Close()
	a.NotError(encodeWebP(f, bg))
	_, err = f.Seek(0, io.SeekStart)
	a.NotError(err)
	_, err = w.Mark(f, ".webp")
	a.Equal(err, ErrTooLarge())

	// 损坏的 WebP 背景
	bad, err := os.CreateTemp(t.TempDir(), "*.webp")
	a.NotError(err)
	defer bad.Close()
	_, err = bad.WriteString("not a webp")
	a.NotError(err)
	_, err = bad.Seek(0, io.SeekStart)
	a.NotError(err)
	_, err = w.Mark(bad, ".webp")
	a.Error(err)
}

func TestWebP_MarkFile(t *testing.T) {
	a := assert.New(t, true)
	dir := t.TempDir()

	markPath := dir + "/mark.webp"
	markFile, err := os.Create(markPath)
	a.NotError(err)
	red := color.NRGBA{R: 0xff, A: 0xff}
	a.NotError(encodeWebP(markFile, solidNRGBA(image.Rect(0, 0, 1, 1), red)))
	a.NotError(markFile.Close())

	bgPath := dir + "/bg.webp"
	bgFile, err := os.Create(bgPath)
	a.NotError(err)
	black := color.NRGBA{A: 0xff}
	a.NotError(encodeWebP(bgFile, solidNRGBA(image.Rect(0, 0, 3, 1), black)))
	a.NotError(bgFile.Close())

	w, err := NewFromFile(markPath, WithPadding(0), WithPosition(TopLeft))
	a.NotError(err).NotNil(w)
	a.NotError(w.MarkFile(bgPath))

	out, err := os.Open(bgPath)
	a.NotError(err)
	defer out.Close()
	img, err := webp.Decode(out)
	a.NotError(err)
	a.Equal(color.NRGBAModel.Convert(img.At(0, 0)), red)
	a.Equal(color.NRGBAModel.Convert(img.At(1, 0)), black)
}

func solidNRGBA(b image.Rectangle, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}
