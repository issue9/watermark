// SPDX-FileCopyrightText: 2026 caixw
//
// SPDX-License-Identifier: MIT

package watermark

// Option 用于配置 [Watermark]
type Option func(*options)

type options struct {
	padding int
	pos     Pos
}

// WithPadding 设置水印与目标图像边缘之间的留白大小
//
// NOTE: padding 必须大于等于零，否则 panic。
func WithPadding(padding int) Option {
	if padding < 0 {
		panic("无效的 padding 值")
	}

	return func(o *options) {
		o.padding = padding
	}
}

// WithPosition 设置水印在目标图像中的位置
func WithPosition(pos Pos) Option {
	if pos < TopLeft || pos > Center {
		panic("无效的 pos 值")
	}

	return func(o *options) {
		o.pos = pos
	}
}
