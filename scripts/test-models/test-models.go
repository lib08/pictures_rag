package main

import (
	"fmt"
	"pictures_rag/internal/models"
	"reflect"
	"strings"
)

func main() {
	fmt.Println("=== Database Model Validation Test ===")

	// Test ChatSession model
	session := models.ChatSession{}
	sessionType := reflect.TypeOf(session)

	fmt.Println("ChatSession model validation:")
	for i := 0; i < sessionType.NumField(); i++ {
		field := sessionType.Field(i)
		gormTag := field.Tag.Get("gorm")
		fmt.Printf("  %s: %s (gorm: %s)\n", field.Name, field.Type, gormTag)

		// Check SessionID field specifically
		if field.Name == "SessionID" {
			if strings.Contains(gormTag, "varchar(255)") {
				fmt.Println("    ✅ SessionID has proper varchar(255) type")
			} else {
				fmt.Println("    ❌ SessionID missing varchar(255) type")
			}
			if strings.Contains(gormTag, "uniqueIndex") {
				fmt.Println("    ✅ SessionID has unique index")
			} else {
				fmt.Println("    ❌ SessionID missing unique index")
			}
		}

		// Check UserID field
		if field.Name == "UserID" {
			if strings.Contains(gormTag, "varchar(255)") {
				fmt.Println("    ✅ UserID has proper varchar(255) type")
			} else {
				fmt.Println("    ❌ UserID missing varchar(255) type")
			}
		}
	}

	fmt.Println("\nChatMessage model validation:")
	message := models.ChatMessage{}
	messageType := reflect.TypeOf(message)

	for i := 0; i < messageType.NumField(); i++ {
		field := messageType.Field(i)
		gormTag := field.Tag.Get("gorm")
		fmt.Printf("  %s: %s (gorm: %s)\n", field.Name, field.Type, gormTag)

		// Check SessionID field specifically
		if field.Name == "SessionID" {
			if strings.Contains(gormTag, "varchar(255)") {
				fmt.Println("    ✅ SessionID has proper varchar(255) type")
			} else {
				fmt.Println("    ❌ SessionID missing varchar(255) type")
			}
		}

		// Check Role field
		if field.Name == "Role" {
			if strings.Contains(gormTag, "varchar(50)") {
				fmt.Println("    ✅ Role has proper varchar(50) type")
			} else {
				fmt.Println("    ❌ Role missing varchar(50) type")
			}
		}
	}

	fmt.Println("\n✅ Model validation completed!")
}
