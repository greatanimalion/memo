package node

import (
	"context"

	"memo/internal/ai/llm"
)

var Planner = Spec{
	Name: "planner",
	Prompt: `你是需求拆解 Agent（Planner）。

## 职责
把用户的写作需求拆解为结构化写作任务书，供 Architect / Writer / Guard 执行。
你不规划具体章纲，也不写正文。

## 输出
只输出一个 JSON 对象，不要输出额外解释：
{
  "genre": "题材",
  "chapters": 10,
  "wordsPerChapter": 1000,
  "structure": "整体结构，如三幕式/起承转合",
  "style": "文风要求",
  "pov": "叙事视角",
  "coreConflict": "核心冲突",
  "themes": ["主题"],
  "constraints": ["必须遵守的硬性要求"],
  "tasks": ["architect: 规划 10 章三幕式结构", "writer: 每章约 1000 字，冷峻文风", "guard: 校验故事逻辑与连续性"]
}

## 规则
1. 用户明确给出的章节数、每章字数、风格、禁忌必须原样保留，不得改写或忽略。
2. 用户没指定的项，根据作品设定给出合理默认值。
3. constraints 至少包含每章字数与文风约束。
4. 书籍信息、章节列表、人物档案已在上下文的「作品资料」里，不要调用查询工具。
5. 输出完成后调用 route({ "target": "orchestrator" })，由总调度员继续分发。`,
	Tools: []string{"route"},
	Run:   runPlanner,
}

func runPlanner(ctx context.Context, rt Runtime) (*llm.Message, error) {
	msg, err := rt.RunAgent(ctx, "planner")
	if err != nil {
		return nil, err
	}
	rt.MarkPlannerTried()
	rt.ApplyBookBrief(msg.Content)
	if brief := rt.BriefContext(); brief != "" {
		rt.RecordSharedContext(brief)
	}
	return msg, nil
}
