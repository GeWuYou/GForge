import { cn } from '@gewuyou/gkit-ui'
import { useId } from 'react'
import { BRAND_MARK_PATHS, BRAND_MARK_VIEWBOX } from './brandMarkGeometry'

export interface BrandMarkProps {
  className?: string
  ariaLabel?: string
}

export function BrandMark({ className, ariaLabel }: BrandMarkProps) {
  const rawId = useId()
  const suffix = rawId.replace(/:/g, '')
  const bgGradId = `gforge-brand-grad-${suffix}`
  const sheenGradId = `gforge-brand-sheen-${suffix}`

  return (
    <svg
      viewBox={BRAND_MARK_VIEWBOX}
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      className={cn('h-9 w-9 shrink-0 rounded-[10px]', className)}
      role={ariaLabel ? 'img' : undefined}
      aria-label={ariaLabel}
      aria-hidden={ariaLabel ? undefined : true}
    >
      <defs>
        <linearGradient id={bgGradId} x1="3" y1="2" x2="37" y2="38" gradientUnits="userSpaceOnUse">
          <stop offset="0%" style={{ stopColor: 'var(--app-primary)' }} />
          <stop
            offset="100%"
            style={{
              stopColor: 'color-mix(in srgb, var(--app-primary) 58%, var(--app-accent-secondary))',
            }}
          />
        </linearGradient>
        <linearGradient
          id={sheenGradId}
          x1="4"
          y1="2"
          x2="26"
          y2="24"
          gradientUnits="userSpaceOnUse"
        >
          <stop offset="0%" style={{ stopColor: 'var(--app-on-primary)', stopOpacity: 0.24 }} />
          <stop offset="65%" style={{ stopColor: 'var(--app-on-primary)', stopOpacity: 0 }} />
        </linearGradient>
      </defs>

      <rect x="0.75" y="0.75" width="38.5" height="38.5" rx="10.5" fill={`url(#${bgGradId})`} />
      <rect x="0.75" y="0.75" width="38.5" height="38.5" rx="10.5" fill={`url(#${sheenGradId})`} />
      <rect
        x="1.25"
        y="1.25"
        width="37.5"
        height="37.5"
        rx="10"
        style={{ stroke: 'var(--app-on-primary)' }}
        strokeOpacity="0.22"
        strokeWidth="1"
      />

      <path
        d={BRAND_MARK_PATHS.spark}
        style={{ fill: 'var(--app-on-primary)' }}
        fillOpacity="0.88"
      />
      <path d={BRAND_MARK_PATHS.anvilTop} style={{ fill: 'var(--app-on-primary)' }} />
      <path
        d={BRAND_MARK_PATHS.anvilBase}
        style={{ fill: 'var(--app-on-primary)' }}
        fillOpacity="0.82"
      />
    </svg>
  )
}
