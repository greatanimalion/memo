import { useState } from "react";
import {
  BorderOutlined,
  CloseOutlined,
  MinusOutlined,
  ExpandOutlined,
} from "@ant-design/icons";
import { useRef } from "react";
import { handleWindowOp } from "@renderer/utils/windowControls";
import logo from '@renderer/assets/img/appicon.png';
import {appName} from '@renderer/constant/config';
const Header: React.FC = () => {
  const handleClick = (op: string) => {
    handleWindowOp(op);
  };
  const header = useRef<HTMLDivElement>(null);
  const [maximized, setMaximized] = useState(false);

  return (
    <div
      className="h-12 flex items-center justify-between px-4 dragArea relative z-9999"
      ref={header}
      style={{ backgroundColor: 'var(--bg-primary)', borderBottom: '1px solid var(--border-color)' }}
    >
      {/* 左侧：应用名称和面包屑 */}
      <div className="flex items-center gap-4">
        <div className="flex items-center gap-2 cursor-default" >
          <div className="w-6 h-6 rounded-md flex items-center justify-center"  >
            <img src={logo} alt="Logo" />
          </div>
          <h1 className="font-semibold" style={{ color: 'var(--text-primary)' }}>{appName}</h1>
        </div>
      </div>
      {/* 右侧：工具图标 */}
      <div className="flex items-center gap-1 noDragArea">
        <button
          className="p-2  transition-colors cursor-pointer"
          onMouseEnter={(e) => (e.currentTarget.style.backgroundColor = 'var(--bg-hover)')}
          onMouseLeave={(e) => (e.currentTarget.style.backgroundColor = 'transparent')}
          onClick={() => handleClick("minimizeWindow")}
        >
          <MinusOutlined />
        </button>
        {maximized ? (
          <button
            className="p-2 transition-colors cursor-pointer"
            onMouseEnter={(e) => (e.currentTarget.style.backgroundColor = 'var(--bg-hover)')}
            onMouseLeave={(e) => (e.currentTarget.style.backgroundColor = 'transparent')}
            onClick={() => {
              (setMaximized(false), handleClick("unmaximizeWindow"));
            }}
          >
            <BorderOutlined className="text-lg" style={{ color: 'var(--text-secondary)' }} />
          </button>
        ) : (
          <button
            className="p-2  transition-colors cursor-pointer"
            onMouseEnter={(e) => (e.currentTarget.style.backgroundColor = 'var(--bg-hover)')}
            onMouseLeave={(e) => (e.currentTarget.style.backgroundColor = 'transparent')}
            onClick={() => {
              (setMaximized(true), handleClick("maxmizeWindow"));
            }}
          >
            <ExpandOutlined className="text-lg" />
          </button>
        )}
        <button
          className="p-2  transition-colors cursor-pointer"
          onMouseEnter={(e) => (e.currentTarget.style.backgroundColor = 'var(--bg-hover)')}
          onMouseLeave={(e) => (e.currentTarget.style.backgroundColor = 'transparent')}
        >
          <CloseOutlined
            className="text-lg"
            style={{ color: 'var(--text-secondary)' }}
            onMouseEnter={(e) => (e.currentTarget.style.color = 'var(--error-color)')}
            onMouseLeave={(e) => (e.currentTarget.style.color = 'var(--text-secondary)')}
            onClick={() => handleClick("closeWindow")}
          />
        </button>
      </div>
    </div>
  );
};

export default Header;
