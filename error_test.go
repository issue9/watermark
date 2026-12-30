// SPDX-FileCopyrightText: 2026 caixw
//
// SPDX-License-Identifier: MIT

package watermark

import (
	"errors"
	"testing"

	"github.com/issue9/assert/v6"
)

func TestErrUnsupported(t *testing.T) {
	a := assert.New(t, false)
	a.ErrorIs(ErrUnsupported(), errors.ErrUnsupported)
	a.Equal(ErrUnsupported().Error(), "unsupported watermark type")
}

func TestErrNoFrames(t *testing.T) {
	a := assert.New(t, false)
	a.Equal(ErrNoFrames().Error(), "no frames")
}
