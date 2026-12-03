// @ts-nocheck
import { useCallback, useEffect, useId, useRef, useState, type FormEvent } from "react";
import { Lock, Eye, EyeOff, ShieldCheck, AlertTriangle, X } from "@video-app/icons/lucide-compat";
import { Button, Input, Modal, Alert } from "antd";

import { useT } from "@openreel/i18n/react";
import { translateNow } from "@openreel/i18n/translate";
import { cn } from "@video-app/utils/cn";

interface MasterPasswordDialogProps {
  isOpen: boolean;
  onClose: () => void;
  mode: "setup" | "unlock" | "change";
  onSubmit: (password: string, newPassword?: string) => Promise<boolean>;
}
const TITLES = { setup: "Set Master Password", unlock: "Unlock Settings", change: "Change Master Password" };
const DESCRIPTIONS = {
  setup: "Create a master password to encrypt your API keys. This password is never stored — only a verification hash is kept.",
  unlock: "Enter your master password to access encrypted API keys.",
  change: "Change your master password. All stored keys will be re-encrypted.",
};
function PasswordField({ label, value, onChange, visible, onToggle, disabled, placeholder, autoComplete }: {
  label: string; value: string; onChange: (value: string) => void; visible: boolean; onToggle?: () => void; disabled: boolean; placeholder: string; autoComplete: string;
}) {
  const id = useId();
  return <div className="space-y-1.5"><label htmlFor={id} className="text-xs text-(--text-primary)-2">{label}</label><div className="relative">
    <Input id={id} type={visible ? "text" : "password"} value={value} onChange={event => onChange(event.target.value)} placeholder={placeholder} disabled={disabled} autoComplete={autoComplete} className="h-8 rounded-md bg-bg-2 pr-10 text-xs md:text-xs" />
    {onToggle && <Button type="text" size="small" htmlType="button" disabled={disabled} onClick={onToggle} aria-label={`${visible ? "Hide" : "Show"} ${label.toLowerCase()}`} className="absolute right-1 top-1/2 h-6 w-6 -translate-y-1/2">{visible ? <EyeOff size={14} aria-hidden /> : <Eye size={14} aria-hidden />}</Button>}
  </div></div>;
}

