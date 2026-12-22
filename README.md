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
docker compose up -d --wait   # MySQL 3307 / Redis 6379 / RabbitMQ 5672 / Elasticsearch 9200
```

### 2. 建表并运行

```bash
cd backend
go run ./cmd -init-db   # 首次运行建表后自动启动；之后用 go run ./cmd
```

从旧版 Outbox 升级时，先停掉旧版 Go 服务，再用 `-init-db` 启动一次，为 `outbox_msgs` 增加 `author_id`。旧版发布事件仍可消费。不要让旧消费者和新版同时消费视频队列，旧消费者无法识别删除事件。

发布和删除会在同一个 MySQL 事务中更新视频和写入事件。VideoWorker 收到 RabbitMQ 的投递确认后清理事件，再由消费者异步更新最新流、热门流、关注流和已启用的搜索索引。摘要生成器是可选的，未接入时保留已有摘要。

打开 [http://localhost:9090](http://localhost:9090)。

### 3. 验证接口

```bash
curl -fsS http://localhost:9090/feed/latest \
  -H 'Content-Type: application/json' \
  -d '{"limit":5}'
```

空库返回 `{"video_list":[],"next_time":0,"has_more":false}`。停止服务：`Ctrl+C` 后执行 `docker compose stop`。

### 启用视频搜索

在仓库根目录运行以下命令，用本地 Compose 的证书和密码启动 Go 服务。首次建表时在最后一行追加 `-init-db`。

```bash
mkdir -p backend/.run
docker compose cp elasticsearch:/usr/share/elasticsearch/config/certs/http_ca.crt backend/.run/http_ca.crt
cd backend
ELASTIC_PASSWORD="${ELASTIC_PASSWORD:-123456}" go run ./cmd
```

顶部搜索框支持视频标题、描述、AI 摘要和作者名。登录前也可以搜索。按 `/` 聚焦，方向键选建议，回车搜索。可用 `/?q=关键词` 直接打开结果页。

服务启动时检查或创建 `videos` 索引，VideoWorker 异步同步视频的发布与删除。启动时不会回填历史视频。如果未设置 `ELASTIC_PASSWORD` 或连接失败，搜索接口返回 503，其他功能可以继续使用。修复配置后需重启 Go 服务。

### AI 搜索与评论助手

登录后可在搜索结果的视频上方连续提问。发送问题时，助手会参考搜索词和当前排序前 20 条视频的标题、作者、简介及已有摘要。打开视频再返回可继续对话。重新搜索、刷新页面或点击“新对话”会开始新的会话。

搜索对话和评论区的 `@ai` 共用 `POST /agent/chat`。搜索对话直接在页面内显示回复，不发布评论。未启动助手时仍可搜索和观看视频。

在 `backend/.env` 填写 `OPENAI_API_KEY`、`OPENAI_BASE_URL` 和 `MODEL_NAME`，然后启动 gRPC 服务（`127.0.0.1:50051`）。

```bash
cd backend
pip install grpcio langgraph langchain-openai langchain-core openai python-dotenv pydantic typing_extensions aiosqlite
python -m agent.agent_api.grpc_server
```
