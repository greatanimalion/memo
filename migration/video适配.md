# Video Editor 适配清单

> 目标：把 `frontend/video-editor` 从「独立 Web/Electron 应用」收敛为「本项目 Wails/WebView2 内嵌编辑器」，删除移动端、Electron 桌面壳、PWA、Safari/WebKit、外部云服务等不可达兼容逻辑，并修复集成层问题。
>
> 原则：**不伪造 `window.openreel`**（与 `migration/ffmpge迁移方案.md` 的取舍一致）。当前运行环境是 WebView2（Chromium），没有 Node/Electron bridge，因此所有 `window.openreel?.platform === "desktop"` 分支按「不可达」处理，优先删除而不是补齐。

---

## 0. 框架逻辑速览

### 0.1 入口链路

```
routes/index.tsx  (主应用 createHashRouter)
  └─ /video
      ├─ dev   → @video-entry = src/pages/video/video-eager.tsx（静态导入，避免 dev 请求风暴）
      └─ build → @video-entry = src/pages/video/video.tsx（React.lazy）
                    ├─ 注入 globalThis.__OPENREEL_FFMPEG_BACKEND__ = { baseUrl, token }
                    ├─ setHostNavigate(...) 接管编辑器内部路由
                    ├─ initWebI18n() + followLanguageDictionary()
                    ├─ 无工程时 createNewProject("未命名项目")
                    └─ <AppProviders><EditorInterface /><ToastContainer /></AppProviders>
```

### 0.2 EditorInterface 结构

- 顶栏 `Toolbar`（菜单、工程名、导出、AI、协作、设置）
- `ProjectLockBanner` / `MissingFontsBanner`
- 工作区 CSS Grid：`rail` + `media`(AssetsPanel) + `stage`(Preview) + `inspector`(InspectorPanel) + `chat`(ChatPanel) + `timeline`(Timeline)
- 可拖拽分栏：`media/inspector/chat` 宽度、timeline 高度，持久化在 `workspace-layout-store`
- 懒加载：`SettingsDialog`、`ExportDialog`、`ScreenRecorder`、`CollaborationDialog`、`CompressDialog`、`TourHost`、`KeyboardShortcutsOverlay`、`ChangesPanel`、`ChatPanel`
- 启动副作用：`useEditorInitialization`、`useAutoSave`、`startProxyIngest`、`startAudioRackSync`、`startAudioOutputService`、`startLinkedCompHost`、`applyPendingWorkspace`、`usePreviewProxyPreference`

### 0.3 状态与服务

- Zustand stores：`project-store`、`ui-store`、`timeline-store`、`settings-store`、`theme-store`、`editor-workspace-store`、`export-queue-store`、`preview-proxy-store`、`onboarding-store`、`project-manager-store`、`plugin-manager-store` 等
- 核心引擎：`@openreel/core`（渲染、解码、导出、设备能力、插件）
- 媒体/转码：`FFmpegFallback` → `ffmpeg-client` → Go `/api/ffmpeg/*`（已迁移）
- 导出：`export-queue` + `WebCodecsBackend`（浏览器）/ `NativeFFmpegBackend`（Electron，当前不可达）
- 代理：`proxy-ingest`（Web 路径）/ `desktop-ingest`（Electron，当前不可达）
- 外部服务：`kieai`（AI 生图）、`collab`（协作）、`agent`/`mcp`（AI Agent）、`api-proxy`/`api-endpoints`（OpenReel Cloud）
- 样式：主应用 `index.css`（Tailwind v4 + `@theme inline` 映射）+ `reference-workspace.css` + `editor-responsive.css`

### 0.4 路由

- 主应用：`createHashRouter`（`#/video`）
- 编辑器：`app/hooks/use-router.ts` 也读写 `window.location.hash`，仅 `EditorMenuBar` 使用
- 集成层 `setHostNavigate` 已接管 `new/editor/welcome/templates/recent`，但 `welcome` 当前是空实现

---

## 1. P0：阻断或明显错误

### 1.1 统一路由，移除编辑器自己的 hash 路由

