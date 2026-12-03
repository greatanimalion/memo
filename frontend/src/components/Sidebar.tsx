import React from "react";
import { useNavigate, useLocation } from "react-router-dom";
import { Tooltip } from "antd";
import {
  HomeOutlined,
  SnippetsOutlined,
  SettingOutlined,
  UserOutlined,
  MessageOutlined,
  InsertRowAboveOutlined,
  GlobalOutlined,
  VideoCameraOutlined,
  BookOutlined,
  PictureOutlined,
} from "@ant-design/icons";
import { ViewType } from "@renderer/types/common";

const Sidebar: React.FC = () => {
  const navigate = useNavigate();
  const location = useLocation();

  const currentView = (location.pathname.slice(1) as ViewType) || "home";

  const menuItems = [
    { id: "home" as ViewType, label: "首页", icon: <HomeOutlined /> },
    { id: "memo" as ViewType, label: "备忘录", icon: <SnippetsOutlined /> },
    {
      id: "diary" as ViewType,
      label: "日记",
      icon: <InsertRowAboveOutlined />,
    },
    { id: "chat" as ViewType, label: "AI 聊天", icon: <MessageOutlined /> },
    {
      id: "book" as ViewType,
      label: "文本编辑器",
      icon: <BookOutlined />,
    },
    { id: "video" as ViewType, label: "视频编辑器", icon: <VideoCameraOutlined /> },
    { id: "canvas" as ViewType, label: "AI 画布", icon: <PictureOutlined /> },
    { id: "settings" as ViewType, label: "设置", icon: <SettingOutlined /> },
  ];

  const handleNavigate = (view: ViewType) => {
    navigate(`/${view}`);
  };

  return (
    <div
      className="w-14.5 transition-width transition-all duration-200 flex flex-col shrink-0"
      style={{ backgroundColor: 'var(--bg-primary)', borderRight: '1px solid var(--border-color)' }}
    >
      {/* 核心功能区 */}
      <div className="flex-1 py-3">
        <div className="px-2 space-y-0.5">
          {menuItems.map((item) => (
            <Tooltip key={item.id} title={item.label} placement="right">
              <button
                onClick={() => handleNavigate(item.id)}
                className="cursor-pointer w-full flex items-center justify-between px-3 py-2.5 rounded-lg transition-all duration-200 mb-1"
                style={{
                  backgroundColor: currentView === item.id ? 'var(--bg-primary)' : 'transparent',
                  color: currentView === item.id ? 'var(--text-primary)' : 'var(--text-secondary)',
                  boxShadow: currentView === item.id ? 'var(--shadow-md)' : 'none',
                }}
                onMouseEnter={(e) => {
                  if (currentView !== item.id) e.currentTarget.style.backgroundColor = 'var(--bg-hover)';
                }}
                onMouseLeave={(e) => {
                  if (currentView !== item.id) e.currentTarget.style.backgroundColor = 'transparent';
                }}
              >
                <div className="flex items-center gap-3">
                  <span>{item.icon}</span>
                  {/* <span className="font-medium text-sm max-xl:hidden">
                    {item.label}
                  </span> */}
                </div>
              </button>
            </Tooltip>
          ))}
        </div>
      </div>
      {/* 个人区 */}
      <div className="py-2" style={{ borderTop: '1px solid var(--border-color)' }}>
        <div className="px-2 space-y-0.5">
          <Tooltip title="APIKey管理" placement="right">
            <button
              onClick={() => handleNavigate("person")}
              className="cursor-pointer w-full flex items-center gap-3 px-3 py-2.5 rounded-lg transition-all duration-200"
              style={{
                backgroundColor: currentView === "person" ? 'var(--accent-color)' : 'transparent',
                color: currentView === "person" ? '#fff' : 'var(--text-secondary)',
              }}
              onMouseEnter={(e) => {
                if (currentView !== "person") e.currentTarget.style.backgroundColor = 'var(--bg-hover)';
              }}
              onMouseLeave={(e) => {
                if (currentView !== "person") e.currentTarget.style.backgroundColor = 'transparent';
              }}
            >
              <UserOutlined className="text-base" style={{ color: currentView === "person" ? '#fff' : 'var(--text-tertiary)' }} />
            </button>
          </Tooltip>
        </div>
      </div>
    </div>
  );
};

export default Sidebar;
