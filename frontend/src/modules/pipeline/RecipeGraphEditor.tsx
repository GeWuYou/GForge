import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AppErrorFeedback,
  AppScrollArea,
  AppSelect,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  ConfirmDialog,
  EmptyState,
} from '@gewuyou/gkit-ui'
import { Eye, Play, Plus, Save, Trash2, Workflow } from 'lucide-react'
import {
  createSampleRecipe,
  deleteRecipe,
  executeRecipe,
  getRecipe,
  listRecipes,
  saveRecipe,
  type ExecuteRecipeResponse,
  type RecipeGraphSpec,
  type RecipeNode,
} from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { nextSequentialId } from '@/app/slugHelper'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'
import { layoutRecipeGraph } from './graphLayout'
import { RecipeNodeInspector } from './RecipeNodeInspector'
import { RecipePreviewCard } from './RecipePreviewCard'

export interface RecipeGraphEditorProps {
  workspaceSlug: string
  initialRecipeId?: string
}

export function RecipeGraphEditor({ workspaceSlug, initialRecipeId }: RecipeGraphEditorProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [selectedRecipeId, setSelectedRecipeId] = useState(initialRecipeId ?? '')
  const [draft, setDraft] = useState<RecipeGraphSpec | null>(null)
  const [dirty, setDirty] = useState(false)
  const [selectedNodeId, setSelectedNodeId] = useState<string | null>(null)
  const [execResult, setExecResult] = useState<ExecuteRecipeResponse | null>(null)
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false)

  const listQuery = useQuery({
    queryKey: ['recipes', workspaceSlug],
    queryFn: ({ signal }) => listRecipes(workspaceSlug, signal),
    enabled: Boolean(workspaceSlug),
    retry: false,
  })

  const recipes = useMemo(() => listQuery.data?.recipes ?? [], [listQuery.data?.recipes])
  const activeRecipeId = selectedRecipeId || recipes[0]?.id || ''

  const detailQuery = useQuery({
    queryKey: ['recipe', workspaceSlug, activeRecipeId],
    queryFn: ({ signal }) => getRecipe(workspaceSlug, activeRecipeId, signal),
    enabled: Boolean(workspaceSlug && activeRecipeId),
    retry: false,
  })

  useEffect(() => {
    if (detailQuery.data?.spec) {
      const cloned = structuredClone(detailQuery.data.spec)
      setDraft(cloned)
      setDirty(false)
      setSelectedNodeId((prev) =>
        prev && cloned.nodes.some((n) => n.id === prev) ? prev : (cloned.nodes[0]?.id ?? null),
      )
      setExecResult(null)
    } else if (!activeRecipeId) {
      setDraft(null)
      setDirty(false)
      setSelectedNodeId(null)
      setExecResult(null)
    }
  }, [detailQuery.data?.spec, activeRecipeId])

  const createSampleMutation = useMutation({
    mutationFn: () =>
      createSampleRecipe(workspaceSlug, {
        id: nextSequentialId(
          'recipe',
          recipes.map((r) => r.id),
        ),
      }),
    onSuccess: (created) => {
      setSelectedRecipeId(created.spec.id)
      showToast('success', t.wave4.recipeSavedToast)
      void queryClient.invalidateQueries({ queryKey: ['recipes', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const saveMutation = useMutation({
    mutationFn: (spec: RecipeGraphSpec) => saveRecipe(workspaceSlug, spec.id, spec),
    onSuccess: (saved) => {
      setDraft(structuredClone(saved.spec))
      setDirty(false)
      showToast('success', t.wave4.recipeSavedToast)
      void queryClient.invalidateQueries({ queryKey: ['recipes', workspaceSlug] })
      void queryClient.invalidateQueries({ queryKey: ['recipe', workspaceSlug, saved.spec.id] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: string) => deleteRecipe(workspaceSlug, id),
    onSuccess: () => {
      setSelectedRecipeId('')
      setDraft(null)
      setExecResult(null)
      showToast('success', t.wave4.recipeDeletedToast)
      void queryClient.invalidateQueries({ queryKey: ['recipes', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const executeMutation = useMutation({
    mutationFn: async (opts: { targetNodeId?: string; dryRun: boolean; previewOnly?: boolean }) => {
      if (!draft) throw new Error('No active recipe')
      if (dirty) {
        await saveRecipe(workspaceSlug, draft.id, draft)
        setDirty(false)
      }
      return executeRecipe(workspaceSlug, draft.id, opts)
    },
    onSuccess: (res, vars) => {
      setExecResult(res)
      showToast(
        res.passed ? 'success' : 'warning',
        vars.targetNodeId
          ? t.wave4.recipePreviewToast.replace('{node}', vars.targetNodeId)
          : t.wave4.recipeExecutedToast.replace('{count}', String(res.nodeResults.length)),
      )
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const layout = useMemo(
    () => (draft ? layoutRecipeGraph(draft.nodes, draft.edges) : null),
    [draft],
  )
  const selectedNode = useMemo(
    () => draft?.nodes.find((n) => n.id === selectedNodeId) ?? null,
    [draft, selectedNodeId],
  )
  const selectedNodeResult = useMemo(() => {
    if (!execResult) return null
    if (selectedNodeId) {
      const exact = execResult.nodeResults.find((r) => r.nodeId === selectedNodeId)
      if (exact) return exact
    }
    return [...execResult.nodeResults].reverse().find((r) => Boolean(r.previewUrl)) ?? null
  }, [execResult, selectedNodeId])

  const mutateDraft = (updater: (prev: RecipeGraphSpec) => RecipeGraphSpec) => {
    setDraft((prev) => (prev ? updater(prev) : prev))
    setDirty(true)
  }

  const handleAddNode = () => {
    if (!draft) return
    const nextId = nextSequentialId(
      'step',
      draft.nodes.map((n) => n.id),
    )
    const newNode: RecipeNode = {
      id: nextId,
      op: 'color_adjust',
      label: nextId,
      params: { hueShiftDeg: 0, satMult: 1, lightShift: 0, contrast: 1 },
    }
    const prevSelected = selectedNodeId
    mutateDraft((prev) => ({
      ...prev,
      nodes: [...prev.nodes, newNode],
      edges: prevSelected ? [...prev.edges, { from: prevSelected, to: nextId }] : prev.edges,
    }))
    setSelectedNodeId(nextId)
  }

  if (listQuery.isError) {
    return (
      <AppErrorFeedback
        tone="error"
        title={t.errorBoundary.queryFailed}
        message={formatApiError(listQuery.error, t.errorBoundary.queryFailed)}
        retryLabel={t.app.retry}
        onRetry={() => void listQuery.refetch()}
      />
    )
  }

  return (
    <div className="space-y-4" data-testid="recipe-graph-panel">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)] p-3">
        <div className="flex flex-wrap items-center gap-2">
          {recipes.length > 0 ? (
            <AppSelect
              layout="compact"
              value={activeRecipeId}
              onValueChange={setSelectedRecipeId}
              ariaLabel={t.wave4.recipeSelectLabel}
              options={recipes.map((r) => ({ value: r.id, label: `${r.name} (${r.id})` }))}
            />
          ) : null}
          <Button
            size="sm"
            variant="secondary"
            disabled={createSampleMutation.isPending}
            onClick={() => createSampleMutation.mutate()}
          >
            <Plus className="h-3.5 w-3.5" />
            {createSampleMutation.isPending
              ? t.wave4.recipeCreatingSample
              : t.wave4.recipeCreateSample}
          </Button>
          {draft ? (
            <Badge variant={dirty ? 'warning' : 'success'}>
              {dirty ? t.palette.unsavedChanges : t.palette.savedToDisk}
            </Badge>
          ) : null}
        </div>

        {draft ? (
          <div className="flex flex-wrap items-center gap-1.5">
            <Button size="sm" variant="secondary" onClick={handleAddNode}>
              <Plus className="h-3.5 w-3.5" />
              {t.wave4.recipeAddNode}
            </Button>
            <Button
              size="sm"
              variant="secondary"
              disabled={saveMutation.isPending || !dirty}
              onClick={() => saveMutation.mutate(draft)}
            >
              <Save className="h-3.5 w-3.5" />
              {saveMutation.isPending ? t.wave4.recipeSaving : t.wave4.recipeSave}
            </Button>
            <Button
              size="sm"
              variant="secondary"
              disabled={executeMutation.isPending || !selectedNodeId}
              onClick={() =>
                executeMutation.mutate({
                  targetNodeId: selectedNodeId ?? undefined,
                  previewOnly: true,
                  dryRun: false,
                })
              }
            >
              <Eye className="h-3.5 w-3.5" />
              {executeMutation.isPending ? t.wave4.recipePreviewing : t.wave4.recipePreviewNode}
            </Button>
            <Button
              size="sm"
              variant="default"
              disabled={executeMutation.isPending}
              onClick={() => executeMutation.mutate({ dryRun: false })}
            >
              <Play className="h-3.5 w-3.5" />
              {executeMutation.isPending ? t.wave4.recipeRunning : t.wave4.recipeRunExport}
            </Button>
            <Button
              size="sm"
              variant="ghost"
              disabled={deleteMutation.isPending}
              onClick={() => setConfirmDeleteOpen(true)}
            >
              <Trash2 className="h-3.5 w-3.5 text-[var(--app-danger)]" />
              {t.wave4.recipeDelete}
            </Button>
          </div>
        ) : null}
      </div>

      {!draft ? (
        <EmptyState
          icon={Workflow}
          title={listQuery.isLoading ? t.app.loading : t.wave4.recipeEmptyTitle}
          description={t.wave4.recipeEmptyDesc}
          action={
            <Button
              variant="default"
              disabled={createSampleMutation.isPending}
              onClick={() => createSampleMutation.mutate()}
            >
              <Plus className="h-4 w-4" />
              {t.wave4.recipeCreateSample}
            </Button>
          }
        />
      ) : (
        <div className="grid grid-cols-1 gap-4 xl:grid-cols-[minmax(0,1fr)_360px]">
          <div className="space-y-4">
            <Card>
              <CardHeader>
                <CardTitle as="h2">{t.wave4.recipeDagTitle}</CardTitle>
                <Badge variant="neutral" className="font-mono text-[10px]">
                  {draft.nodes.length} · {draft.edges.length}
                </Badge>
              </CardHeader>
              <CardContent>
                {layout ? (
                  <AppScrollArea className="h-64 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)]">
                    <svg
                      data-testid="recipe-dag-svg"
                      role="group"
                      aria-label={t.wave4.recipeDagTitle}
                      width={layout.width}
                      height={layout.height}
                      className="block min-w-full"
                    >
                      {layout.edges.map((edge) => (
                        <path
                          key={`${edge.from}->${edge.to}-${edge.index}`}
                          d={edge.path}
                          fill="none"
                          stroke="var(--app-border)"
                          strokeWidth={1.6}
                        />
                      ))}
                      {layout.nodes.map((node) => {
                        const isSelected = selectedNodeId === node.id
                        return (
                          <g
                            key={node.id}
                            role="button"
                            tabIndex={0}
                            transform={`translate(${node.x} ${node.y})`}
                            className="cursor-pointer focus:outline-none"
                            onClick={() => setSelectedNodeId(node.id)}
                            onKeyDown={(e) => {
                              if (e.key === 'Enter' || e.key === ' ') {
                                e.preventDefault()
                                setSelectedNodeId(node.id)
                              }
                            }}
                          >
                            <rect
                              width={node.width}
                              height={node.height}
                              rx={10}
                              fill="var(--app-surface)"
                              stroke={isSelected ? 'var(--app-primary)' : 'var(--app-border)'}
                              strokeWidth={isSelected ? 2.4 : 1.3}
                            />
                            <text x={12} y={22} fill="var(--app-fg)" fontSize={12} fontWeight={600}>
                              {node.label}
                            </text>
                            <text
                              x={12}
                              y={40}
                              fill="var(--app-fg-muted)"
                              fontSize={10}
                              fontFamily="monospace"
                            >
                              {node.meta.op}
                            </text>
                          </g>
                        )
                      })}
                    </svg>
                  </AppScrollArea>
                ) : null}
              </CardContent>
            </Card>

            <RecipePreviewCard selectedNodeResult={selectedNodeResult} execResult={execResult} />
          </div>

          <Card>
            <CardHeader>
              <CardTitle as="h2">{t.wave4.recipeNodeInspectorTitle}</CardTitle>
            </CardHeader>
            <CardContent>
              {selectedNode ? (
                <RecipeNodeInspector
                  node={selectedNode}
                  allNodes={draft.nodes}
                  edges={draft.edges}
                  onUpdateNode={(nextNode) =>
                    mutateDraft((prev) => ({
                      ...prev,
                      nodes: prev.nodes.map((n) => (n.id === nextNode.id ? nextNode : n)),
                    }))
                  }
                  onRemoveNode={(id) => {
                    mutateDraft((prev) => ({
                      ...prev,
                      nodes: prev.nodes.filter((n) => n.id !== id),
                      edges: prev.edges.filter((e) => e.from !== id && e.to !== id),
                      outputs: prev.outputs.filter((o) => o.nodeId !== id),
                    }))
                    setSelectedNodeId(draft.nodes.find((n) => n.id !== id)?.id ?? null)
                  }}
                  onAddEdge={(edge) =>
                    mutateDraft((prev) => ({ ...prev, edges: [...prev.edges, edge] }))
                  }
                  onRemoveEdge={(index) =>
                    mutateDraft((prev) => ({
                      ...prev,
                      edges: prev.edges.filter((_, idx) => idx !== index),
                    }))
                  }
                />
              ) : (
                <p className="text-xs text-[var(--app-fg-muted)]">{t.wave4.graphDetailEmpty}</p>
              )}
            </CardContent>
          </Card>
        </div>
      )}

      <ConfirmDialog
        open={confirmDeleteOpen}
        onOpenChange={setConfirmDeleteOpen}
        title={t.wave4.recipeDeleteConfirmTitle}
        description={t.wave4.recipeDeleteConfirmDesc}
        confirmLabel={t.wave4.recipeDeleteConfirmAction}
        cancelLabel={t.app.cancel}
        danger
        loading={deleteMutation.isPending}
        onConfirm={() => {
          setConfirmDeleteOpen(false)
          if (draft) deleteMutation.mutate(draft.id)
        }}
      />
    </div>
  )
}
