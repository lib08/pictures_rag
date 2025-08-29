package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"pictures_rag/internal/config"
)

// AIService AI服务接口
type AIService interface {
	// ExtractImageFeatures 提取图片特征向量
	ExtractImageFeatures(ctx context.Context, imagePath string) ([]float32, error)

	// GetTextEmbedding 获取文本嵌入向量
	GetTextEmbedding(ctx context.Context, text string) ([]float32, error)

	// GenerateImageDescription 生成图片描述
	GenerateImageDescription(ctx context.Context, imagePath string) (string, error)

	// Chat 聊天对话
	Chat(ctx context.Context, message string, systemPrompt string) (string, error)

	// ChatStream 流式聊天对话
	ChatStream(ctx context.Context, message string, systemPrompt string, callback func(string)) error
}

// OllamaService Ollama AI服务实现
type OllamaService struct {
	config  *config.Config
	baseURL string
	client  *http.Client
}

// NewOllamaService 创建新的Ollama服务
func NewOllamaService(cfg *config.Config) *OllamaService {
	return &OllamaService{
		config:  cfg,
		baseURL: cfg.AIModelURL,
		client:  &http.Client{Timeout: 0}, // 流式响应不设置超时
	}
}

// OllamaRequest Ollama请求结构
type OllamaRequest struct {
	Model   string                 `json:"model"`
	Prompt  string                 `json:"prompt,omitempty"`
	Images  []string               `json:"images,omitempty"`
	Stream  bool                   `json:"stream,omitempty"`
	System  string                 `json:"system,omitempty"`
	Format  string                 `json:"format,omitempty"`
	Options map[string]interface{} `json:"options,omitempty"`
}

// OllamaResponse Ollama响应结构
type OllamaResponse struct {
	Model              string `json:"model"`
	Response           string `json:"response"`
	Done               bool   `json:"done"`
	Context            []int  `json:"context,omitempty"`
	TotalDuration      int64  `json:"total_duration,omitempty"`
	LoadDuration       int64  `json:"load_duration,omitempty"`
	PromptEvalCount    int    `json:"prompt_eval_count,omitempty"`
	PromptEvalDuration int64  `json:"prompt_eval_duration,omitempty"`
	EvalCount          int    `json:"eval_count,omitempty"`
	EvalDuration       int64  `json:"eval_duration,omitempty"`
}

// EmbeddingRequest 嵌入向量请求结构
type EmbeddingRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
}

// EmbeddingResponse 嵌入向量响应结构
type EmbeddingResponse struct {
	Embedding []float32 `json:"embedding"`
}

// ExtractImageFeatures 提取图片特征向量
func (s *OllamaService) ExtractImageFeatures(ctx context.Context, imagePath string) ([]float32, error) {
	// 读取图片文件并转换为base64
	imageData, err := s.imageToBase64(imagePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read image: %w", err)
	}

	// 使用LLaVA模型生成图片描述
	description, err := s.generateImageDescriptionInternal(ctx, imageData)
	if err != nil {
		return nil, fmt.Errorf("failed to generate image description: %w", err)
	}

	// 将描述转换为嵌入向量
	embedding, err := s.GetTextEmbedding(ctx, description)
	if err != nil {
		return nil, fmt.Errorf("failed to get text embedding: %w", err)
	}

	return embedding, nil
}

// GetTextEmbedding 获取文本嵌入向量
func (s *OllamaService) GetTextEmbedding(ctx context.Context, text string) ([]float32, error) {
	reqBody := EmbeddingRequest{
		Model:  s.config.EmbeddingModelName,
		Prompt: text,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", s.baseURL+"/api/embeddings", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
	}

	var embResp EmbeddingResponse
	if err := json.NewDecoder(resp.Body).Decode(&embResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	// 确保向量维度为512
	if len(embResp.Embedding) == 0 {
		return nil, fmt.Errorf("empty embedding returned")
	}

	// 如果维度不是512，进行填充或截断
	result := make([]float32, 512)
	for i := 0; i < 512; i++ {
		if i < len(embResp.Embedding) {
			result[i] = embResp.Embedding[i]
		} else {
			result[i] = 0.0
		}
	}

	return result, nil
}

// GenerateImageDescription 生成图片描述
func (s *OllamaService) GenerateImageDescription(ctx context.Context, imagePath string) (string, error) {
	imageData, err := s.imageToBase64(imagePath)
	if err != nil {
		return "", fmt.Errorf("failed to read image: %w", err)
	}

	return s.generateImageDescriptionInternal(ctx, imageData)
}

// Chat 聊天对话
func (s *OllamaService) Chat(ctx context.Context, message string, systemPrompt string) (string, error) {
	reqBody := OllamaRequest{
		Model:  s.config.AIModelName,
		Prompt: message,
		System: systemPrompt,
		Stream: false,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", s.baseURL+"/api/generate", bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
	}

	var ollResp OllamaResponse
	if err := json.NewDecoder(resp.Body).Decode(&ollResp); err != nil {
		return "", fmt.Errorf("failed to decode response: %w", err)
	}

	return ollResp.Response, nil
}

// ChatStream 流式聊天对话
func (s *OllamaService) ChatStream(ctx context.Context, message string, systemPrompt string, callback func(string)) error {
	reqBody := OllamaRequest{
		Model:  s.config.AIModelName,
		Prompt: message,
		System: systemPrompt,
		Stream: true,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", s.baseURL+"/api/generate", bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
	}

	decoder := json.NewDecoder(resp.Body)
	for {
		var ollResp OllamaResponse
		if err := decoder.Decode(&ollResp); err != nil {
			if err == io.EOF {
				break
			}
			return fmt.Errorf("failed to decode stream response: %w", err)
		}

		callback(ollResp.Response)

		if ollResp.Done {
			break
		}
	}

	return nil
}

// imageToBase64 将图片文件转换为base64编码
func (s *OllamaService) imageToBase64(imagePath string) (string, error) {
	return ImageToBase64(imagePath)
}

// generateImageDescriptionInternal 内部图片描述生成方法
func (s *OllamaService) generateImageDescriptionInternal(ctx context.Context, imageData string) (string, error) {
	reqBody := OllamaRequest{
		Model:  "llava", // 使用LLaVA模型进行图片理解
		Prompt: "请详细描述这张图片的内容，包括场景、人物、物体、色彩等重要特征。",
		Images: []string{imageData},
		Stream: false,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", s.baseURL+"/api/generate", bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
	}

	var ollResp OllamaResponse
	if err := json.NewDecoder(resp.Body).Decode(&ollResp); err != nil {
		return "", fmt.Errorf("failed to decode response: %w", err)
	}

	return ollResp.Response, nil
}
