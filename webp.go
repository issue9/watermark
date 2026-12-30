// SPDX-FileCopyrightText: 2026 caixw
//
// SPDX-License-Identifier: MIT

package watermark

import (
	"bytes"
	"image"
	"image/draw"
	"io"
	"time"

	"github.com/deepteams/webp"
	"github.com/deepteams/webp/animation"
)

// WebP 编码选项，使用无损模式以保留水印颜色与透明边缘。
var webpEncoderOptions = &webp.EncoderOptions{Lossless: true, Quality: 75}

// webPAnimation 保存解码后的动画 WebP 各帧完整画布及其播放参数。
type webPAnimation struct {
	anim      *animation.Animation
	images    []*image.NRGBA
	durations []time.Duration
}

func (w *Watermark) markWebP(src io.ReadWriteSeeker) error {
	feat, err := webp.GetFeatures(src)
	if err != nil {
		return err
	}
	if _, err = src.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if feat.HasAnimation {
		return w.markAnimatedWebP(src)
	}

	srcImg, err := webp.Decode(src)
	if err != nil {
		return err
	}
	b := srcImg.Bounds()
	point := w.getPoint(b.Dx(), b.Dy())
	if err = w.checkTooLarge(point, b); err != nil {
		return err
	}

	dstImg := image.NewNRGBA(b)
	draw.Draw(dstImg, b, srcImg, b.Min, draw.Src)
	draw.Draw(dstImg, b, w.image, b.Min.Add(point), draw.Over)

	var buf bytes.Buffer
	if err = webp.Encode(&buf, dstImg, webpEncoderOptions); err != nil {
		return err
	}
	return writeWebP(src, buf.Bytes())
}

func (w *Watermark) markAnimatedWebP(src io.ReadWriteSeeker) error {
	decoded, err := readWebPAnimation(src)
	if err != nil {
		return err
	}
	if len(decoded.images) == 0 {
		return webp.ErrNoFrames
	}

	b := decoded.images[0].Bounds()
	point := w.getPoint(b.Dx(), b.Dy())
	if err = w.checkTooLarge(point, b); err != nil {
		return err
	}

	for index, img := range decoded.images {
		draw.Draw(img, b, w.markFrame(index), b.Min.Add(point), draw.Over)
	}

	var buf bytes.Buffer
	enc := animation.NewEncoder(&buf, decoded.anim.CanvasWidth, decoded.anim.CanvasHeight, &animation.EncodeOptions{
		LoopCount:       decoded.anim.LoopCount,
		BackgroundColor: decoded.anim.BackgroundColor,
		Lossless:        webpEncoderOptions.Lossless,
		Quality:         int(webpEncoderOptions.Quality),
	})
	if enc == nil {
		return ErrUnsupported()
	}
	for index, img := range decoded.images {
		if err = enc.AddFrame(img, decoded.durations[index]); err != nil {
			return err
		}
	}
	if err = enc.Close(); err != nil {
		return err
	}
	return writeWebP(src, buf.Bytes())
}

// 读取 WebP 水印
//
// 动画 WebP 返回全部画布帧，静态 WebP 只返回单帧。
func readWebPMark(r io.Reader) (image.Image, []image.Image, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, err
	}

	feat, err := webp.GetFeatures(bytes.NewReader(data))
	if err != nil {
		return nil, nil, err
	}
	if !feat.HasAnimation {
		img, err := webp.Decode(bytes.NewReader(data))
		return img, nil, err
	}

	decoded, err := readWebPAnimation(bytes.NewReader(data))
	if err != nil {
		return nil, nil, err
	}
	if len(decoded.images) == 0 {
		return nil, nil, webp.ErrNoFrames
	}

	frames := make([]image.Image, len(decoded.images))
	for i, img := range decoded.images {
		frames[i] = img
	}
	return frames[0], frames, nil
}

// 将动画 WebP 的每一帧解码为合成后的完整画布
func readWebPAnimation(r io.Reader) (*webPAnimation, error) {
	anim, err := animation.Decode(r)
	if err != nil {
		return nil, err
	}
	if err = anim.DecodeFrames(); err != nil {
		return nil, err
	}

	decoder, err := animation.NewAnimDecoder(anim)
	if err != nil {
		return nil, err
	}
	decoded := &webPAnimation{anim: anim}
	for decoder.HasNext() {
		img, duration, err := decoder.NextFrame()
		if err != nil {
			return nil, err
		}
		decoded.images = append(decoded.images, img)
		decoded.durations = append(decoded.durations, duration)
	}
	return decoded, nil
}

// 将编码结果写回 src，并截断可能残留的旧字节。
func writeWebP(src io.ReadWriteSeeker, data []byte) error {
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return err
	}
	_, err := src.Write(data)
	return err
}
