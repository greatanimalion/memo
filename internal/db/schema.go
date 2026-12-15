package db

var schemaStatements = []string{
	"CREATE TABLE IF NOT EXISTS memorys (" +
		"id TEXT PRIMARY KEY," +
		"isFolder INTEGER NOT NULL," +
		"title TEXT NOT NULL," +
		"fileUrl TEXT," +
		"parentId TEXT," +
		"created INTEGER NOT NULL," +
		"updated INTEGER NOT NULL," +
		"visitedTime INTEGER," +
		"size INTEGER," +
		"starred INTEGER NOT NULL)",
	"CREATE TABLE IF NOT EXISTS diarys (" +
		"id TEXT PRIMARY KEY," +
		"monthDiarys TEXT NOT NULL)",
	"CREATE TABLE IF NOT EXISTS sessions (" +
		"id TEXT PRIMARY KEY," +
		"title TEXT NOT NULL," +
		"lastUpdated TEXT NOT NULL," +
		"messages TEXT NOT NULL," +
		"description TEXT)",
	"CREATE TABLE IF NOT EXISTS agents (" +
		"id TEXT PRIMARY KEY," +
		"name TEXT NOT NULL," +
		"description TEXT NOT NULL," +
		"content TEXT NOT NULL)",
	"CREATE TABLE IF NOT EXISTS books (" +
		"id TEXT PRIMARY KEY," +
		"title TEXT NOT NULL," +
		"cover TEXT NOT NULL DEFAULT ''," +
		"tags TEXT NOT NULL DEFAULT '[]'," +
		"settings TEXT NOT NULL DEFAULT '{}')",
	"CREATE TABLE IF NOT EXISTS chapters (" +
		"id TEXT PRIMARY KEY," +
		"bookId TEXT NOT NULL," +
		"title TEXT NOT NULL," +
		"content TEXT NOT NULL DEFAULT ''," +
		"aiRes TEXT NOT NULL DEFAULT ''," +
		"isAi INTEGER NOT NULL DEFAULT 0," +
		"wordCount INTEGER NOT NULL DEFAULT 0," +
		"volumeId TEXT," +
		"`order` INTEGER NOT NULL DEFAULT 0," +
		"createdAt INTEGER NOT NULL DEFAULT 0," +
		"updatedAt INTEGER NOT NULL DEFAULT 0," +
		"metadata TEXT DEFAULT '{}'," +
		"currentVersionId TEXT NOT NULL DEFAULT ''," +
		"FOREIGN KEY (bookId) REFERENCES books(id) ON DELETE CASCADE)",
	// 章节版本：每次正文变更落一份独立文件，chapters.currentVersionId 指向当前版本。
	// createdBy 记录这次变更由用户（user）还是 AI（ai）产生。
	"CREATE TABLE IF NOT EXISTS chapterVersions (" +
		"id TEXT PRIMARY KEY," +
		"chapterId TEXT NOT NULL," +
		"bookId TEXT NOT NULL," +
		"contentFile TEXT NOT NULL DEFAULT ''," +
		"aiResFile TEXT NOT NULL DEFAULT ''," +
		"wordCount INTEGER NOT NULL DEFAULT 0," +
		"isAi INTEGER NOT NULL DEFAULT 0," +
		"createdBy TEXT NOT NULL DEFAULT 'user'," +
		"createdAt INTEGER NOT NULL DEFAULT 0," +
		"FOREIGN KEY (chapterId) REFERENCES chapters(id) ON DELETE CASCADE)",
	"CREATE INDEX IF NOT EXISTS idx_chapterVersions_chapter ON chapterVersions(chapterId, createdAt)",
	"CREATE TABLE IF NOT EXISTS volumes (" +
		"id TEXT PRIMARY KEY," +
		"bookId TEXT NOT NULL," +
		"title TEXT NOT NULL," +
		"`order` INTEGER NOT NULL DEFAULT 0," +
		"createdAt INTEGER NOT NULL DEFAULT 0," +
		"FOREIGN KEY (bookId) REFERENCES books(id) ON DELETE CASCADE)",
	"CREATE TABLE IF NOT EXISTS bookUtils (" +
		"id TEXT PRIMARY KEY," +
		"BookID TEXT NOT NULL," +
		"image TEXT NOT NULL," +
		"type TEXT NOT NULL," +
		"description TEXT NOT NULL," +
		"list TEXT NOT NULL," +
		"createTime TEXT NOT NULL)",
	"CREATE TABLE IF NOT EXISTS bookAgent (" +
		"id TEXT PRIMARY KEY," +
		"bookId TEXT NOT NULL," +
		"title TEXT NOT NULL DEFAULT ''," +
		"messages TEXT NOT NULL DEFAULT '[]'," +
		"status TEXT NOT NULL DEFAULT 'running'," +
		"createdAt INTEGER NOT NULL," +
		"updatedAt INTEGER NOT NULL," +
		"FOREIGN KEY (bookId) REFERENCES books(id) ON DELETE CASCADE)",
	// 各 Agent 节点的私有消息历史：每个节点单独读写自己的记录，
	// 工具调用与结果只回填到该节点的上下文，不与其他节点共享。
	"CREATE TABLE IF NOT EXISTS bookAgentMessages (" +
		"id TEXT PRIMARY KEY," +
		"bookId TEXT NOT NULL," +
		"agent TEXT NOT NULL," +
		"seq INTEGER NOT NULL DEFAULT 0," +
		"role TEXT NOT NULL," +
		"content TEXT NOT NULL DEFAULT ''," +
		"toolCalls TEXT NOT NULL DEFAULT '[]'," +
		"toolCallId TEXT NOT NULL DEFAULT ''," +
		"name TEXT NOT NULL DEFAULT ''," +
		"createdAt INTEGER NOT NULL DEFAULT 0," +
		"FOREIGN KEY (bookId) REFERENCES books(id) ON DELETE CASCADE)",
	"CREATE INDEX IF NOT EXISTS idx_bookAgentMessages_agent ON bookAgentMessages(bookId, agent, seq)",
	"CREATE TABLE IF NOT EXISTS bookAgentState (" +
		"bookId TEXT PRIMARY KEY," +
		"plan TEXT NOT NULL DEFAULT ''," +
		"progress TEXT NOT NULL DEFAULT '[]'," +
		"issues TEXT NOT NULL DEFAULT '[]'," +
		"updatedAt INTEGER NOT NULL DEFAULT 0," +
		"FOREIGN KEY (bookId) REFERENCES books(id) ON DELETE CASCADE)",
	// ─────────── 创作资料：小说背景 / 大纲 / 主线 ───────────
	// 一本书一条背景设定（1:1），承载世界观、基调等长期稳定信息。
	"CREATE TABLE IF NOT EXISTS bookBackgrounds (" +
		"bookId TEXT PRIMARY KEY," +
		"genre TEXT NOT NULL DEFAULT ''," +
		"theme TEXT NOT NULL DEFAULT ''," +
		"era TEXT NOT NULL DEFAULT ''," +
		"worldview TEXT NOT NULL DEFAULT ''," +
		"setting TEXT NOT NULL DEFAULT ''," +
		"tone TEXT NOT NULL DEFAULT ''," +
		"synopsis TEXT NOT NULL DEFAULT ''," +
		"rules TEXT NOT NULL DEFAULT '[]'," +
		"keywords TEXT NOT NULL DEFAULT '[]'," +
		"createdAt INTEGER NOT NULL DEFAULT 0," +
		"updatedAt INTEGER NOT NULL DEFAULT 0," +
		"FOREIGN KEY (bookId) REFERENCES books(id) ON DELETE CASCADE)",
	// 大纲按层级组织：book（总纲）→ volume（卷纲）→ chapter（章纲），
	// 通过 parentId 形成树，volumeId/chapterId 关联正式卷章。
	"CREATE TABLE IF NOT EXISTS outlines (" +
		"id TEXT PRIMARY KEY," +
		"bookId TEXT NOT NULL," +
		"parentId TEXT NOT NULL DEFAULT ''," +
		"volumeId TEXT NOT NULL DEFAULT ''," +
		"chapterId TEXT NOT NULL DEFAULT ''," +
		"level TEXT NOT NULL DEFAULT 'chapter'," +
		"title TEXT NOT NULL DEFAULT ''," +
		"content TEXT NOT NULL DEFAULT ''," +
		"sortOrder INTEGER NOT NULL DEFAULT 0," +
		"status TEXT NOT NULL DEFAULT 'planned'," +
		"createdAt INTEGER NOT NULL DEFAULT 0," +
		"updatedAt INTEGER NOT NULL DEFAULT 0," +
		"FOREIGN KEY (bookId) REFERENCES books(id) ON DELETE CASCADE)",
	"CREATE INDEX IF NOT EXISTS idx_outlines_book ON outlines(bookId, level, sortOrder)",
	// 主线 / 支线：记录整本书的叙事线及其推进进度与章节区间。
	"CREATE TABLE IF NOT EXISTS storylines (" +
		"id TEXT PRIMARY KEY," +
		"bookId TEXT NOT NULL," +
		"title TEXT NOT NULL," +
		"type TEXT NOT NULL DEFAULT 'main'," +
		"description TEXT NOT NULL DEFAULT ''," +
		"goal TEXT NOT NULL DEFAULT ''," +
		"status TEXT NOT NULL DEFAULT 'active'," +
		"priority INTEGER NOT NULL DEFAULT 0," +
		"startChapter INTEGER NOT NULL DEFAULT 0," +
		"endChapter INTEGER NOT NULL DEFAULT 0," +
		"progress TEXT NOT NULL DEFAULT ''," +
		"sortOrder INTEGER NOT NULL DEFAULT 0," +
		"createdAt INTEGER NOT NULL DEFAULT 0," +
		"updatedAt INTEGER NOT NULL DEFAULT 0," +
		"FOREIGN KEY (bookId) REFERENCES books(id) ON DELETE CASCADE)",
	"CREATE INDEX IF NOT EXISTS idx_storylines_book ON storylines(bookId, type)",
	// 人物章节快照：每章定稿后物化该人物当时的完整状态（JSON），
	// 便于回溯“第 N 章时他是什么样的”，无需重放全部事件。
	"CREATE TABLE IF NOT EXISTS characterSnapshots (" +
		"id TEXT PRIMARY KEY," +
		"bookId TEXT NOT NULL," +
		"characterId TEXT NOT NULL," +
		"chapter INTEGER NOT NULL DEFAULT 0," +
		"chapterId TEXT NOT NULL DEFAULT ''," +
		"snapshot TEXT NOT NULL DEFAULT '{}'," +
		"summary TEXT NOT NULL DEFAULT ''," +
		"createdAt INTEGER NOT NULL DEFAULT 0," +
		"UNIQUE(characterId, chapter)," +
		"FOREIGN KEY (bookId) REFERENCES books(id) ON DELETE CASCADE)",
	"CREATE INDEX IF NOT EXISTS idx_characterSnapshots_character ON characterSnapshots(characterId, chapter)",
	// 人物阶段图片：同一人物可按阶段（如少年期/黑化后）保存多张图片，
	// 用 startChapter/endChapter 标注该阶段适用的章节区间（0 表示不限）。
	"CREATE TABLE IF NOT EXISTS characterImages (" +
		"id TEXT PRIMARY KEY," +
		"bookId TEXT NOT NULL," +
		"characterId TEXT NOT NULL," +
		"stage TEXT NOT NULL DEFAULT ''," +
		"startChapter INTEGER NOT NULL DEFAULT 0," +
		"endChapter INTEGER NOT NULL DEFAULT 0," +
		"image TEXT NOT NULL," +
		"description TEXT NOT NULL DEFAULT ''," +
		"isCover INTEGER NOT NULL DEFAULT 0," +
		"sortOrder INTEGER NOT NULL DEFAULT 0," +
		"createdAt INTEGER NOT NULL DEFAULT 0," +
		"updatedAt INTEGER NOT NULL DEFAULT 0," +
		"FOREIGN KEY (bookId) REFERENCES books(id) ON DELETE CASCADE)",
	"CREATE INDEX IF NOT EXISTS idx_characterImages_character ON characterImages(characterId, stage, sortOrder)",
	// 人物阶段：结构与人物表基本一致（不含姓名），可含多张图片；
	// 人物信息每修改一次就新增一个阶段，用于回溯人物在不同阶段的状态。
	"CREATE TABLE IF NOT EXISTS characterStages (" +
		"id TEXT PRIMARY KEY," +
		"bookId TEXT NOT NULL," +
		"characterId TEXT NOT NULL," +
		"importance TEXT NOT NULL DEFAULT 'support'," +
		"status TEXT NOT NULL DEFAULT 'alive'," +
		"profile TEXT NOT NULL DEFAULT ''," +
		"role TEXT NOT NULL DEFAULT ''," +
		"gender TEXT NOT NULL DEFAULT ''," +
		"age TEXT NOT NULL DEFAULT ''," +
		"appearance TEXT NOT NULL DEFAULT ''," +
		"personality TEXT NOT NULL DEFAULT ''," +
		"background TEXT NOT NULL DEFAULT ''," +
		"images TEXT NOT NULL DEFAULT '[]'," +
		"sortOrder INTEGER NOT NULL DEFAULT 0," +
		"createdAt INTEGER NOT NULL DEFAULT 0," +
		"updatedAt INTEGER NOT NULL DEFAULT 0," +
		"FOREIGN KEY (characterId) REFERENCES storyCharacters(id) ON DELETE CASCADE)",
	"CREATE INDEX IF NOT EXISTS idx_characterStages_character ON characterStages(characterId, sortOrder)",
	// ─────────── 结构化台账（Ledger）：长篇记忆的唯一真相源 ───────────
	"CREATE TABLE IF NOT EXISTS storyCharacters (" +
		"id TEXT PRIMARY KEY," +
		"bookId TEXT NOT NULL," +
		"name TEXT NOT NULL," +
		"importance TEXT NOT NULL DEFAULT 'support'," +
		"profile TEXT NOT NULL DEFAULT ''," +
		"status TEXT NOT NULL DEFAULT 'alive'," +
		"firstChapter INTEGER NOT NULL DEFAULT 0," +
		"lastChapter INTEGER NOT NULL DEFAULT 0," +
		"createdAt INTEGER NOT NULL DEFAULT 0," +
		"updatedAt INTEGER NOT NULL DEFAULT 0," +
		"UNIQUE(bookId, name)," +
		"FOREIGN KEY (bookId) REFERENCES books(id) ON DELETE CASCADE)",
	"CREATE TABLE IF NOT EXISTS characterEvents (" +
		"id TEXT PRIMARY KEY," +
		"bookId TEXT NOT NULL," +
		"characterId TEXT NOT NULL," +
		"chapter INTEGER NOT NULL DEFAULT 0," +
		"narrativeTime TEXT NOT NULL DEFAULT ''," +
		"triggerEventId TEXT NOT NULL DEFAULT ''," +
		"field TEXT NOT NULL," +
		"oldValue TEXT NOT NULL DEFAULT ''," +
		"newValue TEXT NOT NULL DEFAULT ''," +
		"reason TEXT NOT NULL DEFAULT ''," +
		"createdAt INTEGER NOT NULL DEFAULT 0)",
	"CREATE INDEX IF NOT EXISTS idx_characterEvents_character ON characterEvents(characterId, chapter)",
	"CREATE TABLE IF NOT EXISTS storyEvents (" +
		"id TEXT PRIMARY KEY," +
		"bookId TEXT NOT NULL," +
		"chapter INTEGER NOT NULL DEFAULT 0," +
		"narrativeTime TEXT NOT NULL DEFAULT ''," +
		"summary TEXT NOT NULL DEFAULT ''," +
		"characterIds TEXT NOT NULL DEFAULT '[]'," +
		"locationId TEXT NOT NULL DEFAULT ''," +
		"causeEventId TEXT NOT NULL DEFAULT ''," +
		"stateDelta TEXT NOT NULL DEFAULT '{}'," +
		"createdAt INTEGER NOT NULL DEFAULT 0)",
	"CREATE INDEX IF NOT EXISTS idx_storyEvents_chapter ON storyEvents(bookId, chapter)",
	"CREATE TABLE IF NOT EXISTS storyLocations (" +
		"id TEXT PRIMARY KEY," +
		"bookId TEXT NOT NULL," +
		"name TEXT NOT NULL," +
		"profile TEXT NOT NULL DEFAULT ''," +
		"createdAt INTEGER NOT NULL DEFAULT 0," +
		"updatedAt INTEGER NOT NULL DEFAULT 0," +
		"UNIQUE(bookId, name)," +
		"FOREIGN KEY (bookId) REFERENCES books(id) ON DELETE CASCADE)",
	"CREATE TABLE IF NOT EXISTS locationEvents (" +
		"id TEXT PRIMARY KEY," +
		"bookId TEXT NOT NULL," +
		"locationId TEXT NOT NULL," +
		"chapter INTEGER NOT NULL DEFAULT 0," +
		"narrativeTime TEXT NOT NULL DEFAULT ''," +
		"triggerEventId TEXT NOT NULL DEFAULT ''," +
		"state TEXT NOT NULL DEFAULT ''," +
		"reason TEXT NOT NULL DEFAULT ''," +
		"createdAt INTEGER NOT NULL DEFAULT 0)",
	"CREATE INDEX IF NOT EXISTS idx_locationEvents_location ON locationEvents(locationId, chapter)",
	"CREATE TABLE IF NOT EXISTS foreshadows (" +
		"id TEXT PRIMARY KEY," +
		"bookId TEXT NOT NULL," +
		"description TEXT NOT NULL," +
		"plantedChapter INTEGER NOT NULL DEFAULT 0," +
		"plannedResolveChapter INTEGER NOT NULL DEFAULT 0," +
		"resolvedChapter INTEGER NOT NULL DEFAULT 0," +
		"status TEXT NOT NULL DEFAULT 'open'," +
		"createdAt INTEGER NOT NULL DEFAULT 0," +
		"updatedAt INTEGER NOT NULL DEFAULT 0)",
	"CREATE INDEX IF NOT EXISTS idx_foreshadows_book ON foreshadows(bookId, status)",
	"CREATE TABLE IF NOT EXISTS storyClock (" +
		"bookId TEXT PRIMARY KEY," +
		"currentChapter INTEGER NOT NULL DEFAULT 0," +
		"narrativeTime TEXT NOT NULL DEFAULT ''," +
		"updatedAt INTEGER NOT NULL DEFAULT 0," +
		"FOREIGN KEY (bookId) REFERENCES books(id) ON DELETE CASCADE)",
	"CREATE TABLE IF NOT EXISTS usage_stats (" +
		"date TEXT PRIMARY KEY," +
		"typingMs INTEGER NOT NULL DEFAULT 0," +
		"activeMs INTEGER NOT NULL DEFAULT 0," +
		"updatedAt INTEGER NOT NULL DEFAULT 0)",
}

