# memo · 多功能 AI 记事本

memo 是一个基于 **Wails v2 + Go + React** 的桌面应用，把笔记、日记、AI 对话、AI 写书、AI 画布与视频编辑整合在同一个本地工作台中。后端同时以本地 HTTP API 的形式提供能力，前端通过 Wails 内嵌的 WebView 加载。

> 当前仓库为最新版本，持续迭代中。

---

## 功能一览

| 模块 | 说明 |
| --- | --- |
| 首页 | 快速导航、最近/收藏文件、今日待办、时钟、码字与使用时长统计 |
| 备忘录 | 文件与目录管理、最近访问、内容编辑 |
| 日记 | 日历视图、日记编辑、待办列表、统计卡片 |
| AI 聊天 | 多会话管理、流式输出、Agent 模式、后台任务与断点恢复 |
| AI 写书 | 书籍/卷/章管理、背景设定、大纲、主线支线、人物档案与阶段、章节写作 |
| AI 画布 | 节点式创作画布，支持图片生成/编辑、音频生成、视频生成与素材引用 |
| 视频编辑器 | 内置 OpenReel 编辑器，配合 ffmpeg 完成导入、预览与导出 |
| APIKey 管理 | 统一管理文本、图片、文档、画布等模型与密钥 |
| 设置 | 主题切换、ffmpeg 路径与运行参数配置 |

> 部分历史页面（如网址导航）代码仍保留，但已从路由中移除。·

---

### 相关图片
支持ai写长篇小说
![示例图](./image/image1.png)
记录支持角色阶段
![示例图](./image/image2.png)
支持无线画布
![示例图](./image/image4.png)
支持使用情况
![示例图](./image/image5.png)
支持ai操作软件工具
![示例图](./image/image6.png)
ai编辑本文件
![示例图](./image/image7.png)
支持本地ffmpeg
![示例图](./image/image8.png)
支持本地api云api模型接入
![示例图](./image/image9.png)




## 技术栈

**后端**

