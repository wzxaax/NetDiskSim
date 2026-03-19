package middleware

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v4"
)

// JWT密钥 - 需要保存在环境变量中，而不是硬编码
var SecretKey = []byte("your-secret-key")

// AuthMiddleware 用于验证JWT
func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 获取请求头中的Authorization字段
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Authorization header is missing"})
			c.Abort() // 停止后续处理
			return
		}
		// 请求格式为 Bearer <token>，从中提取Token
		tokenString := strings.TrimPrefix(authHeader, "Bearer ")
		if tokenString == authHeader {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Authorization format is incorrect"})
			c.Abort()
			return
		}

		// 解析和验证 Token
		token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
			// 确保使用的是预期的签名方法
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
			}
			return SecretKey, nil
		})

		// 通过 secretKey 对 Header 和 Payload 进行签名，并与 JWT 中的 Signature 部分进行对比
		// 如果 secretKey 不匹配，计算的签名将与 JWT 中的签名部分不同，验证将失败

		if err != nil || !token.Valid {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid or expired token"})
			c.Abort() // 停止后续处理
			return
		}

		// 提取用户ID，存入请求上下文
		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Unable to parse token claims"})
			c.Abort()
			return
		}
		// 存储用户ID到当前请求的上下文中。可以在后续的任何中间件或处理函数中使用 c.Get 获取它
		c.Set("userID", claims["user_id"]) // 存储用户ID到上下文

		// 继续处理请求
		c.Next()
	}
}
