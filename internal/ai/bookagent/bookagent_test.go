package bookagent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"memo/internal/ai/bookagent/domain"
	"memo/internal/ai/bookagent/node"
	"memo/internal/ai/bookagent/node/writer"
	"memo/internal/ai/bookagent/prompts"
	"memo/internal/ai/llm"
	"memo/internal/ai/tools"
	"memo/internal/db"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "memo-agent-test-")
	if err != nil {
		panic(err)
	}
	if err := os.Setenv("MEMORY_DATA_DIR", filepath.ToSlash(dir)); err != nil {
		panic(err)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

type recordingEmitter struct {
	events []string
}

func (r *recordingEmitter) Write(event, data string) {
	r.events = append(r.events, "event: "+event+"\ndata: "+data+"\n\n")
}

func (r *recordingEmitter) String() string { return strings.Join(r.events, "") }

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func stubTransport(t *testing.T, fn roundTripFunc) {
	t.Helper()
	stubTransportWithPlanner(t,
		`{"genre":"小说","chapters":3,"wordsPerChapter":1000,"constraints":["每章约 1000 字"]}`+
			dsmlInvoke("route", map[string]any{"target": "architect"}), fn)
}

func stubTransportWithPlanner(t *testing.T, plannerContent string, fn roundTripFunc) {
	t.Helper()
	orig := http.DefaultTransport
	// 统一应答 Planner：用例只关注各自节点行为，不必重复编写需求拆解脚本。
	http.DefaultTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Body != nil {
			body, err := io.ReadAll(req.Body)
			if err == nil {
				req.Body = io.NopCloser(strings.NewReader(string(body)))
				if strings.Contains(string(body), "需求拆解与流程编排 Agent") {
					return sseResponse(sseDelta(plannerContent) + "data: [DONE]\n\n"), nil
				}
			}
		}
		return fn(req)
	})
	t.Cleanup(func() { http.DefaultTransport = orig })
}

func sseResponse(body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

type sentRequest struct {
	Model       string        `json:"model"`
	Messages    []llm.Message `json:"messages"`
	Stream      bool          `json:"stream"`
	Temperature float64       `json:"temperature"`
	Tools       []llm.Tool    `json:"tools"`
}

func decodeSent(t *testing.T, raw []byte) sentRequest {
	t.Helper()
	var sent sentRequest
	if err := json.Unmarshal(raw, &sent); err != nil {
		t.Fatalf("decode model request: %v (%s)", err, raw)
	}
	return sent
}

// bookAgentRole 依据首条 system 提示词识别请求来自哪个节点。
func bookAgentRole(sent sentRequest) string {
	if len(sent.Messages) == 0 {
		return ""
	}
	first := sent.Messages[0].Content
	switch {
	case strings.Contains(first, "需求拆解与流程编排 Agent"):
		return "planner"
	case strings.Contains(first, "总纲规划 Agent"):
		return "architect"
	case strings.Contains(first, "写作 Agent（Writer）"):
		return "writer"
	case strings.Contains(first, "连续性守卫"):
		return "guard"
	}
	return ""
}

func sseDelta(content string) string {
	payload := map[string]any{
		"choices": []any{map[string]any{
			"delta": map[string]any{"content": content},
		}},
	}
	raw, _ := json.Marshal(payload)
	return "data: " + string(raw) + "\n\n"
}

// TestBookToolPreviews 验证写书工具下发给前端的结果已加工：可读、无内部 id。
func TestBookToolPreviews(t *testing.T) {
	bookInfo := `{
  "title": "恐怖",
  "description": "",
  "tags": [],
  "chapterCount": 3,
  "volumeCount": 0,
  "chapters": [
    {"id": "80232b19b4a7faee962cf05f489ebf29", "title": "镜子", "wordCount": 1210, "order": 1},
    {"id": "4aa11c7bab2bb11ed2bd29e1212906c8", "title": "对视", "wordCount": 1030, "order": 2}
  ]
}`
	got := previewBookInfo(bookInfo)
	if got != "《恐怖》" {
		t.Fatalf("book info preview = %q, want only book title", got)
	}

	chapter := previewBookChapter("# 镜子\n\n他在镜子里看到了自己身后的影子。")
	if chapter != "镜子" {
		t.Fatalf("chapter preview = %q, want only chapter title", chapter)
	}
	// 正文不进入前端预览。
	long := previewBookChapter("# 长章\n\n" + strings.Repeat("正", 80))
	if long != "长章" {
		t.Fatalf("long chapter preview = %q, want only chapter title", long)
	}

	if got = previewChapterOpResult("章节保存成功: 镜子 (id: abc123)"); got != "章节保存成功: 镜子" {
		t.Fatalf("operation preview = %q", got)
	}
}

func dsmlInvoke(name string, params map[string]any) string {
	var sb strings.Builder
	sb.WriteString("<")
	sb.WriteString(bookAgentDSMLTag)
	sb.WriteString("tool_calls>\n")
	sb.WriteString("<")
	sb.WriteString(bookAgentDSMLTag)
	sb.WriteString(`invoke name="`)
	sb.WriteString(name)
	sb.WriteString(`">`)
	for k, v := range params {
		sb.WriteString("<")
		sb.WriteString(bookAgentDSMLTag)
		sb.WriteString(`parameter name="`)
		sb.WriteString(k)
		sb.WriteString(`">`)
		sb.WriteString(fmt.Sprint(v))
		sb.WriteString("</")
		sb.WriteString(bookAgentDSMLTag)
		sb.WriteString("parameter>")
	}
	sb.WriteString("</")
	sb.WriteString(bookAgentDSMLTag)
	sb.WriteString("invoke>\n")
	sb.WriteString("</")
	sb.WriteString(bookAgentDSMLTag)
	sb.WriteString("tool_calls>")
	return sb.String()
}

func TestRunBookAgentStreamsAndFinishes(t *testing.T) {
	book, err := db.CreateBook(&db.Book{ID: db.NewID(), Title: "Test Book"})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}

	// 单篇文章任务：Planner 拆解后交给 writer，writer 落库正文 → guard 通过
	// → 回到 planner 收尾。全程不经过 architect。
	calls := 0
	stubTransportWithPlanner(t,
		`{"intent":"write","workType":"article","pipeline":["writer","guard"],"chapters":1}`+
			dsmlInvoke("route", map[string]any{"target": "writer"}),
		func(*http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return sseResponse(sseDelta(strings.Repeat("这是一篇文章的正文。", 20)) + "data: [DONE]\n\n"), nil
			}
			return sseResponse(sseDelta("检查完毕，无矛盾。\n结论: 通过") + "data: [DONE]\n\n"), nil
		})

	em := &recordingEmitter{}
	RunBookAgent(context.Background(), BookAgentRequest{
		Prompt:    "写一篇文章",
		BookID:    book.ID,
		Model:     "deepseek-chat",
		BaseURL:   "https://test.local/v1",
		APIKey:    "test-key",
		RequestID: "req-book-agent",
	}, em)

	out := em.String()
	for _, want := range []string{
		"event: agent\ndata: {\"name\":\"planner\"}",
		"event: tool_call\ndata: {\"agent\":\"planner\",\"name\":\"route\",\"type\":\"control\"}",
		"event: done\ndata: [DONE]",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("stream missing %q:\n%s", want, out)
		}
	}

	records, err := db.GetBookAgentsByBookID(book.ID)
	if err != nil {
		t.Fatalf("list book agents: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 book agent record, got %d", len(records))
	}
	if records[0].Status != "done" {
		t.Fatalf("status = %q", records[0].Status)
	}
	if !strings.Contains(string(records[0].Messages), "planner") {
		t.Fatalf("messages not persisted: %s", records[0].Messages)
	}
}

