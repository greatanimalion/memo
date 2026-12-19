package ffmpeg

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"memo/internal/config"
)

// JobState 是作业的生命周期状态。
type JobState string

const (
	JobQueued    JobState = "queued"
	JobRunning   JobState = "running"
	JobCompleted JobState = "completed"
	JobFailed    JobState = "failed"
	JobCanceled  JobState = "canceled"
)

// ErrJobNotFound 表示作业不存在或已被清理。
var ErrJobNotFound = errors.New("job not found")

// Job 是一次 ffmpeg 执行。字段读写都通过 mu 保护。
type Job struct {
	ID         string
	Op         string
	Dir        string
	InputPath  string
	OutputPath string
	OutputName string
	Mime       string
	Params     map[string]any
	CreatedAt  time.Time

	ctx    context.Context
	cancel context.CancelFunc

	mu       sync.Mutex
	state    JobState
	progress float64
	err      string
	result   any
	logs     []string
	duration int64 // 时长（微秒），用于计算进度
	finished bool
	dropped  bool
}

func newJob(root, op string, params map[string]any) (*Job, error) {
	id, err := randomID()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Job{
		ID:        id,
		Op:        op,
		Dir:       dir,
		Params:    params,
		CreatedAt: time.Now(),
		ctx:       ctx,
		cancel:    cancel,
		state:     JobQueued,
	}, nil
}

func randomID() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (j *Job) snapshot() map[string]any {
	j.mu.Lock()
	defer j.mu.Unlock()
	return map[string]any{
		"id":         j.ID,
		"op":         j.Op,
		"state":      j.state,
		"progress":   j.progress,
		"error":      j.err,
		"outputName": j.OutputName,
		"mime":       j.Mime,
		"result":     j.result,
		"createdAt":  j.CreatedAt.UnixMilli(),
	}
}

func (j *Job) setState(state JobState) {
	j.mu.Lock()
	j.state = state
	j.mu.Unlock()
}

func (j *Job) setRunning() {
	j.mu.Lock()
	if j.state == JobQueued {
		j.state = JobRunning
	}
	j.mu.Unlock()
}

func (j *Job) setProgress(p float64) {
	j.mu.Lock()
	if j.state == JobRunning {
		j.progress = p
	}
	j.mu.Unlock()
}

func (j *Job) setDuration(d int64) {
	j.mu.Lock()
	j.duration = d
	j.mu.Unlock()
}

func (j *Job) addLog(line string) {
	j.mu.Lock()
	j.logs = append(j.logs, line)
	if len(j.logs) > 200 {
		j.logs = j.logs[len(j.logs)-200:]
	}
	j.mu.Unlock()
}

func (j *Job) logTail(n int) string {
	j.mu.Lock()
	defer j.mu.Unlock()
	start := len(j.logs) - n
	if start < 0 {
		start = 0
	}
	out := ""
	for _, line := range j.logs[start:] {
		out += line + "\n"
	}
	return out
}

func (j *Job) finish(state JobState, jobErr string, result any) {
	j.mu.Lock()
	j.state = state
	j.err = jobErr
	if result != nil {
		j.result = result
	}
	if state == JobCompleted {
		j.progress = 100
	}
	j.finished = true
	j.mu.Unlock()
	j.tryCleanup()
}

func (j *Job) isCanceled() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.state == JobCanceled
}

func (j *Job) isDropped() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.dropped
}

func (j *Job) markDropped() {
	j.mu.Lock()
	j.dropped = true
	j.mu.Unlock()
}

func (j *Job) tryCleanup() {
	j.mu.Lock()
	should := j.dropped && j.finished
	j.mu.Unlock()
	if should {
		_ = os.RemoveAll(j.Dir)
	}
}

// Manager 管理所有 ffmpeg 作业，并限制同时执行的数量。
type Manager struct {
	root string
	sem  chan struct{}

	mu     sync.Mutex
	jobs   map[string]*Job
	closed bool

	wg     sync.WaitGroup
	stopCh chan struct{}
}

// NewManager 创建作业管理器；root 是作业目录根。
func NewManager(root string) *Manager {
	m := &Manager{
		root:   root,
		sem:    make(chan struct{}, 2),
		jobs:   map[string]*Job{},
		stopCh: make(chan struct{}),
	}
	go m.sweepLoop()
	return m
}

var (
	defaultManagerOnce sync.Once
	defaultManager     *Manager
)

// DefaultManager 返回全局作业管理器（目录为 uploads/video/jobs）。
func DefaultManager() *Manager {
	defaultManagerOnce.Do(func() {
		defaultManager = NewManager(config.VideoJobsDir())
	})
	return defaultManager
}

