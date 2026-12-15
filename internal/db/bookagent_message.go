package db

import (
	"database/sql"
	"encoding/json"
	"time"
)

// BookAgentMessage 是单个 Agent 节点的一条私有消息记录。
// 每个节点只读写自己的 agent 分区，实现上下文的物理隔离。
type BookAgentMessage struct {
	ID         string          `json:"id"`
	BookID     string          `json:"bookId"`
	Agent      string          `json:"agent"`
	Seq        int64           `json:"seq"`
	Role       string          `json:"role"`
	Content    string          `json:"content"`
	ToolCalls  json.RawMessage `json:"toolCalls"`
	ToolCallID string          `json:"toolCallId"`
	Name       string          `json:"name"`
	CreatedAt  int64           `json:"createdAt"`
}

// bookAgentMessageRetention 限制单个节点保留的历史条数，避免无限膨胀。
const bookAgentMessageRetention = 120

const bookAgentMessageColumns = "id, bookId, agent, seq, role, content, toolCalls, toolCallId, name, createdAt"

// AppendBookAgentMessage 追加一条节点私有消息，并裁剪过旧记录。
func AppendBookAgentMessage(m *BookAgentMessage) error {
	if m.ID == "" {
		m.ID = NewID()
	}
	if len(m.ToolCalls) == 0 {
		m.ToolCalls = json.RawMessage("[]")
	}
	var maxSeq sql.NullInt64
	_ = DB().QueryRow(
		"SELECT MAX(seq) FROM bookAgentMessages WHERE bookId = ? AND agent = ?",
		m.BookID, m.Agent,
	).Scan(&maxSeq)
	m.Seq = maxSeq.Int64 + 1
	now := time.Now().UnixMilli()
	if _, err := DB().Exec(
		"INSERT INTO bookAgentMessages ("+bookAgentMessageColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		m.ID, m.BookID, m.Agent, m.Seq, m.Role, m.Content, string(m.ToolCalls), m.ToolCallID, m.Name, now,
	); err != nil {
		return err
	}
	m.CreatedAt = now
	_, _ = DB().Exec(
		"DELETE FROM bookAgentMessages WHERE bookId = ? AND agent = ? AND seq <= ?",
		m.BookID, m.Agent, m.Seq-bookAgentMessageRetention,
	)
	return nil
}

// ListBookAgentMessages 按时间顺序返回某节点最近 limit 条私有消息。
func ListBookAgentMessages(bookID, agent string, limit int) ([]BookAgentMessage, error) {
	if limit <= 0 || limit > bookAgentMessageRetention {
		limit = bookAgentMessageRetention
	}
	rows, err := DB().Query(
		"SELECT "+bookAgentMessageColumns+" FROM bookAgentMessages WHERE bookId = ? AND agent = ? ORDER BY seq DESC LIMIT ?",
		bookID, agent, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BookAgentMessage{}
	for rows.Next() {
		var m BookAgentMessage
		var toolCalls sql.NullString
		if err := rows.Scan(&m.ID, &m.BookID, &m.Agent, &m.Seq, &m.Role, &m.Content,
			&toolCalls, &m.ToolCallID, &m.Name, &m.CreatedAt); err != nil {
			return nil, err
		}
		m.ToolCalls = normalizeJSON(toolCalls.String, "[]")
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// ClearBookAgentMessages 清空某节点的私有历史；agent 为空时清空整本书。
func ClearBookAgentMessages(bookID, agent string) error {
	if agent == "" {
		_, err := DB().Exec("DELETE FROM bookAgentMessages WHERE bookId = ?", bookID)
		return err
	}
	_, err := DB().Exec("DELETE FROM bookAgentMessages WHERE bookId = ? AND agent = ?", bookID, agent)
	return err
}
