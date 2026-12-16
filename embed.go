package lisiqc

import (
	"embed"
	"io/fs"
)

//go:embed all:web/dist
var embeddedWeb embed.FS

// WebDistFS 返回内嵌的前端静态资源文件系统。
func WebDistFS() (fs.FS, error) {
	return fs.Sub(embeddedWeb, "web/dist")
}
