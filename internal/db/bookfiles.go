package db

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"memo/internal/config"
)

// 书籍正文与资料以 txt 形式落在 uploads/books 下：
//
//	books/<书名>/
//	  chapter/<default|第一卷|...>/<序号-章节标题>.txt
//	  角色/<人物名>.txt
//	  大纲/<序号-大纲标题>.txt
//	  背景/背景.txt
//
// 数据表只保存这些文件的相对路径（相对于 uploads 根目录），
// 读写时由本文件负责把路径与文本内容互相转换。

const bookFilesRoot = "books"

var unsafeFileNameChars = regexp.MustCompile(`[\\/:*?"<>|\r\n\t\x00-\x1f]`)

// safeFileName 把书名/卷名/章节名等转换成可用的文件名片段。
func safeFileName(name, fallback string) string {
	trimmed := strings.TrimSpace(name)
	trimmed = unsafeFileNameChars.ReplaceAllString(trimmed, "_")
	trimmed = strings.Trim(trimmed, ". ")
	if trimmed == "" {
		return fallback
	}
	if utf8.RuneCountInString(trimmed) > 60 {
		trimmed = string([]rune(trimmed)[:60])
	}
	return trimmed
}

// bookFilesRelDir 返回某本书在 uploads 下的相对目录（如 books/我的小说）。
// 书籍首次写入文件时分配目录并回写到 books.filePath。
func bookFilesRelDir(bookID string) string {
	var stored, title string
	if err := DB().QueryRow("SELECT filePath, title FROM books WHERE id = ?", bookID).Scan(&stored, &title); err != nil {
		return ""
	}
	if strings.TrimSpace(stored) != "" {
		return filepath.ToSlash(stored)
	}
	dir := allocateBookDir(bookID, title)
	if dir == "" {
		return ""
	}
	_, _ = DB().Exec("UPDATE books SET filePath = ? WHERE id = ?", dir, bookID)
	return dir
}

// allocateBookDir 按书名生成不与其他书籍冲突的目录名。
func allocateBookDir(bookID, title string) string {
	base := safeFileName(title, "未命名书籍")
	for i := 1; i <= 1000; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		rel := bookFilesRoot + "/" + name
		var owner string
		err := DB().QueryRow("SELECT id FROM books WHERE filePath = ? AND id <> ? LIMIT 1", rel, bookID).Scan(&owner)
		if err == sql.ErrNoRows {
			return rel
		}
		if err != nil {
			break
		}
	}
	suffix := bookID
	if len(suffix) > 6 {
		suffix = suffix[:6]
	}
	return bookFilesRoot + "/" + base + "-" + suffix
}

// uploadAbsPath 把数据库中的相对路径转换为 uploads 下的绝对路径，
// 并拒绝空路径、非 books 路径与目录逃逸。
func uploadAbsPath(rel string) (string, bool) {
	rel = filepath.ToSlash(strings.TrimSpace(rel))
	if rel == "" || !strings.HasPrefix(rel, bookFilesRoot+"/") {
		return "", false
	}
	root := config.UploadDir()
	full := filepath.Join(root, filepath.FromSlash(rel))
	inside, err := filepath.Rel(root, full)
	if err != nil || inside == "." || !filepath.IsLocal(inside) {
		return "", false
	}
	return full, true
}

// isBookFilePath 判断字符串是否是 books 下的文件路径（用于兼容旧的正文数据）。
func isBookFilePath(value string) bool {
	_, ok := uploadAbsPath(value)
	return ok
}

func readBookFile(rel string) (string, error) {
	full, ok := uploadAbsPath(rel)
	if !ok {
		return "", nil
	}
	data, err := os.ReadFile(full)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return string(data), nil
}

func writeBookFile(rel, content string) error {
	full, ok := uploadAbsPath(rel)
	if !ok {
		return errors.New("无效的书籍文件路径")
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	tmp := full + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, full)
}

func removeBookFile(rel string) {
	if full, ok := uploadAbsPath(rel); ok {
		_ = os.Remove(full)
	}
}

func moveBookFile(oldRel, newRel string) error {
	if oldRel == "" || oldRel == newRel || !isBookFilePath(oldRel) || !isBookFilePath(newRel) {
		return nil
	}
	oldFull, _ := uploadAbsPath(oldRel)
	newFull, _ := uploadAbsPath(newRel)
	if _, err := os.Stat(oldFull); err != nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(newFull), 0o755); err != nil {
		return err
	}
	if err := os.Rename(oldFull, newFull); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// renameBookFilesDir 在书名变化时重命名书籍目录，并同步更新数据库中的路径。
