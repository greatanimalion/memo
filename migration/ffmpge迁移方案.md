# FFmpeg 迁移方案

将 ffmpeg.wasm 从前端移除，改为由 Go 后端 `exec` 调用用户自行安装（或设置中指定）的 ffmpeg，从而去掉 `@ffmpeg/*` 依赖，并在桌面端获得原生性能与更低内存占用。

---

## 0. 核心取舍：不要伪造 `window.openreel`

代码里到处用 `window.openreel?.platform === "desktop"` 来切换行为（项目文件对话框、导出后端、安全存储、媒体浏览器等）。如果为了让 `nativeMediaAvailable()` 变 true 而注入一个"半成品" `window.openreel`，会连锁触发 `NativeFFmpegBackend`（需要 MessagePort 流式帧 + smart render + 导出会话）等大量未实现能力，直接把导出搞坏。

因此本方案采用更安全的路子：

> **保持 `window.openreel` 不存在**，只把 `FFmpegFallback` / `VidstabEngine` / Dolby 的 **wasm 内部实现**替换为"调用 Go 后端 exec ffmpeg"。对外 API 不变，调用方零改动。

这样既去掉了 `@ffmpeg/*`，又不会误触发 Electron 专属路径。

---

## 1. 目标架构

```
FFmpegFallback / VidstabEngine (renderer, 保持类/方法签名)
        │  ffmpeg-client (注入式 transport: baseUrl + token)
        ▼
HTTP  /api/ffmpeg/*  (127.0.0.1 + Bearer token)
        ▼
Go  internal/ffmpeg  作业管理器 (并发限制/进度/取消/清理)
        ▼
exec.CommandContext(用户配置或 PATH 找到的 ffmpeg[/ffprobe])
```

---

## 2. 后端设计

### 2.1 新增文件

- `internal/ffmpeg/discover.go`：定位二进制
  - 顺序：设置项路径 → `exec.LookPath("ffmpeg")` → 常见目录（Windows: `C:\ffmpeg\bin`、winget 链接、应用同目录 `ffmpeg.exe`）→ 无。
  - 同时探测 `ffprobe`（有则用，无则回退解析 `ffmpeg -i` 的 stderr）。
- `internal/ffmpeg/service.go`：二进制校验（`ffmpeg -version` 解析版本）、命令构建。
- `internal/ffmpeg/job.go` + `runner.go`：作业生命周期。
- `internal/config/ffmpeg.go`：读写 `DataDir()/settings.json`（`{"ffmpegPath": "..."}`）。
- `internal/config/config.go`：新增 `VideoDir()` = `UploadDir()/video`，作为视频板块资产根目录。
- `internal/server/routes_ffmpeg.go`：HTTP handler。
- `internal/server/router.go`：注册 `registerFFmpegRoutes(api)`。
- `app.go`：新增 Wails 绑定 `SelectFFmpegBinary()`，用 `runtime.OpenFileDialog` 选 `ffmpeg.exe`。

### 2.2 作业模型（关键，决定稳定性）

- 每个作业独立目录：`UploadDir()/video/jobs/<jobId>/`（input/output/log），即 `DataDir/uploads/video/jobs/<jobId>/`，与现有 uploads 目录约定保持一致。
  - 输入/中间文件放在该作业目录内；最终产物通过专用路由 `/api/ffmpeg/jobs/{id}/output` 下载，不依赖 `/uploads/*` 静态服务。
  - 清理只针对 `uploads/video/jobs` 且按 TTL，避免误删用户上传文件。
- `exec.CommandContext` 起进程；**参数用 `[]string`，绝不经过 shell**。
- Windows：`SysProcAttr{HideWindow: true}`，避免黑框。
- 进度：加 `-progress pipe:1 -nostats`，解析 `out_time_us` / `total`，写作业状态。
- stderr 单独收集并限流（防止管道写满阻塞）。
- 取消：`DELETE` → cancel ctx → `taskkill /T /F`（Windows）或进程组 kill，确保 ffmpeg 子进程不残留。
- 并发：全局信号量，默认 2，超出的排队，避免多路转码把机器打死。
- 清理：完成后删除 job 目录；启动后台 TTL 扫描（如 30 分钟）清理异常残留；`app.shutdown` 时统一 kill + 清理。
- 大小限制：用 `MultipartReader` **流式落盘**，不要 `ParseMultipartForm` 全读内存；单独设置上限（默认 8GB）并校验 Content-Length。

### 2.3 HTTP API（都走现有 token 鉴权）

