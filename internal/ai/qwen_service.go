package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"pictures_rag/internal/config"
	"strings"
	"time"
)

// QwenService Qwen AI服务实现
type QwenService struct {
	config  *config.Config
	baseURL string
	apiKey  string
	client  *http.Client
}

// NewQwenService 创建新的Qwen服务
func NewQwenService(cfg *config.Config) *QwenService {
	return &QwenService{
		config:  cfg,
		baseURL: cfg.AIModelURL,
		apiKey:  cfg.AIAPIKey,
		client:  &http.Client{Timeout: 120 * time.Second},
	}
}

// QwenChatRequest Qwen聊天请求结构
type QwenChatRequest struct {
	Model     string        `json:"model"`
	Messages  []QwenMessage `json:"messages"`
	Stream    bool          `json:"stream,omitempty"`
	MaxTokens int           `json:"max_tokens,omitempty"`
}

// QwenMessage 消息结构
type QwenMessage struct {
	Role    string      `json:"role"`
	Content interface{} `json:"content"`
}

// QwenTextContent 文本内容
type QwenTextContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// QwenImageContent 图片内容
type QwenImageContent struct {
	Type     string       `json:"type"`
	ImageURL QwenImageURL `json:"image_url"`
}

// QwenImageURL 图片URL结构
type QwenImageURL struct {
	URL string `json:"url"`
}

// QwenChatResponse Qwen聊天响应结构
type QwenChatResponse struct {
	ID      string       `json:"id"`
	Object  string       `json:"object"`
	Created int64        `json:"created"`
	Model   string       `json:"model"`
	Choices []QwenChoice `json:"choices"`
	Usage   QwenUsage    `json:"usage"`
}

// QwenChoice 选择结构
type QwenChoice struct {
	Index        int         `json:"index"`
	Message      QwenMessage `json:"message"`
	Delta        QwenMessage `json:"delta,omitempty"`
	FinishReason string      `json:"finish_reason"`
}

// QwenUsage 使用统计
type QwenUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// QwenEmbeddingRequest 嵌入请求结构
type QwenEmbeddingRequest struct {
	Model string      `json:"model"`
	Input interface{} `json:"input"`
}

// QwenEmbeddingResponse 嵌入响应结构
type QwenEmbeddingResponse struct {
	Object string          `json:"object"`
	Data   []QwenEmbedding `json:"data"`
	Model  string          `json:"model"`
	Usage  QwenUsage       `json:"usage"`
}

// QwenEmbedding 嵌入数据
type QwenEmbedding struct {
	Object    string    `json:"object"`
	Index     int       `json:"index"`
	Embedding []float32 `json:"embedding"`
}

// ExtractImageFeatures 提取图片特征向量
func (s *QwenService) ExtractImageFeatures(ctx context.Context, imagePath string) ([]float32, error) {
	// 读取图片文件并转换为base64
	imageData, err := s.imageToBase64(imagePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read image: %w", err)
	}

	// 使用多模态嵌入模型直接获取图片向量
	embedding, err := s.getMultimodalEmbedding(ctx, imageData)
	if err != nil {
		return nil, fmt.Errorf("failed to get multimodal embedding: %w", err)
	}

	return embedding, nil
}

// GetCombinedTextEmbedding 获取组合文本元数据的嵌入向量
func (s *QwenService) GetCombinedTextEmbedding(ctx context.Context, displayName, description string, tags []string, userNotes string) ([]float32, string, error) {
	// 组合所有文本信息
	var textParts []string

	// 添加显示名称(最高权重)
	if displayName != "" {
		textParts = append(textParts, displayName)
	}

	// 添加标签(中等权重)
	if len(tags) > 0 {
		for _, tag := range tags {
			if strings.TrimSpace(tag) != "" {
				textParts = append(textParts, strings.TrimSpace(tag))
			}
		}
	}

	// 添加描述(中等权重)
	if description != "" {
		textParts = append(textParts, description)
	}

	// 添加用户备注(较低权重)
	if userNotes != "" {
		textParts = append(textParts, userNotes)
	}

	// 如果没有任何文本内容，返回错误
	if len(textParts) == 0 {
		return nil, "", fmt.Errorf("no text content available for embedding")
	}

	// 组合文本内容 - 使用空格分隔，保持可读性
	combinedText := strings.Join(textParts, " ")

	// 限制文本长度以符合API限制
	if len(combinedText) > 2000 {
		combinedText = combinedText[:2000]
	}

	// 生成文本嵌入向量
	embedding, err := s.GetTextEmbedding(ctx, combinedText)
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate text embedding: %w", err)
	}

	return embedding, combinedText, nil
}

