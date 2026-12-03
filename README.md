# 澄听客服 · CSDesk

基于 **gnet** 的即时通信客服系统：用户从 H5 接入，先与智能助手沟通并由 **RAG 知识库** 回答常见问题，再按技能组分配人工客服；后台为 **Vue** 工作台。

## 能力

- **gnet WebSocket 网关**（`:3856`）：用户 / 坐席长连接与消息扇出
- **智能助手分流**：接入后先 Agent 接待，支持「转人工」
- **技能路由**：账单 / 产品 / 技术 / 综合坐席负载分配
- **RAG 知识库**：关键词 + **pgvector 向量**混合检索（可在后台增删改查）
- **大模型接入**：通义千问 Qwen / DeepSeek（OpenAI 兼容协议）；管理员可在后台一键切换并配置密钥
- **账号体系**：后台登录（客服 / 管理员）、角色与用户管理；**H5 访客入口免登录**
- **Vue 后台**：总览、接待台、知识库、用户管理、大模型配置
- **H5 入口**：输入昵称即可咨询，无需注册登录

### 默认后台账号（首次启动自动种子）

| 账号 | 密码 | 角色 |
|------|------|------|
| `admin` | `Admin123` | 管理员 |
| `cs_billing` | `Agent123` | 客服·账单 |
| `cs_product` | `Agent123` | 客服·产品 |
| `cs_tech` | `Agent123` | 客服·技术 |
| `cs_general` | `Agent123` | 客服·综合 |

## 架构

```
浏览器 H5 / Vue 后台
        │  WebSocket JSON
        ▼
  gnet IM 网关 :3856  ──► Hub（会话 / 队列 / 扇出）
        │                      │
        │                      ├─ Agent + RAG
        │                      └─ 坐席分配
        ▼
  HTTP API :3855  （REST + 静态前端）
        │
        ▼
  PostgreSQL（会话 / 消息 / 队列 / 坐席 / 知识库）
```

## 数据持久化（PostgreSQL）

所有业务数据写入 Postgres：

| 表 | 内容 |
|------|------|
| `sessions` / `messages` | 会话与聊天记录 |
| `queue_items` | 人工排队 |
| `cs_agents` | 坐席档案与在线负载 |
| `knowledge_docs` | RAG 知识库条目（含 `embedding vector(1536)`） |
| `llm_settings` | 大模型配置（API 密钥 AES 加密存储） |

连接串通过环境变量或启动参数传入：

```bash
export DATABASE_URL='postgres://csdesk:csdesk@127.0.0.1:5432/csdesk?sslmode=disable'
# 可选：环境变量覆盖（后台未配置密钥时生效）
# export LLM_PROVIDER=qwen   # 或 deepseek
# export LLM_API_KEY=sk-...  # 千问 DashScope / DeepSeek
# export LLM_API_BASE=https://dashscope.aliyuncs.com/compatible-mode/v1
# DeepSeek 对话 + 千问向量时还可设：
# export LLM_EMBED_API_BASE=https://dashscope.aliyuncs.com/compatible-mode/v1
# export LLM_EMBED_API_KEY=sk-...
# 或
go run ./cmd/server -db "$DATABASE_URL" ...
```

服务启动时自动执行 `server/internal/db/migrations/*.sql`（需 Postgres 安装 **pgvector** 扩展）。

| 厂商 | 对话 | 向量 |
|------|------|------|
| 通义千问 | `qwen-plus` 等 | `text-embedding-v2`（1536 维） |
| DeepSeek | `deepseek-chat` | 无官方向量；可另配千问 Embedding |

## 快速开始

### 环境

- Go 1.22+
- Node.js 20+
- PostgreSQL 14+

### 一键运行（推荐）

```bash
cp .env.example .env   # 按需修改 DATABASE_URL
make deps
make run
```

浏览器打开：

- 用户 H5：http://127.0.0.1:3855/
- 客服后台：http://127.0.0.1:3855/admin

### 开发模式（前端热更新）

终端 1 — Go 服务：

```bash
export DATABASE_URL='postgres://csdesk:csdesk@127.0.0.1:5432/csdesk?sslmode=disable'
cd server
go run ./cmd/server -http :3855 -ws tcp://0.0.0.0:3856
```

终端 2 — Vue：

```bash
cd web
npm run dev
```

开发地址：http://127.0.0.1:3857/（`/api` 已代理到 `:3855`）

## 体验路径

1. 管理员登录后台 → **大模型**：填写 OpenAI 兼容 API Base / Key，启用并「测试连通」
2. 在同一页执行 **全量重建向量**，或在知识库保存条目时自动写入 embedding
3. 打开 H5，输入昵称咨询（例如「怎么退款」）；助手优先用向量检索 + 大模型作答，失败则回落关键词 RAG
4. 回复「转人工」进入队列；坐席在接待台接入
5. 在「知识库」新增条目后，再问相关问题即可命中

## 端口

| 服务 | 地址 |
|------|------|
| HTTP API + 静态页 | `:3855` |
| gnet WebSocket | `:3856` |
| Vite 开发服 | `:3857` |

可用环境变量覆盖前端连接：

- `VITE_WS_URL` — 例如 `ws://127.0.0.1:3856/ws`
- `VITE_API_BASE` — API 前缀，默认空（同源 `/api`）

## 目录

```
server/                         Go + gnet IM 与 REST
server/internal/db/migrations/  Postgres schema
web/                            Vue3 H5 + 管理后台
```

## 缓存说明

当前未引入 Redis：检索用进程内知识库快照，连接态在 Hub 内存中；持久真相在 Postgres。需要水平扩展时，可把在线坐席 / 排队热数据再拆到 Redis。