// 节点上下文隔离：每个 Agent 的私有历史单独写入数据库，互不串联。
func TestAgentHistoryIsolatedPerAgent(t *testing.T) {
	book, err := db.CreateBook(&db.Book{ID: db.NewID(), Title: "历史隔离测试"})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}
	run := &bookAgentRun{bookID: book.ID}
	if err := run.appendAgentHistory(context.Background(), "planner",
		llm.Message{Role: "assistant", Content: "planner 的第一条输出"},
		llm.Message{Role: "tool", Content: "route ok", ToolCallID: "c1", Name: "route"},
	); err != nil {
		t.Fatalf("append planner history: %v", err)
	}
	if err := run.appendAgentHistory(context.Background(), "writer",
		llm.Message{Role: "assistant", Content: "writer 的第一条输出"},
	); err != nil {
		t.Fatalf("append writer history: %v", err)
	}

	plannerHistory, err := run.loadAgentHistory(context.Background(), "planner")
	if err != nil {
		t.Fatalf("load planner history: %v", err)
	}
	writerHistory, err := run.loadAgentHistory(context.Background(), "writer")
	if err != nil {
		t.Fatalf("load writer history: %v", err)
	}
	if len(plannerHistory) != 1 || !strings.Contains(plannerHistory[0].Content, "planner") {
		t.Fatalf("planner history = %+v", plannerHistory)
	}
	if len(writerHistory) != 1 || !strings.Contains(writerHistory[0].Content, "writer") {
		t.Fatalf("writer history = %+v", writerHistory)
	}
	// 工具消息不回放进上下文，避免出现“有 tool 无 tool_calls”的非法序列。
	for _, m := range plannerHistory {
		if m.Role == "tool" {
			t.Fatalf("tool message should not be replayed: %+v", plannerHistory)
		}
	}
}

// 下一个节点通过 Input.Previous 接收上一个节点的消息。
func TestPreviousSectionRendersReply(t *testing.T) {
	if got := node.PreviousSection(nil); got != "" {
		t.Fatalf("nil previous = %q", got)
	}
	got := node.PreviousSection(&node.Reply{From: "planner", Content: "任务书 JSON", Route: "architect"})
	for _, want := range []string{"上一节点（planner）", "任务书 JSON"} {
		if !strings.Contains(got, want) {
			t.Fatalf("previous section missing %q: %s", want, got)
		}
	}
}

func TestBookAgentRouteDoesNotReplayAckTurn(t *testing.T) {
	book, err := db.CreateBook(&db.Book{ID: db.NewID(), Title: "路由跳转测试"})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}

	// Planner 通过 route 把控制权交给 writer：writer / guard 各执行一次，
	// 不能再拿 route 的工具回执重跑同一个 Agent。
	calls := 0
	stubTransportWithPlanner(t,
		`{"intent":"write","workType":"article","pipeline":["writer","guard"],"chapters":1}`+
			dsmlInvoke("route", map[string]any{"target": "writer"}),
		func(*http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return sseResponse(sseDelta(strings.Repeat("路由跳转测试正文。", 20)) + "data: [DONE]\n\n"), nil
			}
			return sseResponse(sseDelta("检查完毕。\n结论: 通过") + "data: [DONE]\n\n"), nil
		})

	em := &recordingEmitter{}
	RunBookAgent(context.Background(), BookAgentRequest{
		Prompt: "写一篇文章", BookID: book.ID, Model: "deepseek-chat",
		BaseURL: "https://test.local/v1", APIKey: "test-key",
	}, em)

	// writer + guard 各一次（planner 由 stub 固定应答，不计入）。
	if calls != 2 {
		t.Fatalf("expected 2 model calls after route, got %d", calls)
	}
	if !strings.Contains(em.String(), "event: done\ndata: [DONE]") {
		t.Fatalf("stream missing done event:\n%s", em.String())
	}
}

func TestParseTextToolCalls(t *testing.T) {
	textCalls := parseTextToolCalls(`route({ "target": "writer" })`)
	if len(textCalls) != 1 || textCalls[0].Name != "route" || textCalls[0].Args["target"] != "writer" {
		t.Fatalf("text parse = %+v", textCalls)
	}
}

