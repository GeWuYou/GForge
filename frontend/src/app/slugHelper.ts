/**
 * Generates a deterministic, collision-free resource slug (e.g. `audio-1`, `audio-2`)
 * without relying on wall-clock timestamps or Math.random.
 */
export function nextSequentialId(prefix: string, existingIds: Iterable<string>): string {
  const taken = new Set<string>()
  for (const id of existingIds) {
    if (id) taken.add(id)
  }
  let n = 1
  while (taken.has(`${prefix}-${n}`)) {
    n += 1
  }
  return `${prefix}-${n}`
}
