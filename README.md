watermark
[![Go](https://github.com/issue9/watermark/workflows/Go/badge.svg)](https://github.com/issue9/watermark/actions?query=workflow%3AGo)
[![codecov](https://codecov.io/gh/issue9/watermark/branch/master/graph/badge.svg)](https://codecov.io/gh/issue9/watermark)
[![license](https://img.shields.io/badge/license-MIT-brightgreen.svg?style=flat)](https://opensource.org/licenses/MIT)
[![PkgGoDev](https://pkg.go.dev/badge/github.com/issue9/watermark/v2)](https://pkg.go.dev/github.com/issue9/watermark/v2)
======

watermark 提供了简单的图片水印处理功能。支持处理 APNG、GIF、JPEG、PNG 和 WebP，水印也只支持这些类型的文件。

对于动态水印，若被渲染图片为静态类型，则只取水印的第一帧作为水印内容；
若被渲染图片也是动图，则按帧依次合并，水印帧数不够的，则循环使用，
直到被渲染图片的帧数用完。

当水印和原图都是 GIF 时，每帧按合成后实际使用的颜色生成调色板。
不超过 256 色时保留原色，超过时保留透明色并将相近的颜色合并。

```go
w, err := watermark.NewFromFile(
	"./path/to/watermark/file",
	watermark.WithPadding(2),
	watermark.WithPosition(watermark.Center),
)
if err != nil{
    panic(err)
}

err = w.MarkFile("./path/to/file")
```

`MarkFile` 会自动将文件截断到实际写入的大小；若直接调用 `Mark`，
它会返回写入的字节数，调用方需按此长度自行截断目标，以免输出变短时尾部残留旧字节。

安装
----

```shell
go get github.com/issue9/watermark
```

版权
----

本项目采用 [MIT](https://opensource.org/licenses/MIT) 开源授权许可证，完整的授权说明可在 [LICENSE](LICENSE) 文件中找到。
