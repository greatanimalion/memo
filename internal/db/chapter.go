package db

import (
	"database/sql"
	"encoding/json"
	"strings"

	// "strings" // isAi 分流后不再使用字符串判空
	"time"
)

// hydrateChapter 把数据库中的 txt 路径还原成正文。
// 兼容旧数据：非 books/ 开头的值视为已经内联的正文，原样返回。
func hydrateChapter(c *Chapter) {
	if c == nil {
		return
	}
	if isBookFilePath(c.Content) {
		if text, err := readBookFile(c.Content); err == nil {
			c.Content = text
		}
	}
	if isBookFilePath(c.AIRes) {
		if text, err := readBookFile(c.AIRes); err == nil {
			c.AIRes = text
		}
	}
}

// getChapterRaw 读取未还原正文的章节记录（content/aiRes 可能是 txt 路径）。
func getChapterRaw(id string) (*Chapter, error) {
	return scanChapter(DB().QueryRow("SELECT "+chapterColumns+" FROM chapters WHERE id = ?", id))
}

// saveChapterText 把正文写入 txt 文件并返回相对路径。
// text 为空时删除旧文件并返回空路径。
func saveChapterText(stem, text string, ai bool, oldRel string) (string, error) {
	rel := ""
	if strings.TrimSpace(text) != "" {
		if stem == "" {
			return "", nil
		}
		rel = stem + ".txt"
		if ai {
			rel = stem + ".ai.txt"
		}
		if err := writeBookFile(rel, text); err != nil {
			return "", err
		}
	}
	if oldRel != "" && oldRel != rel {
		removeBookFile(oldRel)
	}
	return rel, nil
}

func anyToInt64(value any) (int64, bool) {
	switch n := value.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case int32:
		return int64(n), true
	case float64:
		return int64(n), true
	case json.Number:
		v, err := n.Int64()
		return v, err == nil
	}
	return 0, false
}

// Chapter 对应 `chapters` 表，包含完整正文内容。
type Chapter struct {
	ID        string          `json:"id"`
	BookID    string          `json:"bookId"`
	Title     string          `json:"title"`
	Content   string          `json:"content"`
	AIRes     string          `json:"aiRes"`
	IsAI      int64           `json:"isAi"`
	WordCount int64           `json:"wordCount"`
	VolumeID  *string         `json:"volumeId"`
	Order     int64           `json:"order"`
	CreatedAt int64           `json:"createdAt"`
	UpdatedAt int64           `json:"updatedAt"`
	Metadata  json.RawMessage `json:"metadata"`
}

// ChapterMeta 是 GET /books/:id/detail 使用的不含正文的投影结构。
type ChapterMeta struct {
	ID        string  `json:"id"`
	BookID    string  `json:"bookId"`
	Title     string  `json:"title"`
	IsAI      int64   `json:"isAi"`
	WordCount int64   `json:"wordCount"`
	VolumeID  *string `json:"volumeId"`
	Order     int64   `json:"order"`
	CreatedAt int64   `json:"createdAt"`
	UpdatedAt int64   `json:"updatedAt"`
}

// EffectiveContent 返回供 AI 读取的章节正文：
// isAi=1（AI 写的）读 aiRes，isAi=0（人工写的）读 content。
func (c *Chapter) EffectiveContent() string {
	if c == nil {
		return ""
	}
	if c.IsAI != 0 {
		return c.AIRes
	}
	return c.Content
}

const chapterColumns = "id, bookId, title, content, aiRes, isAi, wordCount, volumeId, `order`, createdAt, updatedAt, metadata"
const chapterMetaColumns = "id, bookId, title, isAi, wordCount, volumeId, `order`, createdAt, updatedAt"

func scanChapter(row rowScanner) (*Chapter, error) {
	c := &Chapter{}
	var vol, meta sql.NullString
	var created, updated sql.NullInt64
	err := row.Scan(&c.ID, &c.BookID, &c.Title, &c.Content, &c.AIRes, &c.IsAI, &c.WordCount, &vol, &c.Order, &created, &updated, &meta)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c.Metadata = normalizeJSON(meta.String, "{}")
	if vol.Valid {
		v := vol.String
		c.VolumeID = &v
	}
	if created.Valid {
		c.CreatedAt = created.Int64
	}
	if updated.Valid {
		c.UpdatedAt = updated.Int64
	}
	return c, nil
}

