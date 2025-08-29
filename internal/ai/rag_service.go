package ai

import (
	"context"
	"fmt"
	"log"
	"pictures_rag/internal/models"
	"pictures_rag/internal/storage"
	"sort"
	"strings"
	"time"
)

// RAGService RAG检索服务
type RAGService struct {
	aiService    AIService
	vectorDB     *storage.VectorDB
	imageStorage *storage.ImageStorage
}

// NewRAGService 创建新的RAG服务
func NewRAGService(aiService AIService, vectorDB *storage.VectorDB, imageStorage *storage.ImageStorage) *RAGService {
	return &RAGService{
		aiService:    aiService,
		vectorDB:     vectorDB,
		imageStorage: imageStorage,
	}
}

// SearchImages 搜索图片
func (r *RAGService) SearchImages(ctx context.Context, query string, limit int, minScore float32) (*models.SearchResult, error) {
	if r.vectorDB == nil {
		// 如果没有向量数据库，使用基础文本匹配
		return r.fallbackSearch(query, limit)
	}

	// 将查询文本转换为向量
	queryVector, err := r.aiService.GetTextEmbedding(ctx, query)
	if err != nil {
		log.Printf("Failed to get text embedding: %v", err)
		// 降级到基础搜索
		return r.fallbackSearch(query, limit)
	}

	// 在向量数据库中搜索
	searchResults, err := r.vectorDB.SearchVectors(ctx, queryVector, limit*2) // 获取更多结果以便过滤
	if err != nil {
		log.Printf("Failed to search vectors: %v", err)
		return r.fallbackSearch(query, limit)
	}

	// 过滤低分结果
	var filteredResults []models.ImageSearchResult
	for _, result := range searchResults {
		if result.Score >= minScore {
			// 获取完整的图片信息
			fullImage, err := r.imageStorage.GetImage(result.ImageRecord.ID)
			if err != nil {
				log.Printf("Warning: failed to get full image info for %s: %v", result.ImageRecord.ID, err)
				continue
			}

			result.ImageRecord = *fullImage
			filteredResults = append(filteredResults, result)
		}
	}

	// 限制结果数量
	if len(filteredResults) > limit {
		filteredResults = filteredResults[:limit]
	}

	return &models.SearchResult{
		Images: filteredResults,
		Total:  len(filteredResults),
	}, nil
}

// SearchImagesWithContext 带上下文的图片搜索
func (r *RAGService) SearchImagesWithContext(ctx context.Context, query string, limit int, minScore float32) (*models.SearchResult, string, error) {
	// 执行图片搜索
	searchResult, err := r.SearchImages(ctx, query, limit, minScore)
	if err != nil {
		return nil, "", err
	}

	// 生成搜索结果的上下文信息
	var contextBuilder strings.Builder
	contextBuilder.WriteString(fmt.Sprintf("根据查询「%s」，找到了 %d 张相关图片：\n\n", query, len(searchResult.Images)))

	for i, image := range searchResult.Images {
		contextBuilder.WriteString(fmt.Sprintf("%d. 图片: %s\n", i+1, image.FileName))
		if image.Description != "" {
			contextBuilder.WriteString(fmt.Sprintf("   描述: %s\n", image.Description))
		}
		if len(image.Tags) > 0 {
			contextBuilder.WriteString(fmt.Sprintf("   标签: %s\n", strings.Join(image.Tags, ", ")))
		}
		contextBuilder.WriteString(fmt.Sprintf("   相似度: %.2f%%\n\n", image.Score*100))
	}

	if len(searchResult.Images) == 0 {
		contextBuilder.WriteString("没有找到符合条件的图片。")
	}

	return searchResult, contextBuilder.String(), nil
}