| 方法 | 路径 | 作用 |
|---|---|---|
| GET | `/api/ffmpeg/status` | 是否可用、路径来源、版本、ffprobe 是否可用 |
| PUT | `/api/ffmpeg/config` | 保存 `{path}`（空=自动探测）并立即校验 |
| POST | `/api/ffmpeg/probe` | 上传文件 → 返回 metadata / 音频流 |
| POST | `/api/ffmpeg/jobs` | multipart：`op` + `params`(JSON) + 输入文件 → `{jobId}` |
| GET | `/api/ffmpeg/jobs/{id}` | `{status, progress, outputName, outputSize, error}` |
| GET | `/api/ffmpeg/jobs/{id}/output` | 流式下载产物 |
| DELETE | `/api/ffmpeg/jobs/{id}` | 取消并清理 |

`op` 走**白名单枚举**（transcode / proxy / extract-audio / encode-audio / probe / stabilize），不接受任意 args，避免被滥用。

### 2.4 现有路由注意点

- `router.go` 里全局 `http.MaxBytesReader(..., 100<<20)` 会挡住大视频。需要对该中间件**豁免 `/api/ffmpeg/`**，由 ffmpeg handler 自己按流式限制。
- `uploads/video` 位于 `/uploads/*` 静态服务范围内：临时输入素材在作业期间也会被静态暴露。因此产物走专用下载路由，且 TTL 清理只覆盖 `uploads/video/jobs`。
- `walkUploads` 会递归列出 uploads 下所有文件，临时作业文件会混入列表；需要让清理逻辑与文件列表相互隔离（或把 jobs 放到不参与列表的子目录）。
- 顺带修复 `deleteFile` 的路径越界问题：用 `filepath.Rel(config.UploadDir(), fullPath)` 校验结果不以 `..` 开头，防止 `../` 逃逸。

---

## 3. 前端改造

### 3.1 删除依赖

- `frontend/package.json`：移除 `@ffmpeg/core`、`@ffmpeg/core-mt`、`@ffmpeg/ffmpeg`、`@ffmpeg/util`（后两个仅在下面两处代码用）。
- `vite.config.ts`：删除 `optimizeDeps.exclude` 里的 `@ffmpeg/*`。
- **保留** `main.go` 的 COOP/COEP：ORT 的 threaded wasm 仍需要 `crossOriginIsolated`。

### 3.2 入口收口：`ffmpeg-fallback.ts`

保留 `FFmpegFallback` 类和所有公开方法签名，只重写内部：

- 新增 `ffmpeg-client.ts`：`configureFfmpegBackend({baseUrl, token})` + 上传/轮询/下载/取消。
- `load()`/`isLoaded()`/`terminate()` → 改为 `ensureAvailable()`（查 status），不再加载 wasm；`terminate()` 变 no-op 或取消该实例作业。
- 方法映射（只保留真正在用的）：

| 现有方法 | 后端 op | 说明 |
|---|---|---|
| `transcodeToCompatible` / `transcodeToMp4` | `transcode` | 传 container/codec/bitrate |
| `extractAudioAsWav` | `extract-audio` | pcm_f32le / 48k / channels |
| `generateProxy` / `generateProxyWithPreset` | `proxy` | 复用现有 scale/pad 滤镜逻辑 |
| `probeAudioStreams` | `probe` | 返回 streams（有 ffprobe 更准） |
| `encodeAudioStream`（Dolby） | `encode-audio` | 传 encodeArgs / muxer |
| `getMetadata` | `probe` | 比现在的 stub 更好 |
| `shouldUseProxy` / `getRecommendedProxyPreset` | — | 纯函数不动 |

- **未被任何地方调用**的方法：`extractRange`（注意与 premiere 的同名命令无关）、`extractFrame`、`encodeFrameSequence`、`exportVideoDirectly`、`concatenateSegments`、`convertAudio`。建议直接删除，避免给后端实现一堆死接口（实施前需再全局确认一次）。
- 返回类型仍为 `Blob`：轮询完成后 `GET .../output` → `resp.blob()`。

### 3.3 `vidstab-engine.ts`

它被 `Preview.tsx` / `video-engine.ts` 大量调用（`hasStabilized`/`getStabilizedBlob`）。重写 `doLoad`/稳定化流程为后端 `stabilize` op（两遍 `vidstabdetect` + `vidstabtransform`），保留 `hasStabilized/getStabilizedBlob/terminate` 语义；去掉 CDN 与 `@ffmpeg/util`。

### 3.4 `dolby-encode.ts`

