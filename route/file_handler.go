package route

import (
	"NetDiskSim/service"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func UploadInitHandler(c *gin.Context) {
	// 从令牌中提取 UID
	uidVal, _ := c.Get("userID")
	userID := int(uidVal.(float64))

	type Req struct {
		FileMD5  string `json:"fileMD5" binding:"required"`
		FileName string `json:"fileName"`
		UserName string `json:"userName"`
	}
	var req Req
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp, err := service.InitUpload(req.FileMD5, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// 如果系统已存在该文件，但当前用户还未关联 (user_exists=false)
	exists, _ := resp["exists"].(bool)
	userExists, _ := resp["user_exists"].(bool)

	if exists && !userExists && req.FileName != "" {
		// 秒传，在数据库中新建记录，关联当前用户与现有文件
		service.AssociateFileWithUser(req.FileMD5, req.FileName, userID)
	}

	c.JSON(http.StatusOK, resp)
}

func UploadPartHandler(c *gin.Context) {
	// 从令牌中提取 UID
	uidVal, _ := c.Get("userID")
	userID := int(uidVal.(float64))

	fileMD5 := c.PostForm("fileMD5")
	idx := c.PostForm("idx") // 分片序号

	partFile, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := service.SavePart(fileMD5, idx, partFile, userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"fileMD5": fileMD5, "idx": idx})
}

func UploadMergeHandler(c *gin.Context) {
	// 从令牌中提取 UID
	uidVal, _ := c.Get("userID")
	userID := int(uidVal.(float64))

	type Req struct {
		FileMD5     string `json:"fileMD5" binding:"required"`
		FileName    string `json:"fileName" binding:"required"`
		FileSize    int64  `json:"fileSize" binding:"required"`
		TotalSlices int    `json:"totalSlices" binding:"required"`
		UserName    string `json:"userName" binding:"required"`
	}
	var req Req
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := service.MergeParts(req.FileMD5, req.FileName, req.FileSize, req.TotalSlices, userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"BGMergeStartred": true})
}

func UploadCancelHandler(c *gin.Context) {
	// 从令牌中提取 UID
	uidVal, _ := c.Get("userID")
	userID := int(uidVal.(float64))

	var req struct {
		FileMD5 string `json:"fileMD5" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := service.CancelUpload(req.FileMD5, userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Upload cancelled"})
}

func ListFilesHandler(c *gin.Context) {
	// 从令牌中提取 UID
	uidVal, _ := c.Get("userID")
	userID := int(uidVal.(float64))

	// 获取搜索与分类参数
	query := c.DefaultQuery("q", "")
	category := c.DefaultQuery("type", "all")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))

	// 从 Redis 缓存或 MySQL 数据库获取文件列表，并处理搜索、分类、分页等逻辑
	resp, err := service.GetFileList(userID, page, limit, query, category)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, resp)
}

func DownloadHandler(c *gin.Context) {
	// 从令牌中提取 UID
	uidVal, _ := c.Get("userID")
	userID := int(uidVal.(float64))

	fileID := c.Param("file_id")

	// 根据fileID以及UID，从数据库获取文件名以及文件路径
	fileName, filePath, err := service.GetFileInfoByID(fileID, userID)
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		return
	}
	// 启动文件下载
	c.FileAttachment(filePath, fileName)
}

func FileDeleteHandler(c *gin.Context) {
	// 从令牌中提取 UID
	uidVal, _ := c.Get("userID")
	userID := int(uidVal.(float64))

	fileID := c.Param("file_id")

	// 根据fileID以及UID，从 MySQL 以及 Redis 删除文件关联信息，如果没有其它用户使用该文件则删除物理文件
	if err := service.DeleteFile(fileID, userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "File deleted"})
}
