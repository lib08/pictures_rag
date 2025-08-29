package storage

import (
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"pictures_rag/internal/config"
	"pictures_rag/internal/models"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ImageStorage 图片存储服务
type ImageStorage struct {
	config   *config.Config
	metaFile string // 元数据文件路径
}

// NewImageStorage 创建新的图片存储服务
func NewImageStorage(cfg *config.Config) *ImageStorage {
	storage := &ImageStorage{
		config:   cfg,
		metaFile: filepath.Join(cfg.ImageStoragePath, "metadata.json"),
	}

	// 确保存储目录存在
	os.MkdirAll(cfg.ImageStoragePath, 0755)

	return storage
}

// SaveImage 保存图片文件（向后兼容方法）
func (is *ImageStorage) SaveImage(fileHeader *multipart.FileHeader) (*models.ImageRecord, error) {
	// 使用默认参数
	uploadReq := &models.ImageUploadRequest{
		DisplayName: "", // 使用原始文件名
		Tags:        []string{},
		UserNotes:   "",
		AutoTags:    false,
		AutoDesc:    true, // 默认启用自动描述
	}
	return is.SaveImageWithMetadata(fileHeader, uploadReq)
}

// SaveImageWithMetadata 保存图片文件并设置自定义元数据
func (is *ImageStorage) SaveImageWithMetadata(fileHeader *multipart.FileHeader, uploadReq *models.ImageUploadRequest) (*models.ImageRecord, error) {
	// 检查文件大小
	if fileHeader.Size > is.config.MaxUploadSize {
		return nil, fmt.Errorf("file size %d exceeds maximum allowed size %d", fileHeader.Size, is.config.MaxUploadSize)
	}

	// 检查文件类型
	mimeType := fileHeader.Header.Get("Content-Type")
	if !is.isValidImageType(mimeType) {
		return nil, fmt.Errorf("unsupported file type: %s", mimeType)
	}

	// 打开上传文件
	file, err := fileHeader.Open()
	if err != nil {
		return nil, fmt.Errorf("failed to open uploaded file: %w", err)
	}
	defer file.Close()

	// 生成唯一ID和文件名
	imageID := uuid.New().String()
	ext := filepath.Ext(fileHeader.Filename)
	if ext == "" {
		ext = is.getExtensionFromMimeType(mimeType)
	}

	// 使用自定义显示名称或原始文件名
	displayName := uploadReq.DisplayName
	if displayName == "" {
		displayName = strings.TrimSuffix(fileHeader.Filename, ext)
	}

	fileName := fmt.Sprintf("%s%s", imageID, ext)
	filePath := filepath.Join(is.config.ImageStoragePath, fileName)

	// 保存文件
	destFile, err := os.Create(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to create destination file: %w", err)
	}
	defer destFile.Close()

	// 复制文件内容
	_, err = io.Copy(destFile, file)
	if err != nil {
		return nil, fmt.Errorf("failed to save file: %w", err)
	}

	// 获取图片尺寸
	width, height, err := is.getImageDimensions(filePath)
	if err != nil {
		// 记录警告但不阻止保存
		width, height = 0, 0
	}

	// 创建图片记录
	record := &models.ImageRecord{
		ID:           imageID,
		DisplayName:  displayName,
		OriginalName: fileHeader.Filename,
		FileName:     fileName,
		FilePath:     filePath,
		FileSize:     fileHeader.Size,
		MimeType:     mimeType,
		Width:        width,
		Height:       height,
		Tags:         uploadReq.Tags,
		Description:  "", // Will be set by AI if enabled
		UserNotes:    uploadReq.UserNotes,
		UploadTime:   time.Now(),
	}

	// 保存元数据
	if err := is.saveMetadata(record); err != nil {
		// 删除已保存的文件
		os.Remove(filePath)
		return nil, fmt.Errorf("failed to save metadata: %w", err)
	}

	return record, nil
}

// GetImage 获取图片记录
func (is *ImageStorage) GetImage(imageID string) (*models.ImageRecord, error) {
	records, err := is.loadAllMetadata()
	if err != nil {
		return nil, err
	}

	for _, record := range records {
		if record.ID == imageID {
			return &record, nil
		}
	}

	return nil, fmt.Errorf("image not found: %s", imageID)
}

// ListImages 列出所有图片
func (is *ImageStorage) ListImages() ([]models.ImageRecord, error) {
	return is.loadAllMetadata()
}

// DeleteImage 删除图片
func (is *ImageStorage) DeleteImage(imageID string) error {
	record, err := is.GetImage(imageID)
	if err != nil {
		return err
	}

	// 删除文件
	if err := os.Remove(record.FilePath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to delete image file: %w", err)
	}

	// 删除元数据
	return is.removeMetadata(imageID)
}

// UpdateImageMetadata 更新图片元数据
func (is *ImageStorage) UpdateImageMetadata(imageID string, tags []string, description string) error {
	return is.UpdateImageMetadataEnhanced(imageID, tags, description, "", "")
}

// UpdateImageMetadataEnhanced 更新图片元数据（包含新字段）
func (is *ImageStorage) UpdateImageMetadataEnhanced(imageID string, tags []string, description string, displayName string, userNotes string) error {
	records, err := is.loadAllMetadata()
	if err != nil {
		return err
	}

	for i, record := range records {
		if record.ID == imageID {
			records[i].Tags = tags
			records[i].Description = description
			if displayName != "" {
				records[i].DisplayName = displayName
			}
			if userNotes != "" {
				records[i].UserNotes = userNotes
			}
			return is.saveAllMetadata(records)
		}
	}

	return fmt.Errorf("image not found: %s", imageID)
}

// isValidImageType 检查是否为有效的图片类型
func (is *ImageStorage) isValidImageType(mimeType string) bool {
	validTypes := []string{
		"image/jpeg",
		"image/jpg",
		"image/png",
		"image/gif",
		"image/webp",
	}

	for _, validType := range validTypes {
		if mimeType == validType {
			return true
		}
	}
	return false
}

// getExtensionFromMimeType 根据MIME类型获取文件扩展名
func (is *ImageStorage) getExtensionFromMimeType(mimeType string) string {
	switch mimeType {
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	default:
		return ".jpg"
	}
}

// getImageDimensions 获取图片尺寸
func (is *ImageStorage) getImageDimensions(filePath string) (int, int, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return 0, 0, err
	}
	defer file.Close()

	config, _, err := image.DecodeConfig(file)
	if err != nil {
		return 0, 0, err
	}

	return config.Width, config.Height, nil
}

