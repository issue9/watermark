// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

//go:generate gomsgs extract -l=und -m -f=yaml -tag=comment -func=github.com/issue9/localeutil.Phrase,github.com/issue9/localeutil.Error,github.com/issue9/localeutil.StringPhrase ./
//go:generate gomsgs update -src=./locales/und.yaml -dest=./locales/zh.yaml

// Package watermark 提供一个简单的水印功能
package watermark

import (
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// 水印的位置
const (
	TopLeft Pos = iota
	TopRight
	BottomLeft
	BottomRight
	Center
)

// 允许做水印的图片类型
var allowExts = []string{
	".gif", ".jpg", ".jpeg", ".png",
}

// Pos 表示水印的位置
type Pos int

// Watermark 用于给图片添加水印功能
//
// 目前支持 gif、jpeg 和 png 三种图片格式。
// GIF 水印在 GIF 图片上按帧循环使用，在其它图片上只取第一帧；png 支持透明背景。
type Watermark struct {
	image   image.Image // 水印图片
	gifImg  *gif.GIF    // 如果是 GIF 图片，image 保存第一帧的图片， gifImg 保存全部内容
	padding int         // 水印留的边白
	pos     Pos         // 水印的位置
}

// AllowExts 当前包支持的所有文件类型
func AllowExts() []string { return slices.Clone(allowExts) }

// NewFromFile 从文件声明一个 [Watermark] 对象
//
// path 为水印文件的路径；
// padding 为水印在目标图像上的留白大小；
// pos 水印的位置。
func NewFromFile(path string, padding int, pos Pos) (*Watermark, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	return New(f, filepath.Ext(path), padding, pos)
}

// NewFromFS 从文件系统初始化 [Watermark] 对象
func NewFromFS(fsys fs.FS, path string, padding int, pos Pos) (*Watermark, error) {
	f, err := fsys.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	return New(f, filepath.Ext(path), padding, pos)
}

// New 声明 [Watermark] 对象
//
// r 为水印图片内容；
// ext 为水印图片的扩展名，会根据扩展名判断图片类型；
// padding 为水印在目标图像上的留白大小；
// pos 图片位置；
func New(r io.Reader, ext string, padding int, pos Pos) (w *Watermark, err error) {
	if pos < TopLeft || pos > Center {
		panic("无效的 pos 值")
	}

	var img image.Image
	var gifImg *gif.GIF
	switch strings.ToLower(ext) {
	case ".jpg", ".jpeg":
		img, err = jpeg.Decode(r)
	case ".png":
		img, err = png.Decode(r)
	case ".gif":
		gifImg, err = gif.DecodeAll(r)
		img = gifImg.Image[0]
	default:
		return nil, ErrUnsupported()
	}
	if err != nil {
		return nil, err
	}

	return &Watermark{
		image:   img,
		gifImg:  gifImg,
		padding: padding,
		pos:     pos,
	}, nil
}

// IsAllowExt 该扩展名的图片是否允许使用水印
//
// ext 必须带上 . 符号
func IsAllowExt(ext string) bool {
	if ext == "" {
		panic("参数 ext 不能为空")
	}

	if ext[0] != '.' {
		panic("参数 ext 必须以 . 开头")
	}

	return slices.Contains(allowExts, strings.ToLower(ext))
}

// MarkFile 给指定的文件打上水印
func (w *Watermark) MarkFile(path string) error {
	file, err := os.OpenFile(path, os.O_RDWR, os.ModePerm)
	if err != nil {
		return err
	}
	defer file.Close()

	return w.Mark(file, strings.ToLower(filepath.Ext(path)))
}

// Mark 将水印写入 src 中，由 ext 确定当前图片的类型。
func (w *Watermark) Mark(src io.ReadWriteSeeker, ext string) (err error) {
	var srcImg image.Image

	ext = strings.ToLower(ext)
	switch ext {
	case ".gif":
		return w.markGIF(src) // GIF 另外单独处理
	case ".jpg", ".jpeg":
		srcImg, err = jpeg.Decode(src)
	case ".png":
		srcImg, err = png.Decode(src)
	default:
		return ErrUnsupported()
	}
	if err != nil {
		return err
	}

	bound := srcImg.Bounds()
	point := w.getPoint(bound.Dx(), bound.Dy())

	if err = w.checkTooLarge(point, bound); err != nil {
		return err
	}

	dstImg := image.NewNRGBA64(srcImg.Bounds())
	draw.Draw(dstImg, dstImg.Bounds(), srcImg, image.Point{}, draw.Src)
	draw.Draw(dstImg, dstImg.Bounds(), w.image, point, draw.Over)

	if _, err = src.Seek(0, 0); err != nil {
		return err
	}

	switch ext {
	case ".jpg", ".jpeg":
		return jpeg.Encode(src, dstImg, nil)
	case ".png":
		return png.Encode(src, dstImg)
	default:
		return ErrUnsupported()
	}
}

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

	if _, err = src.Seek(0, 0); err != nil {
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

func (w *Watermark) checkTooLarge(start image.Point, dst image.Rectangle) error {
	// 允许的最大高宽
	width := dst.Dx() - start.X - w.padding
	height := dst.Dy() - start.Y - w.padding

	if width < w.image.Bounds().Dx() || height < w.image.Bounds().Dy() {
		return ErrTooLarge()
	}
	return nil
}

func (w *Watermark) getPoint(width, height int) image.Point {
	var point image.Point

	switch w.pos {
	case TopLeft:
		point = image.Point{X: -w.padding, Y: -w.padding}
	case TopRight:
		point = image.Point{
			X: -(width - w.padding - w.image.Bounds().Dx()),
			Y: -w.padding,
		}
	case BottomLeft:
		point = image.Point{
			X: -w.padding,
			Y: -(height - w.padding - w.image.Bounds().Dy()),
		}
	case BottomRight:
		point = image.Point{
			X: -(width - w.padding - w.image.Bounds().Dx()),
			Y: -(height - w.padding - w.image.Bounds().Dy()),
		}
	case Center:
		point = image.Point{
			X: -(width - w.padding - w.image.Bounds().Dx()) / 2,
			Y: -(height - w.padding - w.image.Bounds().Dy()) / 2,
		}
	default:
		panic("无效的 pos 值")
	}

	return point
}