// migrations 对应此前 DatabaseHelper.runMigrations() 中尽力执行的 ALTER 语句：
// 执行失败意味着该列已存在。
var migrations = []string{
	"ALTER TABLE books DROP COLUMN author",
	"ALTER TABLE books ADD COLUMN volumes TEXT NOT NULL DEFAULT '[]'",
	"ALTER TABLE books ADD COLUMN settings TEXT NOT NULL DEFAULT '{}'",
	"ALTER TABLE books ADD COLUMN tags TEXT NOT NULL DEFAULT '[]'",
	"ALTER TABLE books ADD COLUMN description TEXT NOT NULL DEFAULT ''",
	"ALTER TABLE books ADD COLUMN createdAt INTEGER NOT NULL DEFAULT 0",
	"ALTER TABLE books ADD COLUMN updatedAt INTEGER NOT NULL DEFAULT 0",
	// chapters.aiRes：章节对应的 AI 回答，与正文 content 分开留存。
	"ALTER TABLE chapters ADD COLUMN aiRes TEXT NOT NULL DEFAULT ''",
	// chapters.isAi：1 表示 AI 写的章节（读 aiRes），0 表示人工写的章节（读 content）。
	"ALTER TABLE chapters ADD COLUMN isAi INTEGER NOT NULL DEFAULT 0",
	// chapters.currentVersionId：指向 chapterVersions 中当前生效的版本。
	"ALTER TABLE chapters ADD COLUMN currentVersionId TEXT NOT NULL DEFAULT ''",
	// chapterVersions.isAi：该版本生效时是否为 AI 正文（决定恢复后读哪份文件）。
	"ALTER TABLE chapterVersions ADD COLUMN isAi INTEGER NOT NULL DEFAULT 0",
	// 兼容历史数据：已有 aiRes 但 content 为空的行视为 AI 写的章节。
	"UPDATE chapters SET isAi = 1 WHERE aiRes <> '' AND content = ''",
	// storyCharacters：长篇人物档案扩展字段。会变化的状态仍写 characterEvents，
	// 这里只放头像、外貌、性格等相对稳定的基础信息。
	"ALTER TABLE storyCharacters ADD COLUMN avatar TEXT NOT NULL DEFAULT ''",
	"ALTER TABLE storyCharacters ADD COLUMN aliases TEXT NOT NULL DEFAULT '[]'",
	"ALTER TABLE storyCharacters ADD COLUMN role TEXT NOT NULL DEFAULT ''",
	"ALTER TABLE storyCharacters ADD COLUMN gender TEXT NOT NULL DEFAULT ''",
	"ALTER TABLE storyCharacters ADD COLUMN age TEXT NOT NULL DEFAULT ''",
	"ALTER TABLE storyCharacters ADD COLUMN appearance TEXT NOT NULL DEFAULT ''",
	"ALTER TABLE storyCharacters ADD COLUMN personality TEXT NOT NULL DEFAULT ''",
	"ALTER TABLE storyCharacters ADD COLUMN background TEXT NOT NULL DEFAULT ''",
	"ALTER TABLE storyCharacters ADD COLUMN goal TEXT NOT NULL DEFAULT ''",
	"ALTER TABLE storyCharacters ADD COLUMN relations TEXT NOT NULL DEFAULT '[]'",
	// characterStages.goal：阶段不再需要目标字段，移除该列。
	"ALTER TABLE characterStages DROP COLUMN goal",
	// 正文/资料改为保存 txt 文件路径：books 记录书籍目录，
	// 角色与背景记录各自的 txt 文件。
	"ALTER TABLE books ADD COLUMN filePath TEXT NOT NULL DEFAULT ''",
	"ALTER TABLE storyCharacters ADD COLUMN filePath TEXT NOT NULL DEFAULT ''",
	"ALTER TABLE bookBackgrounds ADD COLUMN filePath TEXT NOT NULL DEFAULT ''",
}
