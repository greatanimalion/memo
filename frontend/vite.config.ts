import path from "path";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    dedupe: ["react", "react-dom"],
    alias: {
      "@renderer": path.resolve(__dirname, "src"),
      "@type": path.resolve(__dirname, "src/types"),
      "@": path.resolve(__dirname, "src"),
    },
  },
  assetsInclude: ["**/*.wasm"],
  worker: { format: "es" },
  build: {
    // WebView2 支持顶层 await、WebCodecs 等能力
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
  }
});
