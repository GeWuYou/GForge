// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"fmt"
	"io"
	"strings"
)

func (rt *Runtime) runCompletion(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		printCompletionUsage(rt.Stdout)
		return nil
	}
	if len(args) > 1 {
		return errorsNew("usage: gforge completion <bash|zsh|fish|powershell>")
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "bash":
		_, err := io.WriteString(rt.Stdout, bashCompletionScript)
		return err
	case "zsh":
		_, err := io.WriteString(rt.Stdout, zshCompletionScript)
		return err
	case "fish":
		_, err := io.WriteString(rt.Stdout, fishCompletionScript)
		return err
	case "powershell", "pwsh":
		_, err := io.WriteString(rt.Stdout, powershellCompletionScript)
		return err
	default:
		_, _ = fmt.Fprintln(rt.Stderr, "Supported shells: bash, zsh, fish, powershell")
		return fmt.Errorf("unsupported shell %q (expected: bash|zsh|fish|powershell)", args[0])
	}
}

func errorsNew(msg string) error {
	return fmt.Errorf("%s", msg)
}

func printCompletionUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, `Generate shell completion scripts for gforge.

Usage:
  gforge completion <bash|zsh|fish|powershell>

Examples:
  # Bash (add to ~/.bashrc)
  source <(gforge completion bash)

  # Zsh (add to ~/.zshrc)
  source <(gforge completion zsh)

  # Fish
  gforge completion fish | source

  # PowerShell (add to $PROFILE)
  gforge completion powershell | Out-String | Invoke-Expression`)
}

const bashCompletionScript = `# bash completion for gforge
_gforge_completions() {
  local cur cmd
  COMPREPLY=()
  cur="${COMP_WORDS[COMP_CWORD]}"

  local top_cmds="init register context observe stage staged schema doctor plugins workspace delivery palette ui sprite audio portrait tileset typography vfx trailer snapshot pack review job ci build sbom budgets engine-kit graph gc tag daemon studio mcp update upgrade self-update completion version help"
  local global_flags="--data-dir --state-dir --server --token --review-store --preview-store --trust-workspace-plugins --json --version -v --help -h"

  if [[ ${COMP_CWORD} -eq 1 ]]; then
    COMPREPLY=( $(compgen -W "${top_cmds} ${global_flags}" -- "${cur}") )
    return 0
  fi

  cmd="${COMP_WORDS[1]}"
  case "${cmd}" in
    plugins)
      COMPREPLY=( $(compgen -W "list trust" -- "${cur}") )
      ;;
    workspace)
      COMPREPLY=( $(compgen -W "list register show remove checkouts switch-checkout" -- "${cur}") )
      ;;
    delivery)
      COMPREPLY=( $(compgen -W "list create" -- "${cur}") )
      ;;
    staged)
      COMPREPLY=( $(compgen -W "list" -- "${cur}") )
      ;;
    schema)
      COMPREPLY=( $(compgen -W "list workspace.v1 workspace.v2 biome-theme.v1 palette-feedback.v1 plugin-manifest.v1 ui-chrome.v1 sprite-sheet.v1 audio-recipes.v1 portrait-rig.v1 vfx-preview.v1 trailer-manifest.v1 review-thread.v1" -- "${cur}") )
      ;;
    palette)
      COMPREPLY=( $(compgen -W "list show extract save audit export sample delete rename duplicate tag feedback-get feedback-set" -- "${cur}") )
      ;;
    ui)
      COMPREPLY=( $(compgen -W "list show sample save audit export delete rename duplicate tag" -- "${cur}") )
      ;;
    sprite)
      COMPREPLY=( $(compgen -W "list show sample import adjust mirror-row audit export pack delete rename duplicate tag process spritesheet double-bg-matte splice-row audit-layers audit-walk run-recipe" -- "${cur}") )
      ;;
    audio)
      COMPREPLY=( $(compgen -W "list show sample save audit export render delete rename duplicate tag" -- "${cur}") )
      ;;
    portrait)
      COMPREPLY=( $(compgen -W "list show sample save audit delete rename duplicate tag" -- "${cur}") )
      ;;
    vfx)
      COMPREPLY=( $(compgen -W "list show sample audit delete rename duplicate tag" -- "${cur}") )
      ;;
    trailer)
      COMPREPLY=( $(compgen -W "list show sample audit contact-sheet delete rename duplicate tag" -- "${cur}") )
      ;;
    review)
      COMPREPLY=( $(compgen -W "inbox list summary set batch annotate reply resolve sync export" -- "${cur}") )
      ;;
    job)
      COMPREPLY=( $(compgen -W "list get run cancel watch" -- "${cur}") )
      ;;
    ci)
      COMPREPLY=( $(compgen -W "--workspace --format --out --domains --fail-on-warnings --no-provenance --no-cross-domain --no-fail --json" -- "${cur}") )
      ;;
    build)
      COMPREPLY=( $(compgen -W "--workspace --dry-run --no-cache --target --plan --json" -- "${cur}") )
      ;;
    sbom)
      COMPREPLY=( $(compgen -W "export" -- "${cur}") )
      ;;
    budgets)
      COMPREPLY=( $(compgen -W "--workspace --no-fail --json" -- "${cur}") )
      ;;
    engine-kit)
      COMPREPLY=( $(compgen -W "list export" -- "${cur}") )
      ;;
    graph)
      COMPREPLY=( $(compgen -W "--workspace --format --json" -- "${cur}") )
      ;;
    gc)
      COMPREPLY=( $(compgen -W "--workspace --dry-run --execute --preview-store --json" -- "${cur}") )
      ;;
    tag)
      COMPREPLY=( $(compgen -W "list set" -- "${cur}") )
      ;;
    mcp)
      COMPREPLY=( $(compgen -W "install-config --profile --all-tools" -- "${cur}") )
      ;;
    daemon)
      COMPREPLY=( $(compgen -W "start stop status restart run logs install-service uninstall-service" -- "${cur}") )
      ;;
    update|upgrade|self-update)
      COMPREPLY=( $(compgen -W "check apply --check --version --channel --force --restart-daemon --json" -- "${cur}") )
      ;;
    completion)
      COMPREPLY=( $(compgen -W "bash zsh fish powershell" -- "${cur}") )
      ;;
    help)
      COMPREPLY=( $(compgen -W "${top_cmds}" -- "${cur}") )
      ;;
  esac
}
complete -F _gforge_completions gforge
`

