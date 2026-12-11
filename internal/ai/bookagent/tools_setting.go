package bookagent

// Architect 的设定类工具：背景设定、人物设定、大纲设定。
// 这些工具把 Agent 的规划结果真正写进数据库，供 Writer / Guard 与前端使用；
// 工具自身只做字段合并与幂等写入（同名大纲、同名角色不会重复创建）。

import (
	"fmt"
	"strings"

	"memo/internal/ai/bookagent/store"
)

// toolSaveBookBackground 合并保存背景设定：只覆盖调用方显式给出的字段，
// 其余保留用户原有内容。
func (r *bookAgentRun) toolSaveBookBackground(args saveBackgroundArgs) (string, error) {
	bookID := strings.TrimSpace(args.BookID)
	if bookID == "" {
		bookID = r.bookID
	}
	if bookID == "" {
		return "保存失败：缺少 bookId", nil
	}
	bg, err := store.GetBookBackground(bookID)
	if err != nil {
		return "", err
	}
	if bg == nil {
		bg = &store.BookBackground{BookID: bookID}
	}
	fields := []struct {
		name  string
		value string
		dest  *string
	}{
		{"题材", args.Genre, &bg.Genre},
		{"主题", args.Theme, &bg.Theme},
		{"时代", args.Era, &bg.Era},
		{"世界观", args.Worldview, &bg.Worldview},
		{"设定", args.Setting, &bg.Setting},
		{"基调", args.Tone, &bg.Tone},
		{"梗概", args.Synopsis, &bg.Synopsis},
	}
	changed := make([]string, 0, len(fields))
	for _, f := range fields {
		if v := strings.TrimSpace(f.value); v != "" {
			*f.dest = v
			changed = append(changed, f.name)
		}
	}
	if len(changed) == 0 {
		return "背景设定未更新：没有提供任何字段", nil
	}
	if _, err := store.SaveBookBackground(bg); err != nil {
		return "", err
	}
	// 背景已变更：刷新运行态里的用户背景与公共资料，后续节点立即看到新设定。
	r.loadUserBackground()
	r.refreshCommonContext()
	r.recordSharedContext("背景设定已更新：" + strings.Join(changed, "、"))
	return fmt.Sprintf("背景设定已保存：%s", strings.Join(changed, "、")), nil
}

// toolSaveCharacter 写入人物设定：按姓名幂等保存；已存在的角色默认只补空字段，
// overwrite=true 时才整体覆盖（避免覆盖用户手填的档案）。
func (r *bookAgentRun) toolSaveCharacter(args saveCharacterArgs) (string, error) {
	name := strings.TrimSpace(args.Name)
	if name == "" {
		return "人物保存失败：缺少姓名", nil
	}
	bookID := strings.TrimSpace(args.BookID)
	if bookID == "" {
		bookID = r.bookID
	}
	if bookID == "" {
		return "人物保存失败：缺少 bookId", nil
	}
	fields := map[string]string{
		"importance":  strings.TrimSpace(args.Importance),
		"role":        strings.TrimSpace(args.Role),
		"gender":      strings.TrimSpace(args.Gender),
		"age":         strings.TrimSpace(args.Age),
		"appearance":  strings.TrimSpace(args.Appearance),
		"personality": strings.TrimSpace(args.Personality),
		"background":  strings.TrimSpace(args.Background),
		"goal":        strings.TrimSpace(args.Goal),
		"profile":     strings.TrimSpace(args.Profile),
	}
	// 重要度只接受合法值，避免写入脏数据。
	switch fields["importance"] {
	case "main", "support", "bit":
	default:
		delete(fields, "importance")
	}

	existing, err := store.GetStoryCharacterByName(bookID, name)
	if err != nil {
		return "", err
	}
	if existing == nil {
		c := &store.StoryCharacter{BookID: bookID, Name: name}
		applyCharacterFields(c, fields, true)
		if c.Importance == "" {
			c.Importance = store.CharacterImportanceMain
		}
		c.FirstChapter = r.chapterNumber()
		if _, err := store.UpsertStoryCharacter(c); err != nil {
			return "", err
		}
		r.refreshCommonContext()
		r.recordSharedContext(fmt.Sprintf("人物设定已新建：%s", name))
		return fmt.Sprintf("人物 %s 已创建", name), nil
	}

	updates := map[string]any{}
	for key, value := range fields {
		if value == "" {
			continue
		}
		// 默认只补空字段，避免覆盖用户手填的内容。
		if !args.Overwrite && currentCharacterField(existing, key) != "" {
			continue
		}
		updates[key] = value
	}
	if len(updates) == 0 {
		return fmt.Sprintf("人物 %s 已存在且字段齐全，未做修改", name), nil
	}
	if _, err := store.UpdateStoryCharacter(existing.ID, updates); err != nil {
		return "", err
	}
	r.refreshCommonContext()
	changed := make([]string, 0, len(updates))
	for key := range updates {
		changed = append(changed, key)
	}
	r.recordSharedContext(fmt.Sprintf("人物设定已更新：%s", name))
	return fmt.Sprintf("人物 %s 已更新：%s", name, strings.Join(changed, "、")), nil
}

