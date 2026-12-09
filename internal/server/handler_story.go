package server

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"memo/internal/db"
	"memo/internal/response"
)

// registerStoryRoutes 挂载长篇创作资料相关的接口：
// 小说背景、大纲、主线/支线、人物档案与人物章节快照。
func registerStoryRoutes(api chi.Router) {
	api.Get("/books/{bookId}/background", backgroundGet)
	api.Put("/books/{bookId}/background", backgroundSave)

	api.Get("/books/{bookId}/outlines", outlineList)
	api.Post("/books/{bookId}/outlines", outlineCreate)
	api.Put("/outlines/{id}", outlineUpdate)
	api.Delete("/outlines/{id}", outlineDelete)

	api.Get("/books/{bookId}/storylines", storylineList)
	api.Post("/books/{bookId}/storylines", storylineCreate)
	api.Put("/storylines/{id}", storylineUpdate)
	api.Delete("/storylines/{id}", storylineDelete)

	api.Get("/books/{bookId}/characters", characterList)
	api.Post("/books/{bookId}/characters", characterCreate)
	api.Put("/characters/{id}", characterUpdate)
	api.Delete("/characters/{id}", characterDelete)

	api.Get("/characters/{id}/snapshots", characterSnapshotList)
	api.Post("/characters/{id}/snapshots", characterSnapshotCreate)
	api.Delete("/character-snapshots/{id}", characterSnapshotDelete)

	// 人物阶段：人物信息修改时自动新增，也可由用户手动编辑
	api.Get("/characters/{id}/stages", characterStageList)
	api.Post("/characters/{id}/stages", characterStageCreate)
	api.Put("/character-stages/{id}", characterStageUpdate)
	api.Delete("/character-stages/{id}", characterStageDelete)

	api.Get("/characters/{id}/images", characterImageList)
	api.Post("/characters/{id}/images", characterImageCreate)
	api.Put("/character-images/{id}", characterImageUpdate)
	api.Delete("/character-images/{id}", characterImageDelete)
}

// ──────────────────── 小说背景 ────────────────────

func backgroundGet(w http.ResponseWriter, r *http.Request) {
	bookID := entPath(r, "bookId")
	bg, err := db.GetBookBackground(bookID)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if bg == nil {
		bg = &db.BookBackground{
			BookID:   bookID,
			Rules:    json.RawMessage("[]"),
			Keywords: json.RawMessage("[]"),
		}
	}
	response.Success(w, bg, "")
}

type backgroundInput struct {
	Genre     string          `json:"genre"`
	Theme     string          `json:"theme"`
	Era       string          `json:"era"`
	Worldview string          `json:"worldview"`
	Setting   string          `json:"setting"`
	Tone      string          `json:"tone"`
	Synopsis  string          `json:"synopsis"`
	Rules     json.RawMessage `json:"rules"`
	Keywords  json.RawMessage `json:"keywords"`
}

func backgroundSave(w http.ResponseWriter, r *http.Request) {
	in, ok := entDecode[backgroundInput](w, r)
	if !ok {
		return
	}
	bg, err := db.SaveBookBackground(&db.BookBackground{
		BookID:    entPath(r, "bookId"),
		Genre:     in.Genre,
		Theme:     in.Theme,
		Era:       in.Era,
		Worldview: in.Worldview,
		Setting:   in.Setting,
		Tone:      in.Tone,
		Synopsis:  in.Synopsis,
		Rules:     in.Rules,
		Keywords:  in.Keywords,
	})
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if bg == nil {
		response.Fail(w, http.StatusBadRequest, "bookId 为必填项")
		return
	}
	response.Success(w, bg, "背景已保存")
}

// ──────────────────── 大纲 ────────────────────

