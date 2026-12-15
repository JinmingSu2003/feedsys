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

FeedSys 是一个短视频平台：游客浏览最新与热门视频，登录用户可以发布视频、关注创作者、点赞和评论。内置最新、热门、关注三种信息流，支持分片上传、自动封面和实时通知；评论里 `@ai` 会触发一个独立运行的 AI 助手回复。

## 快速开始

先装好 **Go 1.27.4+** 和 **Docker Compose**。仓库已自带预构建前端，**不需要装 Node.js**。

### 1. 启动依赖

```bash
git clone https://github.com/JinmingSu2003/feedsys.git
cd feedsys
docker compose up -d --wait   # MySQL 3307 / Redis 6379 / RabbitMQ 5672
```

### 2. 建表并运行

```bash
cd backend
go run ./cmd -init-db   # 首次运行建表后自动启动；之后用 go run ./cmd
```

打开 [http://localhost:9090](http://localhost:9090)，注册登录后点 “Publish Video” 上传第一个视频。上传本地 MP4 需要 `ffmpeg` / `ffprobe` 在 PATH 中，也可以直接填视频 URL。

### 3. 验证接口

```bash
curl -fsS http://localhost:9090/feed/latest \
  -H 'Content-Type: application/json' \
  -d '{"limit":5}'
```

空库返回 `{"video_list":[],"next_time":0,"has_more":false}`。停止服务：`Ctrl+C` 后执行 `docker compose stop`。

### 可选：AI 评论助手

不启动时其他功能正常，只是 `@ai` 没有回复。先在 `backend/.env` 填 `OPENAI_API_KEY`、`OPENAI_BASE_URL`、`MODEL_NAME`，再启动 gRPC 服务（`127.0.0.1:50051`）：

```bash
cd backend
pip install grpcio langgraph langchain-openai langchain-core openai python-dotenv pydantic typing_extensions aiosqlite
python -m agent.agent_api.grpc_server
```

### 可选：改前端

```bash
cd frontend
npm install
npm run dev     # 默认代理到 http://127.0.0.1:9090
npm run build   # 产物写入 backend/web/react/，随 Go 一起打包
```

## 常用配置

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `MYSQL_DSN` | `root:123456@tcp(127.0.0.1:3307)/feed?...` | 数据库连接，优先级最高 |
| `REDIS_HOST` / `REDIS_PASSWORD` | `localhost` / `123456` | Redis 连接（启动时读取） |
| `RABBITMQ_URL` | `amqp://admin:password123@127.0.0.1:5672` | 消息队列连接（启动时读取） |
| `JWT_SECRET` | 未设置则随机生成 | **部署时必设**，否则重启后全部 token 失效 |
| `FOLLOW_FEED_MODE` | `hybrid` | 关注流策略：`push` / `pull` / `hybrid` |
| `FOLLOW_FEED_PUSH_MAX` | `50000` | hybrid 模式下走写扩散的粉丝数上限 |

测试：`cd backend && go test ./...`

## 常见问题

- **连不上依赖**：`docker compose ps` 确认三个服务 `healthy`，并检查本机 `3307` 端口是否被占用。
- **上传本地视频失败**：确认 `ffmpeg` / `ffprobe` 在 PATH 中，或改用视频 URL。
- **`@ai` 没回复**：Go 服务连不到 `127.0.0.1:50051` 的 Python 助手。

## License

本项目基于 [MIT License](LICENSE) 发布。
