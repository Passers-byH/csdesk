# Embed Middleware

已迁移为 Go 实现：

```bash
cd server
go run ./cmd/embed-middleware -http :3861
```

二进制入口：`server/cmd/embed-middleware`  
核心逻辑：`server/internal/embedmw`
