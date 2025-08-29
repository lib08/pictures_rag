package main

import (
	"fmt"
	"pictures_rag/internal/config"
	"pictures_rag/internal/database"
	"pictures_rag/internal/models"
	"pictures_rag/pkg/utils"
)

func main() {
	fmt.Println("=== Database Schema Reset ===")

	// Initialize logger
	if err := utils.InitLogger("info", ""); err != nil {
		fmt.Printf("Failed to initialize logger: %v\n", err)
		return
	}

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		fmt.Printf("Failed to load config: %v\n", err)
		return
	}

	// Connect to database
	if err := database.InitDatabase(cfg); err != nil {
		fmt.Printf("Failed to connect to database: %v\n", err)
		return
	}

	fmt.Println("Dropping existing tables...")

	// Drop tables in correct order (messages first due to foreign key)
	db := database.GetDB()
	if err := db.Migrator().DropTable(&models.ChatMessage{}); err != nil {
		fmt.Printf("Warning: Failed to drop chat_messages table: %v\n", err)
	}

	if err := db.Migrator().DropTable(&models.ChatSession{}); err != nil {
		fmt.Printf("Warning: Failed to drop chat_sessions table: %v\n", err)
	}

	fmt.Println("Creating tables with new schema...")

	// Create tables with new schema
	if err := database.AutoMigrate(
		&models.ChatSession{},
		&models.ChatMessage{},
	); err != nil {
		fmt.Printf("Failed to migrate database: %v\n", err)
		return
	}

	fmt.Println("✅ Database schema reset completed successfully!")
}
