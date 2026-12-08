# M4 local acceptance evidence

All records in the demonstration and larger test snapshot were synthetic. The
browser was headless Chrome, operating only against the local loopback server.

- Desktop (1440 × 1100) and narrow mobile (390 × 1100) rendered successfully; inspected screenshots.
- Browser acceptance: explicit synthetic label, matrix rows, attention count, project drilldown, historical passing result shown as current-head unknown, status filtering, history expansion, keyboard skip link, mobile page overflow containment, and scrollable record tables.
- Refresh failure: invalid replacement retained the previous snapshot and marked it stale. Restoring valid data and refreshing recovered the view.
- Reduced-motion preference was emulated for the refresh/recovery and maximum-sized fixture tests. The bundled Anime.js API was present.
- Standard-library Go race tests, build and vet, snapshot validation, and JavaScript syntax checking passed.

Single-machine timings (not performance guarantees):

| Measurement | Result |
|---|---:|
| Go revision interpretation, 250 evidence records | 17.9 µs/op |
| Browser demo JS render, 3 projects / 15 records | 6.1 ms |
| Browser bounded fixture JS render, 50 projects / 750 records | 31.2 ms |
| Twelve project-filter JS renders, bounded fixture | 0.7 ms median; 9.2 ms max |

Browser measurements cover the view's DOM construction and JavaScript, not
network, layout, paint, animation playback or end-to-end latency. The larger
fixture used five evidence records, five reviews and five tasks per project.
It did not stress the maximum history length or assistive technology; these
remain follow-up qualification work.