const zshCompletionScript = `#compdef gforge

_gforge() {
  local -a top_commands
  top_commands=(
    'init:Initialize gforge.toml in a game workspace'
    'register:Register a workspace or worktree with the local daemon'
    'context:Emit compact AI-native workspace snapshot'
    'observe:List read-only observed repository assets'
    'stage:Stage candidate files into preview blob store'
    'staged:List staged preview batches'
    'schema:Print embedded canonical JSON Schemas'
    'doctor:Probe external game tools and discovered plugins'
    'plugins:List or trust external gforge-* plugins'
    'workspace:Manage registered local workspaces and checkouts'
    'delivery:Manage clickable Studio delivery links'
    'palette:Multi-biome OKLCH color pipeline'
    'ui:Procedural 9-slice UI chrome pipeline'
    'sprite:2D sprite and spritesheet pipeline'
    'audio:Procedural and sample audio pipeline'
    'portrait:Layered live portrait rig QA pipeline'
    'vfx:2D VFX craft preview QA pipeline'
    'trailer:Game trailer deliverable QA and contact-sheet pipeline'
    'review:Unified cross-domain asset review queue and threads'
    'job:Persistent async background job runner'
    'ci:Unified workspace asset CI runner (JSON/SARIF/JUnit/GitHub)'
    'graph:Cross-domain asset dependency graph and diagnostics'
    'gc:Prune unreferenced CAS preview blobs'
    'tag:Manage cross-domain asset tags and collections'
    'daemon:Manage local Studio daemon and OS user service'
    'studio:Ensure daemon is running and print clickable Studio URL'
    'mcp:Start built-in JSON-RPC 2.0 MCP server over stdio'
    'update:Check or apply verified GitHub Releases self-update'
    'upgrade:Alias for update'
    'self-update:Alias for update'
    'completion:Generate shell completion script'
    'version:Show build version'
    'help:Show help'
  )

  _arguments -C \
    '--data-dir[Override daemon data directory]:dir:_files -/' \
    '--state-dir[Override daemon state directory]:dir:_files -/' \
    '--server[Remote GForge Studio server URL]:url:' \
    '--token[Bearer token for remote GForge server]:token:' \
    '--review-store[Override review store URI]:uri:' \
    '--preview-store[Override preview blob store URI]:uri:' \
    '--trust-workspace-plugins[Opt in to workspace-local .gforge/plugins binaries]' \
    '--json[Output machine-readable JSON]' \
    '(-v --version)'{-v,--version}'[Show build version]' \
    '(-h --help)'{-h,--help}'[Show help]' \
    '1:command:->cmd' \
    '*::arg:->args'

  case "$state" in
    cmd)
      _describe 'command' top_commands
      ;;
    args)
      case "$line[1]" in
        plugins) _values 'subcommand' list trust ;;
        workspace) _values 'subcommand' list register show remove checkouts switch-checkout ;;
        delivery) _values 'subcommand' list create ;;
        staged) _values 'subcommand' list ;;
        palette) _values 'subcommand' list show extract save audit export sample delete rename duplicate tag feedback-get feedback-set ;;
        ui) _values 'subcommand' list show sample save audit export delete rename duplicate tag ;;
        sprite) _values 'subcommand' list show sample import adjust mirror-row audit delete rename duplicate tag process spritesheet double-bg-matte splice-row audit-layers audit-walk run-recipe ;;
        audio) _values 'subcommand' list show sample save audit export render delete rename duplicate tag ;;
        portrait) _values 'subcommand' list show sample save audit delete rename duplicate tag ;;
        vfx) _values 'subcommand' list show sample audit delete rename duplicate tag ;;
        trailer) _values 'subcommand' list show sample audit contact-sheet delete rename duplicate tag ;;
        review) _values 'subcommand' inbox list summary set batch annotate reply resolve sync export ;;
        job) _values 'subcommand' list get run cancel watch ;;
        tag) _values 'subcommand' list set ;;
        mcp) _values 'subcommand' install-config ;;
        daemon) _values 'subcommand' start stop status restart run logs install-service uninstall-service ;;
        update|upgrade|self-update) _values 'subcommand' check apply ;;
        completion) _values 'shell' bash zsh fish powershell ;;
      esac
      ;;
  esac
}

compdef _gforge gforge
`

