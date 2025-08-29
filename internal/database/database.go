package database

import (
	"fmt"
	"pictures_rag/internal/config"
	"pictures_rag/pkg/utils"
	"strings"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var DB *gorm.DB

// InitDatabase initializes the MySQL database connection
func InitDatabase(cfg *config.Config) error {
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		cfg.MySQLUser,
		cfg.MySQLPassword,
		cfg.MySQLHost,
		cfg.MySQLPort,
		cfg.MySQLDatabase,
	)

	utils.LogInfo("Connecting to MySQL database", map[string]interface{}{
		"host":     cfg.MySQLHost,
		"port":     cfg.MySQLPort,
		"database": cfg.MySQLDatabase,
	})

	var err error
	DB, err = gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Info),
	})
	if err != nil {
		utils.LogError(err, "Failed to connect to MySQL database", nil)
		return fmt.Errorf("failed to connect to database: %w", err)
	}

	// Configure connection pool
	sqlDB, err := DB.DB()
	if err != nil {
		utils.LogError(err, "Failed to get underlying sql.DB", nil)
		return fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(100)
	sqlDB.SetConnMaxLifetime(time.Hour)

	utils.LogInfo("Successfully connected to MySQL database", nil)
	return nil
}

// GetDB returns the database instance
func GetDB() *gorm.DB {
	return DB
}

// AutoMigrate performs automatic migration for the given models
func AutoMigrate(models ...interface{}) error {
	if DB == nil {
		return fmt.Errorf("database not initialized")
	}

	utils.LogInfo("Starting database migration", map[string]interface{}{
		"models_count": len(models),
	})

	for _, model := range models {
		if err := DB.AutoMigrate(model); err != nil {
			// If migration fails due to column type conflicts, try to recreate the table
			if strings.Contains(err.Error(), "Error 1170") || strings.Contains(err.Error(), "BLOB/TEXT column") {
				utils.LogWarn("Migration failed due to column type conflict, attempting to recreate table", map[string]interface{}{
					"model": fmt.Sprintf("%T", model),
					"error": err.Error(),
				})

				if err := recreateTable(model); err != nil {
					utils.LogError(err, "Failed to recreate table", map[string]interface{}{
						"model": fmt.Sprintf("%T", model),
					})
					return fmt.Errorf("failed to recreate table for model %T: %w", model, err)
				}
				utils.LogInfo("Successfully recreated table", map[string]interface{}{
					"model": fmt.Sprintf("%T", model),
				})
			} else {
				utils.LogError(err, "Failed to migrate model", map[string]interface{}{
					"model": fmt.Sprintf("%T", model),
				})
				return fmt.Errorf("failed to migrate model %T: %w", model, err)
			}
		}
	}

	utils.LogInfo("Database migration completed successfully", nil)
	return nil
}

// recreateTable drops and recreates a table with the correct schema
func recreateTable(model interface{}) error {
	// Drop the table if it exists
	if err := DB.Migrator().DropTable(model); err != nil {
		utils.LogWarn("Failed to drop table, continuing with migration", map[string]interface{}{
			"model": fmt.Sprintf("%T", model),
			"error": err.Error(),
		})
	}

	// Create the table with the new schema
	if err := DB.AutoMigrate(model); err != nil {
		return fmt.Errorf("failed to create table after drop: %w", err)
	}

	return nil
}
