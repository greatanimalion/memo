package bookagent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"

	"memo/internal/ai/llm"
	"memo/internal/db"
)

// toolType 返回工具类型（find/write/control 等），供 SSE 事件与历史记录使用。
func (r *bookAgentRun) toolType(name string) string {
	reg := r.toolsReg
	if reg == nil {
		reg = newBookToolRegistry(nil)
	}
	return reg.Type(name)
}

// ──────────────────── 原生工具声明 ────────────────────

// bookAgentToolsForRole 返回该角色可用的 OpenAI function 工具声明。
// 工具声明与 schema 统一由 booktools.go 的 newBookToolRegistry 提供，
// 这里只按既有的角色白名单（bookAgentToolPermissions）过滤。
func bookAgentToolsForRole(role string) []llm.Tool {
	all := newBookToolRegistry(nil).Declarations()
	out := make([]llm.Tool, 0, len(all))
	for _, tool := range all {
		if bookAgentToolAllowed(role, tool.Function.Name) {
			out = append(out, tool)
		}
	}
	return out
}

// ──────────────────── 工具执行 ────────────────────

func (r *bookAgentRun) executeTools() []toolResult {
	if r.pendingToolMsg == nil {
		return nil
	}
	calls := parseMessageToolCalls(*r.pendingToolMsg)
	if len(calls) == 0 {
		r.pendingToolMsg = nil
		return nil
	}

	// 写章节的工具必须串行执行：它们共享 r.chapterID / lastDraft 状态。
	// 串行标记由 tools 注册表上的 Exclusive 声明统一维护。
	reg := r.toolsReg
	if reg == nil {
		reg = newBookToolRegistry(r)
	}
	hasSerial := false
	for _, c := range calls {
		if tool, ok := reg.Get(c.Name); ok && tool.Exclusive() {
			hasSerial = true
			break
		}
	}

	if hasSerial || len(calls) <= 1 {
		results := make([]toolResult, 0, len(calls))
		for _, c := range calls {
			results = append(results, r.executeSingleTool(c))
		}
		return results
	}

	results := make([]toolResult, len(calls))
	var wg sync.WaitGroup
	for i, c := range calls {
		wg.Add(1)
		go func(i int, c bookToolCall) {
			defer wg.Done()
			results[i] = r.executeSingleTool(c)
		}(i, c)
	}
	wg.Wait()
	return results
}

func (r *bookAgentRun) executeSingleTool(tc bookToolCall) toolResult {
	// 代码层白名单：未授权调用返回拒绝结果给模型（而非静默丢弃）。
	if !bookAgentToolAllowed(r.currentAgent, tc.Name) {
		log.Printf("BookAgent 工具 %s 未授权给 %s，已拒绝", tc.Name, r.currentAgent)
		return toolResult{
			ID:   tc.ID,
			Name: tc.Name,
			Content: fmt.Sprintf("工具 %s 未授权给 %s，请改用允许的工具或直接调用 route。",
				tc.Name, r.currentAgent),
		}
	}
	if tc.Name == "get_book_info" {
		if bid, _ := tc.Args["bookId"].(string); bid == "" && r.bookID != "" {
			if tc.Args == nil {
				tc.Args = map[string]any{}
			}
			tc.Args["bookId"] = r.bookID
		}
	}

	result, err := r.invokeToolSafely(tc.Name, tc.Args)
	if err != nil {
		result = "工具执行错误: " + err.Error()
	}
	return toolResult{ID: tc.ID, Name: tc.Name, Content: clipText(result, bookAgentMaxToolResultChars)}
}

// invokeToolSafely 执行工具并把 panic 转为错误，防止单个工具导致整个写书
// 流程崩溃。
func (r *bookAgentRun) invokeToolSafely(name string, args map[string]any) (result string, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			result, err = "", fmt.Errorf("工具 %s panic: %v", name, rec)
		}
	}()
	return r.invokeTool(name, args)
}

func (r *bookAgentRun) invokeTool(name string, args map[string]any) (string, error) {
	reg := r.toolsReg
	if reg == nil {
		reg = newBookToolRegistry(r)
	}
	return reg.Execute(context.Background(), name, args)
}

type bookInfoChapter struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	WordCount int64  `json:"wordCount"`
	Order     int64  `json:"order"`
}

type bookInfoPayload struct {
	Title        string            `json:"title"`
	Description  string            `json:"description"`
	Tags         json.RawMessage   `json:"tags"`
	ChapterCount int               `json:"chapterCount"`
	VolumeCount  int               `json:"volumeCount"`
	Chapters     []bookInfoChapter `json:"chapters"`
}

