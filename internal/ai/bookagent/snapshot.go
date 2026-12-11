package bookagent

//跨轮上下文快照：写入 uploads/tmp/{bookId}.json，进程内缓存，安全文件名，切换书籍预热，任务结束时保存并恢复公共上下文/角色动作记忆。
import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"memo/internal/ai/bookagent/prompts"
	appconfig "memo/internal/config"
)

// contextSnapshot 是写书上下文的持久化快照。
// 任务结束或取消时写入临时目录，文件名即 bookId。
type contextSnapshot struct {
	BookID       string              `json:"bookId"`
	Shared       []string            `json:"shared"`
	AgentActions map[string][]string `json:"agentActions"`
	UpdatedAt    int64               `json:"updatedAt"`
}

var (
	// snapshotMu 串行化文件写入，避免同书并发任务互相覆盖到半个文件。
	snapshotMu sync.Mutex
	// snapshotCache 是进程内缓存，切换书籍时预热，避免每次任务都读盘。
	cacheMu       sync.RWMutex
	snapshotCache = map[string]*contextSnapshot{}
)

// safeSnapshotName 过滤 bookId，避免路径穿越。
func safeSnapshotName(bookID string) string {
	var b strings.Builder
	for _, r := range bookID {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	return b.String()
}

// snapshotDir 是上下文快照目录：uploads/tmp。
func snapshotDir() string {
	return filepath.Join(appconfig.UploadDir(), "tmp")
}

func snapshotPath(bookID string) string {
	return filepath.Join(snapshotDir(), safeSnapshotName(bookID)+".json")
}

func loadSnapshotFile(bookID string) *contextSnapshot {
	if bookID == "" {
		return nil
	}
	data, err := os.ReadFile(snapshotPath(bookID))
	if err != nil {
		return nil
	}
	var s contextSnapshot
	if err := json.Unmarshal(data, &s); err != nil {
		return nil
	}
	return &s
}

// PrimeBookContext 供前端切换书籍时调用：把该书快照加载进进程缓存。
// 返回是否加载到了既有上下文（没有历史快照时返回 false）。
func PrimeBookContext(bookID string) bool {
	if bookID == "" {
		return false
	}
	cacheMu.RLock()
	_, ok := snapshotCache[bookID]
	cacheMu.RUnlock()
	if ok {
		return true
	}
	s := loadSnapshotFile(bookID)
	if s == nil {
		return false
	}
	cacheMu.Lock()
	snapshotCache[bookID] = s
	cacheMu.Unlock()
	return true
}

// takeSnapshot 优先取进程缓存，其次读文件，并回填缓存。
func takeSnapshot(bookID string) *contextSnapshot {
	if bookID == "" {
		return nil
	}
	cacheMu.RLock()
	s := snapshotCache[bookID]
	cacheMu.RUnlock()
	if s != nil {
		return s
	}
	s = loadSnapshotFile(bookID)
	if s != nil {
		cacheMu.Lock()
		snapshotCache[bookID] = s
		cacheMu.Unlock()
	}
	return s
}

// saveBookContextSnapshot 把当前上下文写入进程缓存与临时文件。
func saveBookContextSnapshot(bookID string, shared []string, actions map[string][]string) error {
	if bookID == "" {
		return nil
	}
	s := &contextSnapshot{
		BookID:       bookID,
		Shared:       append([]string(nil), shared...),
		AgentActions: cloneAgentActions(actions),
		UpdatedAt:    time.Now().UnixMilli(),
	}
	cacheMu.Lock()
	snapshotCache[bookID] = s
	cacheMu.Unlock()

	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(snapshotDir(), 0o755); err != nil {
		return err
	}
	snapshotMu.Lock()
	defer snapshotMu.Unlock()
	path := snapshotPath(bookID)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func cloneAgentActions(actions map[string][]string) map[string][]string {
	if len(actions) == 0 {
		return nil
	}
	out := make(map[string][]string, len(actions))
	for key, lines := range actions {
		out[key] = append([]string(nil), lines...)
	}
	return out
}

// restoreBookContextSnapshot 把该书上次的上下文恢复到本次 run 实例。
func (r *bookAgentRun) restoreBookContextSnapshot() {
	s := takeSnapshot(r.bookID)
	if s == nil {
		return
	}
	r.sharedContext = append(r.sharedContext, s.Shared...)
	if len(r.sharedContext) > prompts.MaxSharedContext {
		r.sharedContext = r.sharedContext[len(r.sharedContext)-prompts.MaxSharedContext:]
	}
	for key, lines := range s.AgentActions {
		if len(lines) == 0 {
			continue
		}
		if len(lines) > prompts.MaxAgentActions {
			lines = lines[len(lines)-prompts.MaxAgentActions:]
		}
		r.agentActions[key] = append(r.agentActions[key], lines...)
	}
}
