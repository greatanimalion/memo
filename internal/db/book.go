package db

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Book 对应 `books` 表。tags/settings 以 TEXT JSON 存储，
// 返回时为 JSON 数组/对象。
type Book struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	Cover       string          `json:"cover"`
	Tags        json.RawMessage `json:"tags"`
	Description string          `json:"description"`
	Settings    json.RawMessage `json:"settings"`
	FilePath    string          `json:"filePath"`
	CreatedAt   int64           `json:"createdAt"`
	UpdatedAt   int64           `json:"updatedAt"`
}

// BookDetail 是 GET /books/:id/detail 返回的数据结构。
type BookDetail struct {
	Book
	Chapters []ChapterMeta `json:"chapters"`
	Volumes  []Volume      `json:"volumes"`
}

const bookColumns = "id, title, cover, tags, settings, description, filePath, createdAt, updatedAt"

func scanBook(row rowScanner) (*Book, error) {
	b := &Book{}
	var tags, settings, desc, filePath sql.NullString
	var created, updated sql.NullInt64
	err := row.Scan(&b.ID, &b.Title, &b.Cover, &tags, &settings, &desc, &filePath, &created, &updated)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	b.Tags = normalizeJSON(tags.String, "[]")
	b.Settings = normalizeJSON(settings.String, "{}")
	if desc.Valid {
		b.Description = desc.String
	}
	if filePath.Valid {
		b.FilePath = filePath.String
	}
	if created.Valid {
		b.CreatedAt = created.Int64
	}
	if updated.Valid {
		b.UpdatedAt = updated.Int64
	}
	return b, nil
}

func ListBooks() ([]Book, error) {
	rows, err := DB().Query("SELECT " + bookColumns + " FROM books")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Book{}
	for rows.Next() {
		b, err := scanBook(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *b)
	}
	return out, rows.Err()
}

func GetBook(id string) (*Book, error) {
	return scanBook(DB().QueryRow("SELECT "+bookColumns+" FROM books WHERE id = ?", id))
}

// BookSummary 是书籍列表的轻量视图：标题与章节统计，供按书名查找。
type BookSummary struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	ChapterCount int64  `json:"chapterCount"`
	WordCount    int64  `json:"wordCount"`
}

// ListBookSummaries 列出书籍并附带章节数与总字数。
// query 非空时按标题模糊匹配（忽略大小写由 SQLite LIKE 默认负责）。
func ListBookSummaries(query string) ([]BookSummary, error) {
	sqlText := "SELECT b.id, b.title, COUNT(c.id), COALESCE(SUM(c.wordCount), 0)" +
		" FROM books b LEFT JOIN chapters c ON c.bookId = b.id"
	args := make([]any, 0, 1)
	if q := strings.TrimSpace(query); q != "" {
		sqlText += " WHERE b.title LIKE ? ESCAPE '\\'"
		args = append(args, "%"+escapeLike(q)+"%")
	}
	sqlText += " GROUP BY b.id, b.title, b.updatedAt ORDER BY b.updatedAt DESC"

	rows, err := DB().Query(sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []BookSummary{}
	for rows.Next() {
		var item BookSummary
		if err := rows.Scan(&item.ID, &item.Title, &item.ChapterCount, &item.WordCount); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func CreateBook(b *Book) (*Book, error) {
	now := time.Now().UnixMilli()
	if len(b.Tags) == 0 {
		b.Tags = json.RawMessage("[]")
	}
	if len(b.Settings) == 0 {
		b.Settings = json.RawMessage("{}")
	}
	// 每本书对应 uploads/books 下一个以书名命名的目录。
	b.FilePath = allocateBookDir(b.ID, b.Title)
	if full, ok := uploadAbsPath(b.FilePath); ok {
		if err := os.MkdirAll(full, 0o755); err != nil {
			return nil, err
		}
	}
	if _, err := DB().Exec(
		"INSERT INTO books (id, title, cover, tags, settings, description, filePath, createdAt, updatedAt) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		b.ID, b.Title, b.Cover, string(b.Tags), string(b.Settings), b.Description, b.FilePath, now, now,
	); err != nil {
		return nil, err
	}
	b.CreatedAt = now
	b.UpdatedAt = now
	return b, nil
}

func UpdateBook(id string, updates map[string]any) (*Book, error) {
	before, err := GetBook(id)
	if err != nil {
		return nil, err
	}
	updates["updatedAt"] = time.Now().UnixMilli()
	fields, args := buildUpdate(updates, "id")
	if len(fields) == 0 {
		return before, nil
	}
	args = append(args, id)
	if _, err := DB().Exec("UPDATE books SET "+joinFields(fields)+" WHERE id = ?", args...); err != nil {
		return nil, err
	}
	// 书名变化时同步重命名目录，并修正已保存的 txt 路径。
	if before != nil && before.FilePath != "" {
		title := before.Title
		if raw, has := updates["title"]; has {
			if v, ok := raw.(string); ok {
				title = v
			}
		}
		if title != before.Title {
			if err := renameBookFilesDir(id, before.FilePath, title); err != nil {
				return nil, err
			}
		}
	}
	return GetBook(id)
}

func DeleteBook(id string) (bool, error) {
	b, err := GetBook(id)
	if err != nil {
		return false, err
	}
	res, err := DB().Exec("DELETE FROM books WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if n > 0 && b != nil {
		if full, ok := uploadAbsPath(b.FilePath); ok {
			_ = os.RemoveAll(filepath.Clean(full))
		}
	}
	return n > 0, nil
}