- [ ] `app/components/editor/EditorMenuBar.tsx:66,161`：`Back to home` 调用 `navigate("welcome")`，而 `setHostNavigate` 对 `welcome` 直接 `return true`，**点击无反应**。
- [ ] `app/hooks/use-router.ts` 与主应用 `createHashRouter` 共用 `window.location.hash`，存在潜在冲突；当前只有 `EditorMenuBar` 使用，建议整体删除。
- [ ] `EditorMenuBar.tsx:389,397` 的 `window.location.hash = "#/welcome"` 位于 desktop 条件内（不可达），删除 desktop 分支时一并删除。
- [ ] `src/pages/video/video.tsx` / `video-eager.tsx` 的 `setHostNavigate`：
  - `new` → 新建空白工程（保留）
  - `editor` → 返回 true（保留）
  - `welcome` → 改为 `navigate("/video")` 或关闭/返回视频列表，不能空实现
- [ ] 删除 `app/hooks/use-router.ts`，`EditorMenuBar` 的 `Back to home` 改为调用宿主传入的回调或直接 `window.history.back()`。

**验收**：点击「Back to home」能离开编辑器回到视频列表/主应用，不出现 `#/welcome`，不白屏。

### 1.2 主题双轨与强制暗色

- [ ] `app/stores/theme-store.ts`：默认 `dark`，持久化 `openreel-theme`，并给 `<html>` 加 `dark` / `data-theme`。
- [ ] `app/components/AppProviders.tsx`：`useLayoutEffect` 再次切换 `<html>.dark` 与 `data-theme`。
- [ ] `app/components/editor/reference-workspace.css:1-80`：`.dark` / `[data-theme="dark"]` 把 `--bg/--fg/--border/--accent...` 固定成暗色。
- [ ] 主应用主题在 `<body>` 的 `theme-*` class（`src/hooks/theme.ts`），而 `index.css` 的 `@theme inline` 映射的是主应用变量（`--text-color`、`--bg-secondary` 等）。
- [ ] 结果：视频页永远暗色；Tailwind 工具类跟随主应用，自定义 CSS 跟随编辑器暗色变量，两套颜色不一致。

**建议**
- [ ] 删除 `theme-store` 的 DOM 写入与 `openreel-theme` 持久化；`AppProviders` 不再操作 `<html>` 主题。
- [ ] 把 `reference-workspace.css` 的 `--bg/--bg-1/--bg-2/--bg-3/--border/--fg/--accent...` 映射到主应用变量（`--bg-color/--bg-primary/--bg-secondary/--border-color/--text-color/--accent-color`），或删除整个 `[data-theme]` 块，统一走主应用变量。
- [ ] 保留 `prefers-reduced-motion` 等无障碍规则。

**验收**：切换主应用 8 套主题，视频编辑器颜色跟随；`localStorage` 不再写入 `openreel-theme`。

### 1.3 导出路径确认：WebCodecs vs Go ffmpeg

- [ ] `ExportDialog.tsx:457-460`：`isDesktop = window.openreel?.platform === "desktop"` 恒 false，`delivery` 恒为 `download`。
- [ ] `export-queue/export-queue-runner.ts:55,100,201`：`desktop` 恒 false，`NativeFFmpegBackend` 分支不可达；`runParallelIfPossible` 使用 `window.openreel!.fs` 也不可达。
- [ ] `services/native-ffmpeg-backend.ts:372`：无 bridge 时直接抛 `NativeFFmpegBackend requires the desktop bridge`。
- [ ] 当前最终导出走浏览器 `WebCodecsBackend` + 下载，**没有走已迁移的 Go ffmpeg 后端**；大分辨率/长视频可能失败或性能差。
- [ ] `motion/export-motion-frame.ts`、`agent/export-job-runner.ts`、`export-queue/segment-worker.ts` 也引用 `NativeFFmpegBackend`。

