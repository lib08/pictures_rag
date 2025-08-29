package storage

import (
	"context"
	"fmt"
	"log"
	"pictures_rag/internal/config"
	"pictures_rag/internal/models"
	"strconv"
	"strings"
	"time"

	client "github.com/milvus-io/milvus-sdk-go/v2/client"
	"github.com/milvus-io/milvus-sdk-go/v2/entity"
)

// HybridSearchRequest 混合搜索请求结构
type HybridSearchRequest struct {
	QueryVector  []float32              `json:"query_vector"`  // 查询向量 (512维)
	TextQuery    string                 `json:"text_query"`    // 文本查询
	Limit        int                    `json:"limit"`         // 结果数量限制
	VectorWeight float32                `json:"vector_weight"` // 向量权重 (0.0-1.0)
	TextWeight   float32                `json:"text_weight"`   // 文本权重 (0.0-1.0)
	Filter       string                 `json:"filter"`        // 过滤条件
	SearchParams map[string]interface{} `json:"search_params"` // 搜索参数
}

// HybridSearchResult 混合搜索结果结构
type HybridSearchResult struct {
	ImageRecord   models.ImageRecord `json:"image_record"`   // 完整图片记录
	VectorScore   float32            `json:"vector_score"`   // 向量相似度分数
	TextScore     float32            `json:"text_score"`     // 文本匹配分数
	CombinedScore float32            `json:"combined_score"` // 组合分数
	MatchedFields []string           `json:"matched_fields"` // 匹配的字段
}

// NativeHybridSearchRequest 原生混合搜索请求结构
type NativeHybridSearchRequest struct {
	DenseVector      []float32 `json:"dense_vector"`      // 密集向量
	TextQuery        string    `json:"text_query"`        // 文本查询
	MultimodalVector []float32 `json:"multimodal_vector"` // 多模态向量
	Limit            int       `json:"limit"`             // 结果数量限制
	RerankK          int       `json:"rerank_k"`          // RRF reranker K值
	Filter           string    `json:"filter"`            // 过滤条件
}

// VectorDB Milvus向量数据库客户端封装
type VectorDB struct {
	client         client.Client
	collectionName string
	config         *config.Config
}

// NewVectorDB 创建新的向量数据库客户端
func NewVectorDB(cfg *config.Config) (*VectorDB, error) {
	// 连接Milvus
	milvusClient, err := client.NewGrpcClient(
		context.Background(),
		fmt.Sprintf("%s:%s", cfg.MilvusHost, cfg.MilvusPort),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to Milvus: %w", err)
	}

	vdb := &VectorDB{
		client:         milvusClient,
		collectionName: cfg.MilvusCollectionName,
		config:         cfg,
	}

	// 初始化集合
	if err := vdb.initCollection(); err != nil {
		return nil, fmt.Errorf("failed to initialize collection: %w", err)
	}

	return vdb, nil
}

// initCollection 初始化Milvus集合
func (vdb *VectorDB) initCollection() error {
	ctx := context.Background()

	// 检查集合是否存在
	exists, err := vdb.client.HasCollection(ctx, vdb.collectionName)
	if err != nil {
		return fmt.Errorf("failed to check collection existence: %w", err)
	}

	if exists {
		// 如果集合存在，加载到内存
		err = vdb.client.LoadCollection(ctx, vdb.collectionName, false)
		if err != nil {
			log.Printf("Warning: failed to load existing collection: %v", err)
		}
		return nil
	}

	// 创建新集合 - 原生混合搜索 schema
	schema := entity.NewSchema().
		WithName(vdb.collectionName).
		WithDescription("Pictures RAG vector collection with native hybrid search support").
		WithAutoID(true).
		WithField(entity.NewField().WithName("id").WithDataType(entity.FieldTypeInt64).WithIsPrimaryKey(true).WithIsAutoID(true)).
		WithField(entity.NewField().WithName("image_id").WithDataType(entity.FieldTypeVarChar).WithMaxLength(255)).
		WithField(entity.NewField().WithName("text_dense").WithDataType(entity.FieldTypeFloatVector).WithDim(512)).
		WithField(entity.NewField().WithName("image_dense").WithDataType(entity.FieldTypeFloatVector).WithDim(512)).
		WithField(entity.NewField().WithName("text_content").WithDataType(entity.FieldTypeVarChar).WithMaxLength(2000)).
		WithField(entity.NewField().WithName("file_name").WithDataType(entity.FieldTypeVarChar).WithMaxLength(255)).
		WithField(entity.NewField().WithName("display_name").WithDataType(entity.FieldTypeVarChar).WithMaxLength(500)).
		WithField(entity.NewField().WithName("description").WithDataType(entity.FieldTypeVarChar).WithMaxLength(1000)).
		WithField(entity.NewField().WithName("tags").WithDataType(entity.FieldTypeVarChar).WithMaxLength(500)).
		WithField(entity.NewField().WithName("user_notes").WithDataType(entity.FieldTypeVarChar).WithMaxLength(1000)).
		WithField(entity.NewField().WithName("upload_time").WithDataType(entity.FieldTypeInt64))

	// 创建集合
	err = vdb.client.CreateCollection(ctx, schema, entity.DefaultShardNumber)
	if err != nil {
		return fmt.Errorf("failed to create collection: %w", err)
	}

	// 创建向量字段的索引
	denseIndexParams, err := entity.NewIndexIvfFlat(entity.L2, 1024)
	if err != nil {
		return fmt.Errorf("failed to create dense index params: %w", err)
	}
	err = vdb.client.CreateIndex(ctx, vdb.collectionName, "text_dense", denseIndexParams, false)
	if err != nil {
		return fmt.Errorf("failed to create text_dense vector index: %w", err)
	}

	// 创建image_dense向量字段的索引
	err = vdb.client.CreateIndex(ctx, vdb.collectionName, "image_dense", denseIndexParams, false)
	if err != nil {
		return fmt.Errorf("failed to create image_dense vector index: %w", err)
	}

	// 加载集合到内存
	err = vdb.client.LoadCollection(ctx, vdb.collectionName, false)
	if err != nil {
		return fmt.Errorf("failed to load collection: %w", err)
	}

	log.Printf("Successfully created and loaded collection: %s", vdb.collectionName)
	return nil
}

// InsertVector 插入向量数据 - 支持多向量混合搜索
func (vdb *VectorDB) InsertVector(ctx context.Context, imageRecord *models.ImageRecord, vector []float32) (int64, error) {
	return vdb.InsertVectorEnhanced(ctx, imageRecord, vector, nil)
}

