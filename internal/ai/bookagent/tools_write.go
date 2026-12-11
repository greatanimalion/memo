package bookagent

import (
	"fmt"
	"slices"
	"strings"

	"memo/internal/ai/bookagent/store"
)

func (r *bookAgentRun) toolSaveChapter(args saveChapterArgs) (string, error) {
	bookID := args.BookID
	if bookID == "" {
		bookID = r.bookID
	}
	if bookID == "" {
		return "保存失败：缺少 bookId", nil
	}
	title := strings.TrimSpace(args.Title)
	content := stripChapterHeading(args.Content)
	if strings.TrimSpace(content) == "" {
		return "保存失败：章节内容为空", nil
	}
	order := args.Order
	if order <= 0 {
		order = int64(r.chapterNumber())
	}
	if title == "" {
		title = fmt.Sprintf("第%d章", order)
	}

	// 当前章节已存在（返工/续写）时更新同一行，避免重复建章。
	chapter, created, err := r.persistChapter(bookID, title, content, order)
	if err != nil {
		return "", err
	}
	if chapter == nil {
		return "章节保存失败", nil
	}
	if created {
		return fmt.Sprintf("章节保存成功: %s (id: %s)", chapter.Title, chapter.ID), nil
	}
	return fmt.Sprintf("章节更新成功: %s (id: %s)", chapter.Title, chapter.ID), nil
}

// toolUpdateChapter 用 chapterId 更新已有章节。id 的优先级：
// 显式 chapterId → 本次运行正在写的章节 → Planner 按标题解析出的目标章节。
func (r *bookAgentRun) toolUpdateChapter(args updateChapterArgs) (string, error) {
	chapterID := strings.TrimSpace(args.ChapterID)
	if chapterID == "" {
		chapterID = r.chapterID
	}
	if chapterID == "" {
		chapterID = r.targetChapterID
	}
	if chapterID == "" {
		return "章节更新失败：缺少 chapterId，且当前没有正在处理的章节；请先用 find_chapters 按标题确定章节 ID", nil
	}
	updates := map[string]any{}
	if args.Content != nil {
		content := stripChapterHeading(*args.Content)
		// AI 写的正文写入 aiRes，content 只由人工编辑写入。
		updates["aiRes"] = content
		updates["isAi"] = int64(1)
		updates["wordCount"] = int64(jsLen(content))
	}
	if args.Title != nil {
		updates["title"] = *args.Title
	}
	chapter, err := store.UpdateChapter(chapterID, updates)
	if err != nil {
		return "", err
	}
	if chapter == nil {
		return "章节更新失败", nil
	}
	// 本次更新的章节就是本章的正文载体：无论是当前章还是按标题定位到的目标章，
	// 都要把游标绑回该章节并登记正文。否则调度层会认为 Writer 没产出正文，
	// 反复把控制权交回 Writer，形成对同一章重复 update 的死循环。
	if content, ok := updates["aiRes"].(string); ok && strings.TrimSpace(content) != "" {
		r.chapterID = chapter.ID
		r.targetChapterID = chapter.ID
		r.setLastDraft(content)
	}
	// 章节已写库，立即通知前端刷新章节列表
	r.emitChapterSaved(chapter, false)
	return fmt.Sprintf("章节更新成功: %s", chapter.Title), nil
}

// toolGetCharacters 返回本书全部人物档案的精简视图，供各 Agent 查询。
// 刻意省略 avatar、阶段图片、内部 ID、时间戳等对写作无意义的字段。
func (r *bookAgentRun) toolGetCharacters(args getCharactersArgs) (string, error) {
	text := r.characterProfilesText(strings.TrimSpace(args.Importance), 50, false)
	if text == "" {
		return "本书暂无人物记录", nil
	}
	return "人物档案：\n\n" + text, nil
}

// toolUpdateCharacter 供 Writer 在章节写完后维护角色档案。
// 只写入调用方提供的字段，性别与姓名不可通过该工具修改。
func (r *bookAgentRun) toolUpdateCharacter(args updateCharacterArgs) (string, error) {
	name := strings.TrimSpace(args.Name)
	if name == "" {
		return "角色更新失败：缺少角色名", nil
	}
	c, err := store.GetStoryCharacterByName(r.bookID, name)
	if err != nil {
		return "", err
	}
	if c == nil {
		return fmt.Sprintf("角色更新失败：未找到角色 %q，请确认姓名", name), nil
	}
	fields := map[string]string{
		"status":      args.Status,
		"role":        args.Role,
		"age":         args.Age,
		"appearance":  args.Appearance,
		"personality": args.Personality,
		"background":  args.Background,
		"goal":        args.Goal,
		"profile":     args.Profile,
	}
	// 重要度仅接受合法值，避免写入脏数据。
	switch strings.TrimSpace(args.Importance) {
	case "main", "support", "bit":
		fields["importance"] = strings.TrimSpace(args.Importance)
	}
	updates := map[string]any{}
	changed := []string{}
	for field, value := range fields {
		if v := strings.TrimSpace(value); v != "" {
			updates[field] = v
			changed = append(changed, field)
		}
	}
	if len(updates) == 0 {
		return "没有提供需要更新的字段", nil
	}
	updated, err := store.UpdateStoryCharacter(c.ID, updates)
	if err != nil {
		return "", err
	}
	if updated == nil {
		return fmt.Sprintf("角色 %s 更新失败", name), nil
	}
	slices.Sort(changed)
	r.recordSharedContext(fmt.Sprintf("角色更新：%s（%s）", name, strings.Join(changed, "、")))
	r.refreshCommonContext()
	return fmt.Sprintf("角色 %s 档案已更新：%s", name, strings.Join(changed, "、")), nil
}
