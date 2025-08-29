#!/bin/bash

# Pictures RAG 项目启动脚本

echo "🚀 启动 Pictures RAG 项目..."

# 检查 Docker 是否运行
if ! docker info > /dev/null 2>&1; then
    echo "❌ Docker 未运行，请先启动 Docker"
    exit 1
fi

# 启动依赖服务
echo "📦 启动依赖服务 (Milvus)..."
docker-compose up -d

# 等待服务启动
echo "⏳ 等待服务启动..."
sleep 20

# 检查 Milvus 连接
echo "🔍 检查 Milvus 连接..."
until curl -f http://localhost:19530/health > /dev/null 2>&1; do
    echo "   等待 Milvus 启动..."
    sleep 5
done
echo "✅ Milvus 已启动"

# 创建环境配置文件
if [ ! -f .env ]; then
    echo "📝 创建环境配置文件..."
    cp .env.example .env
    echo "✅ 已创建 .env 文件，请检查并填入正确的 AI_API_KEY"
fi

echo ""
echo "🎉 依赖服务启动完成！"
echo ""
echo "📋 服务信息:"
echo "   - Milvus: http://localhost:19530"
echo "   - MinIO: http://localhost:9001 (admin/admin)"
echo "   - Qwen API: 使用阿里云灵积 API"
echo ""
echo "🔧 启动应用程序:"
echo "   go run cmd/api/main.go"
echo ""
echo "🌐 访问应用:"
echo "   http://localhost:8080"
echo ""
echo "🛑 停止服务:"
echo "   docker-compose down"