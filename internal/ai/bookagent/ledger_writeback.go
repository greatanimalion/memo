package bookagent

import (
	"fmt"
	"log"
	"strings"

	"memo/internal/ai/bookagent/domain"
	"memo/internal/ai/bookagent/store"
)

func (r *bookAgentRun) finalizeCurrentChapter() {
	if r == nil || r.chapterFinalized {
		return
	}
	draft := r.currentDraft()
	if strings.TrimSpace(draft) == "" {
		return
	}
	if err := r.writeBackLedger(draft); err != nil {
		log.Printf("BookAgent 台账写回失败: %v", err)
		r.recordIssueText("台账写回失败: " + err.Error())
	}
	r.chapterFinalized = true
}

func (r *bookAgentRun) writeBackLedger(draft string) error {
	chapter := r.chapterNumber()
	ch := r.currentChapter()
	narrativeTime := ch.NarrativeTime
	if narrativeTime == "" {
		narrativeTime = fmt.Sprintf("第%d章", chapter)
	}

	characterIDs := []string{}
	seen := map[string]bool{}
	for _, name := range domain.TrimList(ch.Characters) {
		if c, _ := store.GetStoryCharacterByName(r.bookID, name); c != nil && !seen[c.ID] {
			seen[c.ID] = true
			characterIDs = append(characterIDs, c.ID)
		}
	}
	for _, id := range r.chapterBitPlayers {
		if !seen[id] {
			seen[id] = true
			characterIDs = append(characterIDs, id)
		}
	}

	locationID := ""
	for _, name := range domain.SplitLocations(ch.Location) {
		if loc, _ := store.GetStoryLocationByName(r.bookID, name); loc != nil {
			locationID = loc.ID
			break
		}
	}

	event, err := store.CreateStoryEvent(&store.StoryEvent{
		BookID:        r.bookID,
		Chapter:       chapter,
		NarrativeTime: narrativeTime,
		Summary:       ch.Summary,
		CharacterIDs:  characterIDs,
		LocationID:    locationID,
		StateDelta:    fmt.Sprintf(`{"wordCount":%d}`, jsLen(draft)),
	})
	if err != nil {
		return err
	}
	eventID := ""
	if event != nil {
		eventID = event.ID
	}

	// 功能槽位配角在本章按设定退场，写入死亡事件。
	for _, id := range r.chapterBitPlayers {
		c, err := store.GetStoryCharacterByID(id)
		if err != nil || c == nil {
			continue
		}
		_, _ = store.AppendCharacterEvent(&store.CharacterEvent{
			BookID:         r.bookID,
			CharacterID:    c.ID,
			Chapter:        chapter,
			NarrativeTime:  narrativeTime,
			TriggerEventID: eventID,
			Field:          "状态",
			OldValue:       c.Status,
			NewValue:       "死亡",
			Reason:         "按功能槽位在本章退场",
		})
	}

	if locationID != "" {
		if _, err := store.AppendLocationEvent(&store.LocationEvent{
			BookID:         r.bookID,
			LocationID:     locationID,
			Chapter:        chapter,
			NarrativeTime:  narrativeTime,
			TriggerEventID: eventID,
			State:          ch.Summary,
			Reason:         "本章情节推进",
		}); err != nil {
			log.Printf("BookAgent 写入地点事件失败: %v", err)
		}
	}

	if strings.TrimSpace(ch.Foreshadow) != "" {
		if _, err := store.CreateForeshadow(&store.Foreshadow{
			BookID:                r.bookID,
			Description:           ch.Foreshadow,
			PlantedChapter:        chapter,
			PlannedResolveChapter: chapter + 3,
			Status:                store.ForeshadowStatusOpen,
		}); err != nil {
			log.Printf("BookAgent 记录伏笔失败: %v", err)
		}
	}
	if strings.TrimSpace(ch.ResolveForeshadow) != "" {
		if _, err := store.ResolveForeshadowByDescription(r.bookID, ch.ResolveForeshadow, chapter); err != nil {
			log.Printf("BookAgent 回收伏笔失败: %v", err)
		}
	}

	if err := store.SetStoryClock(r.bookID, chapter, narrativeTime); err != nil {
		return err
	}
	if r.sse != nil {
		r.sse.Write("message", fmt.Sprintf("\n[台账] 第%d章已定稿写回：事件、角色变化、地点状态与伏笔已更新\n", chapter))
	}
	return nil
}

// ──────────────────── 调度摘要 ────────────────────
