package bookagent

import (
	"fmt"
	"strings"

	"memo/internal/ai/bookagent/store"
)

func (r *bookAgentRun) characterProfilesText(filter string, max int, skipSlotBit bool) string {
	characters, err := store.ListStoryCharacters(r.bookID)
	if err != nil {
		return ""
	}
	var sb strings.Builder
	shown := 0
	for i := range characters {
		c := &characters[i]
		if filter != "" && c.Importance != filter {
			continue
		}
		if skipSlotBit && c.Importance == store.CharacterImportanceBit && strings.Contains(c.Profile, "[槽位]") {
			continue
		}
		if shown >= max {
			sb.WriteString("- （其余人物已省略）\n")
			break
		}
		shown++
		fmt.Fprintf(&sb, "## %s（%s）\n", c.Name, characterImportanceText(c.Importance))
		field := func(label, value string) {
			if v := strings.TrimSpace(value); v != "" {
				fmt.Fprintf(&sb, "- %s：%s\n", label, clipText(v, 200))
			}
		}
		field("定位", c.Role)
		field("性别", c.Gender)
		field("年龄", c.Age)
		field("状态", c.Status)
		field("外貌", c.Appearance)
		field("性格", c.Personality)
		field("背景", c.Background)
		field("目标", c.Goal)
		field("简介", c.Profile)
		if stage := latestCharacterStageText(c.ID); stage != "" {
			sb.WriteString("- 最新阶段：" + clipText(stage, 240) + "\n")
		}
		sb.WriteString("\n")
	}
	return strings.TrimSpace(sb.String())
}

// refreshCommonContext 重新加载作品公共资料：书籍信息、章节列表与人物档案。
// 所有 Agent 都能在 system 上下文里看到它，无需各自调用查询工具。
func (r *bookAgentRun) refreshCommonContext() {
	var sb strings.Builder
	if info := strings.TrimSpace(r.buildBookInfo()); info != "" {
		sb.WriteString("### 书籍与章节\n" + info + "\n")
	}
	if characters := r.characterProfilesText("", 30, true); characters != "" {
		sb.WriteString("\n### 人物档案\n" + characters + "\n")
	}
	r.commonContext = strings.TrimSpace(sb.String())
}

// ──────────────────── 用户设定（背景 / 大纲 / 人物） ────────────────────

// loadUserBackground 在运行开始时读取一次背景设定；整轮写作期间不变。
func (r *bookAgentRun) userBackgroundContext() string {
	bg := r.userBackground
	if bg == nil {
		return ""
	}
	entries := []struct{ label, value string }{
		{"题材", bg.Genre},
		{"主题", bg.Theme},
		{"时代", bg.Era},
		{"世界观", bg.Worldview},
		{"设定", bg.Setting},
		{"基调", bg.Tone},
		{"梗概", bg.Synopsis},
	}
	var sb strings.Builder
	for _, e := range entries {
		if v := strings.TrimSpace(e.value); v != "" {
			fmt.Fprintf(&sb, "- %s：%s\n", e.label, clipText(v, 800))
		}
	}
	return strings.TrimSpace(sb.String())
}

// userOutlineContext 汇总用户手写的大纲。
// full=true 供 Architect 规划使用：总纲全文 + 卷纲标题 + 全部章纲摘要；
// full=false 供 Writer/Guard 使用：总纲全文 + 卷纲标题 + 当前章匹配的章纲。
func (r *bookAgentRun) userOutlineContext(full bool) string {
	outlines, err := store.ListOutlines(r.bookID)
	if err != nil || len(outlines) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, o := range outlines {
		if o.Level != "book" || strings.TrimSpace(o.Content) == "" {
			continue
		}
		fmt.Fprintf(&sb, "### 总纲：%s\n%s\n\n", o.Title, clipText(o.Content, 2000))
	}
	var volumes []string
	for _, o := range outlines {
		if o.Level == "volume" && strings.TrimSpace(o.Title) != "" {
			volumes = append(volumes, o.Title)
		}
	}
	if len(volumes) > 0 {
		sb.WriteString("### 卷纲\n")
		for _, title := range volumes {
			fmt.Fprintf(&sb, "- %s\n", title)
		}
		sb.WriteString("\n")
	}
	if full {
		sb.WriteString("### 章纲\n")
		count := 0
		for _, o := range outlines {
			if o.Level != "chapter" {
				continue
			}
			count++
			if count > 30 {
				sb.WriteString("- （其余章纲已省略）\n")
				break
			}
			line := "- " + o.Title
			if content := strings.TrimSpace(o.Content); content != "" {
				line += "：" + clipText(content, 200)
			}
			sb.WriteString(line + "\n")
		}
		sb.WriteString("\n")
	} else if cur := r.matchChapterOutline(outlines); cur != nil && strings.TrimSpace(cur.Content) != "" {
		fmt.Fprintf(&sb, "### 当前章章纲：%s\n%s\n\n", cur.Title, clipText(cur.Content, 1500))
	}
	return strings.TrimSpace(sb.String())
}

// matchChapterOutline 按标题匹配当前写作章对应的用户章纲；匹配不到就不注入，
// 避免把别的章纲误当成约束。
func (r *bookAgentRun) matchChapterOutline(outlines []store.Outline) *store.Outline {
	title := strings.TrimSpace(r.currentChapter().Title)
	if title == "" {
		return nil
	}
	for i := range outlines {
		o := &outlines[i]
		if o.Level != "chapter" {
			continue
		}
		ot := strings.TrimSpace(o.Title)
		if ot == "" {
			continue
		}
		if strings.Contains(ot, title) || strings.Contains(title, ot) {
			return o
		}
	}
	return nil
}

func characterImportanceText(importance string) string {
	switch importance {
	case store.CharacterImportanceMain:
		return "主角"
	case store.CharacterImportanceBit:
		return "龙套"
	default:
		return "配角"
	}
}

// ──────────────────── 书籍信息头部 ────────────────────

func (r *bookAgentRun) buildBookInfo() string {
	book, err := store.GetBook(r.bookID)
	if err != nil {
		return "获取书籍信息失败: " + err.Error()
	}
	if book == nil {
		return fmt.Sprintf("未找到书籍 (ID: %s)", r.bookID)
	}
	chapters, err := store.GetChapterMetaByBookID(r.bookID)
	if err != nil {
		return "获取书籍信息失败: " + err.Error()
	}

	desc := book.Description
	if desc == "" {
		desc = "无"
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "书籍标题: %s\n", book.Title)
	fmt.Fprintf(&sb, "简介: %s\n", desc)
	fmt.Fprintf(&sb, "已有章节: %d章\n", len(chapters))
	for i, c := range chapters {
		if i > 0 {
			sb.WriteString("\n")
		}
		fmt.Fprintf(&sb, "  - %s (%d字)", c.Title, c.WordCount)
	}
	return sb.String()
}
