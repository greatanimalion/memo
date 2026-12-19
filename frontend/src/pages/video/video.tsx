import React, { Suspense } from "react";
import { getApiBase, getApiToken } from "@renderer/utils/apiBase";
// OpenReel Video 的 Tailwind 3 样式已预编译为静态 CSS（见 vite.config.ts 说明），
// 仅在视频编辑页面加载，避免与主应用的 Tailwind 4 全局样式互相干扰。
// import "./openreel.css";

// 视频编辑页面：直接内嵌 OpenReel Video 编辑器源码（非 iframe 外链）。
// 首次进入页面时完成 i18n 初始化与空白工程创建，然后渲染编辑器界面。
const OpenReelEditor = React.lazy(async () => {
  // 在加载任何编辑器模块前注入后端地址/令牌。ffmpeg-client 会在模块初始化时读取它。
  (globalThis as any).__OPENREEL_FFMPEG_BACKEND__ = {
    baseUrl: getApiBase(),
    token: getApiToken(),
  };

  const [
    { AppProviders },
    editorModule,
    { initWebI18n },
    { followLanguageDictionary },
    { useProjectStore },
    { setHostNavigate },
    { ToastContainer },
    { installFFmpegExportBackend },
  ] = await Promise.all([
    import("@video-app/components/AppProviders"),
    import("@video-app/components/editor/EditorInterface"),
    import("@video-app/i18n/init"),
    import("@openreel/i18n/translate"),
    import("@video-app/stores/project-store"),
    import("@video-app/hooks/use-router"),
    import("@video-app/components/Toast"),
    import("@video-app/services/ffmpeg-export-install"),
  ]);

  installFFmpegExportBackend();

  // 编辑器内部的新建项目/返回首页等跳转由本页面接管，避免改写主应用的 hash 路由
  setHostNavigate((route: string) => {
    if (route === "new") {
      useProjectStore.getState().createNewProject("未命名项目");
      return true;
    }
    if (route === "welcome") {
      // 编辑器内的「Back to home」返回主应用首页，而不是停留在编辑器
      window.location.hash = "#/";
      return true;
    }
    if (route === "editor" || route === "templates" || route === "recent") {
      return true;
    }
    return false;
  });

  // 等价于 OpenReel 原 main.tsx 中的启动初始化
  initWebI18n();
  followLanguageDictionary();

  // 页面需要可立即编辑的工程：没有打开工程时创建一个空白工程
  const projectState = useProjectStore.getState();
  if (!projectState.hasOpenProject) {
    projectState.createNewProject("未命名项目");
  }

  const Editor: React.FC = () => (
    <AppProviders>
      <editorModule.EditorInterface />
      <ToastContainer />
    </AppProviders>
  );
  return { default: Editor };
});

const VideoPage: React.FC = () => {
  return (
    <div className="h-full w-full" style={{ backgroundColor: "var(--bg-secondary)" }}>
      <Suspense
        fallback={
          <div className="h-full w-full flex items-center justify-center text-sm" style={{ color: "var(--text-secondary)" }}>
            视频编辑器加载中…
          </div>
        }
      >
        <OpenReelEditor />
      </Suspense>
    </div>
  );
};

export default VideoPage;
