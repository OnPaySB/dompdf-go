# Changelog

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project follows [Semantic Versioning](https://semver.org/). Before 1.0.0, a minor version may change the API.

## [0.1.2] - 2026-12-26

### Added

- A worker keeps the PNGs it has converted, up to 64 MiB, so a logo is converted once instead of once per document.

### Changed

- Rendering is faster: 17.5× dompdf's speed on the geometric mean of the benchmark, up from 4.5×, and at least 5× on each of its documents.
- Opaque PNGs, and JPEG or PNG backgrounds shown whole, go into the PDF as they are, instead of being decoded and encoded again. Backgrounds are no longer resampled, so they can look slightly different from dompdf's. Certificates with a full-page background also use far less memory.
- The default stylesheet is parsed once per process, and styles take less time to compute.

### Fixed

- A worker could stop with `concurrent map writes` when it rendered several documents at once.
- A document that can't be laid out stopped the worker and the other documents in it. Now only that document fails, with an error.
- `rem` lengths could use the default root font size, or that of an earlier document in the same worker, instead of the document's own.
- Some pages with misplaced table elements never finished and used up all memory.
- A worker kept every encrypted document, and every document with a form, in memory until it stopped.
- A damaged font could use up all memory or end the process.

## [0.1.1] - 2026-12-22

### Added

- `Installer::source()`, which tells whether the last install kept the binary, copied it from the cache or downloaded it.

### Changed

- The Composer plugin prints a line when it installs the binary, from a download or the Composer cache, instead of only in verbose mode; it stays quiet when the binary is already up to date.
- `vendor/bin/dompdf-go-install` says when the binary is already up to date.

## [0.1.0] - 2026-12-21

First test release.

### Added

- The rendering engine: a Go port of dompdf 3.1.6 with the CPDF backend, as a Go package, a command and a long-running worker.
- The Composer package `onpay/dompdf-go`: the dompdf API for PHP 8.3, which renders through the binary.
- The Laravel 13 layer: the `Pdf` facade, wrapper and configuration of `barryvdh/laravel-dompdf`.
- A Composer plugin that installs the binary for Linux, macOS (x64 and arm64) or Windows (x64) and checks its SHA-256, with `vendor/bin/dompdf-go-install` to do it by hand.
