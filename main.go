package main

import (
	"context"
	"embed"
	"net/http"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

	"memo/internal/db"
	"memo/internal/ffmpeg"
	"memo/internal/server"
)

//go:embed all:frontend/dist
var assets embed.FS

var apiServer = server.New()

func main() {
	app := NewApp()

	if _, err := db.Open(); err != nil {
		println("database error:", err.Error())
	}
	apiServer.StartAsync()
	apiServer.WaitReady(3 * time.Second)

	err := wails.Run(&options.App{
		Title:     "多功能记事本",
		Width:     900,
		Height:    720,
		MinWidth:  688,
		MinHeight: 488,
		Frameless: true,
		AssetServer: &assetserver.Options{
			Assets: assets,
			// 视频编辑器（OpenReel Video）依赖 SharedArrayBuffer（ffmpeg 多线程导出），
			// 需要跨源隔离响应头；仅对 /video-editor/ 生效，避免影响主应用加载外部资源
			Middleware: func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if strings.HasPrefix(r.URL.Path, "/video-editor/") {
						w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
						w.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")
					}
					next.ServeHTTP(w, r)
				})
			},
		},
		BackgroundColour: &options.RGBA{R: 27, G: 38, B: 54, A: 1},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		Bind: []interface{}{
			app,
		},
		EnableDefaultContextMenu: false, // 禁用默认上下文菜单
	})

	if err != nil {
		println("Error:", err.Error())
	}
}

func (a *App) shutdown(ctx context.Context) {
	ffmpeg.CloseDefault()
	stopCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	apiServer.Stop(stopCtx)
	db.Close()
}
