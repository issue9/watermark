// SPDX-FileCopyrightText: 2026 caixw
//
// SPDX-License-Identifier: MIT

package watermark

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"io"
)

func (w *Watermark) markGIF(src io.ReadWriteSeeker, opt options) (int64, error) {
	srcGIF, err := gif.DecodeAll(src)
	if err != nil {
		return 0, err
	}
	if _, err = firstFrame(srcGIF.Image); err != nil {
		return 0, err
	}
	bound := image.Rect(0, 0, srcGIF.Config.Width, srcGIF.Config.Height) // gif 要拿画布的尺寸，而不是某一帧的尺寸。
	point := w.getPoint(bound.Dx(), bound.Dy(), opt)

	if err = w.checkTooLarge(point, bound, opt); err != nil {
		return 0, err
	}

	// 水印为动图时按帧循环使用，静态水印每帧相同。
	for index, img := range srcGIF.Image {
		mergeGIFFrame(img, w.markFrame(index), point)
	}

	var buf bytes.Buffer
	if err = gif.EncodeAll(&buf, srcGIF); err != nil {
		return 0, err
	}
	return writeTo(src, &buf)
}

// 直接在背景帧上绘制会丢失原调色板中没有的水印颜色。
// 先合成，再用实际可见的颜色为每一帧建立独立的调色板。
func mergeGIFFrame(dst *image.Paletted, mark image.Image, point image.Point) {
	b := dst.Bounds()
	if !b.Overlaps(mark.Bounds().Sub(point)) {
		return
	}
	frame := image.NewRGBA(b)
	draw.Draw(frame, b, dst, b.Min, draw.Src)
	draw.Draw(frame, b, mark, b.Min.Add(point), draw.Over)

	// 合成后可能超过 GIF 的 256 色限制，由 gifPalette 负责压缩调色板。
	indices := make(map[color.RGBA]uint8)
	var colors []color.RGBA
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := frame.RGBAAt(x, y)
			if _, ok := indices[c]; !ok {
				indices[c] = 0
				colors = append(colors, c)
			}
		}
	}

	dst.Palette = gifPalette(colors)
	for _, c := range colors {
		indices[c] = uint8(dst.Palette.Index(c))
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dst.SetColorIndex(x, y, indices[frame.RGBAAt(x, y)])
		}
	}
}

// 超出 GIF 的 256 色限制时，优先保留透明色，每次选取与已选颜色
// 差异最大的颜色，避免单独使用背景或水印的调色板。
func gifPalette(colors []color.RGBA) color.Palette {
	p := make(color.Palette, 0, min(len(colors), 256))
	if len(colors) <= 256 {
		for _, c := range colors {
			p = append(p, c)
		}
		return p
	}

	next := 0
	for i, c := range colors {
		if c.A == 0 {
			next = i
			break
		}
	}

	nearest := make([]int, len(colors))
	for len(p) < 256 {
		c := colors[next]
		p = append(p, c)
		maxDist := 0
		for i, v := range colors {
			r, g, b := int(c.R)-int(v.R), int(c.G)-int(v.G), int(c.B)-int(v.B)
			a := int(c.A) - int(v.A)
			d := r*r + g*g + b*b + a*a
			if len(p) == 1 || d < nearest[i] {
				nearest[i] = d
			}
			if nearest[i] > maxDist {
				maxDist, next = nearest[i], i
			}
		}
	}
	return p
}