type outlineInput struct {
	ParentID  string `json:"parentId"`
	VolumeID  string `json:"volumeId"`
	ChapterID string `json:"chapterId"`
	Level     string `json:"level"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	SortOrder *int64 `json:"sortOrder"`
	Status    string `json:"status"`
}

func outlineList(w http.ResponseWriter, r *http.Request) {
	list, err := db.ListOutlines(entPath(r, "bookId"))
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(w, list, "")
}

func outlineCreate(w http.ResponseWriter, r *http.Request) {
	in, ok := entDecode[outlineInput](w, r)
	if !ok {
		return
	}
	o := &db.Outline{
		BookID:    entPath(r, "bookId"),
		ParentID:  in.ParentID,
		VolumeID:  in.VolumeID,
		ChapterID: in.ChapterID,
		Level:     in.Level,
		Title:     in.Title,
		Content:   in.Content,
		Status:    in.Status,
	}
	if in.SortOrder != nil {
		o.SortOrder = *in.SortOrder
	}
	created, err := db.CreateOutline(o)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.Created(w, created, "大纲已创建")
}

func outlineUpdate(w http.ResponseWriter, r *http.Request) {
	body, ok := entDecode[map[string]json.RawMessage](w, r)
	if !ok {
		return
	}
	updates := map[string]any{}
	for _, key := range []string{"parentId", "volumeId", "chapterId", "level", "title", "content", "status"} {
		if raw, has := body[key]; has {
			updates[key] = db.RawToString(raw)
		}
	}
	if raw, has := body["sortOrder"]; has {
		if n, ok := db.RawToInt64(raw); ok {
			updates["sortOrder"] = n
		}
	}
	o, err := db.UpdateOutline(entPath(r, "id"), updates)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if o == nil {
		response.Fail(w, http.StatusNotFound, "未找到指定的大纲")
		return
	}
	response.Success(w, o, "大纲已更新")
}

func outlineDelete(w http.ResponseWriter, r *http.Request) {
	ok, err := db.DeleteOutline(entPath(r, "id"))
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		response.Fail(w, http.StatusNotFound, "未找到指定的大纲")
		return
	}
	response.Success(w, nil, "大纲已删除")
}

// ──────────────────── 主线 / 支线 ────────────────────

type storylineInput struct {
	Title        string `json:"title"`
	Type         string `json:"type"`
	Description  string `json:"description"`
	Goal         string `json:"goal"`
	Status       string `json:"status"`
	Priority     *int64 `json:"priority"`
	StartChapter *int64 `json:"startChapter"`
	EndChapter   *int64 `json:"endChapter"`
	Progress     string `json:"progress"`
	SortOrder    *int64 `json:"sortOrder"`
}

func storylineList(w http.ResponseWriter, r *http.Request) {
	list, err := db.ListStorylines(entPath(r, "bookId"))
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(w, list, "")
}

func storylineCreate(w http.ResponseWriter, r *http.Request) {
	in, ok := entDecode[storylineInput](w, r)
	if !ok {
		return
	}
	s := &db.Storyline{
		BookID:      entPath(r, "bookId"),
		Title:       in.Title,
		Type:        in.Type,
		Description: in.Description,
		Goal:        in.Goal,
		Status:      in.Status,
		Progress:    in.Progress,
	}
	if in.Priority != nil {
		s.Priority = *in.Priority
	}
	if in.StartChapter != nil {
		s.StartChapter = int(*in.StartChapter)
	}
	if in.EndChapter != nil {
		s.EndChapter = int(*in.EndChapter)
	}
	if in.SortOrder != nil {
		s.SortOrder = *in.SortOrder
	}
	created, err := db.CreateStoryline(s)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if created == nil {
		response.Fail(w, http.StatusBadRequest, "title 为必填项")
		return
	}
	response.Created(w, created, "主线已创建")
}

func storylineUpdate(w http.ResponseWriter, r *http.Request) {
	body, ok := entDecode[map[string]json.RawMessage](w, r)
	if !ok {
		return
	}
	updates := map[string]any{}
	for _, key := range []string{"title", "type", "description", "goal", "status", "progress"} {
		if raw, has := body[key]; has {
			updates[key] = db.RawToString(raw)
		}
	}
	for _, key := range []string{"priority", "startChapter", "endChapter", "sortOrder"} {
		if raw, has := body[key]; has {
			if n, ok := db.RawToInt64(raw); ok {
				updates[key] = n
			}
		}
	}
	s, err := db.UpdateStoryline(entPath(r, "id"), updates)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s == nil {
		response.Fail(w, http.StatusNotFound, "未找到指定的主线")
		return
	}
	response.Success(w, s, "主线已更新")
}

func storylineDelete(w http.ResponseWriter, r *http.Request) {
	ok, err := db.DeleteStoryline(entPath(r, "id"))
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		response.Fail(w, http.StatusNotFound, "未找到指定的主线")
		return
	}
	response.Success(w, nil, "主线已删除")
}

// ──────────────────── 人物 ────────────────────

type characterInput struct {
	Name         string          `json:"name"`
	Importance   string          `json:"importance"`
	Profile      string          `json:"profile"`
	Status       string          `json:"status"`
	FirstChapter *int            `json:"firstChapter"`
	LastChapter  *int            `json:"lastChapter"`
	Avatar       string          `json:"avatar"`
	Aliases      json.RawMessage `json:"aliases"`
	Role         string          `json:"role"`
	Gender       string          `json:"gender"`
	Age          string          `json:"age"`
	Appearance   string          `json:"appearance"`
	Personality  string          `json:"personality"`
	Background   string          `json:"background"`
	Goal         string          `json:"goal"`
	Relations    json.RawMessage `json:"relations"`
}

func characterList(w http.ResponseWriter, r *http.Request) {
	list, err := db.ListStoryCharacters(entPath(r, "bookId"))
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(w, list, "")
}

func characterCreate(w http.ResponseWriter, r *http.Request) {
	in, ok := entDecode[characterInput](w, r)
	if !ok {
		return
	}
	c := &db.StoryCharacter{
		BookID:      entPath(r, "bookId"),
		Name:        in.Name,
		Importance:  in.Importance,
		Profile:     in.Profile,
		Status:      in.Status,
		Avatar:      in.Avatar,
		Aliases:     in.Aliases,
		Role:        in.Role,
		Gender:      in.Gender,
		Age:         in.Age,
		Appearance:  in.Appearance,
		Personality: in.Personality,
		Background:  in.Background,
		Goal:        in.Goal,
		Relations:   in.Relations,
	}
	if in.FirstChapter != nil {
		c.FirstChapter = *in.FirstChapter
	}
	if in.LastChapter != nil {
		c.LastChapter = *in.LastChapter
	}
	created, err := db.UpsertStoryCharacter(c)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if created == nil {
		response.Fail(w, http.StatusBadRequest, "name 为必填项")
		return
	}
	response.Created(w, created, "人物已创建")
}

func characterUpdate(w http.ResponseWriter, r *http.Request) {
	body, ok := entDecode[map[string]json.RawMessage](w, r)
	if !ok {
		return
	}
	updates := map[string]any{}
	// 姓名与性别只在创建时设置，后续不允许修改。
	for _, key := range []string{
		"importance", "profile", "status", "avatar", "role",
		"age", "appearance", "personality", "background", "goal",
	} {
		if raw, has := body[key]; has {
			updates[key] = db.RawToString(raw)
		}
	}
	for _, key := range []string{"aliases", "relations"} {
		if raw, has := body[key]; has && len(raw) > 0 {
			updates[key] = string(raw)
		}
	}
	for _, key := range []string{"firstChapter", "lastChapter"} {
		if raw, has := body[key]; has {
			if n, ok := db.RawToInt64(raw); ok {
				updates[key] = n
			}
		}
	}
	c, err := db.UpdateStoryCharacter(entPath(r, "id"), updates)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if c == nil {
		response.Fail(w, http.StatusNotFound, "未找到指定的人物")
		return
	}
	response.Success(w, c, "人物已更新")
}

func characterDelete(w http.ResponseWriter, r *http.Request) {
	ok, err := db.DeleteStoryCharacter(entPath(r, "id"))
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		response.Fail(w, http.StatusNotFound, "未找到指定的人物")
		return
	}
	response.Success(w, nil, "人物已删除")
}

// ──────────────────── 人物阶段 ────────────────────

type characterStageInput struct {
	Importance  string          `json:"importance"`
	Status      string          `json:"status"`
	Profile     string          `json:"profile"`
	Role        string          `json:"role"`
	Gender      string          `json:"gender"`
	Age         string          `json:"age"`
	Appearance  string          `json:"appearance"`
	Personality string          `json:"personality"`
	Background  string          `json:"background"`
	Goal        string          `json:"goal"`
	Images      json.RawMessage `json:"images"`
	SortOrder   *int64          `json:"sortOrder"`
}

// syncCharacterAvatar 用最新阶段的第一张图片同步人物头像。
func syncCharacterAvatar(characterID string) {
	stages, err := db.ListCharacterStages(characterID)
	if err != nil || len(stages) == 0 {
		return
	}
	latest := stages[len(stages)-1]
	var images []string
	_ = json.Unmarshal(latest.Images, &images)
	avatar := ""
	if len(images) > 0 {
		avatar = images[0]
	}
	_ = db.SetStoryCharacterAvatar(characterID, avatar)
}

func characterStageList(w http.ResponseWriter, r *http.Request) {
	list, err := db.ListCharacterStages(entPath(r, "id"))
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(w, list, "")
}

func characterStageCreate(w http.ResponseWriter, r *http.Request) {
	characterID := entPath(r, "id")
	c, err := db.GetStoryCharacterByID(characterID)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if c == nil {
		response.Fail(w, http.StatusNotFound, "未找到指定的人物")
		return
	}
	in, ok := entDecode[characterStageInput](w, r)
	if !ok {
		return
	}
	stage := &db.CharacterStage{
		BookID:      c.BookID,
		CharacterID: characterID,
		Importance:  in.Importance,
		Status:      in.Status,
		Profile:     in.Profile,
		Role:        in.Role,
		Gender:      in.Gender,
		Age:         in.Age,
		Appearance:  in.Appearance,
		Personality: in.Personality,
		Background:  in.Background,
		Goal:        in.Goal,
		Images:      in.Images,
	}
	created, err := db.CreateCharacterStage(stage)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	syncCharacterAvatar(characterID)
	response.Created(w, created, "阶段已创建")
}

func characterStageUpdate(w http.ResponseWriter, r *http.Request) {
	id := entPath(r, "id")
	existing, err := db.GetCharacterStage(id)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if existing == nil {
		response.Fail(w, http.StatusNotFound, "未找到指定的阶段")
		return
	}
	body, ok := entDecode[map[string]json.RawMessage](w, r)
	if !ok {
		return
	}
	updates := map[string]any{}
	// 性别继承自人物表，阶段中不允许修改。
	for _, key := range []string{
		"importance", "status", "profile", "role",
		"age", "appearance", "personality", "background", "goal",
	} {
		if raw, has := body[key]; has {
			updates[key] = db.RawToString(raw)
		}
	}
	if raw, has := body["images"]; has && len(raw) > 0 {
		updates["images"] = string(raw)
	}
	if raw, has := body["sortOrder"]; has {
		if n, ok := db.RawToInt64(raw); ok {
			updates["sortOrder"] = n
		}
	}
	stage, err := db.UpdateCharacterStage(id, updates)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	syncCharacterAvatar(existing.CharacterID)
	response.Success(w, stage, "阶段已更新")
}

func characterStageDelete(w http.ResponseWriter, r *http.Request) {
	id := entPath(r, "id")
	existing, err := db.GetCharacterStage(id)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if existing == nil {
		response.Fail(w, http.StatusNotFound, "未找到指定的阶段")
		return
	}
	ok, err := db.DeleteCharacterStage(id)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		response.Fail(w, http.StatusNotFound, "未找到指定的阶段")
		return
	}
	syncCharacterAvatar(existing.CharacterID)
	response.Success(w, nil, "阶段已删除")
}

// ──────────────────── 人物章节快照 ────────────────────

type characterSnapshotInput struct {
	BookID    string          `json:"bookId"`
	Chapter   int             `json:"chapter"`
	ChapterID string          `json:"chapterId"`
	Snapshot  json.RawMessage `json:"snapshot"`
	Summary   string          `json:"summary"`
}

func characterSnapshotList(w http.ResponseWriter, r *http.Request) {
	list, err := db.ListCharacterSnapshots(entPath(r, "id"))
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(w, list, "")
}

func characterSnapshotCreate(w http.ResponseWriter, r *http.Request) {
	characterID := entPath(r, "id")
	in, ok := entDecode[characterSnapshotInput](w, r)
	if !ok {
		return
	}
	bookID := in.BookID
	if bookID == "" {
		c, err := db.GetStoryCharacterByID(characterID)
		if err != nil {
			response.Fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		if c == nil {
			response.Fail(w, http.StatusNotFound, "未找到指定的人物")
			return
		}
		bookID = c.BookID
	}
	s, err := db.SaveCharacterSnapshot(&db.CharacterSnapshot{
		BookID:      bookID,
		CharacterID: characterID,
		Chapter:     in.Chapter,
		ChapterID:   in.ChapterID,
		Snapshot:    in.Snapshot,
		Summary:     in.Summary,
	})
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.Created(w, s, "快照已保存")
}

func characterSnapshotDelete(w http.ResponseWriter, r *http.Request) {
	ok, err := db.DeleteCharacterSnapshot(entPath(r, "id"))
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		response.Fail(w, http.StatusNotFound, "未找到指定的快照")
		return
	}
	response.Success(w, nil, "快照已删除")
}

// ──────────────────── 人物阶段图片 ────────────────────

type characterImageInput struct {
	BookID       string `json:"bookId"`
	Stage        string `json:"stage"`
	StartChapter *int   `json:"startChapter"`
	EndChapter   *int   `json:"endChapter"`
	Image        string `json:"image"`
	Description  string `json:"description"`
	IsCover      *int64 `json:"isCover"`
	SortOrder    *int64 `json:"sortOrder"`
}

func characterImageList(w http.ResponseWriter, r *http.Request) {
	list, err := db.ListCharacterImages(entPath(r, "id"))
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(w, list, "")
}

func characterImageCreate(w http.ResponseWriter, r *http.Request) {
	characterID := entPath(r, "id")
	in, ok := entDecode[characterImageInput](w, r)
	if !ok {
		return
	}
	bookID := in.BookID
	if bookID == "" {
		c, err := db.GetStoryCharacterByID(characterID)
		if err != nil {
			response.Fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		if c == nil {
			response.Fail(w, http.StatusNotFound, "未找到指定的人物")
			return
		}
		bookID = c.BookID
	}
	img := &db.CharacterImage{
		BookID:      bookID,
		CharacterID: characterID,
		Stage:       in.Stage,
		Image:       in.Image,
		Description: in.Description,
	}
	if in.StartChapter != nil {
		img.StartChapter = *in.StartChapter
	}
	if in.EndChapter != nil {
		img.EndChapter = *in.EndChapter
	}
	if in.IsCover != nil {
		img.IsCover = *in.IsCover
	}
	if in.SortOrder != nil {
		img.SortOrder = *in.SortOrder
	} else {
		// 未指定排序时接在已有阶段之后，保证阶段按创建顺序排列。
		existing, _ := db.ListCharacterImages(characterID)
		var maxSort int64 = -1
		for _, item := range existing {
			if item.SortOrder > maxSort {
				maxSort = item.SortOrder
			}
		}
		img.SortOrder = maxSort + 1
	}
	if img.Stage == "" {
		img.Stage = fmt.Sprintf("阶段 %d", img.SortOrder+1)
	}
	created, err := db.CreateCharacterImage(img)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if created == nil {
		response.Fail(w, http.StatusBadRequest, "image 为必填项")
		return
	}
	response.Created(w, created, "阶段图片已保存")
}

func characterImageUpdate(w http.ResponseWriter, r *http.Request) {
	body, ok := entDecode[map[string]json.RawMessage](w, r)
	if !ok {
		return
	}
	updates := map[string]any{}
	for _, key := range []string{"stage", "image", "description"} {
		if raw, has := body[key]; has {
			updates[key] = db.RawToString(raw)
		}
	}
	for _, key := range []string{"startChapter", "endChapter", "isCover", "sortOrder"} {
		if raw, has := body[key]; has {
			if n, ok := db.RawToInt64(raw); ok {
				updates[key] = n
			}
		}
	}
	img, err := db.UpdateCharacterImage(entPath(r, "id"), updates)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if img == nil {
		response.Fail(w, http.StatusNotFound, "未找到指定的图片")
		return
	}
	response.Success(w, img, "阶段图片已更新")
}

func characterImageDelete(w http.ResponseWriter, r *http.Request) {
	ok, err := db.DeleteCharacterImage(entPath(r, "id"))
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		response.Fail(w, http.StatusNotFound, "未找到指定的图片")
		return
	}
	response.Success(w, nil, "阶段图片已删除")
}
