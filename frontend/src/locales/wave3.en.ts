export const wave3En = {
  wave3: {
    budgetsTitle: 'Runtime Budgets (BUD001–BUD004)',
    budgetsPassed: 'Within Budget',
    budgetsFailed: '{count} Over Budget',
    budgetsVramLabel: 'Estimated VRAM',
    budgetsAudioLabel: 'Audio Bank',
    budgetsTextures: '{count} textures',
    budgetsAudioFiles: '{count} audio files',
    budgetsEmpty: 'No runtime budget report available yet.',
    budgetsRefresh: 'Refresh',

    buildTitle: 'Build Pipeline DAG',
    buildStepsCount: '{count} steps',
    buildCacheHitRate: '{pct}% cached',
    buildRun: 'Run Build',
    buildRunning: 'Building...',
    buildNoSteps: 'No build pipeline steps configured in this workspace.',
    buildCachedBadge: 'Cached',
    buildPendingBadge: 'Pending',
    buildLastRunPassed: 'Build Passed',
    buildLastRunFailed: 'Build Failed',
    buildSummary: '{steps} steps · {hits} cached · {executed} ran · {ms} ms',
    buildSuccessToast: 'Workspace build completed ({executed} executed, {hits} cached)',
    buildFailedToast: 'Workspace build finished with failures',

    sbomTitle: 'SBOM & License Provenance',
    sbomAssets: 'Tracked Assets',
    sbomLicensed: 'Licensed',
    sbomUnlicensed: 'Unlicensed',
    sbomAiDisclosed: 'AI Disclosed',
    sbomMissingAi: '{count} missing AI disclosure',
    sbomExportCycloneDx: 'Export CycloneDX',
    sbomExportSpdx: 'Export SPDX',
    sbomExporting: 'Exporting...',
    sbomExportedToast: 'Exported {format} SBOM ({count} assets)',
    sbomEmpty: 'No SBOM provenance summary available yet.',

    rawJsonButton: 'Raw JSON',
    rawJsonTitle: 'Raw JSON Spec Editor',
    rawJsonDesc: 'Edit the live spec JSON directly with instant syntax diagnostics.',
    rawJsonAriaLabel: 'Raw JSON spec source',
    rawJsonFormat: 'Format JSON',
    rawJsonApply: 'Apply to Draft',
    rawJsonAppliedToast: 'Applied JSON changes to draft',
    rawJsonInvalidObject: 'Spec root must be a valid JSON object.',

    packDropLabel: 'Drop .gforge-pack.zip here or click to browse',
    packDropDesc: 'Upload a review pack archive directly, or enter a server file path below.',
    packDropSelected: 'Ready to upload: {name} ({kb} KB)',
    packDropClear: 'Use server path instead',
    spriteDropLabel: 'Drop PNG sprite here or click to browse',
    spriteDropDesc: 'Supports PNG files (.png) or clipboard paste.',
    spriteDropBlackLabel: 'Black matte PNG',
    spriteDropWhiteLabel: 'White matte PNG',

    audioScrubAria: 'Scrub waveform timeline for {file}',
    audioLoopRegion: 'Loop region active',
    audioSampleLayerNotice: 'Sample layer "{path}" could not be loaded in browser preview.',
    audioExportFormatLabel: 'Output Format',
    audioExportFormatWav: 'WAV (Uncompressed)',
    audioExportFormatOgg: 'OGG (Compressed)',
    audioExportFormatBoth: 'WAV + OGG',
    audioOggCodecLabel: 'OGG Codec',
    audioOggVorbis: 'Vorbis (.ogg)',
    audioOggOpus: 'Opus (.ogg)',

    trailerScrubAria: 'Scrub trailer timeline',
    trailerAnnotationPins: 'Annotation Timecode Pins',
    trailerNoTimecodePins:
      'Add an annotation with a timecode range to pin markers on the timeline.',
    trailerPinJump: 'Jump to {time}s',
    trailerPinAtCurrent: 'Pin at {time}s',
    trailerPinPlaceholder: 'Note for {time}s…',
    trailerPinSubmit: 'Add Pin',

    portraitShowBg: 'Background',
    portraitBackdropAria: 'Portrait canvas backdrop',

    paletteDropScreenshot: 'Drop reference screenshot here or click to browse',
    paletteDropScreenshotDesc: 'Supports PNG, JPEG, or WebP images.',

    spriteBoxHitbox: 'Hitbox',
    spriteBoxHurtbox: 'Hurtbox',
    spriteBoxCollider: 'Collider',

    galleryWindowedCount: 'Windowed {shown} / {total}',

    statusOk: 'OK',
    statusLoop: 'LOOP',
    diffIdenticalSummary: 'Snapshot matches the current specification — no differences.',
    jobStatusLabels: {
      queued: 'Queued',
      running: 'Running',
      succeeded: 'Succeeded',
      failed: 'Failed',
      cancelled: 'Cancelled',
    },
    backendErrors: {
      'error.not_found': 'Requested resource was not found.',
      'error.invalid_input': 'Invalid request parameters.',
      'error.path_escape': 'Path escapes the allowed workspace boundary.',
      'error.schema_invalid': 'Specification failed schema validation.',
      'gate.pal001': 'PAL001: Foreground-to-background contrast is below threshold.',
      'gate.pal002': 'PAL002: Ramp lightness steps are non-monotonic.',
      'gate.pal003': 'PAL003: Color-vision deficiency (CVD) pair separation is too low.',
      'gate.pal004': 'PAL004: Palette anchor falls outside the target sRGB gamut.',
    },
  },
} as const

type DeepStringify<T> = {
  readonly [K in keyof T]: T[K] extends string ? string : DeepStringify<T[K]>
}

export type Wave3LocaleMessages = DeepStringify<typeof wave3En>
