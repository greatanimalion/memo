/**
 * 字符串工具函数
 */

/** 书籍/卷/章节名会用作文件夹或文件名，禁止这些特殊字符。 */
const INVALID_NAME_CHARS = /[\\/:*?"<>|\u0000-\u001f]/;

/** 判断名称中是否包含不能用于文件名的特殊字符。 */
export const hasInvalidNameChars = (name: string): boolean => INVALID_NAME_CHARS.test(name);

/** 移除名称中不能用于文件名的特殊字符（与后端 safeFileName 的替换规则保持一致）。 */
export const sanitizeSafeName = (name: string): string =>
  name.replace(/[\\/:*?"<>|\u0000-\u001f]/g, "_").replace(/[. ]+$/g, "");

/**
 * 校验书名、卷名、章节名等会落成文件名的标题。
 * @param name 待校验名称
 * @param label 名称类型（用于提示，如“书名”）
 * @returns 校验通过返回 null，否则返回错误提示
 */
export const validateSafeName = (name: string, label = "名称"): string | null => {
  const trimmed = name.trim();
  if (!trimmed) return `${label}不能为空`;
  if (hasInvalidNameChars(trimmed)) {
    return `${label}不能包含特殊字符：\\ / : * ? " < > |`;
  }
  if (/[. ]$/.test(trimmed)) return `${label}不能以空格或句点结尾`;
  return null;
};

/**
 * 遮罩 API Key（显示前4位和后4位，中间用 * 替代）
 * @param key API Key
 * @returns 遮罩后的 Key
 */
export const maskApiKey = (key: string): string => {
  if (key.length <= 8) return "*".repeat(key.length);
  return (
    key.substring(0, 4) +
    "*".repeat(key.length - 8) +
    key.substring(key.length - 4)
  );
};

/**
 * 截断文本（超出长度显示省略号）
 * @param text 原文本
 * @param maxLength 最大长度
 * @returns 截断后的文本
 */
export const truncateText = (text: string, maxLength: number): string => {
  if (text.length <= maxLength) return text;
  return text.slice(0, maxLength) + "...";
};

/**
 * 生成唯一 ID
 * @param prefix 前缀
 * @returns 唯一 ID
 */
export const generateId = (prefix: string = "id"): string => {
  return `${prefix}-${Date.now()}-${Math.random().toString(36).substr(2, 9)}`;
};

/**
 * 格式化文件大小
 * @param bytes 字节数
 * @returns 格式化后的大小（如：1.5 MB）
 */
export const formatFileSize = (bytes: number): string => {
  if (bytes === 0) return "0 B";
  const k = 1024;
  const sizes = ["B", "KB", "MB", "GB", "TB"];
  const i = Math.floor(Math.log(bytes) / Math.log(k));
  return Math.round((bytes / Math.pow(k, i)) * 100) / 100 + " " + sizes[i];
};

/**
 * 深拷贝对象
 * @param obj 原对象
 * @returns 深拷贝后的对象
 */
export const deepClone = <T>(obj: T): T => {
  return JSON.parse(JSON.stringify(obj));
};

/**
 * 防抖函数
 * @param func 要执行的函数
 * @param delay 延迟时间（毫秒）
 * @returns 防抖后的函数
 */
export const debounce = <T extends (...args: any[]) => any>(
  func: T,
  delay: number=300,
): ((...args: Parameters<T>) => void) => {
  let timeoutId: NodeJS.Timeout;
  return (...args: Parameters<T>) => {
    clearTimeout(timeoutId);
    timeoutId = setTimeout(() => func(...args), delay);
  };
};

/**
 * 节流函数
 * @param func 要执行的函数
 * @param delay 延迟时间（毫秒）
 * @returns 节流后的函数
 */
export const throttle = <T extends (...args: any[]) => any>(
  func: T,
  delay: number,
): ((...args: Parameters<T>) => void) => {
  let lastCall = 0;
  return (...args: Parameters<T>) => {
    const now = Date.now();
    if (now - lastCall >= delay) {
      lastCall = now;
      func(...args);
    }
  };
};
