# Changelog

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project follows [Semantic Versioning](https://semver.org/). Before 1.0.0, a minor version may change the API.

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