func TestBookAgentToolWhitelist(t *testing.T) {
	run := &bookAgentRun{}
	run.initAgents()
	if !run.toolAllowed("planner", "route") {
		t.Fatal("planner should be allowed route")
	}
	if run.toolAllowed("planner", "save_chapter") {
		t.Fatal("planner must not be allowed save_chapter")
	}
	if run.toolAllowed("architect", "save_chapter") {
		t.Fatal("architect must not be allowed save_chapter")
	}
	if run.toolAllowed("character", "get_chapter") {
		t.Fatal("character agent 已移除，不应再授权任何工具")
	}
	if !run.toolAllowed("writer", "save_chapter") {
		t.Fatal("writer should be allowed save_chapter")
	}
	if !run.toolAllowed("writer", "update_character") {
		t.Fatal("writer should be allowed update_character")
	}
	if run.toolAllowed("guard", "update_chapter") {
		t.Fatal("guard must not be allowed update_chapter")
	}
	if run.toolAllowed("unknown", "route") {
		t.Fatal("unknown role must not be allowed anything")
	}
}

func TestBookAgentToolTypes(t *testing.T) {
	reg := newBookToolRegistry(nil)
	cases := map[string]string{
		"route":          tools.ToolTypeControl,
		"get_book_info":  tools.ToolTypeFind,
		"get_chapter":    tools.ToolTypeFind,
		"save_chapter":   tools.ToolTypeWrite,
		"update_chapter": tools.ToolTypeWrite,
	}
	for name, want := range cases {
		if got := reg.Type(name); got != want {
			t.Errorf("tool %s type = %q, want %q", name, got, want)
		}
	}
}

func TestGuardVerdict(t *testing.T) {
	run := &bookAgentRun{}
	cases := map[string]string{
		"检查完毕。\n结论: 通过":   "通过",
		"发现问题。\n结论：不通过":   "不通过",
		"尚未读取数据。\n结论: 待检": "待检",
		"未通过项（如有）: 无":     "",
	}
	for content, want := range cases {
		if got := run.guardVerdict(content); got != want {
			t.Fatalf("verdict(%q) = %q, want %q", content, got, want)
		}
	}
}

func TestParseOutlineChapters(t *testing.T) {
	outline := "# 书名\n\n## 章节目录\n\n" +
		"### 第一章: 开端\n- 概要: 主角登场\n- 预计字数: 1000\n\n" +
		"### 第二章：冲突\n- 概要: 矛盾升级\n"
	chapters := domain.ParseOutlineChapters(outline)
	if len(chapters) != 2 {
		t.Fatalf("expected 2 chapters, got %d (%+v)", len(chapters), chapters)
	}
	if chapters[0].Title != "开端" || chapters[0].Summary != "主角登场" {
		t.Fatalf("chapter 0 = %+v", chapters[0])
	}
	if chapters[1].Title != "冲突" || chapters[1].Summary != "矛盾升级" {
		t.Fatalf("chapter 1 = %+v", chapters[1])
	}
}

func TestParseOutlineChaptersPlainFormats(t *testing.T) {
	outline := "第1章 开端\n概要：主角登场\n\n" +
		"**第2章、冲突**\n- 简介: 矛盾升级\n\n" +
		"### 第三章：结局\n- 内容：收束"
	chapters := domain.ParseOutlineChapters(outline)
	if len(chapters) != 3 {
		t.Fatalf("expected 3 chapters, got %d (%+v)", len(chapters), chapters)
	}
	wantTitles := []string{"开端", "冲突", "结局"}
	wantSummaries := []string{"主角登场", "矛盾升级", "收束"}
	for i := range chapters {
		if chapters[i].Title != wantTitles[i] || chapters[i].Summary != wantSummaries[i] {
			t.Fatalf("chapter %d = %+v, want title %q summary %q",
				i, chapters[i], wantTitles[i], wantSummaries[i])
		}
	}
}

func TestAfterGuardVerdicts(t *testing.T) {
	book, err := db.CreateBook(&db.Book{ID: db.NewID(), Title: "路由判定"})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}
	newRun := func() *bookAgentRun {
		r := &bookAgentRun{bookID: book.ID, currentPhase: "guard", chapterID: "ch-1"}
		r.board = &db.BookAgentState{
			BookID:   book.ID,
			Progress: json.RawMessage("[]"),
			Issues:   json.RawMessage("[]"),
		}
		r.outlineChapters = []domain.OutlineChapter{{Title: "第一章"}, {Title: "第二章"}}
		r.lastDraft = strings.Repeat("定稿正文内容。", 20)
		r.lastDraftCursor = 0
		return r
	}

	// 通过：定稿写回台账并推进章节游标后回到 planner 核对进度。
	r := newRun()
	r.lastVerdict = "通过"
	if got := r.afterGuard(); got != "planner" {
		t.Fatalf("通过 routed to %q, want planner", got)
	}
	if r.completedChapters != 1 {
		t.Fatalf("completedChapters = %d, want 1", r.completedChapters)
	}

	// 不通过：退回 writer 返工，且不推进游标。
	r = newRun()
	r.lastVerdict = "不通过"
	if got := r.afterGuard(); got != "writer" {
		t.Fatalf("不通过 routed to %q, want writer", got)
	}
	if !r.reworkPending || r.completedChapters != 0 {
		t.Fatalf("reworkPending=%v completedChapters=%d", r.reworkPending, r.completedChapters)
	}

	// 无结论标记：先重检一次。
	r = newRun()
	r.lastVerdict = ""
	if got := r.afterGuard(); got != "guard" {
		t.Fatalf("missing verdict routed to %q, want guard", got)
	}
}

