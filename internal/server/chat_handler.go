package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"pictures_rag/internal/ai"
	"pictures_rag/internal/models"
	"pictures_rag/pkg/utils"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ChatHandler 聊天处理器
type ChatHandler struct {
	aiService      ai.AIService
	ragService     *ai.RAGService
	contextService *ai.ChatContextService
}

// NewChatHandler 创建新的聊天处理器
func NewChatHandler(aiService ai.AIService, ragService *ai.RAGService, contextService *ai.ChatContextService) *ChatHandler {
	return &ChatHandler{
		aiService:      aiService,
		ragService:     ragService,
		contextService: contextService,
	}
}

// Chat 处理聊天请求
func (h *ChatHandler) Chat(c *gin.Context) {
	utils.LogInfo("Received chat request", map[string]interface{}{
		"client_ip":  c.ClientIP(),
		"user_agent": c.GetHeader("User-Agent"),
	})

	var req models.ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.LogError(err, "Invalid chat request body", nil)
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "Invalid request body",
			Message: err.Error(),
		})
		return
	}

	if req.Message == "" {
		utils.LogWarn("Empty message in chat request", nil)
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "Message is required",
			Message: "Please provide a message",
		})
		return
	}

	// 生成或验证session ID
	if req.SessionID == "" {
		req.SessionID = uuid.New().String()
		utils.LogInfo("Generated new session ID", map[string]interface{}{
			"session_id": req.SessionID,
		})

		// 创建新会话
		if h.contextService != nil {
			_, err := h.contextService.CreateSession(req.UserID)
			if err != nil {
				utils.LogError(err, "Failed to create chat session", map[string]interface{}{
					"session_id": req.SessionID,
				})
			}
		}
	}

	if h.aiService == nil {
		utils.LogError(nil, "AI service not available", nil)
		c.JSON(http.StatusServiceUnavailable, models.ErrorResponse{
			Error:   "AI service unavailable",
			Message: "AI service is not initialized",
		})
		return
	}

	// 保存用户消息
	if h.contextService != nil {
		_, err := h.contextService.SaveMessage(req.SessionID, "user", req.Message, "text", req.UseRAG, nil)
		if err != nil {
			utils.LogError(err, "Failed to save user message", map[string]interface{}{
				"session_id": req.SessionID,
			})
		}
	}

	var response models.ChatResponse
	var assistantContent string
	var images []models.ImageSearchResult

	// 判断是否需要使用RAG
	if req.UseRAG && h.ragService != nil && h.isImageRelatedQuery(req.Message) {
		utils.LogInfo("Processing RAG request", map[string]interface{}{
			"session_id": req.SessionID,
			"query":      req.Message,
		})

		// 使用RAG生成响应（RAG服务内部已包含上下文处理）
		content, ragImages, err := h.ragService.GenerateRAGResponseWithImages(c.Request.Context(), req.Message, 5)
		if err != nil {
			utils.LogError(err, "Failed to generate RAG response", map[string]interface{}{
				"session_id": req.SessionID,
				"query":      req.Message,
			})
			c.JSON(http.StatusInternalServerError, models.ErrorResponse{
				Error:   "Failed to generate RAG response",
				Message: err.Error(),
			})
			return
		}

		assistantContent = content
		images = ragImages

		response = models.ChatResponse{
			SessionID:   req.SessionID,
			Content:     content,
			Images:      ragImages,
			IsStreaming: false,
			Done:        true,
			MessageType: "rag",
		}

		utils.LogInfo("Generated RAG response", map[string]interface{}{
			"session_id":   req.SessionID,
			"response_len": len(content),
			"images_count": len(ragImages),
		})
	} else {
		utils.LogInfo("Processing general chat request", map[string]interface{}{
			"session_id": req.SessionID,
			"query":      req.Message,
		})

		// 获取上下文
		var systemPrompt string
		if h.contextService != nil {
			context, err := h.contextService.GetConversationContext(req.SessionID, 5)
			if err != nil {
				utils.LogError(err, "Failed to get conversation context", map[string]interface{}{
					"session_id": req.SessionID,
				})
				context = ""
			}
			systemPrompt = fmt.Sprintf(`你是一个友好的AI助手。根据以下上下文信息，用中文回答用户的问题，保持简洁明了。如果用户询问关于图片或图像相关的问题，可以建议他们使用图片搜索功能。

%s`, context)
		} else {
			systemPrompt = `你是一个友好的AI助手。请用中文回答用户的问题，保持简洁明了。如果用户询问关于图片或图像相关的问题，可以建议他们使用图片搜索功能。`
		}

		// 使用通用AI聊天
		content, err := h.aiService.Chat(c.Request.Context(), req.Message, systemPrompt)
		if err != nil {
			utils.LogError(err, "Failed to generate AI response", map[string]interface{}{
				"session_id": req.SessionID,
				"query":      req.Message,
			})
			c.JSON(http.StatusInternalServerError, models.ErrorResponse{
				Error:   "Failed to generate response",
				Message: err.Error(),
			})
			return
		}

		assistantContent = content

		response = models.ChatResponse{
			SessionID:   req.SessionID,
			Content:     content,
			IsStreaming: false,
			Done:        true,
			MessageType: "text",
		}

		utils.LogInfo("Generated AI response", map[string]interface{}{
			"session_id":   req.SessionID,
			"response_len": len(content),
		})
	}

	// 保存助手消息
	if h.contextService != nil {
		messageType := "text"
		if len(images) > 0 {
			messageType = "rag"
		}
		_, err := h.contextService.SaveMessage(req.SessionID, "assistant", assistantContent, messageType, req.UseRAG, images)
		if err != nil {
			utils.LogError(err, "Failed to save assistant message", map[string]interface{}{
				"session_id": req.SessionID,
			})
		}
	}

	utils.LogInfo("Chat request completed successfully", map[string]interface{}{
		"session_id":    req.SessionID,
		"response_type": response.MessageType,
	})

	c.JSON(http.StatusOK, response)
}

