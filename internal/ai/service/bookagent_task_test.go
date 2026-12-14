package service

import (
	"strings"
	"testing"
)

func TestTaskEventBufferCapAndSnapshotSeq(t *testing.T) {
	task := &BookAgentTask{Status: "running"}
	total := bookAgentTaskMaxEvents + 25
	for i := 0; i < total; i++ {
		task.append("message", "x")
	}

	task.mu.Lock()
	gotLen := len(task.events)
	gotFirst := task.firstSeq
	firstEventSeq := task.events[0].Seq
	lastEventSeq := task.events[gotLen-1].Seq
	task.mu.Unlock()

	if gotLen != bookAgentTaskMaxEvents {
		t.Fatalf("events = %d, want %d", gotLen, bookAgentTaskMaxEvents)
	}
	if gotFirst != 25 {
		t.Fatalf("firstSeq = %d, want 25", gotFirst)
	}
	if firstEventSeq != 25 || lastEventSeq != total-1 {
		t.Fatalf("seq range = %d..%d, want 25..%d", firstEventSeq, lastEventSeq, total-1)
	}

	manager := &BookAgentTaskManager{tasks: map[string]*BookAgentTask{"t": task}}
	snap, ok := manager.Snapshot("t", 0, 5)
	if !ok {
		t.Fatal("snapshot not found")
	}
	if len(snap.Events) != 5 || snap.Events[0].Seq != 25 || snap.NextSeq != 30 {
		t.Fatalf("snapshot = %+v, want seq 25..29 next 30", snap)
	}

	snap, ok = manager.Snapshot("t", total+100, 5)
	if !ok {
		t.Fatal("snapshot not found")
	}
	if len(snap.Events) != 0 || snap.NextSeq != total {
		t.Fatalf("snapshot = %+v, want empty next %d", snap, total)
	}
}

func TestTaskEventBufferDropsOldByBytes(t *testing.T) {
	task := &BookAgentTask{Status: "running"}
	task.append("tool", strings.Repeat("x", bookAgentTaskMaxBytes))
	task.append("message", "small")

	task.mu.Lock()
	defer task.mu.Unlock()
	if len(task.events) != 1 || task.events[0].Data != "small" {
		t.Fatalf("events = %+v, want only newest", task.events)
	}
	if task.firstSeq != 1 {
		t.Fatalf("firstSeq = %d, want 1", task.firstSeq)
	}
}