func TestToolSaveChapterUpdatesCurrentInsteadOfDuplicating(t *testing.T) {
	book, err := db.CreateBook(&db.Book{ID: db.NewID(), Title: "保存章节测试"})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}
	run := &bookAgentRun{bookID: book.ID, chapterOffset: 4}
	if _, err := run.toolSaveChapter(saveChapterArgs{
		Title: "第五章", Content: strings.Repeat("初始正文。", 40),
	}); err != nil {
		t.Fatalf("save: %v", err)
	}
	firstID := run.chapterID
	if firstID == "" {
		t.Fatal("chapter not created")
	}
	if _, err := run.toolSaveChapter(saveChapterArgs{
		Title: "第五章", Content: strings.Repeat("修订正文。", 40),
	}); err != nil {
		t.Fatalf("resave: %v", err)
	}
	if run.chapterID != firstID {
		t.Fatalf("resave created a new chapter: %q != %q", run.chapterID, firstID)
	}

	metas, err := db.GetChapterMetaByBookID(book.ID)
	if err != nil {
		t.Fatalf("list chapters: %v", err)
	}
	if len(metas) != 1 {
		t.Fatalf("expected 1 chapter row, got %d", len(metas))
	}
	if metas[0].Order != 5 {
		t.Fatalf("default order = %d, want 5 (offset+1)", metas[0].Order)
	}
	if metas[0].WordCount == 0 {
		t.Fatal("wordCount not updated")
	}
}

func TestEnterNodeBudget(t *testing.T) {
	r := &bookAgentRun{}
	for i := 0; i < prompts.MaxNodeCallsPerChapter; i++ {
		if !r.enterNode("writer") {
			t.Fatalf("enterNode stopped too early at %d", i)
		}
	}
	if r.enterNode("writer") {
		t.Fatal("node budget not enforced")
	}
}

func TestTrackStallDetectsNoProgress(t *testing.T) {
	r := &bookAgentRun{}
	if !r.trackStall() {
		t.Fatal("first checkpoint should count as progress")
	}
	for i := 0; i < prompts.MaxStalledCalls-1; i++ {
		if !r.trackStall() {
			t.Fatalf("stall detected too early at %d", i)
		}
	}
	if r.trackStall() {
		t.Fatal("stall limit not enforced")
	}
}

func TestBookAgentCreatesMultipleChapters(t *testing.T) {
	book, err := db.CreateBook(&db.Book{ID: db.NewID(), Title: "多章节测试"})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}

	run := &bookAgentRun{bookID: book.ID}
	run.board = &db.BookAgentState{
		BookID:   book.ID,
		Progress: json.RawMessage("[]"),
		Issues:   json.RawMessage("[]"),
	}
	run.outlineChapters = []domain.OutlineChapter{{Title: "第一章: 开端"}, {Title: "第二章: 结局"}}
	if len(run.outlineChapters) != 2 {
		t.Fatalf("outline parse = %+v", run.outlineChapters)
	}

	// 第一章
	run.autoSaveWriter(strings.Repeat("这是第一章的正文内容，用于测试。", 12))
	if run.chapterID == "" {
		t.Fatal("chapter 1 not created")
	}
	firstID := run.chapterID
	run.markChapterComplete()
	if run.chapterID != "" {
		t.Fatalf("chapterID should reset after completion, got %q", run.chapterID)
	}

	// 第二章
	run.autoSaveWriter(strings.Repeat("这是第二章的正文内容，用于测试。", 12))
	if run.chapterID == "" || run.chapterID == firstID {
		t.Fatalf("chapter 2 not created as a new row (id=%q first=%q)", run.chapterID, firstID)
	}
	run.markChapterComplete()

	metas, err := db.GetChapterMetaByBookID(book.ID)
	if err != nil {
		t.Fatalf("list chapters: %v", err)
	}
	if len(metas) != 2 {
		t.Fatalf("expected 2 chapters persisted, got %d", len(metas))
	}
}

// 续写时章纲必须按全书绝对序号对齐：order=6 的章纲就写成第 6 章。
func TestApplyArchitectPlanAlignsChapterOrders(t *testing.T) {
	run := &bookAgentRun{chapterOffset: 5}
	run.applyArchitectPlan(`{"chapters":[{"order":6,"title":"新的开始"},{"order":7,"title":"再进一步"}]}`)
	if len(run.outlineChapters) != 2 {
		t.Fatalf("outline = %+v", run.outlineChapters)
	}
	if got := run.chapterNumber(); got != 6 {
		t.Fatalf("chapterNumber = %d, want 6", got)
	}
	run.markChapterComplete()
	if got := run.chapterNumber(); got != 7 {
		t.Fatalf("chapterNumber after advance = %d, want 7", got)
	}
}

// 章纲整体落在已写区间时按续写位置重新编号，不能回退到第 1 章。
func TestApplyArchitectPlanRenumbersWhenAllChaptersWritten(t *testing.T) {
	run := &bookAgentRun{chapterOffset: 5}
	run.applyArchitectPlan(`{"chapters":[{"order":1,"title":"旧章一"},{"order":2,"title":"旧章二"}]}`)
	if len(run.outlineChapters) != 2 {
		t.Fatalf("outline = %+v", run.outlineChapters)
	}
	if got := run.outlineChapters[0].Order; got != 6 {
		t.Fatalf("first order = %d, want 6", got)
	}
	if got := run.chapterNumber(); got != 6 {
		t.Fatalf("chapterNumber = %d, want 6", got)
	}
}

// 章纲缺省 order 时按「已有章节数 + 位置」补齐。
func TestApplyArchitectPlanFillsMissingOrder(t *testing.T) {
	run := &bookAgentRun{chapterOffset: 3}
	run.applyArchitectPlan(`{"chapters":[{"title":"第四章"},{"title":"第五章"}]}`)
	if got := run.outlineChapters[0].Order; got != 4 {
		t.Fatalf("first order = %d, want 4", got)
	}
	if got := run.outlineChapters[1].Order; got != 5 {
		t.Fatalf("second order = %d, want 5", got)
	}
}

