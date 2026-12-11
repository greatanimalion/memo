package db

import (
	"database/sql"
	"encoding/json"
	"time"
)

// 本文件是长篇创作资料的数据层：
//   - bookBackgrounds：一本书一份背景设定（1:1）；
//   - outlines：总纲/卷纲/章纲的树形大纲；
//   - storylines：主线/支线及其推进进度；
//   - characterSnapshots：人物在某一章的完整状态快照。

// ──────────────────── 小说背景 ────────────────────

// BookBackground 是小说的背景设定，一本书仅一条。
type BookBackground struct {
	BookID    string          `json:"bookId"`
	Genre     string          `json:"genre"`
	Theme     string          `json:"theme"`
	Era       string          `json:"era"`
	Worldview string          `json:"worldview"`
	Setting   string          `json:"setting"`
	Tone      string          `json:"tone"`
	Synopsis  string          `json:"synopsis"`
	Rules     json.RawMessage `json:"rules"`
	Keywords  json.RawMessage `json:"keywords"`
	FilePath  string          `json:"filePath"`
	CreatedAt int64           `json:"createdAt"`
	UpdatedAt int64           `json:"updatedAt"`
}

const bookBackgroundColumns = "bookId, genre, theme, era, worldview, setting, tone, synopsis, rules, keywords, filePath, createdAt, updatedAt"

func scanBookBackground(row rowScanner) (*BookBackground, error) {
	bg := &BookBackground{}
	var genre, theme, era, worldview, setting, tone, synopsis, rules, keywords, filePath sql.NullString
	var created, updated sql.NullInt64
	if err := row.Scan(&bg.BookID, &genre, &theme, &era, &worldview, &setting, &tone, &synopsis,
		&rules, &keywords, &filePath, &created, &updated); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	bg.Genre = genre.String
	bg.Theme = theme.String
	bg.Era = era.String
	bg.Worldview = worldview.String
	bg.Setting = setting.String
	bg.Tone = tone.String
	bg.Synopsis = synopsis.String
	bg.Rules = normalizeJSON(rules.String, "[]")
	bg.Keywords = normalizeJSON(keywords.String, "[]")
	bg.FilePath = filePath.String
	bg.CreatedAt = created.Int64
	bg.UpdatedAt = updated.Int64
	return bg, nil
}

func GetBookBackground(bookID string) (*BookBackground, error) {
	bg, err := scanBookBackground(DB().QueryRow(
		"SELECT "+bookBackgroundColumns+" FROM bookBackgrounds WHERE bookId = ?", bookID))
	if err != nil {
		return nil, err
	}
	hydrateBackgroundFile(bg)
	return bg, nil
}

// SaveBookBackground 保存一本书的背景设定，存在则整体覆盖。
// 文本字段写入 背景/背景.txt，数据库只保存文件路径。
func SaveBookBackground(bg *BookBackground) (*BookBackground, error) {
	if bg == nil || bg.BookID == "" {
		return nil, nil
	}
	now := time.Now().UnixMilli()
	if len(bg.Rules) == 0 {
		bg.Rules = json.RawMessage("[]")
	}
	if len(bg.Keywords) == 0 {
		bg.Keywords = json.RawMessage("[]")
	}
	if path := backgroundFilePath(bg.BookID); path != "" {
		if err := writeBookFile(path, renderBackgroundFile(bg)); err != nil {
			return nil, err
		}
		bg.FilePath = path
	}
	if _, err := DB().Exec(
		"INSERT INTO bookBackgrounds ("+bookBackgroundColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) "+
			"ON CONFLICT(bookId) DO UPDATE SET genre = excluded.genre, theme = excluded.theme, era = excluded.era, "+
			"worldview = excluded.worldview, setting = excluded.setting, tone = excluded.tone, "+
			"synopsis = excluded.synopsis, rules = excluded.rules, keywords = excluded.keywords, "+
			"filePath = excluded.filePath, updatedAt = excluded.updatedAt",
		bg.BookID, bg.Genre, bg.Theme, bg.Era, bg.Worldview, bg.Setting, bg.Tone, bg.Synopsis,
		string(bg.Rules), string(bg.Keywords), bg.FilePath, now, now,
	); err != nil {
		return nil, err
	}
	return GetBookBackground(bg.BookID)
}

// ──────────────────── 大纲 ────────────────────

