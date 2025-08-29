package main

import (
	"fmt"
	"os"
	"pictures_rag/internal/config"
	"pictures_rag/internal/database"
	"pictures_rag/internal/models"
	"pictures_rag/pkg/utils"
)

func main() {
	fmt.Println("=== Database Connection Test ===")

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

	fmt.Printf("Testing connection to MySQL:\n")
	fmt.Printf("  Host: %s\n", cfg.MySQLHost)
	fmt.Printf("  Port: %s\n", cfg.MySQLPort)
	fmt.Printf("  User: %s\n", cfg.MySQLUser)
	fmt.Printf("  Database: %s\n", cfg.MySQLDatabase)

	// Test database connection
	if err := database.InitDatabase(cfg); err != nil {
		fmt.Printf("❌ Failed to connect to database: %v\n", err)

		// Try to provide helpful suggestions
		fmt.Println("\nTroubleshooting suggestions:")
		fmt.Println("1. Check if MySQL is running: ps aux | grep mysql")
		fmt.Println("2. Check if database exists: mysql -u root -p -e 'SHOW DATABASES;'")
		fmt.Println("3. Create database if it doesn't exist: mysql -u root -p -e 'CREATE DATABASE pictures_rag;'")
		fmt.Println("4. Check credentials in .env file")
		fmt.Println("5. For Docker MySQL, you might need to use:")
		fmt.Println("   - Host: 127.0.0.1 or localhost")
		fmt.Println("   - Port: the mapped port (usually 3306)")
		fmt.Println("   - Password: the one set in Docker environment")

		os.Exit(1)
	}

	fmt.Println("✅ Database connection successful!")

	// Test migration
	fmt.Println("\nTesting database migration...")
	if err := database.AutoMigrate(
		&models.ChatSession{},
		&models.ChatMessage{},
	); err != nil {
		fmt.Printf("❌ Failed to migrate database: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("✅ Database migration successful!")
	fmt.Println("\n🎉 All database tests passed!")
}