// applyCharacterFields 把字段写入角色结构体（新建角色时使用）。
func applyCharacterFields(c *store.StoryCharacter, fields map[string]string, all bool) {
	for key, value := range fields {
		if value == "" && !all {
			continue
		}
		switch key {
		case "importance":
			c.Importance = value
		case "role":
			c.Role = value
		case "gender":
			c.Gender = value
		case "age":
			c.Age = value
		case "appearance":
			c.Appearance = value
		case "personality":
			c.Personality = value
		case "background":
			c.Background = value
		case "goal":
			c.Goal = value
		case "profile":
			c.Profile = value
		}
	}
}

// currentCharacterField 返回角色当前某字段的值，用于「只补空字段」判断。
func currentCharacterField(c *store.StoryCharacter, key string) string {
	switch key {
	case "importance":
		return c.Importance
	case "role":
		return c.Role
	case "gender":
		return c.Gender
	case "age":
		return c.Age
	case "appearance":
		return c.Appearance
	case "personality":
		return c.Personality
	case "background":
		return c.Background
	case "goal":
		return c.Goal
	case "profile":
		return c.Profile
	}
	return ""
}

// toolSaveOutline 幂等保存大纲节点：同 level + 同标题视为同一条，存在则更新正文。
func (r *bookAgentRun) toolSaveOutline(args saveOutlineArgs) (string, error) {
	bookID := strings.TrimSpace(args.BookID)
	if bookID == "" {
		bookID = r.bookID
	}
	if bookID == "" {
		return "大纲保存失败：缺少 bookId", nil
	}
	title := strings.TrimSpace(args.Title)
	if title == "" {
		return "大纲保存失败：缺少标题", nil
	}
	level := strings.TrimSpace(args.Level)
	switch level {
	case "book", "volume", "chapter":
	case "":
		level = "book"
	default:
		return fmt.Sprintf("大纲保存失败：level 必须是 book/volume/chapter，收到 %q", level), nil
	}
	content := strings.TrimSpace(args.Content)

	outlines, err := store.ListOutlines(bookID)
	if err != nil {
		return "", err
	}
	for i := range outlines {
		o := &outlines[i]
		if o.Level != level || strings.TrimSpace(o.Title) != title {
			continue
		}
		if content == "" {
			return fmt.Sprintf("大纲节点「%s」已存在，未提供正文，未做修改", title), nil
		}
		if _, err := store.UpdateOutline(o.ID, map[string]any{"content": content}); err != nil {
			return "", err
		}
		r.refreshCommonContext()
		r.recordSharedContext(fmt.Sprintf("大纲已更新：%s（%s）", title, level))
		return fmt.Sprintf("大纲节点「%s」已更新", title), nil
	}

	o := &store.Outline{
		BookID:    bookID,
		Level:     level,
		Title:     title,
		Content:   content,
		SortOrder: args.SortOrder,
	}
	if _, err := store.CreateOutline(o); err != nil {
		return "", err
	}
	r.refreshCommonContext()
	r.recordSharedContext(fmt.Sprintf("大纲已新建：%s（%s）", title, level))
	return fmt.Sprintf("大纲节点「%s」已创建", title), nil
}
