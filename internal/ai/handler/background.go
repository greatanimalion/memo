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

// AI 背景生成：根据书籍简介、已有大纲/角色/设定，生成一套完整的小说背景，
// 返回给前端填充表单，由用户确认后保存。

type backgroundGenerateRequest struct {
	Prompt  string `json:"prompt"`
	Model   string `json:"model"`
	BaseURL string `json:"baseUrl"`
	APIKey  string `json:"apiKey"`
}

type generatedBackground struct {
	Genre     string `json:"genre"`
	Theme     string `json:"theme"`
	Era       string `json:"era"`
	Worldview string `json:"worldview"`
	Setting   string `json:"setting"`
	Tone      string `json:"tone"`
	Synopsis  string `json:"synopsis"`
}

const backgroundGenerateSystemPrompt = `你是一名小说设定策划。请根据书籍信息生成一套完整、自洽的小说背景设定。

只输出一个 JSON 对象，不要输出额外解释。格式：
{
  "genre": "题材，如玄幻、都市、悬疑",
  "theme": "主题，如成长与救赎",
  "era": "时代背景",
  "worldview": "世界观：世界规则、势力、能力体系等",
  "setting": "具体设定：地理、组织、关键地点等",
  "tone": "叙事基调",
  "synopsis": "故事梗概：核心冲突与主要走向"
}

要求：
1. 所有字段使用简体中文，内容具体，避免空泛。
2. 严格遵守书籍简介、已有大纲、角色与现存设定，不得与之矛盾。
3. 若已有设定，优先补全与细化，而不是完全重写。`

func backgroundGenerateHandler(w http.ResponseWriter, r *http.Request) {
	bookID := strings.TrimSpace(chi.URLParam(r, "bookId"))
	var req backgroundGenerateRequest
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
		{Role: "system", Content: backgroundGenerateSystemPrompt},
		{Role: "user", Content: buildBackgroundGeneratePrompt(book, bookID, req.Prompt)},
	})
	if err != nil {
		response.Fail(w, http.StatusBadGateway, "AI 生成失败："+err.Error())
		return
	}
	if result == nil || result.Message == nil {
		response.Fail(w, http.StatusBadGateway, "AI 未返回内容")
		return
	}

	bg, ok := parseGeneratedBackground(result.Message.Content)
	if !ok {
		response.Fail(w, http.StatusBadGateway, "AI 返回内容无法解析为背景设定")
		return
	}
	response.Success(w, bg, "背景设定已生成")
}

// buildBackgroundGeneratePrompt 汇总书籍信息、已有设定、大纲与角色。
func buildBackgroundGeneratePrompt(book *db.Book, bookID, extra string) string {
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
			sb.WriteString("\n## 现有设定（需在此基础上升级完善）\n")
			sb.WriteString(strings.Join(lines, "\n"))
			sb.WriteString("\n")
		}
	}

	if outlines, err := db.ListOutlines(bookID); err == nil && len(outlines) > 0 {
		sb.WriteString("\n## 已有大纲\n")
		for i := range outlines {
			o := &outlines[i]
			if o.Level != "book" && strings.TrimSpace(o.Title) == "" {
				continue
			}
			if title := strings.TrimSpace(o.Title); title != "" {
				sb.WriteString("- " + title + "\n")
			}
			if content := strings.TrimSpace(o.Content); content != "" {
				sb.WriteString("  " + clipRunes(strings.ReplaceAll(content, "\n", " "), 800) + "\n")
			}
			break
		}
	}

	if storylines, err := db.ListStorylines(bookID); err == nil && len(storylines) > 0 {
		sb.WriteString("\n## 主线 / 支线\n")
		shown := 0
		for i := range storylines {
			s := &storylines[i]
			if strings.TrimSpace(s.Title) == "" {
				continue
			}
			shown++
			if shown > 10 {
				break
			}
			line := "- " + s.Title
			if s.Description != "" {
				line += "：" + clipRunes(strings.TrimSpace(s.Description), 200)
			}
			sb.WriteString(line + "\n")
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
	sb.WriteString("\n请输出背景设定 JSON。")
	return sb.String()
}

// parseGeneratedBackground 从模型输出中截取 JSON 对象并解析。
func parseGeneratedBackground(content string) (generatedBackground, bool) {
	var bg generatedBackground
	start := strings.Index(content, "{")
	end := strings.LastIndex(content, "}")
	if start < 0 || end <= start {
		return bg, false
	}
	if err := json.Unmarshal([]byte(content[start:end+1]), &bg); err != nil {
		return bg, false
	}
	if strings.TrimSpace(bg.Genre) == "" &&
		strings.TrimSpace(bg.Theme) == "" &&
		strings.TrimSpace(bg.Era) == "" &&
		strings.TrimSpace(bg.Worldview) == "" &&
		strings.TrimSpace(bg.Setting) == "" &&
		strings.TrimSpace(bg.Tone) == "" &&
		strings.TrimSpace(bg.Synopsis) == "" {
		return bg, false
	}
	return bg, true
}