// InsertMultimodalVector 插入多模态向量数据 - 支持文本向量和图片向量
func (vdb *VectorDB) InsertMultimodalVector(ctx context.Context, imageRecord *models.ImageRecord, textVector []float32, imageVector []float32, textContent string) (int64, error) {
	if len(textVector) != 512 {
		return 0, fmt.Errorf("text vector dimension must be 512, got %d", len(textVector))
	}
	if len(imageVector) != 512 {
		return 0, fmt.Errorf("image vector dimension must be 512, got %d", len(imageVector))
	}

	if imageRecord.ID == "" {
		return 0, fmt.Errorf("image record ID cannot be empty")
	}

	// 检查集合是否存在和加载
	exists, err := vdb.client.HasCollection(ctx, vdb.collectionName)
	if err != nil {
		return 0, fmt.Errorf("failed to check collection existence: %w", err)
	}
	if !exists {
		return 0, fmt.Errorf("collection %s does not exist", vdb.collectionName)
	}

	// 准备数据列 - 完整元数据支持
	imageIDColumn := entity.NewColumnVarChar("image_id", []string{imageRecord.ID})
	textDenseColumn := entity.NewColumnFloatVector("text_dense", 512, [][]float32{textVector})
	imageDenseColumn := entity.NewColumnFloatVector("image_dense", 512, [][]float32{imageVector})
	fileNameColumn := entity.NewColumnVarChar("file_name", []string{imageRecord.FileName})

	// 处理文本内容字段
	if textContent == "" {
		// 如果没有提供文本内容，生成默认内容
		textContent = fmt.Sprintf("%s %s %s %s",
			imageRecord.DisplayName,
			imageRecord.Description,
			strings.Join(imageRecord.Tags, " "),
			imageRecord.UserNotes)
	}
	if len(textContent) > 2000 {
		textContent = textContent[:2000]
	}
	textContentColumn := entity.NewColumnVarChar("text_content", []string{textContent})

	// 处理显示名称字段
	displayName := imageRecord.DisplayName
	if len(displayName) > 500 {
		displayName = displayName[:500]
		log.Printf("Warning: display_name truncated for image %s", imageRecord.ID)
	}
	displayNameColumn := entity.NewColumnVarChar("display_name", []string{displayName})

	// 处理描述字段
	description := imageRecord.Description
	if len(description) > 1000 {
		description = description[:1000]
		log.Printf("Warning: description truncated for image %s", imageRecord.ID)
	}
	descriptionColumn := entity.NewColumnVarChar("description", []string{description})

	// 处理标签字段
	tags := strings.Join(imageRecord.Tags, ",")
	if len(tags) > 500 {
		tags = tags[:500]
		log.Printf("Warning: tags truncated for image %s", imageRecord.ID)
	}
	tagsColumn := entity.NewColumnVarChar("tags", []string{tags})

	// 处理用户备注字段
	userNotes := imageRecord.UserNotes
	if len(userNotes) > 1000 {
		userNotes = userNotes[:1000]
		log.Printf("Warning: user_notes truncated for image %s", imageRecord.ID)
	}
	userNotesColumn := entity.NewColumnVarChar("user_notes", []string{userNotes})

	// 处理上传时间字段
	uploadTime := imageRecord.UploadTime.Unix()
	uploadTimeColumn := entity.NewColumnInt64("upload_time", []int64{uploadTime})

	// 插入数据 - 包含所有字段和多个向量
	_, err = vdb.client.Insert(ctx, vdb.collectionName, "",
		imageIDColumn, textDenseColumn, imageDenseColumn,
		textContentColumn, fileNameColumn, displayNameColumn,
		descriptionColumn, tagsColumn, userNotesColumn, uploadTimeColumn)
	if err != nil {
		return 0, fmt.Errorf("failed to insert multimodal vectors for image %s: %w", imageRecord.ID, err)
	}

	// 立即刷新数据，使其可搜索
	err = vdb.client.Flush(ctx, vdb.collectionName, false)
	if err != nil {
		log.Printf("Warning: failed to flush collection after insert: %v", err)
		// 不返回错误，因为数据已经插入成功
	}

	log.Printf("Successfully inserted multimodal vectors for image: %s", imageRecord.ID)
	return 1, nil
}

// InsertVectorEnhanced 增强版向量插入 - 支持多种向量类型
func (vdb *VectorDB) InsertVectorEnhanced(ctx context.Context, imageRecord *models.ImageRecord, denseVector []float32, multimodalVector []float32) (int64, error) {
	if len(denseVector) != 512 {
		return 0, fmt.Errorf("dense vector dimension must be 512, got %d", len(denseVector))
	}

	if imageRecord.ID == "" {
		return 0, fmt.Errorf("image record ID cannot be empty")
	}

	// 检查集合是否存在和加载
	exists, err := vdb.client.HasCollection(ctx, vdb.collectionName)
	if err != nil {
		return 0, fmt.Errorf("failed to check collection existence: %w", err)
	}
	if !exists {
		return 0, fmt.Errorf("collection %s does not exist", vdb.collectionName)
	}

	// 准备数据列 - 完整元数据支持
	imageIDColumn := entity.NewColumnVarChar("image_id", []string{imageRecord.ID})
	denseVectorColumn := entity.NewColumnFloatVector("text_dense", 512, [][]float32{denseVector})
	fileNameColumn := entity.NewColumnVarChar("file_name", []string{imageRecord.FileName})

	// 处理多模态向量（如果提供）
	var multimodalVectorColumn entity.Column
	if multimodalVector != nil && len(multimodalVector) == 512 {
		multimodalVectorColumn = entity.NewColumnFloatVector("image_dense", 512, [][]float32{multimodalVector})
	} else {
		// 使用密集向量作为默认多模态向量
		multimodalVectorColumn = entity.NewColumnFloatVector("image_dense", 512, [][]float32{denseVector})
	}

	// 处理文本内容（用于稀疏向量搜索）
	textContent := fmt.Sprintf("%s %s %s %s",
		imageRecord.DisplayName,
		imageRecord.Description,
		strings.Join(imageRecord.Tags, " "),
		imageRecord.UserNotes)
	if len(textContent) > 2000 {
		textContent = textContent[:2000]
	}
	textContentColumn := entity.NewColumnVarChar("text_content", []string{textContent})

	// 处理显示名称字段
	displayName := imageRecord.DisplayName
	if len(displayName) > 500 {
		displayName = displayName[:500]
		log.Printf("Warning: display_name truncated for image %s", imageRecord.ID)
	}
	if displayName == "" {
		displayName = imageRecord.FileName // 使用文件名作为默认显示名称
	}
	displayNameColumn := entity.NewColumnVarChar("display_name", []string{displayName})

	// 处理描述字段，确保不超过最大长度
	description := imageRecord.Description
	if len(description) > 1000 {
		description = description[:1000]
		log.Printf("Warning: description truncated for image %s", imageRecord.ID)
	}
	descriptionColumn := entity.NewColumnVarChar("description", []string{description})

	// 处理标签字段
	tags := strings.Join(imageRecord.Tags, ",")
	if len(tags) > 500 {
		tags = tags[:500]
		log.Printf("Warning: tags truncated for image %s", imageRecord.ID)
	}
	tagsColumn := entity.NewColumnVarChar("tags", []string{tags})

	// 处理用户备注字段
	userNotes := imageRecord.UserNotes
	if len(userNotes) > 1000 {
		userNotes = userNotes[:1000]
		log.Printf("Warning: user_notes truncated for image %s", imageRecord.ID)
	}
	userNotesColumn := entity.NewColumnVarChar("user_notes", []string{userNotes})

	// 处理上传时间字段
	uploadTime := imageRecord.UploadTime.Unix()
	uploadTimeColumn := entity.NewColumnInt64("upload_time", []int64{uploadTime})

	// 插入数据 - 包含所有字段和多个向量
	_, err = vdb.client.Insert(ctx, vdb.collectionName, "",
		imageIDColumn, denseVectorColumn, multimodalVectorColumn,
		textContentColumn, fileNameColumn, displayNameColumn,
		descriptionColumn, tagsColumn, userNotesColumn, uploadTimeColumn)
	if err != nil {
		return 0, fmt.Errorf("failed to insert vector for image %s: %w", imageRecord.ID, err)
	}

	// 立即刷新数据，使其可搜索
	err = vdb.client.Flush(ctx, vdb.collectionName, false)
	if err != nil {
		log.Printf("Warning: failed to flush collection after insert: %v", err)
		// 不返回错误，因为数据已经插入成功
	}

	log.Printf("Successfully inserted vector for image: %s", imageRecord.ID)

	// 返回成功标记
	return 1, nil
}

