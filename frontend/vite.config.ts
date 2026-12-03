import path from "path";
import fs from "node:fs";
import { createRequire } from "node:module";
import { defineConfig, type Plugin } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// ================= OpenReel 视频编辑器（源码内嵌） =================
// 源码位于 frontend/video-editor（来源 OpenReel Video，MIT 协议，已剔除全部测试文件）。
// 冲突处理：
// 1. 别名：OpenReel 应用源码原本用 "@/" 指向自身 app 目录，与主项目 "@" 冲突，
//    已统一改写为 "@video-app/"（见下方的 "@video-app" 别名）。
// 2. 样式：OpenReel 使用 Tailwind 3，主项目使用 Tailwind 4。其样式已用 Tailwind 3
//    预编译为 src/pages/video/openreel.css，仅在视频页单独引入。
const videoEditorRoot = path.resolve(__dirname, "video-editor");
const videoAppRoot = path.resolve(videoEditorRoot, "app");
const openReelPkg = (name: string) => path.resolve(videoEditorRoot, "packages", name, "src");

// OpenReel monorepo 内的本地包（workspace:*）在这里都指向各自的 src 目录
const openReelPackages = [
  "core",
  "ui",
  "i18n",
  "agent",
  // 以下包当前嵌入页面未使用，已删除，别名一并关闭
  // "agent-runner",
  "collab",
  // "creation-bindings",
  // "creation-core",
  "creation-schema",
  // "fxpkg",
  // "image-core",
];

// onnxruntime-web 的 WASM 运行时统一输出到 dist/ort/（与 OpenReel 原构建一致）
const ORT_RUNTIME_FILES = ["ort-wasm-simd-threaded.jsep.wasm", "ort-wasm-simd-threaded.jsep.mjs"];

function resolveOrtRuntimeDir(): string {
  const require = createRequire(path.resolve(__dirname, "package.json"));
  return path.dirname(require.resolve("onnxruntime-web/wasm"));
}

function openReelOrtPlugin(): Plugin {
  const mime: Record<string, string> = { ".wasm": "application/wasm", ".mjs": "text/javascript" };
  return {
    name: "openreel-ort-runtime",
    configureServer(server) {
      server.middlewares.use((req, res, next) => {
        const name = (req.url ?? "").split("?")[0].replace(/^\/ort\//, "");
        if (!req.url?.startsWith("/ort/") || !ORT_RUNTIME_FILES.includes(name)) return next();
        res.setHeader("Content-Type", mime[name.slice(name.lastIndexOf("."))] ?? "application/octet-stream");
        res.end(fs.readFileSync(path.join(resolveOrtRuntimeDir(), name)));
      });
    },
    generateBundle() {
      const dir = resolveOrtRuntimeDir();
      for (const name of ORT_RUNTIME_FILES) {
        this.emitFile({ type: "asset", fileName: `ort/${name}`, source: fs.readFileSync(path.join(dir, name)) });
      }
    },
  };
}

// https://vitejs.dev/config/
export default defineConfig(({ command }) => ({
  plugins: [react(), tailwindcss(), openReelOrtPlugin()],
  resolve: {
    // onnxruntime-web 不自带 .wasm，统一走 dist/ort/ 下的单一运行时。
    // 注意：显式声明 conditions 会覆盖 Vite 默认的 ["module","browser","development|production"]，
    // 必须把默认项一并写回，否则 @vercel/oidc 等包会解析到 Node 版本导致浏览器端报错。
    conditions: ["module", "browser", "development|production", "onnxruntime-web-use-extern-wasm"],
    dedupe: ["react", "react-dom"],
    alias: {
      "@renderer": path.resolve(__dirname, "src"),
      "@type": path.resolve(__dirname, "src/types"),
      "@": path.resolve(__dirname, "src"),
      // OpenReel 应用源码根目录（其内部 "@/" 由上面的插件重定向到这里）
      "@video-app": videoAppRoot,
      // 视频页入口：dev 用静态导入版本（避免懒加载时上千个模块请求造成 502），
      // build 仍用原懒加载版本，保证生产包体积与加载策略不变。
      "@video-entry": path.resolve(
        __dirname,
        command === "serve" ? "src/pages/video/video-eager.tsx" : "src/pages/video/video.tsx",
      ),
      ...Object.fromEntries(openReelPackages.map((name) => [`@openreel/${name}`, openReelPkg(name)])),
    },
  },
  assetsInclude: ["**/*.wasm"],
  worker: { format: "es" },
  build: {
    // OpenReel 依赖顶层 await、WebCodecs 等能力，与 Wails(WebView2) 一致
    target: "esnext",
    chunkSizeWarningLimit: 8192,
  },
  server: {
    // 必须显式绑定 IPv4：Node 17+ 下默认 host 为 "localhost" 时会只监听 IPv6 的 ::1，
    // 而 wails dev 的代理是按 IPv4(127.0.0.1) 连接的，会全部返回 502 Bad Gateway。
    host: "127.0.0.1",
    port: 5173,
    strictPort: true,
    watch: {
      ignored: ['**/wailsjs/**']
    },
    // 视频导出的多线程 ffmpeg 需要 SharedArrayBuffer（跨源隔离）。
    // 但全局开启 COEP 会让主应用加载的远程图片全部被拦截，开发期以可用性优先，默认关闭；
    // 如需多线程导出，取消下面注释即可。
    // headers: {
    //   "Cross-Origin-Opener-Policy": "same-origin",
    //   "Cross-Origin-Embedder-Policy": "require-corp",
    // },
  }
}));
