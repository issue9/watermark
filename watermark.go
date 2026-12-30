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
// path 为水印文件的路径；opts 为水印的配置选项。
func NewFromFile(path string, opts ...Option) (*Watermark, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	return New(f, filepath.Ext(path), opts...)
}

// NewFromFS 从文件系统初始化 [Watermark] 对象
func NewFromFS(fsys fs.FS, path string, opts ...Option) (*Watermark, error) {
	f, err := fsys.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	return New(f, filepath.Ext(path), opts...)
}

// New 声明 [Watermark] 对象
//
// r 为水印图片内容；
// ext 为水印图片的扩展名，会根据扩展名判断图片类型；
// opts 为水印的配置选项。
func New(r io.Reader, ext string, opts ...Option) (w *Watermark, err error) {
	cfg := options{pos: TopLeft}
	for _, opt := range opts {
		opt(&cfg)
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
		if err == nil {
			img, err = firstFrame(gifImg.Image)
		}
	case ".apng":
		apngImg, err = pngn.DecodeAll(r)
		if err == nil {
			img, err = firstFrame(apngImg.Image)
		}
	case ".webp":
		img, webpImg, err = readWebPMark(r)
	default:
		return nil, ErrUnsupported()
	}
	if err != nil {
		return nil, err
	}

	w = &Watermark{
		padding: cfg.padding,
		pos:     cfg.pos,

		image:   img,
		gifImg:  gifImg,
		apngImg: apngImg,
		webpImg: webpImg,
	}
	return w, nil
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
func (w *Watermark) MarkFile(path string, opts ...Option) error {
	file, err := os.OpenFile(path, os.O_RDWR, os.ModePerm)
	if err != nil {
		return err
	}
	defer file.Close()

	n, err := w.Mark(file, strings.ToLower(filepath.Ext(path)), opts...)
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
// opts 会覆盖本次操作的选项，不会修改 [Watermark] 本身。
func (w *Watermark) Mark(src io.ReadWriteSeeker, ext string, opts ...Option) (n int64, err error) {
	if n, err = src.Seek(0, io.SeekStart); err != nil {
		return n, err
	}

	opt := options{padding: w.padding, pos: w.pos}
	for _, o := range opts {
		o(&opt)
	}

	var srcImg image.Image

	ext = strings.ToLower(ext)
	switch ext {
	case ".gif":
		return w.markGIF(src, opt)
	case ".apng":
		return w.markAPNG(src, opt)
	case ".webp":
		return w.markWebP(src, opt)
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
	point := w.getPoint(bound.Dx(), bound.Dy(), opt)

	if err = w.checkTooLarge(point, bound, opt); err != nil {
		return 0, err
	}

	var dstImg draw.Image
	if isBit16(srcImg) { // 与原图保持相同位深，避免 8 位图片被强制写成 16 位
		dstImg = image.NewNRGBA64(srcImg.Bounds())
	} else {
		dstImg = image.NewNRGBA(srcImg.Bounds())
	}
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

// 返回动图的第一帧，空帧时返回 [ErrNoFrames]。
func firstFrame[T image.Image](images []T) (image.Image, error) {
	if len(images) == 0 {
		return nil, ErrNoFrames()
	}
	return images[0], nil
}

// 返回第 index 帧的水印图片，帧数不足时循环使用。静态水印始终返回第一帧。
func (w *Watermark) markFrame(index int) image.Image {
	if w.gifImg != nil && len(w.gifImg.Image) > 0 {
		return w.gifImg.Image[index%len(w.gifImg.Image)]
	}
	if w.apngImg != nil && len(w.apngImg.Image) > 0 {
		return w.apngImg.Image[index%len(w.apngImg.Image)]
	}
	if len(w.webpImg) > 0 {
		return w.webpImg[index%len(w.webpImg)]
	}
	return w.image
}

// 检查水印按 point 绘制到 dst 时是否超出 dst 边界
//
// point 为 draw.Draw 的 sp 参数，水印左上角落在 dst 中的 (-point.X, -point.Y) 处。
func (w *Watermark) checkTooLarge(point image.Point, dst image.Rectangle, opt options) error {
	mark := w.getMarkBound()
	x, y := -point.X, -point.Y
	if !fitsWithPadding(x, mark.Dx(), dst.Dx(), opt.padding) ||
		!fitsWithPadding(y, mark.Dy(), dst.Dy(), opt.padding) {
		return ErrTooLarge()
	}
	return nil
}

func fitsWithPadding(start, size, extent, padding int) bool {
	if padding < 0 || padding > extent || size > extent-padding {
		return false
	}
	return start >= 0 && start <= extent && size <= extent-start
}

func (w *Watermark) getMarkBound() image.Rectangle {
	mark := w.image.Bounds()
	if w.gifImg != nil {
		mark = image.Rect(0, 0, w.gifImg.Config.Width, w.gifImg.Config.Height)
	}
	return mark
}

// 计算水印的在目标画布上的起点位置
//
// width 和 height 为目标画布的大小。
func (w *Watermark) getPoint(width, height int, opt options) image.Point {
	mark := w.getMarkBound()
	var point image.Point
	switch opt.pos {
	case TopLeft:
		point = image.Point{X: -opt.padding, Y: -opt.padding}
	case TopRight:
		point = image.Point{
			X: -(width - opt.padding - mark.Dx()),
			Y: -opt.padding,
		}
	case BottomLeft:
		point = image.Point{
			X: -opt.padding,
			Y: -(height - opt.padding - mark.Dy()),
		}
	case BottomRight:
		point = image.Point{
			X: -(width - opt.padding - mark.Dx()),
			Y: -(height - opt.padding - mark.Dy()),
		}
	case Center:
		point = image.Point{
			X: -(width - opt.padding - mark.Dx()) / 2,
			Y: -(height - opt.padding - mark.Dy()) / 2,
		}
	default:
		panic("无效的 pos 值")
	}

	return point
}

// 判断是否需要在编码时保留 16 位精度
//
// 大部分图片为 8 位，强制以 16 位输出会导致部分解码器无法正常打开。
func isBit16(m image.Image) bool {
	switch m.(type) {
	case *image.Gray16, *image.RGBA64, *image.NRGBA64:
		return true
	default:
		return false
	}
}