// SearchMultimodal 多模态综合搜索 - 支持文本匹配、文本向量、图片向量多路召回
func (vdb *VectorDB) SearchMultimodal(ctx context.Context, req *models.MultimodalSearchRequest, textVector []float32, imageVector []float32) ([]models.ImageSearchResult, error) {
	start := time.Now()

	// 验证请求参数
	if req.Query == "" {
		return nil, fmt.Errorf("query cannot be empty")
	}

	// 设置默认值
	if req.Limit <= 0 || req.Limit > 100 {
		req.Limit = 20
	}
	if req.MinScore <= 0 {
		req.MinScore = 0.3
	}

	// 设置默认搜索策略和权重
	if !req.UseTextMatching && !req.UseTextVector && !req.UseImageVector {
		// 默认启用所有搜索方式
		req.UseTextMatching = true
		req.UseTextVector = true
		req.UseImageVector = true
	}

	// 标准化权重
	totalWeight := req.TextMatchingWeight + req.TextVectorWeight + req.ImageVectorWeight
	if totalWeight == 0 {
		// 默认权重分配
		if req.UseTextMatching {
			req.TextMatchingWeight = 0.2
		}
		if req.UseTextVector {
			req.TextVectorWeight = 0.4
		}
		if req.UseImageVector {
			req.ImageVectorWeight = 0.4
		}
		totalWeight = req.TextMatchingWeight + req.TextVectorWeight + req.ImageVectorWeight
	}

	// 权重标准化
	if totalWeight > 0 {
		req.TextMatchingWeight /= totalWeight
		req.TextVectorWeight /= totalWeight
		req.ImageVectorWeight /= totalWeight
	}

	// 设置默认合并方法
	if req.CombineMethod == "" {
		req.CombineMethod = "weighted"
	}

	var allResults []models.ImageSearchResult
	var textMatchResults []models.ImageSearchResult
	var textVectorResults []models.ImageSearchResult
	var imageVectorResults []models.ImageSearchResult

	// 1. 文本匹配搜索
	if req.UseTextMatching && req.TextMatchingWeight > 0 {
		textResults, err := vdb.searchByTextMatching(ctx, req.Query, req.TextMatchingFields, req.Limit*2)
		if err != nil {
			log.Printf("Text matching search failed: %v", err)
		} else {
			textMatchResults = textResults
			log.Printf("Text matching found %d results", len(textResults))
		}
	}

	// 2. 文本向量搜索
	if req.UseTextVector && req.TextVectorWeight > 0 && len(textVector) == 512 {
		textVecResults, err := vdb.searchByVector(ctx, "text_dense", textVector, req.Limit*2)
		if err != nil {
			log.Printf("Text vector search failed: %v", err)
		} else {
			textVectorResults = textVecResults
			log.Printf("Text vector search found %d results", len(textVecResults))
		}
	}

	// 3. 图片向量搜索
	if req.UseImageVector && req.ImageVectorWeight > 0 && len(imageVector) == 512 {
		imageVecResults, err := vdb.searchByVector(ctx, "image_dense", imageVector, req.Limit*2)
		if err != nil {
			log.Printf("Image vector search failed: %v", err)
		} else {
			imageVectorResults = imageVecResults
			log.Printf("Image vector search found %d results", len(imageVecResults))
		}
	}

	// 4. 合并结果
	switch req.CombineMethod {
	case "rrf":
		allResults = vdb.combineResultsRRF(textMatchResults, textVectorResults, imageVectorResults, req.RerankK)
	case "max":
		allResults = vdb.combineResultsMax(textMatchResults, textVectorResults, imageVectorResults,
			req.TextMatchingWeight, req.TextVectorWeight, req.ImageVectorWeight)
	case "avg":
		allResults = vdb.combineResultsAvg(textMatchResults, textVectorResults, imageVectorResults,
			req.TextMatchingWeight, req.TextVectorWeight, req.ImageVectorWeight)
	default: // "weighted"
		allResults = vdb.combineResultsWeighted(textMatchResults, textVectorResults, imageVectorResults,
			req.TextMatchingWeight, req.TextVectorWeight, req.ImageVectorWeight)
	}

	// 5. 过滤和排序
	var finalResults []models.ImageSearchResult
	for _, result := range allResults {
		if result.Score >= req.MinScore {
			finalResults = append(finalResults, result)
		}
	}

	// 按分数排序并限制结果数量
	vdb.sortByScore(finalResults)
	if len(finalResults) > req.Limit {
		finalResults = finalResults[:req.Limit]
	}

	log.Printf("Multimodal search completed in %v, returned %d results",
		time.Since(start), len(finalResults))

	return finalResults, nil
}

// 内部辅助方法实现

// searchByTextMatching 文本匹配搜索 - 简化实现
func (vdb *VectorDB) searchByTextMatching(ctx context.Context, query string, fields []string, limit int) ([]models.ImageSearchResult, error) {
	// TODO: 实现真正的文本匹配查询
	log.Printf("Text matching search for query: %s, fields: %v (simplified implementation)", query, fields)
	return []models.ImageSearchResult{}, nil
}

// searchByVector 向量搜索
func (vdb *VectorDB) searchByVector(ctx context.Context, vectorField string, queryVector []float32, limit int) ([]models.ImageSearchResult, error) {
	// 构建搜索参数
	searchParams, err := entity.NewIndexIvfFlatSearchParam(64)
	if err != nil {
		return nil, fmt.Errorf("failed to create search params: %w", err)
	}

	// 执行向量搜索
	result, err := vdb.client.Search(ctx, vdb.collectionName, []string{}, "", []string{
		"image_id", "file_name", "display_name", "description", "tags", "user_notes", "upload_time",
	}, []entity.Vector{entity.FloatVector(queryVector)}, vectorField, entity.L2, limit, searchParams)
	if err != nil {
		return nil, fmt.Errorf("vector search failed: %w", err)
	}

	return vdb.convertSearchResultToImageResults(result), nil
}

// convertSearchResultToImageResults 将搜索结果转换为ImageSearchResult切片
func (vdb *VectorDB) convertSearchResultToImageResults(result []client.SearchResult) []models.ImageSearchResult {
	var imageResults []models.ImageSearchResult

	for _, searchResult := range result {
		for i := 0; i < searchResult.ResultCount; i++ {
			var imageRecord models.ImageRecord
			// 简化实现，基本字段提取
			if searchResult.IDs != nil {
				if idCol, ok := searchResult.IDs.(*entity.ColumnInt64); ok && i < len(idCol.Data()) {
					imageRecord.ID = fmt.Sprintf("%d", idCol.Data()[i])
				}
			}

			score := float32(0.0)
			if i < len(searchResult.Scores) {
				distance := searchResult.Scores[i]
				score = 1.0 / (1.0 + distance)
			}

			imageResults = append(imageResults, models.ImageSearchResult{
				ImageRecord: imageRecord,
				Score:       score,
			})
		}
	}

	return imageResults
}

