﻿﻿import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { useWriterStore } from '@renderer/store/useWriterStore'
import LeftPanel, { type PanelTab } from '@renderer/pages/book/components/LeftPanel'
import Bookshelf from '@renderer/pages/book/components/Bookshelf'
import CharacterStagePanel from '@renderer/pages/book/components/character/CharacterStagePanel'
import OutlineMarkdownPanel from '@renderer/pages/book/components/outline/OutlineMarkdownPanel'
import useAppStore from '@renderer/store/app'
import { ManusEditor } from './components/editor/ManusEditor'
import { AgentEditor } from './components/editor/AgentEditor'
import type { Outline, StoryCharacter } from '@type/book'

export default function TextEditorPage() {
  const [searchParams] = useSearchParams()
  const bookId = searchParams.get('id')
  const loadBookById = useWriterStore((s) => s.loadBookById)
  const appStore = useAppStore()
  const [bookAgentOpen, setBookAgentOpen] = useState(false)
  const [agentRunning, setAgentRunning] = useState(false)
  const [activeTab, setActiveTab] = useState<PanelTab>('chapters')
  const [selectedCharacter, setSelectedCharacter] = useState<StoryCharacter | null>(null)
  const [selectedOutline, setSelectedOutline] = useState<Outline | null>(null)

  useEffect(() => {
    if (bookId) {
      loadBookById(bookId)
    }
  }, [bookId])

  useEffect(() => {
    setSelectedCharacter(null)
    setSelectedOutline(null)
  }, [bookId])

  const handleTabChange = (tab: PanelTab) => {
    setActiveTab(tab)
    if (tab !== 'characters') {
      setSelectedCharacter(null)
    }
    if (tab !== 'outline') {
      setSelectedOutline(null)
    }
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

  if (!bookId) {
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
          selectedCharacterId={selectedCharacter?.id ?? null}
          onSelectCharacter={setSelectedCharacter}
          selectedOutlineId={selectedOutline?.id ?? null}
          onSelectOutline={setSelectedOutline}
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