// Architect 没有给出可用章纲时不再伪造章节：标记缺失并交由 Planner 收尾，
// 由 Planner 在工具轮里询问用户是否要生成大纲。
func TestApplyArchitectPlanMissingChapters(t *testing.T) {
	run := &bookAgentRun{
		workType: "novel",
		pipeline: []string{"architect", "writer", "guard"},
		brief:    &domain.BookBrief{Intent: "write", WorkType: "novel", Chapters: 3},
	}
	if run.applyArchitectPlan("这次没能给出章纲") {
		t.Fatal("没有章纲时不应返回成功")
	}
	if len(run.outlineChapters) != 0 {
		t.Fatalf("不应伪造章纲，实际 %d 章", len(run.outlineChapters))
	}
	run.markPlanMissing()
	if got := run.routeFromPlanner("architect"); got != prompts.End {
		t.Fatalf("规划缺失且未提问时应收尾，实际 %q", got)
	}
}

// Architect 规划里缺核心事件、或章纲角色在数据库/规划里都不存在时，
// 记录待确认原因，交给 Planner 询问用户。
func TestApplyArchitectPlanRecordsIssues(t *testing.T) {
	book, err := db.CreateBook(&db.Book{ID: db.NewID(), Title: "规划校验测试"})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}

	run := &bookAgentRun{bookID: book.ID}
	run.applyArchitectPlan(`{"chapters":[{"order":1,"title":"开端","characters":["未登记角色"]}]}`)
	if run.planIssue == "" {
		t.Fatal("缺少核心事件/角色档案时应记录待确认原因")
	}
	for _, want := range []string{"缺少核心事件", "未登记角色"} {
		if !strings.Contains(run.planIssue, want) {
			t.Fatalf("planIssue 缺少 %q：%s", want, run.planIssue)
		}
	}

	// 规划自带人物档案时，不再判定为缺档案。
	okRun := &bookAgentRun{bookID: book.ID}
	okRun.applyArchitectPlan(`{"characters":[{"name":"林一","importance":"main","profile":"主角"}],
		"chapters":[{"order":1,"title":"开端","summary":"少年出场","characters":["林一"]}]}`)
	if okRun.planIssue != "" {
		t.Fatalf("完整规划不应有待确认原因：%s", okRun.planIssue)
	}
}

// 用户用章节名指定要改哪一章时，先由 find_chapters 在数据库里确定 ID，
// 后续 update_chapter 基于该 ID 修改，不新增章节。
func TestToolFindChaptersBindsTargetForUpdate(t *testing.T) {
	book, err := db.CreateBook(&db.Book{ID: db.NewID(), Title: "按标题改章测试"})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}
	run := &bookAgentRun{bookID: book.ID}
	if _, err := run.toolSaveChapter(saveChapterArgs{
		Title: "第一章 风起", Content: strings.Repeat("初始正文。", 30), Order: 1,
	}); err != nil {
		t.Fatalf("save: %v", err)
	}
	metas, err := db.GetChapterMetaByBookID(book.ID)
	if err != nil || len(metas) != 1 {
		t.Fatalf("list chapters: %v (%d)", err, len(metas))
	}
	targetID := metas[0].ID
	run.resetChapterState()

	// Planner 按标题搜索标题，确定章节 ID。
	result, err := run.toolFindChapters(findChaptersArgs{Title: "风起"})
	if err != nil {
		t.Fatalf("find chapters: %v", err)
	}
	if run.targetChapterID != targetID {
		t.Fatalf("targetChapterID = %q, want %q（结果：%s）", run.targetChapterID, targetID, result)
	}
	if !strings.Contains(result, targetID) {
		t.Fatalf("find result 未包含章节 ID：%s", result)
	}

	// 后续修改基于该 ID（这里不传 chapterId，验证回退到已定位的目标章节）。
	content := strings.Repeat("改写后的正文。", 30)
	if _, err := run.toolUpdateChapter(updateChapterArgs{Content: &content}); err != nil {
		t.Fatalf("update by target id: %v", err)
	}
	metas, err = db.GetChapterMetaByBookID(book.ID)
	if err != nil {
		t.Fatalf("list chapters: %v", err)
	}
	if len(metas) != 1 {
		t.Fatalf("expected 1 chapter, got %d", len(metas))
	}
	chapter, err := db.GetChapter(metas[0].ID)
	if err != nil || chapter == nil {
		t.Fatalf("get chapter: %v", err)
	}
	if !strings.Contains(chapter.AIRes, "改写后的正文") {
		t.Fatalf("chapter content not updated: %q", chapter.AIRes)
	}
}

// 标题命中多个章节时不自动绑定，把候选 ID 交给模型确认。
func TestToolFindChaptersReturnsCandidatesWhenAmbiguous(t *testing.T) {
	book, err := db.CreateBook(&db.Book{ID: db.NewID(), Title: "重名章节测试"})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}
	run := &bookAgentRun{bookID: book.ID, sse: &recordingEmitter{}}
	for i, title := range []string{"风起 上", "风起 下"} {
		if _, err := run.toolSaveChapter(saveChapterArgs{
			Title: title, Content: strings.Repeat("正文。", 30), Order: int64(i + 1),
		}); err != nil {
			t.Fatalf("save %s: %v", title, err)
		}
		// save_chapter 会复用当前章节行，这里清空游标让下一章真正新建。
		run.resetChapterState()
	}

	result, err := run.toolFindChapters(findChaptersArgs{Title: "风起"})
	if err != nil {
		t.Fatalf("find chapters: %v", err)
	}
	if run.targetChapterID != "" {
		t.Fatalf("ambiguous match should not bind target, got %q", run.targetChapterID)
	}
	if !strings.Contains(result, "2 个") {
		t.Fatalf("find result 未列出候选：%s", result)
	}
	// 候选列表要通过通用提问模块下发给前端，让用户自己选择。
	events := run.sse.(*recordingEmitter).String()
	if !strings.Contains(events, "event: ask_user") || !strings.Contains(events, `"value"`) {
		t.Fatalf("ask_user 事件未下发：%s", events)
	}
	if !run.awaitingInput {
		t.Fatal("ambiguous match should stop the run and wait for user choice")
	}
}