// combineResultsRRF 使用Reciprocal Rank Fusion (RRF)合并结果
func (vdb *VectorDB) combineResultsRRF(textMatchResults, textVectorResults, imageVectorResults []models.ImageSearchResult, rerankK int) []models.ImageSearchResult {
	// TODO: 实现RRF合并逻辑
	return []models.ImageSearchResult{}
}

// combineResultsMax 使用最大分数合并结果
func (vdb *VectorDB) combineResultsMax(textMatchResults, textVectorResults, imageVectorResults []models.ImageSearchResult,
	textMatchingWeight, textVectorWeight, imageVectorWeight float32) []models.ImageSearchResult {
	// TODO: 实现最大分数合并逻辑
	return []models.ImageSearchResult{}
}

// combineResultsAvg 使用平均分数合并结果
func (vdb *VectorDB) combineResultsAvg(textMatchResults, textVectorResults, imageVectorResults []models.ImageSearchResult,
	textMatchingWeight, textVectorWeight, imageVectorWeight float32) []models.ImageSearchResult {
	// TODO: 实现平均分数合并逻辑
	return []models.ImageSearchResult{}
}

// combineResultsWeighted 使用加权分数合并结果
func (vdb *VectorDB) combineResultsWeighted(textMatchResults, textVectorResults, imageVectorResults []models.ImageSearchResult,
	textMatchingWeight, textVectorWeight, imageVectorWeight float32) []models.ImageSearchResult {
	// TODO: 实现加权分数合并逻辑
	return []models.ImageSearchResult{}
}

// sortByScore 按分数对结果进行排序
func (vdb *VectorDB) sortByScore(results []models.ImageSearchResult) {
	n := len(results)
	for i := 0; i < n-1; i++ {
		for j := 0; j < n-i-1; j++ {
			if results[j].Score < results[j+1].Score {
				results[j], results[j+1] = results[j+1], results[j]
			}
		}
	}
}

// SearchVectors 搜索相似向量
func (vdb *VectorDB) SearchVectors(ctx context.Context, queryVector []float32, limit int) ([]models.ImageSearchResult, error) {
	if len(queryVector) != 512 {
		return nil, fmt.Errorf("query vector dimension must be 512, got %d", len(queryVector))
	}

	if limit <= 0 {
		limit = 10
	}

	// 检查集合是否已加载
	loaded, err := vdb.client.GetLoadState(ctx, vdb.collectionName, []string{})
	if err != nil {
		return nil, fmt.Errorf("failed to check collection load state: %w", err)
	}

	if loaded != entity.LoadStateLoaded {
		// 如果未加载，先加载集合
		err = vdb.client.LoadCollection(ctx, vdb.collectionName, false)
		if err != nil {
			return nil, fmt.Errorf("failed to load collection: %w", err)
		}
		log.Printf("Collection %s loaded for search", vdb.collectionName)
	}

	// 准备搜索参数
	searchParam, err := entity.NewIndexIvfFlatSearchParam(16) // nprobe
	if err != nil {
		return nil, fmt.Errorf("failed to create search params: %w", err)
	}

	// 准备查询向量
	vectors := []entity.Vector{
		entity.FloatVector(queryVector),
	}

	// 指定返回字段 - 包含所有元数据
	outputFields := []string{"image_id", "file_name", "display_name", "description", "tags", "user_notes", "upload_time"}

	// 执行搜索
	searchResult, err := vdb.client.Search(
		ctx,
		vdb.collectionName,
		[]string{}, // 分区名称（空表示所有分区）
		"",         // 过滤表达式
		outputFields,
		vectors,
		"text_dense", // 向量字段名
		entity.L2,
		limit,
		searchParam,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to search vectors: %w", err)
	}

	// 解析搜索结果 - 实用的方法
	var results []models.ImageSearchResult

	for i, result := range searchResult {
		log.Printf("Processing search result %d with %d hits", i, result.ResultCount)

		for j := 0; j < result.ResultCount; j++ {
			// 获取相似度分数
			score := result.Scores[j]

			// 尝试从结果中获取实际数据 - 完整元数据解析
			var imageID, fileName, displayName, description, tags, userNotes string
			var uploadTime int64

			// 安全地尝试解析返回字段
			defer func() {
				if r := recover(); r != nil {
					log.Printf("Recovered from panic while parsing search results: %v", r)
				}
			}()

			// 尝试获取字段数据 - 增强版解析
			if len(result.Fields) > 0 {
				for _, field := range result.Fields {
					if field != nil {
						fieldName := field.Name()
						switch fieldName {
						case "image_id":
							if col, ok := field.(*entity.ColumnVarChar); ok {
								if data := col.Data(); j < len(data) {
									imageID = data[j]
								}
							}
						case "file_name":
							if col, ok := field.(*entity.ColumnVarChar); ok {
								if data := col.Data(); j < len(data) {
									fileName = data[j]
								}
							}
						case "display_name":
							if col, ok := field.(*entity.ColumnVarChar); ok {
								if data := col.Data(); j < len(data) {
									displayName = data[j]
								}
							}
						case "description":
							if col, ok := field.(*entity.ColumnVarChar); ok {
								if data := col.Data(); j < len(data) {
									description = data[j]
								}
							}
						case "tags":
							if col, ok := field.(*entity.ColumnVarChar); ok {
								if data := col.Data(); j < len(data) {
									tags = data[j]
								}
							}
						case "user_notes":
							if col, ok := field.(*entity.ColumnVarChar); ok {
								if data := col.Data(); j < len(data) {
									userNotes = data[j]
								}
							}
						case "upload_time":
							if col, ok := field.(*entity.ColumnInt64); ok {
								if data := col.Data(); j < len(data) {
									uploadTime = data[j]
								}
							}
						}
					}
				}
			}

			// 如果没有获取到 image_id，使用占位符
			if imageID == "" {
				imageID = fmt.Sprintf("vector_result_%d_%d", i, j)
				log.Printf("Using placeholder image_id for result %d_%d", i, j)
			}

			// 解析标签字符串为切片
			var tagSlice []string
			if tags != "" {
				tagSlice = strings.Split(tags, ",")
				// 清理标签中的空白字符
				for i := range tagSlice {
					tagSlice[i] = strings.TrimSpace(tagSlice[i])
				}
			}

			// 创建搜索结果对象 - 完整元数据
			imageResult := models.ImageSearchResult{
				ImageRecord: models.ImageRecord{
					ID:          imageID,
					DisplayName: displayName,
					FileName:    fileName,
					Description: description,
					Tags:        tagSlice,
					UserNotes:   userNotes,
					UploadTime:  time.Unix(uploadTime, 0),
					// 其他字段如文件路径等将在 RAG 服务中从存储中填充
				},
				Score: score,
			}

			results = append(results, imageResult)
			log.Printf("Added vector search result: image_id=%s, file_name=%s, score=%.4f", imageID, fileName, score)
		}
	}

	log.Printf("Vector search completed: found %d results for query", len(results))
	return results, nil
}

// DeleteVector 删除向量
func (vdb *VectorDB) DeleteVector(ctx context.Context, imageID string) error {
	if imageID == "" {
		return fmt.Errorf("image ID cannot be empty")
	}

	// 检查集合是否存在
	exists, err := vdb.client.HasCollection(ctx, vdb.collectionName)
	if err != nil {
		return fmt.Errorf("failed to check collection existence: %w", err)
	}
	if !exists {
		return fmt.Errorf("collection %s does not exist", vdb.collectionName)
	}

	// 使用表达式删除特定图片的向量
	expr := fmt.Sprintf("image_id == \"%s\"", imageID)

	err = vdb.client.Delete(ctx, vdb.collectionName, "", expr)
	if err != nil {
		return fmt.Errorf("failed to delete vector for image %s: %w", imageID, err)
	}

	// 刷新数据，确保删除生效
	err = vdb.client.Flush(ctx, vdb.collectionName, false)
	if err != nil {
		log.Printf("Warning: failed to flush collection after delete: %v", err)
	}

	log.Printf("Successfully deleted vector for image: %s", imageID)
	return nil
}

