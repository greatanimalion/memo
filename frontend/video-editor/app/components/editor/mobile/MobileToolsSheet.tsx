// @ts-nocheck
import { useMemo, useRef, useState } from "react";
import { Button, Input, Modal } from "antd";

import { MobileEditorIcon } from "./MobileEditorIcon";
import { MOBILE_QUICK_TOOLS, MOBILE_TOOL_GROUPS, type MobileTool, type MobileToolId } from "./mobile-tools";
import { useT } from "@openreel/i18n/react";
import { cn } from "@video-app/utils/cn";

export function MobileToolsSheet({ open, onOpenChange, onTool, unavailable = [], recent = [] }: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onTool: (id: MobileToolId) => void;
  unavailable?: readonly MobileToolId[];
  recent?: readonly MobileToolId[];
}) {
  const t = useT();
  const [query, setQuery] = useState("");
  const contentRef = useRef<HTMLDivElement>(null);
  const groups = useMemo(() => {
    const terms = query.toLowerCase().trim().split(/\s+/).filter(Boolean);
    return MOBILE_TOOL_GROUPS.map(group => ({...group, items: group.items.filter(tool => {
      const text = `${tool.label} ${tool.keywords ?? ""} ${group.title}`.toLowerCase();
      return terms.every(term => text.includes(term));
    })})).filter(group => group.items.length);
  }, [query]);
  const shortcuts = recent.length
    ? recent.map(id => MOBILE_TOOL_GROUPS.flatMap(group => group.items).find(tool => tool.id === id)).filter((tool): tool is MobileTool => !!tool).slice(0, 4)
    : MOBILE_QUICK_TOOLS;
  const choose = (id: MobileToolId) => { onOpenChange(false); onTool(id); };
  return <Modal
  open={open}
  onCancel={() => onOpenChange(false)}
  footer={null}
  title={null}
  width={640}
  closable={false}
  destroyOnHidden
  className="mobile-editor-sheet mobile-tools-sheet"
>
      <div className="mobile-sheet-grabber" aria-hidden><span/></div>
      <div className="mobile-sheet-heading"><h3 className="m-0 text-lg font-semibold">{t("All tools")}</h3><Button type="text" onClick={() => onOpenChange(false)} aria-label={t("Close all tools")}>{/Android/i.test(navigator.userAgent) ? <MobileEditorIcon name="close" size={20}/> : t("Done")}</Button></div>
      <div className={cn("relative overflow-auto", "mobile-sheet-scroll")}>
        <div className="mobile-tools-content">
          <label className="mobile-tools-search"><MobileEditorIcon name="search" size={18}/><Input aria-label={t("Search tools")} placeholder={t("Search tools, e.g. “remove background”")} value={query} onChange={event => setQuery(event.currentTarget.value)}/></label>
          {!query.trim() && <div className="mobile-recent-tools"><span>{recent.length ? t("Recent") : t("Quick access")}</span>{shortcuts.map(tool => <Button type="text" key={tool.id} disabled={unavailable.includes(tool.id)} onClick={() => choose(tool.id)}>{t(tool.label)}</Button>)}</div>}
          {groups.map(group => <section key={group.title} aria-label={t(group.title)} className="mobile-tool-group"><h3>{t(group.title)}</h3><div className="mobile-tool-grid">{group.items.map(tool => <Button
            key={tool.id} type="text" className={`mobile-tool-tile ${tool.ai ? "is-ai" : ""} ${tool.danger ? "is-danger" : ""}`}
            disabled={unavailable.includes(tool.id)} onClick={() => choose(tool.id)}
          ><span className="mobile-tool-tile-icon"><MobileEditorIcon name={tool.icon}/></span><span>{t(tool.label)}</span></Button>)}</div></section>)}
          {!groups.length && <p className="mobile-tools-empty" role="status">{t("No tools found. Try another name, such as captions, shaders or audio.")}</p>}
        </div>
      </div>
    </Modal>;
}
