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
    packDropDesc: 'Select a review pack archive to populate the file path below.',
    packDropSelected: 'Selected archive: {name} ({kb} KB)',
    spriteDropLabel: 'Drop PNG sprite here or click to browse',
    spriteDropDesc: 'Supports PNG files (.png) or clipboard paste.',
    spriteDropBlackLabel: 'Black matte PNG',
    spriteDropWhiteLabel: 'White matte PNG',

    audioScrubAria: 'Scrub waveform timeline for {file}',
    audioLoopRegion: 'Loop region active',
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

    spriteBoxHitbox: 'Hitbox',
    spriteBoxHurtbox: 'Hurtbox',
    spriteBoxCollider: 'Collider',

    galleryWindowedCount: 'Windowed {shown} / {total}',
  },
} as const

type DeepStringify<T> = {
  readonly [K in keyof T]: T[K] extends string ? string : DeepStringify<T[K]>
}

export type Wave3LocaleMessages = DeepStringify<typeof wave3En>