// Close 关闭数据库连接
func (vdb *VectorDB) Close() {
	if vdb.client != nil {
		vdb.client.Close()
		log.Println("Vector database connection closed")
	}
}

// GetCollectionInfo 获取集合信息
func (vdb *VectorDB) GetCollectionInfo(ctx context.Context) (*entity.Collection, error) {
	exists, err := vdb.client.HasCollection(ctx, vdb.collectionName)
	if err != nil {
		return nil, fmt.Errorf("failed to check collection existence: %w", err)
	}
	if !exists {
		return nil, fmt.Errorf("collection %s does not exist", vdb.collectionName)
	}

	collection, err := vdb.client.DescribeCollection(ctx, vdb.collectionName)
	if err != nil {
		return nil, fmt.Errorf("failed to describe collection: %w", err)
	}

	return collection, nil
}

// GetVectorCount 获取集合中的向量数量
func (vdb *VectorDB) GetVectorCount(ctx context.Context) (int64, error) {
	exists, err := vdb.client.HasCollection(ctx, vdb.collectionName)
	if err != nil {
		return 0, fmt.Errorf("failed to check collection existence: %w", err)
	}
	if !exists {
		return 0, fmt.Errorf("collection %s does not exist", vdb.collectionName)
	}

	// 获取集合统计信息
	stats, err := vdb.client.GetCollectionStatistics(ctx, vdb.collectionName)
	if err != nil {
		return 0, fmt.Errorf("failed to get collection statistics: %w", err)
	}

	// 从统计信息中提取行数 - 完整实现
	if len(stats) > 0 {
		// 解析统计数据获取实际行数
		// Milvus统计信息通常以map[string]string格式返回
		for key, value := range stats {
			if key == "row_count" {
				if count, err := strconv.ParseInt(value, 10, 64); err == nil {
					log.Printf("Collection %s contains %d vectors", vdb.collectionName, count)
					return count, nil
				}
			}
		}
		log.Printf("Collection statistics retrieved but row_count not found: %+v", stats)
		return 0, nil
	}

	return 0, fmt.Errorf("no statistics available for collection")
}

// HealthCheck 检查向量数据库健康状态
func (vdb *VectorDB) HealthCheck(ctx context.Context) error {
	// 检查连接状态
	if vdb.client == nil {
		return fmt.Errorf("vector database client is nil")
	}

	// 检查集合是否存在
	exists, err := vdb.client.HasCollection(ctx, vdb.collectionName)
	if err != nil {
		return fmt.Errorf("failed to check collection existence: %w", err)
	}
	if !exists {
		return fmt.Errorf("collection %s does not exist", vdb.collectionName)
	}

	// 检查集合是否已加载
	loaded, err := vdb.client.GetLoadState(ctx, vdb.collectionName, []string{})
	if err != nil {
		return fmt.Errorf("failed to check collection load state: %w", err)
	}
	if loaded != entity.LoadStateLoaded {
		return fmt.Errorf("collection %s is not loaded (state: %v)", vdb.collectionName, loaded)
	}

	// 获取集合统计信息来验证可用性
	_, err = vdb.client.GetCollectionStatistics(ctx, vdb.collectionName)
	if err != nil {
		return fmt.Errorf("failed to get collection statistics: %w", err)
	}

	log.Printf("Vector database health check passed for collection: %s", vdb.collectionName)
	return nil
}

// BatchInsertVectors 批量插入向量数据
func (vdb *VectorDB) BatchInsertVectors(ctx context.Context, imageRecords []models.ImageRecord, vectors [][]float32) error {
	if len(imageRecords) != len(vectors) {
		return fmt.Errorf("imageRecords length (%d) must match vectors length (%d)", len(imageRecords), len(vectors))
	}

	if len(imageRecords) == 0 {
		return fmt.Errorf("no data to insert")
	}

	// 验证所有向量维度
	for i, vector := range vectors {
		if len(vector) != 512 {
			return fmt.Errorf("vector %d dimension must be 512, got %d", i, len(vector))
		}
	}

	// 检查集合是否存在
	exists, err := vdb.client.HasCollection(ctx, vdb.collectionName)
	if err != nil {
		return fmt.Errorf("failed to check collection existence: %w", err)
	}
	if !exists {
		return fmt.Errorf("collection %s does not exist", vdb.collectionName)
	}

	// 准备批量数据
	imageIDs := make([]string, len(imageRecords))
	fileNames := make([]string, len(imageRecords))
	displayNames := make([]string, len(imageRecords))
	descriptions := make([]string, len(imageRecords))
	tagsArray := make([]string, len(imageRecords))
	userNotesArray := make([]string, len(imageRecords))
	uploadTimes := make([]int64, len(imageRecords))

	for i, record := range imageRecords {
		imageIDs[i] = record.ID
		fileNames[i] = record.FileName

		// 处理显示名称
		displayName := record.DisplayName
		if len(displayName) > 500 {
			displayName = displayName[:500]
		}
		if displayName == "" {
			displayName = record.FileName
		}
		displayNames[i] = displayName

		// 处理描述
		description := record.Description
		if len(description) > 1000 {
			description = description[:1000]
		}
		descriptions[i] = description

		// 处理标签
		tags := strings.Join(record.Tags, ",")
		if len(tags) > 500 {
			tags = tags[:500]
		}
		tagsArray[i] = tags

		// 处理用户备注
		userNotes := record.UserNotes
		if len(userNotes) > 1000 {
			userNotes = userNotes[:1000]
		}
		userNotesArray[i] = userNotes

		// 处理上传时间
		uploadTimes[i] = record.UploadTime.Unix()
	}

	// 创建列数据
	imageIDColumn := entity.NewColumnVarChar("image_id", imageIDs)
	vectorColumn := entity.NewColumnFloatVector("vector", 512, vectors)
	fileNameColumn := entity.NewColumnVarChar("file_name", fileNames)
	displayNameColumn := entity.NewColumnVarChar("display_name", displayNames)
	descriptionColumn := entity.NewColumnVarChar("description", descriptions)
	tagsColumn := entity.NewColumnVarChar("tags", tagsArray)
	userNotesColumn := entity.NewColumnVarChar("user_notes", userNotesArray)
	uploadTimeColumn := entity.NewColumnInt64("upload_time", uploadTimes)

	// 批量插入数据
	_, err = vdb.client.Insert(ctx, vdb.collectionName, "",
		imageIDColumn, vectorColumn, fileNameColumn, displayNameColumn,
		descriptionColumn, tagsColumn, userNotesColumn, uploadTimeColumn)
	if err != nil {
		return fmt.Errorf("failed to batch insert vectors: %w", err)
	}

	// 刷新数据
	err = vdb.client.Flush(ctx, vdb.collectionName, false)
	if err != nil {
		log.Printf("Warning: failed to flush collection after batch insert: %v", err)
	}

	log.Printf("Successfully batch inserted %d vectors", len(imageRecords))
	return nil
}