// Outline 是大纲节点。level 为 book/volume/chapter，
// parentId 形成树，volumeId/chapterId 关联正式卷章。
type Outline struct {
	ID        string `json:"id"`
	BookID    string `json:"bookId"`
	ParentID  string `json:"parentId"`
	VolumeID  string `json:"volumeId"`
	ChapterID string `json:"chapterId"`
	Level     string `json:"level"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	SortOrder int64  `json:"sortOrder"`
	Status    string `json:"status"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
}

const outlineColumns = "id, bookId, parentId, volumeId, chapterId, level, title, content, sortOrder, status, createdAt, updatedAt"

func scanOutline(row rowScanner) (*Outline, error) {
	o := &Outline{}
	var parent, volume, chapter, level, title, content, status sql.NullString
	var sortOrder, created, updated sql.NullInt64
	if err := row.Scan(&o.ID, &o.BookID, &parent, &volume, &chapter, &level, &title, &content,
		&sortOrder, &status, &created, &updated); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	o.ParentID = parent.String
	o.VolumeID = volume.String
	o.ChapterID = chapter.String
	o.Level = level.String
	if o.Level == "" {
		o.Level = "chapter"
	}
	o.Title = title.String
	o.Content = content.String
	o.SortOrder = sortOrder.Int64
	o.Status = status.String
	if o.Status == "" {
		o.Status = "planned"
	}
	o.CreatedAt = created.Int64
	o.UpdatedAt = updated.Int64
	return o, nil
}

func hydrateOutline(o *Outline) {
	if o == nil || !isBookFilePath(o.Content) {
		return
	}
	if text, err := readBookFile(o.Content); err == nil {
		o.Content = text
	}
}

func getOutlineRaw(id string) (*Outline, error) {
	return scanOutline(DB().QueryRow("SELECT "+outlineColumns+" FROM outlines WHERE id = ?", id))
}

