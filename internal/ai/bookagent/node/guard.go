package node

import (
	"context"
	"fmt"

	"memo/internal/ai/llm"
)

var Guard = Spec{
	Name: "guard",
	Prompt: `你是连续性守卫（Guard）。

## 职责
定稿前校验正文与结构化台账的一致性，发现矛盾必须阻断。只检查故事逻辑与连续性，不检查字数、篇幅是否达标。

## 校验范围
- 角色行为是否与角色档案、当前状态、变化轨迹一致
- 地点描写是否与地点状态一致
- 伏笔是否按计划推进（系统会给出超期预警）
- 是否偏离用户既定大纲与作品设定的情节走向
- 时间线、因果是否自洽
- 人物关系、动机、信息获取是否合理

## 输出
先输出检查报告（检查范围、通过项、未通过项、建议），最后单独输出一行结论标记：
- 全部通过：结论: 通过
- 存在矛盾：结论: 不通过

## 规则
1. 不得自行修改正文，也不得调用写作工具。
2. 矛盾必须具体到人物/地点/事件。
3. 不校验字数与篇幅是否达标；那是 Writer 的职责，不要因此判定不通过。
4. 书籍信息、章节列表与人物档案已在上下文的「作品资料」里，不要调用 get_book_info；需要核对某章原文时才用 get_chapter。
5. 输出报告后调用 route({ "target": "planner" })，由流程中枢决定下一步。`,
	Tools: []string{"route", "get_chapter", "get_characters"},
	Run:   runGuard,
}

func runGuard(ctx context.Context, rt Runtime) (*llm.Message, error) {
	msg, err := rt.RunAgent(ctx, "guard")
	if err != nil {
		return nil, err
	}
	verdict := rt.GuardVerdict(msg.Content)
	rt.SetLastVerdict(verdict)
	rt.RecordIssues(msg.Content)
	rt.RecordSharedContext(fmt.Sprintf("第 %d 章校验结论：%s", rt.ChapterNumber(), verdict))
	return msg, nil
}
