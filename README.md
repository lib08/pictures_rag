# Pictures RAG - 智能图片管理与检索系统

基于 RAG（检索增强生成）技术的 Web 工具，整合图片管理、向量检索、AI 交互能力，实现 "上传存储 - 智能检索 - 流式问答" 的全流程功能。支持上下文感知对话和完整的聊天记录管理。

## 🌟 特性

- **图片上传与存储** - 支持多格式图片上传（JPG、PNG、GIF、WebP）
- **AI特征提取** - 自动生成图片描述和向量嵌入
- **向量检索** - 基于Milvus的高效相似度搜索
- **RAG问答** - 结合图片内容的智能对话
- **上下文感知** - 智能记忆对话历史，支持连续对话
- **聊天记录管理** - 基于MySQL的会话和消息存储
- **结构化日志** - 完整的操作日志记录和监控
- **会话管理** - 支持多会话管理、会话列表、消息历史
- **流式响应** - SSE实时输出，提升交互体验
- **优雅界面** - 现代化Web界面，支持拖拽上传

## 🏗️ 架构

```
┌─────────────────┐    ┌─────────────────┐    ┌─────────────────┐
│   Web Frontend  │    │   Gin Server    │    │   AI Services   │
│                 │◄──►│                 │◄──►│                 │
│ - 图片上传      │    │ - RESTful API   │    │ - Qwen/LLM      │
│ - 聊天界面      │    │ - SSE Stream    │    │ - 图片理解      │
│ - 结果展示      │    │ - 上下文管理    │    │ - 文本嵌入      │
│ - 会话列表      │    │ - 结构化日志    │    │ - 聊天上下文    │
└─────────────────┘    └─────────────────┘    └─────────────────┘
                                │
                                ▼
                       ┌─────────────────┐    ┌─────────────────┐
                       │ MySQL Database  │    │ Milvus Vector   │
                       │                 │    │   Database      │
                       │ - 聊天会话      │    │                 │
                       │ - 消息历史      │    │ - 向量存储      │
                       │ - 上下文索引    │    │ - 相似度搜索    │
                       │ - 结构化日志    │    │ - 图片特征      │
                       └─────────────────┘    └─────────────────┘
                                │
                                ▼
                       ┌─────────────────┐
                       │ Image Storage   │
                       │                 │
                       │ - 本地文件存储  │
                       │ - 元数据管理    │
                       │ - JSON索引      │
                       └─────────────────┘
```

## 🚀 快速开始

### 1. 环境要求

- Go 1.21+
- Docker & Docker Compose
- 至少 4GB 可用内存

### 2. 启动依赖服务

```bash
# 克隆项目
git clone <repository-url>
cd pictures_rag

# 启动所有依赖服务（Milvus、Ollama等）
./start.sh
```

启动脚本会自动：
- 启动 Milvus 向量数据库
- 启动 Ollama AI 服务
- 拉取必要的AI模型
- 创建配置文件

### 3. 启动应用

```bash
# 运行主应用
go run cmd/api/main.go
```

### 4. 访问应用

打开浏览器访问：http://localhost:8080

## 📋 API 接口

### 图片管理

- `POST /api/v1/images/upload` - 上传图片
- `GET /api/v1/images/` - 获取图片列表
- `GET /api/v1/images/:id` - 获取特定图片信息
- `DELETE /api/v1/images/:id` - 删除图片
- `PUT /api/v1/images/:id/metadata` - 更新图片元数据

### 搜索功能

- `POST /api/v1/search` - 图片搜索

```json
{
  "query": "风景图片",
  "limit": 10,
  "min_score": 0.3
}
```

### AI聊天

- `POST /api/v1/chat/` - 普通聊天
- `GET /api/v1/chat/stream` - 流式聊天（SSE）

```json
{
  "session_id": "uuid-string",
  "message": "展示我的风景照片",
  "use_rag": true,
  "user_id": "user123"
}
```

### 会话管理

- `POST /api/v1/chat/sessions` - 创建新会话
- `GET /api/v1/chat/sessions?user_id=xxx` - 获取用户会话列表
- `GET /api/v1/chat/sessions/:id/messages` - 获取会话消息历史
- `DELETE /api/v1/chat/sessions/:id` - 删除会话

示例：创建新会话
```json
{
  "user_id": "user123"
}
```

### 系统监控

- `GET /health` - 健康检查

## 🔧 配置

环境变量配置（`.env` 文件）：

