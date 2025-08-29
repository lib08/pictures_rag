package server

import (
	"fmt"
	"net/http"
	"path/filepath"
	"pictures_rag/internal/ai"
	"pictures_rag/internal/models"
	"pictures_rag/internal/storage"
	"strings"

	"github.com/gin-gonic/gin"
)

// ImageHandler 图片处理器
type ImageHandler struct {
	imageStorage   *storage.ImageStorage
	vectorDB       *storage.VectorDB
	imageProcessor *ai.ImageProcessor
}

// NewImageHandler 创建新的图片处理器
func NewImageHandler(imageStorage *storage.ImageStorage, vectorDB *storage.VectorDB, aiService ai.AIService) *ImageHandler {
	var processor *ai.ImageProcessor
	if aiService != nil {
		processor = ai.NewImageProcessor(aiService)
	}

	return &ImageHandler{
		imageStorage:   imageStorage,
		vectorDB:       vectorDB,
		imageProcessor: processor,
	}
}

// UploadImages 处理图片上传
func (h *ImageHandler) UploadImages(c *gin.Context) {
	// 获取上传请求参数
	var uploadReq models.ImageUploadRequest
	if err := c.ShouldBind(&uploadReq); err != nil {
		// 如果解析失败，使用默认值
		uploadReq = models.ImageUploadRequest{
			DisplayName: c.PostForm("display_name"),
			UserNotes:   c.PostForm("user_notes"),
			AutoTags:    c.PostForm("auto_tags") == "true",
			AutoDesc:    c.PostForm("auto_desc") != "false", // 默认为true
		}
		// 解析标签（逗号分隔）
		tagsStr := c.PostForm("tags")
		if tagsStr != "" {
			uploadReq.Tags = strings.Split(tagsStr, ",")
			// 清理标签
			for i, tag := range uploadReq.Tags {
				uploadReq.Tags[i] = strings.TrimSpace(tag)
			}
		}
	}
	// 获取上传的文件
	form, err := c.MultipartForm()
	if err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "Invalid form data",
			Message: err.Error(),
		})
		return
	}

	files := form.File["images"]
	if len(files) == 0 {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "No files uploaded",
			Message: "Please select at least one image file",
		})
		return
	}

	var successImages []models.ImageRecord
	var errors []string

	// 处理每个上传的文件
	for i, fileHeader := range files {
		// 为每个文件创建独立的上传请求
		fileUploadReq := uploadReq
		// 如果没有指定显示名称，使用文件名
		if fileUploadReq.DisplayName == "" {
			fileUploadReq.DisplayName = strings.TrimSuffix(fileHeader.Filename, filepath.Ext(fileHeader.Filename))
		} else if len(files) > 1 {
			// 多文件上传时，在显示名称后加上索引
			fileUploadReq.DisplayName = fmt.Sprintf("%s_%d", uploadReq.DisplayName, i+1)
		}

		// 保存图片并带上元数据
		imageRecord, err := h.imageStorage.SaveImageWithMetadata(fileHeader, &fileUploadReq)
		if err != nil {
			errors = append(errors, fmt.Sprintf("Failed to save %s: %v", fileHeader.Filename, err))
			continue
		}

		// 如果有AI服务和向量数据库，提取特征并存储
		if h.imageProcessor != nil && h.vectorDB != nil {
			// 使用新的多模态处理方法
			textVector, imageVector, description, err := h.imageProcessor.ProcessImageForMultimodalRAG(imageRecord.FilePath, imageRecord)
			if err != nil {
				// 记录错误但不阻止上传
				fmt.Printf("Warning: failed to process image %s for multimodal RAG: %v\n", imageRecord.ID, err)
			} else {
				// 更新图片描述
				if description != "" && description != imageRecord.Description {
					imageRecord.Description = description
					h.imageStorage.UpdateImageMetadata(imageRecord.ID, imageRecord.Tags, description)
				}

				// 存储多模态向量到Milvus
				vectorID, err := h.vectorDB.InsertMultimodalVector(
					c.Request.Context(),
					imageRecord,
					textVector,
					imageVector,
					imageRecord.TextContent,
				)
				if err != nil {
					fmt.Printf("Warning: failed to store multimodal vectors for image %s: %v\n", imageRecord.ID, err)
				} else {
					imageRecord.VectorID = vectorID
					fmt.Printf("Successfully stored multimodal vectors for image: %s (text_dim=%d, image_dim=%d)\n",
						imageRecord.ID, len(textVector), len(imageVector))
				}
			}
		}

		successImages = append(successImages, *imageRecord)
	}

	// 准备响应
	response := map[string]interface{}{
		"success": len(successImages) > 0,
		"message": fmt.Sprintf("Successfully uploaded %d out of %d files", len(successImages), len(files)),
		"images":  successImages,
	}

	if len(errors) > 0 {
		response["errors"] = errors
	}

	status := http.StatusOK
	if len(successImages) == 0 {
		status = http.StatusBadRequest
	}

	c.JSON(status, response)
}

// ListImages 获取图片列表
func (h *ImageHandler) ListImages(c *gin.Context) {
	images, err := h.imageStorage.ListImages()
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:   "Failed to load images",
			Message: err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, map[string]interface{}{
		"images": images,
		"total":  len(images),
	})
}

// GetImage 获取单个图片信息
func (h *ImageHandler) GetImage(c *gin.Context) {
	imageID := c.Param("id")

	image, err := h.imageStorage.GetImage(imageID)
	if err != nil {
		c.JSON(http.StatusNotFound, models.ErrorResponse{
			Error:   "Image not found",
			Message: err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, image)
}

// DeleteImage 删除图片
func (h *ImageHandler) DeleteImage(c *gin.Context) {
	imageID := c.Param("id")

	// 从向量数据库删除
	if h.vectorDB != nil {
		if err := h.vectorDB.DeleteVector(c.Request.Context(), imageID); err != nil {
			// 记录错误但继续删除文件
			fmt.Printf("Warning: failed to delete vector for image %s: %v\n", imageID, err)
		}
	}

	// 从文件存储删除
	if err := h.imageStorage.DeleteImage(imageID); err != nil {
		c.JSON(http.StatusNotFound, models.ErrorResponse{
			Error:   "Failed to delete image",
			Message: err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, map[string]string{
		"message": "Image deleted successfully",
	})
}

// UpdateImageMetadata 更新图片元数据
func (h *ImageHandler) UpdateImageMetadata(c *gin.Context) {
	imageID := c.Param("id")

	var req struct {
		Tags        []string `json:"tags"`
		Description string   `json:"description"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "Invalid request body",
			Message: err.Error(),
		})
		return
	}

	if err := h.imageStorage.UpdateImageMetadata(imageID, req.Tags, req.Description); err != nil {
		c.JSON(http.StatusNotFound, models.ErrorResponse{
			Error:   "Failed to update image metadata",
			Message: err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, map[string]string{
		"message": "Image metadata updated successfully",
	})
}
