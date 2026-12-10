package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"memo/internal/ai/config"
	"memo/internal/ai/llm"
	"memo/internal/db"
	"memo/internal/response"
)

// AI 大纲编写：根据作品背景、已有角色与用户要求，一次生成全书大纲，
// 并创建对应的主线/支线。结果直接落库，前端刷新大纲列表即可看到。

type outlineGenerateRequest struct {
	Prompt  string `json:"prompt"`
	Model   string `json:"model"`
	BaseURL string `json:"baseUrl"`
	APIKey  string `json:"apiKey"`
}

type generatedOutline struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

type generatedStoryline struct {
	Title       string `json:"title"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Goal        string `json:"goal"`
	Priority    int64  `json:"priority"`
}

type generatedPlan struct {
	Outline    generatedOutline     `json:"outline"`
	Storylines []generatedStoryline `json:"storylines"`
}

const outlineGenerateSystemPrompt = `你是一名小说大纲策划。请根据作品设定与用户要求设计全书大纲与叙事线。

只输出一个 JSON 对象，不要输出额外解释。格式：
{
  "outline": {
    "title": "全书总纲",
    "content": "中文 Markdown：核心设定、故事梗概、分卷结构、各章梗概"
  },
  "storylines": [
    {"title": "主线名称", "type": "main", "description": "主线内容", "goal": "主线目标", "priority": 100},
    {"title": "支线名称", "type": "sub", "description": "支线内容", "goal": "支线目标", "priority": 50}
  ]
}

要求：
1. 至少包含 1 条 type 为 main 的主线，可附带 0-3 条支线。
2. outline.content 必须给出清晰的分卷和章节规划，章节 12-30 章。
3. 严格遵守用户提供的作品设定与已有角色，不得与之矛盾。`

// AI 大纲编写（流式）：先逐字输出 Markdown 总纲，再输出主线/支线 JSON，
// 前端可以边生成边展示真实内容。

const outlineStorylinesMarker = "<<<STORYLINES>>>"

const outlineStreamSystemPrompt = `你是一名小说大纲策划。请根据作品设定与用户要求设计全书大纲与叙事线。

输出顺序（严格遵守）：
1. 先输出全书总纲，中文 Markdown，包含核心设定、故事梗概、分卷结构、各章梗概。
   不要加任何前缀、解释或代码块标记。
2. 然后单独一行输出：<<<STORYLINES>>>
3. 最后输出 JSON 数组（不要代码块），每项格式：
   {"title": "主线名称", "type": "main", "description": "内容", "goal": "目标", "priority": 100}

要求：
1. 至少包含 1 条 type 为 main 的主线，可附带 0-3 条 type 为 sub 的支线。
2. 总纲必须给出清晰的分卷和章节规划，章节 12-30 章。
3. 严格遵守用户提供的作品设定与已有角色，不得与之矛盾。`

type outlineStreamEvent struct {
	Type       string          `json:"type"`
	Text       string          `json:"text,omitempty"`
	Phase      string          `json:"phase,omitempty"`
	Outline    *db.Outline     `json:"outline,omitempty"`
	Storylines []db.Storyline  `json:"storylines,omitempty"`
	Message    string          `json:"message,omitempty"`
}

func outlineGenerateStreamHandler(w http.ResponseWriter, r *http.Request) {
	bookID := strings.TrimSpace(chi.URLParam(r, "bookId"))
	var req outlineGenerateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Fail(w, http.StatusBadRequest, "请求参数解析失败")
		return
	}
	if bookID == "" || req.Model == "" || req.APIKey == "" || strings.TrimSpace(req.BaseURL) == "" {
		response.Fail(w, http.StatusBadRequest, "缺少 bookId、model、apiKey 或 baseUrl")
		return
	}
	book, err := db.GetBook(bookID)
	if err != nil || book == nil {
		response.Fail(w, http.StatusNotFound, "未找到指定书籍")
		return
	}

	flusher, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	send := func(evt outlineStreamEvent) {
		data, marshalErr := json.Marshal(evt)
		if marshalErr != nil {
			return
		}
		fmt.Fprintf(w, "data: %s\n\n", data)
		if flusher != nil {
			flusher.Flush()
		}
	}

	client := llm.NewClient(config.ResolveRequest(req.Model, req.BaseURL), req.APIKey, "", 0.7)
	var buf strings.Builder
	sent := 0
	outlinePhase := true
	_, streamErr := client.Stream(r.Context(), []llm.Message{
		{Role: "system", Content: outlineStreamSystemPrompt},
		{Role: "user", Content: buildOutlineGeneratePrompt(book, bookID, req.Prompt)},
	}, nil, func(delta string) {
		buf.WriteString(delta)
		if !outlinePhase {
			return
		}
		full := buf.String()
		if idx := strings.Index(full, outlineStorylinesMarker); idx >= 0 {
			// 只把标记之前的总纲内容推给前端。
			if idx > sent {
				send(outlineStreamEvent{Type: "delta", Text: full[sent:idx]})
			}
			sent = idx + len(outlineStorylinesMarker)
			outlinePhase = false
			send(outlineStreamEvent{Type: "phase", Phase: "storylines"})
			return
		}
		if len(full) > sent {
			send(outlineStreamEvent{Type: "delta", Text: full[sent:]})
			sent = len(full)
		}
	})
	if streamErr != nil {
		send(outlineStreamEvent{Type: "error", Message: "AI 生成失败：" + streamErr.Error()})
		return
	}

	full := buf.String()
	var plan generatedPlan
	if idx := strings.Index(full, outlineStorylinesMarker); idx >= 0 {
		plan.Outline.Content = strings.TrimSpace(full[:idx])
		plan.Storylines = parseStreamStorylines(strings.TrimSpace(full[idx+len(outlineStorylinesMarker):]))
	} else if legacy, ok := parseGeneratedPlan(full); ok {
		// 兼容模型直接返回旧版整段 JSON 的情况。
		plan = legacy
	} else {
		plan.Outline.Content = strings.TrimSpace(full)
	}
	plan.Outline.Title = outlineTitleFromContent(plan.Outline.Content)

	if strings.TrimSpace(plan.Outline.Content) == "" && len(plan.Storylines) == 0 {
		send(outlineStreamEvent{Type: "error", Message: "AI 返回内容无法解析为大纲"})
		return
	}

	outline, storylines, saveErr := saveGeneratedPlan(bookID, plan)
	if saveErr != nil {
		send(outlineStreamEvent{Type: "error", Message: "保存失败：" + saveErr.Error()})
		return
	}
	send(outlineStreamEvent{Type: "done", Outline: outline, Storylines: storylines})
}

// parseStreamStorylines 解析标记之后的 JSON 数组，容忍代码块包裹。
func parseStreamStorylines(raw string) []generatedStoryline {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	raw = strings.TrimSpace(raw)
	start := strings.Index(raw, "[")
	end := strings.LastIndex(raw, "]")
	if start < 0 || end <= start {
		return nil
	}
	var items []generatedStoryline
	if err := json.Unmarshal([]byte(raw[start:end+1]), &items); err != nil {
		return nil
	}
	return items
}

// outlineTitleFromContent 从 Markdown 首个标题提取大纲标题。
func outlineTitleFromContent(content string) string {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			if title := strings.TrimSpace(strings.TrimLeft(line, "#")); title != "" {
				return title
			}
		}
	}
	return "全书总纲"
}

func outlineGenerateHandler(w http.ResponseWriter, r *http.Request) {
	bookID := strings.TrimSpace(chi.URLParam(r, "bookId"))
	var req outlineGenerateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Fail(w, http.StatusBadRequest, "请求参数解析失败")
		return
	}
	if bookID == "" || req.Model == "" || req.APIKey == "" || strings.TrimSpace(req.BaseURL) == "" {
		response.Fail(w, http.StatusBadRequest, "缺少 bookId、model、apiKey 或 baseUrl")
		return
	}

	book, err := db.GetBook(bookID)
	if err != nil || book == nil {
		response.Fail(w, http.StatusNotFound, "未找到指定书籍")
		return
	}

	client := llm.NewClient(config.ResolveRequest(req.Model, req.BaseURL), req.APIKey, "", 0.7)
	result, err := client.Execute(r.Context(), []llm.Message{
		{Role: "system", Content: outlineGenerateSystemPrompt},
		{Role: "user", Content: buildOutlineGeneratePrompt(book, bookID, req.Prompt)},
	})
	if err != nil {
		response.Fail(w, http.StatusBadGateway, "AI 生成失败："+err.Error())
		return
	}
	if result == nil || result.Message == nil {
		response.Fail(w, http.StatusBadGateway, "AI 未返回内容")
		return
	}

	plan, ok := parseGeneratedPlan(result.Message.Content)
	if !ok {
		response.Fail(w, http.StatusBadGateway, "AI 返回内容无法解析为大纲")
		return
	}

	outline, storylines, err := saveGeneratedPlan(bookID, plan)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, "保存失败："+err.Error())
		return
	}
	response.Success(w, map[string]any{
		"outline":    outline,
		"storylines": storylines,
	}, "大纲与主线已生成")
}

// buildOutlineGeneratePrompt 汇总书籍信息、背景设定与已有角色。
func buildOutlineGeneratePrompt(book *db.Book, bookID, extra string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "书籍标题：%s\n", book.Title)
	if desc := strings.TrimSpace(book.Description); desc != "" {
		fmt.Fprintf(&sb, "书籍简介：%s\n", desc)
	}

	if bg, err := db.GetBookBackground(bookID); err == nil && bg != nil {
		entries := []struct{ label, value string }{
			{"题材", bg.Genre},
			{"主题", bg.Theme},
			{"时代", bg.Era},
			{"世界观", bg.Worldview},
			{"设定", bg.Setting},
			{"基调", bg.Tone},
			{"梗概", bg.Synopsis},
		}
		var lines []string
		for _, e := range entries {
			if v := strings.TrimSpace(e.value); v != "" {
				lines = append(lines, "- "+e.label+"："+clipRunes(v, 600))
			}
		}
		if len(lines) > 0 {
			sb.WriteString("\n## 作品设定\n")
			sb.WriteString(strings.Join(lines, "\n"))
			sb.WriteString("\n")
		}
	}

	if characters, err := db.ListStoryCharacters(bookID); err == nil && len(characters) > 0 {
		sb.WriteString("\n## 已有角色\n")
		shown := 0
		for i := range characters {
			c := &characters[i]
			if c.Importance == db.CharacterImportanceBit || strings.TrimSpace(c.Name) == "" {
				continue
			}
			shown++
			if shown > 20 {
				break
			}
			line := "- " + c.Name
			if profile := strings.TrimSpace(c.Profile); profile != "" {
				line += "：" + clipRunes(profile, 150)
			}
			sb.WriteString(line + "\n")
		}
	}

	if extra = strings.TrimSpace(extra); extra != "" {
		sb.WriteString("\n## 用户要求\n" + extra + "\n")
	}
	sb.WriteString("\n请输出大纲与主线 JSON。")
	return sb.String()
}

// parseGeneratedPlan 从模型输出中截取 JSON 对象并解析。
func parseGeneratedPlan(content string) (generatedPlan, bool) {
	var plan generatedPlan
	start := strings.Index(content, "{")
	end := strings.LastIndex(content, "}")
	if start < 0 || end <= start {
		return plan, false
	}
	if err := json.Unmarshal([]byte(content[start:end+1]), &plan); err != nil {
		return plan, false
	}
	if strings.TrimSpace(plan.Outline.Title) == "" && strings.TrimSpace(plan.Outline.Content) == "" {
		return plan, false
	}
	return plan, true
}

// saveGeneratedPlan 写入大纲与主线：总纲复用已有的 book 级大纲，
// 主线按标题去重，避免重复生成产生大量重复数据。
func saveGeneratedPlan(bookID string, plan generatedPlan) (*db.Outline, []db.Storyline, error) {
	outlines, err := db.ListOutlines(bookID)
	if err != nil {
		return nil, nil, err
	}
	title := strings.TrimSpace(plan.Outline.Title)
	if title == "" {
		title = "全书总纲"
	}

	var existing *db.Outline
	for i := range outlines {
		if outlines[i].Level == "book" {
			existing = &outlines[i]
			break
		}
	}

	var saved *db.Outline
	content := plan.Outline.Content
	if existing != nil {
		// 模型只给了标题时保留原有内容，避免把已生成的大纲清空。
		if strings.TrimSpace(content) == "" {
			content = existing.Content
		}
		saved, err = db.UpdateOutline(existing.ID, map[string]any{
			"title":   title,
			"content": content,
		})
	} else {
		saved, err = db.CreateOutline(&db.Outline{
			BookID:    bookID,
			Level:     "book",
			Title:     title,
			Content:   content,
			SortOrder: int64(len(outlines)),
			Status:    "planned",
		})
	}
	if err != nil {
		return nil, nil, err
	}

	existingLines, err := db.ListStorylines(bookID)
	if err != nil {
		return nil, nil, err
	}
	seen := make(map[string]bool, len(existingLines))
	for _, s := range existingLines {
		seen[s.Title] = true
	}

	created := make([]db.Storyline, 0, len(plan.Storylines))
	for i, item := range plan.Storylines {
		name := strings.TrimSpace(item.Title)
		if name == "" || seen[name] {
			continue
		}
		typ := strings.TrimSpace(item.Type)
		if typ == "" {
			typ = "main"
		}
		priority := item.Priority
		if priority == 0 {
			if typ == "main" {
				priority = 100
			} else {
				priority = 50
			}
		}
		storyline, err := db.CreateStoryline(&db.Storyline{
			BookID:      bookID,
			Title:       name,
			Type:        typ,
			Description: item.Description,
			Goal:        item.Goal,
			Priority:    priority,
			SortOrder:   int64(len(existingLines) + i),
		})
		if err != nil || storyline == nil {
			continue
		}
		seen[name] = true
		created = append(created, *storyline)
	}
	return saved, created, nil
}

// clipRunes 按字符截断，避免把多字节字符截坏。
func clipRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}