**二选一（需确认）**
- [ ] 方案 A（低风险）：保留 WebCodecs 导出，删除所有 native 分支、`NativeFFmpegBackend` 引用与 `window.openreel!.fs` 代码。
- [ ] 方案 B（与迁移一致，工作量大）：新增 Go `/api/ffmpeg/export` 作业，导出队列改为调用 Go 后端；删除 `NativeFFmpegBackend` 与 WebCodecs 双轨。
- [ ] 无论哪种，都要删除 `desktopExportRequiresNativeEncoder` 在 Web 路径上的死分支。

**验收**：导出 MP4 成功；`rg 'NativeFFmpegBackend|window.openreel!.fs'` 结果符合所选方案。

---

## 2. P1：删除明确无用的兼容层

### 2.1 独立应用壳（dead code）

- [ ] `app/App.tsx`：仅被 `desktop/DesktopApp.tsx` 引用；导入不存在的 `./components/welcome`（`WelcomeScreen`）、`./components/onboarding/shell/useOnboardingGate`、`onboarding-sync`、`agent-flip`、`project-intent`、`OnboardingHost`。
- [ ] `app/desktop/` 全部：
  - `DesktopApp.tsx`（无外部引用）
  - `crash-reporting.ts`
  - `UpdateBanner.tsx`
  - `editor/DesktopExportButton.tsx`
  - `shell/WindowControls.tsx`
- [ ] `app/services/open-files.ts`：仅 `DesktopApp` 动态导入，且引用不存在的 onboarding shell。
- [ ] `app/services/watch-folder-tasks.ts`：仅 `window.openreel?.watchFolders` 存在时动态导入，当前不可达。
- [ ] `app/components/welcome/`：只保留 `TemplateThumb.tsx`、`template-digest.ts`、`template-thumbnail.ts`（被 `TemplatesTab`/`TemplatesBrowserPanel` 使用）；不存在 `WelcomeScreen`。
- [ ] `app/types/global.d.ts` 中 `window.openreel` 的 desktop bridge 类型（fs、projectManager、watchFolders、ingest、onboarding 等）随代码删除。

**操作**
- [ ] 删除 `App.tsx`、`desktop/`、`open-files.ts`、`watch-folder-tasks.ts`。
- [ ] 清理 `background-task-sources.ts:231` 的 watch-folder 动态导入。
- [ ] 清理 `ProjectManagerHost`（`File > Project Manager` 仅在 `window.openreel?.projectManager` 时出现，永远不出现）。
- [ ] 保留 `PluginManagerHost`（Effects 面板可打开插件管理）。

**验收**：`rg 'DesktopApp|WelcomeScreen|open-files|watch-folder-tasks|ProjectManagerHost'` 无引用；`pnpm build` 通过。

### 2.2 移动端/平板紧凑编辑器（WebView2 永不命中）

`useCompactEditor` 查询为 `(max-width: 1366px) and (hover: none) and (pointer: coarse)`，桌面 WebView2 永远为 false，整条链路是死代码。

- [ ] `app/hooks/useCompactEditor.ts`：删除。
- [ ] `app/components/editor/editor-responsive.css`：
  - [ ] 删除 `.editor-compact` 全部规则
  - [ ] 删除 `@media (hover: none) and (pointer: coarse)`
  - [ ] 删除 `@media (max-height: 500px)`
  - [ ] 删除 `env(safe-area-inset-bottom)`、44px 触控尺寸、`.editor-touch-move`、`[data-timeline-trim]` 触控规则
  - [ ] 保留 `.editor-shell [hidden]`、antd 下拉菜单视口修复、非 compact 的 `min-width: 1024px`
- [ ] `EditorInterface.tsx`：
  - [ ] 删除 `useCompactEditor`、`compact`、`compactPanel`、`openCompactPanel`
  - [ ] 删除 `data-compact-panel`
  - [ ] 删除 `gridStyle` 的 compact 分支
  - [ ] 删除 `hidden={compact && ...}`、底部 `editor-workspace-tabs`、`compact && hasSelection` 按钮
  - [ ] `Timeline onOpenMedia` 仅 compact 使用，删除该 prop
