import { memo, useEffect, useState } from 'react'

export interface InlineNoteInputProps {
  value: string
  placeholder: string
  ariaLabel: string
  onCommit: (nextValue: string) => void
}

export const InlineNoteInput = memo(function InlineNoteInput({
  value,
  placeholder,
  ariaLabel,
  onCommit,
}: InlineNoteInputProps) {
  const [draft, setDraft] = useState(value)

  useEffect(() => {
    setDraft(value)
  }, [value])

  const commit = () => {
    if (draft !== value) {
      onCommit(draft)
    }
  }

  return (
    <input
      type="text"
      value={draft}
      onChange={(e) => setDraft(e.target.value)}
      onBlur={commit}
      onKeyDown={(e) => {
        if (e.key === 'Enter') {
          e.preventDefault()
          commit()
        }
      }}
      placeholder={placeholder}
      aria-label={ariaLabel}
      className="h-7 w-full min-w-[140px] rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface-muted)] px-2 text-xs text-[var(--app-fg)] placeholder:text-[var(--app-fg-faint)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--app-ring)]"
    />
  )
})
