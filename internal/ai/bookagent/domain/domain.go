package domain

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// OutlineChapter 是从 Architect 章纲解析出的单个章节。
// Order 是本章在全书中的绝对序号（1 起），续写时由 Architect 从「已有章节数 + 1」
// 开始编号，保证章节号与章纲一一对齐。
type OutlineChapter struct {
	Order             int64
	Title             string
	Summary           string
	Characters        []string
	Slots             []string
	Location          string
	NarrativeTime     string
	Foreshadow        string
	ResolveForeshadow string
}

// WritingConstraints 是用户需求中显式给出的篇幅要求。
type WritingConstraints struct {
	Chapters        int
	WordsPerChapter int
}

func (c WritingConstraints) Empty() bool {
	return c.Chapters == 0 && c.WordsPerChapter == 0
}

// text 渲染为提示词片段。
func (c WritingConstraints) Text() string {
	var sb strings.Builder
	if c.Chapters > 0 {
		fmt.Fprintf(&sb, "- 全书共 %d 章\n", c.Chapters)
	}
	if c.WordsPerChapter > 0 {
		fmt.Fprintf(&sb, "- 每章约 %d 字（允许 ±15%%）\n", c.WordsPerChapter)
	}
	return strings.TrimSpace(sb.String())
}

// BookBrief 是 Planner 拆解用户需求后的结构化任务书。
// Intent 区分任务类型：write 表示新建/续写章节，edit 表示修改已有章节。
type BookBrief struct {
	Intent string `json:"intent"`
	// WorkType 是作品/任务类型：novel（长篇）、short（短篇）、article（文章）、
	// script（剧本）、polish（润色）、edit（修改）、outline（只要架构大纲）。
	WorkType string `json:"workType"`
	// Pipeline 是 Planner 编排的节点执行顺序，取值只能是
	// architect / writer / guard 的子集，有写作步骤时以 guard 结尾。
	Pipeline []string `json:"pipeline"`
	// 修改类任务（intent=edit）的目标章节与修改要求。
	TargetChapterID    string `json:"targetChapterId"`
	TargetChapterTitle string `json:"targetChapterTitle"`
	EditInstruction    string `json:"editInstruction"`

	Genre string `json:"genre"`
	// Style 只记录用户明确要求的文风；整体结构、视角等创作设定
	// 由 Architect 决定，不在任务书里。
	Style           string   `json:"style"`
	Chapters        int      `json:"chapters"`
	WordsPerChapter int      `json:"wordsPerChapter"`
	Constraints     []string `json:"constraints"`
	Tasks           []string `json:"tasks"`
}

func ParseBookBrief(content string) (*BookBrief, bool) {
	raw := ExtractJSONObject(content)
	if raw == "" {
		return nil, false
	}
	var brief BookBrief
	if err := json.Unmarshal([]byte(raw), &brief); err != nil {
		return nil, false
	}
	return &brief, true
}

var (
	// 兼容 Markdown 标题、加粗、列表前缀与无 # 的纯文本章节行，
	// 例如 "### 第一章: 开端"、"**第1章 开端**"、"- 第2章、冲突"。
	bookAgentChapterHeadingRe = regexp.MustCompile(`^\s*(?:[-*+]\s*)?(?:#{1,6}\s*)?(?:\*\*)?\s*第\s*[0-9一二三四五六七八九十百千零两]+\s*[章回节]\s*(?:[：:、.．]\s*)?(?:\*\*)?\s*(.*)$`)
	bookAgentSummaryRe        = regexp.MustCompile(`^\s*[-*+]?\s*(?:\*\*)?\s*(?:概要|简介|内容)\s*(?:\*\*)?\s*[：:、]?\s*(.*)$`)
)

// ChapterHeadingRe 匹配大纲中的章节标题。
var ChapterHeadingRe = bookAgentChapterHeadingRe

// ParseOutlineChapters 从大纲文本中提取章节标题与概要。
func ParseOutlineChapters(outline string) []OutlineChapter {
	var chapters []OutlineChapter
	for _, line := range strings.Split(outline, "\n") {
		if m := bookAgentChapterHeadingRe.FindStringSubmatch(line); m != nil {
			title := strings.TrimSpace(m[1])
			title = strings.TrimSpace(strings.TrimSuffix(title, "**"))
			chapters = append(chapters, OutlineChapter{Title: title})
			continue
		}
		if len(chapters) > 0 {
			if m := bookAgentSummaryRe.FindStringSubmatch(line); m != nil {
				summary := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(m[1]), "**"))
				chapters[len(chapters)-1].Summary = summary
			}
		}
	}
	return chapters
}

// ArchitectCharacter 是 Architect 输出的角色基础档案。
type ArchitectCharacter struct {
	Name       string `json:"name" jsonschema:"description=角色姓名；同名视为同一角色，不得与已有角色重名"`
	Importance string `json:"importance" jsonschema:"description=重要度：main 主要 / support 次要 / bit 龙套"`
	Profile    string `json:"profile" jsonschema:"description=性格、外貌、背景、目标"`
}

