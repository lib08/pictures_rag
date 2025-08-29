package models

import (
	"time"

	"gorm.io/gorm"
)

// ChatSession represents a chat session
type ChatSession struct {
	ID        uint           `json:"id" gorm:"primarykey"`
	SessionID string         `json:"session_id" gorm:"type:varchar(255);uniqueIndex;not null"`
	UserID    string         `json:"user_id" gorm:"type:varchar(255);index"`
	Title     string         `json:"title"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `json:"deleted_at" gorm:"index"`
	Messages  []ChatMessage  `json:"messages" gorm:"foreignKey:SessionID;references:SessionID"`
}

// ChatMessage represents a single message in a chat
type ChatMessage struct {
	ID          uint           `json:"id" gorm:"primarykey"`
	SessionID   string         `json:"session_id" gorm:"type:varchar(255);index;not null"`
	Role        string         `json:"role" gorm:"type:varchar(50);not null"` // "user" or "assistant"
	Content     string         `json:"content" gorm:"type:text"`
	MessageType string         `json:"message_type" gorm:"type:varchar(50)"` // "text", "image", "rag"
	Images      *string        `json:"images" gorm:"type:json"`              // JSON array of image references
	UseRAG      bool           `json:"use_rag"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `json:"deleted_at" gorm:"index"`
}

// ChatRequest represents a chat request (updated with session support)
type ChatRequest struct {
	SessionID string `json:"session_id"`
	Message   string `json:"message"`
	UseRAG    bool   `json:"use_rag"`
	UserID    string `json:"user_id,omitempty"`
}

// ChatResponse represents a chat response (updated)
type ChatResponse struct {
	SessionID   string              `json:"session_id"`
	Content     string              `json:"content"`
	Images      []ImageSearchResult `json:"images,omitempty"`
	IsStreaming bool                `json:"is_streaming"`
	Done        bool                `json:"done"`
	MessageType string              `json:"message_type,omitempty"`
}

// ChatContextRequest represents a request to get chat context
type ChatContextRequest struct {
	SessionID string `json:"session_id"`
	Limit     int    `json:"limit,omitempty"` // Number of recent messages to retrieve
}
