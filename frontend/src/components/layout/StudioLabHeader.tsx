import type { ComponentType, ReactNode } from 'react'
import { AppItemActionsMenu, type ItemActionMenuItem } from '@gewuyou/gkit-ui'
import { AppButton } from '@/components/AppButton'
import { cn } from '@/components/cn'

export interface StudioLabHeaderAction {
  key: string
  label: string
  icon?: ReactNode
  onClick: () => void
  disabled?: boolean
  variant?: 'primary' | 'secondary' | 'soft' | 'ghost' | 'outline' | 'danger'
}

export interface StudioLabHeaderProps {
  icon: ComponentType<{ className?: string }>
  title: string
  modeSwitcher?: ReactNode
  inlineControls?: ReactNode
  primaryAction?: StudioLabHeaderAction
  secondaryActions?: readonly StudioLabHeaderAction[]
  className?: string
}

/**
 * Unified responsive top bar for Studio Lab observed and QA views.
 * Collapses more than one secondary action into GKit `<AppItemActionsMenu>` below `sm`
 * so narrow viewports never wrap action buttons into chaotic multi-row piles.
 */
export function StudioLabHeader({
  icon: Icon,
  title,
  modeSwitcher,
  inlineControls,
  primaryAction,
  secondaryActions = [],
  className,
}: StudioLabHeaderProps) {
  const collapseSecondaryOnMobile = secondaryActions.length > 1
  const menuItems: ItemActionMenuItem[] = secondaryActions.map((act) => ({
    key: act.key,
    label: act.label,
    icon: act.icon,
    disabled: act.disabled,
    destructive: act.variant === 'danger',
    onSelect: act.onClick,
  }))

  const hasRightControls =
    Boolean(inlineControls) || Boolean(primaryAction) || secondaryActions.length > 0

  return (
    <div
      className={cn(
        'flex flex-col gap-2.5 rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)] px-3.5 py-2.5 shadow-[var(--app-shadow-card)] sm:flex-row sm:flex-wrap sm:items-center sm:justify-between',
        className,
      )}
    >
      <div className="flex min-w-0 flex-wrap items-center gap-2.5">
        <span className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]">
          <Icon className="h-4 w-4" aria-hidden="true" />
        </span>
        <h1 className="truncate text-base font-semibold tracking-tight text-[var(--app-fg)]">
          {title}
        </h1>
        {modeSwitcher ? <div className="min-w-0 max-w-full">{modeSwitcher}</div> : null}
      </div>

      {hasRightControls ? (
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          {inlineControls}
          {primaryAction ? (
            <AppButton
              size="sm"
              variant={primaryAction.variant ?? 'soft'}
              disabled={primaryAction.disabled}
              onClick={primaryAction.onClick}
            >
              {primaryAction.icon}
              {primaryAction.label}
            </AppButton>
          ) : null}

          {secondaryActions.length === 1 ? (
            <AppButton
              size="sm"
              variant={secondaryActions[0].variant ?? 'secondary'}
              disabled={secondaryActions[0].disabled}
              onClick={secondaryActions[0].onClick}
            >
              {secondaryActions[0].icon}
              {secondaryActions[0].label}
            </AppButton>
          ) : null}

          {collapseSecondaryOnMobile ? (
            <>
              <div className="hidden items-center gap-2 sm:inline-flex">
                {secondaryActions.map((act) => (
                  <AppButton
                    key={act.key}
                    size="sm"
                    variant={act.variant ?? 'secondary'}
                    disabled={act.disabled}
                    onClick={act.onClick}
                  >
                    {act.icon}
                    {act.label}
                  </AppButton>
                ))}
              </div>
              <div className="sm:hidden">
                <AppItemActionsMenu items={menuItems} />
              </div>
            </>
          ) : null}
        </div>
      ) : null}
    </div>
  )
}
