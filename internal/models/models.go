package models

import (
	"time"
)

// ImageRecord 图片记录结构
type ImageRecord struct {
	ID           string    `json:"id"`            // 唯一标识符
	DisplayName  string    `json:"display_name"`  // 用户自定义显示名称
	OriginalName string    `json:"original_name"` // 原始文件名
	FileName     string    `json:"file_name"`     // 存储文件名
	FilePath     string    `json:"file_path"`     // 存储路径
	FileSize     int64     `json:"file_size"`     // 文件大小(字节)
	MimeType     string    `json:"mime_type"`     // MIME类型
	Width        int       `json:"width"`         // 图片宽度
	Height       int       `json:"height"`        // 图片高度
	Tags         []string  `json:"tags"`          // 用户自定义标签列表
	Description  string    `json:"description"`   // AI生成的描述信息
	UserNotes    string    `json:"user_notes"`    // 用户备注
	UploadTime   time.Time `json:"upload_time"`   // 上传时间
	VectorID     int64     `json:"vector_id"`     // Milvus中的向量ID
	// 新增向量字段
	TextVector  []float32 `json:"text_vector,omitempty"`  // 文本元数据向量(512维)
	ImageVector []float32 `json:"image_vector,omitempty"` // 图片多模态向量(512维)
	TextContent string    `json:"text_content,omitempty"` // 组合文本内容(用于文本检索)
}

// ImageUploadRequest 图片上传请求结构
type ImageUploadRequest struct {
	DisplayName string   `form:"display_name" json:"display_name"` // 用户自定义显示名称
	Tags        []string `form:"tags" json:"tags"`                 // 用户标签（逗号分隔）
	UserNotes   string   `form:"user_notes" json:"user_notes"`     // 用户备注
	AutoTags    bool     `form:"auto_tags" json:"auto_tags"`       // 是否启用AI自动标签
	AutoDesc    bool     `form:"auto_desc" json:"auto_desc"`       // 是否启用AI自动描述
}

// MultimodalSearchRequest 多模态搜索请求结构 - 支持文本、文本向量、图片向量综合搜索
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
	TextMatchingFields []string `json:"text_matching_fields,omitempty"` // 文本匹配字段: display_name, tags, description, user_notes
	CombineMethod      string   `json:"combine_method,omitempty"`       // 结果合并方法: weighted, max, avg, rrf
	RerankK            int      `json:"rerank_k,omitempty"`             // RRF reranker K值(用于rrf方法)
	Filter             string   `json:"filter,omitempty"`               // 过滤条件
}

// MultimodalSearchResult 多模态搜索结果结构
type MultimodalSearchResult struct {
	Images         []ImageSearchResult  `json:"images"`                    // 最终合并结果
	Total          int                  `json:"total"`                     // 总数量
	SearchPaths    map[string]int       `json:"search_paths"`              // 各搜索路径的结果数量
	CombineMethod  string               `json:"combine_method"`            // 使用的合并方法
	DetailedScores map[string][]float32 `json:"detailed_scores,omitempty"` // 详细分数信息(可选)
	ExecutionTime  int64                `json:"execution_time,omitempty"`  // 执行时间(毫秒)
}

// EnhancedSearchRequest 增强搜索请求结构
type EnhancedSearchRequest struct {
	Query         string   `json:"query"`                    // 搜索查询文本
	Tags          []string `json:"tags,omitempty"`           // 指定标签过滤
	SearchFields  []string `json:"search_fields,omitempty"`  // 搜索字段：filename, tags, description, user_notes
	Limit         int      `json:"limit,omitempty"`          // 返回结果数量限制
	MinScore      float32  `json:"min_score,omitempty"`      // 最小相似度分数
	UseMultiPath  bool     `json:"use_multi_path,omitempty"` // 是否使用多路召回
	CombineMethod string   `json:"combine_method,omitempty"` // 结果合并方法：max, avg, weighted
}

// MultiPathSearchResult 多路召回搜索结果
type MultiPathSearchResult struct {
	Images        []ImageSearchResult `json:"images"`         // 最终合并结果
	Total         int                 `json:"total"`          // 总数量
	SearchPaths   map[string]int      `json:"search_paths"`   // 各搜索路径的结果数量
	CombineMethod string              `json:"combine_method"` // 使用的合并方法
}

// SearchRequest 搜索请求结构(保持向后兼容)
type SearchRequest struct {
	Query string  `json:"query"`               // 搜索查询文本
	Limit int     `json:"limit,omitempty"`     // 返回结果数量限制
	Score float32 `json:"min_score,omitempty"` // 最小相似度分数
}

// SearchResult 搜索结果结构
type SearchResult struct {
	Images []ImageSearchResult `json:"images"` // 匹配的图片列表
	Total  int                 `json:"total"`  // 总数量
}

// ImageSearchResult 图片搜索结果
type ImageSearchResult struct {
	ImageRecord
	Score float32 `json:"score"` // 相似度分数
}

// UploadResponse 上传响应结构
type UploadResponse struct {
	Success bool         `json:"success"`
	Message string       `json:"message"`
	Image   *ImageRecord `json:"image,omitempty"`
	Error   string       `json:"error,omitempty"`
}

// ErrorResponse 错误响应结构
type ErrorResponse struct {
	Error   string `json:"error"`
	Code    int    `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}
