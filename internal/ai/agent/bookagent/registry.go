package bookagent

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"memo/internal/ai/tools"
)

// 写书工具：Input 结构体仅用于反射生成参数 schema，执行时由 tools.NewTool
// 解析参数后交给 bookAgentRun 上带运行态的方法。
type (
	routeArgs struct {
		Target string `json:"target" jsonschema:"description=目标 Agent 或 end,enum=orchestrator,enum=planner,enum=architect,enum=character,enum=writer,enum=guard,enum=end"`
	}
	getBookInfoArgs struct {
		BookID string `json:"bookId,omitempty" jsonschema:"description=书籍 ID，省略时使用当前书籍"`
	}
	getChapterArgs struct {
		ChapterID string `json:"chapterId,omitempty" jsonschema:"description=章节 ID"`
		BookID    string `json:"bookId,omitempty" jsonschema:"description=书籍 ID，省略时使用当前书籍"`
	}
	saveChapterArgs struct {
		BookID  string `json:"bookId" jsonschema:"description=书籍 ID"`
		Title   string `json:"title" jsonschema:"description=章节标题"`
		Content string `json:"content" jsonschema:"description=章节正文（Markdown）"`
		Order   int64  `json:"order,omitempty" jsonschema:"description=章节序号"`
	}
	updateChapterArgs struct {
		ChapterID string `json:"chapterId" jsonschema:"description=章节 ID"`
		// 指针字段用于区分“未提供”与“提供空字符串”，保持原有的更新语义。
		Title   *string `json:"title,omitempty" jsonschema:"description=新标题"`
		Content *string `json:"content,omitempty" jsonschema:"description=新正文（Markdown）"`
	}
	getCharactersArgs struct {
		Importance string `json:"importance,omitempty" jsonschema:"description=可选，按重要度过滤：main/support/bit"`
	}
	updateCharacterArgs struct {
		Name        string `json:"name" jsonschema:"description=角色名，必须是已存在的角色"`
		Importance  string `json:"importance,omitempty" jsonschema:"description=重要度：main/support/bit"`
		Status      string `json:"status,omitempty" jsonschema:"description=当前状态，如重伤、失踪、立场转变"`
		Role        string `json:"role,omitempty" jsonschema:"description=角色定位"`
		Age         string `json:"age,omitempty" jsonschema:"description=年龄"`
		Appearance  string `json:"appearance,omitempty" jsonschema:"description=外貌"`
		Personality string `json:"personality,omitempty" jsonschema:"description=性格"`
		Background  string `json:"background,omitempty" jsonschema:"description=背景"`
		Goal        string `json:"goal,omitempty" jsonschema:"description=目标"`
		Profile     string `json:"profile,omitempty" jsonschema:"description=简介"`
	}
)

// newBookToolRegistry 构建绑定到某次写书运行的注册表。r 为 nil 时只用于
// 读取工具声明（执行函数不会被调用）。
func newBookToolRegistry(r *bookAgentRun) *tools.Registry {
	return tools.New(
		tools.Must(tools.NewTool[routeArgs]("route", "切换流程到下一个 Agent。一次只调用一个 route。",
			func(_ context.Context, args routeArgs) (string, error) {
				return r.toolRoute(args)
			})).SetType(tools.ToolTypeControl),
		tools.Must(tools.NewTool[getBookInfoArgs]("get_book_info", "获取书籍信息与已保存章节列表（不含正文）",
			func(_ context.Context, args getBookInfoArgs) (string, error) {
				return r.toolGetBookInfo(args)
			})).SetType(tools.ToolTypeFind).SetPreview(previewBookInfo).SetPreviewTitle(bookInfoTitle),
		tools.Must(tools.NewTool[getChapterArgs]("get_chapter", "读取指定章节的完整正文；省略 chapterId 时返回当前书籍最后一章",
			func(_ context.Context, args getChapterArgs) (string, error) {
				return r.toolGetChapter(args)
			})).SetType(tools.ToolTypeFind).SetPreview(previewBookChapter).SetPreviewTitle(bookChapterTitle),
		// 写章节的工具会读写 r.chapterID / lastDraft，必须串行执行。
		tools.Must(tools.NewTool[saveChapterArgs]("save_chapter", "新建章节并保存正文",
			func(_ context.Context, args saveChapterArgs) (string, error) {
				return r.toolSaveChapter(args)
			})).SetType(tools.ToolTypeWrite).SetExclusive(true).SetPreview(previewChapterOpResult),
		tools.Must(tools.NewTool[updateChapterArgs]("update_chapter", "更新已有章节的标题或正文",
			func(_ context.Context, args updateChapterArgs) (string, error) {
				return r.toolUpdateChapter(args)
			})).SetType(tools.ToolTypeWrite).SetExclusive(true).SetPreview(previewChapterOpResult),
		tools.Must(tools.NewTool[getCharactersArgs]("get_characters", "获取本书全部人物信息（已省略头像、图片、内部 ID 等无用字段）",
			func(_ context.Context, args getCharactersArgs) (string, error) {
				return r.toolGetCharacters(args)
			})).SetType(tools.ToolTypeFind),
		tools.Must(tools.NewTool[updateCharacterArgs]("update_character", "更新已有角色的档案（只填写本章发生变化的字段）",
			func(_ context.Context, args updateCharacterArgs) (string, error) {
				return r.toolUpdateCharacter(args)
			})).SetType(tools.ToolTypeWrite).SetExclusive(true),
	)
}

