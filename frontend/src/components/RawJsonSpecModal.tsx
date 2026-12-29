import { useEffect, useMemo, useState } from 'react'
import {
  AppFormValidationFeedback,
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@gewuyou/gkit-ui'
import { AppCodeEditor, lintJsonSyntax, type CodeEditorDiagnostic } from '@gewuyou/gkit-ui/editor'
import { Check, Code2, Sparkles } from 'lucide-react'
import { useI18n } from '@/locales'

export interface RawJsonSpecModalProps<T extends object> {
  open: boolean
  onOpenChange: (open: boolean) => void
  title?: string
  spec: T
  onApply: (nextSpec: T) => void
  validate?: (parsed: Record<string, unknown>) => string | null
}

export function RawJsonSpecModal<T extends object>({
  open,
  onOpenChange,
  title,
  spec,
  onApply,
  validate,
}: RawJsonSpecModalProps<T>) {
  const { t } = useI18n()
  const [source, setSource] = useState('')

  useEffect(() => {
    if (open) {
      setSource(JSON.stringify(spec, null, 2))
    }
  }, [open, spec])

  const syntaxDiagnostics = useMemo(() => lintJsonSyntax(source), [source])

  const semanticError = useMemo<string | null>(() => {
    if (syntaxDiagnostics.length > 0) return null
    if (!source.trim()) return t.wave3.rawJsonInvalidObject
    try {
      const parsed: unknown = JSON.parse(source)
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
        return t.wave3.rawJsonInvalidObject
      }
      return validate ? validate(parsed as Record<string, unknown>) : null
    } catch {
      return t.wave3.rawJsonInvalidObject
    }
  }, [source, syntaxDiagnostics.length, t.wave3.rawJsonInvalidObject, validate])

  const extraDiagnostics = useMemo<CodeEditorDiagnostic[]>(
    () => (semanticError ? [{ severity: 'error', line: 1, message: semanticError }] : []),
    [semanticError],
  )

  const hasErrors = syntaxDiagnostics.length > 0 || Boolean(semanticError)

  const handleFormat = () => {
    if (syntaxDiagnostics.length > 0) return
    try {
      const parsed: unknown = JSON.parse(source)
      setSource(JSON.stringify(parsed, null, 2))
    } catch {
      // Keep invalid text untouched for diagnostics.
    }
  }

  const handleApply = () => {
    if (hasErrors) return
    try {
      const parsed = JSON.parse(source) as T
      onApply(parsed)
      onOpenChange(false)
    } catch {
      // Guarded by hasErrors.
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent closeLabel={t.app.close} className="max-w-3xl">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Code2 className="h-4 w-4 text-[var(--app-primary)]" />
            <span>{title ?? t.wave3.rawJsonTitle}</span>
          </DialogTitle>
          <DialogDescription>{t.wave3.rawJsonDesc}</DialogDescription>
        </DialogHeader>

        <div className="space-y-3 pt-2">
          <AppCodeEditor
            value={source}
            onChange={setSource}
            language="json"
            diagnostics={extraDiagnostics}
            ariaLabel={t.wave3.rawJsonAriaLabel}
            maxHeight={380}
            minRows={14}
            onSave={() => handleApply()}
          />
          <AppFormValidationFeedback
            error={syntaxDiagnostics[0]?.message ?? semanticError ?? null}
          />
        </div>

        <DialogFooter>
          <Button variant="ghost" disabled={syntaxDiagnostics.length > 0} onClick={handleFormat}>
            <Sparkles className="h-3.5 w-3.5" />
            {t.wave3.rawJsonFormat}
          </Button>
          <Button variant="secondary" onClick={() => onOpenChange(false)}>
            {t.app.cancel}
          </Button>
          <Button variant="default" disabled={hasErrors} onClick={handleApply}>
            <Check className="h-3.5 w-3.5" />
            {t.wave3.rawJsonApply}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
