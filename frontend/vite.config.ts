import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { createWorkbenchManualChunks, viteAppearanceBootstrapPlugin } from '@gewuyou/gkit-ui/vite'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

const __dirname = path.dirname(fileURLToPath(import.meta.url))

const LAZY_RADIX_PACKAGES = ['@radix-ui/react-select', '@radix-ui/react-slider']

const LAZY_GKIT_MODULES = [
  /\/@gewuyou\/gkit-ui\/dist\/media\//,
  /\/@gewuyou\/gkit-ui\/dist\/editor\//,
  /\/@gewuyou\/gkit-ui\/dist\/components\/data\//,
  /\/@gewuyou\/gkit-ui\/dist\/components\/shell\/AppSplitWorkbenchShell\.js$/,
  /\/@gewuyou\/gkit-ui\/dist\/platform\/shortcuts\/(?:AppShortcutDialog|AppShortcutSettings)\.js$/,
  /\/@gewuyou\/gkit-ui\/dist\/components\/ui\/(?:ActivityQueueDrawer|AppAnsiLogViewer|AppCodeBlock|AppCommandPalette|AppConflictBanner|AppContextMenu|AppDateTimeRangePicker|AppDraftToolbar|AppDrawer|AppDropzone|AppErrorFeedback|AppFormValidationFeedback|AppHistoryList|AppItemActionsMenu|AppMarkdown|AppMeter|AppPagination|AppReleaseNotes|AppReleaseUpdateDialog|AppResponsivePage|AppSchemaForm|AppSegmentedControl|AppSelect|AppSkeletonSection|AppSlider|AppStageProgress|AppStatCard|AppTagInput|Card|EmptyState|markdownParser|NumberScrubberInput|PageHeader|ResizableSplitPane|Skeleton|Textarea|ViewModeToggle|WorkbenchTabStrip)\.js$/,
  /\/@gewuyou\/gkit-ui\/dist\/hooks\/(?:draftHash|draftHistoryReducer|useDeferredPending|useDraftState|useLoadingRows|usePageBounds|useReleaseUpdateController|useStickToBottom|useVersionArrivalPoll)\.js$/,
]

export default defineConfig({
  plugins: [
    viteAppearanceBootstrapPlugin({
      storagePrefix: 'gforge',
      defaultTheme: 'system',
      defaultAccent: 'cobalt',
      defaultSurface: 'calibrated',
      defaultLocale: 'en',
      detectBrowserLocale: true,
      setHtmlLang: true,
    }),
    react(),
    tailwindcss(),
  ],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  build: {
    manifest: true,
    rollupOptions: {
      output: {
        manualChunks: createWorkbenchManualChunks({
          includeOptionalVendors: ['tanstack', 'router', 'state'],
          extraChunks: [
            { name: 'vendor-radix-lazy', match: LAZY_RADIX_PACKAGES },
            { name: 'vendor-gkit-lazy', match: LAZY_GKIT_MODULES },
          ],
        }),
      },
    },
  },
  server: {
    port: 5174,
    proxy: {
      '/api': 'http://127.0.0.1:4173',
      '/mcp': 'http://127.0.0.1:4173',
    },
  },
})
