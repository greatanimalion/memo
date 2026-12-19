package bookagent

import (
	"context"
	"fmt"
	"log"
	"strings"

	"memo/internal/ai/bookagent/domain"
	"memo/internal/ai/bookagent/store"
	"memo/internal/ai/llm"
)

// 功能槽位由轻量档案生成器补一个临时配角，不启动完整 Agent。
func (r *bookAgentRun) prepareChapterCast(ctx context.Context) {
	if r.castPrepared {
		return
	}
	r.castPrepared = true
	r.castQueue = nil
	r.chapterBitPlayers = nil

	ch := r.currentChapter()
	chapter := r.chapterNumber()

	for _, name := range domain.TrimList(ch.Characters) {
		// 角色档案统一由 Architect 的 save_character 负责写入：这里只复用
		// 已有档案，缺失时按章纲补建一次，避免两个节点互相覆盖设定。
		existing, _ := store.GetStoryCharacterByName(r.bookID, name)
		if existing != nil {
			importance := existing.Importance
			if importance == "" || importance == store.CharacterImportanceMain {
				if len(r.castQueue) < bookAgentMaxCastPerChapter {
					r.castQueue = append(r.castQueue, domain.CastMember{
						Name: existing.Name, CharacterID: existing.ID, Importance: importance,
					})
				}
			}
			continue
		}
		meta := r.characterProfiles[name]
		importance := meta.Importance
		if importance == "" {
			// 章纲明确点名但档案缺失的出场角色，按主要角色补建。
			importance = store.CharacterImportanceMain
		}
		c, err := store.UpsertStoryCharacter(&store.StoryCharacter{
			BookID:       r.bookID,
			Name:         name,
			Importance:   importance,
			Profile:      meta.Profile,
			FirstChapter: chapter,
		})
		if err != nil {
			log.Printf("BookAgent 写入角色台账失败: %v", err)
			continue
		}
		if c == nil {
			continue
		}
		if importance == store.CharacterImportanceMain && len(r.castQueue) < bookAgentMaxCastPerChapter {
			r.castQueue = append(r.castQueue, domain.CastMember{Name: c.Name, CharacterID: c.ID, Importance: c.Importance})
		}
	}

	// 功能槽位：先一次性读取本书角色，避免每个槽位都全量查询一次数据库。
	chars, _ := store.ListStoryCharacters(r.bookID)
	for _, slot := range domain.TrimList(ch.Slots) {
		if existing := findSlotCharacter(chars, slot); existing != nil {
			r.chapterBitPlayers = append(r.chapterBitPlayers, existing.ID)
			continue
		}
		if c := r.generateBitPlayer(ctx, chapter, slot); c != nil {
			r.chapterBitPlayers = append(r.chapterBitPlayers, c.ID)
		}
	}

	for _, name := range domain.SplitLocations(ch.Location) {
		if _, err := store.UpsertStoryLocation(&store.StoryLocation{BookID: r.bookID, Name: name}); err != nil {
			log.Printf("BookAgent 写入地点台账失败: %v", err)
		}
	}

	if len(r.castQueue) > 0 && r.sse != nil {
		names := make([]string, 0, len(r.castQueue))
		for _, m := range r.castQueue {
			names = append(names, m.Name)
		}
		r.sse.Write("message", fmt.Sprintf("\n[调度] 第%d章按需激活角色 Agent：%s\n", chapter, strings.Join(names, "、")))
	}
}

// findSlotCharacter 在已加载的角色里查找某个功能槽位生成的临时配角。
func findSlotCharacter(chars []store.StoryCharacter, slot string) *store.StoryCharacter {
	marker := "[槽位] " + slot
	for i := range chars {
		if strings.Contains(chars[i].Profile, marker) {
			return &chars[i]
		}
	}
	return nil
}

// generateBitPlayer 用一次轻量模型调用生成临时配角档案；失败时退回模板，
// 保证流程不中断。
func (r *bookAgentRun) generateBitPlayer(ctx context.Context, chapter int, slot string) *store.StoryCharacter {
	profile := domain.BitPlayerProfile{
		Name:         fmt.Sprintf("临时角色%d%s", chapter, randomSuffix()),
		Personality:  "被功能槽位临时引入的配角",
		FatalMistake: slot,
		Death:        "在本章情节中退场",
		Appearance:   "普通样貌",
	}
	if r.client != nil {
		msgs := []llm.Message{
			{Role: "system", Content: "你是轻量配角档案生成器。根据功能槽位生成一个只服务本章情节的配角，只输出 JSON。"},
			{Role: "user", Content: fmt.Sprintf(
				"功能槽位：%s\n本章：第%d章\n\n输出格式：\n"+
					`{"name":"2-4字姓名","personality":"性格","fatalMistake":"即将犯的错","death":"死亡方式","appearance":"外貌"}`,
				slot, chapter)},
		}
		if result, err := r.client.Execute(ctx, msgs); err == nil && result.Message != nil {
			if p, ok := domain.ParseBitPlayer(result.Message.Content); ok {
				profile = p
			}
		}
	}
	name := strings.TrimSpace(profile.Name)
	if name == "" {
		name = fmt.Sprintf("临时角色%d%s", chapter, randomSuffix())
	}
	// 避免与既有角色重名导致档案被覆盖。
	if existing, _ := store.GetStoryCharacterByName(r.bookID, name); existing != nil {
		name = name + randomSuffix()
	}
	text := fmt.Sprintf("[槽位] %s\n性格: %s\n即将犯的错: %s\n死亡方式: %s\n外貌: %s",
		slot, profile.Personality, profile.FatalMistake, profile.Death, profile.Appearance)
	c, err := store.UpsertStoryCharacter(&store.StoryCharacter{
		BookID:       r.bookID,
		Name:         name,
		Importance:   store.CharacterImportanceBit,
		Profile:      text,
		FirstChapter: chapter,
	})
	if err != nil {
		log.Printf("BookAgent 生成临时配角失败: %v", err)
		return nil
	}
	return c
}

// resetChapterState 清空与单章相关的运行时状态（不含章节游标）。
func (r *bookAgentRun) resetChapterState() {
	r.chapterID = ""
	r.reworkPending = false
	r.guardAttempts = 0
	r.guardExhausted = false
	r.guardFeedback = ""
	r.lastVerdict = ""
	r.nodeCalls = map[string]int{}
	r.castPrepared = false
	r.castQueue = nil
	r.chapterBitPlayers = nil
	r.chapterFinalized = false
	// 单章的 Writer 产出计数与工具回放计数一并重置。
	r.writerMisses = 0
	r.toolRounds = 0
	r.writerNudge = false
}

// ──────────────────── 分层上下文 ────────────────────

// writerCastContext 汇总本章出场角色的档案与最新阶段，直接提供给 Writer。
