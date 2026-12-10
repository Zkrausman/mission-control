# Mission Control identity

The owner-approved modern radar/compass artwork uses a transparent,
wide source frame. Both dashboards share a [512px normal
PNG](../internal/dashboard/static/icons/icon-512.png), 192px normal PNG,
180px Apple touch icon and multi-resolution ICO (16, 32 and 48px).
All use proportional full-frame resampling centered on a transparent
square canvas; no crop, distortion, tracing, recoloring or PWA maskable
variant. Native icons and generic offline screens retain the original
gold artwork. The decorative live header marks use the same image's
alpha silhouette, with the active theme accent as their fill, retaining
the established larger desktop/phone sizes.

Optional local reproduction (Pillow, not a runtime or Go dependency),
with the original RGB/RGBA artwork explicitly supplied by the owner:

```sh
python3 scripts/generate-mission-icon.py /path/to/approved-logo.png
```

The generator verifies all decoded RGBA output pixels against their
direct proportional resize and transparent letterboxing. The original
reference is retained locally, not committed. Existing installed
launcher icons may require an app/browser refresh or reinstall;
physical handset behavior requires device acceptance.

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