// Create 新建一个排队中的作业。
func (m *Manager) Create(op string, params map[string]any) (*Job, error) {
	if !IsSupportedOp(op) {
		return nil, errors.New("unsupported op")
	}
	j, err := newJob(m.root, op, params)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		_ = os.RemoveAll(j.Dir)
		return nil, errors.New("manager closed")
	}
	m.jobs[j.ID] = j
	m.mu.Unlock()
	return j, nil
}

// Start 把作业交给执行协程（超过并发上限时排队）。
func (m *Manager) Start(j *Job) {
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()

		select {
		case m.sem <- struct{}{}:
			defer func() { <-m.sem }()
		case <-j.ctx.Done():
			j.finish(JobCanceled, "已取消", nil)
			return
		case <-m.stopCh:
			j.finish(JobCanceled, "服务已关闭", nil)
			return
		}

		if j.isCanceled() {
			j.finish(JobCanceled, "已取消", nil)
			return
		}
		m.runJob(j)
	}()
}

// Get 返回作业快照。
func (m *Manager) Get(id string) (map[string]any, bool) {
	m.mu.Lock()
	j := m.jobs[id]
	m.mu.Unlock()
	if j == nil {
		return nil, false
	}
	return j.snapshot(), true
}

// OutputFile 返回已完成的产物路径与元信息。
func (m *Manager) OutputFile(id string) (path, name, mime string, state JobState, err error) {
	m.mu.Lock()
	j := m.jobs[id]
	m.mu.Unlock()
	if j == nil {
		return "", "", "", "", ErrJobNotFound
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.OutputPath, j.OutputName, j.Mime, j.state, nil
}

// Drop 取消作业、移除记录并尽量清理目录。
func (m *Manager) Drop(id string) bool {
	m.mu.Lock()
	j := m.jobs[id]
	if j != nil {
		delete(m.jobs, id)
	}
	m.mu.Unlock()
	if j == nil {
		return false
	}
	j.markDropped()
	j.cancel()
	j.tryCleanup()
	return true
}

// CloseDefault 关闭全局作业管理器（仅在应用退出时调用）。
func CloseDefault() {
	if defaultManager != nil {
		defaultManager.Close()
	}
	if defaultExportManager != nil {
		defaultExportManager.Close()
	}
}

// Close 取消所有作业并等待执行协程退出。
func (m *Manager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	jobs := make([]*Job, 0, len(m.jobs))
	for _, j := range m.jobs {
		jobs = append(jobs, j)
	}
	m.mu.Unlock()

	close(m.stopCh)
	for _, j := range jobs {
		j.cancel()
	}

	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}

	// 退出时统一清理作业目录；残留进程已由 killTree 结束。
	for _, j := range jobs {
		_ = os.RemoveAll(j.Dir)
	}
}

// sweepLoop 定期清理超时的作业目录，避免异常退出后残留。
func (m *Manager) sweepLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-m.stopCh:
			return
		case <-ticker.C:
			m.sweep()
		}
	}
}

func (m *Manager) sweep() {
	const ttl = 30 * time.Minute
	now := time.Now()

	m.mu.Lock()
	var stale []*Job
	for id, j := range m.jobs {
		if now.Sub(j.CreatedAt) > ttl {
			stale = append(stale, j)
			delete(m.jobs, id)
		}
	}
	m.mu.Unlock()

	for _, j := range stale {
		j.cancel()
		j.markDropped()
		j.mu.Lock()
		finished := j.finished
		j.mu.Unlock()
		if finished {
			_ = os.RemoveAll(j.Dir)
		}
	}

	// 清理磁盘上已无对应作业记录的残留目录。
	entries, err := os.ReadDir(m.root)
	if err != nil {
		return
	}
	m.mu.Lock()
	live := make(map[string]bool, len(m.jobs))
	for id := range m.jobs {
		live[id] = true
	}
	m.mu.Unlock()
	for _, entry := range entries {
		name := entry.Name()
		info, err := entry.Info()
		if err != nil || now.Sub(info.ModTime()) <= ttl {
			continue
		}
		if entry.IsDir() {
			if !live[name] {
				_ = os.RemoveAll(filepath.Join(m.root, name))
			}
			continue
		}
		// 进程异常退出时可能残留未完成的上传临时文件。
		if strings.HasPrefix(name, "upload-") {
			_ = os.Remove(filepath.Join(m.root, name))
		}
	}
}