// GetTextEmbedding 获取文本嵌入向量
func (s *QwenService) GetTextEmbedding(ctx context.Context, text string) ([]float32, error) {
	reqBody := QwenEmbeddingRequest{
		Model: s.config.EmbeddingModelName,
		Input: text,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", s.baseURL+"/embeddings", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.apiKey)

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
	}

	var embResp QwenEmbeddingResponse
	if err := json.NewDecoder(resp.Body).Decode(&embResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if len(embResp.Data) == 0 {
		return nil, fmt.Errorf("no embedding data returned")
	}

	embedding := embResp.Data[0].Embedding

	// 确保向量维度为512（如果需要的话进行调整）
	result := make([]float32, 512)
	for i := 0; i < 512; i++ {
		if i < len(embedding) {
			result[i] = embedding[i]
		} else {
			result[i] = 0.0
		}
	}

	return result, nil
}

// GenerateImageDescription 生成图片描述
func (s *QwenService) GenerateImageDescription(ctx context.Context, imagePath string) (string, error) {
	// 检查图片文件是否存在
	if _, err := os.Stat(imagePath); os.IsNotExist(err) {
		return "", fmt.Errorf("image file does not exist: %s", imagePath)
	}

	imageData, err := s.imageToBase64(imagePath)
	if err != nil {
		return "", fmt.Errorf("failed to read image: %w", err)
	}

	// 检测图片文件类型
	imageType := "image/jpeg" // 默认
	if strings.HasSuffix(strings.ToLower(imagePath), ".png") {
		imageType = "image/png"
	} else if strings.HasSuffix(strings.ToLower(imagePath), ".gif") {
		imageType = "image/gif"
	} else if strings.HasSuffix(strings.ToLower(imagePath), ".webp") {
		imageType = "image/webp"
	}

	// 使用视觉模型进行图片描述 - 修正的API调用
	messages := []QwenMessage{
		{
			Role: "user",
			Content: []interface{}{
				QwenTextContent{
					Type: "text",
					Text: "请详细描述这张图片的内容，包括场景、人物、物体、色彩等重要特征。请用中文回答。",
				},
				QwenImageContent{
					Type: "image_url",
					ImageURL: QwenImageURL{
						URL: fmt.Sprintf("data:%s;base64,%s", imageType, imageData),
					},
				},
			},
		},
	}

	// 使用支持视觉的模型 - 改进的模型选择逻辑
	visionModel := s.getVisionModel()

	reqBody := QwenChatRequest{
		Model:     visionModel,
		Messages:  messages,
		Stream:    false,
		MaxTokens: 1000,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	// 打印请求信息用于调试
	fmt.Printf("Vision API Request - Model: %s, ImageType: %s, ImageSize: %d bytes\n",
		visionModel, imageType, len(imageData))

	req, err := http.NewRequestWithContext(ctx, "POST", s.baseURL+"/chat/completions", bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.apiKey)

	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("Vision API Error Response: %s\n", string(body))
		return "", fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
	}

	var chatResp QwenChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&chatResp); err != nil {
		return "", fmt.Errorf("failed to decode response: %w", err)
	}

	if len(chatResp.Choices) == 0 {
		return "", fmt.Errorf("no response choices returned")
	}

	// 提取文本内容
	content := chatResp.Choices[0].Message.Content
	if contentStr, ok := content.(string); ok {
		fmt.Printf("Vision API Success - Generated description length: %d\n", len(contentStr))
		return contentStr, nil
	}

	// 尝试从复杂内容结构中提取文本
	if contentSlice, ok := content.([]interface{}); ok {
		for _, item := range contentSlice {
			if itemMap, ok := item.(map[string]interface{}); ok {
				if itemType, exists := itemMap["type"]; exists && itemType == "text" {
					if text, exists := itemMap["text"]; exists {
						if textStr, ok := text.(string); ok {
							return textStr, nil
						}
					}
				}
			}
		}
	}

	return "", fmt.Errorf("invalid response content format: %T", content)
}

// Chat 聊天对话
func (s *QwenService) Chat(ctx context.Context, message string, systemPrompt string) (string, error) {
	messages := []QwenMessage{
		{
			Role:    "system",
			Content: systemPrompt,
		},
		{
			Role:    "user",
			Content: message,
		},
	}

	reqBody := QwenChatRequest{
		Model:     s.config.AIModelName,
		Messages:  messages,
		Stream:    false,
		MaxTokens: 2000,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", s.baseURL+"/chat/completions", bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.apiKey)

	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
	}

	var chatResp QwenChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&chatResp); err != nil {
		return "", fmt.Errorf("failed to decode response: %w", err)
	}

	if len(chatResp.Choices) == 0 {
		return "", fmt.Errorf("no response choices returned")
	}

	// 提取文本内容
	content := chatResp.Choices[0].Message.Content
	if contentStr, ok := content.(string); ok {
		return contentStr, nil
	}

	return "", fmt.Errorf("invalid response content format")
}