// fallbackSearch 基础文本匹配搜索（当向量搜索不可用时）
func (r *RAGService) fallbackSearch(query string, limit int) (*models.SearchResult, error) {
	if r.imageStorage == nil {
		return &models.SearchResult{
			Images: []models.ImageSearchResult{},
			Total:  0,
		}, nil
	}

	// 获取所有图片
	allImages, err := r.imageStorage.ListImages()
	if err != nil {
		return nil, fmt.Errorf("failed to list images: %w", err)
	}

	queryLower := strings.ToLower(query)
	var matchedImages []models.ImageSearchResult

	// 简单的文本匹配
	for _, image := range allImages {
		score := r.calculateTextMatchScore(queryLower, image)
		if score > 0 {
			matchedImages = append(matchedImages, models.ImageSearchResult{
				ImageRecord: image,
				Score:       score,
			})
		}
	}

	// 按分数排序
	sort.Slice(matchedImages, func(i, j int) bool {
		return matchedImages[i].Score > matchedImages[j].Score
	})

	// 限制结果数量
	if len(matchedImages) > limit {
		matchedImages = matchedImages[:limit]
	}

	return &models.SearchResult{
		Images: matchedImages,
		Total:  len(matchedImages),
	}, nil
}

// calculateTextMatchScore 计算文本匹配分数
func (r *RAGService) calculateTextMatchScore(query string, image models.ImageRecord) float32 {
	var score float32 = 0

	// 检查文件名
	if strings.Contains(strings.ToLower(image.FileName), query) {
		score += 0.6
	}

	// 检查描述
	if strings.Contains(strings.ToLower(image.Description), query) {
		score += 0.8
	}

	// 检查标签
	for _, tag := range image.Tags {
		if strings.Contains(strings.ToLower(tag), query) {
			score += 0.7
		}
	}

	// 模糊匹配
	if r.fuzzyMatch(query, strings.ToLower(image.FileName)) ||
		r.fuzzyMatch(query, strings.ToLower(image.Description)) {
		score += 0.3
	}

	// 标准化分数到 0-1 范围
	if score > 1.0 {
		score = 1.0
	}

	return score
}

// fuzzyMatch 模糊匹配
func (r *RAGService) fuzzyMatch(query, text string) bool {
	// 简单的包含检查
	queryWords := strings.Fields(query)
	for _, word := range queryWords {
		if len(word) > 2 && strings.Contains(text, word) {
			return true
		}
	}
	return false
}

// SearchImagesHybrid 混合搜索图片 - 结合向量相似度和文本匹配
func (r *RAGService) SearchImagesHybrid(ctx context.Context, query string, limit int, minScore float32, vectorWeight, textWeight float32) (*models.SearchResult, error) {
	if r.vectorDB == nil {
		// 如果没有向量数据库，使用基础文本匹配
		return r.fallbackSearch(query, limit)
	}

	// 将查询文本转换为向量
	queryVector, err := r.aiService.GetTextEmbedding(ctx, query)
	if err != nil {
		log.Printf("Failed to get text embedding: %v", err)
		// 降级到基础搜索
		return r.fallbackSearch(query, limit)
	}

	// 构建混合搜索请求
	hybridReq := &storage.HybridSearchRequest{
		QueryVector:  queryVector,
		TextQuery:    query,
		Limit:        limit,
		VectorWeight: vectorWeight,
		TextWeight:   textWeight,
		Filter:       "", // 可以根据需要添加过滤条件
		SearchParams: map[string]interface{}{
			"nprobe": 16, // 可配置的搜索参数
		},
	}

	// 执行混合搜索
	hybridResults, err := r.vectorDB.HybridSearch(ctx, hybridReq)
	if err != nil {
		log.Printf("Failed to perform hybrid search: %v", err)
		// 降级到标准向量搜索
		return r.SearchImages(ctx, query, limit, minScore)
	}

	// 转换混合搜索结果为标准搜索结果格式
	var searchResults []models.ImageSearchResult
	for _, hybridResult := range hybridResults {
		if hybridResult.CombinedScore >= minScore {
			// 获取完整的图片信息
			fullImage, err := r.imageStorage.GetImage(hybridResult.ImageRecord.ID)
			if err != nil {
				log.Printf("Warning: failed to get full image info for %s: %v", hybridResult.ImageRecord.ID, err)
				// 使用混合搜索结果中的基本信息
				fullImage = &hybridResult.ImageRecord
			}

			searchResult := models.ImageSearchResult{
				ImageRecord: *fullImage,
				Score:       hybridResult.CombinedScore,
			}
			searchResults = append(searchResults, searchResult)
		}
	}

	log.Printf("Hybrid search completed: found %d results with combined scoring", len(searchResults))

	return &models.SearchResult{
		Images: searchResults,
		Total:  len(searchResults),
	}, nil
}

