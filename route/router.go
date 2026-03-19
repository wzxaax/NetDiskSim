package route

import (
	"NetDiskSim/middleware"

	"github.com/gin-gonic/gin"
)

func SetUpRouter() *gin.Engine {
	r := gin.Default()

	r.POST("/register", RegisterHandler)
	r.POST("/login", LoginHandler)

	// 文件操作的路由分组，应用 AuthMiddleware 鉴权
	fileGroup := r.Group("/file")
	fileGroup.Use(middleware.AuthMiddleware())
	{
		uploadGroup := fileGroup.Group("/upload")
		{
			uploadGroup.POST("/init", UploadInitHandler)
			uploadGroup.POST("/part", UploadPartHandler)
			uploadGroup.POST("/merge", UploadMergeHandler)
			uploadGroup.POST("/cancel", UploadCancelHandler)
		}
		fileGroup.GET("/list", ListFilesHandler)
		fileGroup.DELETE("/delete/:file_id", FileDeleteHandler)
		fileGroup.GET("/download/:file_id", DownloadHandler)
	}

	r.Static("/static", "./frontend/static")       // JS/CSS 目录
	r.Static("/templates", "./frontend/templates") // HTML 目录

	return r
}
