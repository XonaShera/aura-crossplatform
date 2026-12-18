# Gio shader / backdrop spike (v0.10.3)

## What the public API provides

- `gioui.org v0.10.3` exposes `op/paint` with solid colors, linear gradients and
  `ImageOp` (textures). `clip` provides rectangles, rounded rectangles, ellipses
  and arbitrary vector paths (including stroke outlines).
- Custom per-pixel shaders are **not** part of the public render API. The
  `gioui.org/shader` module is only the shader-language compiler used internally
  by Gio's GPU backends; `gioui.org/gpu` is intentionally documented as "not
  useful except for integrating with external window implementations" and has
  no public hook to inject a fragment shader into an `app.Window` frame.
- Real backdrop blur/refraction inside a Gio frame is therefore not available
  through stable public packages.

## Decision (variant B from the plan)

1. **Time-of-day glow field**: a compact 3×3 mesh (64×32 RGBA, 48 frames over an
   18 s loop) is precomputed from the local clock hue with Gio's linear-light
   alpha, drawn in the top 420 dp of the window. A 16 dp cutting-mat grid fades
   down the page over it. This mirrors the Mac background (`GlowField` +
   `MacFadingGrid`) while staying portable.
2. **Artwork pages**: album/playlist detail pages extract the cover's dominant
   tone and wash a two-stop tint gradient down 640 dp over the canvas. Now
   Playing downsamples the current cover to 14×14 and upscales it with Gio's
   linear filter as a blurred backdrop under a dark gradient.
3. **Liquid glass**: panels, cards, popovers and inputs are native vector ops —
   translucent rounded fills, vertical sheens, 1 px highlights and soft
   multi-layer shadows. Because Gio blends in linear light, perceptual white /
   accent opacities are converted with `whiteA` / `accentOpacity` so they read
   as dark macOS materials rather than over-bright grey.
4. **Vector UI / icons**: all controls (buttons, sliders, switches, scrollbars,
   lyrics, rating stars) are native Gio widgets/text with embedded PNG icon
   assets tinted to the active accent.
