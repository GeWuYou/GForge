import type { SubmitJobRequest } from '@/api/client'

export type JobKind = SubmitJobRequest['kind']

export type JobFieldDef =
  | {
      key: string
      type: 'text'
      labelKey: string
      placeholder?: string
    }
  | {
      key: string
      type: 'number'
      labelKey: string
      min?: number
      max?: number
      step?: number
      defaultValue: number
    }
  | {
      key: string
      type: 'select'
      labelKey: string
      options: readonly { value: string; label: string }[]
      defaultValue: string
    }
  | {
      key: string
      type: 'boolean'
      labelKey: string
      defaultValue: boolean
    }

export const JOB_FIELD_SCHEMAS: Record<JobKind, readonly JobFieldDef[]> = {
  audio_render: [
    {
      key: 'format',
      type: 'select',
      labelKey: 'format',
      defaultValue: 'wav',
      options: [
        { value: 'wav', label: 'WAV' },
        { value: 'ogg', label: 'OGG' },
        { value: 'both', label: 'WAV + OGG' },
      ],
    },
    {
      key: 'codec',
      type: 'select',
      labelKey: 'codec',
      defaultValue: 'vorbis',
      options: [
        { value: 'vorbis', label: 'Vorbis' },
        { value: 'opus', label: 'Opus' },
      ],
    },
    { key: 'dryRun', type: 'boolean', labelKey: 'dryRun', defaultValue: false },
  ],
  ui_bake: [
    {
      key: 'target',
      type: 'select',
      labelKey: 'target',
      defaultValue: 'godot4',
      options: [
        { value: 'godot4', label: 'Godot 4' },
        { value: 'unity', label: 'Unity' },
        { value: 'css', label: 'CSS' },
      ],
    },
    {
      key: 'supersample',
      type: 'number',
      labelKey: 'supersample',
      min: 1,
      max: 4,
      step: 1,
      defaultValue: 4,
    },
    { key: 'compress', type: 'boolean', labelKey: 'compress', defaultValue: true },
  ],
  godot_headless: [
    { key: 'scene', type: 'text', labelKey: 'scene', placeholder: 'res://scenes/capture.tscn' },
    { key: 'script', type: 'text', labelKey: 'script', placeholder: 'res://tools/bake.gd' },
    { key: 'args', type: 'text', labelKey: 'args', placeholder: '--quit-after 60' },
    { key: 'headless', type: 'boolean', labelKey: 'headless', defaultValue: true },
  ],
  blender_render: [
    { key: 'blendFile', type: 'text', labelKey: 'blendFile', placeholder: 'art/hero.blend' },
    { key: 'outputPath', type: 'text', labelKey: 'outputPath', placeholder: 'out/render_####.png' },
    {
      key: 'frame',
      type: 'number',
      labelKey: 'frame',
      min: 1,
      max: 9999,
      step: 1,
      defaultValue: 1,
    },
    {
      key: 'engine',
      type: 'select',
      labelKey: 'engine',
      defaultValue: 'EEVEE',
      options: [
        { value: 'EEVEE', label: 'EEVEE' },
        { value: 'CYCLES', label: 'CYCLES' },
        { value: 'WORKBENCH', label: 'WORKBENCH' },
      ],
    },
  ],
  aseprite_export: [
    { key: 'inputPath', type: 'text', labelKey: 'inputPath', placeholder: 'sprites/hero.aseprite' },
    { key: 'sheetPath', type: 'text', labelKey: 'sheetPath', placeholder: 'out/hero_sheet.png' },
    { key: 'scale', type: 'number', labelKey: 'scale', min: 1, max: 8, step: 1, defaultValue: 1 },
    { key: 'splitLayers', type: 'boolean', labelKey: 'splitLayers', defaultValue: false },
  ],
  plugin_exec: [
    { key: 'plugin', type: 'text', labelKey: 'plugin', placeholder: 'gforge-audio' },
    { key: 'command', type: 'text', labelKey: 'command', placeholder: 'normalize' },
    { key: 'args', type: 'text', labelKey: 'args', placeholder: '--lufs -14' },
  ],
  trailer_probe: [
    { key: 'videoPath', type: 'text', labelKey: 'videoPath', placeholder: 'trailers/master.mp4' },
    { key: 'checkLoudness', type: 'boolean', labelKey: 'checkLoudness', defaultValue: true },
  ],
  trailer_contact_sheet: [
    { key: 'videoPath', type: 'text', labelKey: 'videoPath', placeholder: 'trailers/master.mp4' },
    {
      key: 'columns',
      type: 'number',
      labelKey: 'columns',
      min: 2,
      max: 8,
      step: 1,
      defaultValue: 4,
    },
    { key: 'rows', type: 'number', labelKey: 'rows', min: 1, max: 8, step: 1, defaultValue: 3 },
  ],
  resvg_rasterize: [
    { key: 'svgPath', type: 'text', labelKey: 'svgPath', placeholder: 'ui/icon.svg' },
    { key: 'outPath', type: 'text', labelKey: 'outPath', placeholder: 'out/icon.png' },
    {
      key: 'width',
      type: 'number',
      labelKey: 'width',
      min: 16,
      max: 4096,
      step: 16,
      defaultValue: 256,
    },
    {
      key: 'height',
      type: 'number',
      labelKey: 'height',
      min: 16,
      max: 4096,
      step: 16,
      defaultValue: 256,
    },
  ],
}

export function buildDefaultFieldValues(kind: JobKind): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  for (const field of JOB_FIELD_SCHEMAS[kind]) {
    if (field.type === 'text') out[field.key] = ''
    else out[field.key] = field.defaultValue
  }
  return out
}

export function serializeJobFields(
  kind: JobKind,
  values: Record<string, unknown>,
): Record<string, unknown> | undefined {
  const out: Record<string, unknown> = {}
  for (const field of JOB_FIELD_SCHEMAS[kind]) {
    const raw = values[field.key]
    if (field.type === 'text') {
      if (typeof raw === 'string' && raw.trim()) out[field.key] = raw.trim()
    } else if (raw !== undefined) {
      out[field.key] = raw
    }
  }
  return Object.keys(out).length > 0 ? out : undefined
}
