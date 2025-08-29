package server

import (
	"net/http"
	"pictures_rag/internal/ai"
	"pictures_rag/internal/models"

	"github.com/gin-gonic/gin"
)

// SearchHandler 搜索处理器
type SearchHandler struct {
	ragService *ai.RAGService
}

// NewSearchHandler 创建新的搜索处理器
func NewSearchHandler(ragService *ai.RAGService) *SearchHandler {
	return &SearchHandler{
		ragService: ragService,
	}
}

// SearchImages 搜索图片API
func (h *SearchHandler) SearchImages(c *gin.Context) {
	var req models.SearchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "Invalid request body",
			Message: err.Error(),
		})
		return
	}

	// 设置默认值
	if req.Limit <= 0 || req.Limit > 50 {
		req.Limit = 10
	}
	if req.Score <= 0 {
		req.Score = 0.3
	}

	if req.Query == "" {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "Query is required",
			Message: "Please provide a search query",
		})
		return
	}

	if h.ragService == nil {
		c.JSON(http.StatusServiceUnavailable, models.ErrorResponse{
			Error:   "Search service unavailable",
			Message: "RAG service is not initialized",
		})
		return
	}

	// 执行搜索
	result, err := h.ragService.SearchImages(c.Request.Context(), req.Query, req.Limit, req.Score)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:   "Search failed",
			Message: err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, result)
}

// SearchImagesEnhanced 增强版图片搜索API - 支持多路召回
func (h *SearchHandler) SearchImagesEnhanced(c *gin.Context) {
	var req models.EnhancedSearchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "Invalid request body",
			Message: err.Error(),
		})
		return
	}

	// 设置默认值
	if req.Limit <= 0 || req.Limit > 50 {
		req.Limit = 10
	}
	if req.MinScore <= 0 {
		req.MinScore = 0.3
	}
	if req.CombineMethod == "" {
		req.CombineMethod = "max"
	}

	if req.Query == "" {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "Query is required",
			Message: "Please provide a search query",
		})
		return
	}

	if h.ragService == nil {
		c.JSON(http.StatusServiceUnavailable, models.ErrorResponse{
			Error:   "Search service unavailable",
			Message: "RAG service is not initialized",
		})
		return
	}

	// 执行增强搜索
	result, err := h.ragService.SearchImagesEnhanced(c.Request.Context(), &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:   "Enhanced search failed",
			Message: err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, result)
}

// HybridSearchRequest 混合搜索请求结构
type HybridSearchRequest struct {
	Query        string  `json:"query" binding:"required"` // 查询文本
	Limit        int     `json:"limit,omitempty"`          // 结果数量限制
	MinScore     float32 `json:"min_score,omitempty"`      // 最小相似度分数
	VectorWeight float32 `json:"vector_weight,omitempty"`  // 向量权重 (0.0-1.0)
	TextWeight   float32 `json:"text_weight,omitempty"`    // 文本权重 (0.0-1.0)
	Filter       string  `json:"filter,omitempty"`         // 过滤条件
}

// SearchImagesHybrid 混合搜索API - 结合向量相似度和文本匹配
func (h *SearchHandler) SearchImagesHybrid(c *gin.Context) {
	var req HybridSearchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "Invalid request body",
			Message: err.Error(),
		})
		return
	}

	// 设置默认值
	if req.Limit <= 0 || req.Limit > 50 {
		req.Limit = 10
	}
	if req.MinScore <= 0 {
		req.MinScore = 0.3
	}
	if req.VectorWeight == 0 && req.TextWeight == 0 {
		req.VectorWeight = 0.7 // 默认向量权重更高
		req.TextWeight = 0.3   // 默认文本权重较低
	}

	if req.Query == "" {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "Query is required",
			Message: "Please provide a search query",
		})
		return
	}

	if h.ragService == nil {
		c.JSON(http.StatusServiceUnavailable, models.ErrorResponse{
			Error:   "Search service unavailable",
			Message: "RAG service is not initialized",
		})
		return
	}

	// 执行混合搜索
	result, err := h.ragService.SearchImagesHybrid(
		c.Request.Context(),
		req.Query,
		req.Limit,
		req.MinScore,
		req.VectorWeight,
		req.TextWeight,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:   "Hybrid search failed",
			Message: err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, result)
}