// generateDescription 生成图片描述
func (is *ImageStorage) generateDescription(originalName string) string {
	// 移除扩展名
	name := strings.TrimSuffix(originalName, filepath.Ext(originalName))
	// 简单清理文件名作为初始描述
	description := strings.ReplaceAll(name, "_", " ")
	description = strings.ReplaceAll(description, "-", " ")
	return description
}

// saveMetadata 保存单个图片元数据
func (is *ImageStorage) saveMetadata(record *models.ImageRecord) error {
	records, err := is.loadAllMetadata()
	if err != nil && !os.IsNotExist(err) {
		return err
	}

	// 添加新记录
	records = append(records, *record)

	return is.saveAllMetadata(records)
}

// removeMetadata 删除图片元数据
func (is *ImageStorage) removeMetadata(imageID string) error {
	records, err := is.loadAllMetadata()
	if err != nil {
		return err
	}

	// 过滤掉要删除的记录
	filteredRecords := make([]models.ImageRecord, 0)
	for _, record := range records {
		if record.ID != imageID {
			filteredRecords = append(filteredRecords, record)
		}
	}

	return is.saveAllMetadata(filteredRecords)
}

// loadAllMetadata 加载所有图片元数据
func (is *ImageStorage) loadAllMetadata() ([]models.ImageRecord, error) {
	file, err := os.Open(is.metaFile)
	if err != nil {
		if os.IsNotExist(err) {
			return []models.ImageRecord{}, nil
		}
		return nil, err
	}
	defer file.Close()

	var records []models.ImageRecord
	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&records); err != nil {
		return nil, fmt.Errorf("failed to decode metadata: %w", err)
	}

	return records, nil
}

// saveAllMetadata 保存所有图片元数据
func (is *ImageStorage) saveAllMetadata(records []models.ImageRecord) error {
	file, err := os.Create(is.metaFile)
	if err != nil {
		return fmt.Errorf("failed to create metadata file: %w", err)
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(records); err != nil {
		return fmt.Errorf("failed to encode metadata: %w", err)
	}

	return nil
}
