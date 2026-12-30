// SPDX-FileCopyrightText: 2026 caixw
//
// SPDX-License-Identifier: MIT

package watermark

import (
	"bytes"
	"image"
	"image/draw"
	"io"

	"github.com/spf13/pngn"
)

func (w *Watermark) markAPNG(src io.ReadWriteSeeker, opt options) (int64, error) {
	srcPNG, err := pngn.DecodeAll(src)
	if err != nil {
		return 0, err
	}
	first, err := firstFrame(srcPNG.Image)
	if err != nil {
		return 0, err
	}
	bound := first.Bounds() // apng 与不 gif 不同，每一帧都是相同的尺寸。
	point := w.getPoint(bound.Dx(), bound.Dy(), opt)

	if err = w.checkTooLarge(point, bound, opt); err != nil {
		return 0, err
	}

	bit16 := isBit16(first)
	for index, img := range srcPNG.Image {
		b := img.Bounds()
		var dstImg draw.Image
		if bit16 {
			dstImg = image.NewNRGBA64(b)
		} else {
			dstImg = image.NewNRGBA(b)
		}
		draw.Draw(dstImg, b, img, b.Min, draw.Src)
		draw.Draw(dstImg, b, w.markFrame(index), b.Min.Add(point), draw.Over)
		srcPNG.Image[index] = dstImg
	}

	var buf bytes.Buffer
	if err = pngn.EncodeAll(&buf, srcPNG); err != nil {
		return 0, err
	}
	return writeTo(src, &buf)
}
