import { useEffect, useState } from 'react'
import { Input } from '@gewuyou/gkit-ui'

export interface InlineNoteInputProps {
  value: string
  placeholder: string
  ariaLabel: string
  onCommit: (next: string) => void
}

export function InlineNoteInput({ value, placeholder, ariaLabel, onCommit }: InlineNoteInputProps) {
  const [draft, setDraft] = useState(value)

  useEffect(() => {
    setDraft(value)
  }, [value])

  const commit = () => {
    const trimmed = draft.trim()
    if (trimmed !== value.trim()) {
      onCommit(trimmed)
    }
  }

  return (
    <Input
      type="text"
      value={draft}
      aria-label={ariaLabel}
      placeholder={placeholder}
      onChange={(e) => setDraft(e.target.value)}
      onBlur={commit}
      onKeyDown={(e) => {
        if (e.key === 'Enter') {
          e.preventDefault()
          commit()
          ;(e.currentTarget as HTMLInputElement).blur()
        }
      }}
      onClick={(e) => e.stopPropagation()}
      className="h-7 w-full min-w-[110px] text-xs"
    />
  )
}