// SearchImagesHybridWithDetails 带详细信息的混合搜索
func (r *RAGService) SearchImagesHybridWithDetails(ctx context.Context, query string, limit int, minScore float32, vectorWeight, textWeight float32) (*storage.HybridSearchRequest, []storage.HybridSearchResult, error) {
	if r.vectorDB == nil {
		return nil, nil, fmt.Errorf("vector database not available")
	}

	// 将查询文本转换为向量
	queryVector, err := r.aiService.GetTextEmbedding(ctx, query)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get text embedding: %w", err)
	}

	// 构建混合搜索请求
	hybridReq := &storage.HybridSearchRequest{
		QueryVector:  queryVector,
		TextQuery:    query,
		Limit:        limit,
		VectorWeight: vectorWeight,
		TextWeight:   textWeight,
		Filter:       "",
		SearchParams: map[string]interface{}{
			"nprobe": 16,
		},
	}

	// 执行混合搜索
	hybridResults, err := r.vectorDB.HybridSearch(ctx, hybridReq)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to perform hybrid search: %w", err)
	}

	// 过滤结果
	var filteredResults []storage.HybridSearchResult
	for _, result := range hybridResults {
		if result.CombinedScore >= minScore {
			// 获取完整的图片信息
			fullImage, err := r.imageStorage.GetImage(result.ImageRecord.ID)
			if err != nil {
				log.Printf("Warning: failed to get full image info for %s: %v", result.ImageRecord.ID, err)
			} else {
				result.ImageRecord = *fullImage
			}
			filteredResults = append(filteredResults, result)
		}
	}

	return hybridReq, filteredResults, nil
}

// SearchImagesNativeHybrid 原生混合搜索 - 使用Milvus原生混合搜索API
func (r *RAGService) SearchImagesNativeHybrid(ctx context.Context, query string, limit int, minScore float32, rerankK int) (*models.SearchResult, error) {
	if r.vectorDB == nil {
		return r.fallbackSearch(query, limit)
	}

	// 获取密集向量（文本嵌入）
	denseVector, err := r.aiService.GetTextEmbedding(ctx, query)
	if err != nil {
		log.Printf("Failed to get text embedding: %v", err)
		return r.fallbackSearch(query, limit)
	}

	// 获取多模态向量（假设使用相同的向量，实际中可能是不同的模型）
	multimodalVector := denseVector // 在实际应用中，这可能是不同的向量

	// 构建原生混合搜索请求
	nativeReq := &storage.NativeHybridSearchRequest{
		DenseVector:      denseVector,
		TextQuery:        query,
		MultimodalVector: multimodalVector,
		Limit:            limit,
		RerankK:          rerankK,
		Filter:           "", // 可根据需要添加过滤条件
	}

	// 执行原生混合搜索
	nativeResults, err := r.vectorDB.NativeHybridSearchWithRequest(ctx, nativeReq)
	if err != nil {
		log.Printf("Failed to perform native hybrid search: %v", err)
		// 降级到标准混合搜索
		return r.SearchImagesHybrid(ctx, query, limit, minScore, 0.7, 0.3)
	}

	// 转换原生混合搜索结果为标准搜索结果格式
	var searchResults []models.ImageSearchResult
	for _, nativeResult := range nativeResults {
		if nativeResult.Score >= minScore {
			// 获取完整的图片信息
			fullImage, err := r.imageStorage.GetImage(nativeResult.ImageRecord.ID)
			if err != nil {
				log.Printf("Warning: failed to get full image info for %s: %v", nativeResult.ImageRecord.ID, err)
				fullImage = &nativeResult.ImageRecord
			}

			searchResult := models.ImageSearchResult{
				ImageRecord: *fullImage,
				Score:       nativeResult.Score,
			}
			searchResults = append(searchResults, searchResult)
		}
	}

	log.Printf("Native hybrid search completed: found %d results with RRF reranker K=%d",
		len(searchResults), rerankK)

	return &models.SearchResult{
		Images: searchResults,
		Total:  len(searchResults),
	}, nil
}

