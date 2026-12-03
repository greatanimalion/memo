import { createHashRouter, RouteObject, useNavigate, useRouteError } from "react-router-dom";
import MainLayout from "@renderer/layouts/MainLayout";
import ChatPage from "@renderer/pages/chat/chat";
import HomePage from "@renderer/pages/home/home";
import SettingPage from "@renderer/pages/settings/settings";
import MemoPage from "@renderer/pages/memo/memo";
import DiaryPage from "@renderer/pages/diary/diary";
import PersonPage from "@renderer/pages/person/person";
// web 页面已注销（保留页面文件，仅移除路由入口）
// import WebPage from "@renderer/pages/web/web";
// dev 下由 vite 别名指向 video-eager.tsx（静态导入），build 指向 video.tsx（懒加载）
import VideoPage from "@video-entry";
import BookPage from "@renderer/pages/book/book";
import CanvasPage from "@renderer/pages/canvas";
import CanvasProjectPage from "@renderer/pages/canvas/project";
import { handleWindowOp } from "@renderer/utils/windowControls";


function ErrorPage() {
  const error = useRouteError() as { statusText?: string; message?: string };
  const navigate = useNavigate();

  const handleGoHome = () => {
    navigate('/');
  };

  const handleExit = () => {
      handleWindowOp("closeWindow");
  };

  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-black px-6 pt-24 text-center">
      <h1 className="text-3xl font-bold text-gray-100">😢 页面加载失败</h1>
      <p className="mt-4 text-gray-200">
        请重启应用试试，或联系技术支持。
      </p>
      <p className="mt-2 text-sm text-gray-400">
        {error?.statusText || error?.message || '未知错误'}
      </p>

      <div className="mt-8 flex gap-4">
        <button
          onClick={handleGoHome}
          className="rounded-lg cursor-pointer  bg-blue-600 px-5 py-2.5 text-sm font-medium text-white transition-colors hover:bg-blue-700 focus:outline-none focus:ring-2 focus:ring-blue-500 focus:ring-offset-2"
        >
          回到首页
        </button>
        <button
          onClick={handleExit}
          className="rounded-lg cursor-pointer border border-gray-300 bg-white px-5 py-2.5 text-sm font-medium text-gray-700 transition-colors hover:bg-gray-100 focus:outline-none focus:ring-2 focus:ring-gray-400 focus:ring-offset-2"
        >
          退出应用
        </button>
      </div>
    </div>
  );
}


export const routes: RouteObject[] = [
  {
    path: "/",
    element: <MainLayout />,
    errorElement: <ErrorPage />, 
    children: [
      { index: true, element: <HomePage /> },
      { path: "chat", element: <ChatPage /> },
      { path: "home", element: <HomePage /> },
      { path: "memo", element: <MemoPage /> },
      { path: "settings", element: <SettingPage /> },
      { path: "diary", element: <DiaryPage /> },
      { path: "person", element: <PersonPage /> },
      // web 页面已注销（保留页面文件，仅移除路由入口）
      // { path: "web", element: <WebPage /> },
      { path: "video", element: <VideoPage /> },
      { path: "book", element: <BookPage /> },
      { path: "canvas", element: <CanvasPage /> },
      { path: "canvas/:id", element: <CanvasProjectPage /> },
    ],
  },
];

export const router = createHashRouter(routes);