// ChatStream 处理流式聊天请求
func (h *ChatHandler) ChatStream(c *gin.Context) {
	// 获取查询参数
	message := c.Query("message")
	useRAGStr := c.Query("use_rag")

	if message == "" {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "Message is required",
			Message: "Please provide a message parameter",
		})
		return
	}

	useRAG := useRAGStr == "true"

	if h.aiService == nil {
		c.JSON(http.StatusServiceUnavailable, models.ErrorResponse{
			Error:   "AI service unavailable",
			Message: "AI service is not initialized",
		})
		return
	}

	// 设置SSE响应头
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("Access-Control-Allow-Origin", "*")
	c.Header("Access-Control-Allow-Headers", "Cache-Control")

	// 检查客户端是否断开连接
	clientGone := c.Request.Context().Done()

	// SSE事件发送函数
	sendSSE := func(eventType, data string) {
		select {
		case <-clientGone:
			return
		default:
			c.Writer.WriteString(fmt.Sprintf("event: %s\ndata: %s\n\n", eventType, data))
			c.Writer.Flush()
		}
	}

	// 处理RAG请求
	if useRAG && h.ragService != nil && h.isImageRelatedQuery(message) {
		// 首先发送搜索状态
		sendSSE("status", `{"message": "正在搜索相关图片..."}`)

		// 搜索图片
		content, images, err := h.ragService.GenerateRAGResponseWithImages(c.Request.Context(), message, 5)
		if err != nil {
			sendSSE("error", fmt.Sprintf(`{"error": "搜索失败: %s"}`, err.Error()))
			return
		}

		// 发送图片结果
		if len(images) > 0 {
			imagesData, _ := json.Marshal(images)
			sendSSE("images", string(imagesData))
		}

		// 流式发送AI响应
		words := strings.Fields(content)
		for i, word := range words {
			select {
			case <-clientGone:
				return
			default:
				response := models.ChatResponse{
					Content:     word + " ",
					IsStreaming: true,
					Done:        i == len(words)-1,
				}
				responseData, _ := json.Marshal(response)
				sendSSE("message", string(responseData))

				// 模拟打字效果
				time.Sleep(50 * time.Millisecond)
			}
		}
	} else {
		// 普通AI聊天流式响应
		systemPrompt := `你是一个友好的AI助手。请用中文回答用户的问题，保持简洁明了。如果用户询问关于图片或图像相关的问题，可以建议他们使用图片搜索功能。`

		err := h.aiService.ChatStream(c.Request.Context(), message, systemPrompt, func(chunk string) {
			select {
			case <-clientGone:
				return
			default:
				response := models.ChatResponse{
					Content:     chunk,
					IsStreaming: true,
					Done:        false,
				}
				responseData, _ := json.Marshal(response)
				sendSSE("message", string(responseData))
			}
		})

		if err != nil {
			sendSSE("error", fmt.Sprintf(`{"error": "AI响应失败: %s"}`, err.Error()))
			return
		}
	}

	// 发送完成信号
	finalResponse := models.ChatResponse{
		Content:     "",
		IsStreaming: false,
		Done:        true,
	}
	responseData, _ := json.Marshal(finalResponse)
	sendSSE("done", string(responseData))
}