// SearchVectorsWithFilter 带过滤条件的向量搜索
func (vdb *VectorDB) SearchVectorsWithFilter(ctx context.Context, queryVector []float32, limit int, filter string) ([]models.ImageSearchResult, error) {
	if len(queryVector) != 512 {
		return nil, fmt.Errorf("query vector dimension must be 512, got %d", len(queryVector))
	}

	if limit <= 0 {
		limit = 10
	}

	// 检查集合是否已加载
	loaded, err := vdb.client.GetLoadState(ctx, vdb.collectionName, []string{})
	if err != nil {
		return nil, fmt.Errorf("failed to check collection load state: %w", err)
	}

	if loaded != entity.LoadStateLoaded {
		err = vdb.client.LoadCollection(ctx, vdb.collectionName, false)
		if err != nil {
			return nil, fmt.Errorf("failed to load collection: %w", err)
		}
	}

	// 准备搜索参数
	searchParam, err := entity.NewIndexIvfFlatSearchParam(16)
	if err != nil {
		return nil, fmt.Errorf("failed to create search params: %w", err)
	}

	vectors := []entity.Vector{entity.FloatVector(queryVector)}
	outputFields := []string{"image_id", "file_name", "display_name", "description", "tags", "user_notes", "upload_time"}

	// 执行带过滤条件的搜索
	searchResult, err := vdb.client.Search(
		ctx,
		vdb.collectionName,
		[]string{}, // 分区名称
		filter,     // 过滤表达式
		outputFields,
		vectors,
		"text_dense",
		entity.L2,
		limit,
		searchParam,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to search vectors with filter: %w", err)
	}

	// 解析结果（复用现有逻辑）
	var results []models.ImageSearchResult
	for i, result := range searchResult {
		for j := 0; j < result.ResultCount; j++ {
			score := result.Scores[j]
			var imageID, fileName, displayName, description, tags, userNotes string
			var uploadTime int64

			// 解析字段数据
			if len(result.Fields) > 0 {
				for _, field := range result.Fields {
					if field != nil {
						fieldName := field.Name()
						switch fieldName {
						case "image_id":
							if col, ok := field.(*entity.ColumnVarChar); ok {
								if data := col.Data(); j < len(data) {
									imageID = data[j]
								}
							}
						case "file_name":
							if col, ok := field.(*entity.ColumnVarChar); ok {
								if data := col.Data(); j < len(data) {
									fileName = data[j]
								}
							}
						case "display_name":
							if col, ok := field.(*entity.ColumnVarChar); ok {
								if data := col.Data(); j < len(data) {
									displayName = data[j]
								}
							}
						case "description":
							if col, ok := field.(*entity.ColumnVarChar); ok {
								if data := col.Data(); j < len(data) {
									description = data[j]
								}
							}
						case "tags":
							if col, ok := field.(*entity.ColumnVarChar); ok {
								if data := col.Data(); j < len(data) {
									tags = data[j]
								}
							}
						case "user_notes":
							if col, ok := field.(*entity.ColumnVarChar); ok {
								if data := col.Data(); j < len(data) {
									userNotes = data[j]
								}
							}
						case "upload_time":
							if col, ok := field.(*entity.ColumnInt64); ok {
								if data := col.Data(); j < len(data) {
									uploadTime = data[j]
								}
							}
						}
					}
				}
			}

			if imageID == "" {
				imageID = fmt.Sprintf("filtered_result_%d_%d", i, j)
			}

			var tagSlice []string
			if tags != "" {
				tagSlice = strings.Split(tags, ",")
				for k := range tagSlice {
					tagSlice[k] = strings.TrimSpace(tagSlice[k])
				}
			}

			imageResult := models.ImageSearchResult{
				ImageRecord: models.ImageRecord{
					ID:          imageID,
					DisplayName: displayName,
					FileName:    fileName,
					Description: description,
					Tags:        tagSlice,
					UserNotes:   userNotes,
					UploadTime:  time.Unix(uploadTime, 0),
				},
				Score: score,
			}

			results = append(results, imageResult)
		}
	}

	log.Printf("Vector search with filter completed: found %d results", len(results))
	return results, nil
}

// UpdateVector 更新向量数据
func (vdb *VectorDB) UpdateVector(ctx context.Context, imageRecord *models.ImageRecord, vector []float32) error {
	// Milvus 2.x 中通常使用删除+插入的方式来更新数据
	// 首先删除旧的向量
	err := vdb.DeleteVector(ctx, imageRecord.ID)
	if err != nil {
		log.Printf("Warning: failed to delete old vector for update: %v", err)
		// 继续执行插入操作
	}

	// 插入新的向量
	_, err = vdb.InsertVector(ctx, imageRecord, vector)
	if err != nil {
		return fmt.Errorf("failed to insert updated vector: %w", err)
	}

	log.Printf("Successfully updated vector for image: %s", imageRecord.ID)
	return nil
}

// GetVectorByImageID 根据图片ID获取向量
func (vdb *VectorDB) GetVectorByImageID(ctx context.Context, imageID string) (*models.ImageRecord, error) {
	if imageID == "" {
		return nil, fmt.Errorf("image ID cannot be empty")
	}

	// 检查集合是否已加载
	loaded, err := vdb.client.GetLoadState(ctx, vdb.collectionName, []string{})
	if err != nil {
		return nil, fmt.Errorf("failed to check collection load state: %w", err)
	}

	if loaded != entity.LoadStateLoaded {
		err = vdb.client.LoadCollection(ctx, vdb.collectionName, false)
		if err != nil {
			return nil, fmt.Errorf("failed to load collection: %w", err)
		}
	}

	// 构建查询表达式
	expr := fmt.Sprintf("image_id == \"%s\"", imageID)
	outputFields := []string{"image_id", "file_name", "display_name", "description", "tags", "user_notes", "upload_time"}

	// 执行查询
	queryResult, err := vdb.client.Query(ctx, vdb.collectionName, []string{}, expr, outputFields)
	if err != nil {
		return nil, fmt.Errorf("failed to query vector by image ID: %w", err)
	}

	if queryResult == nil || len(queryResult) == 0 {
		return nil, fmt.Errorf("no vector found for image ID: %s", imageID)
	}

	// 解析查询结果
	var imageRecord models.ImageRecord
	found := false

	for _, field := range queryResult {
		if field != nil && field.Len() > 0 {
			fieldName := field.Name()
			switch fieldName {
			case "image_id":
				if col, ok := field.(*entity.ColumnVarChar); ok {
					if data := col.Data(); len(data) > 0 {
						imageRecord.ID = data[0]
						found = true
					}
				}
			case "file_name":
				if col, ok := field.(*entity.ColumnVarChar); ok {
					if data := col.Data(); len(data) > 0 {
						imageRecord.FileName = data[0]
					}
				}
			case "display_name":
				if col, ok := field.(*entity.ColumnVarChar); ok {
					if data := col.Data(); len(data) > 0 {
						imageRecord.DisplayName = data[0]
					}
				}
			case "description":
				if col, ok := field.(*entity.ColumnVarChar); ok {
					if data := col.Data(); len(data) > 0 {
						imageRecord.Description = data[0]
					}
				}
			case "tags":
				if col, ok := field.(*entity.ColumnVarChar); ok {
					if data := col.Data(); len(data) > 0 && data[0] != "" {
						imageRecord.Tags = strings.Split(data[0], ",")
						for i := range imageRecord.Tags {
							imageRecord.Tags[i] = strings.TrimSpace(imageRecord.Tags[i])
						}
					}
				}
			case "user_notes":
				if col, ok := field.(*entity.ColumnVarChar); ok {
					if data := col.Data(); len(data) > 0 {
						imageRecord.UserNotes = data[0]
					}
				}
			case "upload_time":
				if col, ok := field.(*entity.ColumnInt64); ok {
					if data := col.Data(); len(data) > 0 {
						imageRecord.UploadTime = time.Unix(data[0], 0)
					}
				}
			}
		}
	}

	if !found {
		return nil, fmt.Errorf("failed to parse query result for image ID: %s", imageID)
	}

	return &imageRecord, nil
}