const fishCompletionScript = `# fish completion for gforge
complete -c gforge -f
set -l top_cmds init register context observe stage staged schema doctor plugins workspace delivery palette ui sprite audio portrait vfx trailer review job ci graph gc tag daemon studio mcp update upgrade self-update completion version help

complete -c gforge -l data-dir -d "Override daemon data directory"
complete -c gforge -l state-dir -d "Override daemon state directory"
complete -c gforge -l server -d "Remote GForge server URL"
complete -c gforge -l token -d "Bearer token for remote server"
complete -c gforge -l review-store -d "Override review store URI"
complete -c gforge -l preview-store -d "Override preview blob store URI"
complete -c gforge -l trust-workspace-plugins -d "Opt in to workspace-local plugins"
complete -c gforge -l json -d "Output machine-readable JSON"

complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "$top_cmds"
complete -c gforge -n "__fish_seen_subcommand_from plugins" -a "list trust"
complete -c gforge -n "__fish_seen_subcommand_from workspace" -a "list register show remove checkouts switch-checkout"
complete -c gforge -n "__fish_seen_subcommand_from delivery" -a "list create"
complete -c gforge -n "__fish_seen_subcommand_from staged" -a "list"
complete -c gforge -n "__fish_seen_subcommand_from palette" -a "list show extract save audit export sample delete rename duplicate tag feedback-get feedback-set"
complete -c gforge -n "__fish_seen_subcommand_from ui" -a "list show sample save audit export delete rename duplicate tag"
complete -c gforge -n "__fish_seen_subcommand_from sprite" -a "list show sample import adjust mirror-row audit delete rename duplicate tag process spritesheet double-bg-matte splice-row audit-layers audit-walk run-recipe"
complete -c gforge -n "__fish_seen_subcommand_from audio" -a "list show sample save audit export render delete rename duplicate tag"
complete -c gforge -n "__fish_seen_subcommand_from portrait" -a "list show sample save audit delete rename duplicate tag"
complete -c gforge -n "__fish_seen_subcommand_from vfx" -a "list show sample audit delete rename duplicate tag"
complete -c gforge -n "__fish_seen_subcommand_from trailer" -a "list show sample audit contact-sheet delete rename duplicate tag"
complete -c gforge -n "__fish_seen_subcommand_from review" -a "inbox list summary set batch annotate reply resolve sync export"
complete -c gforge -n "__fish_seen_subcommand_from job" -a "list get run cancel watch"
complete -c gforge -n "__fish_seen_subcommand_from tag" -a "list set"
complete -c gforge -n "__fish_seen_subcommand_from mcp" -a "install-config"
complete -c gforge -n "__fish_seen_subcommand_from daemon" -a "start stop status restart run logs install-service uninstall-service"
complete -c gforge -n "__fish_seen_subcommand_from update upgrade self-update" -a "check apply"
complete -c gforge -n "__fish_seen_subcommand_from completion" -a "bash zsh fish powershell"
`

