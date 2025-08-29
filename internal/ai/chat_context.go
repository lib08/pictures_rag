package ai

import (
	"encoding/json"
	"fmt"
	"pictures_rag/internal/database"
	"pictures_rag/internal/models"
	"pictures_rag/pkg/utils"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ChatContextService manages chat sessions and message history
type ChatContextService struct {
	db *gorm.DB
}

// NewChatContextService creates a new chat context service
func NewChatContextService() *ChatContextService {
	return &ChatContextService{
		db: database.GetDB(),
	}
}

// CreateSession creates a new chat session
func (s *ChatContextService) CreateSession(userID string) (*models.ChatSession, error) {
	sessionID := uuid.New().String()

	session := &models.ChatSession{
		SessionID: sessionID,
		UserID:    userID,
		Title:     "New Conversation",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	if err := s.db.Create(session).Error; err != nil {
		utils.LogError(err, "Failed to create chat session", map[string]interface{}{
			"session_id": sessionID,
			"user_id":    userID,
		})
		return nil, fmt.Errorf("failed to create session: %w", err)
	}

	utils.LogInfo("Created new chat session", map[string]interface{}{
		"session_id": sessionID,
		"user_id":    userID,
	})

	return session, nil
}

// GetSession retrieves a chat session by ID
func (s *ChatContextService) GetSession(sessionID string) (*models.ChatSession, error) {
	var session models.ChatSession

	if err := s.db.Where("session_id = ?", sessionID).First(&session).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("session not found: %s", sessionID)
		}
		utils.LogError(err, "Failed to get chat session", map[string]interface{}{
			"session_id": sessionID,
		})
		return nil, fmt.Errorf("failed to get session: %w", err)
	}

	return &session, nil
}

