# 影流前端速读

项目使用 [React 18.3.1 和 Vite](package.json)。先从 [main.jsx](src/main.jsx) 看起，`<App />` 是根组件，React 把它渲染到 [index.html](index.html) 的 `#root` 里。

## 先看一条视频如何出现在首页

打开 [App.jsx](src/App.jsx)，先搜 `<Feed key=`，找到播放器接收数据的位置。这里的 `{...visible}` 会把对象的字段逐个传给组件，相当于写了 `videos={visible.videos}`、`pending={visible.pending}` 等。传给组件的这些参数叫 props。

1. **找数据来源。** 在 App 里搜 `const latest`。最新、热门、关注都调用 [useVideoFeed](src/useVideoFeed.js)，各自保存列表。这样切换栏目后再回来，还能用之前加载的数据。
2. **看第一条请求。** 在 `useVideoFeed.js` 末尾找 `load(true)`，再往上看 `load` 的定义。最新流向 `POST /feed/latest` 请求 10 条视频。可以对照 [Go 路由](../backend/internal/api/feed.go) 的 `handler.ListLatest`。
3. **跟踪返回值。** [api.js](src/api.js) 的 `request` 解析 JSON，`normalizeVideo` 把 `play_url` 转成 `playURL`。Hook 调用 `setFeed` 更新状态，React 重新渲染 App，把新列表传给 Feed。
4. **找画面和翻页。** 在 [Feed.jsx](src/Feed.jsx) 搜 `videos.map`。每条记录对应一张 `VideoCard`，其中的 `<video>` 使用 `video.playURL`。滑到最后三条时，`loadMore()` 会通过 App 调用 `load(false)` 追加下一页。

## 再看点一次爱心会发生什么

在 [Feed.jsx](src/Feed.jsx) 搜 `onLike(video, !liked)`。如果视频还没点赞，`!liked` 就是 `true`。沿着回调找回 [App.jsx](src/App.jsx) 的 `onLike: like`，再跳到 `function like`。

- 未登录时，`setDialog('account')` 让页面显示登录框。
- 已登录且允许操作时，`setChanges` 先更新爱心和数字，随后请求 [点赞或取消点赞接口](../backend/internal/api/video.go)。成功后同步“我的点赞”，失败时恢复原值。
- 重新渲染时，Feed 通过 `getLike(video)` 取出 `liked`、`count` 和 `pending`，传给卡片更新按钮。

读其他按钮也可以从 `onClick` 开始，依次找回调、状态更新和使用这份状态的 JSX。

## 读代码时常见的写法

| 写法 | 在本项目里怎么读 |
| --- | --- |
| `<VideoCard video={video} />` | JSX 用标签表示组件，花括号里是 JavaScript 表达式。 |
| `const [section, setSection] = useState(...)` | `section` 是这次渲染的栏目，调用 `setSection` 让 React 用新栏目重新渲染。 |
| `useEffect(..., [videos])` | 首次渲染后和列表引用变化后执行。Feed 用它监听哪些卡片进入了视野，返回的函数负责解除监听。 |
| `useRef(null)` | 跨渲染保存一个值。例如 `player.current` 指向视频元素，修改 ref 本身不会触发重新渲染。 |
| `useVideoFeed(...)` | 项目自定义的 Hook，把请求、分页和状态管理放在一起，返回数据和操作函数。 |

## 按功能找文件

| 功能 | 阅读入口 |
| --- | --- |
| 登录、发布、通知 | [Dialogs.jsx](src/Dialogs.jsx) 的 `AccountDialog`、`PublishDialog`、`NotificationDialog`，登录续期看 [useSessionRefresh.js](src/useSessionRefresh.js) |
| 评论、关注 | [Comments.jsx](src/Comments.jsx) 的 `submit` 和 `write`，以及 [useFollowing.js](src/useFollowing.js) 的 `toggleFollow` |
| 搜索、AI 问答 | [SearchBar.jsx](src/SearchBar.jsx) 提交关键词，[SearchResults.jsx](src/SearchResults.jsx) 加载结果，[SearchChat.jsx](src/SearchChat.jsx) 处理提问 |
| 观看记录、个人主页 | [useWatchHistory.js](src/useWatchHistory.js) 收集并批量提交记录，[History.jsx](src/History.jsx) 和 [Profile.jsx](src/Profile.jsx) 展示列表 |
| 布局和样式 | 从 JSX 的 `className` 跳到 [styles.css](src/styles.css) 或 [search.css](src/search.css) 搜索对应类名 |

## 对照浏览器看请求

按[项目说明](../README.md)启动 Go 后端，再从仓库根目录运行以下命令。

```sh
cd frontend
npm ci       # 首次安装依赖时运行
npm run dev
```

打开终端里 Vite 输出的地址，在浏览器开发者工具的「网络 / Network」里筛选 `latest` 并刷新。对照请求中的 `latest_time` 和响应中的 `next_time`，在有下一页时滑到列表末尾，观察下一次请求如何使用上次返回的时间。

[Vite 配置](vite.config.js) 默认把接口代理到 `127.0.0.1:9090`。日常修改放在 `frontend/src`。`npm run build` 会把产物写入 `backend/web/react`，由 [Go 服务](../backend/web/web.go) 在编译时嵌入。
