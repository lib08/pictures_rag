package server

import (
	"context"
	"log"
	"net/http"
	"time"

	"pictures_rag/internal/ai"
	"pictures_rag/internal/config"
	"pictures_rag/internal/database"
	"pictures_rag/internal/models"
	"pictures_rag/internal/storage"
	"pictures_rag/pkg/utils"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// Server HTTP服务器结构
type Server struct {
	config         *config.Config
	engine         *gin.Engine
	httpSrv        *http.Server
	imageStorage   *storage.ImageStorage
	vectorDB       *storage.VectorDB
	aiService      ai.AIService
	ragService     *ai.RAGService
	contextService *ai.ChatContextService
	imageHandler   *ImageHandler
	searchHandler  *SearchHandler
	chatHandler    *ChatHandler
}

// New 创建新的服务器实例
func New(cfg *config.Config) *Server {
	// 初始化日志系统
	if err := utils.InitLogger(cfg.LogLevel, cfg.LogPath); err != nil {
		log.Printf("Warning: Failed to initialize logger: %v", err)
	}

	// 初始化数据库连接
	if err := database.InitDatabase(cfg); err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}

	// 执行数据库迁移
	if err := database.AutoMigrate(
		&models.ChatSession{},
		&models.ChatMessage{},
	); err != nil {
		log.Fatalf("Failed to migrate database: %v", err)
	}

	utils.LogInfo("Starting Pictures RAG server initialization", map[string]interface{}{
		"port": cfg.Port,
		"env":  cfg.AppEnv,
	})
	// 设置Gin模式
	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	} else {
		gin.SetMode(gin.DebugMode)
	}

	// 创建Gin引擎
	engine := gin.New()

	// 加载HTML模板
	engine.LoadHTMLGlob("web/templates/*")

	// 添加中间件
	engine.Use(gin.Logger())
	engine.Use(gin.Recovery())

	// 配置CORS
	corsConfig := cors.DefaultConfig()
	corsConfig.AllowOrigins = []string{cfg.CorsAllowedOrigins}
	corsConfig.AllowMethods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}
	corsConfig.AllowHeaders = []string{"Origin", "Content-Length", "Content-Type", "Authorization"}
	corsConfig.AllowCredentials = true
	engine.Use(cors.New(corsConfig))

	// 初始化存储服务
	imageStorage := storage.NewImageStorage(cfg)

	// 初始化AI服务
	var aiService ai.AIService
	aiService = ai.NewQwenService(cfg)

	// 初始化向量数据库（可选）
	var vectorDB *storage.VectorDB
	var err error
	vectorDB, err = storage.NewVectorDB(cfg)
	if err != nil {
		utils.LogWarn("Failed to connect to vector database", map[string]interface{}{
			"error": err.Error(),
		})
		log.Println("Image upload will work, but search functionality will be limited")
	} else {
		utils.LogInfo("Successfully connected to vector database", nil)
	}

	// 初始化上下文服务
	contextService := ai.NewChatContextService()

	srv := &Server{
		config:         cfg,
		engine:         engine,
		imageStorage:   imageStorage,
		vectorDB:       vectorDB,
		aiService:      aiService,
		contextService: contextService,
		httpSrv: &http.Server{
			Addr:         ":" + cfg.Port,
			Handler:      engine,
			ReadTimeout:  30 * time.Second,
			WriteTimeout: 30 * time.Second,
			IdleTimeout:  120 * time.Second,
		},
	}

	// 创庺处理器
	srv.imageHandler = NewImageHandler(imageStorage, vectorDB, aiService)

	// 创庺RAG服务
	srv.ragService = ai.NewRAGService(aiService, vectorDB, imageStorage)
	srv.searchHandler = NewSearchHandler(srv.ragService)

	// 创建聊天处理器
	srv.chatHandler = NewChatHandler(aiService, srv.ragService, contextService)

	utils.LogInfo("Server initialization completed", nil)

	// 设置路由
	srv.setupRoutes()

	return srv
}

// setupRoutes 设置路由
func (s *Server) setupRoutes() {
	// 健康检查
	s.engine.GET("/health", s.healthCheck)

	// 静态文件服务
	s.engine.Static("/static", "./web/static")
	s.engine.Static("/images", s.config.ImageStoragePath)

	// API路由组
	api := s.engine.Group("/api/v1")
	{
		// 图片相关API
		images := api.Group("/images")
		{
			images.POST("/upload", s.imageHandler.UploadImages)
			images.GET("/", s.imageHandler.ListImages)
			images.GET("/:id", s.imageHandler.GetImage)
			images.DELETE("/:id", s.imageHandler.DeleteImage)
			images.PUT("/:id/metadata", s.imageHandler.UpdateImageMetadata)
		}

		// 搜索API
		api.POST("/search", s.searchHandler.SearchImages)
		api.POST("/search/enhanced", s.searchHandler.SearchImagesEnhanced)
		api.POST("/search/hybrid", s.searchHandler.SearchImagesHybrid)
		api.POST("/search/native-hybrid", s.searchHandler.SearchImagesNativeHybrid)
		api.POST("/search/multimodal", s.searchHandler.SearchImagesMultimodal)

		// AI聊天API
		chat := api.Group("/chat")
		{
			chat.POST("/", s.chatHandler.Chat)
			chat.GET("/stream", s.chatHandler.ChatStream)                        // SSE端点
			chat.POST("/sessions", s.chatHandler.CreateSession)                  // 创建会话
			chat.GET("/sessions", s.chatHandler.ListSessions)                    // 获取会话列表
			chat.GET("/sessions/:id/messages", s.chatHandler.GetSessionMessages) // 获取会话消息
			chat.DELETE("/sessions/:id", s.chatHandler.DeleteSession)            // 删除会话
		}
	}

	// Web页面路由
	s.engine.GET("/", s.indexPage)
}

// Start 启动服务器
func (s *Server) Start() error {
	return s.httpSrv.ListenAndServe()
}

// Stop 停止服务器
func (s *Server) Stop(ctx context.Context) error {
	return s.httpSrv.Shutdown(ctx)
}

// Close 关闭资源
func (s *Server) Close() {
	if s.vectorDB != nil {
		s.vectorDB.Close()
	}
}

// healthCheck 健康检查端点
func (s *Server) healthCheck(c *gin.Context) {
	status := "ok"
	services := map[string]string{
		"image_storage": "ok",
	}

	if s.vectorDB != nil {
		services["vector_db"] = "ok"
	} else {
		services["vector_db"] = "disconnected"
		status = "degraded"
	}

	c.JSON(http.StatusOK, gin.H{
		"status":   status,
		"time":     time.Now().Format(time.RFC3339),
		"services": services,
	})
}

// indexPage 主页
func (s *Server) indexPage(c *gin.Context) {
	c.HTML(http.StatusOK, "index.html", gin.H{
		"title": "Pictures RAG",
	})
}
