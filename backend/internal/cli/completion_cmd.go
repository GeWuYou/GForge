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

  local top_cmds="init doctor plugins workspace delivery palette ui sprite audio portrait vfx trailer review daemon studio mcp update upgrade self-update completion version help"

  if [[ ${COMP_CWORD} -eq 1 ]]; then
    COMPREPLY=( $(compgen -W "${top_cmds} --data-dir --state-dir --json --version -v --help -h" -- "${cur}") )
    return 0
  fi

  cmd="${COMP_WORDS[1]}"
  case "${cmd}" in
    plugins)
      COMPREPLY=( $(compgen -W "list" -- "${cur}") )
      ;;
    workspace)
      COMPREPLY=( $(compgen -W "list register show remove" -- "${cur}") )
      ;;
    delivery)
      COMPREPLY=( $(compgen -W "list create" -- "${cur}") )
      ;;
    palette)
      COMPREPLY=( $(compgen -W "list show extract save audit export sample feedback-get feedback-set" -- "${cur}") )
      ;;
    ui)
      COMPREPLY=( $(compgen -W "list show sample save audit export" -- "${cur}") )
      ;;
    sprite)
      COMPREPLY=( $(compgen -W "list show sample import adjust mirror-row audit process spritesheet double-bg-matte splice-row audit-layers audit-walk run-recipe" -- "${cur}") )
      ;;
    audio)
      COMPREPLY=( $(compgen -W "list show sample save audit export render" -- "${cur}") )
      ;;
    portrait)
      COMPREPLY=( $(compgen -W "list show sample save audit" -- "${cur}") )
      ;;
    vfx)
      COMPREPLY=( $(compgen -W "list show sample audit" -- "${cur}") )
      ;;
    trailer)
      COMPREPLY=( $(compgen -W "list show sample audit contact-sheet" -- "${cur}") )
      ;;
    mcp)
      COMPREPLY=( $(compgen -W "install-config" -- "${cur}") )
      ;;
    review)
      COMPREPLY=( $(compgen -W "list set" -- "${cur}") )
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
    'doctor:Probe external game tools and discovered plugins'
    'plugins:List discovered external gforge-* plugins'
    'workspace:Manage registered local workspaces'
    'delivery:Manage clickable Studio delivery links'
    'palette:Multi-biome OKLCH color pipeline'
    'ui:Procedural 9-slice UI chrome pipeline'
    'sprite:2D sprite and spritesheet pipeline'
    'audio:Procedural and sample audio pipeline'
    'portrait:Layered live portrait rig QA pipeline'
    'vfx:2D VFX craft preview QA pipeline'
    'trailer:Game trailer deliverable QA and contact-sheet pipeline'
    'review:Unified cross-domain asset review queue'
    'daemon:Manage local Studio daemon and systemd service'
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
        plugins) _values 'subcommand' list ;;
        workspace) _values 'subcommand' list register show remove ;;
        delivery) _values 'subcommand' list create ;;
        palette) _values 'subcommand' list show extract save audit export sample feedback-get feedback-set ;;
        ui) _values 'subcommand' list show sample save audit export ;;
        sprite) _values 'subcommand' list show sample import adjust mirror-row audit process spritesheet double-bg-matte splice-row audit-layers audit-walk run-recipe ;;
        audio) _values 'subcommand' list show sample save audit export render ;;
        portrait) _values 'subcommand' list show sample save audit ;;
        vfx) _values 'subcommand' list show sample audit ;;
        trailer) _values 'subcommand' list show sample audit contact-sheet ;;
        mcp) _values 'subcommand' install-config ;;
        review) _values 'subcommand' list set ;;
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
set -l top_cmds init doctor plugins workspace delivery palette ui sprite audio portrait vfx trailer review daemon studio mcp update upgrade self-update completion version help

complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "init" -d "Initialize workspace"
complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "doctor" -d "Probe external tools"
complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "plugins" -d "List plugins"
complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "workspace" -d "Manage workspaces"
complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "delivery" -d "Manage deliveries"
complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "palette" -d "Multi-biome palette pipeline"
complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "ui" -d "9-slice UI chrome pipeline"
complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "sprite" -d "Sprite & spritesheet pipeline"
complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "audio" -d "Audio synthesis & QA pipeline"
complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "portrait" -d "Live portrait rig QA pipeline"
complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "vfx" -d "VFX craft preview QA pipeline"
complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "trailer" -d "Trailer QA & contact-sheet pipeline"
complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "review" -d "Cross-domain review queue"
complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "daemon" -d "Manage local Studio daemon"
complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "studio" -d "Open Studio URL"
complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "mcp" -d "Start stdio MCP server"
complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "update upgrade self-update" -d "Check or apply verified self-update"
complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "completion" -d "Generate shell completion"
complete -c gforge -n "not __fish_seen_subcommand_from $top_cmds" -a "version" -d "Show build version"

complete -c gforge -n "__fish_seen_subcommand_from plugins" -a "list"
complete -c gforge -n "__fish_seen_subcommand_from workspace" -a "list register show remove"
complete -c gforge -n "__fish_seen_subcommand_from delivery" -a "list create"
complete -c gforge -n "__fish_seen_subcommand_from palette" -a "list show extract save audit export sample feedback-get feedback-set"
complete -c gforge -n "__fish_seen_subcommand_from ui" -a "list show sample save audit export"
complete -c gforge -n "__fish_seen_subcommand_from sprite" -a "list show sample import adjust mirror-row audit process spritesheet double-bg-matte splice-row audit-layers audit-walk run-recipe"
complete -c gforge -n "__fish_seen_subcommand_from audio" -a "list show sample save audit export render"
complete -c gforge -n "__fish_seen_subcommand_from portrait" -a "list show sample save audit"
complete -c gforge -n "__fish_seen_subcommand_from vfx" -a "list show sample audit"
complete -c gforge -n "__fish_seen_subcommand_from trailer" -a "list show sample audit contact-sheet"
complete -c gforge -n "__fish_seen_subcommand_from mcp" -a "install-config"
complete -c gforge -n "__fish_seen_subcommand_from review" -a "list set"
complete -c gforge -n "__fish_seen_subcommand_from daemon" -a "start stop status restart run logs install-service uninstall-service"
complete -c gforge -n "__fish_seen_subcommand_from update upgrade self-update" -a "check apply"
complete -c gforge -n "__fish_seen_subcommand_from completion" -a "bash zsh fish powershell"
`

const powershellCompletionScript = `# PowerShell completion for gforge
Register-ArgumentCompleter -Native -CommandName gforge -ScriptBlock {
    param($wordToComplete, $commandAst, $cursorPosition)
    $tokens = $commandAst.CommandElements | ForEach-Object { $_.Extent.Text }
    $topCmds = @('init','doctor','plugins','workspace','delivery','palette','ui','sprite','audio','portrait','vfx','trailer','review','daemon','studio','mcp','update','upgrade','self-update','completion','version','help')
    if ($tokens.Count -le 2) {
        $topCmds | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
            [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
        }
        return
    }
    $subMap = @{
        'plugins'     = @('list')
        'workspace'   = @('list','register','show','remove')
        'delivery'    = @('list','create')
        'palette'     = @('list','show','extract','save','audit','export','sample','feedback-get','feedback-set')
        'ui'          = @('list','show','sample','save','audit','export')
        'sprite'      = @('list','show','sample','import','adjust','mirror-row','audit','process','spritesheet','double-bg-matte','splice-row','audit-layers','audit-walk','run-recipe')
        'audio'       = @('list','show','sample','save','audit','export','render')
        'portrait'    = @('list','show','sample','save','audit')
        'vfx'         = @('list','show','sample','audit')
        'trailer'     = @('list','show','sample','audit','contact-sheet')
        'mcp'         = @('install-config')
        'review'      = @('list','set')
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