export function MasterPasswordDialog({ isOpen, onClose, mode, onSubmit }: MasterPasswordDialogProps) {
  const t = useT();
  const [password, setPassword] = useState(""), [newPassword, setNewPassword] = useState(""), [confirmation, setConfirmation] = useState("");
  const [showPassword, setShowPassword] = useState(false), [showNewPassword, setShowNewPassword] = useState(false);
  const [error, setError] = useState<string | null>(null), [loading, setLoading] = useState(false);
  const lifecycle = useRef({ active: false }), inFlight = useRef(false), opener = useRef<HTMLElement | null>(null);
  const formId = useId();
  const form = useRef<HTMLFormElement>(null);
  const reset = useCallback(() => { setPassword(""); setNewPassword(""); setConfirmation(""); setShowPassword(false); setShowNewPassword(false); setError(null); setLoading(false); inFlight.current = false; }, []);
  useEffect(() => { const owner = { active: true }; lifecycle.current = owner; reset(); return () => { owner.active = false; }; }, [isOpen, mode, reset]);
  const close = () => { if (inFlight.current) return; reset(); onClose(); };
  const submit = async (event: FormEvent) => {
    event.preventDefault(); if (inFlight.current) return; setError(null);
    if (mode === "setup" && password.length < 8) { setError(translateNow("Password must be at least 8 characters")); return; }
    if (mode === "setup" && password !== confirmation) { setError(translateNow("Passwords do not match")); return; }
    if (mode === "change" && newPassword.length < 8) { setError(translateNow("New password must be at least 8 characters")); return; }
    if (mode === "change" && newPassword !== confirmation) { setError(translateNow("New passwords do not match")); return; }
    const owner = lifecycle.current; const current = () => owner.active && lifecycle.current === owner; inFlight.current = true; setLoading(true);
    try {
      const success = await onSubmit(password, mode === "change" ? newPassword : undefined);
      if (!current()) return;
      if (success) reset(); else setError(mode === "unlock" ? "Incorrect password" : "Operation failed. Check your current password.");
    } catch (failure) { if (current()) setError(failure instanceof Error ? failure.message : "An error occurred"); }
    finally { if (current()) { inFlight.current = false; setLoading(false); } }
  };
  return <Modal
  open={isOpen}
  onCancel={() => (open => { if (!open) close(); })(false)}
  footer={null}
  title={null}
  width={448}
  closable={false}
  destroyOnHidden
  className="flex max-h-[calc(100dvh-24px)] w-[calc(100vw-24px)] max-w-[448px] flex-col gap-0 overflow-y-auto rounded-xl border-border bg-bg-1 p-0"
>
      <div className={cn("mb-4 flex flex-col space-y-1.5 text-left", "border-b border-border px-5 py-4 pr-12 text-left")}><h3 className={cn("m-0 text-lg font-semibold", "flex items-center gap-2 text-sm")}><Lock size={18} className="text-primary" aria-hidden />{TITLES[mode]}</h3><p className={cn("m-0 text-sm text-(--text-primary)-2", "text-xs leading-5 text-(--text-primary)-2")}>{DESCRIPTIONS[mode]}</p></div>
      <Button htmlType="button" type="text" size="small" disabled={loading} aria-label={t("Close")} className="absolute right-3 top-3" onClick={() => (open => { if (!open) close(); })(false)}><X size={14} aria-hidden /></Button>
      <form ref={form} id={formId} onSubmit={submit} className="space-y-4 px-5 py-4">
        <PasswordField label={mode === "change" ? t("Current Password") : mode === "setup" ? t("Password") : t("Master Password")} value={password} onChange={setPassword} visible={showPassword} onToggle={() => setShowPassword(value => !value)} disabled={loading} placeholder={mode === "setup" ? t("Min. 8 characters") : mode === "change" ? t("Enter current password") : t("Enter master password")} autoComplete={mode === "setup" ? "new-password" : "current-password"} />
        {mode !== "unlock" && <PasswordField label={mode === "change" ? t("New Password") : t("Confirm Password")} value={mode === "change" ? newPassword : confirmation} onChange={mode === "change" ? setNewPassword : setConfirmation} visible={showNewPassword} onToggle={() => setShowNewPassword(value => !value)} disabled={loading} placeholder={mode === "change" ? t("Min. 8 characters") : t("Repeat password")} autoComplete="new-password" />}
        {mode === "change" && <PasswordField label={t("Confirm New Password")} value={confirmation} onChange={setConfirmation} visible={showNewPassword} disabled={loading} placeholder={t("Repeat new password")} autoComplete="new-password" />}
        {error && <Alert type="info" showIcon description={<>{error}<AlertTriangle size={14} aria-hidden /></>} />}
        {mode === "setup" && <div className="flex items-start gap-2 rounded-md bg-bg-2 p-3 shadow-none"><ShieldCheck size={14} className="mt-0.5 shrink-0 text-primary" aria-hidden /><p className="text-[11px] leading-5 text-(--text-primary)-2">{t("Your password is used to derive an encryption key via PBKDF2 (100k iterations). API keys are encrypted with AES-256-GCM. If you forget this password, stored keys cannot be recovered.")}</p></div>}
      </form>
      <div className={cn("mt-4 flex flex-row justify-end gap-2", "flex-row justify-end gap-2 border-t border-border px-5 py-3 sm:space-x-0")}><Button htmlType="button" type="default" onClick={close} disabled={loading} className="h-8 text-xs">{t("Cancel")}</Button><Button type="primary" htmlType="submit" form={formId} disabled={loading} className="h-8 text-xs">{loading ? t("Processing...") : mode === "setup" ? t("Set Password") : mode === "unlock" ? t("Unlock") : t("Change Password")}</Button></div>
    </Modal>;
}
