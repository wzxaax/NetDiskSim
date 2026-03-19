package service

import (
	"NetDiskSim/config"
	"NetDiskSim/database"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strconv"

	"github.com/gomodule/redigo/redis"
)

func InitUpload(fileMD5 string, userID int) (map[string]interface{}, error) {
	type FileInDB map[string]interface{}
	type UploadSession map[string]interface{}

	var id string
	// 1. 首先检查当前用户是否已经拥有该文件
	logicID := fmt.Sprintf("%d_%s", userID, fileMD5)
	if err := database.MysqlDB.QueryRow("SELECT id FROM file_meta WHERE id=?", logicID).Scan(&id); err == nil {
		return FileInDB{
			"exists":      true,
			"user_exists": true,
			"file_id":     id,
		}, nil
	}

	// 2. 检查系统中是否存在该物理文件（其他用户上传过）
	if err := database.MysqlDB.QueryRow("SELECT id FROM file_meta WHERE file_md5=? LIMIT 1", fileMD5).Scan(&id); err == nil {
		return FileInDB{
			"exists":      true,
			"user_exists": false,
			"file_id":     id,
		}, nil
	}

	// 3. 若文件不在数据库中，返回上传会话信息
	// Redis Key 为 parts:{userID}:{fileMD5}  （隔离不同用户的文件上传进度）
	conn := database.RedisPool.Get()
	defer conn.Close()

	redisKey := fmt.Sprintf("parts:%d:%s", userID, fileMD5)
	RedisUploadedParts, err := redis.Ints(conn.Do("SMEMBERS", redisKey))
	if err != nil {
		return nil, err
	}
	return UploadSession{
		"exists":   false,
		"uploadId": fileMD5,
		"uploaded": RedisUploadedParts,
	}, nil
}

func AssociateFileWithUser(fileMD5 string, filename string, userID int) error {
	var filePath string
	var fileSize int64
	// 查找现有文件的路径和大小
	err := database.MysqlDB.QueryRow("SELECT file_path, file_size FROM file_meta WHERE file_md5=? LIMIT 1", fileMD5).Scan(&filePath, &fileSize)
	if err != nil {
		return err
	}

	// 插入新关联记录，状态直接为 成功(1)，因为秒传意味着文件已上线
	_, err = database.MysqlDB.Exec("INSERT INTO file_meta(id, file_name, file_md5, file_size, file_path, user_id, status) VALUES (?, ?, ?, ?, ?, ?, ?)",
		fmt.Sprintf("%d_%s", userID, fileMD5), filename, fileMD5, fileSize, filePath, userID, 1)

	// 清理该用户的文件列表缓存，确保列表能刷出来
	conn := database.RedisPool.Get()
	defer conn.Close()
	cacheKey := fmt.Sprintf("filelist:%d", userID)
	conn.Do("DEL", cacheKey)

	return err
}

func SavePart(fileMD5 string, idx string, formFile *multipart.FileHeader, userID int) error {
	// 打开分片文件
	srcFile, err := formFile.Open()
	if err != nil {
		return err
	}
	defer srcFile.Close()

	// 获取分片索引值
	partIdx, err := strconv.Atoi(idx)
	if err != nil {
		return err
	}

	// 拼接分片文件保存路径，并创建目标文件
	FilePartDir := filepath.Join(config.FilePartTmpDir, fmt.Sprintf("%d", userID))
	tmpDir := filepath.Join(FilePartDir, fileMD5)
	os.MkdirAll(tmpDir, 0755)
	dst := filepath.Join(tmpDir, fmt.Sprintf("part-%d", partIdx))
	outFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer outFile.Close()

	// 拷贝文件内容
	if _, err := io.Copy(outFile, srcFile); err != nil {
		return err
	}

	// 将已上传的分片记录到 Redis
	conn := database.RedisPool.Get()
	defer conn.Close()

	// Redis Key 为 parts:{userID}:{fileMD5}
	redisKey := fmt.Sprintf("parts:%d:%s", userID, fileMD5)
	if _, err := conn.Do("SADD", redisKey, partIdx); err != nil {
		return err
	}
	return nil
}