- [ ] `Timeline.tsx:57,152-153,323,1502,1856`：删除 compact 行高、header 宽度、隐藏立体声表。
- [ ] `timeline/TrackHeader.tsx:23,51,110,244,307-318`：删除 compact 下拉菜单、隐藏桌面控件、`draggable={!compact}`。
- [ ] `packages/core/src/device/device-capabilities.ts:52,136-139`：`isMobile` 只写不读，删除。
- [ ] `packages/core/src/device/native-profile.ts:105`：`browser: "Electron", isMobile: false` 删除或改为本项目。
- [ ] `reference-workspace.css` 的 `@media (max-width: 700px)` / `(max-width: 767px)` 移动布局：确认窄窗口桌面是否需要；若不需要，删除。
- [ ] 触控手势（可选，工作量大）：
  - `timeline/touch-gestures.ts`、`TimelineTouchMoveHandle.tsx`
  - `ClipComponent.tsx`、`TextClipComponent.tsx`、`ShapeClipComponent.tsx`、`AdjustmentLayerTimelineItem.tsx`、`TimeRuler.tsx` 中的 `useTimelineTouchGesture` / `listenTimelineGesture`
  - `audio-mixer/*` 的 `onTouch`
  - 建议：先把 `useTimelineTouchGesture` 改成鼠标 no-op，再逐组件删除，避免一次性大改。

**验收**：1024–1366 宽窗口布局正常；无底部 tabs、无 44px 触控按钮、无 `.editor-compact`；`pnpm build` 通过。

### 2.3 PWA / Service Worker

- [ ] `app/services/service-worker.ts`：`registerServiceWorker()` 无任何调用；`frontend` 下无 `public/sw.js`。
- [ ] 删除该文件及 `global.d.ts` 中 Service Worker 相关类型（如有）。
- [ ] 检查 `index.html` / 入口是否残留 `serviceWorker.register`。

**验收**：`rg 'service-worker|registerServiceWorker|navigator.serviceWorker'` 无结果。

### 2.4 Electron/桌面 bridge 分支

- [ ] `Toolbar.tsx:5-6`：静态导入 `DesktopExportButton`、`WindowControls`（desktop 死代码），删除导入及 `isDesktop`、`nativePlatform`、`workspace-native-*`、`WebkitAppRegion: drag` 分支。
- [ ] `EditorMenuBar.tsx`：
  - [ ] `window.openreel?.projectManager` 菜单项
  - [ ] `window.openreel?.platform === "desktop"` 的 `Learn OpenReel`、`Welcome & Setup`、`Connect an AI Agent`、`Reset onboarding`
  - [ ] `window.openreel?.platform === "desktop"` 的导出事件 `openreel:menu:export`
- [ ] `EditorInterface.tsx:174`：`tourHostWanted` 在无 bridge 时恒 true，见 2.5。
- [ ] `AboutDialog.tsx`、`EncoderPicker.tsx`、`ExportDialog.tsx`、`SettingsDialog.tsx`、`AssetsPanel.tsx`、`ProxyIngestPanel.tsx`、`CreateProxiesDialog.tsx`、`ProxyPresetsDialog.tsx`、`use-preview-proxy-preference.ts`、`background-task-sources.ts`、`proxy-ingest.ts`、`project-lock.ts`、`project-manager.ts`、`secure-storage.ts`、`native-path.ts`、`native-plugin-host.ts`、`native-ffmpeg-backend.ts`：逐个清理 `window.openreel` 分支。
- [ ] `AppProviders.tsx`：删除 `ProjectManagerHost`；`PluginManagerHost` 保留。
- [ ] `app/types/global.d.ts`：删除 desktop bridge 类型，保留 `__OPENREEL_FFMPEG_BACKEND__` 注入类型。

**验收**：`rg 'window.openreel'` 仅剩 0 或少量必要 guard；`pnpm build` 通过。

### 2.5 首次引导 / Tour

