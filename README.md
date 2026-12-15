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

## 快速开始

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

打开 [http://localhost:9090](http://localhost:9090)
### 3. 验证接口

```bash
curl -fsS http://localhost:9090/feed/latest \
  -H 'Content-Type: application/json' \
  -d '{"limit":5}'
```

空库返回 `{"video_list":[],"next_time":0,"has_more":false}`。停止服务：`Ctrl+C` 后执行 `docker compose stop`。

### AI 评论助手

在 `backend/.env` 填 `OPENAI_API_KEY`、`OPENAI_BASE_URL`、`MODEL_NAME`，再启动 gRPC 服务（`127.0.0.1:50051`）：

```bash
cd backend
pip install grpcio langgraph langchain-openai langchain-core openai python-dotenv pydantic typing_extensions aiosqlite
python -m agent.agent_api.grpc_server
```