// CompactCollection 压缩集合以优化存储
func (vdb *VectorDB) CompactCollection(ctx context.Context) error {
	exists, err := vdb.client.HasCollection(ctx, vdb.collectionName)
	if err != nil {
		return fmt.Errorf("failed to check collection existence: %w", err)
	}
	if !exists {
		return fmt.Errorf("collection %s does not exist", vdb.collectionName)
	}

	// 执行压缩操作
	compactionID, err := vdb.client.ManualCompaction(ctx, vdb.collectionName, 0)
	if err != nil {
		return fmt.Errorf("failed to start collection compaction: %w", err)
	}

	log.Printf("Started compaction for collection %s with ID: %d", vdb.collectionName, compactionID)
	return nil
}

// GetIndexInfo 获取索引信息
func (vdb *VectorDB) GetIndexInfo(ctx context.Context) ([]entity.Index, error) {
	exists, err := vdb.client.HasCollection(ctx, vdb.collectionName)
	if err != nil {
		return nil, fmt.Errorf("failed to check collection existence: %w", err)
	}
	if !exists {
		return nil, fmt.Errorf("collection %s does not exist", vdb.collectionName)
	}

	indexes, err := vdb.client.DescribeIndex(ctx, vdb.collectionName, "text_dense")
	if err != nil {
		return nil, fmt.Errorf("failed to describe index: %w", err)
	}

	return indexes, nil
}

// EnhancedHybridSearch 增强版混合搜索 - 基于现有SDK能力
func (vdb *VectorDB) EnhancedHybridSearch(ctx context.Context, queryVector []float32, textQuery string, limit int) ([]models.ImageSearchResult, error) {
	if len(queryVector) != 512 {
		return nil, fmt.Errorf("query vector dimension must be 512, got %d", len(queryVector))
	}

	if limit <= 0 {
		limit = 10
	}

	// 1. 执行向量搜索
	vectorResults, err := vdb.SearchVectors(ctx, queryVector, limit*2)
	if err != nil {
		return nil, fmt.Errorf("vector search failed: %w", err)
	}

	// 2. 如果有文本查询，进行文本重排序
	if textQuery != "" {
		vectorResults = vdb.rerankWithText(vectorResults, textQuery)
	}

	// 3. 限制结果数量
	if len(vectorResults) > limit {
		vectorResults = vectorResults[:limit]
	}

	log.Printf("Enhanced hybrid search completed: found %d results", len(vectorResults))
	return vectorResults, nil
}

// HybridSearch 混合搜索 - 使用组合的向量和文本搜索
func (vdb *VectorDB) HybridSearch(ctx context.Context, req *HybridSearchRequest) ([]HybridSearchResult, error) {
	if len(req.QueryVector) != 512 {
		return nil, fmt.Errorf("query vector dimension must be 512, got %d", len(req.QueryVector))
	}

	if req.Limit <= 0 {
		req.Limit = 10
	}

	// 标准化权重
	totalWeight := req.VectorWeight + req.TextWeight
	if totalWeight == 0 {
		req.VectorWeight = 0.7 // 默认向量权重
		req.TextWeight = 0.3   // 默认文本权重
		totalWeight = 1.0
	} else {
		// 标准化权重
		req.VectorWeight = req.VectorWeight / totalWeight
		req.TextWeight = req.TextWeight / totalWeight
	}

	// 1. 执行向量搜索
	var vectorResults []models.ImageSearchResult
	var err error
	if req.Filter != "" {
		vectorResults, err = vdb.SearchVectorsWithFilter(ctx, req.QueryVector, req.Limit*2, req.Filter)
	} else {
		vectorResults, err = vdb.SearchVectors(ctx, req.QueryVector, req.Limit*2)
	}
	if err != nil {
		return nil, fmt.Errorf("vector search failed: %w", err)
	}

	// 2. 转换为混合搜索结果格式
	var hybridResults []HybridSearchResult
	for _, vectorResult := range vectorResults {
		// 计算文本匹配分数
		textScore := vdb.calculateSimpleTextScore(strings.ToLower(req.TextQuery), vectorResult.ImageRecord)

		// 组合分数
		combinedScore := vectorResult.Score*req.VectorWeight + textScore*req.TextWeight

		// 匹配字段检测
		matchedFields := vdb.getMatchedFields(req.TextQuery, vectorResult.ImageRecord)

		hybridResult := HybridSearchResult{
			ImageRecord:   vectorResult.ImageRecord,
			VectorScore:   vectorResult.Score,
			TextScore:     textScore,
			CombinedScore: combinedScore,
			MatchedFields: matchedFields,
		}

		hybridResults = append(hybridResults, hybridResult)
	}

	// 3. 按组合分数排序
	vdb.sortHybridResults(hybridResults)

	// 4. 限制结果数量
	if len(hybridResults) > req.Limit {
		hybridResults = hybridResults[:req.Limit]
	}

	log.Printf("Hybrid search completed: found %d results with vector_weight=%.2f, text_weight=%.2f",
		len(hybridResults), req.VectorWeight, req.TextWeight)
	return hybridResults, nil
}

// getMatchedFields 获取匹配的字段
func (vdb *VectorDB) getMatchedFields(query string, record models.ImageRecord) []string {
	var matchedFields []string
	queryLower := strings.ToLower(query)

	if strings.Contains(strings.ToLower(record.DisplayName), queryLower) {
		matchedFields = append(matchedFields, "display_name")
	}
	if strings.Contains(strings.ToLower(record.Description), queryLower) {
		matchedFields = append(matchedFields, "description")
	}
	for _, tag := range record.Tags {
		if strings.Contains(strings.ToLower(tag), queryLower) {
			matchedFields = append(matchedFields, "tags")
			break
		}
	}
	if strings.Contains(strings.ToLower(record.UserNotes), queryLower) {
		matchedFields = append(matchedFields, "user_notes")
	}

	return matchedFields
}

// sortHybridResults 混合搜索结果排序
func (vdb *VectorDB) sortHybridResults(results []HybridSearchResult) {
	n := len(results)
	for i := 0; i < n-1; i++ {
		for j := 0; j < n-i-1; j++ {
			if results[j].CombinedScore < results[j+1].CombinedScore {
				results[j], results[j+1] = results[j+1], results[j]
			}
		}
	}
}

// rerankWithText 基于文本查询重新排序
func (vdb *VectorDB) rerankWithText(results []models.ImageSearchResult, textQuery string) []models.ImageSearchResult {
	textQueryLower := strings.ToLower(textQuery)

	// 为每个结果计算文本匹配分数并重新计算综合分数
	for i := range results {
		textScore := vdb.calculateSimpleTextScore(textQueryLower, results[i].ImageRecord)
		// 组合向量分数和文本分数
		results[i].Score = results[i].Score*0.7 + textScore*0.3
	}

	// 重新排序
	vdb.sortResults(results)
	return results
}