func renameBookFilesDir(bookID, oldRel, newTitle string) error {
	if !isBookFilePath(oldRel) {
		return nil
	}
	newRel := allocateBookDir(bookID, newTitle)
	if newRel == "" {
		return nil
	}
	if newRel != oldRel {
		oldFull, _ := uploadAbsPath(oldRel)
		newFull, _ := uploadAbsPath(newRel)
		if _, err := os.Stat(oldFull); err == nil {
			if err := os.MkdirAll(filepath.Dir(newFull), 0o755); err != nil {
				return err
			}
			if err := os.Rename(oldFull, newFull); err != nil {
				return err
			}
		}
	}
	if _, err := DB().Exec("UPDATE books SET filePath = ? WHERE id = ?", newRel, bookID); err != nil {
		return err
	}
	return replacePathPrefix(bookID, oldRel+"/", newRel+"/")
}

// renameVolumeFolder 在卷名变化时重命名卷目录，并同步章节保存的路径。
func renameVolumeFolder(bookID, oldTitle, newTitle string) error {
	dir := bookFilesRelDir(bookID)
	if dir == "" {
		return nil
	}
	oldFolder := safeFileName(oldTitle, "default")
	newFolder := safeFileName(newTitle, "default")
	if oldFolder == newFolder {
		return nil
	}
	oldPrefix := dir + "/chapter/" + oldFolder + "/"
	newPrefix := dir + "/chapter/" + newFolder + "/"
	if oldFull, ok := uploadAbsPath(oldPrefix); ok {
		if newFull, ok := uploadAbsPath(newPrefix); ok {
			if _, err := os.Stat(oldFull); err == nil {
				if err := os.MkdirAll(filepath.Dir(newFull), 0o755); err != nil {
					return err
				}
				if err := os.Rename(oldFull, newFull); err != nil {
					return err
				}
			}
		}
	}
	return replacePathPrefix(bookID, oldPrefix, newPrefix)
}

// replacePathPrefix 把数据库内已保存的 txt 路径前缀整体替换。
func replacePathPrefix(bookID, oldPrefix, newPrefix string) error {
	if oldPrefix == newPrefix {
		return nil
	}
	statements := []struct {
		query string
		args  []any
	}{
		{"UPDATE chapters SET content = REPLACE(content, ?, ?), aiRes = REPLACE(aiRes, ?, ?) WHERE bookId = ?", []any{oldPrefix, newPrefix, oldPrefix, newPrefix, bookID}},
		{"UPDATE chapterVersions SET contentFile = REPLACE(contentFile, ?, ?), aiResFile = REPLACE(aiResFile, ?, ?) WHERE bookId = ?", []any{oldPrefix, newPrefix, oldPrefix, newPrefix, bookID}},
		{"UPDATE outlines SET content = REPLACE(content, ?, ?) WHERE bookId = ?", []any{oldPrefix, newPrefix, bookID}},
		{"UPDATE storyCharacters SET filePath = REPLACE(filePath, ?, ?) WHERE bookId = ?", []any{oldPrefix, newPrefix, bookID}},
		{"UPDATE bookBackgrounds SET filePath = REPLACE(filePath, ?, ?) WHERE bookId = ?", []any{oldPrefix, newPrefix, bookID}},
	}
	for _, stmt := range statements {
		if _, err := DB().Exec(stmt.query, stmt.args...); err != nil {
			return err
		}
	}
	return nil
}

// ──────────────────── 章节文件 ────────────────────

// chapterVolumeFolder 返回章节所属卷的目录名；没有卷的章节归入 default。
func chapterVolumeFolder(volumeID *string) string {
	if volumeID == nil || strings.TrimSpace(*volumeID) == "" {
		return "default"
	}
	var title string
	if err := DB().QueryRow("SELECT title FROM volumes WHERE id = ?", *volumeID).Scan(&title); err != nil || strings.TrimSpace(title) == "" {
		return "default"
	}
	return safeFileName(title, "default")
}

// chapterFileStem 返回章节正文的基础路径（不含 .txt/.ai.txt 后缀）。
func chapterFileStem(bookID string, volumeID *string, order int64, title string) string {
	dir := bookFilesRelDir(bookID)
	if dir == "" {
		return ""
	}
	stamp := "000"
	if order > 0 {
		stamp = fmt.Sprintf("%03d", order)
	}
	return dir + "/chapter/" + chapterVolumeFolder(volumeID) + "/" + stamp + "-" + safeFileName(title, "未命名章节")
}

// ──────────────────── 角色 / 大纲 / 背景文件 ────────────────────

