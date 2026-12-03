import React, { useMemo } from "react";
import { getApiBase, getApiToken } from "@renderer/utils/apiBase";
import { AppProviders } from "@video-app/components/AppProviders";
import { EditorInterface } from "@video-app/components/editor/EditorInterface";
import { initWebI18n } from "@video-app/i18n/init";
import { followLanguageDictionary } from "@openreel/i18n/translate";
import { useProjectStore } from "@video-app/stores/project-store";
import { setHostNavigate } from "@video-app/hooks/use-router";
import { ToastContainer } from "@video-app/components/Toast";

// dev 专用入口：视频编辑器全部静态导入，不产生运行时的模块请求风暴。
// build 时通过 vite.config.ts 的别名换回 video.tsx（保留懒加载），本文件不会进入生产包。

let initialized = false;

function initVideoEditor() {
  if (initialized) return;
  initialized = true;

  // 视频编辑器的 ffmpeg 调用统一走本机 Go 后端，这里注入实际端口与访问令牌。
  // 用全局对象注入，避免为一个小函数静态导入 @openreel/core 根入口（会拉起整个 core 源码图）。
  (globalThis as any).__OPENREEL_FFMPEG_BACKEND__ = {
    baseUrl: getApiBase(),
    token: getApiToken(),
  };

  // 编辑器内部的新建项目/返回首页等跳转由本页面接管，避免改写主应用的 hash 路由
  setHostNavigate((route: string) => {
    if (route === "new") {
      useProjectStore.getState().createNewProject("未命名项目");
      return true;
    }
    if (route === "welcome") {
      // 编辑器内的「Back to home」返回主应用首页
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
}

const VideoPage: React.FC = () => {
  // 首次渲染前完成初始化，保证编辑器挂载时 ffmpeg 后端与 i18n 已就绪
  useMemo(initVideoEditor, []);

  return (
    <div className="h-full w-full" style={{ backgroundColor: "var(--bg-secondary)" }}>
      <AppProviders>
        <EditorInterface />
        <ToastContainer />
      </AppProviders>
    </div>
  );
};

export default VideoPage;
