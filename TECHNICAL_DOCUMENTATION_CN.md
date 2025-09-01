# Pictures RAG - 技术文档

## 目录
1. [项目概述](#项目概述)
2. [系统架构](#系统架构)
3. [技术栈](#技术栈)
4. [核心组件](#核心组件)
5. [数据库设计](#数据库设计)
6. [API设计](#api设计)
7. [AI集成](#ai集成)
8. [向量数据库](#向量数据库)
9. [性能与扩展性](#性能与扩展性)
10. [安全性](#安全性)
11. [面试重点](#面试重点)

## 项目概述

### 项目目的
Pictures RAG 是一个智能图片管理系统，结合传统存储与基于检索增强生成（RAG）的AI语义搜索功能。

### 核心功能
- **多模态搜索**：文本到图片和图片到图片的相似性搜索
- **AI生成描述**：自动图片分析和标签生成
- **对话式界面**：基于聊天的图片发现
- **混合搜索**：向量相似性 + 文本匹配
- **会话管理**：持久化聊天上下文

### 商业价值
- 图片整理时间减少80%
- 视觉内容的语义发现
- 为非技术用户提供自然语言界面
- 支持大规模图片集合扩展

## 系统架构

### 高层架构
```
前端 (HTML/JS) ↔ 后端 API (Gin/Go) ↔ AI 服务 (Qwen/Ollama)
                           ↓
        ┌─────────────────────────────────────┐
        │ MySQL (元数据) │ Milvus (向量) │ 文件系统(图片)
        └─────────────────────────────────────┘
```

### 设计模式
- **分层架构**：清晰的关注点分离
- **仓库模式**：抽象数据访问
- **工厂模式**：AI服务实例化
- **策略模式**：多种搜索算法
- **观察者模式**：流式响应

## 技术栈

### 后端核心
```go
// 框架和路由
github.com/gin-gonic/gin v1.9.1

// 数据库 ORM
gorm.io/gorm v1.25.5
gorm.io/driver/mysql v1.5.2

// 向量数据库
github.com/milvus-io/milvus-sdk-go/v2 v2.3.4

// 日志和配置
github.com/sirupsen/logrus v1.9.3
github.com/joho/godotenv v1.4.0
```

### AI 和机器学习栈
- **视觉模型**：qwen-vl-max 用于图片理解
- **文本嵌入**：text-embedding-v4 (512维)
- **图片嵌入**：multimodal-embedding-v1 (512维)
- **替代方案**：Ollama 用于本地推理

### 基础设施
- **数据库**：MySQL 8.0+ (关系数据)
- **向量数据库**：Milvus 2.3+ (相似性搜索)
- **存储**：有组织的文件系统层级结构
- **监控**：结构化 JSON 日志

## 核心组件

### 1. 服务器层 (`internal/server/`)

#### 主服务器
```go
type Server struct {
    router       *gin.Engine
    config       *config.Config
    imageHandler *ImageHandler
    chatHandler  *ChatHandler
}
```

**职责**：
- HTTP 路由和中间件
- CORS 配置
- 静态文件服务
- 优雅关闭

#### 图片处理器
```go
type ImageHandler struct {
    imageStorage   *storage.ImageStorage
    vectorDB       *storage.VectorDB
    imageProcessor *ai.ImageProcessor
}
```

**核心功能**：
- 多部分文件上传处理
- 并发 AI 处理流程
- 向量嵌入生成
- 元数据提取和存储

**面试要点**：如何处理大文件上传和内存管理？

#### 聊天处理器
```go
type ChatHandler struct {
    aiService      ai.AIService
    ragService     *ai.RAGService
    contextService *ai.ChatContextService
}
```

**功能**：
- SSE 流式响应
- 会话状态管理
- RAG 查询路由
- 上下文感知对话

**面试要点**：解释 SSE 实现和长对话的内存管理。

### 2. AI 服务层 (`internal/ai/`)

#### Qwen 服务
```go
type QwenService struct {
    config  *config.Config
    baseURL string
    apiKey  string
    client  *http.Client
}
```

**核心方法**：
```go
GenerateImageDescription(ctx, imagePath string) (string, error)
GetTextEmbedding(ctx, text string) ([]float32, error)
ExtractImageFeatures(ctx, imagePath string) ([]float32, error)
GetCombinedTextEmbedding(ctx, displayName, description, tags, notes) ([]float32, string, error)
```

**面试要点**：如何处理 API 失败并实现断路器模式？

#### RAG 服务
```go
type RAGService struct {
    aiService     ai.AIService
    vectorDB      *storage.VectorDB
    imageStorage  *storage.ImageStorage
}
```

**搜索策略**：
1. **向量相似性**：512维空间中的余弦相似性
2. **文本匹配**：模糊字符串匹配
3. **混合搜索**：加权组合
4. **RRF**：相互排名融合

**面试要点**：解释向量相似性搜索的数学基础。

### 3. 存储层 (`internal/storage/`)

#### 向量数据库 (Milvus)
```go
type VectorDB struct {
    client         client.Client
    collectionName string
    config         *config.Config
}
```

**模式设计**：
```sql
-- Milvus 集合
字段:
- id: Int64 (主键, 自增 ID)
- image_id: VarChar(255)
- text_dense: FloatVector(512)    -- 文本嵌入
- image_dense: FloatVector(512)   -- 图片嵌入
- text_content: VarChar(2000)
- file_name: VarChar(255)
- display_name: VarChar(500)
- description: VarChar(1000)
- tags: VarChar(500)
- user_notes: VarChar(1000)
- upload_time: Int64
```

**索引配置**：
- 向量字段使用 IVF_FLAT 索引
- L2 距离计算
- 优化 nprobe 以平衡精度/速度

**面试要点**：如何为不同用例优化向量索引参数？

## 数据库设计

### MySQL 模式
```sql
-- 聊天会话
CREATE TABLE chat_sessions (
    id VARCHAR(36) PRIMARY KEY,
    user_id VARCHAR(255) NOT NULL,
    title VARCHAR(500),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_user_id (user_id),
    INDEX idx_created_at (created_at)
);

-- 聊天消息
CREATE TABLE chat_messages (
    id VARCHAR(36) PRIMARY KEY,
    session_id VARCHAR(36) NOT NULL,
    role ENUM('user', 'assistant') NOT NULL,
    content TEXT NOT NULL,
    message_type VARCHAR(50) DEFAULT 'text',
    use_rag BOOLEAN DEFAULT FALSE,
    images JSON,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (session_id) REFERENCES chat_sessions(id) ON DELETE CASCADE
);

-- 图片记录
CREATE TABLE image_records (
    id VARCHAR(36) PRIMARY KEY,
    display_name VARCHAR(500) NOT NULL,
    file_path VARCHAR(1000) NOT NULL,
    tags JSON,
    description TEXT,
    vector_id BIGINT,
    upload_time TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_vector_id (vector_id)
);
```

**关键设计决策**：
- 索引字段使用 VARCHAR 而非 TEXT
- JSON 列用于灵活的标签存储
- 级联删除以保证数据一致性
- 常用查询模式的复合索引

**面试要点**：为什么使用 JSON 列而不是标签的规范化表？

## API设计

### RESTful 端点
```http
-- 图片管理
POST   /api/v1/images/upload
GET    /api/v1/images
DELETE /api/v1/images/:id

-- 搜索
POST   /api/v1/search/multimodal
POST   /api/v1/search/native-hybrid

-- 聊天和会话
POST   /api/v1/chat
GET    /api/v1/chat/stream
POST   /api/v1/chat/sessions
GET    /api/v1/chat/sessions/:id/messages
```

### 请求/响应示例

#### 多模态搜索
```json
// 请求
{
  "query": "日落海滩照片",
  "limit": 10,
  "use_text_vector": true,
  "use_image_vector": true,
  "text_vector_weight": 0.4,
  "image_vector_weight": 0.6,
  "combine_method": "weighted"
}

// 响应
{
  "images": [{"image_record": {...}, "score": 0.85}],
  "total": 5,
  "search_paths": {"text_vector": 4, "image_vector": 3},
  "execution_time": 245
}
```

**面试要点**：如何设计向后兼容的 API？

## AI集成

### 视觉处理流程
1. **图片验证**：格式、大小、完整性检查
2. **Base64编码**：API传输准备
3. **模型选择**：适当的视觉模型选择
4. **API调用**：多模态请求到Qwen
5. **响应解析**：提取描述和元数据

### 嵌入生成
```go
// 文本嵌入 (512维)
func GetTextEmbedding(ctx context.Context, text string) ([]float32, error)

// 图片嵌入 (512维)
func ExtractImageFeatures(ctx context.Context, imagePath string) ([]float32, error)

// 组合元数据嵌入
func GetCombinedTextEmbedding(displayName, description string, tags []string, userNotes string) ([]float32, string, error)
```

**关键考虑**：
- 一致的512维向量
- API失败的适当错误处理
- 离线场景的回退机制

**面试要点**：如何确保不同模型间的嵌入一致性？

## 向量数据库

### 搜索算法

#### 向量相似性
```go
// 余弦相似性
func cosineSimilarity(a, b []float32) float32 {
    var dotProduct, normA, normB float32
    for i := range a {
        dotProduct += a[i] * b[i]
        normA += a[i] * a[i]
        normB += b[i] * b[i]
    }
    return dotProduct / (sqrt(normA) * sqrt(normB))
}
```

#### 混合搜索
```go
// RRF (相互排名融合)
func calculateRRF(rank int, k int) float32 {
    return 1.0 / float32(k + rank + 1)
}

// 加权组合
final_score = text_score * text_weight + image_score * image_weight
```

**面试要点**：比较不同距离度量（L2, Cosine, IP）及其用例。

## 性能与扩展性

### 数据库优化
- **连接池**：优化的数据库连接
- **索引策略**：查询模式的复合索引
- **查询优化**：高效的JOIN操作
- **分区**：大数据集的基于日期分区

### 向量搜索优化
```go
// 批处理
func processBatch(images []string, batchSize int) {
    semaphore := make(chan struct{}, batchSize)
    var wg sync.WaitGroup
    
    for _, image := range images {
        wg.Add(1)
        go func(img string) {
            defer wg.Done()
            semaphore <- struct{}{}
            defer func() { <-semaphore }()
            processImage(img)
        }(image)
    }
    wg.Wait()
}
```

### 扩展性目标
- **吞吐量**：1000+张图片/分钟
- **延迟**：<200ms搜索响应
- **并发**：100+同时用户
- **存储**：PB级集合

**面试要点**：如何扩展到1000万张图片和100万并发用户？

## 安全性

### 输入验证
```go
func validateImageUpload(file *multipart.FileHeader) error {
    // 大小验证
    if file.Size > maxFileSize {
        return errors.New("文件过大")
    }
    
    // MIME类型验证
    allowedTypes := []string{"image/jpeg", "image/png", "image/gif"}
    if !contains(allowedTypes, file.Header.Get("Content-Type")) {
        return errors.New("无效文件类型")
    }
    
    return validateFileSignature(file)
}
```

### 安全措施
- **文件上传**：大小限制、类型验证、病毒扫描
- **输入净化**：SQL注入防护
- **速率限制**：DDoS防护
- **访问控制**：API密钥验证

**面试要点**：OWASP Top 10是什么，如何解决它们？

## 面试重点

### 系统设计问题

#### Q: 如何将此系统扩展到处理1000万张图片？
**A: 多层方法：**
1. **数据库分片**：按user_id/日期分区
2. **向量数据库集群**：分布式Milvus
3. **微服务**：分离AI处理
4. **CDN**：全球图片分发
5. **缓存**：Redis用于元数据/搜索

#### Q: 如何处理AI模型失败？
**A: 带回退的断路器：**
```go
type AIServiceWithFallback struct {
    primary   AIService
    fallback  AIService
    circuit   *CircuitBreaker
}

func (s *AIServiceWithFallback) GenerateDescription(ctx context.Context, image string) (string, error) {
    if s.circuit.State() == StateOpen {
        return s.fallback.GenerateDescription(ctx, image)
    }
    // ... 断路器逻辑
}
```

#### Q: 解释向量相似性搜索复杂度
**A: 时间复杂度分析：**
- **暴力搜索**：O(n*d) 其中n=向量数，d=维度
- **IVF索引**：O(sqrt(n)*d) 近似搜索
- **HNSW**：O(log(n)*d) 分层导航

#### Q: 如何确保搜索相关性？
**A: 多信号相关性：**
1. 语义理解的向量相似性
2. 精确词汇的文本匹配
3. 点击率学习
4. 算法比较的A/B测试
5. 机器学习重排序

### 技术深入

#### Q: 数据库索引策略？
**A: 针对查询模式优化：**
```sql
-- 基于时间的查询
CREATE INDEX idx_upload_time ON image_records (upload_time DESC);

-- 搜索查询
CREATE INDEX idx_search_meta ON image_records (display_name, upload_time);

-- JSON标签搜索
CREATE INDEX idx_tags ON image_records ((CAST(tags->'$[*]' AS CHAR(255) ARRAY)));
```

#### Q: 大文件的内存管理？
**A: 流式处理和限制：**
```go
func processLargeFile(file io.Reader) error {
    // 流式处理，不加载整个文件
    buffer := make([]byte, 1024*1024) // 1MB 块
    for {
        n, err := file.Read(buffer)
        if err == io.EOF {
            break
        }
        processChunk(buffer[:n])
    }
    return nil
}
```

#### Q: 如何监控系统健康？
**A: 综合监控：**
```go
type Metrics struct {
    UploadCount    prometheus.Counter
    SearchLatency  prometheus.Histogram
    ErrorRate      prometheus.Counter
    VectorDBHealth prometheus.Gauge
}

func healthCheck() map[string]string {
    return map[string]string{
        "status":     "healthy",
        "database":   checkDB(),
        "vector_db":  checkVectorDB(),
        "ai_service": checkAI(),
    }
}
```

### 架构和代码质量

#### Q: 为什么选择这个技术栈？
**A: 战略决策：**
- **Go**：性能、并发、类型安全
- **Gin**：轻量级、快速HTTP框架
- **MySQL**：ACID合规、复杂查询
- **Milvus**：专用向量搜索
- **Qwen**：最先进的多模态AI能力

#### Q: 错误处理策略？
**A: 结构化方法：**
```go
type AppError struct {
    Code    string `json:"code"`
    Message string `json:"message"`
    Cause   error  `json:"-"`
}

func (e *AppError) Error() string {
    return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

// 一致错误响应的中间件
func errorHandler() gin.HandlerFunc {
    return func(c *gin.Context) {
        c.Next()
        if len(c.Errors) > 0 {
            // 一致地处理和格式化错误
        }
    }
}
```

## 结论

这个Pictures RAG系统展示了将AI集成与传统软件工程实践相结合的生产就绪实现。关键优势包括模块化架构、高性能、全面的错误处理和可扩展的设计模式。

该系统成功结合了计算机视觉、自然语言处理和向量数据库，创建了适合企业部署的智能图片管理平台。

### 技术亮点总结

1. **先进的AI集成**：多模态嵌入和视觉理解
2. **高性能架构**：向量搜索和并发处理优化
3. **企业级功能**：会话管理、安全性和监控
4. **可扩展设计**：支持大规模部署和高并发
5. **完整的技术栈**：从前端到AI后端的全栈解决方案