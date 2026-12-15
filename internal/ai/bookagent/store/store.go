package store

import "memo/internal/db"

type (
	BookAgent        = db.BookAgent
	BookAgentState   = db.BookAgentState
	BookAgentMessage = db.BookAgentMessage
	BookBackground   = db.BookBackground
	Chapter          = db.Chapter
	ChapterMeta      = db.ChapterMeta
	Outline          = db.Outline
	StoryCharacter   = db.StoryCharacter
	StoryLocation    = db.StoryLocation
	StoryEvent       = db.StoryEvent
	CharacterEvent   = db.CharacterEvent
	LocationEvent    = db.LocationEvent
	Foreshadow       = db.Foreshadow
	Volume           = db.Volume
)

const (
	CharacterImportanceMain = db.CharacterImportanceMain
	CharacterImportanceBit  = db.CharacterImportanceBit
	ForeshadowStatusOpen    = db.ForeshadowStatusOpen
)

func NewID() string { return db.NewID() }

func GetBookAgentsByBookID(bookID string) ([]BookAgent, error) {
	return db.GetBookAgentsByBookID(bookID)
}

func CreateBookAgent(a *BookAgent) (*BookAgent, error) { return db.CreateBookAgent(a) }

func UpdateBookAgent(id string, updates map[string]any) (*BookAgent, error) {
	return db.UpdateBookAgent(id, updates)
}

func AppendBookAgentMessage(m *BookAgentMessage) error {
	return db.AppendBookAgentMessage(m)
}

func ListBookAgentMessages(bookID, agent string, limit int) ([]BookAgentMessage, error) {
	return db.ListBookAgentMessages(bookID, agent, limit)
}

func ClearBookAgentMessages(bookID, agent string) error {
	return db.ClearBookAgentMessages(bookID, agent)
}

func GetBookAgentState(bookID string) (*BookAgentState, error) {
	return db.GetBookAgentState(bookID)
}

func UpsertBookAgentState(s *BookAgentState) (*BookAgentState, error) {
	return db.UpsertBookAgentState(s)
}

func GetBook(id string) (*db.Book, error) { return db.GetBook(id) }

func GetBookBackground(bookID string) (*BookBackground, error) {
	return db.GetBookBackground(bookID)
}

// SaveBookBackground 保存（整体覆盖）一本书的背景设定。
func SaveBookBackground(bg *BookBackground) (*BookBackground, error) {
	return db.SaveBookBackground(bg)
}

func ListOutlines(bookID string) ([]Outline, error) { return db.ListOutlines(bookID) }

// CreateOutline 新建大纲节点（总纲 / 卷纲 / 章纲）。
func CreateOutline(o *Outline) (*Outline, error) { return db.CreateOutline(o) }

// UpdateOutline 更新大纲节点的标题或正文。
func UpdateOutline(id string, updates map[string]any) (*Outline, error) {
	return db.UpdateOutline(id, updates)
}

func GetChapter(id string) (*Chapter, error) { return db.GetChapter(id) }

func GetChapterByOrder(bookID string, order int64) (*Chapter, error) {
	return db.GetChapterByOrder(bookID, order)
}

func GetLastChapterByBookID(bookID string) (*Chapter, error) {
	return db.GetLastChapterByBookID(bookID)
}

func GetChapterMetaByBookID(bookID string) ([]ChapterMeta, error) {
	return db.GetChapterMetaByBookID(bookID)
}

func GetMaxChapterOrder(bookID string) (int64, error) { return db.GetMaxChapterOrder(bookID) }

// FindChaptersByTitle 按标题模糊查找章节，供按章节名定位的工具使用。
func FindChaptersByTitle(bookID, title string) ([]ChapterMeta, error) {
	return db.FindChaptersByTitle(bookID, title)
}

func CreateChapter(c *Chapter) (*Chapter, error) { return db.CreateChapter(c) }

func UpdateChapter(id string, updates map[string]any) (*Chapter, error) {
	return db.UpdateChapter(id, updates)
}

func GetVolumesByBookID(bookID string) ([]Volume, error) {
	return db.GetVolumesByBookID(bookID)
}

func GetStoryCharacterByID(id string) (*StoryCharacter, error) {
	return db.GetStoryCharacterByID(id)
}

func GetStoryCharacterByName(bookID, name string) (*StoryCharacter, error) {
	return db.GetStoryCharacterByName(bookID, name)
}

func ListStoryCharacters(bookID string) ([]StoryCharacter, error) {
	return db.ListStoryCharacters(bookID)
}

func UpsertStoryCharacter(c *StoryCharacter) (*StoryCharacter, error) {
	return db.UpsertStoryCharacter(c)
}

func UpdateStoryCharacter(id string, updates map[string]any) (*StoryCharacter, error) {
	return db.UpdateStoryCharacter(id, updates)
}

func ListCharacterStages(characterID string) ([]db.CharacterStage, error) {
	return db.ListCharacterStages(characterID)
}

func ProjectCharacterState(characterID string, uptoChapter int) (*db.CharacterProjection, error) {
	return db.ProjectCharacterState(characterID, uptoChapter)
}

func GetStoryLocationByName(bookID, name string) (*StoryLocation, error) {
	return db.GetStoryLocationByName(bookID, name)
}

func UpsertStoryLocation(l *StoryLocation) (*StoryLocation, error) {
	return db.UpsertStoryLocation(l)
}

func ProjectLocationState(locationID string, uptoChapter int) (*db.LocationProjection, error) {
	return db.ProjectLocationState(locationID, uptoChapter)
}

func CreateStoryEvent(e *StoryEvent) (*StoryEvent, error) { return db.CreateStoryEvent(e) }

func AppendCharacterEvent(e *CharacterEvent) (*CharacterEvent, error) {
	return db.AppendCharacterEvent(e)
}

func AppendLocationEvent(e *LocationEvent) (*LocationEvent, error) {
	return db.AppendLocationEvent(e)
}

func CreateForeshadow(f *Foreshadow) (*Foreshadow, error) { return db.CreateForeshadow(f) }

func ListOpenForeshadows(bookID string) ([]Foreshadow, error) {
	return db.ListOpenForeshadows(bookID)
}

func ResolveForeshadowByDescription(bookID, description string, chapter int) (bool, error) {
	return db.ResolveForeshadowByDescription(bookID, description, chapter)
}

func GetStoryClock(bookID string) (*db.StoryClock, error) { return db.GetStoryClock(bookID) }

func SetStoryClock(bookID string, chapter int, narrativeTime string) error {
	return db.SetStoryClock(bookID, chapter, narrativeTime)
}
