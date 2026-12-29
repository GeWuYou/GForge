import { Badge } from '@gewuyou/gkit-ui'
import { AlertTriangle, CheckCircle2, XCircle } from 'lucide-react'
import type { PaletteGateFinding } from '@/api/client'

export interface GateBadgeProps {
  finding: PaletteGateFinding
}

export function GateBadge({ finding }: GateBadgeProps) {
  const tone = finding.passed ? 'success' : finding.severity === 'error' ? 'danger' : 'warning'

  return (
    <Badge variant={tone} className="font-mono">
      {finding.passed ? (
        <CheckCircle2 className="h-3 w-3" />
      ) : finding.severity === 'error' ? (
        <XCircle className="h-3 w-3" />
      ) : (
        <AlertTriangle className="h-3 w-3" />
      )}
      <span>{finding.code}</span>
    </Badge>
  )
}