// SearchImagesMultimodal 多模态综合搜索 - 支持文本匹配、文本向量、图片向量多路召回
func (r *RAGService) SearchImagesMultimodal(ctx context.Context, req *models.MultimodalSearchRequest) (*models.MultimodalSearchResult, error) {
	start := time.Now()

	log.Printf("Starting multimodal search with query: %s", req.Query)

	// 生成查询文本的向量表示
	var textVector, imageVector []float32
	var err error

	// 如果需要文本向量搜索，生成文本向量
	if req.UseTextVector {
		textVector, err = r.aiService.GetTextEmbedding(ctx, req.Query)
		if err != nil {
			log.Printf("Failed to generate text vector: %v", err)
			// 继续执行，但禁用文本向量搜索
			req.UseTextVector = false
		}
	}

	// 如果需要图片向量搜索，使用文本向量作为跨模态查询
	if req.UseImageVector {
		// 对于纯文本查询，使用相同的文本向量作为图片向量查询
		// 在实际应用中，可以支持用户上传查询图片
		if len(textVector) == 512 {
			imageVector = textVector
		} else {
			log.Printf("No valid image vector for cross-modal search, disabling image vector search")
			req.UseImageVector = false
		}
	}

	// 执行多模态搜索
	results, err := r.vectorDB.SearchMultimodal(ctx, req, textVector, imageVector)
	if err != nil {
		return nil, fmt.Errorf("multimodal search failed: %w", err)
	}

	// 统计搜索路径结果
	searchPaths := make(map[string]int)
	if req.UseTextMatching {
		searchPaths["text_matching"] = 0 // 由VectorDB内部统计
	}
	if req.UseTextVector {
		searchPaths["text_vector"] = 0 // 由VectorDB内部统计
	}
	if req.UseImageVector {
		searchPaths["image_vector"] = 0 // 由VectorDB内部统计
	}

	// 构建返回结果
	result := &models.MultimodalSearchResult{
		Images:        results,
		Total:         len(results),
		SearchPaths:   searchPaths,
		CombineMethod: req.CombineMethod,
		ExecutionTime: time.Since(start).Milliseconds(),
	}

	log.Printf("Multimodal search completed in %v, found %d results",
		time.Since(start), len(results))

	return result, nil
}

// GenerateRAGResponse 生成RAG响应
func (r *RAGService) GenerateRAGResponse(ctx context.Context, query string, images []models.ImageSearchResult) (string, error) {
	if r.aiService == nil {
		return "", fmt.Errorf("AI service not initialized")
	}

	// 构建包含图片信息的提示
	var promptBuilder strings.Builder
	promptBuilder.WriteString(fmt.Sprintf("用户询问：%s\n\n", query))
	promptBuilder.WriteString("相关图片信息：\n")

	for i, image := range images {
		promptBuilder.WriteString(fmt.Sprintf("%d. 图片：%s\n", i+1, image.FileName))
		if image.Description != "" {
			promptBuilder.WriteString(fmt.Sprintf("   描述：%s\n", image.Description))
		}
		if len(image.Tags) > 0 {
			promptBuilder.WriteString(fmt.Sprintf("   标签：%s\n", strings.Join(image.Tags, ", ")))
		}
		promptBuilder.WriteString(fmt.Sprintf("   相似度：%.2f%%\n\n", image.Score*100))
	}

	promptBuilder.WriteString("请基于上述图片信息回答用户的问题。")

	// 调用AI生成回答
	return r.aiService.Chat(ctx, promptBuilder.String(), "请基于提供的图片信息回答用户问题。")
}