// ChatStream 流式聊天对话
func (s *QwenService) ChatStream(ctx context.Context, message string, systemPrompt string, callback func(string)) error {
	messages := []QwenMessage{
		{
			Role:    "system",
			Content: systemPrompt,
		},
		{
			Role:    "user",
			Content: message,
		},
	}

	reqBody := QwenChatRequest{
		Model:     s.config.AIModelName,
		Messages:  messages,
		Stream:    true,
		MaxTokens: 2000,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", s.baseURL+"/chat/completions", bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.apiKey)
	req.Header.Set("Accept", "text/event-stream")

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
	}

	// 处理流式响应
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			var line []byte
			line, err = readLine(resp.Body)
			if err != nil {
				if err == io.EOF {
					break
				}
				return fmt.Errorf("failed to read stream: %w", err)
			}

			lineStr := string(line)
			if !strings.HasPrefix(lineStr, "data: ") {
				continue
			}

			data := strings.TrimPrefix(lineStr, "data: ")
			if strings.TrimSpace(data) == "[DONE]" {
				break
			}

			var streamResp QwenChatResponse
			if err := json.Unmarshal([]byte(data), &streamResp); err != nil {
				continue
			}

			if len(streamResp.Choices) > 0 && streamResp.Choices[0].Delta.Content != nil {
				if content, ok := streamResp.Choices[0].Delta.Content.(string); ok {
					callback(content)
				}
			}
		}
	}

	return nil
}

// getMultimodalEmbedding 获取多模态嵌入向量
func (s *QwenService) getMultimodalEmbedding(ctx context.Context, imageData string) ([]float32, error) {
	reqBody := QwenEmbeddingRequest{
		Model: s.config.MultimodalEmbeddingModel,
		Input: map[string]interface{}{
			"image": "data:image/jpeg;base64," + imageData,
		},
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", s.baseURL+"/embeddings", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.apiKey)

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
	}

	var embResp QwenEmbeddingResponse
	if err := json.NewDecoder(resp.Body).Decode(&embResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if len(embResp.Data) == 0 {
		return nil, fmt.Errorf("no embedding data returned")
	}

	embedding := embResp.Data[0].Embedding

	// 确保向量维度为512
	result := make([]float32, 512)
	for i := 0; i < 512; i++ {
		if i < len(embedding) {
			result[i] = embedding[i]
		} else {
			result[i] = 0.0
		}
	}

	return result, nil
}

// getVisionModel 获取适合的视觉模型
func (s *QwenService) getVisionModel() string {
	// 检查配置的模型是否支持视觉
	configuredModel := s.config.AIModelName

	// 已知支持视觉的模型列表
	visionModels := []string{
		"qwen-vl-max",
		"qwen-vl-plus",
		"qwen-vl-chat",
		"qwen-max",  // 新版本支持视觉
		"qwen-plus", // 新版本支持视觉
	}

	// 检查配置的模型是否在支持列表中
	for _, model := range visionModels {
		if configuredModel == model {
			return configuredModel
		}
	}

	// 如果配置的模型不支持视觉，使用默认的视觉模型
	return "qwen-vl-max"
}

// imageToBase64 将图片文件转换为base64编码
func (s *QwenService) imageToBase64(imagePath string) (string, error) {
	// 检查文件是否存在
	fileInfo, err := os.Stat(imagePath)
	if err != nil {
		return "", fmt.Errorf("image file not found: %w", err)
	}

	// 检查文件大小(限制为10MB)
	if fileInfo.Size() > 10*1024*1024 {
		return "", fmt.Errorf("image file too large: %d bytes (max 10MB)", fileInfo.Size())
	}

	// 检查文件扩展名
	validExtensions := []string{".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp"}
	extension := strings.ToLower(filepath.Ext(imagePath))
	isValidExt := false
	for _, validExt := range validExtensions {
		if extension == validExt {
			isValidExt = true
			break
		}
	}
	if !isValidExt {
		return "", fmt.Errorf("unsupported image format: %s (supported: %v)", extension, validExtensions)
	}

	imageBytes, err := os.ReadFile(imagePath)
	if err != nil {
		return "", fmt.Errorf("failed to read image file: %w", err)
	}

	// 检查文件的魔数字来验证格式
	if len(imageBytes) < 8 {
		return "", fmt.Errorf("image file too small or corrupted")
	}

	// 简单的格式验证
	header := imageBytes[:8]
	if !(bytes.HasPrefix(header, []byte{0xFF, 0xD8}) || // JPEG
		bytes.HasPrefix(header, []byte{0x89, 0x50, 0x4E, 0x47}) || // PNG
		bytes.HasPrefix(header, []byte{0x47, 0x49, 0x46}) || // GIF
		bytes.HasPrefix(header, []byte{0x52, 0x49, 0x46, 0x46})) { // WebP (RIFF)
		fmt.Printf("Warning: Image format validation failed for %s, but continuing...\n", imagePath)
	}

	encoded := base64.StdEncoding.EncodeToString(imageBytes)
	fmt.Printf("Successfully encoded image: %s (size: %d bytes, base64 length: %d)\n",
		imagePath, len(imageBytes), len(encoded))
	return encoded, nil
}

// readLine 读取一行数据
func readLine(r io.Reader) ([]byte, error) {
	var line []byte
	buf := make([]byte, 1)
	for {
		n, err := r.Read(buf)
		if err != nil {
			return line, err
		}
		if n == 0 {
			continue
		}
		if buf[0] == '\n' {
			break
		}
		line = append(line, buf[0])
	}
	return line, nil
}
