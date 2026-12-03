# 澄听客服 · CSDesk

基于 **gnet** 的即时通信客服系统：用户从 H5 接入，先与智能助手沟通并由 **RAG 知识库** 回答常见问题，再按技能组分配人工客服；后台为 **Vue** 工作台。

## 能力

- **Redis 多服务路由**：Gateway / Agent-Worker / Embed-Middleware 通过 Redis 队列与 outbox 解耦
- **gnet WebSocket 网关**（`:3856`）：用户 / 坐席长连接；连接路由登记在 Redis
- **智能助手 Worker**：客户提问入 `csdesk:agent:jobs`，由独立 worker 调用 RAG + 大模型
- **Embedding 中间件**（`:3861`，**Go**）：**所有对话模型统一**经此第三方服务做向量计算，写入 **pgvector**（`kb_vectors`）
- **资料库（RAG）**：关键词 + pgvector 混合检索；支持 **PDF / Word(.docx) / Markdown** 导入；**公共 / 私有**双范围，私有按客服组隔离
- **大模型接入**：通义千问 Qwen / DeepSeek；对话与向量配置分离
- **账号体系**：后台登录；**H5 访客入口免登录**
- **Vue 后台**：总览、接待台、**资料库**、**留资用户**、**角色管理**、**客服分组**、用户管理、大模型配置；全局主题色统一
- **留资来源**：广告页表单 / 聊天卡片与消息自动识别（号码、姓名、地址）/ 坐席录入；广告页来源优先保留
- **角色与分组解绑**：角色只定义权限基类；客服分组独立管理（含坐标与级联）；用户归属分组在用户管理中单独指定；管理员可见全部坐席，普通客服仅见本组
- **广告留资 / 就近推送**：收集姓名、手机号、地址、IP 与坐标；写入独立「留资用户」表并按客服组隔离（普通客服仅见本组）；转人工只推最近客服组，超时（默认 30 秒可配）级联下一近邻组；后台分页查询（每页 10 / 20 / 50）；支持手动登记转化结果（未转化/跟进中/已签约/未成交/已结束），变更需二次确认，并记录转化备注、签约/结束时间、每期金额、押金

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
        │  WS / HTTP
        ▼
  Gateway :3855/:3856  ──► Redis（连接路由 / agent 队列 / outbox）
        │                         │
        │                         ├─► Agent-Worker（RAG + LLM）
        │                         └─► Embed-Middleware :3861
        ▼                                   │
  PostgreSQL ◄──────── pgvector kb_vectors ◄┘
```

一键拉起（Redis + Embed + Worker + Gateway）：

```bash
make stack
# 或
./scripts/run-stack.sh
```

## 数据持久化（PostgreSQL + Redis）

| 组件 | 内容 |
|------|------|
| `sessions` / `messages` | 会话与聊天记录 |
| `queue_items` | 人工排队 |
| `cs_agents` | 坐席档案与在线负载 |
| `knowledge_docs` | 知识库原文 |
| `kb_vectors` | **pgvector** 向量检索库（由 embed-middleware 维护） |
| `llm_settings` | 大模型配置（密钥加密） |
| Redis | 多网关路由、`csdesk:agent:jobs`、`embed:jobs`、outbox pub/sub |

连接串通过环境变量或启动参数传入：

```bash
export DATABASE_URL='postgres://csdesk:csdesk@127.0.0.1:5432/csdesk?sslmode=disable'
export REDIS_URL=redis://127.0.0.1:6379/0
export EMBED_MIDDLEWARE_URL=http://127.0.0.1:3861
# 第三方 Embedding 中间件上游（与对话模型无关；也可在后台「向量上游」配置）
# export EMBED_UPSTREAM_KEY=sk-...
# export EMBED_UPSTREAM_BASE=https://dashscope.aliyuncs.com/compatible-mode/v1
# 仅离线调试可开本地 hashing：EMBED_ALLOW_LOCAL=1
# 对话模型（后台也可配）
# export LLM_PROVIDER=qwen   # 或 deepseek
# export LLM_API_KEY=sk-...
```

服务启动时自动执行 `server/internal/db/migrations/*.sql`（需 Postgres **pgvector** + Redis）。

| 厂商 | 对话 | 向量 |
|------|------|------|
| 通义千问 | `qwen-plus` 等 | **一律**经 Embed Middleware → 默认 `text-embedding-v2` |
| DeepSeek | `deepseek-chat` | **一律**经 Embed Middleware（不上 DeepSeek） |
| 自定义 | 任意兼容 `/v1` | **一律**经 Embed Middleware |

## 快速开始

### 环境

- Go 1.22+
- Node.js 20+
- PostgreSQL 14+

### 一键运行（推荐）

```bash
cp .env.example .env   # 按需修改 DATABASE_URL
make deps
make stack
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
| Gateway HTTP + 静态页 | `:3855` |
| Gateway gnet WebSocket | `:3856` |
| Embed Middleware | `:3861` |
| Redis | `:6379` |
| Vite 开发服 | `:3857` |

可用环境变量覆盖前端连接：

- `VITE_WS_URL` — 例如 `ws://127.0.0.1:3856/ws`
- `VITE_API_BASE` — API 前缀，默认空（同源 `/api`）

## 目录

```
server/cmd/gateway/             IM + HTTP 网关（Redis 路由）
server/cmd/agent-worker/        智能助手消费者
server/cmd/embed-middleware/    Embedding 中间件（Go + pgvector）
server/cmd/server/              便捷一体进程（内嵌 worker，仍走 Redis）
server/internal/embedmw/        向量计算 / 索引 / Redis 消费
scripts/run-stack.sh            一键启动多服务
web/                            Vue3 H5 + 管理后台
```

## 多服务说明

- Gateway 将客户提问推入 Redis 列表 `csdesk:agent:jobs`，本机连接路由写入 `csdesk:route:user:*` / `csdesk:route:cs:*`
- **跨网关投递**：聊天 / 打字 / 分配 / 结案等按路由表转发到对方所在 Gateway 的 `csdesk:outbox:{gatewayId}`；本机有连接则直送
- Agent-Worker 弹出任务，调用 Embed Middleware `/v1/search` + 大模型，再经 outbox 回推用户网关，并向全部 Gateway 广播坐席侧 ACK
- Embed Middleware 负责向量计算与 `kb_vectors` 读写；也可消费 `embed:jobs`
