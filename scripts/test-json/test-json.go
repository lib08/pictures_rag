package main

import (
	"fmt"
	"pictures_rag/internal/config"
	"pictures_rag/internal/database"
	"pictures_rag/internal/models"
	"pictures_rag/pkg/utils"
	"time"
)

func main() {
	fmt.Println("=== Database JSON Test ===")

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

	db := database.GetDB()

	// Test 1: Insert a message with nil Images
	fmt.Println("Test 1: Inserting message with nil Images...")
	message1 := &models.ChatMessage{
		SessionID:   "test-session-1",
		Role:        "user",
		Content:     "Test message 1",
		MessageType: "text",
		UseRAG:      false,
		Images:      nil, // This should be NULL in database
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	// Try to create the session first to avoid foreign key constraint
	session := &models.ChatSession{
		SessionID: "test-session-1",
		UserID:    "test-user",
		Title:     "Test Session",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	if err := db.Create(session).Error; err != nil {
		fmt.Printf("Failed to create session: %v\n", err)
		return
	}

	if err := db.Create(message1).Error; err != nil {
		fmt.Printf("❌ Failed to insert message with nil Images: %v\n", err)
	} else {
		fmt.Printf("✅ Successfully inserted message with nil Images\n")
	}

	// Test 2: Insert a message with empty JSON array
	fmt.Println("\nTest 2: Inserting message with empty JSON array...")
	jsonArray := "[]"
	message2 := &models.ChatMessage{
		SessionID:   "test-session-1",
		Role:        "assistant",
		Content:     "Test message 2",
		MessageType: "text",
		UseRAG:      false,
		Images:      &jsonArray, // This should be valid JSON
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	if err := db.Create(message2).Error; err != nil {
		fmt.Printf("❌ Failed to insert message with empty JSON array: %v\n", err)
	} else {
		fmt.Printf("✅ Successfully inserted message with empty JSON array\n")
	}

	// Test 3: Check what's in the database
	fmt.Println("\nTest 3: Checking database contents...")
	var messages []models.ChatMessage
	if err := db.Where("session_id = ?", "test-session-1").Find(&messages).Error; err != nil {
		fmt.Printf("Failed to query messages: %v\n", err)
	} else {
		for _, msg := range messages {
			if msg.Images == nil {
				fmt.Printf("Message %d: Images = NULL\n", msg.ID)
			} else {
				fmt.Printf("Message %d: Images = '%s'\n", msg.ID, *msg.Images)
			}
		}
	}

	// Cleanup
	db.Where("session_id = ?", "test-session-1").Delete(&models.ChatMessage{})
	db.Where("session_id = ?", "test-session-1").Delete(&models.ChatSession{})

	fmt.Println("\n✅ Test completed!")
}
