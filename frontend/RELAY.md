# Relay-style Mission Control preview

Owner-approved visual adoption, independent of the accepted pre-adoption
candidate. Carbon/standard is the first-use default. Phosphor, Ember,
Ultraviolet and Glacier share the same shell, theme picker and settings.
Parchment and Porcelain are the two optional approved light presets. A validated custom dark or light pair is optional. Mode is derived from the selected surface; only the display preferences persist.

- Signal Press overview: the first actual supplied attention observation,
  a clear inbox action, bounded summaries and static accent motif. The
  overview does not infer readiness or fabricate an event.
- Night Relay workspace: project chooser beside provenance and selected
  evidence inspector; phone chooser is two columns, inspector beneath.
- Carbon Copy evidence: semantic paginated table, distinct reported and
  exact-head status, and record buttons opening the workspace inspector.
- Appearance settings persist only a versioned preset, surface, accent
  and compact boolean. Custom colors require dark luminance <0.075 or light luminance ≥0.65, and linearized sRGB accent contrast at least 4.5:1. Reset confirms Carbon and
  standard rows without changing session filters. Existing layout visibility
  stores only known panel IDs. Names, searches and selections remain
  transient; the privacy invalidation behavior is unchanged.

Inter (body), Space Grotesk (headings) and JetBrains Mono (metadata) are
unmodified licensed Latin variable WOFF2 assets, self-hosted with the
complete corresponding SIL Open Font License 1.1 notices. The staged
production artifact includes the three notices; exact font hashes are
checked before embedding. No remote font request, Ghost runtime, new package
dependency, or private handoff/demo content is included.

The PWA retains its scoped manifest and data-free offline worker. Only the
explicit known font artifacts are added to the staged asset allowlist;
same-origin font CSP is explicit and API caching is unchanged. The root
installed dashboard and PWA are untouched. Hosted CI checks source, production
asset budgets (including a 160 KiB font budget), and embedded handlers.

## Seven-palette browser checklist

This checklist is pending real-browser acceptance. It applies to the isolated
React preview, not the installed Go dashboard. Use the preview's labeled demo
mode and its `fixtures/synthetic-view.json` and `fixtures/synthetic-extras.json`
only; do not load live project data. The repeatable viewports are 1440×900
desktop and 390×844 mobile.

For each row, select the preset from the header chooser and Settings, then
check the selected state, contrast, focus, reload persistence, and both
viewports. Record each cell only after observing it in a browser.

| Preset | Surface / accent | Desktop | Mobile |
|---|---|---|---|
| Carbon (dark) | `#201f21` / `#ffd05b` | [ ] | [ ] |
| Phosphor (dark) | `#151a17` / `#c0f583` | [ ] | [ ] |
| Ember (dark) | `#211918` / `#ff997c` | [ ] | [ ] |
| Ultraviolet (dark) | `#201c2a` / `#cbb2ff` | [ ] | [ ] |
| Glacier (dark) | `#152027` / `#85d9f7` | [ ] | [ ] |
| Parchment (light) | `#fffbef` / `#794600` | [ ] | [ ] |
| Porcelain (light) | `#f5faff` / `#195794` | [ ] | [ ] |

### Checks to repeat for every preset

- The header control and Settings picker report the same preset; the active
  option exposes `aria-pressed`, and selecting a preset updates the preview
  without changing the selected project or evidence.
- Surface, canvas, primary text, secondary text, accent buttons, chips and
  focus indicators remain distinguishable. Status meaning is also written as
  text and does not depend on color alone.
- At 1440×900, navigation and the main content remain aligned with no page
  overflow. At 390×844, the palette uses the three-column layout, navigation
  remains reachable, and controls and text do not clip or overlap.
- Keyboard users can open and close the appearance dialog, move through all
  seven named presets, identify the selected option, and return focus to the
  opener. Screen-reader names and status announcements remain useful.
- Reloading preserves the approved appearance, compact-row setting and
  allowlisted panel visibility; project and evidence selections remain
  transient. Custom-color validation rejects a medium-luminance surface and
  an accent below 4.5:1; the focus ring remains visible against both the card
  and canvas.
- With reduced motion enabled, no decorative reveal animates. With storage
  unavailable, the selected appearance still applies for the current session
  and the status explains that it was not persisted.

Static Node tests check the seven token combinations, text and focus contrast,
selected-state markup, focus styling and the mobile grid. Existing hosted
`React preview checks` runs those tests and builds/uploads a static artifact;
it does not launch a browser or publish a live preview. Browser observations
remain pending a future exclusive slot. The earlier pre-adoption acceptance
does not qualify these palettes.
