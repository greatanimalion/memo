// @ts-nocheck
import React from "react";
import { Button, Progress } from "antd";

import { X, CheckCircle2, XCircle, AlertTriangle, Info } from "@video-app/icons/lucide-compat";
import { useNotificationStore, type NotificationType, type Notification } from "../stores/notification-store";
import "./Toast.css";
import { useT } from "@openreel/i18n/react";

const tones: Record<NotificationType, { Icon: typeof Info; color: string }> = {
  success: { Icon: CheckCircle2, color: "text-emerald-500" },
  error: { Icon: XCircle, color: "text-red-500" },
  warning: { Icon: AlertTriangle, color: "text-amber-500" },
  info: { Icon: Info, color: "text-blue-500" },
};

const ToastItem = React.memo(function ToastItem({ notification, onRemove }: {
  notification: Notification;
  onRemove: (id: string) => void;
}) {
  const t = useT();
  const { Icon, color } = tones[notification.type];
  const duration = notification.duration ?? 4000;

  return (
    <div
      role={notification.type === "error" ? "alert" : "status"}
      aria-live={notification.type === "error" ? "assertive" : "polite"}
      className="app-toast pointer-events-auto relative overflow-hidden rounded-lg border border-border bg-bg-1 text-(--text-primary) shadow-lg animate-in fade-in slide-in-from-right-2"
    >
      <div className="flex items-start gap-3 p-3">
        <Icon size={20} className={`mt-0.5 shrink-0 ${color}`} aria-hidden />
        <div className="min-w-0 flex-1">
          <div className="text-sm leading-5 tracking-normal font-medium">
            {t(notification.title)}
          </div>
          {notification.message && (
            <div className="text-xs leading-relaxed text-(--text-primary)-muted">
              {notification.message}
            </div>
          )}
        </div>
        {notification.dismissible && (
          <Button
            type="text"
            size="small"
            aria-label={t("Dismiss notification")}
            className="-mr-2 -mt-2 shrink-0"
            onClick={() => onRemove(notification.id)}
          >
            <X size={16} />
          </Button>
        )}
      </div>
      {duration > 0 && (
        <Progress
          percent={100}
          showInfo={false}
          strokeColor="currentColor"
          aria-hidden
          className={`app-toast-progress absolute inset-x-0 bottom-0 m-0 h-1 rounded-none ${color}`}
          style={{ "--toast-duration": `${duration}ms` } as React.CSSProperties}
        />
      )}
    </div>
  );
});

export function ToastContainer() {
  const t = useT();
  const notifications = useNotificationStore(state => state.notifications);
  const removeNotification = useNotificationStore(state => state.removeNotification);
  return (
    <div
      className="app-toast-viewport pointer-events-none fixed z-[9999] flex flex-col gap-3"
      role="region"
      aria-label={t("Notifications")}
    >
      {notifications.map(notification => (
        <ToastItem key={notification.id} notification={notification} onRemove={removeNotification} />
      ))}
    </div>
  );
}