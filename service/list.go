package service

import (
	"NetDiskSim/database"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"os"

	"github.com/gomodule/redigo/redis"
)

func GetFileList(userID, page, limit int, query, category string) (map[string]interface{}, error) {
	if limit < 1 || limit > 100 {
		limit = 10
	}

	// 1. 尝试从 Redis 读取 分页+搜索 缓存
	conn := database.RedisPool.Get()
	defer conn.Close()
	cacheKey := fmt.Sprintf("filelist:%d", userID)
	// 缓存标识的顺序为: query, category, page, limit
	field := fmt.Sprintf("q:%s:t:%s:p:%d:l:%d", query, category, page, limit)

	cachedData, err := redis.Bytes(conn.Do("HGET", cacheKey, field))
	if err == nil {
		var resp map[string]interface{}
		if err := json.Unmarshal(cachedData, &resp); err == nil {
			// 直接返回缓存数据
			return resp, nil
		}
	}

	// 2. 构造动态 SQL
	offset := (page - 1) * limit

	baseSQL := " FROM file_meta WHERE user_id = ?"
	args := []interface{}{userID}

	// 向SQL查询语句添加搜索信息
	if query != "" {
		baseSQL += " AND file_name LIKE ?"
		args = append(args, "%"+query+"%")
	}

	// 向SQL查询语句添加类型逻辑
	switch category {
	case "image":
		baseSQL += " AND (file_name LIKE '%.jpg' OR file_name LIKE '%.jpeg' OR file_name LIKE '%.png' OR file_name LIKE '%.gif' OR file_name LIKE '%.webp')"
	case "video":
		baseSQL += " AND (file_name LIKE '%.mp4' OR file_name LIKE '%.mkv' OR file_name LIKE '%.avi' OR file_name LIKE '%.mov')"
	case "doc":
		baseSQL += " AND (file_name LIKE '%.pdf' OR file_name LIKE '%.doc' OR file_name LIKE '%.docx' OR file_name LIKE '%.txt' OR file_name LIKE '%.xls' OR file_name LIKE '%.xlsx')"
	case "other":
		baseSQL += " AND NOT (file_name LIKE '%.jpg' OR file_name LIKE '%.jpeg' OR file_name LIKE '%.png' OR file_name LIKE '%.gif' OR file_name LIKE '%.webp' " +
			"OR file_name LIKE '%.mp4' OR file_name LIKE '%.mkv' OR file_name LIKE '%.avi' OR file_name LIKE '%.mov' " +
			"OR file_name LIKE '%.pdf' OR file_name LIKE '%.doc' OR file_name LIKE '%.docx' OR file_name LIKE '%.txt' OR file_name LIKE '%.xls' OR file_name LIKE '%.xlsx')"
	}

	// 查询符合条件的文件总数
	var total int
	err = database.MysqlDB.QueryRow("SELECT COUNT(*)"+baseSQL, args...).Scan(&total)
	if err != nil {
		return nil, fmt.Errorf("无法获取文件数量: %w", err)
	}

	// 查询得到文件信息
	finalSQL := "SELECT id, file_md5, file_name, file_size, file_path, status" + baseSQL + " LIMIT ? OFFSET ?"
	queryArgs := append(args, limit, offset)
	rows, err := database.MysqlDB.Query(finalSQL, queryArgs...)
	if err != nil {
		return nil, fmt.Errorf("无法获取文件信息: %w", err)
	}
	defer rows.Close()

	items := []map[string]interface{}{}
	for rows.Next() {
		var id, md5, name, path string
		var size int64
		var status int
		if err := rows.Scan(&id, &md5, &name, &size, &path, &status); err != nil {
			continue
		}
		items = append(items, map[string]interface{}{
			"fileID":   id,
			"fileMD5":  md5,
			"fileName": name,
			"fileSize": size,
			"filePath": path,
			"status":   status,
		})
	}

	// 构造分页响应
	resp := map[string]interface{}{
		"items":       items,
		"total":       total,
		"page":        page,
		"limit":       limit,
		"total_pages": math.Ceil(float64(total) / float64(limit)),
	}

	// 3. 将 分页+搜索 缓存写入 Redis
	fileData, err := json.Marshal(resp)
	if err == nil {
		conn.Do("HSET", cacheKey, field, fileData)
		conn.Do("EXPIRE", cacheKey, 3600) // 整个 Hash 1 小时过期
	}

	return resp, nil
}

func GetFileInfoByID(fileID string, userID int) (string, string, error) {
	var fileName, filePath string
	sqlQuery := "SELECT file_name, file_path FROM file_meta WHERE id=? AND user_id=?"
	err := database.MysqlDB.QueryRow(sqlQuery, fileID, userID).Scan(&fileName, &filePath)
	if err != nil {
		if err == sql.ErrNoRows {
			return "", "", fmt.Errorf("未找到文件或无权访问")
		}
		return "", "", fmt.Errorf("服务端故障，不能找到文件信息")
	}
	return fileName, filePath, nil
}

func DeleteFile(fileID string, userID int) error {
	var fileMD5, filePath string
	// 1. 获取文件 MD5 和 路径
	err := database.MysqlDB.QueryRow("SELECT file_md5, file_path FROM file_meta WHERE id=? AND user_id=?", fileID, userID).Scan(&fileMD5, &filePath)
	if err != nil {
		return err
	}

	// 2. 从数据库删除文件关联记录
	if _, err := database.MysqlDB.Exec("DELETE FROM file_meta WHERE id=?", fileID); err != nil {
		return err
	}

	// 3. 检查是否有其他用户在使用该物理文件
	var count int
	database.MysqlDB.QueryRow("SELECT COUNT(*) FROM file_meta WHERE file_md5=?", fileMD5).Scan(&count)

	// 若无人使用，删除物理文件
	if count == 0 {
		if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
			fmt.Printf("[警告] 物理文件删除失败: %v\n", err)
		}
	}

	// 4. 清理该用户的文件列表缓存
	conn := database.RedisPool.Get()
	defer conn.Close()
	cacheKey := fmt.Sprintf("filelist:%d", userID)
	conn.Do("DEL", cacheKey)

	return nil
}
