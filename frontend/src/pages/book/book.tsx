import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { useWriterStore } from '@renderer/store/useWriterStore'
import LeftPanel, { type PanelTab } from '@renderer/pages/book/components/LeftPanel'
import Bookshelf from '@renderer/pages/book/components/Bookshelf'
import useAppStore from '@renderer/store/app'
import { ManusEditor } from './components/editor/ManusEditor'
import { AgentEditor } from './components/editor/AgentEditor'
import type { StoryCharacter } from '@type/book'

export default function TextEditorPage() {
  const [searchParams] = useSearchParams()
  const bookId = searchParams.get('id')
  const loadBookById = useWriterStore((s) => s.loadBookById)
  const appStore = useAppStore()
  const [bookAgentOpen, setBookAgentOpen] = useState(false)
  const [activeTab, setActiveTab] = useState<PanelTab>('chapters')
  const [selectedCharacter, setSelectedCharacter] = useState<StoryCharacter | null>(null)

  useEffect(() => {
    if (bookId) {
      loadBookById(bookId)
    }
  }, [bookId])

  useEffect(() => {
    setSelectedCharacter(null)
  }, [bookId])

  const handleTabChange = (tab: PanelTab) => {
    setActiveTab(tab)
    if (tab !== 'characters') {
      setSelectedCharacter(null)
    }
  }

  if (!bookId) {
    return <Bookshelf />
  }

  return (
    <div className="h-full w-full flex bg-theme-primary">
      <div className='flex h-full w-full'>
        <LeftPanel
          isBookScreen={appStore.isBookScreen}
          onOpenBookAgent={() => setBookAgentOpen(true)}
          activeTab={activeTab}
          onTabChange={handleTabChange}
          selectedCharacterId={selectedCharacter?.id ?? null}
          onSelectCharacter={setSelectedCharacter}
        />
        {bookAgentOpen ? (
          <AgentEditor
            character={selectedCharacter}
            characterMode={activeTab === 'characters'}
            onClose={() => setBookAgentOpen(false)}
          />
        ) : (
          <ManusEditor />
        )}
      </div>
    </div>
  )
}
