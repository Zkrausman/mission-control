# Mission Control identity

The original **mission-signal** mark forms an angular M from two mission
gates connected by an inward vector. A single light diamond represents a
returned signal. Relay Carbon's gold accent on an opaque dark tile gives
the mark a clear silhouette at favicon sizes and on both dark and light
surfaces. No third-party artwork is used.

The [SVG master](../internal/dashboard/static/icons/mission-control.svg)
is the shared vector identity. The root and scoped React PWA each use
the same generated SVG, 192/512 normal PNGs, 192/512 opaque maskable
PNGs and 180px Apple touch icon. The multi-resolution ICO has 16, 32 and
48px entries. The normal tile has transparent rounded corners, while
the maskable/Apple variants are full-bleed and keep their foreground
inside the central 80% safe circle. Header marks are the same SVG and
decorative beside the product's accessible text name.

Optional local reproduction (Pillow, not a runtime or Go dependency):

```sh
python3 scripts/generate-mission-icon.py
```

Both manifests retain their distinct existing IDs, start URLs and scopes.
The offline cache revision changes only to replace the generic icon;
the allowlisted cache remains data-free. No private input, network
integration, listener/authority, root cutover or deployment change.

## Section navigation

The Relay React dashboard stays a continuous document. The active rail
or horizontal phone-nav destination is determined from visible section
positions at a reading line below the measured sticky header; at the
document bottom the last visible section is active. User scrolling,
resizing, expanded histories, layout changes and hidden panels are
handled without remounting the private view or changing filter state.
Explicit clicks/keyboard shortcuts and known hash deep links reveal the
requested panel, move focus to its heading and scroll without animation.
Passive scrolling updates only known generic section fragments and
never creates additional history entries. The skip link remains separate.

Focused unit/asset tests and hosted CI qualify source behavior and static
serving. Actual browser scrolling, mobile navigation, focus and the
installed icon still require an authorized exclusive acceptance slot for
the new production candidate; the previous live binary is unchanged.