// previewChapterOpIDRe 匹配保存/更新结果末尾的 " (id: xxx)"，前端预览时移除。
var previewChapterOpIDRe = regexp.MustCompile(` \(id: [^)]+\)`)

// bookInfoTitle 从 get_book_info 的 JSON 结果中提取书名。
func bookInfoTitle(result string) string {
	var payload bookInfoPayload
	if err := json.Unmarshal([]byte(result), &payload); err != nil {
		return ""
	}
	return strings.TrimSpace(payload.Title)
}

// previewBookInfo 只向前端展示书名，避免把章节列表等大段信息塞进工具节点。
// 模型仍会拿到完整工具结果，不影响后续写作。
func previewBookInfo(result string) string {
	title := bookInfoTitle(result)
	if title == "" {
		return result
	}
	return fmt.Sprintf("《%s》", title)
}

// bookChapterTitle 从 get_chapter 的 "# 标题\n\n正文" 结果中提取章节名称。
func bookChapterTitle(result string) string {
	if !strings.HasPrefix(result, "# ") {
		return ""
	}
	rest := strings.TrimPrefix(result, "# ")
	title, _, _ := strings.Cut(rest, "\n")
	return strings.TrimSpace(title)
}

// previewBookChapter 只向前端展示章节名称，不返回正文内容。
// 模型仍会拿到完整章节正文。
func previewBookChapter(result string) string {
	if title := bookChapterTitle(result); title != "" {
		return title
	}
	return result
}

// previewChapterOpResult 去掉保存/更新成功结果里的内部 id。
func previewChapterOpResult(result string) string {
	return previewChapterOpIDRe.ReplaceAllString(result, "")
}

// ──────────────────── 旧实现（保留备查，不再使用） ────────────────────
//
// 旧实现用 tools.DefineMap 接收 map[string]any 参数，执行时再在
// bookAgentRun 的方法里做类型断言；现改为 tools.NewTool 直接解析到
// 下面的 Input 结构体，原写法保留如下：
//
// func newBookToolRegistry(r *bookAgentRun) *tools.Registry {
// 	return tools.New(
// 		tools.DefineMap[routeArgs]("route", "切换流程到下一个 Agent。一次只调用一个 route。", tools.Meta{},
// 			func(_ context.Context, args map[string]any) (string, error) {
// 				return r.toolRoute(args)
// 			}),
// 		tools.DefineMap[getBookInfoArgs]("get_book_info", "获取书籍信息与已保存章节列表（不含正文）", tools.Meta{},
// 			func(_ context.Context, args map[string]any) (string, error) {
// 				return r.toolGetBookInfo(args)
// 			}),
// 		tools.DefineMap[getChapterArgs]("get_chapter", "读取指定章节的完整正文；省略 chapterId 时返回当前书籍最后一章", tools.Meta{},
// 			func(_ context.Context, args map[string]any) (string, error) {
// 				return r.toolGetChapter(args)
// 			}),
// 		// 写章节的工具会读写 r.chapterID / lastDraft，必须串行执行。
// 		tools.DefineMap[saveChapterArgs]("save_chapter", "新建章节并保存正文", tools.Meta{Exclusive: true},
// 			func(_ context.Context, args map[string]any) (string, error) {
// 				return r.toolSaveChapter(args)
// 			}),
// 		tools.DefineMap[updateChapterArgs]("update_chapter", "更新已有章节的标题或正文", tools.Meta{Exclusive: true},
// 			func(_ context.Context, args map[string]any) (string, error) {
// 				return r.toolUpdateChapter(args)
// 			}),
// 	)
// }
