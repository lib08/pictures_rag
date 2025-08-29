# Enhanced Image Upload and Multi-Path Search Test

This document describes how to test the newly implemented enhanced image upload and multi-path retrieval features.

## Features Implemented

### 1. Enhanced Image Upload
- Support for custom display names during upload
- Custom tags for better organization
- User notes for additional metadata
- Auto-tagging and auto-description options

### 2. Multi-Path Retrieval
- Search across multiple fields: filename, tags, description, user_notes
- Vector search integration when available
- Multiple combination methods: max, avg, weighted
- Configurable search fields and scoring

## API Endpoints

### Enhanced Image Upload
```bash
POST /api/v1/images/upload
Content-Type: multipart/form-data

Parameters:
- images: (file) Image files to upload
- display_name: (string) Custom display name
- tags: (string) Comma-separated tags
- user_notes: (string) User notes/description
- auto_tags: (boolean) Enable auto-tagging (default: false)
- auto_desc: (boolean) Enable auto-description (default: true)
```

### Enhanced Search
```bash
POST /api/v1/search/enhanced
Content-Type: application/json

{
  "query": "search query",
  "tags": ["tag1", "tag2"],
  "search_fields": ["filename", "tags", "description", "user_notes"],
  "limit": 10,
  "min_score": 0.3,
  "use_multi_path": true,
  "combine_method": "max"
}
```

## Test Commands

### 1. Test Enhanced Upload
```bash
# Upload with custom metadata
curl -X POST http://localhost:8080/api/v1/images/upload \
  -F "images=@test_image.jpg" \
  -F "display_name=Beautiful Sunset" \
  -F "tags=sunset,landscape,nature" \
  -F "user_notes=Taken during vacation in Bali" \
  -F "auto_tags=true" \
  -F "auto_desc=true"
```

### 2. Test Enhanced Search
```bash
# Multi-path search with all fields
curl -X POST http://localhost:8080/api/v1/search/enhanced \
  -H "Content-Type: application/json" \
  -d '{
    "query": "sunset",
    "search_fields": ["filename", "tags", "description", "user_notes"],
    "limit": 5,
    "min_score": 0.3,
    "use_multi_path": true,
    "combine_method": "weighted"
  }'

# Search only in tags
curl -X POST http://localhost:8080/api/v1/search/enhanced \
  -H "Content-Type: application/json" \
  -d '{
    "query": "landscape",
    "search_fields": ["tags"],
    "limit": 10,
    "use_multi_path": true,
    "combine_method": "max"
  }'
```

### 3. Test Standard Search (Backward Compatibility)
```bash
curl -X POST http://localhost:8080/api/v1/search \
  -H "Content-Type: application/json" \
  -d '{
    "query": "nature",
    "limit": 5,
    "min_score": 0.3
  }'
```

## Expected Results

### Enhanced Upload Response
```json
{
  "success": true,
  "message": "Successfully uploaded 1 out of 1 files",
  "images": [
    {
      "id": "uuid-string",
      "display_name": "Beautiful Sunset",
      "original_name": "test_image.jpg",
      "file_name": "uuid.jpg",
      "tags": ["sunset", "landscape", "nature"],
      "user_notes": "Taken during vacation in Bali",
      "description": "AI-generated description",
      "upload_time": "2024-01-01T00:00:00Z"
    }
  ]
}
```

### Enhanced Search Response
```json
{
  "images": [
    {
      "id": "uuid-string",
      "display_name": "Beautiful Sunset",
      "score": 0.95,
      ...
    }
  ],
  "total": 1,
  "search_paths": {
    "filename": 0,
    "tags": 1,
    "description": 0,
    "user_notes": 1,
    "vector": 1
  },
  "combine_method": "weighted"
}
```

## Key Features Verified

- [x] Enhanced image upload with custom metadata
- [x] Multi-path retrieval across different fields
- [x] Configurable search fields
- [x] Multiple scoring combination methods
- [x] Backward compatibility with existing APIs
- [x] Vector search integration
- [x] Proper error handling
- [x] JSON response formatting

The implementation provides flexible and powerful search capabilities while maintaining backward compatibility with existing functionality.