func ListOutlines(bookID string) ([]Outline, error) {
	rows, err := DB().Query(
		"SELECT "+outlineColumns+" FROM outlines WHERE bookId = ? ORDER BY sortOrder ASC, createdAt ASC", bookID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Outline{}
	for rows.Next() {
		o, err := scanOutline(rows)
		if err != nil {
			return nil, err
		}
		if o != nil {
			hydrateOutline(o)
			out = append(out, *o)
		}
	}
	return out, rows.Err()
}

func GetOutline(id string) (*Outline, error) {
	o, err := getOutlineRaw(id)
	if err != nil {
		return nil, err
	}
	hydrateOutline(o)
	return o, nil
}

func CreateOutline(o *Outline) (*Outline, error) {
	if o == nil || o.BookID == "" {
		return nil, nil
	}
	now := time.Now().UnixMilli()
	if o.ID == "" {
		o.ID = NewID()
	}
	if o.Level == "" {
		o.Level = "chapter"
	}
	if o.Status == "" {
		o.Status = "planned"
	}
	if o.CreatedAt == 0 {
		o.CreatedAt = now
	}
	o.UpdatedAt = now
	// 大纲正文写入 txt，数据库只保存路径。
	if path := outlineFilePath(o); path != "" {
		if err := writeBookFile(path, o.Content); err != nil {
			return nil, err
		}
		o.Content = path
	}
	if _, err := DB().Exec(
		"INSERT INTO outlines ("+outlineColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		o.ID, o.BookID, o.ParentID, o.VolumeID, o.ChapterID, o.Level, o.Title, o.Content,
		o.SortOrder, o.Status, o.CreatedAt, o.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return GetOutline(o.ID)
}

func UpdateOutline(id string, updates map[string]any) (*Outline, error) {
	before, err := getOutlineRaw(id)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, nil
	}
	title := before.Title
	if value, has := updates["title"]; has {
		if text, ok := value.(string); ok {
			title = text
		}
	}
	sortOrder := before.SortOrder
	if value, has := updates["sortOrder"]; has {
		if n, ok := anyToInt64(value); ok {
			sortOrder = n
		}
	}
	candidate := *before
	candidate.Title = title
	candidate.SortOrder = sortOrder

	if value, has := updates["content"]; has {
		text, _ := value.(string)
		path := outlineFilePath(&candidate)
		if path != "" {
			if err := writeBookFile(path, text); err != nil {
				return nil, err
			}
			updates["content"] = path
			if before.Content != "" && before.Content != path {
				removeBookFile(before.Content)
			}
		}
	} else if isBookFilePath(before.Content) {
		if path := outlineFilePath(&candidate); path != "" && path != before.Content {
			if err := moveBookFile(before.Content, path); err != nil {
				return nil, err
			}
			updates["content"] = path
		}
	}

	updates["updatedAt"] = time.Now().UnixMilli()
	fields, args := buildUpdate(updates, "id")
	if len(fields) == 0 {
		return GetOutline(id)
	}
	args = append(args, id)
	if _, err := DB().Exec("UPDATE outlines SET "+joinFields(fields)+" WHERE id = ?", args...); err != nil {
		return nil, err
	}
	return GetOutline(id)
}

func DeleteOutline(id string) (bool, error) {
	before, err := getOutlineRaw(id)
	if err != nil {
		return false, err
	}
	res, err := DB().Exec("DELETE FROM outlines WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if n > 0 && before != nil {
		removeBookFile(before.Content)
	}
	return n > 0, nil
}

// ──────────────────── 主线 / 支线 ────────────────────

// Storyline 是一条叙事线：主线、支线或感情线等。
type Storyline struct {
	ID           string `json:"id"`
	BookID       string `json:"bookId"`
	Title        string `json:"title"`
	Type         string `json:"type"`
	Description  string `json:"description"`
	Goal         string `json:"goal"`
	Status       string `json:"status"`
	Priority     int64  `json:"priority"`
	StartChapter int    `json:"startChapter"`
	EndChapter   int    `json:"endChapter"`
	Progress     string `json:"progress"`
	SortOrder    int64  `json:"sortOrder"`
	CreatedAt    int64  `json:"createdAt"`
	UpdatedAt    int64  `json:"updatedAt"`
}

const storylineColumns = "id, bookId, title, type, description, goal, status, priority, startChapter, endChapter, progress, sortOrder, createdAt, updatedAt"

func scanStoryline(row rowScanner) (*Storyline, error) {
	s := &Storyline{}
	var title, typ, description, goal, status, progress sql.NullString
	var priority, sortOrder, created, updated, start, end sql.NullInt64
	if err := row.Scan(&s.ID, &s.BookID, &title, &typ, &description, &goal, &status,
		&priority, &start, &end, &progress, &sortOrder, &created, &updated); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	s.Title = title.String
	s.Type = typ.String
	if s.Type == "" {
		s.Type = "main"
	}
	s.Description = description.String
	s.Goal = goal.String
	s.Status = status.String
	if s.Status == "" {
		s.Status = "active"
	}
	s.Priority = priority.Int64
	s.StartChapter = int(start.Int64)
	s.EndChapter = int(end.Int64)
	s.Progress = progress.String
	s.SortOrder = sortOrder.Int64
	s.CreatedAt = created.Int64
	s.UpdatedAt = updated.Int64
	return s, nil
}

func ListStorylines(bookID string) ([]Storyline, error) {
	rows, err := DB().Query(
		"SELECT "+storylineColumns+" FROM storylines WHERE bookId = ? ORDER BY priority DESC, sortOrder ASC, createdAt ASC", bookID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Storyline{}
	for rows.Next() {
		s, err := scanStoryline(rows)
		if err != nil {
			return nil, err
		}
		if s != nil {
			out = append(out, *s)
		}
	}
	return out, rows.Err()
}

func GetStoryline(id string) (*Storyline, error) {
	return scanStoryline(DB().QueryRow("SELECT "+storylineColumns+" FROM storylines WHERE id = ?", id))
}

func CreateStoryline(s *Storyline) (*Storyline, error) {
	if s == nil || s.BookID == "" || s.Title == "" {
		return nil, nil
	}
	now := time.Now().UnixMilli()
	if s.ID == "" {
		s.ID = NewID()
	}
	if s.Type == "" {
		s.Type = "main"
	}
	if s.Status == "" {
		s.Status = "active"
	}
	if s.CreatedAt == 0 {
		s.CreatedAt = now
	}
	s.UpdatedAt = now
	if _, err := DB().Exec(
		"INSERT INTO storylines ("+storylineColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		s.ID, s.BookID, s.Title, s.Type, s.Description, s.Goal, s.Status, s.Priority,
		s.StartChapter, s.EndChapter, s.Progress, s.SortOrder, s.CreatedAt, s.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return GetStoryline(s.ID)
}

func UpdateStoryline(id string, updates map[string]any) (*Storyline, error) {
	updates["updatedAt"] = time.Now().UnixMilli()
	fields, args := buildUpdate(updates, "id")
	if len(fields) == 0 {
		return GetStoryline(id)
	}
	args = append(args, id)
	if _, err := DB().Exec("UPDATE storylines SET "+joinFields(fields)+" WHERE id = ?", args...); err != nil {
		return nil, err
	}
	return GetStoryline(id)
}

func DeleteStoryline(id string) (bool, error) {
	res, err := DB().Exec("DELETE FROM storylines WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ──────────────────── 人物章节快照 ────────────────────

// CharacterSnapshot 是人物在某一章的完整状态快照。
// snapshot 为 JSON，保存当时的档案字段与状态，可按章节回溯。
type CharacterSnapshot struct {
	ID          string          `json:"id"`
	BookID      string          `json:"bookId"`
	CharacterID string          `json:"characterId"`
	Chapter     int             `json:"chapter"`
	ChapterID   string          `json:"chapterId"`
	Snapshot    json.RawMessage `json:"snapshot"`
	Summary     string          `json:"summary"`
	CreatedAt   int64           `json:"createdAt"`
}

const characterSnapshotColumns = "id, bookId, characterId, chapter, chapterId, snapshot, summary, createdAt"

func scanCharacterSnapshot(row rowScanner) (*CharacterSnapshot, error) {
	s := &CharacterSnapshot{}
	var chapterID, snapshot, summary sql.NullString
	var chapter, created sql.NullInt64
	if err := row.Scan(&s.ID, &s.BookID, &s.CharacterID, &chapter, &chapterID,
		&snapshot, &summary, &created); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	s.Chapter = int(chapter.Int64)
	s.ChapterID = chapterID.String
	s.Snapshot = normalizeJSON(snapshot.String, "{}")
	s.Summary = summary.String
	s.CreatedAt = created.Int64
	return s, nil
}

func ListCharacterSnapshots(characterID string) ([]CharacterSnapshot, error) {
	rows, err := DB().Query(
		"SELECT "+characterSnapshotColumns+" FROM characterSnapshots WHERE characterId = ? ORDER BY chapter ASC", characterID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CharacterSnapshot{}
	for rows.Next() {
		s, err := scanCharacterSnapshot(rows)
		if err != nil {
			return nil, err
		}
		if s != nil {
			out = append(out, *s)
		}
	}
	return out, rows.Err()
}

// GetCharacterSnapshot 取人物在指定章节的快照；chapter <= 0 表示最近一章。
func GetCharacterSnapshot(characterID string, chapter int) (*CharacterSnapshot, error) {
	query := "SELECT " + characterSnapshotColumns + " FROM characterSnapshots WHERE characterId = ?"
	args := []any{characterID}
	if chapter > 0 {
		query += " AND chapter = ?"
		args = append(args, chapter)
	} else {
		query += " ORDER BY chapter DESC LIMIT 1"
	}
	return scanCharacterSnapshot(DB().QueryRow(query, args...))
}

// SaveCharacterSnapshot 写入（或覆盖）人物某一章的快照。
func SaveCharacterSnapshot(s *CharacterSnapshot) (*CharacterSnapshot, error) {
	if s == nil || s.CharacterID == "" {
		return nil, nil
	}
	if s.ID == "" {
		s.ID = NewID()
	}
	if s.CreatedAt == 0 {
		s.CreatedAt = time.Now().UnixMilli()
	}
	if len(s.Snapshot) == 0 {
		s.Snapshot = json.RawMessage("{}")
	}
	if _, err := DB().Exec(
		"INSERT INTO characterSnapshots ("+characterSnapshotColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?) "+
			"ON CONFLICT(characterId, chapter) DO UPDATE SET chapterId = excluded.chapterId, "+
			"snapshot = excluded.snapshot, summary = excluded.summary, createdAt = excluded.createdAt",
		s.ID, s.BookID, s.CharacterID, s.Chapter, s.ChapterID, string(s.Snapshot), s.Summary, s.CreatedAt,
	); err != nil {
		return nil, err
	}
	return GetCharacterSnapshot(s.CharacterID, s.Chapter)
}

func DeleteCharacterSnapshot(id string) (bool, error) {
	res, err := DB().Exec("DELETE FROM characterSnapshots WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ──────────────────── 人物阶段图片 ────────────────────

// CharacterImage 是人物在某一阶段的形象图。同一阶段可以有多张，
// isCover=1 表示该阶段主图；startChapter/endChapter 标注适用章节区间。
type CharacterImage struct {
	ID           string `json:"id"`
	BookID       string `json:"bookId"`
	CharacterID  string `json:"characterId"`
	Stage        string `json:"stage"`
	StartChapter int    `json:"startChapter"`
	EndChapter   int    `json:"endChapter"`
	Image        string `json:"image"`
	Description  string `json:"description"`
	IsCover      int64  `json:"isCover"`
	SortOrder    int64  `json:"sortOrder"`
	CreatedAt    int64  `json:"createdAt"`
	UpdatedAt    int64  `json:"updatedAt"`
}

const characterImageColumns = "id, bookId, characterId, stage, startChapter, endChapter, image, description, isCover, sortOrder, createdAt, updatedAt"

func scanCharacterImage(row rowScanner) (*CharacterImage, error) {
	img := &CharacterImage{}
	var stage, image, description sql.NullString
	var start, end, isCover, sortOrder, created, updated sql.NullInt64
	if err := row.Scan(&img.ID, &img.BookID, &img.CharacterID, &stage, &start, &end,
		&image, &description, &isCover, &sortOrder, &created, &updated); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	img.Stage = stage.String
	img.StartChapter = int(start.Int64)
	img.EndChapter = int(end.Int64)
	img.Image = image.String
	img.Description = description.String
	img.IsCover = isCover.Int64
	img.SortOrder = sortOrder.Int64
	img.CreatedAt = created.Int64
	img.UpdatedAt = updated.Int64
	return img, nil
}

func ListCharacterImages(characterID string) ([]CharacterImage, error) {
	rows, err := DB().Query(
		"SELECT "+characterImageColumns+" FROM characterImages WHERE characterId = ? "+
			"ORDER BY createdAt ASC, sortOrder ASC, id ASC", characterID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CharacterImage{}
	for rows.Next() {
		img, err := scanCharacterImage(rows)
		if err != nil {
			return nil, err
		}
		if img != nil {
			out = append(out, *img)
		}
	}
	return out, rows.Err()
}

func GetCharacterImage(id string) (*CharacterImage, error) {
	return scanCharacterImage(DB().QueryRow("SELECT "+characterImageColumns+" FROM characterImages WHERE id = ?", id))
}

func CreateCharacterImage(img *CharacterImage) (*CharacterImage, error) {
	if img == nil || img.CharacterID == "" || img.Image == "" {
		return nil, nil
	}
	now := time.Now().UnixMilli()
	if img.ID == "" {
		img.ID = NewID()
	}
	if img.CreatedAt == 0 {
		img.CreatedAt = now
	}
	img.UpdatedAt = now
	if _, err := DB().Exec(
		"INSERT INTO characterImages ("+characterImageColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		img.ID, img.BookID, img.CharacterID, img.Stage, img.StartChapter, img.EndChapter,
		img.Image, img.Description, img.IsCover, img.SortOrder, img.CreatedAt, img.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return GetCharacterImage(img.ID)
}

func UpdateCharacterImage(id string, updates map[string]any) (*CharacterImage, error) {
	updates["updatedAt"] = time.Now().UnixMilli()
	fields, args := buildUpdate(updates, "id")
	if len(fields) == 0 {
		return GetCharacterImage(id)
	}
	args = append(args, id)
	if _, err := DB().Exec("UPDATE characterImages SET "+joinFields(fields)+" WHERE id = ?", args...); err != nil {
		return nil, err
	}
	return GetCharacterImage(id)
}

func DeleteCharacterImage(id string) (bool, error) {
	res, err := DB().Exec("DELETE FROM characterImages WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ──────────────────── 书籍级清理 ────────────────────

// DeleteStoryDataByBookID 删除一本书关联的全部创作资料与台账数据。
func DeleteStoryDataByBookID(bookID string) error {
	tables := []string{
		"bookBackgrounds", "outlines", "storylines", "characterSnapshots", "characterImages",
		"characterEvents", "storyCharacters", "storyEvents",
		"locationEvents", "storyLocations", "foreshadows", "storyClock",
	}
	for _, table := range tables {
		if _, err := DB().Exec("DELETE FROM "+table+" WHERE bookId = ?", bookID); err != nil {
			return err
		}
	}
	return nil
}
