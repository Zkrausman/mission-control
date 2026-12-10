# Third-party browser asset

Original Mission Control code is licensed under the MIT License in [`LICENSE`](LICENSE). The third-party assets listed here retain their own license terms and notices.

Anime.js 4.2.2, MIT license, copyright 2025 Julian Garnier. The original license is included at [internal/dashboard/static/vendor/anime-4.2.2.LICENSE.md](internal/dashboard/static/vendor/anime-4.2.2.LICENSE.md).

Official release: [npm animejs@4.2.2](https://www.npmjs.com/package/animejs/v/4.2.2), source repository [juliangarnier/anime](https://github.com/juliangarnier/anime).

The vendored UMD minified bundle is unmodified, 88,816 bytes, SHA-256:

```
7c9c60d061852e9d48289b6399ee5c6c429be703339549f6b708b3e52d7aa73e
```

Official npm tarball SHA-512 integrity (verified before extracting the bundle and license):

```
sha512-Ys3RuvLdAeI14fsdKCQy7ytu4057QX6Bb7m4jwmfd6iKmUmLquTwk1ut0e4NtRQgCeq/s2Lv5+oMBjz6c7ZuIg==
```

No package manager or CDN is required at runtime.

## React preview typography

The optional Relay-style React preview bundles unmodified Latin variable
WOFF2 fonts under the SIL Open Font License 1.1:

- [Inter](https://github.com/rsms/inter) — notice at `frontend/public/preview-font-licenses/inter.txt`.
- [Space Grotesk](https://github.com/floriankarsten/space-grotesk) — notice at `frontend/public/preview-font-licenses/space-grotesk.txt`.
- [JetBrains Mono](https://github.com/JetBrains/JetBrainsMono) — notice at `frontend/public/preview-font-licenses/jetbrains-mono.txt`.

The deterministic production staging process verifies the exact approved font
hashes and redistributes the three complete license notices with the preview.