// SearchImagesEnhanced 增强版图片搜索 - 支持多路召回
func (r *RAGService) SearchImagesEnhanced(ctx context.Context, req *models.EnhancedSearchRequest) (*models.MultiPathSearchResult, error) {
	if req.Query == "" {
		return nil, fmt.Errorf("query is required")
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
	if len(req.SearchFields) == 0 {
		req.SearchFields = []string{"filename", "tags", "description", "user_notes"}
	}

	if !req.UseMultiPath {
		// 如果不使用多路召回，使用标准搜索
		result, err := r.SearchImages(ctx, req.Query, req.Limit, req.MinScore)
		if err != nil {
			return nil, err
		}
		return &models.MultiPathSearchResult{
			Images:        result.Images,
			Total:         result.Total,
			SearchPaths:   map[string]int{"standard": result.Total},
			CombineMethod: "standard",
		}, nil
	}

	// 多路召回实现
	allImages, err := r.imageStorage.ListImages()
	if err != nil {
		return nil, fmt.Errorf("failed to list images: %w", err)
	}

	// 各搜索路径的结果
	pathResults := make(map[string][]models.ImageSearchResult)
	pathCounts := make(map[string]int)

	queryLower := strings.ToLower(req.Query)

	// 1. 文件名搜索
	if r.containsField(req.SearchFields, "filename") {
		filenameResults := r.searchByFilename(queryLower, allImages, req.MinScore)
		pathResults["filename"] = filenameResults
		pathCounts["filename"] = len(filenameResults)
	}

	// 2. 标签搜索
	if r.containsField(req.SearchFields, "tags") {
		tagResults := r.searchByTags(queryLower, allImages, req.MinScore)
		pathResults["tags"] = tagResults
		pathCounts["tags"] = len(tagResults)
	}

	// 3. 描述搜索
	if r.containsField(req.SearchFields, "description") {
		descResults := r.searchByDescription(queryLower, allImages, req.MinScore)
		pathResults["description"] = descResults
		pathCounts["description"] = len(descResults)
	}

	// 4. 用户备注搜索
	if r.containsField(req.SearchFields, "user_notes") {
		notesResults := r.searchByUserNotes(queryLower, allImages, req.MinScore)
		pathResults["user_notes"] = notesResults
		pathCounts["user_notes"] = len(notesResults)
	}

	// 5. 向量搜索（如果可用）
	if r.vectorDB != nil {
		vectorResults, err := r.searchByVector(ctx, req.Query, req.Limit*2, req.MinScore)
		if err == nil {
			pathResults["vector"] = vectorResults
			pathCounts["vector"] = len(vectorResults)
		}
	}

	// 合并结果
	finalResults := r.combineSearchResults(pathResults, req.CombineMethod, req.Limit)

	return &models.MultiPathSearchResult{
		Images:        finalResults,
		Total:         len(finalResults),
		SearchPaths:   pathCounts,
		CombineMethod: req.CombineMethod,
	}, nil
}

// containsField 检查字段是否在搜索字段列表中
func (r *RAGService) containsField(fields []string, field string) bool {
	for _, f := range fields {
		if f == field {
			return true
		}
	}
	return false
}

// searchByFilename 根据文件名搜索
func (r *RAGService) searchByFilename(query string, images []models.ImageRecord, minScore float32) []models.ImageSearchResult {
	var results []models.ImageSearchResult
	for _, image := range images {
		score := r.calculateFilenameScore(query, strings.ToLower(image.DisplayName), strings.ToLower(image.OriginalName))
		if score >= minScore {
			results = append(results, models.ImageSearchResult{
				ImageRecord: image,
				Score:       score,
			})
		}
	}
	return results
}

// searchByTags 根据标签搜索
func (r *RAGService) searchByTags(query string, images []models.ImageRecord, minScore float32) []models.ImageSearchResult {
	var results []models.ImageSearchResult
	for _, image := range images {
		score := r.calculateTagsScore(query, image.Tags)
		if score >= minScore {
			results = append(results, models.ImageSearchResult{
				ImageRecord: image,
				Score:       score,
			})
		}
	}
	return results
}

// searchByDescription 根据描述搜索
func (r *RAGService) searchByDescription(query string, images []models.ImageRecord, minScore float32) []models.ImageSearchResult {
	var results []models.ImageSearchResult
	for _, image := range images {
		score := r.calculateDescriptionScore(query, strings.ToLower(image.Description))
		if score >= minScore {
			results = append(results, models.ImageSearchResult{
				ImageRecord: image,
				Score:       score,
			})
		}
	}
	return results
}

// searchByUserNotes 根据用户备注搜索
func (r *RAGService) searchByUserNotes(query string, images []models.ImageRecord, minScore float32) []models.ImageSearchResult {
	var results []models.ImageSearchResult
	for _, image := range images {
		score := r.calculateUserNotesScore(query, strings.ToLower(image.UserNotes))
		if score >= minScore {
			results = append(results, models.ImageSearchResult{
				ImageRecord: image,
				Score:       score,
			})
		}
	}
	return results
}

// searchByVector 向量搜索
func (r *RAGService) searchByVector(ctx context.Context, query string, limit int, minScore float32) ([]models.ImageSearchResult, error) {
	queryVector, err := r.aiService.GetTextEmbedding(ctx, query)
	if err != nil {
		return nil, err
	}

	searchResults, err := r.vectorDB.SearchVectors(ctx, queryVector, limit)
	if err != nil {
		return nil, err
	}

	var filteredResults []models.ImageSearchResult
	for _, result := range searchResults {
		if result.Score >= minScore {
			// 获取完整的图片信息
			fullImage, err := r.imageStorage.GetImage(result.ImageRecord.ID)
			if err != nil {
				continue
			}
			result.ImageRecord = *fullImage
			filteredResults = append(filteredResults, result)
		}
	}

	return filteredResults, nil
}

// calculateFilenameScore 计算文件名匹配分数
func (r *RAGService) calculateFilenameScore(query, displayName, originalName string) float32 {
	var score float32 = 0

	// 完全匹配
	if strings.Contains(displayName, query) || strings.Contains(originalName, query) {
		score += 0.9
	}

	// 分词匹配
	queryWords := strings.Fields(query)
	for _, word := range queryWords {
		if len(word) > 1 {
			if strings.Contains(displayName, word) || strings.Contains(originalName, word) {
				score += 0.5 / float32(len(queryWords))
			}
		}
	}

	if score > 1.0 {
		score = 1.0
	}
	return score
}

// calculateTagsScore 计算标签匹配分数
func (r *RAGService) calculateTagsScore(query string, tags []string) float32 {
	if len(tags) == 0 {
		return 0
	}

	var score float32 = 0
	queryWords := strings.Fields(query)

	for _, tag := range tags {
		tagLower := strings.ToLower(tag)
		// 完全匹配
		if strings.Contains(tagLower, query) {
			score += 0.8
		}
		// 分词匹配
		for _, word := range queryWords {
			if len(word) > 1 && strings.Contains(tagLower, word) {
				score += 0.4 / float32(len(queryWords))
			}
		}
	}

	if score > 1.0 {
		score = 1.0
	}
	return score
}

// calculateDescriptionScore 计算描述匹配分数
func (r *RAGService) calculateDescriptionScore(query, description string) float32 {
	if description == "" {
		return 0
	}

	var score float32 = 0

	// 完全匹配
	if strings.Contains(description, query) {
		score += 0.7
	}

	// 分词匹配
	queryWords := strings.Fields(query)
	for _, word := range queryWords {
		if len(word) > 1 && strings.Contains(description, word) {
			score += 0.3 / float32(len(queryWords))
		}
	}

	if score > 1.0 {
		score = 1.0
	}
	return score
}

// calculateUserNotesScore 计算用户备注匹配分数
func (r *RAGService) calculateUserNotesScore(query, userNotes string) float32 {
	if userNotes == "" {
		return 0
	}

	var score float32 = 0

	// 完全匹配
	if strings.Contains(userNotes, query) {
		score += 0.6
	}

	// 分词匹配
	queryWords := strings.Fields(query)
	for _, word := range queryWords {
		if len(word) > 1 && strings.Contains(userNotes, word) {
			score += 0.3 / float32(len(queryWords))
		}
	}

	if score > 1.0 {
		score = 1.0
	}
	return score
}

// combineSearchResults 合并多路搜索结果
func (r *RAGService) combineSearchResults(pathResults map[string][]models.ImageSearchResult, combineMethod string, limit int) []models.ImageSearchResult {
	// 收集所有图片ID及其在各路径中的分数
	imageScores := make(map[string]map[string]float32)  // imageID -> path -> score
	imageRecords := make(map[string]models.ImageRecord) // imageID -> record

	for path, results := range pathResults {
		for _, result := range results {
			imageID := result.ImageRecord.ID
			if imageScores[imageID] == nil {
				imageScores[imageID] = make(map[string]float32)
			}
			imageScores[imageID][path] = result.Score
			imageRecords[imageID] = result.ImageRecord
		}
	}

	// 根据合并方法计算最终分数
	var finalResults []models.ImageSearchResult
	for imageID, pathScores := range imageScores {
		var finalScore float32
		switch combineMethod {
		case "max":
			finalScore = r.calculateMaxScore(pathScores)
		case "avg":
			finalScore = r.calculateAvgScore(pathScores)
		case "weighted":
			finalScore = r.calculateWeightedScore(pathScores)
		default:
			finalScore = r.calculateMaxScore(pathScores)
		}

		finalResults = append(finalResults, models.ImageSearchResult{
			ImageRecord: imageRecords[imageID],
			Score:       finalScore,
		})
	}

	// 按分数排序
	sort.Slice(finalResults, func(i, j int) bool {
		return finalResults[i].Score > finalResults[j].Score
	})

	// 限制结果数量
	if len(finalResults) > limit {
		finalResults = finalResults[:limit]
	}

	return finalResults
}

// calculateMaxScore 计算最大分数
func (r *RAGService) calculateMaxScore(pathScores map[string]float32) float32 {
	var maxScore float32 = 0
	for _, score := range pathScores {
		if score > maxScore {
			maxScore = score
		}
	}
	return maxScore
}

// calculateAvgScore 计算平均分数
func (r *RAGService) calculateAvgScore(pathScores map[string]float32) float32 {
	var totalScore float32 = 0
	count := 0
	for _, score := range pathScores {
		totalScore += score
		count++
	}
	if count == 0 {
		return 0
	}
	return totalScore / float32(count)
}

// calculateWeightedScore 计算加权分数
func (r *RAGService) calculateWeightedScore(pathScores map[string]float32) float32 {
	// 权重配置：向量搜索 > 标签 > 描述 > 文件名 > 用户备注
	weights := map[string]float32{
		"vector":      0.4,
		"tags":        0.25,
		"description": 0.2,
		"filename":    0.1,
		"user_notes":  0.05,
	}

	var weightedScore float32 = 0
	var totalWeight float32 = 0

	for path, score := range pathScores {
		weight := weights[path]
		if weight == 0 {
			weight = 0.1 // 默认权重
		}
		weightedScore += score * weight
		totalWeight += weight
	}

	if totalWeight == 0 {
		return 0
	}
	return weightedScore / totalWeight
}

// GenerateRAGResponseWithImages 生成RAG响应并返回图片结果
func (r *RAGService) GenerateRAGResponseWithImages(ctx context.Context, query string, maxImages int) (string, []models.ImageSearchResult, error) {
	// 搜索相关图片
	searchResult, searchContext, err := r.SearchImagesWithContext(ctx, query, maxImages, 0.3)
	if err != nil {
		return "", nil, fmt.Errorf("failed to search images: %w", err)
	}

	// 构建系统提示
	systemPrompt := `你是一个智能图片管理助手。用户向你询问关于他们图片库的问题，你需要根据搜索到的图片信息来回答。

请遵循以下规则：
1. 如果找到了相关图片，请详细描述这些图片并回答用户的问题
2. 如果没有找到相关图片，请礼貌地告知用户并建议他们尝试其他关键词
3. 保持友好和专业的语调
4. 用中文回答

以下是搜索结果：
` + searchContext

	// 生成AI响应
	response, err := r.aiService.Chat(ctx, query, systemPrompt)
	if err != nil {
		// 如果AI服务失败，返回基础响应
		if len(searchResult.Images) > 0 {
			response = fmt.Sprintf("找到了 %d 张相关图片，包括：", len(searchResult.Images))
			for i, img := range searchResult.Images {
				response += fmt.Sprintf("\n%d. %s", i+1, img.FileName)
				if img.Description != "" {
					response += fmt.Sprintf(" - %s", img.Description)
				}
			}
		} else {
			response = "抱歉，没有找到与您查询相关的图片。请尝试使用其他关键词。"
		}
	}

	return response, searchResult.Images, nil
}
