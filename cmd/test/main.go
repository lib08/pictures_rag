package main

import (
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func main() {
	// 设置Gin为发布模式
	gin.SetMode(gin.ReleaseMode)

	// 创建Gin引擎
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())

	// 加载HTML模板
	r.LoadHTMLGlob("web/templates/*")

	// 静态文件
	r.Static("/static", "./web/static")
	r.Static("/images", "./data/images")

	// 健康检查
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
			"time":   time.Now().Format(time.RFC3339),
			"services": gin.H{
				"image_storage": "ok",
				"vector_db":     "not_connected",
				"ai_service":    "not_connected",
			},
		})
	})

	// 主页
	r.GET("/", func(c *gin.Context) {
		c.HTML(http.StatusOK, "index.html", gin.H{
			"title": "Pictures RAG - Test Mode",
		})
	})

	// API路由
	api := r.Group("/api/v1")
	{
		api.GET("/images/", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{
				"images": []interface{}{},
				"total":  0,
				"message": "Test mode - no images loaded",
			})
		})

		api.POST("/chat/", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{
				"content":     "Test mode - AI service not available",
				"is_streaming": false,
				"done":        true,
			})
		})

		api.POST("/search", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{
				"images": []interface{}{},
				"total":  0,
				"message": "Test mode - search not available",
			})
		})
	}

	port := "8080"
	log.Printf("Starting Pictures RAG test server on port %s", port)
	log.Printf("Visit http://localhost:%s to test the interface", port)
	
	if err := r.Run(":" + port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