func characterFilePath(c *StoryCharacter) string {
	dir := bookFilesRelDir(c.BookID)
	if dir == "" {
		return ""
	}
	return dir + "/角色/" + safeFileName(c.Name, "未命名角色") + ".txt"
}

func outlineFilePath(o *Outline) string {
	dir := bookFilesRelDir(o.BookID)
	if dir == "" {
		return ""
	}
	stamp := fmt.Sprintf("%03d", o.SortOrder)
	return dir + "/大纲/" + stamp + "-" + safeFileName(o.Title, "未命名大纲") + ".txt"
}

func backgroundFilePath(bookID string) string {
	dir := bookFilesRelDir(bookID)
	if dir == "" {
		return ""
	}
	return dir + "/背景/背景.txt"
}

// ──────────────────── 文本分段读写 ────────────────────

// writeTextSection 以 Markdown 二级标题写入一段文本，便于人工阅读与解析。
func writeTextSection(b *strings.Builder, title, content string) {
	b.WriteString("\n## " + title + "\n")
	trimmed := strings.TrimRight(content, "\r\n")
	if trimmed != "" {
		b.WriteString(trimmed + "\n")
	}
}

// parseTextSections 解析 writeTextSection 生成的文本，返回「标题 -> 内容」。
func parseTextSections(text string) map[string]string {
	sections := map[string]string{}
	current := ""
	lines := []string{}
	flush := func() {
		if current != "" {
			sections[current] = strings.TrimSpace(strings.Join(lines, "\n"))
		}
	}
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			flush()
			current = strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
			lines = nil
			continue
		}
		if current != "" {
			lines = append(lines, line)
		}
	}
	flush()
	return sections
}

// ──────────────────── 角色档案文本 ────────────────────

const (
	characterSectionProfile     = "简介"
	characterSectionAppearance  = "外貌"
	characterSectionPersonality = "性格"
	characterSectionBackground  = "背景"
	characterSectionGoal        = "目标"
)

func renderCharacterFile(c *StoryCharacter) string {
	var b strings.Builder
	b.WriteString("# " + c.Name + "\n")
	writeTextSection(&b, characterSectionProfile, c.Profile)
	writeTextSection(&b, characterSectionAppearance, c.Appearance)
	writeTextSection(&b, characterSectionPersonality, c.Personality)
	writeTextSection(&b, characterSectionBackground, c.Background)
	writeTextSection(&b, characterSectionGoal, c.Goal)
	return b.String()
}

func hydrateCharacterFile(c *StoryCharacter) {
	if c == nil || !isBookFilePath(c.FilePath) {
		return
	}
	text, err := readBookFile(c.FilePath)
	if err != nil {
		return
	}
	sections := parseTextSections(text)
	c.Profile = sections[characterSectionProfile]
	c.Appearance = sections[characterSectionAppearance]
	c.Personality = sections[characterSectionPersonality]
	c.Background = sections[characterSectionBackground]
	c.Goal = sections[characterSectionGoal]
}

// ──────────────────── 背景设定文本 ────────────────────

const (
	backgroundSectionGenre     = "类型"
	backgroundSectionTheme     = "题材"
	backgroundSectionEra       = "时代"
	backgroundSectionWorldview = "世界观"
	backgroundSectionSetting   = "设定"
	backgroundSectionTone      = "基调"
	backgroundSectionSynopsis  = "梗概"
)

func renderBackgroundFile(bg *BookBackground) string {
	var b strings.Builder
	b.WriteString("# 背景设定\n")
	writeTextSection(&b, backgroundSectionGenre, bg.Genre)
	writeTextSection(&b, backgroundSectionTheme, bg.Theme)
	writeTextSection(&b, backgroundSectionEra, bg.Era)
	writeTextSection(&b, backgroundSectionWorldview, bg.Worldview)
	writeTextSection(&b, backgroundSectionSetting, bg.Setting)
	writeTextSection(&b, backgroundSectionTone, bg.Tone)
	writeTextSection(&b, backgroundSectionSynopsis, bg.Synopsis)
	return b.String()
}

func hydrateBackgroundFile(bg *BookBackground) {
	if bg == nil || !isBookFilePath(bg.FilePath) {
		return
	}
	text, err := readBookFile(bg.FilePath)
	if err != nil {
		return
	}
	sections := parseTextSections(text)
	bg.Genre = sections[backgroundSectionGenre]
	bg.Theme = sections[backgroundSectionTheme]
	bg.Era = sections[backgroundSectionEra]
	bg.Worldview = sections[backgroundSectionWorldview]
	bg.Setting = sections[backgroundSectionSetting]
	bg.Tone = sections[backgroundSectionTone]
	bg.Synopsis = sections[backgroundSectionSynopsis]
}