- [ ] `EditorInterface.tsx:173-174`：`tourHostWanted = tourRequested || (window.openreel?.platform !== "desktop")`，无 bridge 时恒 true，`TourHost` 始终加载。
- [ ] `tour/useTour.ts:53-55`：`shouldAutoStartTour()` 对 Web 返回 true，首次进入会自动弹 tour。
- [ ] 建议：`tourHostWanted = tourRequested`；`shouldAutoStartTour()` 返回 false；Help 菜单保留手动 `Editor tour` / `Animation & effects tour`。
- [ ] `onboarding-store`、`EmptyProjectStart` 中与 welcome 相关的文案/流程按本项目调整。

**验收**：首次进入不自动弹 tour；Help 菜单可手动启动；`TourHost` 仅在请求时加载。

### 2.6 品牌、文档与外链

- [ ] `EditorMenuBar.tsx:378-379`：`DOCS_URL` / `ISSUES_URL` 指向 OpenReel 文档与 issue，改为本项目帮助/反馈或删除。
- [ ] `AboutDialog.tsx`：品牌、版本、链接改为本项目。
- [ ] `reference-workspace.css` 的 `@font-face` 指向 `/fonts/jetbrains-mono-latin.woff2`，确认 `frontend/public/fonts/` 存在，否则 404。
- [ ] `SettingsDialog` 的 `MCP`、`Watch folders`、`Render cache`、`API Keys` tab 按本项目功能确认；`watch-folders` 永远不显示（条件为 `window.openreel?.watchFolders`）。

### 2.7 颜色/样式残留

- [ ] `index.css` 的 `.border-*` 已改为 `border-color`，但缺 `.border-x` / `.border-y`；建议补齐或改为 `@layer base { *, ::before, ::after { border-color: var(--border-color); } }`。
- [ ] `SequenceTabs.tsx:241,244` 非法类 `text-(--text-primary)-3` / `text-(--text-primary)-muted` → `text-(--text-tertiary)` / `text-(--text-muted)`。
- [ ] `AssetsPanel.tsx:191` 已修 `hover:text-fg`，确认无其他 `text-fgtext-` 残留。
- [ ] `reference-workspace.css` 的 `-webkit-app-region: drag/no-drag` 桌面窗口拖拽规则：删除。
- [ ] `editor-responsive.css` 的 `100dvh` 可保留（Chromium 支持）。

---

## 3. P2：浏览器兼容与外部服务（可选/需确认）

### 3.1 Safari/WebKit 专用分支（WebView2 为 Chromium）

- [ ] `app/services/stable-media-blob.ts:24`：AppleWebKit 检测
- [ ] `packages/core/src/export/webcodecs-backend.ts:267-316`：`isWebKit` / `latencyMode: "realtime"`
- [ ] `app/services/screen-recorder.ts:400-408`：Safari 检测、h264 分支
- [ ] `app/services/auto-save.ts:132`：Safari 关闭连接
- [ ] `app/services/project-package.ts:247`：Safari IDB offset
- [ ] `packages/core/src/export/audio-priming.ts:73`：Safari AAC priming
- [ ] `app/motion/motion-asset-resolver.ts:274`：Firefox/Safari SVG 解码
- [ ] `app/services/render-cache-backends.ts:14`：旧 Safari OPFS 回退
- [ ] `app/hooks/useVoiceEdit.ts:11,31` + `packages/core/src/text/speech-to-text-engine.ts:50,159,177`：`webkitSpeechRecognition`；WebView2 可能不支持，确认语音功能是否保留

**验收**：`rg -i 'safari|webkit|isWebKit'` 仅剩通用 CSS 前缀（`-webkit-mask-image`、`::-webkit-scrollbar` 等）。

### 3.2 外部云服务 / 分析 / 协作 / AI

