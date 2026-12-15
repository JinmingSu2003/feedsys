# FeedSys

[![License MIT](https://img.shields.io/badge/License-MIT-2ea44f)](LICENSE)
[![Go 1.27.4](https://img.shields.io/badge/Go-1.27.4-00ADD8?logo=go&logoColor=white)](backend/go.mod)
[![React 18](https://img.shields.io/badge/React-18-087EA4?logo=react&logoColor=white)](frontend/package.json)

FeedSys is a short-form video platform built with Go, Gin, and React. Guests can browse the latest and trending videos. Signed-in users can publish videos, follow creators, like videos, reply to comments, view their watch history, and receive real-time notifications.

The platform implements three types of feeds. The **Latest Feed** uses timestamp-based pagination, the **Trending Feed** ranks videos by engagement, and the **Following Feed** dynamically selects a content distribution strategy based on each creator's follower count. An optional Python agent responds to `@ai` mentions in the comment section.


## Quick Start

Make sure you have **Go 1.27.4 or later** and a version of Docker Compose that supports `docker compose up --wait`. The repository includes [prebuilt frontend assets](backend/web/react/), which Go embeds directly into the executable. You can run the application without installing Node.js or Python.

To upload local MP4 files, install FFmpeg and make sure both `ffmpeg` and `ffprobe` are available in the PATH of the terminal running the Go application. Alternatively, expand "Video and Thumbnail URLs" in the publish dialog and enter a directly playable video URL.

```bash
git clone https://github.com/JinmingSu2003/feedsys.git
cd feedsys
docker compose up -d --wait
cd backend
go run ./cmd -init-db
```

Docker Compose starts MySQL, Redis, and RabbitMQ. On the first run, the `-init-db` flag creates the required database tables, then starts the HTTP server and background message consumers. Once the tables exist, simply run `go run ./cmd` from the `backend/` directory.

Open [http://localhost:9090](http://localhost:9090). A newly initialized database contains no sample videos. Create an account, sign in, and click "Publish Video" to upload your first video. The web interface supports chunked uploads of MP4 files up to **200 MiB**. The server automatically extracts a frame from the midpoint of each video to use as its thumbnail.

To test the Latest Feed API, open another terminal and run the following command. No authentication is required.

```bash
curl -fsS http://localhost:9090/feed/latest \
  -H 'Content-Type: application/json' \
  -d '{"limit":5}'
```

An empty database returns the following response.

```json
{"video_list":[],"next_time":0,"has_more":false}
```

To shut down the application, press `Ctrl+C` to stop the Go server, then run `docker compose stop` from the repository root. Database and message broker data are persisted in Docker named volumes. Uploaded videos and thumbnails are stored in `backend/.run/uploads/videos/`.