- Go 1.25+
- [Wails v2](https://wails.io/) 桌面运行时
- [chi v5](https://github.com/go-chi/chi) HTTP 路由
- `modernc.org/sqlite` 纯 Go SQLite 驱动
- OpenAI 兼容的 LLM 客户端与工具调用框架

**前端**

- React 19 + TypeScript
- Vite
- Tailwind CSS v4
- Zustand
- Ant Design v6 / Ant Design X
- BlockNote / Lexical
- React Flow（画布）
- i18next

---

## 目录结构

```text
memo/
├─ main.go                  # 应用入口：启动数据库、本地 API、Wails
├─ app.go                   # Wails 绑定：端口、Token、文件选择框等
├─ wails.json               # Wails 构建配置
├─ go.mod / go.sum
│
├─ internal/
│  ├─ ai/
│  │  ├─ agent/             # 通用 Agent、写书多 Agent 与台账
│  │  ├─ config/            # 模型/请求配置
│  │  ├─ handler/           # AI HTTP 接口（聊天、写书、大纲、背景生成）
│  │  ├─ llm/               # OpenAI 兼容客户端
│  │  ├─ memory/            # 会话记忆与中止注册
│  │  ├─ service/           # 后台聊天/写书任务管理
│  │  └─ tools/             # 工具注册表
│  ├─ config/               # 端口、数据目录、ffmpeg 配置
│  ├─ db/                   # SQLite 表结构、迁移与数据访问
│  ├─ ffmpeg/               # ffmpeg 探测、进程与任务执行
│  ├─ response/             # 统一 HTTP 响应
│  └─ server/               # HTTP 服务、路由与鉴权
│
├─ frontend/
│  ├─ src/pages/            # 首页、备忘录、日记、聊天、写书、画布、视频、设置等
│  ├─ src/components/       # 公共组件与各业务子组件
│  ├─ src/services/         # Axios API 调用层
│  ├─ src/store/            # Zustand 状态
│  ├─ src/hooks/            # 自定义 Hooks
│  ├─ src/theme/            # 多套主题 CSS
│  └─ src/types/            # 前端类型定义
│
├─ build/                   # 图标、安装器等构建资源
├─ migration/               # 数据迁移相关文件
└─ image/                   # 项目图片与文档素材
```

---

## 快速开始

### 环境要求

- Go 1.25 或更高版本
- Node.js 20+ 与 pnpm
- Wails CLI v2（`go install github.com/wailsapp/wails/v2/cmd/wails@latest`）
- 可选：ffmpeg（视频编辑/导出需要）

首次运行前建议执行：

```bash
wails doctor
```

### 安装依赖

```bash
cd frontend
pnpm install
```

### 开发模式

在项目根目录执行：

```bash
wails dev
```

该命令会启动 Go 后端、Vite 开发服务器，并打开桌面窗口。

### 构建发布版

```bash
wails build
```

产物默认位于 `build/bin/` 下。

### 仅调试前端

```bash
cd frontend
pnpm dev
```

---

## 数据与配置

### 数据目录

| 环境 | 路径 |
| --- | --- |
| 开发环境 | `<项目目录>/data` |
| Windows 生产环境 | `<系统盘>/.MemoryData` |
| 类 Unix 生产环境 | `/.MemoryData` |

可通过环境变量覆盖：

- `MEMORY_DATA_DIR`：自定义数据目录
- `MEMORY_ENV=development`：强制开发模式
- `MEMORY_ENV=production`：强制生产模式

### 主要文件

- `storage.db`：SQLite 数据库
- `uploads/files`：上传文件
- `uploads/images`：图片资源
- `uploads/video`：视频与 ffmpeg 任务产物
- `settings.json`：ffmpeg 等本地设置

### 本地 API

- 默认端口：`32068`
- 端口被占用时会自动切换为空闲端口，前端通过 Wails 绑定获取实际端口
- 每次启动生成随机访问令牌，请求需携带 `Authorization: Bearer <token>`
- 图片等静态资源可通过 `?token=` 传参访问
- API 基础路径：`http://127.0.0.1:<port>/api`

---

## AI 能力

### 模型配置

在「APIKey 管理」中配置 OpenAI 兼容接口的 `model / baseUrl / apiKey`，聊天、写书、大纲、背景生成等功能会复用当前选中的模型。

### 后台任务

聊天与 AI 写书均支持后台任务：

- 服务端持续执行并缓存事件
- 前端按 `taskId` 轮询增量事件
- 切换页面或刷新后可恢复正在生成的回答
- 支持取消任务

### AI 写书多 Agent 流程

写书模块采用多 Agent 协作 + 结构化台账：

```text
用户需求
   ↓
planner（需求拆解）
   ↓
orchestrator（总调度）
   ↓
architect / character / writer / guard
   ↓
章节落库 + 台账更新
```

- **planner**：理解需求并规划本轮写作目标
- **orchestrator**：决定调用哪个执行 Agent
- **architect**：规划章纲与情节结构
- **character**：维护人物状态与变化
- **writer**：生成章节正文
- **guard**：校验设定、人物与情节一致性

大纲、主线/支线、人物阶段、章节、伏笔、地点、故事时间线等数据统一落库，并通过工具供 Agent 读写。

### AI 辅助生成

- **全书大纲**：根据背景、角色与用户要求生成总纲和主线/支线
- **背景设定**：根据书名、简介、已有大纲、角色和现有设定生成背景字段
- **章节写作**：在写书面板中通过对话驱动 Agent 完成章节创作

---

## 主题与界面

- Ant Design 组件体系 + Tailwind 原子化样式
- 多套内置主题：经典黑、简约、现代暗色、护眼、深蓝、复古纸、高级灰、蓝色
- 无边框窗口与自定义窗口控制
- 写书模块支持分栏布局、章节预览、思考链、工具调用步骤展示

---

## 开发说明

- 前端路径别名：`@renderer -> src`、`@type -> src/types`
- 前端构建会先执行 `tsc`，再执行 Vite 构建
- 后端测试：

```bash
go test ./internal/...
```

- 前端类型检查：

```bash
cd frontend
pnpm exec tsc --noEmit
```

- 数据库使用纯 Go SQLite 驱动，无需额外安装数据库服务
- 视频模块依赖 ffmpeg，可在「设置」中指定可执行文件路径

---

## 常见问题

**Q：端口 32068 被占用怎么办？**  
后端会自动选择空闲端口，前端通过 Wails 绑定获取新端口，无需手动修改。

**Q：AI 功能提示未配置模型？**  
请先在「APIKey 管理」中添加并选中模型，确认 `baseUrl` 与 `apiKey` 可用。

**Q：视频导出失败？**  
检查「设置」中的 ffmpeg 路径，或执行 `wails doctor` 查看环境依赖。

**Q：数据在哪里？**  
开发环境在项目下的 `data/`，安装版在系统盘根目录的 `.MemoryData/`，也可通过 `MEMORY_DATA_DIR` 指定。