// Architect 的设定类工具把背景、人物、大纲落库，并保证同名/同标题幂等。
func TestArchitectSettingToolsPersist(t *testing.T) {
	book, err := db.CreateBook(&db.Book{ID: db.NewID(), Title: "设定工具测试"})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}
	run := &bookAgentRun{bookID: book.ID}

	// 背景设定：只覆盖显式给出的字段。
	if _, err := run.toolSaveBookBackground(saveBackgroundArgs{Genre: "仙侠", Tone: "冷峻"}); err != nil {
		t.Fatalf("save background: %v", err)
	}
	if _, err := run.toolSaveBookBackground(saveBackgroundArgs{Synopsis: "少年问道"}); err != nil {
		t.Fatalf("merge background: %v", err)
	}
	bg, err := db.GetBookBackground(book.ID)
	if err != nil || bg == nil {
		t.Fatalf("get background: %v", err)
	}
	if bg.Genre != "仙侠" || bg.Tone != "冷峻" || bg.Synopsis != "少年问道" {
		t.Fatalf("background not merged: %+v", bg)
	}

	// 人物设定：默认只补空字段，overwrite 才覆盖。
	if _, err := run.toolSaveCharacter(saveCharacterArgs{Name: "李慕白", Importance: "main", Profile: "剑修"}); err != nil {
		t.Fatalf("save character: %v", err)
	}
	if _, err := run.toolSaveCharacter(saveCharacterArgs{Name: "李慕白", Profile: "覆盖测试", Goal: "复仇"}); err != nil {
		t.Fatalf("update character: %v", err)
	}
	c, err := db.GetStoryCharacterByName(book.ID, "李慕白")
	if err != nil || c == nil {
		t.Fatalf("get character: %v", err)
	}
	if c.Profile != "剑修" {
		t.Fatalf("profile should not be overwritten by default: %q", c.Profile)
	}
	if c.Goal != "复仇" {
		t.Fatalf("empty field should be filled: %q", c.Goal)
	}
	// 无重名角色被新建。
	chars, err := db.ListStoryCharacters(book.ID)
	if err != nil || len(chars) != 1 {
		t.Fatalf("unexpected characters: %v (%d)", err, len(chars))
	}

	// 大纲：同层级同标题更新而不重复创建。
	if _, err := run.toolSaveOutline(saveOutlineArgs{Level: "book", Title: "总纲", Content: "第一版"}); err != nil {
		t.Fatalf("create outline: %v", err)
	}
	if _, err := run.toolSaveOutline(saveOutlineArgs{Level: "book", Title: "总纲", Content: "第二版"}); err != nil {
		t.Fatalf("update outline: %v", err)
	}
	outlines, err := db.ListOutlines(book.ID)
	if err != nil {
		t.Fatalf("list outlines: %v", err)
	}
	if len(outlines) != 1 {
		t.Fatalf("expected 1 outline, got %d", len(outlines))
	}
	if !strings.Contains(outlines[0].Content, "第二版") {
		t.Fatalf("outline content not updated: %q", outlines[0].Content)
	}
}

// Planner 的修改意图：任务书直接绑定目标章节，且不套用篇幅约束。
func TestPlannerEditIntentTargetsChapter(t *testing.T) {
	book, err := db.CreateBook(&db.Book{ID: db.NewID(), Title: "修改任务测试"})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}
	chapter := &db.Chapter{
		ID: db.NewID(), BookID: book.ID, Title: "黑旋风",
		Order: 3, AIRes: "旧正文", WordCount: 3, Metadata: json.RawMessage("{}"),
	}
	if _, err := db.CreateChapter(chapter); err != nil {
		t.Fatalf("create chapter: %v", err)
	}

	run := &bookAgentRun{bookID: book.ID, agentActions: map[string][]string{}}
	run.applyBookBrief(`{"intent":"edit","targetChapterId":"` + chapter.ID +
		`","targetChapterTitle":"黑旋风","editInstruction":"把结局改成和解","chapters":10}`)

	if !run.isEditTask() {
		t.Fatal("intent=edit 应被识别为修改任务")
	}
	if run.chapterID != chapter.ID || run.targetChapterID != chapter.ID {
		t.Fatalf("目标章节未绑定: chapterID=%q target=%q", run.chapterID, run.targetChapterID)
	}
	if got := run.chapterNumber(); got != 3 {
		t.Fatalf("章节号应沿用目标章节序号 3，实际 %d", got)
	}
	if run.constraints.Chapters != 0 {
		t.Fatalf("修改任务不应套用章节数约束，实际 %d", run.constraints.Chapters)
	}
	if got := strings.Join(run.pipeline, ","); got != "writer,guard" {
		t.Fatalf("修改任务的缺省编排应为 writer,guard，实际 %s", got)
	}
}

// Planner 的编排计划会收紧调度：缺 architect 时直接进入写作，
// 只有架构步骤（outline）时规划完即收尾。
func TestPlannerPipelineConstrainsRouting(t *testing.T) {
	book, err := db.CreateBook(&db.Book{ID: db.NewID(), Title: "编排计划测试"})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}
	run := &bookAgentRun{bookID: book.ID}

	// 只写短文：不规划章纲，直接进入写作（先准备本章角色）。
	run.applyBookBrief(`{"intent":"write","workType":"short","pipeline":["writer","guard"]}`)
	if !run.skipArchitect() {
		t.Fatal("编排里没有 architect 时应跳过章纲规划")
	}
	if got := run.routeFromPlanner("writer"); got != "cast" {
		t.Fatalf("有写作步骤时应进入写作流程，实际 %q", got)
	}

	// 只做架构：规划完成即结束。
	run = &bookAgentRun{bookID: book.ID}
	run.applyBookBrief(`{"intent":"write","workType":"outline","pipeline":["architect"]}`)
	if got := run.routeFromPlanner("architect"); got != "architect" {
		t.Fatalf("仅架构编排应允许进入 architect，实际 %q", got)
	}
	run.outlineChapters = []domain.OutlineChapter{{Order: 1, Title: "第1章"}}
	if got := run.routeFromPlanner("architect"); got != prompts.End {
		t.Fatalf("仅架构编排在规划完成后应收尾，实际 %q", got)
	}
}

