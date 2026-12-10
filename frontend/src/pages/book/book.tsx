﻿﻿import { useCallback, useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { message } from 'antd'
import { useWriterStore } from '@renderer/store/useWriterStore'
import { useBookUiStore } from '@renderer/store/bookUi'
import LeftPanel, { type PanelTab } from '@renderer/pages/book/components/LeftPanel'
import Bookshelf from '@renderer/pages/book/components/Bookshelf'
import CharacterStagePanel from '@renderer/pages/book/components/character/CharacterStagePanel'
import OutlineMarkdownPanel from '@renderer/pages/book/components/outline/OutlineMarkdownPanel'
import useAppStore from '@renderer/store/app'
import { ManusEditor } from './components/editor/ManusEditor'
import { AgentEditor } from './components/editor/AgentEditor'
import { primeBookAgentContext } from '@renderer/services/book'
import type { Outline, StoryCharacter } from '@type/book'

export default function TextEditorPage() {
  const [searchParams] = useSearchParams()
  // URL 携带 id 时以 URL 为准；从侧边栏等入口进入 /book 时没有 id，
  // 回退到上次打开的书，避免又回到书架初始化
  const urlBookId = searchParams.get('id')
  const rememberedBookId = useBookUiStore((s) => s.bookId)
  const bookId = urlBookId || rememberedBookId
  const loadBookById = useWriterStore((s) => s.loadBookById)
  const appStore = useAppStore()
  // 书页 UI 状态存在全局 store，路由切换后返回时不会回到初始化
  const bookAgentOpen = useBookUiStore((s) => s.bookAgentOpen)
  const agentRunning = useBookUiStore((s) => s.agentRunning)
  const activeTab = useBookUiStore((s) => s.activeTab)
  const selectedCharacterId = useBookUiStore((s) => s.selectedCharacterId)
  const selectedOutlineId = useBookUiStore((s) => s.selectedOutlineId)
  const ensureBook = useBookUiStore((s) => s.ensureBook)
  const setActiveTab = useBookUiStore((s) => s.setActiveTab)
  const setBookAgentOpen = useBookUiStore((s) => s.setBookAgentOpen)
  const setAgentRunning = useBookUiStore((s) => s.setAgentRunning)
  const setSelectedCharacterId = useBookUiStore((s) => s.setSelectedCharacterId)
  const setSelectedOutlineId = useBookUiStore((s) => s.setSelectedOutlineId)
  // 面板回调只回传 id；具体对象由左侧列表加载后按 id 恢复
  const [selectedCharacter, setSelectedCharacter] = useState<StoryCharacter | null>(null)
  const [selectedOutline, setSelectedOutline] = useState<Outline | null>(null)
  const [bookMissing, setBookMissing] = useState(false)

  useEffect(() => {
    if (!bookId) return
    // 切换书籍时重置书页 UI 状态；同一本书内切换页面则保留
    ensureBook(bookId)
    let active = true
    setBookMissing(false)
    void loadBookById(bookId).then((ok) => {
      if (!active) return
      if (!ok) {
        // 书籍不存在或已被删除：回到书架，避免用默认书的随机 id 继续请求
        setBookMissing(true)
        useBookUiStore.getState().clearBook()
        message.warning('作品不存在或已被删除，已返回书架')
        return
      }
      // 切换书籍时加载该书上次任务留下的写书上下文快照
      void primeBookAgentContext(bookId).catch(() => {})
    })
    return () => {
      active = false
    }
  }, [bookId, loadBookById, ensureBook])

  useEffect(() => {
    setSelectedCharacter(null)
    setSelectedOutline(null)
  }, [bookId])

  const handleSelectCharacter = useCallback(
    (character: StoryCharacter | null) => {
      setSelectedCharacter(character)
      setSelectedCharacterId(character?.id ?? null)
    },
    [setSelectedCharacterId],
  )

  const handleSelectOutline = useCallback(
    (outline: Outline | null) => {
      setSelectedOutline(outline)
      setSelectedOutlineId(outline?.id ?? null)
    },
    [setSelectedOutlineId],
  )

  const handleTabChange = (tab: PanelTab) => {
    // 只切换视图，保留各面板上次的选中项，切回来时可恢复
    setActiveTab(tab)
  }

  const closeBookAgent = () => {
    setBookAgentOpen(false)
    setAgentRunning(false)
  }

  const toggleBookAgent = () => {
    if (bookAgentOpen) {
      closeBookAgent()
      return
    }
    setBookAgentOpen(true)
  }

  if (!bookId || bookMissing) {
    return <Bookshelf />
  }

  return (
    <div className="h-full w-full flex bg-theme-primary">
      <div className='flex h-full w-full'>
        <LeftPanel
          isBookScreen={appStore.isBookScreen}
          onOpenBookAgent={toggleBookAgent}
          agentMode={bookAgentOpen}
          agentRunning={agentRunning}
          activeTab={activeTab}
          onTabChange={handleTabChange}
          selectedCharacterId={selectedCharacterId}
          onSelectCharacter={handleSelectCharacter}
          selectedOutlineId={selectedOutlineId}
          onSelectOutline={handleSelectOutline}
        />
        {bookAgentOpen ? (
          <AgentEditor
            character={selectedCharacter}
            characterMode={activeTab === 'characters'}
            outline={selectedOutline}
            outlineMode={activeTab === 'outline'}
            agentRunning={agentRunning}
            onRunningChange={setAgentRunning}
            onClose={closeBookAgent}
          />
        ) : activeTab === 'characters' ? (
          <CharacterStagePanel character={selectedCharacter} />
        ) : activeTab === 'outline' ? (
          <OutlineMarkdownPanel outline={selectedOutline} />
        ) : (
          <ManusEditor />
        )}
      </div>
    </div>
  )
}
