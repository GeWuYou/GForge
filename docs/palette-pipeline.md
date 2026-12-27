# Palette Pipeline & Color Science

GForge separates game color design into a **Neuro-Symbolic** pipeline:

1. **Perceptual Color Space**: All math operates in Björn Ottosson's OKLab/OKLCH space with chroma-preserving binary-search sRGB gamut mapping.
2. **Deterministic Extraction**: Reference screenshots (PNG/JPEG/WebP) are deterministically downsampled and clustered with fixed-seed K-Means++ in OKLab to compute area ratios, luminance quantiles (`P10`/`P50`/`P90`), and candidate semantic anchors.
3. **Hue-Shifted Material Ramps**: Every anchor synthesizes 3/5/7/9 stops where darker stops shift toward cool blue-violet (`255°`) and lighter stops shift toward warm ivory (`85°`) with smooth highlight chroma roll-off.
4. **Quantitative Gates (`PAL001–PAL004`)**:
   - `PAL001`: Figure-ground lightness (`|ΔL|`) and OKLab separation between interactive/hazard anchors and ground/foliage.
   - `PAL002`: UI contrast verified via both APCA-W3 (`Lc`) and WCAG 2.1 ratio (`uiText` on `uiSurface`).
   - `PAL003`: Brettel 1997 / Viénot 1999 simulation across Deuteranopia, Protanopia, and Tritanopia ensuring critical role pairs remain distinguishable.
   - `PAL004`: Background surface chroma and area-budget ceilings protecting visual hierarchy.
5. **Deterministic Compilers**: Export byte-stable 3D LUT strips (`32×32×32` Godot 4 `WorldEnvironment` compatible), 2D Palette Ramp PNGs, Godot `.tres` resources, Aseprite `.gpl` palettes, GFramework YAML configs, and SHA-256 provenance (`SOURCE.md`).
