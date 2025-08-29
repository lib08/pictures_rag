package main

import (
	"log"
	"pictures_rag/internal/config"
	"pictures_rag/internal/server"
	"pictures_rag/pkg/utils"
)

func main() {
	// 加载配置
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// 启动服务器
	srv := server.New(cfg)

	utils.LogInfo("Starting Pictures RAG server", map[string]interface{}{
		"port": cfg.Port,
		"env":  cfg.AppEnv,
	})
	log.Printf("Starting Pictures RAG server on port %s", cfg.Port)

	if err := srv.Start(); err != nil {
		utils.LogError(err, "Server startup failed", nil)
		log.Fatalf("Failed to start server: %v", err)
	}
}