// MultimodalSearchRequest 多模态搜索请求结构
type MultimodalSearchRequest struct {
	Query              string   `json:"query" binding:"required"`       // 搜索查询文本
	Limit              int      `json:"limit,omitempty"`                // 返回结果数量限制
	MinScore           float32  `json:"min_score,omitempty"`            // 最小相似度分数
	UseTextMatching    bool     `json:"use_text_matching,omitempty"`    // 是否启用文本匹配
	UseTextVector      bool     `json:"use_text_vector,omitempty"`      // 是否启用文本向量搜索
	UseImageVector     bool     `json:"use_image_vector,omitempty"`     // 是否启用图片向量搜索
	TextMatchingWeight float32  `json:"text_matching_weight,omitempty"` // 文本匹配权重 (0.0-1.0)
	TextVectorWeight   float32  `json:"text_vector_weight,omitempty"`   // 文本向量权重 (0.0-1.0)
	ImageVectorWeight  float32  `json:"image_vector_weight,omitempty"`  // 图片向量权重 (0.0-1.0)
	TextMatchingFields []string `json:"text_matching_fields,omitempty"` // 文本匹配字段
	CombineMethod      string   `json:"combine_method,omitempty"`       // 结果合并方法: weighted, max, avg, rrf
	RerankK            int      `json:"rerank_k,omitempty"`             // RRF reranker K值
	Filter             string   `json:"filter,omitempty"`               // 过滤条件
}

// SearchImagesMultimodal 多模态搜索API - 支持文本匹配、文本向量、图片向量的综合搜索
func (h *SearchHandler) SearchImagesMultimodal(c *gin.Context) {
	var req MultimodalSearchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "Invalid request body",
			Message: err.Error(),
		})
		return
	}

	// 设置默认值
	if req.Limit <= 0 || req.Limit > 50 {
		req.Limit = 10
	}
	if req.MinScore <= 0 {
		req.MinScore = 0.3
	}
	if req.CombineMethod == "" {
		req.CombineMethod = "weighted"
	}
	if req.RerankK <= 0 {
		req.RerankK = 100
	}

	if req.Query == "" {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "Query is required",
			Message: "Please provide a search query",
		})
		return
	}

	if h.ragService == nil {
		c.JSON(http.StatusServiceUnavailable, models.ErrorResponse{
			Error:   "Search service unavailable",
			Message: "RAG service is not initialized",
		})
		return
	}

	// 执行多模态搜索
	result, err := h.ragService.SearchImagesMultimodal(c.Request.Context(), &models.MultimodalSearchRequest{
		Query:              req.Query,
		Limit:              req.Limit,
		MinScore:           req.MinScore,
		UseTextMatching:    req.UseTextMatching,
		UseTextVector:      req.UseTextVector,
		UseImageVector:     req.UseImageVector,
		TextMatchingWeight: req.TextMatchingWeight,
		TextVectorWeight:   req.TextVectorWeight,
		ImageVectorWeight:  req.ImageVectorWeight,
		TextMatchingFields: req.TextMatchingFields,
		CombineMethod:      req.CombineMethod,
		RerankK:            req.RerankK,
		Filter:             req.Filter,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:   "Multimodal search failed",
			Message: err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, result)
}

// NativeHybridSearchRequest 原生混合搜索请求结构
type NativeHybridSearchRequest struct {
	Query    string  `json:"query" binding:"required"` // 查询文本
	Limit    int     `json:"limit,omitempty"`          // 结果数量限制
	MinScore float32 `json:"min_score,omitempty"`      // 最小相似度分数
	RerankK  int     `json:"rerank_k,omitempty"`       // RRF reranker的K参数
	Filter   string  `json:"filter,omitempty"`         // 过滤条件
}

// SearchImagesNativeHybrid 原生混合搜索API - 使用Milvus原生混合搜索
func (h *SearchHandler) SearchImagesNativeHybrid(c *gin.Context) {
	var req NativeHybridSearchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "Invalid request body",
			Message: err.Error(),
		})
		return
	}

	// 设置默认值
	if req.Limit <= 0 || req.Limit > 50 {
		req.Limit = 10
	}
	if req.MinScore <= 0 {
		req.MinScore = 0.3
	}
	if req.RerankK <= 0 {
		req.RerankK = 100 // RRF reranker默认K值
	}

	if req.Query == "" {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "Query is required",
			Message: "Please provide a search query",
		})
		return
	}

	if h.ragService == nil {
		c.JSON(http.StatusServiceUnavailable, models.ErrorResponse{
			Error:   "Search service unavailable",
			Message: "RAG service is not initialized",
		})
		return
	}

	// 执行原生混合搜索
	result, err := h.ragService.SearchImagesNativeHybrid(
		c.Request.Context(),
		req.Query,
		req.Limit,
		req.MinScore,
		req.RerankK,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:   "Native hybrid search failed",
			Message: err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, result)
}