func scanChapterMeta(row rowScanner) (*ChapterMeta, error) {
	c := &ChapterMeta{}
	var vol sql.NullString
	var created, updated sql.NullInt64
	err := row.Scan(&c.ID, &c.BookID, &c.Title, &c.IsAI, &c.WordCount, &vol, &c.Order, &created, &updated)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if vol.Valid {
		v := vol.String
		c.VolumeID = &v
	}
	if created.Valid {
		c.CreatedAt = created.Int64
	}
	if updated.Valid {
		c.UpdatedAt = updated.Int64
	}
	return c, nil
}

func GetChaptersByBookID(bookID string) ([]Chapter, error) {
	rows, err := DB().Query("SELECT "+chapterColumns+" FROM chapters WHERE bookId = ? ORDER BY `order` ASC", bookID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Chapter{}
	for rows.Next() {
		c, err := scanChapter(rows)
		if err != nil {
			return nil, err
		}
		hydrateChapter(c)
		out = append(out, *c)
	}
	return out, rows.Err()
}

func GetChapterMetaByBookID(bookID string) ([]ChapterMeta, error) {
	rows, err := DB().Query("SELECT "+chapterMetaColumns+" FROM chapters WHERE bookId = ? ORDER BY `order` ASC", bookID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChapterMeta{}
	for rows.Next() {
		c, err := scanChapterMeta(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

// FindChaptersByTitle 按章节标题做模糊匹配（SQL LIKE，忽略大小写）。
// 标题完全匹配的排在前面，其余按更新时间倒序（越近改过的越靠前，便于用户按时间判断）；
// bookID 为空时在全部书籍中搜索。title 为空时返回空结果，避免把整本书的章节都当成命中。
func FindChaptersByTitle(bookID, title string) ([]ChapterMeta, error) {
	keyword := strings.TrimSpace(title)
	if keyword == "" {
		return nil, nil
	}
	sqlText := "SELECT " + chapterMetaColumns + " FROM chapters WHERE title LIKE ? ESCAPE '\\'"
	args := []any{"%" + escapeLike(keyword) + "%"}
	if id := strings.TrimSpace(bookID); id != "" {
		sqlText += " AND bookId = ?"
		args = append(args, id)
	}
	sqlText += " ORDER BY CASE WHEN title = ? THEN 0 ELSE 1 END, updatedAt DESC LIMIT 20"
	args = append(args, keyword)

	rows, err := DB().Query(sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChapterMeta{}
	for rows.Next() {
		c, err := scanChapterMeta(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

func GetChapter(id string) (*Chapter, error) {
	c, err := getChapterRaw(id)
	if err != nil {
		return nil, err
	}
	hydrateChapter(c)
	return c, nil
}

// GetChapterByOrder 按书籍与序号读取单章，避免为取上一章而载入全部正文。
func GetChapterByOrder(bookID string, order int64) (*Chapter, error) {
	c, err := scanChapter(DB().QueryRow(
		"SELECT "+chapterColumns+" FROM chapters WHERE bookId = ? AND `order` = ? LIMIT 1", bookID, order))
	if err != nil {
		return nil, err
	}
	hydrateChapter(c)
	return c, nil
}

// GetLastChapterByBookID 读取某本书序号最大的章节（通常是最近写入的一章）。
func GetLastChapterByBookID(bookID string) (*Chapter, error) {
	c, err := scanChapter(DB().QueryRow(
		"SELECT "+chapterColumns+" FROM chapters WHERE bookId = ? ORDER BY `order` DESC LIMIT 1", bookID))
	if err != nil {
		return nil, err
	}
	hydrateChapter(c)
	return c, nil
}

func CreateChapter(c *Chapter) (*Chapter, error) {
	now := time.Now().UnixMilli()
	created := c.CreatedAt
	if created == 0 {
		created = now
	}
	updated := c.UpdatedAt
	if updated == 0 {
		updated = now
	}
	meta := c.Metadata
	if len(meta) == 0 {
		meta = json.RawMessage("{}")
	}
	// `order` 未指定（0 或负数）时按本书当前最大序号 +1 自动递增，
	// 调用方无需再自行计算；显式传入的正序号保持不变。
	if c.Order <= 0 {
		max, err := GetMaxChapterOrder(c.BookID)
		if err != nil {
			return nil, err
		}
		c.Order = max + 1
	}
	// 正文与 AI 回答分别落到 txt 文件，数据库只保存相对路径。
	stem := chapterFileStem(c.BookID, c.VolumeID, c.Order, c.Title)
	contentPath, err := saveChapterText(stem, c.Content, false, "")
	if err != nil {
		return nil, err
	}
	aiPath, err := saveChapterText(stem, c.AIRes, true, "")
	if err != nil {
		return nil, err
	}
	c.Content = contentPath
	c.AIRes = aiPath
	if _, err := DB().Exec(
		"INSERT INTO chapters (id, bookId, title, content, aiRes, isAi, wordCount, volumeId, `order`, createdAt, updatedAt, metadata) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		c.ID, c.BookID, c.Title, c.Content, c.AIRes, c.IsAI, c.WordCount, c.VolumeID, c.Order, created, updated, string(meta),
	); err != nil {
		return nil, err
	}
	c.Metadata = meta
	c.CreatedAt = now
	c.UpdatedAt = now
	return GetChapter(c.ID)
}

func UpdateChapter(id string, updates map[string]any) (*Chapter, error) {
	before, err := getChapterRaw(id)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, nil
	}

	// 先计算更新后的标题/序号/所属卷，确定文件的最新路径。
	title := before.Title
	if value, has := updates["title"]; has {
		if text, ok := value.(string); ok {
			title = text
		}
	}
	order := before.Order
	if value, has := updates["order"]; has {
		if n, ok := anyToInt64(value); ok {
			order = n
		}
	}
	volumeID := before.VolumeID
	if value, has := updates["volumeId"]; has {
		switch v := value.(type) {
		case *string:
			volumeID = v
		case string:
			text := v
			if strings.TrimSpace(text) == "" {
				volumeID = nil
			} else {
				volumeID = &text
			}
		case nil:
			volumeID = nil
		}
	}
	stem := chapterFileStem(before.BookID, volumeID, order, title)

	if value, has := updates["content"]; has {
		text, _ := value.(string)
		rel, err := saveChapterText(stem, text, false, before.Content)
		if err != nil {
			return nil, err
		}
		updates["content"] = rel
	} else if stem != "" && isBookFilePath(before.Content) {
		rel := stem + ".txt"
		if rel != before.Content {
			if err := moveBookFile(before.Content, rel); err != nil {
				return nil, err
			}
			updates["content"] = rel
		}
	}

	if value, has := updates["aiRes"]; has {
		text, _ := value.(string)
		rel, err := saveChapterText(stem, text, true, before.AIRes)
		if err != nil {
			return nil, err
		}
		updates["aiRes"] = rel
	} else if stem != "" && isBookFilePath(before.AIRes) {
		rel := stem + ".ai.txt"
		if rel != before.AIRes {
			if err := moveBookFile(before.AIRes, rel); err != nil {
				return nil, err
			}
			updates["aiRes"] = rel
		}
	}

	updates["updatedAt"] = time.Now().UnixMilli()
	setClause, args := buildQuotedUpdate(updates, "id")
	if setClause == "" {
		return GetChapter(id)
	}
	args = append(args, id)
	if _, err := DB().Exec("UPDATE chapters SET "+setClause+" WHERE id = ?", args...); err != nil {
		return nil, err
	}
	return GetChapter(id)
}

func DeleteChapter(id string) (bool, error) {
	before, err := getChapterRaw(id)
	if err != nil {
		return false, err
	}
	res, err := DB().Exec("DELETE FROM chapters WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if n > 0 && before != nil {
		removeBookFile(before.Content)
		removeBookFile(before.AIRes)
	}
	return n > 0, nil
}

func DeleteChaptersByBookID(bookID string) error {
	_, err := DB().Exec("DELETE FROM chapters WHERE bookId = ?", bookID)
	return err
}

func GetMaxChapterOrder(bookID string) (int64, error) {
	var max sql.NullInt64
	if err := DB().QueryRow("SELECT MAX(`order`) FROM chapters WHERE bookId = ?", bookID).Scan(&max); err != nil {
		return 0, err
	}
	if max.Valid {
		return max.Int64, nil
	}
	return 0, nil
}