const powershellCompletionScript = `# PowerShell completion for gforge
Register-ArgumentCompleter -Native -CommandName gforge -ScriptBlock {
    param($wordToComplete, $commandAst, $cursorPosition)
    $tokens = $commandAst.CommandElements | ForEach-Object { $_.Extent.Text }
    $topCmds = @('init','register','context','observe','stage','staged','schema','doctor','plugins','workspace','delivery','palette','ui','sprite','audio','portrait','vfx','trailer','review','job','ci','graph','gc','tag','daemon','studio','mcp','update','upgrade','self-update','completion','version','help','--data-dir','--state-dir','--server','--token','--review-store','--preview-store','--trust-workspace-plugins','--json')
    if ($tokens.Count -le 2) {
        $topCmds | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
            [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
        }
        return
    }
    $subMap = @{
        'plugins'     = @('list','trust')
        'workspace'   = @('list','register','show','remove','checkouts','switch-checkout')
        'delivery'    = @('list','create')
        'staged'      = @('list')
        'palette'     = @('list','show','extract','save','audit','export','sample','delete','rename','duplicate','tag','feedback-get','feedback-set')
        'ui'          = @('list','show','sample','save','audit','export','delete','rename','duplicate','tag')
        'sprite'      = @('list','show','sample','import','adjust','mirror-row','audit','delete','rename','duplicate','tag','process','spritesheet','double-bg-matte','splice-row','audit-layers','audit-walk','run-recipe')
        'audio'       = @('list','show','sample','save','audit','export','render','delete','rename','duplicate','tag')
        'portrait'    = @('list','show','sample','save','audit','delete','rename','duplicate','tag')
        'vfx'         = @('list','show','sample','audit','delete','rename','duplicate','tag')
        'trailer'     = @('list','show','sample','audit','contact-sheet','delete','rename','duplicate','tag')
        'review'      = @('inbox','list','summary','set','batch','annotate','reply','resolve','sync','export')
        'job'         = @('list','get','run','cancel','watch')
        'tag'         = @('list','set')
        'mcp'         = @('install-config')
        'daemon'      = @('start','stop','status','restart','run','logs','install-service','uninstall-service')
        'update'      = @('check','apply','--check','--version','--channel','--force','--json')
        'upgrade'     = @('check','apply','--check','--version','--channel','--force','--json')
        'self-update' = @('check','apply','--check','--version','--channel','--force','--json')
        'completion'  = @('bash','zsh','fish','powershell')
    }
    $cmd = $tokens[1]
    if ($subMap.ContainsKey($cmd)) {
        $subMap[$cmd] | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
            [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
        }
    }
}
`
