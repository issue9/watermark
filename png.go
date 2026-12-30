// SPDX-FileCopyrightText: 2026 caixw
//
// SPDX-License-Identifier: MIT

package watermark

import (
	"image"
	"image/draw"
	"io"

	"github.com/spf13/pngn"
)

// 判断是否需要在编码时保留 16 位精度。
// 大部分 APNG 为 8 位，强制以 16 位输出会导致部分解码器无法正常打开。
func isBit16(m image.Image) bool {
	switch m.(type) {
	case *image.Gray16, *image.RGBA64, *image.NRGBA64:
		return true
	default:
		return false
	}
}

func (w *Watermark) markAPNG(src io.ReadWriteSeeker) error {
	srcPNG, err := pngn.DecodeAll(src)
	if err != nil {
		return err
	}
	bound := srcPNG.Image[0].Bounds()
	point := w.getPoint(bound.Dx(), bound.Dy())

	if err = w.checkTooLarge(point, bound); err != nil {
		return err
	}

	bit16 := isBit16(srcPNG.Image[0])
	for index, img := range srcPNG.Image {
		b := img.Bounds()
		var dstImg draw.Image
		if bit16 {
			dstImg = image.NewNRGBA64(b)
		} else {
			dstImg = image.NewNRGBA(b)
		}
		draw.Draw(dstImg, b, img, b.Min, draw.Src)
		mark := w.image
		if w.apngImg != nil { // 水印也是 APNG，按帧循环使用
			mark = w.apngImg.Image[index%len(w.apngImg.Image)]
		}
		draw.Draw(dstImg, b, mark, b.Min.Add(point), draw.Over)
		srcPNG.Image[index] = dstImg
	}

	if _, err = src.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return pngn.EncodeAll(src, srcPNG)
}