```env
# 服务器配置
PORT=8080
APP_ENV=development

# 图片存储配置
IMAGE_STORAGE_PATH=./data/images
MAX_UPLOAD_SIZE=10485760  # 10MB

# Milvus向量数据库配置
MILVUS_HOST=localhost
MILVUS_PORT=19530
MILVUS_COLLECTION_NAME=pictures_collection

# AI模型配置
AI_MODEL_URL=https://dashscope.aliyuncs.com/compatible-mode/v1  # Qwen API服务地址
AI_MODEL_NAME=qwen-max  # 用于对话的模型
AI_API_KEY=your-api-key-here  # Qwen API密钥
EMBEDDING_MODEL_NAME=text-embedding-v4  # 用于文本向量化的模型
MULTIMODAL_EMBEDDING_MODEL=multimodal-embedding-v1  # 用于多模态向量化的模型

# MySQL数据库配置
MYSQL_HOST=localhost
MYSQL_PORT=3306
MYSQL_USER=root
MYSQL_PASSWORD=your-mysql-password
MYSQL_DATABASE=pictures_rag

# 日志配置
LOG_LEVEL=info  # debug, info, warn, error
LOG_PATH=./data/logs/app.log

# 跨域配置
CORS_ALLOWED_ORIGINS=http://localhost:3000,http://localhost:8080
```

## 🧪 测试

### 功能测试

1. **图片上传测试**
```bash
curl -X POST -F "images=@test.jpg" http://localhost:8080/api/v1/images/upload
```

2. **搜索测试**
```bash
curl -X POST http://localhost:8080/api/v1/search \
  -H "Content-Type: application/json" \
  -d '{"query":"风景","limit":5}'
```

3. **聊天测试**
```bash
curl -X POST http://localhost:8080/api/v1/chat/ \
  -H "Content-Type: application/json" \
  -d '{"session_id":"test-session","message":"你好","use_rag":false,"user_id":"user123"}'
```

4. **会话管理测试**
```bash
# 创建新会话
curl -X POST http://localhost:8080/api/v1/chat/sessions \
  -H "Content-Type: application/json" \
  -d '{"user_id":"user123"}'

# 获取用户会话列表
curl -X GET "http://localhost:8080/api/v1/chat/sessions?user_id=user123"

# 获取会话消息
curl -X GET "http://localhost:8080/api/v1/chat/sessions/test-session/messages?limit=10"
```

### 流式聊天测试

```bash
curl -N http://localhost:8080/api/v1/chat/stream?message=展示我的图片&use_rag=true
```

## 🐳 Docker 部署

```bash
# 构建镜像
docker build -t pictures-rag .

# 运行容器
docker run -p 8080:8080 \
  -v $(pwd)/data:/app/data \
  -e MILVUS_HOST=your-milvus-host \
  pictures-rag
```

## 🔍 故障排除

### 常见问题

1. **Milvus连接失败**
   - 检查Docker容器是否运行：`docker ps`
   - 验证端口是否可访问：`curl http://localhost:19530/health`

2. **Ollama模型未加载**
   - 手动拉取模型：`docker exec pictures_rag_ollama ollama pull llava`
   - 检查模型列表：`docker exec pictures_rag_ollama ollama list`

3. **图片上传失败**
   - 检查存储目录权限：`ls -la ./data/images`
   - 验证文件大小限制

4. **MySQL数据库连接问题**
   - 检查MySQL服务状态：`docker ps | grep mysql`
   - 验证数据库连接：`mysql -h localhost -u root -p`
   - 检查数据库配置：确认`.env`文件中的MySQL参数

5. **上下文功能异常**
   - 检查数据库连接：查看应用启动日志
   - 验证会话创建：`curl -X POST .../chat/sessions`
   - 检查日志文件：`tail -f ./data/logs/app.log`

6. **SSE连接问题**
   - 检查CORS配置
   - 验证浏览器支持EventSource

### 日志查看

```bash
# 查看应用日志
go run cmd/api/main.go

# 查看Docker服务日志
docker-compose logs -f
```

## 🛠️ 开发

### 项目结构

```
pictures_rag/
├── cmd/api/main.go           # 应用入口
├── internal/                 # 内部包
│   ├── config/              # 配置管理
│   ├── server/              # HTTP服务器
│   ├── storage/             # 存储层
│   ├── ai/                  # AI服务
│   └── models/              # 数据模型
├── web/                     # 前端资源
│   ├── templates/           # HTML模板
│   └── static/             # 静态文件
├── data/                   # 数据目录
├── docker-compose.yml      # Docker编排
└── start.sh               # 启动脚本
```

### 添加新功能

1. 在 `internal/` 下创建相应模块
2. 更新路由配置
3. 添加相应的前端界面
4. 编写测试用例

## 📄 许可证

MIT License

## 🤝 贡献

欢迎提交 Issue 和 Pull Request！

## 📞 支持

如有问题，请创建 GitHub Issue 或联系开发团队。