// calculateSimpleTextScore 计算简单文本匹配分数
func (vdb *VectorDB) calculateSimpleTextScore(query string, record models.ImageRecord) float32 {
	var score float32 = 0

	if strings.Contains(strings.ToLower(record.DisplayName), query) {
		score += 0.4
	}
	if strings.Contains(strings.ToLower(record.Description), query) {
		score += 0.3
	}
	for _, tag := range record.Tags {
		if strings.Contains(strings.ToLower(tag), query) {
			score += 0.2
			break
		}
	}
	if strings.Contains(strings.ToLower(record.UserNotes), query) {
		score += 0.1
	}

	return score
}

// sortResults 结果排序
func (vdb *VectorDB) sortResults(results []models.ImageSearchResult) {
	n := len(results)
	for i := 0; i < n-1; i++ {
		for j := 0; j < n-i-1; j++ {
			if results[j].Score < results[j+1].Score {
				results[j], results[j+1] = results[j+1], results[j]
			}
		}
	}
}

// NativeHybridSearch 原生混合搜索 - 使用Milvus原生HybridSearch API
func (vdb *VectorDB) NativeHybridSearch(ctx context.Context, queryVector []float32, queryText string, queryMultimodalVector []float32, limit int, rerankK int) ([]models.ImageSearchResult, error) {
	if len(queryVector) != 512 {
		return nil, fmt.Errorf("query vector dimension must be 512, got %d", len(queryVector))
	}

	if limit <= 0 {
		limit = 10
	}

	if rerankK <= 0 {
		rerankK = 100
	}

	// 检查集合是否已加载
	loaded, err := vdb.client.GetLoadState(ctx, vdb.collectionName, []string{})
	if err != nil {
		return nil, fmt.Errorf("failed to check collection load state: %w", err)
	}

	if loaded != entity.LoadStateLoaded {
		err = vdb.client.LoadCollection(ctx, vdb.collectionName, false)
		if err != nil {
			return nil, fmt.Errorf("failed to load collection: %w", err)
		}
		log.Printf("Collection %s loaded for native hybrid search", vdb.collectionName)
	}

	// 准备搜索参数
	denseSearchParam, err := entity.NewIndexIvfFlatSearchParam(10) // nprobe
	if err != nil {
		return nil, fmt.Errorf("failed to create dense search params: %w", err)
	}

	// 创建ANN搜索请求
	var subRequests []*client.ANNSearchRequest

	// Request 1: text_dense 向量搜索
	request1 := client.NewANNSearchRequest(
		"text_dense",
		entity.L2,
		"", // 无过滤条件
		[]entity.Vector{entity.FloatVector(queryVector)},
		denseSearchParam,
		limit,
	)
	subRequests = append(subRequests, request1)

	// Request 2: image_dense 向量搜索 (如果提供了多模态向量)
	if queryMultimodalVector != nil && len(queryMultimodalVector) == 512 {
		request2 := client.NewANNSearchRequest(
			"image_dense",
			entity.L2,
			"",
			[]entity.Vector{entity.FloatVector(queryMultimodalVector)},
			denseSearchParam,
			limit,
		)
		subRequests = append(subRequests, request2)
	}

	// 创建 RRF Reranker
	reranker := client.NewRRFReranker()

	// 指定返回字段
	outputFields := []string{"image_id", "file_name", "display_name", "description", "tags", "user_notes", "upload_time"}

	// 执行原生混合搜索
	searchResults, err := vdb.client.HybridSearch(
		ctx,
		vdb.collectionName,
		[]string{}, // 分区名称
		limit,
		outputFields,
		reranker,
		subRequests,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to perform native hybrid search: %w", err)
	}

	// 解析搜索结果
	var results []models.ImageSearchResult

	for i, result := range searchResults {
		log.Printf("Processing native hybrid search result %d with %d hits", i, result.ResultCount)

		for j := 0; j < result.ResultCount; j++ {
			// 获取相似度分数
			score := result.Scores[j]

			// 尝试从结果中获取实际数据
			var imageID, fileName, displayName, description, tags, userNotes string
			var uploadTime int64

			// 安全地尝试解析返回字段
			defer func() {
				if r := recover(); r != nil {
					log.Printf("Recovered from panic while parsing native hybrid search results: %v", r)
				}
			}()

			// 尝试获取字段数据
			if len(result.Fields) > 0 {
				for _, field := range result.Fields {
					if field != nil {
						fieldName := field.Name()
						switch fieldName {
						case "image_id":
							if col, ok := field.(*entity.ColumnVarChar); ok {
								if data := col.Data(); j < len(data) {
									imageID = data[j]
								}
							}
						case "file_name":
							if col, ok := field.(*entity.ColumnVarChar); ok {
								if data := col.Data(); j < len(data) {
									fileName = data[j]
								}
							}
						case "display_name":
							if col, ok := field.(*entity.ColumnVarChar); ok {
								if data := col.Data(); j < len(data) {
									displayName = data[j]
								}
							}
						case "description":
							if col, ok := field.(*entity.ColumnVarChar); ok {
								if data := col.Data(); j < len(data) {
									description = data[j]
								}
							}
						case "tags":
							if col, ok := field.(*entity.ColumnVarChar); ok {
								if data := col.Data(); j < len(data) {
									tags = data[j]
								}
							}
						case "user_notes":
							if col, ok := field.(*entity.ColumnVarChar); ok {
								if data := col.Data(); j < len(data) {
									userNotes = data[j]
								}
							}
						case "upload_time":
							if col, ok := field.(*entity.ColumnInt64); ok {
								if data := col.Data(); j < len(data) {
									uploadTime = data[j]
								}
							}
						}
					}
				}
			}

			// 如果没有获取到 image_id，使用占位符
			if imageID == "" {
				imageID = fmt.Sprintf("native_hybrid_result_%d_%d", i, j)
				log.Printf("Using placeholder image_id for native hybrid result %d_%d", i, j)
			}

			// 解析标签字符串为切片
			var tagSlice []string
			if tags != "" {
				tagSlice = strings.Split(tags, ",")
				// 清理标签中的空白字符
				for i := range tagSlice {
					tagSlice[i] = strings.TrimSpace(tagSlice[i])
				}
			}

			// 创建搜索结果对象
			imageResult := models.ImageSearchResult{
				ImageRecord: models.ImageRecord{
					ID:          imageID,
					DisplayName: displayName,
					FileName:    fileName,
					Description: description,
					Tags:        tagSlice,
					UserNotes:   userNotes,
					UploadTime:  time.Unix(uploadTime, 0),
				},
				Score: score,
			}

			results = append(results, imageResult)
			log.Printf("Added native hybrid search result: image_id=%s, file_name=%s, score=%.4f", imageID, fileName, score)
		}
	}

	log.Printf("Native hybrid search completed: found %d results for query", len(results))
	return results, nil
}

// NativeHybridSearchWithRequest 原生混合搜索 - 使用NativeHybridSearchRequest结构
func (vdb *VectorDB) NativeHybridSearchWithRequest(ctx context.Context, req *NativeHybridSearchRequest) ([]models.ImageSearchResult, error) {
	// 调用现有的原生混合搜索方法
	return vdb.NativeHybridSearch(ctx, req.DenseVector, req.TextQuery, req.MultimodalVector, req.Limit, req.RerankK)
}
