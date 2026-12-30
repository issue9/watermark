// SPDX-FileCopyrightText: 2026 caixw
//
// SPDX-License-Identifier: MIT

package watermark

import (
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"io"
)

func (w *Watermark) markGIF(src io.ReadWriteSeeker) error {
	srcGIF, err := gif.DecodeAll(src)
	if err != nil {
		return err
	}
	bound := srcGIF.Image[0].Bounds()
	point := w.getPoint(bound.Dx(), bound.Dy())

	if err = w.checkTooLarge(point, bound); err != nil {
		return err
	}

	if w.gifImg == nil {
		for index, img := range srcGIF.Image {
			dstImg := image.NewPaletted(img.Bounds(), img.Palette)
			draw.Draw(dstImg, dstImg.Bounds(), img, image.Point{}, draw.Src)
			draw.Draw(dstImg, dstImg.Bounds(), w.image, point, draw.Over)
			srcGIF.Image[index] = dstImg
		}
	} else { // 水印也是 GIF，按帧循环使用
		for index, img := range srcGIF.Image {
			mergeGIFFrame(img, w.gifImg.Image[index%len(w.gifImg.Image)], point)
		}
	}

	if _, err = src.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return gif.EncodeAll(src, srcGIF)
}

// 直接在背景帧上绘制会丢失原调色板中没有的水印颜色。
// 先合成，再用实际可见的颜色为每一帧建立独立的调色板。
func mergeGIFFrame(dst, mark *image.Paletted, point image.Point) {
	b := dst.Bounds()
	if !b.Overlaps(mark.Bounds().Sub(point)) {
		return
	}
	frame := image.NewRGBA(b)
	draw.Draw(frame, b, dst, b.Min, draw.Src)
	draw.Draw(frame, b, mark, b.Min.Add(point), draw.Over)

	// GIF 只有完全透明和完全不透明两种情况，合成后最多有 512 种颜色。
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
