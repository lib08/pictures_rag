package ai

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"pictures_rag/internal/models"
	"strings"
)

// ImageProcessor 图片处理器
type ImageProcessor struct {
	aiService AIService
}

// NewImageProcessor 创建新的图片处理器
func NewImageProcessor(aiService AIService) *ImageProcessor {
	return &ImageProcessor{
		aiService: aiService,
	}
}

// ProcessImageForMultimodalRAG 为多模态RAG系统处理图片 - 支持文本向量和图片向量
func (p *ImageProcessor) ProcessImageForMultimodalRAG(imagePath string, imageRecord *models.ImageRecord) ([]float32, []float32, string, error) {
	// 1. 生成图片描述(如果没有或需要更新)
	description := imageRecord.Description
	if description == "" {
		desc, err := p.aiService.GenerateImageDescription(context.Background(), imagePath)
		if err != nil {
			// 如果AI服务不可用，使用基于文件名的描述
			description = generateFallbackDescription(imagePath)
		} else {
			description = desc
		}
	}

	// 2. 生成文本元数据向量
	textVector, textContent, err := p.generateTextVector(imageRecord, description)
	if err != nil {
		return nil, nil, description, fmt.Errorf("failed to generate text vector: %w", err)
	}

	// 3. 生成图片多模态向量
	imageVector, err := p.aiService.ExtractImageFeatures(context.Background(), imagePath)
	if err != nil {
		// 如果图片特征提取失败，使用文本向量作为后备
		imageVector = textVector
		fmt.Printf("Warning: failed to extract image features for %s, using text vector as fallback: %v\n", imagePath, err)
	}

	// 4. 更新图片记录中的向量和文本内容
	imageRecord.TextVector = textVector
	imageRecord.ImageVector = imageVector
	imageRecord.TextContent = textContent
	imageRecord.Description = description

	return textVector, imageVector, description, nil
}

// generateTextVector 生成文本元数据向量
func (p *ImageProcessor) generateTextVector(imageRecord *models.ImageRecord, description string) ([]float32, string, error) {
	// 使用QwenService的GetCombinedTextEmbedding方法
	if qwenService, ok := p.aiService.(*QwenService); ok {
		return qwenService.GetCombinedTextEmbedding(
			context.Background(),
			imageRecord.DisplayName,
			description,
			imageRecord.Tags,
			imageRecord.UserNotes,
		)
	}

	// 后备方案: 手动组合文本并使用普通文本嵌入
	combinedText := fmt.Sprintf("%s %s %s %s",
		imageRecord.DisplayName,
		description,
		strings.Join(imageRecord.Tags, " "),
		imageRecord.UserNotes)

	if len(combinedText) > 2000 {
		combinedText = combinedText[:2000]
	}

	embedding, err := p.aiService.GetTextEmbedding(context.Background(), combinedText)
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate text embedding: %w", err)
	}

	return embedding, combinedText, nil
}

// ProcessImageForRAG 为RAG系统处理图片
func (p *ImageProcessor) ProcessImageForRAG(imagePath string) ([]float32, string, error) {
	// 生成图片描述
	description, err := p.aiService.GenerateImageDescription(context.Background(), imagePath)
	if err != nil {
		// 如果AI服务不可用，使用基于文件名的描述
		description = generateFallbackDescription(imagePath)
	}

	// 提取图片特征向量
	vector, err := p.aiService.ExtractImageFeatures(context.Background(), imagePath)
	if err != nil {
		// 如果特征提取失败，生成一个基于描述的向量
		vector, err = p.aiService.GetTextEmbedding(context.Background(), description)
		if err != nil {
			return nil, "", fmt.Errorf("failed to generate fallback vector: %w", err)
		}
	}

	return vector, description, nil
}

// ImageToBase64 将图片文件转换为base64编码
func ImageToBase64(imagePath string) (string, error) {
	imageBytes, err := os.ReadFile(imagePath)
	if err != nil {
		return "", fmt.Errorf("failed to read image file: %w", err)
	}

	encoded := base64.StdEncoding.EncodeToString(imageBytes)
	return encoded, nil
}

// generateFallbackDescription 生成后备描述（基于文件名）
func generateFallbackDescription(imagePath string) string {
	// 从文件路径提取文件名
	fileName := filepath.Base(imagePath)
	// 移除扩展名
	nameWithoutExt := strings.TrimSuffix(fileName, filepath.Ext(fileName))
	// 清理文件名
	description := strings.ReplaceAll(nameWithoutExt, "_", " ")
	description = strings.ReplaceAll(description, "-", " ")

	return fmt.Sprintf("图片文件: %s", description)
}