// SaveMessage saves a message to the database
func (s *ChatContextService) SaveMessage(sessionID, role, content, messageType string, useRAG bool, images []models.ImageSearchResult) (*models.ChatMessage, error) {
	// Ensure session exists
	session, err := s.GetSession(sessionID)
	if err != nil {
		return nil, fmt.Errorf("session not found: %w", err)
	}

	// Convert images to JSON if present
	var imagesJSON *string
	if len(images) > 0 {
		imageBytes, err := json.Marshal(images)
		if err != nil {
			utils.LogError(err, "Failed to marshal images to JSON", map[string]interface{}{
				"session_id":   sessionID,
				"images_count": len(images),
			})
			emptyArray := "[]"
			imagesJSON = &emptyArray
		} else {
			imageString := string(imageBytes)
			imagesJSON = &imageString
		}
	}
	// If no images, imagesJSON remains nil (NULL in database)

	message := &models.ChatMessage{
		SessionID:   sessionID,
		Role:        role,
		Content:     content,
		MessageType: messageType,
		UseRAG:      useRAG,
		Images:      imagesJSON, // Now properly handles nil vs JSON
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	if err := s.db.Create(message).Error; err != nil {
		utils.LogError(err, "Failed to save chat message", map[string]interface{}{
			"session_id":   sessionID,
			"role":         role,
			"message_type": messageType,
		})
		return nil, fmt.Errorf("failed to save message: %w", err)
	}

	// Update session title if this is the first user message
	if role == "user" {
		var count int64
		s.db.Model(&models.ChatMessage{}).Where("session_id = ? AND role = ?", sessionID, "user").Count(&count)

		if count == 1 { // First user message
			title := s.generateSessionTitle(content)
			s.db.Model(session).Update("title", title)
			utils.LogInfo("Updated session title", map[string]interface{}{
				"session_id": sessionID,
				"title":      title,
			})
		}
	}

	utils.LogDebug("Saved chat message", map[string]interface{}{
		"session_id":  sessionID,
		"role":        role,
		"message_id":  message.ID,
		"content_len": len(content),
	})

	return message, nil
}

// GetMessages retrieves recent messages for a session
func (s *ChatContextService) GetMessages(sessionID string, limit int) ([]models.ChatMessage, error) {
	if limit <= 0 {
		limit = 10 // Default limit
	}

	var messages []models.ChatMessage

	err := s.db.Where("session_id = ?", sessionID).
		Order("created_at DESC").
		Limit(limit).
		Find(&messages).Error

	if err != nil {
		utils.LogError(err, "Failed to get chat messages", map[string]interface{}{
			"session_id": sessionID,
			"limit":      limit,
		})
		return nil, fmt.Errorf("failed to get messages: %w", err)
	}

	// Reverse to get chronological order
	for i := 0; i < len(messages)/2; i++ {
		j := len(messages) - 1 - i
		messages[i], messages[j] = messages[j], messages[i]
	}

	utils.LogDebug("Retrieved chat messages", map[string]interface{}{
		"session_id":     sessionID,
		"messages_count": len(messages),
	})

	return messages, nil
}

// GetConversationContext builds conversation context for AI
func (s *ChatContextService) GetConversationContext(sessionID string, limit int) (string, error) {
	messages, err := s.GetMessages(sessionID, limit)
	if err != nil {
		return "", err
	}

	if len(messages) == 0 {
		return "", nil
	}

	var contextBuilder strings.Builder
	contextBuilder.WriteString("Previous conversation:\n")

	for _, msg := range messages {
		roleLabel := "User"
		if msg.Role == "assistant" {
			roleLabel = "Assistant"
		}

		contextBuilder.WriteString(fmt.Sprintf("%s: %s\n", roleLabel, msg.Content))

		// Add image information if present
		if msg.Images != nil && *msg.Images != "" && *msg.Images != "null" {
			var images []models.ImageSearchResult
			if json.Unmarshal([]byte(*msg.Images), &images) == nil && len(images) > 0 {
				contextBuilder.WriteString(fmt.Sprintf("(Referenced %d images)\n", len(images)))
			}
		}
	}

	context := contextBuilder.String()

	utils.LogDebug("Built conversation context", map[string]interface{}{
		"session_id":    sessionID,
		"context_len":   len(context),
		"messages_used": len(messages),
	})

	return context, nil
}

// GetUserSessions retrieves all sessions for a user
func (s *ChatContextService) GetUserSessions(userID string) ([]models.ChatSession, error) {
	var sessions []models.ChatSession

	err := s.db.Where("user_id = ?", userID).
		Order("updated_at DESC").
		Find(&sessions).Error

	if err != nil {
		utils.LogError(err, "Failed to get user sessions", map[string]interface{}{
			"user_id": userID,
		})
		return nil, fmt.Errorf("failed to get user sessions: %w", err)
	}

	return sessions, nil
}

// DeleteSession deletes a chat session and all its messages
func (s *ChatContextService) DeleteSession(sessionID string) error {
	// Delete messages first
	if err := s.db.Where("session_id = ?", sessionID).Delete(&models.ChatMessage{}).Error; err != nil {
		utils.LogError(err, "Failed to delete chat messages", map[string]interface{}{
			"session_id": sessionID,
		})
		return fmt.Errorf("failed to delete messages: %w", err)
	}

	// Delete session
	if err := s.db.Where("session_id = ?", sessionID).Delete(&models.ChatSession{}).Error; err != nil {
		utils.LogError(err, "Failed to delete chat session", map[string]interface{}{
			"session_id": sessionID,
		})
		return fmt.Errorf("failed to delete session: %w", err)
	}

	utils.LogInfo("Deleted chat session", map[string]interface{}{
		"session_id": sessionID,
	})

	return nil
}

// generateSessionTitle generates a title from the first message
func (s *ChatContextService) generateSessionTitle(content string) string {
	// Truncate and clean the content for use as title
	title := strings.TrimSpace(content)
	if len(title) > 50 {
		title = title[:47] + "..."
	}

	// Remove newlines and excessive whitespace
	title = strings.ReplaceAll(title, "\n", " ")
	title = strings.ReplaceAll(title, "\t", " ")

	// Replace multiple spaces with single space
	for strings.Contains(title, "  ") {
		title = strings.ReplaceAll(title, "  ", " ")
	}

	if title == "" {
		title = "New Conversation"
	}

	return title
}