// Architect 决定的创作设定（结构/文风/视角/核心冲突/主题）写入公共记忆。
func TestArchitectCreativeSettingsRecorded(t *testing.T) {
	book, err := db.CreateBook(&db.Book{ID: db.NewID(), Title: "创作设定测试"})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}
	run := &bookAgentRun{bookID: book.ID, agentActions: map[string][]string{}}
	run.applyArchitectPlan(`{"core":"核心","synopsis":"梗概","structure":"三幕式","style":"冷峻",
		"pov":"第三人称限知","coreConflict":"人与天争","themes":["问道","代价"],
		"chapters":[{"order":1,"title":"第1章 出发","summary":"少年离村"}]}`)

	joined := strings.Join(run.sharedContext, "\n")
	for _, want := range []string{"三幕式", "冷峻", "第三人称限知", "人与天争", "问道"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("创作设定未写入公共记忆：缺少 %q\n%s", want, joined)
		}
	}
}

// 四个节点的内置提示词都可以被前端读取与覆盖。
func TestPromptRegistryCoversAllAgents(t *testing.T) {
	names := PromptNames()
	if len(names) != 4 {
		t.Fatalf("PromptNames = %v, want 4 agents", names)
	}
	for _, name := range names {
		if strings.TrimSpace(Prompt(name)) == "" {
			t.Fatalf("node %q has no builtin prompt", name)
		}
	}
	if Prompt("unknown") != "" {
		t.Fatal("unknown node should have empty prompt")
	}
}

func TestBookAgentSendsNativeTools(t *testing.T) {
	book, err := db.CreateBook(&db.Book{ID: db.NewID(), Title: "原生工具测试"})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}

	var bodies []sentRequest
	stubTransportWithPlanner(t,
		`{"intent":"write","workType":"novel","pipeline":["architect","writer","guard"],"chapters":1}`+
			dsmlInvoke("route", map[string]any{"target": "architect"}),
		func(req *http.Request) (*http.Response, error) {
			raw, _ := io.ReadAll(req.Body)
			sent := decodeSent(t, raw)
			bodies = append(bodies, sent)
			var content string
			switch bookAgentRole(sent) {
			case "architect":
				// Architect 只输出 JSON，不再需要调用 route。
				content = `{"chapters":[{"title":"第一章","summary":"开端"}]}`
			case "writer":
				content = dsmlInvoke("save_chapter", map[string]any{
					"title":   "第一章",
					"content": strings.Repeat("本章正文内容。", 80),
				})
			default:
				content = "检查完毕，无矛盾。\n结论：通过"
			}
			return sseResponse(sseDelta(content) + "data: [DONE]\n\n"), nil
		})

	em := &recordingEmitter{}
	RunBookAgent(context.Background(), BookAgentRequest{
		Prompt: "写一本1章的小说", BookID: book.ID, Model: "deepseek-chat",
		BaseURL: "https://test.local/v1", APIKey: "test-key",
	}, em)

	if len(bodies) == 0 {
		t.Fatal("no request captured")
	}
	// 需要工具的节点（writer）必须在请求里带上原生工具声明。
	writerHasTools := false
	architectTools := map[string]bool{}
	for _, sent := range bodies {
		switch bookAgentRole(sent) {
		case "writer":
			for _, tool := range sent.Tools {
				if tool.Function.Name == "save_chapter" {
					writerHasTools = true
				}
			}
		case "architect":
			for _, tool := range sent.Tools {
				architectTools[tool.Function.Name] = true
			}
		}
	}
	if !writerHasTools {
		t.Fatalf("writer 请求缺少原生工具声明: %+v", bodies)
	}
	// Architect 需要设定类工具来补齐/修正数据库资料，但不持有 route。
	for _, want := range []string{"save_book_background", "save_character", "save_outline"} {
		if !architectTools[want] {
			t.Fatalf("architect 请求缺少工具 %q: %+v", want, architectTools)
		}
	}
	if architectTools["route"] {
		t.Fatalf("architect 不应持有 route: %+v", architectTools)
	}
}

func TestBookAgentWriterToolSet(t *testing.T) {
	names := map[string]bool{}
	for _, name := range writer.Agent.Tools() {
		names[name] = true
	}
	for _, want := range []string{"get_chapter", "save_chapter", "update_chapter"} {
		if !names[want] {
			t.Errorf("writer tool set missing %q: %v", want, names)
		}
	}
	// 书籍信息已在公共上下文（作品资料）中，writer 不应再拿 get_book_info。
	if names["get_book_info"] {
		t.Errorf("writer should not include get_book_info: %v", names)
	}
	// 下一步固定是 guard，writer 不需要 route。
	if names["route"] {
		t.Fatal("writer 不应持有 route：下一步固定为 guard")
	}
}