// ArchitectChapter 是 Architect 输出的章纲（含功能槽位）。
type ArchitectChapter struct {
	Order             int64    `json:"order" jsonschema:"description=全书绝对章节序号，必须等于系统「本次规划范围」给出的序号"`
	Title             string   `json:"title" jsonschema:"description=章节标题"`
	Summary           string   `json:"summary" jsonschema:"description=本章核心事件，2-3 句"`
	Characters        []string `json:"characters" jsonschema:"description=本章出场主要角色的姓名，必须存在于人物档案或已有角色中"`
	Slots             []string `json:"slots" jsonschema:"description=功能槽位，例如「需要一个犯错被杀的配角」；临时配角不要直接起名"`
	Location          string   `json:"location" jsonschema:"description=主要地点"`
	NarrativeTime     string   `json:"narrativeTime" jsonschema:"description=本章叙事时间点，例如「第三天黄昏」"`
	Foreshadow        string   `json:"foreshadow" jsonschema:"description=本章埋下的伏笔，没有则留空"`
	ResolveForeshadow string   `json:"resolveForeshadow" jsonschema:"description=本章回收的伏笔，没有则留空"`
}

// ArchitectVolume 是 Architect 输出的卷纲（总纲之下、章纲之上的一层）。
type ArchitectVolume struct {
	Title   string `json:"title" jsonschema:"description=卷名，例如「第一卷 风起」"`
	Content string `json:"content" jsonschema:"description=本卷主线、关键转折与收束点"`
}

// ArchitectPlan 是 Architect 的结构化规划结果。
// 其中 Structure / Style / POV / CoreConflict / Themes 是创作设定，
// 由 Architect 决定（Planner 不越权决定），并写入本次任务的公共记忆。
type ArchitectPlan struct {
	Core         string               `json:"core" jsonschema:"description=一句话核心"`
	Synopsis     string               `json:"synopsis" jsonschema:"description=200-300 字全书梗概"`
	Structure    string               `json:"structure" jsonschema:"description=整体结构，如三幕式/起承转合"`
	Style        string               `json:"style" jsonschema:"description=文风要求；剧本需注明剧本格式"`
	POV          string               `json:"pov" jsonschema:"description=叙事视角"`
	CoreConflict string               `json:"coreConflict" jsonschema:"description=核心冲突"`
	Themes       []string             `json:"themes" jsonschema:"description=主题列表"`
	Volumes      []ArchitectVolume    `json:"volumes" jsonschema:"description=总纲之下的全部卷纲，一次给全"`
	Characters   []ArchitectCharacter `json:"characters" jsonschema:"description=人物档案；主要角色必须给出 name 与 profile"`
	Chapters     []ArchitectChapter   `json:"chapters" jsonschema:"description=本轮只放当前要写的那一章"`
}

// CastMember 是本章被激活的角色 Agent。
type CastMember struct {
	Name        string
	CharacterID string
	Importance  string
}

// BitPlayerProfile 是轻量配角档案生成器的输出。
type BitPlayerProfile struct {
	Name         string `json:"name"`
	Personality  string `json:"personality"`
	FatalMistake string `json:"fatalMistake"`
	Death        string `json:"death"`
	Appearance   string `json:"appearance"`
}

// ──────────────────── 解析 ────────────────────

// ExtractJSONObject 从可能包含 Markdown 的模型输出中截取第一个完整 JSON 对象。
func ExtractJSONObject(s string) string {
	start := strings.Index(s, "{")
	if start < 0 {
		return ""
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(s); i++ {
		ch := s[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case ch == '\\':
				escaped = true
			case ch == '"':
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[start : i+1]
			}
		}
	}
	return ""
}

// ParseArchitectPlan 优先解析 Architect 的结构化 JSON，失败时回退到
// 既有的 Markdown 章节目录解析。
func ParseArchitectPlan(content string) (ArchitectPlan, []OutlineChapter) {
	var plan ArchitectPlan
	if raw := ExtractJSONObject(content); raw != "" {
		_ = json.Unmarshal([]byte(raw), &plan)
	}
	chapters := make([]OutlineChapter, 0, len(plan.Chapters))
	for _, c := range plan.Chapters {
		title := strings.TrimSpace(c.Title)
		if title == "" {
			continue
		}
		chapters = append(chapters, OutlineChapter{
			Order:             c.Order,
			Title:             title,
			Summary:           strings.TrimSpace(c.Summary),
			Characters:        TrimList(c.Characters),
			Slots:             TrimList(c.Slots),
			Location:          strings.TrimSpace(c.Location),
			NarrativeTime:     strings.TrimSpace(c.NarrativeTime),
			Foreshadow:        strings.TrimSpace(c.Foreshadow),
			ResolveForeshadow: strings.TrimSpace(c.ResolveForeshadow),
		})
	}
	if len(chapters) == 0 {
		chapters = ParseOutlineChapters(content)
	}
	return plan, chapters
}

func ParseBitPlayer(content string) (BitPlayerProfile, bool) {
	var p BitPlayerProfile
	raw := ExtractJSONObject(content)
	if raw == "" || json.Unmarshal([]byte(raw), &p) != nil || strings.TrimSpace(p.Name) == "" {
		return p, false
	}
	return p, true
}

func TrimList(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s := strings.TrimSpace(item); s != "" {
			out = append(out, s)
		}
	}
	return out
}
func SplitLocations(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	return strings.FieldsFunc(raw, func(r rune) bool {
		switch r {
		case '、', ',', '，', '/', ';', '；':
			return true
		}
		return false
	})
}
