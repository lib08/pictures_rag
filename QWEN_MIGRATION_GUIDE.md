# Qwen API Integration Guide

## Overview

The Pictures RAG system has been successfully migrated from Ollama to use **Qwen-Max API** from Alibaba Cloud DashScope. This provides more powerful AI capabilities with cloud-based models.

## New AI Models Configuration

### 1. **Qwen-Max** (qwen-max)
- **Purpose**: Main conversational AI model
- **Capabilities**: 
  - General knowledge Q&A
  - Image understanding and description
  - Multilingual support
  - Advanced reasoning

### 2. **Text Embedding v4** (text-embedding-v4)  
- **Purpose**: Convert text to vector embeddings
- **Features**:
  - High-quality text representations
  - Optimized for semantic search
  - Chinese and English support

### 3. **Multimodal Embedding v1** (multimodal-embedding-v1)
- **Purpose**: Convert images to vector embeddings  
- **Features**:
  - Direct image-to-vector conversion
  - Cross-modal similarity search
  - Supports various image formats

## Configuration Changes

### Environment Variables
The following environment variables have been updated in `.env`:

```env
# AI Model Configuration
AI_MODEL_URL=https://dashscope.aliyuncs.com/compatible-mode/v1
AI_MODEL_NAME=qwen-max
AI_API_KEY=sk-697a2c3cc3114c2a9151dc9a69227330
EMBEDDING_MODEL_NAME=text-embedding-v4
MULTIMODAL_EMBEDDING_MODEL=multimodal-embedding-v1
```

### Service Architecture Changes

#### Before (Ollama):
```
Image → LLaVA (Description) → MiniLM (Embedding) → Milvus
Query → MiniLM (Embedding) → Milvus → Results
```

#### After (Qwen API):  
```
Image → Multimodal-Embedding-v1 (Direct Vector) → Milvus
Query → Text-Embedding-v4 → Milvus → Qwen-Max (Enhancement) → Results
```

## Key Improvements

### 1. **Better Image Understanding**
- Direct image-to-vector conversion using multimodal embeddings
- More accurate image content representation
- Improved cross-modal search capabilities

### 2. **Enhanced Text Processing**
- Advanced text embedding model (v4)
- Better semantic understanding
- Improved Chinese language support

### 3. **Powerful Conversational AI**
- Qwen-Max provides superior reasoning capabilities
- Better context understanding
- More natural responses

### 4. **Cloud-Native Architecture**
- No local model dependencies
- Scalable API-based architecture
- Reduced infrastructure requirements

## Deployment Changes

### Simplified Infrastructure
- **Removed**: Ollama container and model management
- **Kept**: Milvus vector database for storage
- **Added**: API key management

### Updated Docker Compose
The `docker-compose.yml` now only includes:
- Milvus vector database
- etcd (metadata storage)  
- MinIO (object storage)

### Startup Process
1. **Start Infrastructure**: `./start.sh` (starts Milvus only)
2. **Configure API Key**: Ensure `.env` has correct `AI_API_KEY`
3. **Run Application**: `go run cmd/api/main.go`

## API Usage Examples

### Text Embedding
```bash
curl -X POST "https://dashscope.aliyuncs.com/compatible-mode/v1/embeddings" \
  -H "Authorization: Bearer YOUR_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"model": "text-embedding-v4", "input": "搜索文本"}'
```

### Multimodal Embedding  
```bash
curl -X POST "https://dashscope.aliyuncs.com/compatible-mode/v1/embeddings" \
  -H "Authorization: Bearer YOUR_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"model": "multimodal-embedding-v1", "input": {"image": "data:image/jpeg;base64,..."}}' 
```

### Chat Completion
```bash
curl -X POST "https://dashscope.aliyuncs.com/compatible-mode/v1/chat/completions" \
  -H "Authorization: Bearer YOUR_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"model": "qwen-max", "messages": [{"role": "user", "content": "Hello"}]}'
```

## Migration Benefits

### Performance
- **Faster Response**: Cloud-based API with optimized infrastructure
- **Better Accuracy**: State-of-the-art models trained on large datasets
- **Reduced Latency**: No local model loading time

### Scalability
- **Auto-scaling**: Cloud API handles load automatically
- **Cost-effective**: Pay-per-use pricing model
- **Maintenance-free**: No model updates or infrastructure management

### Features
- **Multimodal**: Native image and text understanding
- **Streaming**: Real-time response streaming
- **Multilingual**: Better Chinese and English support

## Testing the Integration

### 1. **Test Configuration**
```bash
# Check if API key is working
curl -H "Authorization: Bearer sk-697a2c3cc3114c2a9151dc9a69227330" \
  https://dashscope.aliyuncs.com/compatible-mode/v1/models
```

### 2. **Test Application**
```bash
# Start Milvus
./start.sh

# Run application  
go run cmd/api/main.go

# Test health check
curl http://localhost:8080/health
```

### 3. **Test Image Upload**
- Upload an image through the web interface
- Verify vector generation using multimodal embedding
- Check storage in Milvus

### 4. **Test RAG Search**
- Perform text queries to find images
- Verify embedding-based similarity matching
- Test AI-enhanced responses

## Troubleshooting

### Common Issues

1. **API Key Error**
   - Verify the API key is correct and active
   - Check network connectivity to DashScope
   - Ensure sufficient API quota

2. **Embedding Dimension Mismatch**
   - Models may return different vector dimensions
   - Application handles padding/truncation to 512D
   - Check Milvus collection schema

3. **Rate Limiting**
   - DashScope has API rate limits
   - Implement retry mechanisms if needed
   - Consider upgrading API plan for higher limits

### Error Messages

- **401 Unauthorized**: Invalid API key
- **429 Too Many Requests**: Rate limit exceeded  
- **400 Bad Request**: Invalid request format
- **500 Internal Error**: DashScope service issue

## Security Considerations

### API Key Management
- Store API key securely (environment variable)
- Rotate keys regularly
- Monitor API usage and costs
- Implement request logging for debugging

### Data Privacy  
- Images and text are sent to DashScope
- Review DashScope privacy policy
- Consider data residency requirements
- Implement local caching if needed

## Future Enhancements

### Planned Features
1. **Multiple Model Support**: Switch between different embedding models
2. **Batch Processing**: Process multiple images simultaneously  
3. **Cost Optimization**: Intelligent caching and request batching
4. **Monitoring**: API usage analytics and performance metrics

### Integration Possibilities
1. **Other Qwen Models**: Access to specialized models
2. **Custom Fine-tuning**: Domain-specific model adaptation
3. **Hybrid Architecture**: Combine local and cloud models
4. **Multi-cloud**: Support for multiple AI service providers

This migration positions the Pictures RAG system to leverage cutting-edge AI capabilities while maintaining the same user experience and functionality.