func (r *bookAgentRun) toolGetBookInfo(args getBookInfoArgs) (string, error) {
	bookID := args.BookID
	book, err := db.GetBook(bookID)
	if err != nil {
		return "", err
	}
	if book == nil {
		return "未找到指定书籍", nil
	}
	chapters, err := db.GetChapterMetaByBookID(bookID)
	if err != nil {
		return "", err
	}
	volumes, err := db.GetVolumesByBookID(bookID)
	if err != nil {
		return "", err
	}

	items := make([]bookInfoChapter, 0, len(chapters))
	for _, c := range chapters {
		items = append(items, bookInfoChapter{ID: c.ID, Title: c.Title, WordCount: c.WordCount, Order: c.Order})
	}
	tags := book.Tags
	if len(tags) == 0 {
		tags = json.RawMessage("[]")
	}
	payload := bookInfoPayload{
		Title:        book.Title,
		Description:  book.Description,
		Tags:         tags,
		ChapterCount: len(chapters),
		VolumeCount:  len(volumes),
		Chapters:     items,
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		return "", err
	}
	return strings.TrimRight(buf.String(), "\n"), nil
}

// toolGetChapter 读取指定章节正文；省略 chapterId 时返回当前书籍最后一章。
// 这让 writer / consistency 能访问真实正文，而不是只看元数据。
func (r *bookAgentRun) toolGetChapter(args getChapterArgs) (string, error) {
	chapterID := args.ChapterID
	if chapterID != "" {
		chapter, err := db.GetChapter(chapterID)
		if err != nil {
			return "", err
		}
		if chapter == nil {
			return "未找到指定章节", nil
		}
		return formatChapterForAgent(chapter), nil
	}

	bookID := args.BookID
	if bookID == "" {
		bookID = r.bookID
	}
	chapter, err := db.GetLastChapterByBookID(bookID)
	if err != nil {
		return "", err
	}
	if chapter == nil {
		return "该书暂无已保存章节", nil
	}
	return formatChapterForAgent(chapter), nil
}

func formatChapterForAgent(chapter *db.Chapter) string {
	if chapter == nil {
		return "未找到章节"
	}
	return fmt.Sprintf("# %s\n\n%s", chapter.Title, clipText(chapter.EffectiveContent(), bookAgentMaxToolResultChars))
}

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
	if r.chapterID != "" {
		// AI 写的正文写入 aiRes，content 只由人工编辑写入。
		chapter, err := db.UpdateChapter(r.chapterID, map[string]any{
			"title": title, "aiRes": content, "wordCount": int64(jsLen(content)),
			"isAi": int64(1),
		})
		if err != nil {
			return "", err
		}
		if chapter == nil {
			return "章节更新失败", nil
		}
		r.setLastDraft(content)
		// 章节已写库，立即通知前端刷新章节列表
		r.emitChapterSaved(chapter, false)
		return fmt.Sprintf("章节更新成功: %s (id: %s)", chapter.Title, chapter.ID), nil
	}

	c := &db.Chapter{
		ID:     db.NewID(),
		BookID: bookID,
		Title:  title,
		// AI 生成的正文只写 aiRes，content 留给人工写作。
		AIRes:     content,
		IsAI:      1,
		WordCount: int64(jsLen(content)),
		Order:     order,
		Metadata:  json.RawMessage("{}"),
	}
	if _, err := db.CreateChapter(c); err != nil {
		return "", err
	}
	r.chapterID = c.ID
	r.setLastDraft(content)
	// 新章节已创建，立即通知前端刷新章节列表
	r.emitChapterSaved(c, true)
	return fmt.Sprintf("章节保存成功: %s (id: %s)", c.Title, c.ID), nil
}

func (r *bookAgentRun) toolUpdateChapter(args updateChapterArgs) (string, error) {
	chapterID := args.ChapterID
	if chapterID == "" {
		chapterID = r.chapterID
	}
	if chapterID == "" {
		return "章节更新失败：缺少 chapterId，且当前没有正在处理的章节", nil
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
	chapter, err := db.UpdateChapter(chapterID, updates)
	if err != nil {
		return "", err
	}
	if chapter == nil {
		return "章节更新失败", nil
	}
	if chapterID == r.chapterID {
		if content, ok := updates["aiRes"].(string); ok {
			r.setLastDraft(content)
		}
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
	c, err := db.GetStoryCharacterByName(r.bookID, name)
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
	updated, err := db.UpdateStoryCharacter(c.ID, updates)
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

func (r *bookAgentRun) toolRoute(args routeArgs) (string, error) {
	target := strings.TrimSpace(args.Target)
	switch target {
	case "orchestrator", "planner", "architect", "writer", "guard", "end":
	default:
		return "", fmt.Errorf("未知的 route 目标 %q", target)
	}
	r.pendingMu.Lock()
	if r.pendingRoute != "" {
		current := r.pendingRoute
		r.pendingMu.Unlock()
		return fmt.Sprintf("本轮已有路由目标 %s，已忽略本次重复调度；请等待流程跳转。", current), nil
	}
	r.pendingRoute = target
	r.pendingMu.Unlock()
	if target == "end" {
		return "流程已结束，所有工作已完成。", nil
	}
	return fmt.Sprintf("已切换到 %s，请继续执行。", target), nil
}