func MergeParts(fileMD5 string, filename string, fileSize int64, totalSlices int, userID int) error {
	FilePartDir := filepath.Join(config.FilePartTmpDir, fmt.Sprintf("%d", userID))
	tmpDir := filepath.Join(FilePartDir, fileMD5)
	if _, err := os.Stat(tmpDir); os.IsNotExist(err) {
		return fmt.Errorf("未找到分片上传目录")
	}

	// 统一存储目录
	StoreDir := config.StoreDir
	os.MkdirAll(StoreDir, 0755)
	uploadPath := filepath.Join(StoreDir, fileMD5)

	// 1. 先在数据库记录一个 “处理中” 的状态 (status=0)
	logicID := fmt.Sprintf("%d_%s", userID, fileMD5)
	if _, err := database.MysqlDB.Exec("INSERT INTO file_meta(id, file_name, file_md5, file_size, file_path, user_id, status) VALUES (?, ?, ?, ?, ?, ?, ?)",
		logicID, filename, fileMD5, fileSize, uploadPath, userID, 0); err != nil {
		return err
	}

	// 2. 开启背景协程进行物理合并
	go func() {
		// 注 -- 如果文件已存在（可能其他用户上传过），则跳过物理合并
		if _, err := os.Stat(uploadPath); os.IsNotExist(err) {
			uploadFile, err := os.Create(uploadPath)
			if err != nil {
				// 合并文件创建失败，记录status=2
				database.MysqlDB.Exec("UPDATE file_meta SET status=2 WHERE id=?", logicID)
				return
			}
			defer uploadFile.Close()

			// 按序合并各个分片
			for i := 1; i <= totalSlices; i++ {
				partPath := filepath.Join(tmpDir, fmt.Sprintf("part-%d", i))
				partFile, err := os.Open(partPath)
				if err != nil {
					// 分片文件打开失败，记录status=2
					database.MysqlDB.Exec("UPDATE file_meta SET status=2 WHERE id=?", logicID)
					return
				}
				if _, err := io.Copy(uploadFile, partFile); err != nil {
					// 分片文件写入失败，记录status=2
					partFile.Close()
					database.MysqlDB.Exec("UPDATE file_meta SET status=2 WHERE id=?", logicID)
					return
				}
				partFile.Close()
			}
		}

		// 3. 合并成功，更新状态为 1
		database.MysqlDB.Exec("UPDATE file_meta SET status=1 WHERE id=?", logicID)

		// 4. 清理工作
		conn := database.RedisPool.Get()
		defer conn.Close()

		// 清理 Redis 中的分片上传进度
		redisKey := fmt.Sprintf("parts:%d:%s", userID, fileMD5)
		conn.Do("DEL", redisKey)

		// 清理 Redis 中该用户的文件列表缓存，确保下次查询从数据库重新加载
		cacheKey := fmt.Sprintf("filelist:%d", userID)
		conn.Do("DEL", cacheKey)

		// 清理分片文件目录
		os.RemoveAll(tmpDir)
	}()

	return nil
}

// CancelUpload 取消上传并清理分片
func CancelUpload(fileMD5 string, userID int) error {
	// 清理 Redis 中的分片上传进度
	conn := database.RedisPool.Get()
	defer conn.Close()
	redisKey := fmt.Sprintf("parts:%d:%s", userID, fileMD5)
	conn.Do("DEL", redisKey)

	// 清理分片文件目录
	FilePartDir := filepath.Join(config.FilePartTmpDir, fmt.Sprintf("%d", userID))
	tmpDir := filepath.Join(FilePartDir, fileMD5)
	return os.RemoveAll(tmpDir)
}