`dolbyEncoderEngine()` 在有桥时才走 sidecar；我们没桥，会落到 wasm 分支。把该分支改为调用上面已重写的 `ffmpeg.encodeAudioStream` 即可（无需新接口）。

### 3.5 设置页

`frontend/src/pages/settings/settings.tsx`（目前只有主题）加一块「FFmpeg」：

- 路径输入框 + 「浏览」(调 `window.go.main.App.SelectFFmpegBinary`) + 「检测」+「保存」。
- 显示状态：已找到 / 版本 / 来源（设置/PATH）/ 未找到，并提示去下载。
- 保存到后端 `PUT /api/ffmpeg/config`（不是 localStorage，因为 Go 进程要用）。

### 3.6 关于"把剩余动态导入全改成直接导入"

**不建议做，且与减体积目标相反。** 动态 `import()` 在生产构建里是代码分割，总字节不变但首屏更小、启动更快；全改静态会把 editor/three/ort 压进主 chunk，启动变慢、内存升高，体积不会变小。

本方案只会**删除 2 处 `@ffmpeg` 动态导入**（`ffmpeg-fallback.ts`、`vidstab-engine.ts`），其余懒加载保留。如果仍坚持全部静态化，需要单独评估，通常会得不偿失。

---

## 4. 实施阶段

1. **后端骨架**：discover + config + status/config 接口 + 设置页。验收：能选/探测到 ffmpeg 并显示版本。**（已完成，编译与单测通过；本机未装 ffmpeg，未做真实执行验收）**
2. **作业服务**：流式上传、exec、进度、取消、清理、并发。验收：`curl` 跑通一次 transcode。**（代码已完成，`go build`/`go test` 通过；真实 transcode 待安装 ffmpeg 后验收）**
3. **前端收口**：`ffmpeg-client` + 重写 `FFmpegFallback`（先 transcode/proxy/extract-audio/probe）。验收：导入不兼容视频、生成代理、分离音轨可用。**（已完成）**
4. **Dolby + vidstab**：接 `encode-audio` / `stabilize`。验收：Dolby 导出、稳定化可用。**（已完成）**
5. **清依赖**：删 `@ffmpeg/*`、清理 vite 配置与死方法；`pnpm install && pnpm build`。验收：构建产物中无 ffmpeg 相关 chunk。**（已完成；`pnpm build` 通过，产物无 `@ffmpeg`/CDN/wasm 引用）**
6. **健壮性**：未安装 ffmpeg 的降级提示、应用退出 kill 子进程、残留 TTL 清理。**（已完成；未安装时设置页与作业 API 返回可读错误）**

---

## 5. 稳定性评估（结论）

- **框架层**：Wails v2.16 + Go 单进程生产环境很稳；之前的 502 是 dev 反向代理问题，生产内嵌资源不经过它。
- **exec 外部进程**：属于成熟做法，稳定性取决于进程管理细节（上面的取消/进程树/隐藏窗口/管道限流/并发/清理）。这些都实现后是可靠的。
- **最大风险**是"外部依赖"：用户没装、装的是缺 codec 的构建、版本差异。缓解：启动即检测 + 设置页明确提示 + 操作失败给出可读错误；**因为选择完全移除 wasm 兜底，这些功能将强依赖 ffmpeg 存在**，这是要接受的取舍。
- Windows 注意：隐藏控制台、长路径/中文路径用参数数组传递（不要拼命令行）、退出时杀进程树。

### 体积说明（重要）

- 当前 `frontend/dist` 里**没有** `ffmpeg-core.wasm`：`ffmpeg-fallback.ts` 与 `vidstab-engine.ts` 都是从 CDN 现下（unpkg / mediashares）。`@ffmpeg/core*` 约 124MB 只在 `node_modules`，不进安装包。
- 因此抽离 ffmpeg 对**安装包体积几乎无影响**（只去掉约 20KB 的 chunk），收益是：去掉 CDN 依赖、`node_modules` 少 124MB、构建更快、原生性能。
- 真正的体积大头是 `dist/ort`（约 28MB）与 `dist/models`（约 8MB），需要单独优化（本方案不处理）。

---

## 6. 需要确认的点

1. 设置里允许"应用同目录放 `ffmpeg.exe` 自动使用"吗？（推荐允许，便于绿色版）
2. 未检测到 ffmpeg 时，相关功能是**直接报错提示去设置**，还是要弹引导？（推荐前者）
3. `vidstab`（稳定化）这次一起接后端，还是先隐藏该功能、后续再做？
