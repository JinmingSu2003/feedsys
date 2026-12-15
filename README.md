<div align="center">
  <img src="assets/readme/banner.png" alt="FeedSys — three-feed short-video platform with a real-time comment agent" width="100%">
</div>

<div align="center">

[![License: MIT](https://img.shields.io/badge/License-MIT-2ea44f)](LICENSE)
[![Go 1.27.4](https://img.shields.io/badge/Go-1.27.4-00ADD8?logo=go&logoColor=white)](backend/go.mod)
[![React 18](https://img.shields.io/badge/React-18-087EA4?logo=react&logoColor=white)](frontend/package.json)
[![MySQL 8](https://img.shields.io/badge/MySQL-8-00758F?logo=mysql&logoColor=white)](docker-compose.yaml)
[![Redis 8](https://img.shields.io/badge/Redis-8-DC382D?logo=redis&logoColor=white)](docker-compose.yaml)
[![RabbitMQ](https://img.shields.io/badge/RabbitMQ-3-FF6600?logo=rabbitmq&logoColor=white)](docker-compose.yaml)

</div>

## 它是什么

FeedSys 是一个短视频平台：游客可以浏览最新与热门视频，登录用户可以发布视频、关注创作者、点赞、回复评论、查看观看历史和接收实时通知。项目由单个 Go 服务（Gin + GORM + Redis + RabbitMQ）和一个 React 18 单页前端组成，前端构建产物通过 `go:embed` 打包进可执行文件，因此部署时只需要一个二进制。

内置三种信息流，分别演示三种典型的 Feed 系统设计：

| 信息流 | 接口 | 设计 |
| --- | --- | --- |
| **最新 Latest** | `POST /feed/latest` | 基于 `latest_time` 时间戳游标分页，返回 `next_time` / `has_more` |
| **热门 Popularity** | `POST /feed/popularity` | Redis ZSET `v1:feed:popularity_line` 按互动热度排序；登录用户会跳过近期已曝光视频，游客用 `offset` 游标分页 |
| **关注 Following** | `POST /feed/follow` | 按创作者的粉丝量动态选择推（push）/ 拉（pull）/ 混合（hybrid）策略 |

<div align="center">
  <img src="assets/readme/flow.png" alt="Upload → publish → fanout → serve → React UI" width="100%">
</div>

## 功能特性

- **分片上传大文件**：5 MiB 一片，支持断点续传与上传进度查询，单个文件上限 200 MiB（`backend/internal/video/chunk_handler.go`）。
- **自动封面**：发布时用 FFmpeg 取视频中点帧生成 JPEG 缩略图，并限制并发解码数量。
- **互动与异步处理**：点赞、评论、关注均通过 RabbitMQ 事件驱动，由后台 worker 更新计数与热度，配合事务 Outbox 表保证消息不丢。
- **实时通知**：通过 Server-Sent Events（`/notification/stream`）推送点赞、评论和关注通知。
- **评论艾特 AI 助手**：评论中的 `@ai` 会触发一个独立运行的 Python 智能体（LangGraph + DeepSeek，经 gRPC 调用），在评论区自动生成回复，并带有多层护栏（意图识别、敏感词、围栏）。
- **可验证的核心逻辑**：关注流策略、关注流读取、热门流分页、封面生成与静态资源嵌入均有单元测试（`go test ./...`）。

## 技术栈

- **后端**：Go 1.27.4、Gin 1.12、GORM、MySQL 8、Redis 8、RabbitMQ（`amqp091-go`）、JWT（`golang-jwt/v5`）、gRPC
- **前端**：React 18.3、Vite 5、lucide-react、`@noble/hashes`（前端计算文件哈希）
- **AI 智能体**（可选）：Python 3.11+、`grpcio`、`langgraph`、`langchain-openai`（OpenAI 兼容接口）

## 快速开始

### 前置条件

- **Go 1.27.4 或更高版本**
- 支持 `docker compose up --wait` 的 Docker Compose
- （可选）上传本地 MP4 时需要的 FFmpeg：`ffmpeg` 与 `ffprobe` 需在启动 Go 程序的终端 PATH 中；也可以在上传弹窗里展开 “Video and Thumbnail URLs” 直接填写可播放的视频链接
- 无需安装 Node.js 或 Python —— 仓库已经包含预构建前端资源（`backend/web/react/`）

### 1. 启动依赖服务

```bash
git clone https://github.com/JinmingSu2003/feedsys.git
cd feedsys
docker compose up -d --wait
```

Docker Compose 会启动 MySQL（宿主机 `3307`，库名 `feed`）、Redis（`6379`，密码 `123456`）和 RabbitMQ（`5672`，管理台 `http://localhost:15672`，账号 `admin` / `password123`）。数据保存在 Docker 命名卷中。

### 2. 初始化数据库并启动

```bash
cd backend
go run ./cmd -init-db
```

`-init-db` 会用 GORM AutoMigrate 创建账号、视频、点赞、Outbox、历史、关注、粉丝和评论表，然后启动 HTTP 服务（默认 `:9090`）以及所有后台消费者。之后再次运行只需：

```bash
go run ./cmd
```

打开 [http://localhost:9090](http://localhost:9090)。新初始化的数据库没有任何示例视频——注册账号、登录，点击 “Publish Video” 上传第一个作品即可。

### 3. 验证接口

```bash
curl -fsS http://localhost:9090/feed/latest \
  -H 'Content-Type: application/json' \
  -d '{"limit":5}'
```

空数据库返回：

```json
{"video_list":[],"next_time":0,"has_more":false}
```

### 4. 停止服务

按 `Ctrl+C` 停止 Go 服务，然后在仓库根目录执行 `docker compose stop`。上传的视频与封面保存在 `backend/.run/uploads/videos/`，Docker 卷中保留数据库与消息中间件数据。

## 分模块运行

### 前端开发（热更新）

前端通过 Vite 代理把 API 请求转发到 Go 后端，默认目标是 `http://127.0.0.1:9090`，可用 `VIDEO_FEED_BACKEND` 覆盖：

```bash
cd frontend
npm install
VIDEO_FEED_BACKEND=http://127.0.0.1:9090 npm run dev
```

开发服务器默认监听 `127.0.0.1`。构建产物会直接写入 `backend/web/react/`，并由 `go:embed` 打包：

```bash
npm run build
```

### AI 评论智能体（可选）

不启动智能体时，平台其他功能完全可用；只是评论中的 `@ai` 不会被回复。启动步骤如下：

1. 在 `backend/.env` 中配置模型接入信息（该文件已在 `.gitignore` 中忽略）：

   ```dotenv
   OPENAI_API_KEY=sk-...
   OPENAI_BASE_URL=https://api.deepseek.com/v1
   MODEL_NAME=deepseek-chat
   ```

2. 安装依赖并启动 gRPC 服务（默认 `127.0.0.1:50051`；Go 侧已内置该地址的 gRPC 客户端）：

   ```bash
   cd backend
   python -m venv .venv && source .venv/bin/activate
   pip install grpcio grpcio-tools aiosqlite langgraph langchain-openai python-dotenv pydantic
   python -m agent.agent_api.grpc_server
   ```

会话状态保存在 `backend/.feed-agent/`（SQLite checkpoint）。

## 配置

### 配置文件

`backend/configs/` 下有 `config.yaml`、`config.compose-local.yaml`、`config.docker.yaml` 三个 YAML 模板。需要注意：当前 `internal/app/app.go` 直接使用代码内置的默认配置（`DefaultLocalConfig()`），启动时并不会加载这些 YAML，实际生效的连接参数来自下面的环境变量与内置默认值。

### 环境变量

以下环境变量实际生效，其中 `MYSQL_*`、`RABBITMQ_*`、`SERVER_PORT` 等由 `internal/config` 提供覆盖能力（`ApplyEnvOverrides`），部署时请以此为准：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `MYSQL_DSN` | `root:123456@tcp(127.0.0.1:3307)/feed?...` | 完整的 MySQL DSN，优先级最高 |
| `MYSQL_HOST` / `MYSQL_PORT` | `127.0.0.1` / `3307` | 数据库地址（仅在使用 `config.Load` 时生效，见上方说明） |
| `MYSQL_USER` / `MYSQL_ROOT_PASSWORD` / `MYSQL_PASSWORD` / `MYSQL_DATABASE` | `root` / `123456` / `feed` | 数据库账号与库名 |
| `REDIS_HOST` / `REDIS_PORT` / `REDIS_PASSWORD` / `REDIS_DB` | `localhost` / `6379` / `123456` / `0` | Redis 连接（当前启动流程会读取） |
| `RABBITMQ_URL` | `amqp://admin:password123@127.0.0.1:5672` | 完整的 AMQP 连接串（当前启动流程会读取） |
| `RABBITMQ_HOST` / `RABBITMQ_PORT` / `RABBITMQ_USER` / `RABBITMQ_PASS` | `localhost` / `5672` / `admin` / `password123` | RabbitMQ 连接（仅在使用 `config.Load` 时生效） |
| `SERVER_PORT` | `9090` | HTTP 监听端口由 `app.Run` 中的 `r.Run(":9090")` 写死，此变量目前不改变实际端口 |
| `JWT_SECRET` | 未设置时随机生成 | **生产环境必须设置**，否则重启后所有 token 失效 |
| `FOLLOW_FEED_MODE` | `hybrid` | 关注流分发策略：`push` / `pull` / `hybrid` |
| `FOLLOW_FEED_PUSH_MAX` | `50000` | hybrid 模式下走写扩散的最大粉丝数阈值 |
| `VIDEO_FEED_BACKEND` | `http://127.0.0.1:9090` | 仅前端开发时 Vite 代理目标 |

### 关注流策略

- `push`：发布视频时将时间线写入每个粉丝的 Redis 收件箱，读取快。
- `pull`：发布时只写 Outbox，读取时合并被关注者的作品。
- `hybrid`（默认）：粉丝数 ≤ `FOLLOW_FEED_PUSH_MAX` 的创作者走写扩散；超过阈值的大 V 按拉取合并，避免写放大。

策略实现见 `backend/internal/follow/feed_policy.go`，消费端与读取端共用同一份配置，保证行为一致。

## 项目结构

```
feedsys/
├── backend/
│   ├── cmd/main.go            # 入口：-init-db 建表后启动 API 与消费者
│   ├── cmd/covers/            # 批量补生成封面的小工具
│   ├── configs/               # YAML 配置
│   ├── internal/
│   │   ├── app/               # 依赖装配：MySQL、Redis、RabbitMQ、worker、路由
│   │   ├── api/               # 路由注册（按领域拆分）
│   │   ├── account/ video/ like/ comment/ follow/ history/ feed/ ai/   # 业务域
│   │   ├── worker/            # 点赞、评论、时间线、通知、Agent 消费者与 SSE Hub
│   │   ├── infra/             # MySQL / Redis / RabbitMQ 封装
│   │   ├── middleware/jwt/    # JWT 鉴权与软鉴权
│   │   └── config  auth  errors
│   ├── agent/                 # Python 智能体：LangGraph 图、工具、提示词、gRPC
│   └── web/                   # go:embed 静态资源与前端构建产物
├── frontend/                  # React 18 + Vite 源码
├── assets/readme/             # README 配图
└── docker-compose.yaml        # MySQL 8 / Redis 8 / RabbitMQ
```

## 主要接口

所有接口均使用 JSON。带 🔒 的接口需要请求头 `Authorization: Bearer <token>`。

| 分组 | 接口 | 说明 |
| --- | --- | --- |
| 账号 | `POST /account/create`、`POST /account/login`、`POST /account/refresh` | 注册、登录、刷新 token |
| 账号 | `GET /account/logout` 🔒、`GET /account/profile` 🔒 | 登出、个人主页（作品 + 粉丝/关注数） |
| 视频 | `POST /video/init-upload`、`/upload-chunk`、`/complete-upload`、`/upload-status` 🔒 | 分片上传流程 |
| 视频 | `POST /video/publish` 🔒、`POST /video/delete` 🔒 | 发布与删除作品 |
| 视频 | `POST /video/like` 🔒、`/unlike` 🔒、`/list-my-like` 🔒、`POST /video/comment-count` | 点赞相关 |
| 信息流 | `POST /feed/latest`、`POST /feed/popularity` | 最新流、热门流（软鉴权，游客可用） |
| 信息流 | `POST /feed/follow` 🔒 | 关注流，入参 `limit` / `latest_time` / `latest_id` |
| 关注 | `POST /follow/follow`、`/unfollow`、`GET /follower-count`、`/followers`、`/my-following` 🔒 | 关注关系 |
| 评论 | `POST /comment/getall`、`POST /comment/publish` 🔒、`/comment/delete` 🔒 | 评论列表、发表、删除 |
| 历史 | `POST /history/add` 🔒、`GET /history/getall?include=videos` 🔒 | 观看历史 |
| 通知 | `GET /notification/stream`（SSE）、`POST /notification/list`、`/markRead`、`/unreadCount` 🔒 | 实时与历史通知 |
| 智能体 | `POST /agent/chat` 🔒 | 向 AI 助手提问（异步，回复以评论形式出现） |

## 运行测试

```bash
cd backend && go test ./...
```

覆盖关注流策略（`internal/follow/feed_policy_test.go`）、关注流服务（`internal/feed/follow_service_test.go`）、热门流分页（`internal/api/popularity_test.go`）、封面生成（`internal/video/cover_test.go`）以及静态资源嵌入（`internal/web_test.go`）。

## 常见问题

**启动时报连接失败？** 确认 `docker compose ps` 中三个服务都是 `healthy`，并检查是否有本机 MySQL 占用了 `3307`。

**上传本地视频失败？** 检查 `ffmpeg` / `ffprobe` 是否在 PATH 中；或改用 URL 方式发布。

**`@ai` 评论没有回复？** Go 服务需要能连到 `127.0.0.1:50051` 的 Python 智能体；智能体不可用时会返回固定兜底文案 “当前不可用哦”。

**重启后所有人都需要重新登录？** 说明没有设置 `JWT_SECRET`，程序每次启动都会随机生成密钥。

## License

本项目基于 [MIT License](LICENSE) 发布。
