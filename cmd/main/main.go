package main

import (
	"NetDiskSim/database"
	"NetDiskSim/route"
	"fmt"
	"log"
)

func main() {
	// 初始化 MySQL 连接
	if err := database.InitDB(); err != nil {
		log.Fatal(err)
	}
	fmt.Println("初始化MySQL连接成功！")

	// 初始化 Redis 连接
	if err := database.InitRedis(); err != nil {
		log.Fatal(err)
	}
	fmt.Println("初始化Redis连接成功！")

	// 创建 Gin 引擎，负责对 HTTP 请求进行路由匹配、中间件执行、请求处理、响应发送
	ginRouterEngine := route.SetUpRouter()
	fmt.Println("服务开始运行...  端口号:8080")
	if err := ginRouterEngine.Run(":8080"); err != nil {
		log.Fatal(err)
	}
}
