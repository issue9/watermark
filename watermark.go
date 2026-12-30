// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

//go:generate gomsgs extract -l=und -m -f=yaml -tag=comment -func=github.com/issue9/localeutil.Phrase,github.com/issue9/localeutil.Error,github.com/issue9/localeutil.StringPhrase ./
//go:generate gomsgs update -src=./locales/und.yaml -dest=./locales/zh.yaml

// Package watermark 提供一个简单的水印功能
package watermark

import (
	"bytes"
	"image"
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

	"github.com/spf13/pngn"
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
	".apng", ".gif", ".jpg", ".jpeg", ".png", ".webp",
}

// Pos 表示水印的位置
type Pos int

// Watermark 用于给图片添加水印功能
//
// 目前支持 APNG、GIF、JPEG、PNG 和 WebP 五种图片格式。
// 如果水印为动图而目标图片为静态图片，那么将使用动图的第一帧作为水印。
// 如果两者都是动图，那么两者将逐帧组合，如果水印的帧数多将舍弃多余的，如果水印的帧数少将循环使用。
type Watermark struct {
	padding int // 水印留的边白
	pos     Pos // 水印的位置

	image image.Image // 水印图片，如果是动图，则只保存第一帧。

	// 以下为各类动图水印的实例，同一实例中只有一个字段不为 nil

	gifImg  *gif.GIF
	apngImg *pngn.PNG
	webpImg []image.Image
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
	var apngImg *pngn.PNG
	var webpImg []image.Image
	switch strings.ToLower(ext) {
	case ".jpg", ".jpeg":
		img, err = jpeg.Decode(r)
	case ".png":
		img, err = png.Decode(r)
	case ".gif":
		gifImg, err = gif.DecodeAll(r)
		img = gifImg.Image[0]
	case ".apng":
		apngImg, err = pngn.DecodeAll(r)
		if err == nil {
			img = apngImg.Image[0]
		}
	case ".webp":
		img, webpImg, err = readWebPMark(r)
	default:
		return nil, ErrUnsupported()
	}
	if err != nil {
		return nil, err
	}

	return &Watermark{
		image:   img,
		gifImg:  gifImg,
		apngImg: apngImg,
		webpImg: webpImg,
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

	n, err := w.Mark(file, strings.ToLower(filepath.Ext(path)))
	if err != nil {
		return err
	}
	return file.Truncate(n)
}

// Mark 将水印写入 src 中并返回写入的字节数
//
// 由 ext 确定当前图片的类型。
// 水印图片先编码到缓冲区，再回写到 src 的起始位置；如果新内容比原内容短，
// src 尾部可能残留旧字节，调用方需根据返回的字节数自行截断。
func (w *Watermark) Mark(src io.ReadWriteSeeker, ext string) (int64, error) {
	var srcImg image.Image
	var err error

	ext = strings.ToLower(ext)
	switch ext {
	case ".gif":
		return w.markGIF(src)
	case ".apng":
		return w.markAPNG(src)
	case ".webp":
		return w.markWebP(src)
	case ".jpg", ".jpeg":
		srcImg, err = jpeg.Decode(src)
	case ".png":
		srcImg, err = png.Decode(src)
	default:
		return 0, ErrUnsupported()
	}
	if err != nil {
		return 0, err
	}

	bound := srcImg.Bounds()
	point := w.getPoint(bound.Dx(), bound.Dy())

	if err = w.checkTooLarge(point, bound); err != nil {
		return 0, err
	}

	dstImg := image.NewNRGBA64(srcImg.Bounds())
	draw.Draw(dstImg, dstImg.Bounds(), srcImg, image.Point{}, draw.Src)
	draw.Draw(dstImg, dstImg.Bounds(), w.image, point, draw.Over)

	var buf bytes.Buffer
	switch ext {
	case ".jpg", ".jpeg":
		err = jpeg.Encode(&buf, dstImg, nil)
	case ".png":
		err = png.Encode(&buf, dstImg)
	}
	if err != nil {
		return 0, err
	}

	return writeTo(src, &buf)
}

// 将 data 从 src 起始位置写回，返回写入的字节数。
func writeTo(src io.ReadWriteSeeker, buf *bytes.Buffer) (int64, error) {
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}
	return io.Copy(src, buf)
}

// 返回第 index 帧的水印图片，帧数不足时循环使用。静态水印始终返回第一帧。
func (w *Watermark) markFrame(index int) image.Image {
	if w.gifImg != nil {
		return w.gifImg.Image[index%len(w.gifImg.Image)]
	}
	if w.apngImg != nil {
		return w.apngImg.Image[index%len(w.apngImg.Image)]
	}
	if len(w.webpImg) > 0 {
		return w.webpImg[index%len(w.webpImg)]
	}
	return w.image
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
