package bookagent

//写书工具参数 schema、工具注册与执行绑定、工具类型标记（find/write/control）、预览文本和标题提取。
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
		Target string `json:"target" jsonschema:"description=目标 Agent 或 end,enum=planner,enum=architect,enum=writer,enum=guard,enum=end"`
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
		ChapterID string `json:"chapterId" jsonschema:"description=章节 ID；用户用章节名指定时，先调用 find_chapters 搜索标题确定 ID"`
		// 指针字段用于区分“未提供”与“提供空字符串”，保持原有的更新语义。
		Title   *string `json:"title,omitempty" jsonschema:"description=新标题"`
		Content *string `json:"content,omitempty" jsonschema:"description=新正文（Markdown）"`
	}
	findChaptersArgs struct {
		Title  string `json:"title" jsonschema:"description=章节标题关键词（模糊匹配）"`
		BookID string `json:"bookId,omitempty" jsonschema:"description=书籍 ID，省略时使用当前书籍"`
	}
	askUserArgs struct {
		Question string   `json:"question" jsonschema:"description=要向用户确认的问题"`
		Options  []string `json:"options" jsonschema:"description=候选项（2-4 个），由用户从中选择"`
	}
	saveBackgroundArgs struct {
		BookID    string `json:"bookId,omitempty" jsonschema:"description=书籍 ID，省略时使用当前书籍"`
		Genre     string `json:"genre,omitempty" jsonschema:"description=题材，例如：仙侠、科幻、悬疑"`
		Theme     string `json:"theme,omitempty" jsonschema:"description=主题，本书想表达的核心"`
		Era       string `json:"era,omitempty" jsonschema:"description=时代背景"`
		Worldview string `json:"worldview,omitempty" jsonschema:"description=世界观设定（力量体系、社会规则等）"`
		Setting   string `json:"setting,omitempty" jsonschema:"description=故事发生的主要地域与设定"`
		Tone      string `json:"tone,omitempty" jsonschema:"description=整体基调，例如：冷峻、热血、诙谐"`
		Synopsis  string `json:"synopsis,omitempty" jsonschema:"description=全书梗概"`
	}
	saveCharacterArgs struct {
		BookID      string `json:"bookId,omitempty" jsonschema:"description=书籍 ID，省略时使用当前书籍"`
		Name        string `json:"name" jsonschema:"description=角色姓名，同名视为同一角色"`
		Importance  string `json:"importance,omitempty" jsonschema:"description=重要度：main/support/bit"`
		Role        string `json:"role,omitempty" jsonschema:"description=角色定位，例如：主角、师父、反派"`
		Gender      string `json:"gender,omitempty" jsonschema:"description=性别"`
		Age         string `json:"age,omitempty" jsonschema:"description=年龄"`
		Appearance  string `json:"appearance,omitempty" jsonschema:"description=外貌"`
		Personality string `json:"personality,omitempty" jsonschema:"description=性格"`
		Background  string `json:"background,omitempty" jsonschema:"description=背景经历"`
		Goal        string `json:"goal,omitempty" jsonschema:"description=目标与动机"`
		Profile     string `json:"profile,omitempty" jsonschema:"description=人物简介"`
		Overwrite   bool   `json:"overwrite,omitempty" jsonschema:"description=是否覆盖已存在的字段；默认只补空字段"`
	}
	saveOutlineArgs struct {
		BookID    string `json:"bookId,omitempty" jsonschema:"description=书籍 ID，省略时使用当前书籍"`
		Level     string `json:"level,omitempty" jsonschema:"description=大纲层级：book（总纲）/volume（卷纲）/chapter（章纲）"`
		Title     string `json:"title" jsonschema:"description=大纲节点标题，同层级同标题视为同一条"`
		Content   string `json:"content,omitempty" jsonschema:"description=大纲正文（Markdown）"`
		SortOrder int64  `json:"sortOrder,omitempty" jsonschema:"description=排序序号，越小越靠前"`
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
		tools.Must(tools.NewTool[getChapterArgs]("get_chapter", "读取指定章节的完整正文；指定 chapterId，省略时读取当前处理/已定位的章节，否则返回最后一章",
			func(_ context.Context, args getChapterArgs) (string, error) {
				return r.toolGetChapter(args)
			})).SetType(tools.ToolTypeFind).SetPreview(previewBookChapter).SetPreviewTitle(bookChapterTitle),
		// 写章节的工具会读写 r.chapterID / lastDraft，必须串行执行。
		tools.Must(tools.NewTool[saveChapterArgs]("save_chapter", "新建章节并保存正文",
			func(_ context.Context, args saveChapterArgs) (string, error) {
				return r.toolSaveChapter(args)
			})).SetType(tools.ToolTypeWrite).SetExclusive(true).SetPreview(previewChapterOpResult),
		tools.Must(tools.NewTool[updateChapterArgs]("update_chapter", "更新已有章节的标题或正文；可用 chapterId，或用 chapterTitle 按章节名定位",
			func(_ context.Context, args updateChapterArgs) (string, error) {
				return r.toolUpdateChapter(args)
			})).SetType(tools.ToolTypeWrite).SetExclusive(true).SetPreview(previewChapterOpResult),
		tools.Must(tools.NewTool[findChaptersArgs]("find_chapters", "按章节标题在数据库里搜索章节，返回章节 ID、标题与序号；用户用章节名指代某一章时，先用它确定 chapterId",
			func(_ context.Context, args findChaptersArgs) (string, error) {
				return r.toolFindChapters(args)
			})).SetType(tools.ToolTypeFind).SetExclusive(true),
		tools.Must(tools.NewTool[askUserArgs]("ask_user", "信息不确定时向用户提问并给出候选项，由用户自行选择；调用后本轮暂停等待回答",
			func(_ context.Context, args askUserArgs) (string, error) {
				return r.toolAskUser(args)
			})).SetType(tools.ToolTypeControl).SetExclusive(true),
		// 设定类工具：Architect 用它们把背景 / 人物 / 大纲真正落库。
		tools.Must(tools.NewTool[saveBackgroundArgs]("save_book_background", "保存故事背景设定（题材、主题、时代、世界观、地域设定、基调、梗概），只覆盖显式给出的字段",
			func(_ context.Context, args saveBackgroundArgs) (string, error) {
				return r.toolSaveBookBackground(args)
			})).SetType(tools.ToolTypeWrite).SetExclusive(true),
		tools.Must(tools.NewTool[saveCharacterArgs]("save_character", "按姓名保存人物设定；已存在的角色默认只补空字段，overwrite=true 时整体覆盖",
			func(_ context.Context, args saveCharacterArgs) (string, error) {
				return r.toolSaveCharacter(args)
			})).SetType(tools.ToolTypeWrite).SetExclusive(true),
		tools.Must(tools.NewTool[saveOutlineArgs]("save_outline", "保存大纲节点（book 总纲 / volume 卷纲 / chapter 章纲）；同层级同标题视为同一条，存在则更新正文",
			func(_ context.Context, args saveOutlineArgs) (string, error) {
				return r.toolSaveOutline(args)
			})).SetType(tools.ToolTypeWrite).SetExclusive(true),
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
