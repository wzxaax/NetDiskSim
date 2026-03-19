package route

import (
	"NetDiskSim/database"
	"NetDiskSim/middleware"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v4"
	"golang.org/x/crypto/bcrypt"
)

func generateJWT(userID int) (string, error) {
	// jwt.MapClaims 是 JWT 的一种声明类型，它是一个 map[string]interface{}，用于存储 JWT 的声明（claims）
	// 设置了 user_id 和 exp（到期时间）字段
	claims := jwt.MapClaims{
		"user_id": userID,
		"exp":     time.Now().Add(time.Hour * 72).Unix(),
	}
	// 创建一个新的 JWT 对象
	// jwt.SigningMethodHS256 是 HMAC-SHA256 签名算法，用于签名令牌
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	// 通过密钥（your-secret-key）对令牌进行签名，生成最终的 JWT 字符串
	return token.SignedString(middleware.SecretKey)
}

func userExists(username, email string) (bool, error) {
	var exists bool
	err := database.MysqlDB.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE username = ? OR email = ?)", username, email).Scan(&exists)
	if err != nil {
		return false, err
	}
	return exists, nil
}

func saveUser(username, email, passwordHash string) (int, error) {
	result, err := database.MysqlDB.Exec("INSERT INTO users (username, email, password_hash) VALUES (?, ?, ?)", username, email, passwordHash)
	if err != nil {
		return 0, err // 如果插入失败，返回错误
	}

	// 获取插入记录的 ID
	userID, err := result.LastInsertId()
	if err != nil {
		return 0, err // 如果获取用户 ID 出错，返回错误
	}

	return int(userID), nil // 返回插入的 ID 和 nil 错误
}

func RegisterHandler(c *gin.Context) {
	var req struct {
		Username string `json:"username" binding:"required"`
		Email    string `json:"email" binding:"required,email"`
		Password string `json:"password" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的邮箱格式"})
		return
	}

	// 检查用户名和邮箱是否已存在
	exists, err := userExists(req.Username, req.Email)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "用户信息校验失败"})
		return
	}
	if exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户名或邮箱已存在"})
		return
	}

	// 加密密码
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "密码加密失败"})
		return
	}

	// 保存用户信息到数据库
	id, err := saveUser(req.Username, req.Email, string(hashedPassword))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// 注册后生成 Token，直接变为登录状态
	token, err := generateJWT(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "用户 Token 生成失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "用户注册成功", "token": token, "userName": req.Username})
}

type User struct {
	ID           int    `json:"id"`
	Username     string `json:"username"`
	Email        string `json:"email"`
	PasswordHash string `json:"password_hash"`
}

func getUserByUsername(username string) (*User, error) {
	var user User
	err := database.MysqlDB.QueryRow("SELECT id, username, password_hash FROM users WHERE username = ?", username).Scan(&user.ID, &user.Username, &user.PasswordHash)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func LoginHandler(c *gin.Context) {
	var req struct {
		Username string `json:"username" binding:"required"`
		Password string `json:"password" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 根据用户名，查找用户信息
	user, err := getUserByUsername(req.Username)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// 如果没有找到用户记录
			c.JSON(http.StatusUnauthorized, gin.H{"error": "没有找到该用户"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "用户信息查询失败"})
		return
	}

	// 验证密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "密码错误"})
		return
	}

	// 生成 Token，变为登录状态
	token, err := generateJWT(user.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "用户 Token 生成失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "用户登录成功", "token": token, "userName": user.Username})
}
