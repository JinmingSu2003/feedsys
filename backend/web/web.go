package web

import (
	"embed"
	"io/fs"
	"net/http"
	"path/filepath"

	"github.com/gin-gonic/gin"
)

//go:embed assets/* react
var webFiles embed.FS

func Register(r *gin.Engine) {
	page, err := webFiles.ReadFile("react/index.html")
	if err != nil {
		panic(err)
	}
	assets, err := fs.Sub(webFiles, "assets")
	if err != nil {
		panic(err)
	}
	bundle, err := fs.Sub(webFiles, "react/ui")
	if err != nil {
		panic(err)
	}
	r.GET("/", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html; charset=utf-8", page)
	})
	r.StaticFS("/ui", http.FS(bundle))
	r.StaticFS("/ui-assets", http.FS(assets))
	r.StaticFS("/static/videos", gin.Dir(filepath.Join(".run", "uploads", "videos"), false))
}