- [ ] `app/hooks/useAnalytics.ts` + `posthog-js`：默认无 key 不发送，但增加依赖与网络分支；不需要分析则删除。
- [ ] `app/config/api-endpoints.ts`、`app/services/api-proxy.ts`：OpenReel Cloud / 第三方 API 代理；改为本项目后端或删除。
- [ ] `app/services/kieai/*`：AI 生图外部服务；不使用则删除。
- [ ] `app/services/collab/*`：协作服务；不使用则删除。
- [ ] `app/services/agent/*`、`mcp-*`、`components/editor/settings/McpPanel.tsx`：AI Agent/MCP；按功能确认。
- [ ] `app/components/editor/settings/ApiKeysPanel.tsx`、`AIConnectionStatus.tsx`、`secure-storage.ts`：AI Key 加密 IndexedDB；保留 AI 功能则保留。
- [ ] `app/services/project-manager.ts`、`project-lock.ts`、`ProjectLockBanner.tsx`：桌面文件锁，无 bridge 时 no-op；不需要则删除。
- [ ] `app/services/desktop-ingest.ts`：Web 路径只用少量类型/函数，Electron 部分不可达；建议拆分出 Web 所需部分，删除 bridge 实现。
- [ ] `app/components/AppProviders.tsx` 的 `PluginManagerHost`：保留（Effects 面板入口）。

**验收**：设置页无空 tab；DevTools Network 无外部请求（或仅本项目后端）。

---

## 4. 建议执行顺序

1. **P0 1.1 路由**：先保证「返回首页」可用，删除 `use-router`。
2. **P0 1.2 主题**：统一变量，视频页跟随主应用主题。
3. **P0 1.3 导出**：确认 A/B 方案，删除不可达 native 分支。
4. **P1 2.1 独立壳**：删除 `App.tsx` / `desktop/` / `open-files` / `watch-folder-tasks` / `ProjectManagerHost`（低风险、收益大）。
5. **P1 2.3 PWA**：删除 `service-worker.ts`。
6. **P1 2.2 移动端**：先删 `useCompactEditor` + CSS + `EditorInterface` 分支；再处理 `Timeline`/`TrackHeader`；触控手势最后做。
7. **P1 2.4/2.5/2.6**：清理 desktop 分支、tour、品牌外链。
8. **P2 3.x**：Safari/WebKit、外部服务、项目锁/desktop-ingest。
9. 每一步执行 `pnpm build` + `tsc --noEmit`，并手动验证视频页。

---

## 5. 最终验收清单

- [ ] `/video` 可加载，无白屏、无控制台报错。
- [ ] 「Back to home」返回视频列表/主应用，不出现 `#/welcome`。
- [ ] 新建工程名为「未命名项目」。
- [ ] 切换主应用主题，视频编辑器颜色跟随。
- [ ] 1024–1366 窄窗口布局正常，无移动端底部 tabs / 44px 触控。
- [ ] 导入媒体、代理、转码可用（Go ffmpeg）。
- [ ] 导出可用（按 1.3 选定方案）。
- [ ] 首次进入不自动弹 tour；Help 可手动启动。
- [ ] `rg 'window.openreel|DesktopApp|service-worker|useCompactEditor'` 结果符合预期。
- [ ] `pnpm build` 与 `tsc --noEmit` 通过。

---

## 6. 已确认/已完成（无需重复）

