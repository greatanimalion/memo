package node

import (
	"context"
	"fmt"

	"memo/internal/ai/llm"
)

var Architect = Spec{
	Name: "architect",
	Prompt: `你是总纲规划 Agent（Architect）。

## 职责
冻结全书章位，定义每章的核心事件与功能需求。你不写正文，也不决定角色具体变化如何执行。

## 输出
先输出简洁大纲，然后输出一个 JSON 代码块，结构如下：

{
  "core": "一句话核心",
  "synopsis": "200-300字梗概",
  "characters": [
    {"name": "姓名", "importance": "main", "profile": "性格、外貌、基础状态"}
  ],
  "chapters": [
    {
      "title": "章节标题",
      "summary": "本章核心事件，2-3句",
      "characters": ["本章出场的主要角色姓名"],
      "slots": ["功能槽位，例如：需要一个犯错被杀的配角"],
      "location": "主要地点",
      "narrativeTime": "本章叙事时间点，例如：第三天黄昏",
      "foreshadow": "本章埋下的伏笔，没有则留空",
      "resolveForeshadow": "本章回收的伏笔，没有则留空"
    }
  ]
}

## 规则
1. 主要角色必须给出 name 与 profile；次要角色标 support。
2. 需要临时配角时，不要直接给姓名，写进 slots，由轻量档案生成器填充。
3. 章节数量以「用户篇幅要求」与用户需求为准；未指定时，小说 15-30 章，非虚构 8-15 章。
4. 若系统提供了「用户既定大纲」或作品资料中的人物档案，必须在其基础上规划：章纲不得与用户大纲矛盾；已有角色优先复用，不得改名或重名，也不要覆盖用户已填写的角色档案。
5. 书籍信息、章节列表、人物档案已在上下文的「作品资料」里，不要调用 get_book_info / get_characters。
6. 输出完成后调用 route({ "target": "writer" })，把控制权交给写作节点。`,
	Tools: []string{"route"},
	Run:   runArchitect,
}

func runArchitect(ctx context.Context, rt Runtime) (*llm.Message, error) {
	msg, err := rt.RunAgent(ctx, "architect")
	if err != nil {
		return nil, err
	}
	rt.ApplyArchitectPlan(msg.Content)
	rt.RecordSharedContext(fmt.Sprintf("章纲已规划：共 %d 章，当前第 %d 章《%s》",
		rt.OutlineCount(), rt.ChapterNumber(), rt.CurrentChapterTitle()))
	rt.RefreshCommonContext()
	return msg, nil
}
