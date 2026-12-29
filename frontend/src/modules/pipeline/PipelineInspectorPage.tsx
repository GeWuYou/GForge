import { useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { AppResponsivePage, AppSegmentedControl, PageHeader } from '@gewuyou/gkit-ui'
import { getWorkspaceGraph } from '@/api/client'
import { useI18n } from '@/locales'
import { BuildDagInspector } from './BuildDagInspector'
import { DependencyGraphCanvas } from './DependencyGraphCanvas'
import { RecipeGraphEditor } from './RecipeGraphEditor'

type PipelineTab = 'graph' | 'build' | 'recipes'

function parsePipelineTab(value: string | null): PipelineTab {
  if (value === 'build' || value === 'recipes') return value
  return 'graph'
}

export function PipelineInspectorPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const { slug = '', recipeId } = useParams<{ slug: string; recipeId?: string }>()
  const [searchParams] = useSearchParams()

  const activeTab: PipelineTab = recipeId ? 'recipes' : parsePipelineTab(searchParams.get('tab'))

  const graphQuery = useQuery({
    queryKey: ['workspace-graph', slug],
    queryFn: ({ signal }) => getWorkspaceGraph(slug, signal),
    enabled: Boolean(slug),
    retry: false,
  })

  const handleTabChange = (next: string) => {
    const tab = parsePipelineTab(next)
    navigate(`/w/${encodeURIComponent(slug)}/pipeline?tab=${tab}`, { replace: true })
  }

  return (
    <AppResponsivePage
      measure="wide"
      header={<PageHeader title={t.wave4.pipelineTitle} description={t.wave4.pipelineSubtitle} />}
      actions={
        <AppSegmentedControl
          size="sm"
          value={activeTab}
          onValueChange={handleTabChange}
          ariaLabel={t.wave4.pipelineTitle}
          options={[
            { value: 'graph', label: t.wave4.tabGraph },
            { value: 'build', label: t.wave4.tabBuild },
            { value: 'recipes', label: t.wave4.tabRecipes },
          ]}
        />
      }
    >
      {activeTab === 'graph' ? (
        <DependencyGraphCanvas
          workspaceSlug={slug}
          graph={graphQuery.data}
          isLoading={graphQuery.isLoading}
          isFetching={graphQuery.isFetching}
          error={graphQuery.isError ? graphQuery.error : undefined}
          onRefresh={() => void graphQuery.refetch()}
          onNavigate={(href) => navigate(href)}
        />
      ) : activeTab === 'build' ? (
        <BuildDagInspector workspaceSlug={slug} />
      ) : (
        <RecipeGraphEditor workspaceSlug={slug} initialRecipeId={recipeId} />
      )}
    </AppResponsivePage>
  )
}