func TestBookAgentGetChapterToolAndPreviousContext(t *testing.T) {
	book, err := db.CreateBook(&db.Book{ID: db.NewID(), Title: "章节读取测试"})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}
	chapter, err := db.CreateChapter(&db.Chapter{
		ID:        db.NewID(),
		BookID:    book.ID,
		Title:     "第一章",
		Content:   "这是第一章正文，主角走入雨夜。" + strings.Repeat("内容", 100),
		WordCount: 200,
		Order:     1,
		Metadata:  json.RawMessage("{}"),
	})
	if err != nil {
		t.Fatalf("create chapter: %v", err)
	}

	run := &bookAgentRun{bookID: book.ID, completedChapters: 1}
	got, err := run.toolGetChapter(getChapterArgs{ChapterID: chapter.ID})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "第一章") || !strings.Contains(got, "主角走入雨夜") {
		t.Fatalf("chapter content missing: %q", got)
	}

	latest, err := run.toolGetChapter(getChapterArgs{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(latest, "第一章") {
		t.Fatalf("latest chapter fallback failed: %q", latest)
	}

	previous := run.previousChapterContext()
	if !strings.Contains(previous, "上一章《第一章》") || !strings.Contains(previous, "主角走入雨夜") {
		t.Fatalf("previous chapter context = %q", previous)
	}
}

func TestHasValidBookToolCallsAllowsEmptyArguments(t *testing.T) {
	msg := &llm.Message{Role: "assistant", ToolCalls: []llm.ToolCall{{
		ID:       "call_1",
		Type:     "function",
		Function: llm.ToolCallFunction{Name: "get_book_info", Arguments: "{}"},
	}}}
	if !hasValidBookToolCalls(msg) {
		t.Fatal("tool calls with empty arguments must still be executed")
	}
}

// TestBookAgentNovelLoopsChapterByChapter 覆盖长篇小说主链路：
// planner → architect（只规划本章）→ planner（固定回边）→ writer
// → guard（固定边）→ planner（固定回边），循环直到任务书要求的章节数写完。
func TestBookAgentNovelLoopsChapterByChapter(t *testing.T) {
	book, err := db.CreateBook(&db.Book{ID: db.NewID(), Title: "逐章循环测试"})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}

	architectCalls, writerCalls, guardCalls := 0, 0, 0
	stubTransportWithPlanner(t,
		`{"intent":"write","workType":"novel","pipeline":["architect","writer","guard"],"chapters":2}`+
			dsmlInvoke("route", map[string]any{"target": "architect"}),
		func(req *http.Request) (*http.Response, error) {
			raw, _ := io.ReadAll(req.Body)
			sent := decodeSent(t, raw)
			var content string
			switch bookAgentRole(sent) {
			case "architect":
				architectCalls++
				// 每次只给当前这一章的章纲，序号由系统按已写章节绝对定位。
				// Architect 不需要 route：调度层固定把控制权交回 planner。
				content = fmt.Sprintf(`{"chapters":[{"title":"第%d次规划","summary":"推进主线"}]}`, architectCalls)
			case "writer":
				writerCalls++
				content = dsmlInvoke("save_chapter", map[string]any{
					"title":   fmt.Sprintf("第%d章", writerCalls),
					"content": strings.Repeat("本章正文内容。", 80),
				})
			case "guard":
				guardCalls++
				content = "检查完毕，无矛盾。\n结论：通过"
			default:
				content = "完成"
			}
			return sseResponse(sseDelta(content) + "data: [DONE]\n\n"), nil
		})

	em := &recordingEmitter{}
	RunBookAgent(context.Background(), BookAgentRequest{
		Prompt: "写一本2章的小说", BookID: book.ID, Model: "deepseek-chat",
		BaseURL: "https://test.local/v1", APIKey: "test-key",
	}, em)

	if architectCalls != 2 || writerCalls != 2 || guardCalls != 2 {
		t.Fatalf("逐章循环次数不对：architect=%d writer=%d guard=%d\n%s",
			architectCalls, writerCalls, guardCalls, em.String())
	}
	metas, err := db.GetChapterMetaByBookID(book.ID)
	if err != nil {
		t.Fatalf("list chapters: %v", err)
	}
	if len(metas) != 2 {
		t.Fatalf("expected 2 chapters, got %d", len(metas))
	}
	if !strings.Contains(em.String(), "event: done\ndata: [DONE]") {
		t.Fatalf("run did not finish cleanly:\n%s", em.String())
	}
}

// TestWriterSavedDraftForcesGuardWithoutReread 复现「写完章节后又反复读取同一章」
// 的循环：Writer 保存正文但未主动 route 时，调度层应直接推进到 guard，
// 而不是把 Writer 再跑一遍（其上下文每轮重建会忘记已经写过）。
func TestWriterSavedDraftForcesGuardWithoutReread(t *testing.T) {
	book, err := db.CreateBook(&db.Book{ID: db.NewID(), Title: "防循环测试"})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}

	writerCalls := 0
	// Planner 只拆解 1 章任务：写完这一章即整轮结束，writer 不应被重复调用。
	stubTransportWithPlanner(t,
		`{"intent":"write","workType":"novel","pipeline":["architect","writer","guard"],"chapters":1}`+
			dsmlInvoke("route", map[string]any{"target": "architect"}),
		func(req *http.Request) (*http.Response, error) {
			raw, _ := io.ReadAll(req.Body)
			sent := decodeSent(t, raw)
			var content string
			switch bookAgentRole(sent) {
			case "architect":
				plan := `{"core":"觉醒","synopsis":"","characters":[],"chapters":[{"title":"灵根觉醒","summary":"主角觉醒灵根"}]}`
				content = plan + "\n" + dsmlInvoke("route", map[string]any{"target": "writer"})
			case "writer":
				writerCalls++
				// 只保存正文、不主动 route：调度层应直接推进到 guard。
				content = dsmlInvoke("save_chapter", map[string]any{
					"title":   "灵根觉醒",
					"content": strings.Repeat("灵根觉醒的正文内容。", 60),
				})
			case "guard":
				content = "检查完毕，无矛盾。\n结论：通过"
			default:
				content = "完成"
			}
			return sseResponse(sseDelta(content) + "data: [DONE]\n\n"), nil
		})

	em := &recordingEmitter{}
	RunBookAgent(context.Background(), BookAgentRequest{
		Prompt: "写一本书", BookID: book.ID, Model: "deepseek-chat",
		BaseURL: "https://test.local/v1", APIKey: "test-key",
	}, em)

	if writerCalls != 1 {
		t.Fatalf("writer re-invoked after saving draft: writerCalls=%d\n%s", writerCalls, em.String())
	}

	metas, err := db.GetChapterMetaByBookID(book.ID)
	if err != nil {
		t.Fatalf("list chapters: %v", err)
	}
	if len(metas) != 1 {
		t.Fatalf("expected 1 chapter, got %d", len(metas))
	}
	if !strings.Contains(em.String(), "event: done\ndata: [DONE]") {
		t.Fatalf("run did not finish cleanly:\n%s", em.String())
	}
}
