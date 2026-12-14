package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// ErrChapterVersionCurrent 表示尝试删除正在使用的当前版本。
var ErrChapterVersionCurrent = errors.New("当前版本不能删除")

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

// chapterTextOf 把数据库字段（可能是文件路径，也可能是旧版内联正文）还原为文本。
func chapterTextOf(value string) string {
	if isBookFilePath(value) {
		if text, err := readBookFile(value); err == nil {
			return text
		}
		return ""
	}
	return value
}

// Chapter 对应 `chapters` 表，包含完整正文内容。
type Chapter struct {
	ID               string          `json:"id"`
	BookID           string          `json:"bookId"`
	Title            string          `json:"title"`
	Content          string          `json:"content"`
	AIRes            string          `json:"aiRes"`
	IsAI             int64           `json:"isAi"`
	WordCount        int64           `json:"wordCount"`
	VolumeID         *string         `json:"volumeId"`
	Order            int64           `json:"order"`
	CreatedAt        int64           `json:"createdAt"`
	UpdatedAt        int64           `json:"updatedAt"`
	Metadata         json.RawMessage `json:"metadata"`
	CurrentVersionID string          `json:"currentVersionId"`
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

// 版本创建者标识。
const (
	ChapterVersionByUser = "user"
	ChapterVersionByAI   = "ai"
)

// ChapterVersion 对应 `chapterVersions` 表：一次正文变更的不可变快照。
// contentFile/aiResFile 保存该版本正文文件在 uploads 下的相对路径。
type ChapterVersion struct {
	ID          string `json:"id"`
	ChapterID   string `json:"chapterId"`
	BookID      string `json:"bookId"`
	ContentFile string `json:"contentFile"`
	AIResFile   string `json:"aiResFile"`
	WordCount   int64  `json:"wordCount"`
	IsAI        int64  `json:"isAi"`
	CreatedBy   string `json:"createdBy"`
	CreatedAt   int64  `json:"createdAt"`
	IsCurrent   int64  `json:"isCurrent"`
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

const chapterColumns = "id, bookId, title, content, aiRes, isAi, wordCount, volumeId, `order`, createdAt, updatedAt, metadata, currentVersionId"
const chapterMetaColumns = "id, bookId, title, isAi, wordCount, volumeId, `order`, createdAt, updatedAt"

func scanChapter(row rowScanner) (*Chapter, error) {
	c := &Chapter{}
	var vol, meta sql.NullString
	var created, updated sql.NullInt64
	err := row.Scan(&c.ID, &c.BookID, &c.Title, &c.Content, &c.AIRes, &c.IsAI, &c.WordCount, &vol, &c.Order, &created, &updated, &meta, &c.CurrentVersionID)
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

// ──────────────────── 版本文件与记录 ────────────────────

// writeChapterVersionFiles 把一次变更的正文写入该版本独立的文件，
// 返回 content / aiRes 的相对路径（空正文返回空路径）。
func writeChapterVersionFiles(stem, versionID, content, aiRes string) (string, string, error) {
	writeFile := func(ai bool, text string) (string, error) {
		if stem == "" || strings.TrimSpace(text) == "" {
			return "", nil
		}
		name := versionID + ".txt"
		if ai {
			name = versionID + ".ai.txt"
		}
		rel := stem + "/" + name
		if err := writeBookFile(rel, text); err != nil {
			return "", err
		}
		return rel, nil
	}
	contentPath, err := writeFile(false, content)
	if err != nil {
		return "", "", err
	}
	aiPath, err := writeFile(true, aiRes)
	if err != nil {
		return "", "", err
	}
	return contentPath, aiPath, nil
}

// updateChapterVersionFile 覆写当前版本的正文文件；路径为空时按版本 id 生成文件。
func updateChapterVersionFile(stem, versionID string, ai bool, path, text string) (string, error) {
	if strings.TrimSpace(text) == "" {
		if isBookFilePath(path) {
			removeBookFile(path)
		}
		return "", nil
	}
	target := path
	if !isBookFilePath(target) {
		name := versionID + ".txt"
		if ai {
			name = versionID + ".ai.txt"
		}
		target = stem + "/" + name
	}
	if err := writeBookFile(target, text); err != nil {
		return "", err
	}
	return target, nil
}

func insertChapterVersion(v *ChapterVersion) error {
	_, err := DB().Exec(
		"INSERT INTO chapterVersions (id, chapterId, bookId, contentFile, aiResFile, wordCount, isAi, createdBy, createdAt) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		v.ID, v.ChapterID, v.BookID, v.ContentFile, v.AIResFile, v.WordCount, v.IsAI, v.CreatedBy, v.CreatedAt,
	)
	return err
}

// versionAuthor 根据本次更新判断版本由谁产生。
func versionAuthor(updates map[string]any, contentChanged, aiChanged bool) string {
	if value, has := updates["isAi"]; has {
		if n, ok := anyToInt64(value); ok {
			if n != 0 {
				return ChapterVersionByAI
			}
			return ChapterVersionByUser
		}
	}
	if aiChanged && !contentChanged {
		return ChapterVersionByAI
	}
	return ChapterVersionByUser
}

// ListChapterVersions 返回章节的全部版本（新版本在前），isCurrent 标记当前版本。
func ListChapterVersions(chapterID string) ([]ChapterVersion, error) {
	rows, err := DB().Query(
		"SELECT v.id, v.chapterId, v.bookId, v.contentFile, v.aiResFile, v.wordCount, v.isAi, v.createdBy, v.createdAt,"+
			" CASE WHEN c.currentVersionId = v.id THEN 1 ELSE 0 END"+
			" FROM chapterVersions v JOIN chapters c ON c.id = v.chapterId"+
			" WHERE v.chapterId = ? ORDER BY v.createdAt DESC, v.rowid DESC", chapterID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChapterVersion{}
	for rows.Next() {
		var v ChapterVersion
		if err := rows.Scan(&v.ID, &v.ChapterID, &v.BookID, &v.ContentFile, &v.AIResFile, &v.WordCount, &v.IsAI, &v.CreatedBy, &v.CreatedAt, &v.IsCurrent); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// currentChapterVersion 读取章节当前版本；id 为空时返回 nil。
func currentChapterVersion(id string) (*ChapterVersion, error) {
	if id == "" {
		return nil, nil
	}
	return GetChapterVersion(id)
}

// GetChapterVersion 读取单个版本记录。
func GetChapterVersion(id string) (*ChapterVersion, error) {
	v := &ChapterVersion{}
	err := DB().QueryRow(
		"SELECT id, chapterId, bookId, contentFile, aiResFile, wordCount, isAi, createdBy, createdAt"+
			" FROM chapterVersions WHERE id = ?", id,
	).Scan(&v.ID, &v.ChapterID, &v.BookID, &v.ContentFile, &v.AIResFile, &v.WordCount, &v.IsAI, &v.CreatedBy, &v.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return v, nil
}

// SnapshotChapterVersion 以当前正文新建一个用户版本，并把它设为当前版本。
// 之后的编辑会覆盖这个当前版本的文件，直到用户再次手动新建版本。
func SnapshotChapterVersion(chapterID string) (*Chapter, error) {
	before, err := getChapterRaw(chapterID)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, nil
	}
	version, err := snapshotFromTexts(before, chapterTextOf(before.Content), chapterTextOf(before.AIRes), before.IsAI, ChapterVersionByUser)
	if err != nil {
		return nil, err
	}
	if _, err := DB().Exec(
		"UPDATE chapters SET content = ?, aiRes = ?, currentVersionId = ?, updatedAt = ? WHERE id = ?",
		version.ContentFile, version.AIResFile, version.ID, time.Now().UnixMilli(), chapterID,
	); err != nil {
		return nil, err
	}
	return GetChapter(chapterID)
}

// snapshotFromTexts 把给定正文写成一份新的版本文件并插入版本记录。
func snapshotFromTexts(chapter *Chapter, content, aiRes string, isAI int64, author string) (*ChapterVersion, error) {
	versionID := NewID()
	stem := chapterFileStem(chapter.BookID, chapter.VolumeID, chapter.Order, chapter.Title)
	contentPath, aiPath, err := writeChapterVersionFiles(stem, versionID, content, aiRes)
	if err != nil {
		return nil, err
	}
	version := &ChapterVersion{
		ID:          versionID,
		ChapterID:   chapter.ID,
		BookID:      chapter.BookID,
		ContentFile: contentPath,
		AIResFile:   aiPath,
		WordCount:   chapter.WordCount,
		IsAI:        isAI,
		CreatedBy:   author,
		CreatedAt:   time.Now().UnixMilli(),
	}
	if err := insertChapterVersion(version); err != nil {
		return nil, err
	}
	return version, nil
}

// RestoreChapterVersion 把章节切换到指定历史版本：只更新当前版本指针与正文路径，
// 不会新建版本，也不会改动任何版本文件。
func RestoreChapterVersion(chapterID, versionID string) (*Chapter, error) {
	v, err := GetChapterVersion(versionID)
	if err != nil {
		return nil, err
	}
	if v == nil || v.ChapterID != chapterID {
		return nil, nil
	}
	if _, err := DB().Exec(
		"UPDATE chapters SET content = ?, aiRes = ?, isAi = ?, wordCount = ?, currentVersionId = ?, updatedAt = ? WHERE id = ?",
		v.ContentFile, v.AIResFile, v.IsAI, v.WordCount, v.ID, time.Now().UnixMilli(), chapterID,
	); err != nil {
		return nil, err
	}
	return GetChapter(chapterID)
}

// DeleteChapterVersion 删除一个非当前的历史版本，并清理它独占的正文文件。
func DeleteChapterVersion(chapterID, versionID string) (bool, error) {
	v, err := GetChapterVersion(versionID)
	if err != nil {
		return false, err
	}
	if v == nil || v.ChapterID != chapterID {
		return false, nil
	}
	chapter, err := getChapterRaw(chapterID)
	if err != nil {
		return false, err
	}
	if chapter != nil && chapter.CurrentVersionID == versionID {
		return false, ErrChapterVersionCurrent
	}
	res, err := DB().Exec("DELETE FROM chapterVersions WHERE id = ? AND chapterId = ?", versionID, chapterID)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	for _, path := range []string{v.ContentFile, v.AIResFile} {
		if !isBookFilePath(path) {
			continue
		}
		var refs int64
		if err := DB().QueryRow(
			"SELECT (SELECT COUNT(1) FROM chapterVersions WHERE contentFile = ? OR aiResFile = ?)"+
				" + (SELECT COUNT(1) FROM chapters WHERE content = ? OR aiRes = ?)",
			path, path, path, path,
		).Scan(&refs); err != nil {
			return true, err
		}
		if refs == 0 {
			removeBookFile(path)
		}
	}
	return true, nil
}

// removeChapterVersions 删除章节所有版本记录及其正文文件。
func removeChapterVersions(chapterID string) error {
	rows, err := DB().Query("SELECT contentFile, aiResFile FROM chapterVersions WHERE chapterId = ?", chapterID)
	if err != nil {
		return err
	}
	paths := []string{}
	for rows.Next() {
		var content, aiRes string
		if err := rows.Scan(&content, &aiRes); err != nil {
			rows.Close()
			return err
		}
		if content != "" {
			paths = append(paths, content)
		}
		if aiRes != "" {
			paths = append(paths, aiRes)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, p := range paths {
		removeBookFile(p)
	}
	_, err = DB().Exec("DELETE FROM chapterVersions WHERE chapterId = ?", chapterID)
	return err
}

// migrateChapterVersions 为没有版本指针的历史章节补一条初始版本。
// 旧版正文可能仍是内联文本，这里原样登记，读取时由 chapterTextOf 兼容。
// 注意：迁移在 db.Open 的 sync.Once 内部执行，必须使用传入的句柄，
// 不能再调用 DB()（会重入 Open 造成死锁）。
func migrateChapterVersions(h *sql.DB) error {
	rows, err := h.Query(
		"SELECT id, bookId, content, aiRes, isAi, wordCount, updatedAt FROM chapters WHERE currentVersionId = ''",
	)
	if err != nil {
		return err
	}
	type legacyChapter struct {
		id        string
		bookID    string
		content   string
		aiRes     string
		isAI      int64
		wordCount int64
		updatedAt int64
	}
	pending := []legacyChapter{}
	for rows.Next() {
		item := legacyChapter{}
		var updated sql.NullInt64
		if err := rows.Scan(&item.id, &item.bookID, &item.content, &item.aiRes, &item.isAI, &item.wordCount, &updated); err != nil {
			rows.Close()
			return err
		}
		if updated.Valid {
			item.updatedAt = updated.Int64
		}
		pending = append(pending, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, item := range pending {
		versionID := NewID()
		createdAt := item.updatedAt
		if createdAt <= 0 {
			createdAt = time.Now().UnixMilli()
		}
		author := ChapterVersionByUser
		if item.isAI != 0 {
			author = ChapterVersionByAI
		}
		if _, err := h.Exec(
			"INSERT INTO chapterVersions (id, chapterId, bookId, contentFile, aiResFile, wordCount, isAi, createdBy, createdAt) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
			versionID, item.id, item.bookID, item.content, item.aiRes, item.wordCount, item.isAI, author, createdAt,
		); err != nil {
			return err
		}
		if _, err := h.Exec("UPDATE chapters SET currentVersionId = ? WHERE id = ?", versionID, item.id); err != nil {
			return err
		}
	}
	return nil
}

// ──────────────────── 查询 ────────────────────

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

// ──────────────────── 写入 ────────────────────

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
	// 正文落成该章节的初始版本文件，数据库记录版本 id 与文件路径。
	versionID := NewID()
	stem := chapterFileStem(c.BookID, c.VolumeID, c.Order, c.Title)
	contentPath, aiPath, err := writeChapterVersionFiles(stem, versionID, c.Content, c.AIRes)
	if err != nil {
		return nil, err
	}
	c.Content = contentPath
	c.AIRes = aiPath
	c.CurrentVersionID = versionID
	if _, err := DB().Exec(
		"INSERT INTO chapters (id, bookId, title, content, aiRes, isAi, wordCount, volumeId, `order`, createdAt, updatedAt, metadata, currentVersionId) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		c.ID, c.BookID, c.Title, c.Content, c.AIRes, c.IsAI, c.WordCount, c.VolumeID, c.Order, created, updated, string(meta), c.CurrentVersionID,
	); err != nil {
		return nil, err
	}
	author := ChapterVersionByUser
	if c.IsAI != 0 {
		author = ChapterVersionByAI
	}
	if err := insertChapterVersion(&ChapterVersion{
		ID:          versionID,
		ChapterID:   c.ID,
		BookID:      c.BookID,
		ContentFile: contentPath,
		AIResFile:   aiPath,
		WordCount:   c.WordCount,
		IsAI:        c.IsAI,
		CreatedBy:   author,
		CreatedAt:   updated,
	}); err != nil {
		return nil, err
	}
	c.Metadata = meta
	c.CreatedAt = created
	c.UpdatedAt = updated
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

	// 先计算更新后的标题/序号/所属卷，用于生成新版本文件路径。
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

	// 版本策略：用户保存不新建版本，只覆盖当前版本文件；
	// AI 生成正文时自动新建版本；若当前版本来自 AI 而用户开始修改，
	// 先按修改后的正文新建用户版本，避免覆盖 AI 生成的历史内容。
	beforeContent := chapterTextOf(before.Content)
	beforeAIRes := chapterTextOf(before.AIRes)
	contentText := beforeContent
	aiText := beforeAIRes
	contentChanged, aiChanged := false, false
	if value, has := updates["content"]; has {
		if text, ok := value.(string); ok {
			contentText = text
			contentChanged = text != beforeContent
		}
	}
	if value, has := updates["aiRes"]; has {
		if text, ok := value.(string); ok {
			aiText = text
			aiChanged = text != beforeAIRes
		}
	}

	if contentChanged || aiChanged {
		wordCount := before.WordCount
		if value, has := updates["wordCount"]; has {
			if n, ok := anyToInt64(value); ok {
				wordCount = n
			}
		}
		updates["wordCount"] = wordCount
		stem := chapterFileStem(before.BookID, volumeID, order, title)
		current, err := currentChapterVersion(before.CurrentVersionID)
		if err != nil {
			return nil, err
		}
		if !aiChanged && current != nil && current.CreatedBy != ChapterVersionByAI {
			contentPath := current.ContentFile
			if contentChanged {
				contentPath, err = updateChapterVersionFile(stem, current.ID, false, contentPath, contentText)
				if err != nil {
					return nil, err
				}
			}
			if _, err := DB().Exec(
				"UPDATE chapterVersions SET contentFile = ?, wordCount = ? WHERE id = ?",
				contentPath, wordCount, current.ID,
			); err != nil {
				return nil, err
			}
			updates["content"] = contentPath
			updates["aiRes"] = current.AIResFile
		} else {
			isAI := before.IsAI
			if value, has := updates["isAi"]; has {
				if n, ok := anyToInt64(value); ok {
					isAI = n
				}
			}
			author := ChapterVersionByUser
			if aiChanged {
				author = ChapterVersionByAI
			}
			version, err := snapshotFromTexts(&Chapter{
				ID:        id,
				BookID:    before.BookID,
				VolumeID:  volumeID,
				Order:     order,
				Title:     title,
				WordCount: wordCount,
			}, contentText, aiText, isAI, author)
			if err != nil {
				return nil, err
			}
			updates["content"] = version.ContentFile
			updates["aiRes"] = version.AIResFile
			updates["currentVersionId"] = version.ID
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
	if before == nil {
		return false, nil
	}
	// 先清理版本文件，再删除章节行。
	if err := removeChapterVersions(id); err != nil {
		return false, err
	}
	res, err := DB().Exec("DELETE FROM chapters WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		// 兼容旧数据：正文可能未被版本表覆盖（历史内联/空版本指针）。
		removeBookFile(before.Content)
		removeBookFile(before.AIRes)
	}
	return n > 0, nil
}

func DeleteChaptersByBookID(bookID string) error {
	rows, err := DB().Query("SELECT id FROM chapters WHERE bookId = ?", bookID)
	if err != nil {
		return err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if err := removeChapterVersions(id); err != nil {
			return err
		}
	}
	_, err = DB().Exec("DELETE FROM chapters WHERE bookId = ?", bookID)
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