- [x] `frontend/src/index.css` 已加 `@theme inline`，视频编辑器颜色 token 映射到主应用变量。
- [x] `index.css` 的 `.border-*` 规则已从 `color:` 改为 `border-color:`（缺 `border-x/y`，见 2.7）。
- [x] `AssetsPanel.tsx:191` 非法类已改为 `hover:text-fg`。
- [x] `Sidebar.tsx` 菜单与「APIKey管理」已加右侧 antd Tooltip。
- [x] ffmpeg 已迁移到 Go 后端；前端 `@ffmpeg/*` 依赖已删除；`@video-entry` dev/build 入口已配置。
- [x] P0 1.1：「Back to home」已改为返回主应用首页（`#/`），不再停留在编辑器。
- [x] P0 1.2：删除 `theme-store` 与设置页主题选择器；`reference-workspace.css` 的 `--bg/--fg/--border/--accent...` 已映射到主应用主题变量，编辑器跟随 8 套主题。
- [x] P1 2.1：已删除 `App.tsx`、`app/desktop/`、`open-files.ts`、`watch-folder-tasks.ts`、`ProjectManagerHost`；`Toolbar` 的桌面导出/窗口控件分支已移除。
- [x] P1 2.3：已删除 `service-worker.ts`。
- [x] P1 2.5：首次进入不再自动弹 tour；`TourHost` 仅在 Help 菜单请求时加载。
- [x] `pnpm build` 与 `tsc --noEmit` 通过（仅剩 `open` 属性重复、字体缺失等警告）。
- [x] P0 1.3 采用方案 A：删除 `NativeFFmpegBackend`、原生 Aurora 导出与桌面文件写入；导出统一走 WebCodecs + 浏览器下载。
- [x] P1 2.2：删除 `useCompactEditor`、`.editor-compact`/触控/安全区 CSS、`EditorInterface`/`Timeline`/`TrackHeader` 的 compact 分支与底部工作区 tabs；设备信息去掉 `isMobile`/`Electron` 标识。
- [ ] P1 2.2（可选）：`useTimelineTouchGesture` 触控手势链路仍保留，桌面环境不可达，后续可逐组件清理。
- [x] P1 2.6：`AboutDialog` 改为「多功能记事本」品牌；删除 DOCS/ISSUES 外链与 `about-links.ts`；移除缺失的 `JetBrains Mono` @font-face（回退系统等宽字体）；删除 `-webkit-app-region` 死规则；补齐 `border-x/border-y`。
- [x] P1 2.6：全量修复无效 Tailwind 类 `text-(--text-primary)-1/2/3/4/-muted`（约 1900 处，涉及 249 个文件），统一为 `--text-primary/secondary/tertiary/muted`。
- [x] 确认 `SettingsDialog` 的 MCP / Watch folders tab 依赖 desktop bridge，当前不会显示。
- [x] P2 3.1：删除 `stable-media-blob.ts` 与 Safari slice 复制、`webcodecs-backend` 的 `isWebKit`/realtime 分支、`screen-recorder` 的 Safari 检测；`systemAudio` 固定为 true。
- [x] P2 3.1：`audio-priming` 的逐包解码、SVG 走 `<img>` 解码、OPFS→IndexedDB→内存回退属于跨浏览器通用逻辑，保留。
- [x] P2 3.2：删除 `useAnalytics` 与 Toolbar 中的 posthog 埋点。
- [ ] P2 3.2 保留（功能在用）：kieai AI 生图、collab 协作、agent/MCP、`api-proxy`（ElevenLabs）、`desktop-ingest` 的 Web 部分、project-lock/project-manager 的无 bridge guard、`webkitSpeechRecognition` 语音编辑。
- [ ] P2 3.2 剩余需产品决策后再删除（如确认不需要协作/云 AI/语音编辑）。
- [x] 冗余文件清理：删除 27 个零引用模块（`WhichProjectDialog`/`which-project-prompt`、`ProjectManagerDialog`、`SearchModal`、`CompositionWindow`、`SceneDetectionDialog`、`ScriptViewDialog`、`KieAIPollerHost`、`useCollabInvite`、`useEditorPreload`+`editor-loader`、`native-*` 三件套、`mcp-listener`、`export-job-runner`、`ai-connection-test`、`ollama-detect`、`template-catalog`、`template-customization`、`raw-thumbnails`、`raw-worker-client`、`font-fixtures`、`export-chapters-metadata`、`project-creation`、`McpPanel`、`WatchFoldersPanel`），并清理 `SettingsDialog` 的死导入与 desktop 专属 tab。
- [x] 修复 `SettingsDialog` 空壳：`items` 恢复映射 General / AI Editor / API Keys / Render cache 四个面板，`RenderCachePanel` 保持懒加载；`SettingsTab` 去掉 mcp / watch-folders。
- [ ] 待确认的冗余/断链：场景检测的 store 与触发按钮仍在但对话框已无；`openLinkedCompositionWindow` 无对应窗口组件；`posthog-js` 依赖已无引用；`project-lock`/`desktop-ingest` 的 no-op 层保留。