// isImageRelatedQuery 判断查询是否与图片相关
func (h *ChatHandler) isImageRelatedQuery(message string) bool {
	messageLower := strings.ToLower(message)

	// 图片相关关键词
	imageKeywords := []string{
		"图片", "照片", "图像", "相片", "pic", "picture", "photo", "image",
		"显示", "展示", "看看", "找找", "搜索", "寻找", "查找",
		"风景", "人物", "动物", "建筑", "食物", "花", "树", "天空", "海",
		"我的", "拍的", "存储的", "保存的", "上传的",
		"什么", "哪些", "多少", "有没有",
	}

	for _, keyword := range imageKeywords {
		if strings.Contains(messageLower, keyword) {
			return true
		}
	}

	return false
}

// CreateSession 创建新的聊天会话
func (h *ChatHandler) CreateSession(c *gin.Context) {
	var req struct {
		UserID string `json:"user_id"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "Invalid request body",
			Message: err.Error(),
		})
		return
	}

	if h.contextService == nil {
		c.JSON(http.StatusServiceUnavailable, models.ErrorResponse{
			Error:   "Context service unavailable",
			Message: "Chat context service is not initialized",
		})
		return
	}

	session, err := h.contextService.CreateSession(req.UserID)
	if err != nil {
		utils.LogError(err, "Failed to create session", map[string]interface{}{
			"user_id": req.UserID,
		})
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:   "Failed to create session",
			Message: err.Error(),
		})
		return
	}

	c.JSON(http.StatusCreated, session)
}

// ListSessions 获取用户的聊天会话列表
func (h *ChatHandler) ListSessions(c *gin.Context) {
	userID := c.Query("user_id")
	if userID == "" {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "Missing user_id parameter",
			Message: "user_id query parameter is required",
		})
		return
	}

	if h.contextService == nil {
		c.JSON(http.StatusServiceUnavailable, models.ErrorResponse{
			Error:   "Context service unavailable",
			Message: "Chat context service is not initialized",
		})
		return
	}

	sessions, err := h.contextService.GetUserSessions(userID) // 获取用户会话
	if err != nil {
		utils.LogError(err, "Failed to get user sessions", map[string]interface{}{
			"user_id": userID,
		})
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:   "Failed to get sessions",
			Message: err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, map[string]interface{}{
		"sessions": sessions,
		"count":    len(sessions),
	})
}

// GetSessionMessages 获取会话的消息列表
func (h *ChatHandler) GetSessionMessages(c *gin.Context) {
	sessionID := c.Param("id")
	limitStr := c.DefaultQuery("limit", "50")

	var limit int
	if _, err := fmt.Sscanf(limitStr, "%d", &limit); err != nil {
		limit = 50
	}
	if limit > 100 {
		limit = 100 // 限制最大数量
	}

	if h.contextService == nil {
		c.JSON(http.StatusServiceUnavailable, models.ErrorResponse{
			Error:   "Context service unavailable",
			Message: "Chat context service is not initialized",
		})
		return
	}

	messages, err := h.contextService.GetMessages(sessionID, limit)
	if err != nil {
		utils.LogError(err, "Failed to get session messages", map[string]interface{}{
			"session_id": sessionID,
			"limit":      limit,
		})
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:   "Failed to get messages",
			Message: err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, map[string]interface{}{
		"messages": messages,
		"count":    len(messages),
	})
}

// DeleteSession 删除聊天会话
func (h *ChatHandler) DeleteSession(c *gin.Context) {
	sessionID := c.Param("id")

	if h.contextService == nil {
		c.JSON(http.StatusServiceUnavailable, models.ErrorResponse{
			Error:   "Context service unavailable",
			Message: "Chat context service is not initialized",
		})
		return
	}

	err := h.contextService.DeleteSession(sessionID)
	if err != nil {
		utils.LogError(err, "Failed to delete session", map[string]interface{}{
			"session_id": sessionID,
		})
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:   "Failed to delete session",
			Message: err.Error(),
		})
		return
	}

	utils.LogInfo("Session deleted successfully", map[string]interface{}{
		"session_id": sessionID,
	})

	c.JSON(http.StatusOK, map[string]string{
		"message": "Session deleted successfully",
	})
}
