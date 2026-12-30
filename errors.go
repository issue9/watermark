// SPDX-FileCopyrightText: 2026 caixw
//
// SPDX-License-Identifier: MIT

package watermark

import (
	"errors"

	"github.com/issue9/localeutil"
)

var (
	errUnsupported = errorUnsupported{}
	errTooLarge    = localeutil.Error("watermark too large")
	errNoFrames    = localeutil.Error("no frames")

	// ErrUnsupportedWatermarkType 不支持的水印类型
	//
	// Deprecated: 请使用 [ErrUnsupported]
	ErrUnsupportedWatermarkType = ErrUnsupported()

	// ErrWatermarkTooLarge 当水印放不下时返回此错误
	//
	// Deprecated: 请使用 [ErrTooLarge]
	ErrWatermarkTooLarge = ErrTooLarge()
)

type errorUnsupported struct{}

func (err errorUnsupported) Error() string { return err.LocaleString(nil) }

func (err errorUnsupported) LocaleString(p *localeutil.Printer) string {
	return localeutil.StringPhrase("unsupported watermark type").LocaleString(p)
}

func (err errorUnsupported) Is(e error) bool { return e == errors.ErrUnsupported }

// ErrUnsupported 返回不支持序列化的错误信息
//
// 此方法也支持验证 [errors.ErrUnsupported]
//
//	errors.Is(ErrUnsupported(), errors.ErrUnsupported) == true。
func ErrUnsupported() error { return errUnsupported }

// ErrTooLarge 当水印放不下时返回此错误
func ErrTooLarge() error { return errTooLarge }

// ErrNoFrames 当动图不包含任何帧时返回此错误
func ErrNoFrames() error { return errNoFrames }
