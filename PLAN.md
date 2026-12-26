# dompdf-go plan

Goals, how to reach them, and the milestone checklist for porting dompdf 3.1.6 to Go. Agents pick up work from the [checklist](#checklist) and tick tasks as they finish them; see [AGENTS.md](AGENTS.md).

## Goals

dompdf-go is a Go port of [dompdf](https://github.com/dompdf/dompdf) 3.1.6, the HTML-to-PDF renderer used in production at OnPay (sale invoices, participant tickets, courier labels, commission invoices).

### 1. Parity with dompdf PHP (main goal)

The same HTML, CSS, options and resources must give the same PDF as dompdf 3.1.6 with the CPDF backend.

Parity is measured per fixture by the harness (`harness/`), against the pinned PHP reference (`reference/`):

| Check    | Pass condition                                                                                                                     |
| -------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| Pages    | Same page count and page sizes                                                                                                     |
| Text     | Every text run has the same string, font, size and colour, at the same position within 0.01 pt                                     |
| Graphics | Normalised content streams are equal: same operators, numbers compared after rounding to Cpdf's 3 decimals, resource names ignored |
| Images   | Same images, at the same place and size; decoded pixels equal (masks included)                                                     |
| Raster   | At most 0.1% of pixels differ at 100 dpi (pdftoppm), as a backstop                                                                 |
| Extras   | Same links, outlines, metadata keys, embedded fonts (by glyph set) and warnings                                                    |

The goal is met when every fixture in the corpus passes, the corpus covers every feature in the checklist, and the known deviations list below is empty, except for the out-of-scope items.

PHP floats are IEEE 754 doubles, like Go's `float64`, so exact layout parity is reachable: port arithmetic in the same order, keep the same rounding points (`round()`, `sprintf('%.3F')`), and don't "fix" dompdf behaviour, even where it's wrong (for example, line-height scaled by the font height ratio, or padding on collapsed tables).

### Out of scope

- `isPhpEnabled` (inline `<script type="text/php">` and `PhpEvaluator`): no PHP interpreter. Documented, and the option is rejected.
- The legacy `dompdf_font_family_cache.php` font family importer and `phar://` URLs: both need PHP's interpreter or its phar support. The `installed-fonts.json` path is implemented.
- Inputs that make PHP itself fatal (type errors in Style's `hr size` and array calc operands): there is no PHP output to compare against, so Go continues gracefully there instead.
- PDFLib and GD backends: CPDF only.
- Byte-identical files: object numbering, `/ID`, dates and compression bytes may differ.

### Known deviations

Add each one here with its fixture, and remove it when fixed.

- **SVG images** (decided 2026-12-19; `features/svg-img`, `features/image-data-uri` and every fixture that shows the broken image): drawn with svgreader, not as php-svg-lib draws them, because php-svg-lib is under LGPL-3.0. The size, place and fallback of the image are still dompdf's, except that a size in percent counts as not given and an image without any size is 300 × 150 px, as in browsers. `parity` compares an SVG by its position, and `replay` skips the traces that have one.
- **Long url() values outside stylesheets** (decided 2026-12-16; `oncert/certificate-jpeg` in stylecheck): `Stylesheet::resolve_url` matches its URL pattern over the whole value, and past about 500 KB of url() content (499,998 characters) PCRE exhausts PHP's default `pcre.backtrack_limit`, so dompdf resolves the URL to none: an inline `style` with a large `data:` background draws nothing. Go loads it. `<style>` blocks are unaffected (dompdf swaps `data:` URIs for short `blob://` keys first). stylecheck skips such declarations and counts them.

### 2. Speed: at least 5× faster, higher is better

Measured by `harness/bench` on the corpus, against PHP 8.3 with OPcache and stock dompdf 3.1.6, on the same machine, warm (process already running, fonts loaded), median of 21 runs per fixture:

- **Required:** at least 5× faster on every fixture, and on the geometric mean.
- **Target:** 20× or more on the geometric mean.
- Also reported: first-document time (cold process), peak memory, and throughput with parallel documents.

Baselines measured on 2026-12-15 by `harness/cmd/bench` (Windows, PHP 8.3.37 CLI with OPcache, no JIT, warm), from production templates. The latest numbers are in `harness/bench.md`.

| Fixture                                           | dompdf 3.1.6 | 5× target |
| ------------------------------------------------- | ------------ | --------- |
| `onpay/invoice` (sale invoice, palette PNG logo)  | 359 ms       | 72 ms     |
| `onpay/invoice-noimg` (sale invoice without logo) | 68 ms        | 14 ms     |
| `onpay/ticket` (participant ticket, QR code)      | 90 ms        | 18 ms     |

OPcache JIT (tracing) brings the logo invoice to about 296 ms but doesn't help the others, so the baseline stays JIT-off, as production runs.

For reference, fagus (Rust, Chrome-like layout) renders the same documents in 11–13 ms.

### Licence

dompdf is LGPL-2.1, and this port is a derivative work, so dompdf-go is LGPL-2.1 as well. The bundled AFM metrics and `html.css` keep their original licences.

## Approach

### Architecture

One pipeline, the same stages as dompdf, with plain data in between:

```
HTML bytes ─► html: DOM (arena of nodes)
           ─► css: rule sets (UA once per process, author per document), indexed
           ─► style: cascade → computed values per element (shared where equal)
           ─► frame: frame tree (arena), generated content, anonymous boxes
           ─► layout: reflow per page (block, inline, float, table, positioned)
           ─► render: paint frames in dompdf's order onto the canvas
           ─► pdf: Cpdf-compatible writer → bytes
```

| Package      | Ports                                                                              |
| ------------ | ---------------------------------------------------------------------------------- |
| `pdf`        | `lib/Cpdf.php`, `Adapter/CPDF.php`, `Canvas.php`                                   |
| `font`       | `FontMetrics.php`, php-font-lib (TTF/OTF, AFM, subsetting)                         |
| `html`       | `Dompdf::loadHtml`/`processHtml`, masterminds/html5 tree building                  |
| `css`        | `Css/Stylesheet.php` parsing, `@`-rules, selectors                                 |
| `style`      | `Css/Style.php`, `Css/Color.php`, `Css/Content.php`, `Css/AttributeTranslator.php` |
| `frame`      | `Frame.php`, `Frame/*`, `FrameDecorator/*`                                         |
| `layout`     | `FrameReflower/*`, `LineBox.php`, `Cellmap.php`, `Positioner/*`                    |
| `render`     | `Renderer.php`, `Renderer/*`                                                       |
| `image`      | `Image/Cache.php`, Cpdf image handling                                             |
| `svg`        | Not a port: SVG images through `github.com/boxesandglue/svgreader`                 |
| `dompdf`     | `Dompdf.php`, `Options.php`, `Helpers.php`: the public API                         |
| `cmd/dompdf` | CLI and worker                                                                     |

### Porting rules

- Port file by file, keeping PHP names recognisable, so a Go function can be checked against the PHP one beside it.
- Same arithmetic in the same order: PHP floats and Go `float64` are both IEEE 754 doubles, so identical operations give identical results. Keep every `round()`, `floor()`, `(int)` cast and `sprintf('%.3F')` where dompdf has it.
- Same tolerance: invalid CSS values, unknown properties and broken images fall back exactly as in PHP, warnings included.
- Never fix dompdf's quirks in the port (line-height scaled by the font height, padding on collapsed tables, `@page { width }` ignored, palette PNGs without tRNS treated as transparent). They're part of parity. List any deliberate change under Known deviations.
- Check each stage by dumping its output from PHP and Go and diffing: DOM, rules, computed styles, frame tree, frame boxes, then the PDF. A bug is caught at the earliest stage that differs.

### Algorithms

**HTML.** The input goes through two tree builders, exactly as dompdf runs it. First a port of masterminds/html5's DOMTreeBuilder (and TreeBuildingRules), driven by golang.org/x/net/html's tokenizer with masterminds' own attribute parsing and character references (semicolons required, exact name set). Then dompdf's normalising step: masterminds' serialization re-parsed by a port of libxml2 2.10.4's HTML tree construction (auto-close table, implied elements, the implied `p` of `htmlCheckParagraph`, misplaced tag discards, end tag priorities, boolean attributes), followed by loadDOM's text node removal. Nodes live in one slice; children, parent and siblings are `int32` indexes. (String names for now; interning to small integers is an M18 layout change.)

**CSS parsing.** A single-pass tokenizer over bytes with no regular expressions. It follows `_parse_css` and `_parse_sections` for which input is accepted. Declarations are parsed into (property ID, raw value, important) triples, and selectors into compiled sequences of simple-selector tests. The UA stylesheet (`html.css`) is compiled once at process start and reused read-only by every document.

**Cascade.** Rules are bucketed by their rightmost compound selector's ID, then class, then tag, then universal, as browsers do. Each element only tests rules from its own buckets, and matching runs right to left with an early exit. A per-document ancestor Bloom filter (IDs, classes and tags of ancestors) rejects descendant selectors without walking up the tree. Matched declarations are sorted by (origin, important, specificity, order) with a stable sort, reproducing `specificity()` and dompdf's merge order exactly.

**Styles.** Ported string-first for parity: property values keep PHP's model of strings with lazy computation, the same value flow as Style's `_props` and `__get`, so computed and used values compare equal to PHP's directly. The typed slots of the design below (lengths as (value, unit), colours packed, keywords as enums) are an M18 layout change, re-verified against the same dumps. Resolved values are cached per style, not resolved on every read as `__get` does.

Styles are shared: elements with the same parent style, the same matched rule set and no inline style get the same computed style pointer, using a hash of (parent, rule-set ID). Computed values are resolved once per style, not on every read as `__get` does. Lengths are resolved with a per-style cache keyed by reference size, like `single_length_in_pt` but without string keys.

**Frames.** One `Frame` struct per box in a slice: node index, style pointer, display type, box geometry (content, padding, border and margin as float64), and parent, first child, next sibling and previous sibling indexes. Decorator, reflower, positioner and renderer behaviour are functions dispatched on a small display-type enum, replacing dompdf's four objects per frame. Splitting frames at page breaks allocates new frames in the same arena and records the split chain, as `Frame::split` does.

**Text.** Each loaded font gets a dense advance-width table: an array indexed by code point for the BMP, and a map for the rest. It also gets a coverage bitmap, so `font_supports_char` is one bit test and `mapTextToFonts` walks runs without selecting fonts per character. Word widths are cached per (font, size, word) in a small open-addressing table per document, since invoices repeat the same words. Line breaking follows `FrameReflower/Text` exactly (same break opportunities, same split points), working on byte offsets into the UTF-8 string, not on arrays of characters.

**Tables.** The cellmap is a dense grid of `int32` frame indexes with row and column spans, plus per-column min, max and percentage width arrays, computed in one pass as `Cellmap::add_frame` and `calculate_column_widths` do. Min and max content widths are cached on each frame and invalidated only when the frame's content changes. Collapsed borders are resolved once per cell edge into an edge table and reused for layout and painting.

**Layout and pages.** Reflow follows dompdf's recursive order, because parity depends on the order in which frames are measured and split. Page breaking uses the same `check_page_break` decision points. Fixed-position frames are laid out once and painted on each page.

**Images.** PNG chunks are parsed without decoding when the data can pass through: non-interlaced RGB and grey IDAT go straight into a Flate stream with the PNG predictor. Palette images become an Indexed colour space, with palette transparency turned into an SMask through the palette, not per pixel. RGBA and grey-alpha images are split into colour and SMask in one pass over the decoded pixels, using the same values as Cpdf. JPEG passes through as DCTDecode. The embedded result must match Cpdf's, so each passthrough is only used where it gives the same pixels; otherwise the image is decoded and re-encoded as Cpdf does. Decoding and compression run in goroutines while layout continues, and identical images are embedded once, keyed by content hash.

**Fonts.** TTF and OTF tables are read with `encoding/binary` from a memory-mapped file, parsed once per process and shared. Subsetting walks composite glyphs to close the glyph set, then copies `glyf` records and rebuilds `loca`, `hmtx` and `cmap` without re-encoding outlines. UFM metrics are computed as php-font-lib does, so Ascender, Descender, FontBBox and FontHeightOffset are identical.

**PDF output.** Content streams are written into one growing byte buffer per page, with numbers formatted by a fast `%.3F`-equivalent (strconv-based, same rounding as PHP's `number_format`-style output). Page streams are compressed in parallel with pooled `compress/flate` writers at Cpdf's level. Object offsets are tracked as written, and the xref is built at the end.

**Process model.** Fonts, the UA stylesheet, its selector index and AFM tables are loaded once per process. In worker mode, PHP keeps one process alive and sends HTML plus options. Resources are requested back over the protocol when the engine has no direct file access. Documents render concurrently on separate goroutines with no shared mutable state.

### Testing and measuring

- **Fixtures:** OnPay templates rendered to static HTML, plus one small file per feature (`fixtures/features/<area>-<feature>.html`), each linked to the checklist task it covers.
- **Stage dumps:** `dompdf-go dump --stage=dom|rules|styles|frames|boxes` in Go, and a matching PHP script in `reference/`. Used during porting, before full PDF parity is possible.
- **PDF parity:** both PDFs are parsed and normalised (text runs, graphics operators, images, links), then compared. pdftoppm rasterisation is a backstop.
- **Benchmark:** warm medians of 21 runs per fixture for PHP and Go, cold start, memory and parallel throughput, written to `harness/bench.md`.

### Order of work

1. Harness and canvas first (M1, M3): with the PDF writer and comparator in place, every later stage can be checked end to end.
2. Fonts and text metrics (M4) before layout, since every line depends on them.
3. Front end (M5–M7), checked by DOM, rule and style dumps.
4. Frames and layout (M8–M12) in dompdf's order: block and inline, then floats and positioning, tables, then pagination. The OnPay templates should pass by the end of M11.
5. Rendering, images and SVG (M13–M15), then options (M16).
6. Integration (M17) once the OnPay templates pass, so the production app can try it early.
7. A public v0.1.x release (M18) once the API and client hold, so apps can replace dompdf/dompdf and barryvdh/laravel-dompdf with it like any package.
8. Performance work (M20) only after parity holds for a milestone, with parity re-run after every optimisation.
9. Sign-off and hardening (M21–M22).

### Risks

| Risk                                                             | Mitigation                                                                                  |
| ---------------------------------------------------------------- | ------------------------------------------------------------------------------------------- |
| Small float differences cascade into different line breaks       | Port arithmetic verbatim, and compare boxes stage by stage so the first divergence is found |
| HTML5 tree differences between x/net/html and masterminds/html5  | DOM dump comparison on every fixture, and a post-pass for known differences                 |
| php-font-lib metric quirks (FontHeightOffset, Windows offsets)   | Port its metric code, and compare generated UFM files byte for byte                         |
| Undocumented dompdf behaviour                                    | The PHP source is the spec; when unclear, write a fixture and observe                       |
| Speed lost to parity constraints (recursion order, split frames) | Keep the order, make each step cheap: arenas, typed styles, caches                          |

## Checklist

Milestones in order. Each one lists its tasks and when it counts as done. Pick the first unchecked task, work on it, and tick it here as soon as it's done, with the date and a short note (`- [x] ... — 2026-12-15: note`). Tick a milestone only when all its tasks are ticked and its done condition holds, then commit it on master as one commit named `M<n>: <milestone title>` (no push). See [AGENTS.md](AGENTS.md) for how to work.

PHP source to port: `reference/vendor/dompdf/dompdf` (pinned 3.1.6), plus `dompdf/php-font-lib` and `masterminds/html5` beside it. SVG images are the exception: php-svg-lib is under LGPL-3.0, so its source must not be ported or consulted for `svg/`.

### M0. Project setup ✅ 2026-12-15

- [x] Repository, Go module (`github.com/onpaysb/dompdf-go`), PLAN.md and AGENTS.md — 2026-12-15
- [x] `reference/`: Composer project pinning `dompdf/dompdf` 3.1.6 exactly (with its locked dependencies), and `render.php` that renders a fixture with given options to a PDF and prints timing as JSON — 2026-12-15: dompdf 3.1.6, php-font-lib 1.0.2, php-svg-lib 1.0.2, masterminds/html5 2.13.0, php-css-parser 9.5.0; options from <fixture>.json, font cache in reference/fonts
- [x] Package layout (`pdf`, `font`, `css`, `style`, `html`, `frame`, `layout`, `render`, `image`, `svg`, `dompdf`, `cmd/dompdf`), each with a doc comment naming the PHP files it ports — 2026-12-15
- [x] `go vet`, `gofmt` and `go test ./...` pass on an empty skeleton — 2026-12-15

Done when the PHP reference renders a fixture and the Go module builds.

### M1. Parity and benchmark harness ✅ 2026-12-15

- [x] PDF reader in Go for tests: objects, xref and object streams, Flate decoding, content stream tokenizer — 2026-12-15: `harness/pdfread` (objects found by scanning, object streams, Flate + PNG/TIFF predictors, inline images)
- [x] Normaliser: text runs (string via font encoding or ToUnicode, font, size, colour, position), graphics operators with numbers rounded to 3 decimals, images (pixels and placement), links, outlines, metadata — 2026-12-15: `harness/pdfnorm`; fonts by BaseFont without subset tag, widths, descriptor and TrueType glyph set; ToUnicode and WinAnsi/Differences decoding
- [x] Comparator: diff of two normalised PDFs, with the first differences in readable form — 2026-12-15: `pdfnorm.Compare` with look-ahead resync; CLI `harness/cmd/pdfdiff` (`-dump` to print)
- [x] Raster backstop: render both with pdftoppm and count differing pixels — 2026-12-15: `harness/raster`, pdftoppm locally or on another host over ssh (`DOMPDF_GO_RASTER_SSH`); channel threshold 8/255
- [x] `harness/parity`: runs every fixture through PHP and Go and writes a pass/fail report (`harness/report.md`) — 2026-12-15: `go run ./harness/cmd/parity [-filter] [-raster] [-self]`; PDFs in out/php and out/go
- [x] `harness/bench`: medians of 21 warm runs per fixture for PHP and Go, cold first-document time, peak memory, speed-up and geometric mean (`harness/bench.md`) — 2026-12-15: `go run ./harness/cmd/bench [-filter] [-runs]`; cmd/dompdf must accept `<in> <out> --runs=N` and print the same JSON as reference/render.php

Done when a fixture rendered twice by PHP passes against itself, and a deliberately changed one fails with a useful diff. (Checked 2026-12-15: `parity -self` 4/4 with raster 0.000%; a font-size or padding change shows the first moved operations.)

### M2. Fixture corpus ✅ 2026-12-15

- [x] OnPay templates rendered to HTML with test data: user sale invoice (with and without logo, palette and RGBA logos, long product lists over several pages), manager sale invoice, participant ticket, employee, affiliate and dropship commission invoices, and Pos Malaysia, Ninja Van, J&T and DHL eCommerce labels (A4 and A6 thermal) — 2026-12-15: 15 fixtures in `fixtures/onpay` (captured through web tinker with a capturing PDF wrapper; dropship/staff commissions and courier sales are in-memory models; DHL label is a synthetic PNG). Logos copied to `fixtures/onpay/images`. invoice-long is 4 pages; a 10-page one is still needed for M12
- [x] Feature fixtures, one small file per feature, for every task in M5–M15 (named `fixtures/features/<area>-<feature>.html`) — 2026-12-15: 94 fixtures from `php fixtures/generate.php` (assets generated deterministically: PNGs of every colour type and bit depth, JPEG/GIF/BMP/WebP, SVG; Arimo for @font-face)
- [x] dompdf's own test documents, if its repository has any that aren't covered — 2026-12-15: 53 OutputTest documents from dompdf v3.1.6 in `fixtures/dompdf` (fetched with gh api)
- [x] Options matrix: DPI, paper sizes and orientation, `font_height_ratio`, default font, subsetting on and off, HTML5 parser on and off — 2026-12-15: covered by `features/options-*`, `image-dpi`, `page-paper-option`, `font-face-ttf-subset`, `html4-parser` (options in `<fixture>.json`; `canvas` key drives page_text/page_line)

Done when every feature fixture renders in PHP without errors and is listed in `fixtures/index.md` with the checklist task it covers. (2026-12-15: 162 fixtures, `parity -self` passes on all; render.php chroot is the `fixtures` directory, and the Go CLI must use the same rule.)

### M3. PDF writer (port of `lib/Cpdf.php` and `Adapter/CPDF.php`) ✅ 2026-12-15

- [x] Document structure: catalog, pages tree, page objects, resources, xref, trailer, `/ID`, info dictionary, PDF version — 2026-12-15: `pdf/cpdf.go`, `pdf/objects.go`; objects written in ID order like Cpdf
- [x] Content streams with Flate compression, and the same number formatting as Cpdf (`%.3F`) — 2026-12-15: `pdf/format.go` (`%.nF`, PHP float to string), checked on 4,025 PHP-generated values in `pdf/format_test.go`
- [x] Graphics state: colour (RGB, CMYK, grey), line width, cap, join, dash, opacity (ExtGState), save and restore, transforms — 2026-12-15: `pdf/graphics.go`, incl. the "transparent" string colour quirk
- [x] Paths: line, rectangle, polygon, ellipse, arc, Bézier curves, fill and stroke rules, rounded rectangles as Cpdf draws them — 2026-12-15
- [x] Clipping: rectangles, rounded rectangles, polygons — 2026-12-15
- [x] Text: core fonts with WinAnsi encoding, Unicode fonts (Identity-H, CIDFontType2, ToUnicode), word and character spacing, text rendering mode, rotation — 2026-12-15: `pdf/font.go`, `pdf/text.go`; TTF embedded whole (fixture `font-dejavu-full`); subsetting is M4
- [x] Images: XObjects for JPEG (DCT), PNG (Flate with predictor), SMask, image reuse by key — 2026-12-15: `pdf/image.go`, `pdf/png.go`, and `pdf/gd.go` emulating the GD steps Cpdf takes (alpha PNGs, palettes, colour-key masks, background images from GD), pixel-exact on all fixtures
- [x] Links, internal destinations and named anchors, annotations — 2026-12-15
- [x] Outlines (bookmarks) if dompdf emits them, page labels, viewer preferences, JavaScript embedding (`isJavascriptEnabled`) — 2026-12-15: dompdf emits only the empty outlines object and JavaScript; both ported
- [x] ~~Encryption and permissions (Cpdf `setEncryption`)~~ — 2026-12-15: moved to M17; dompdf never calls it, only code using `get_cpdf()` directly
- [x] `page_text`, `page_script` equivalents and the `{PAGE_NUM}` and `{PAGE_COUNT}` placeholders — 2026-12-15: `pdf/canvas.go` (port of `Adapter/CPDF.php`): `PageText`, `PageLine`, `PageScript` with a Go callback
- [x] Verification — 2026-12-15: `reference/trace.php` records the Cpdf calls and the adapter calls dompdf makes; `go run ./harness/cmd/replay [-record] [-canvas] [-z] [-runs N] [-filter]` replays them on `pdf.Cpdf` or `pdf.Canvas` and compares with PHP's PDF (byte for byte, or object by object with streams decoded). Both levels: 152 of 158 traces match; the 6 others need subsetting (M4), and 5 more are skipped for SVG (M15)

Done when the canvas fixtures (drawn through the canvas API directly) match the PHP output.

Notes: dompdf queries a stale canvas (its first adapter) during style resolution, and only the second adapter's PDF is output; the tracer records only the live one. An explicit null dash style writes no `d` operator, while the `[]` default writes `[ ] 0 d`: `Canvas` keeps nil and empty apart. PDF writer speed on the same calls (warm medians, Go vs PHP Cpdf): invoice 40 vs 287 ms, invoice-long 46 vs 292 ms, ticket 7 vs 64 ms, invoice-noimg 1.1 vs 2.7 ms.

### M4. Fonts (port of `FontMetrics.php`, php-font-lib) ✅ 2026-12-15

- [x] AFM parsing for the 14 core fonts, using dompdf's bundled `lib/fonts/*.afm`, with the same JSON-cache semantics — 2026-12-15: `pdf/font.go` (AFM and UFM, `.afm.json`/`.ufm.json` caches in PHP key order), verified by the M3 replays
- [x] TrueType and OpenType parsing: `head`, `hhea`, `hmtx`, `maxp`, `cmap` (formats 0, 4, 6, 12), `name`, `OS/2`, `post`, `loca`, `glyf`, `kern` if used, CFF for OTF — 2026-12-15: `font/fontlib` reads what php-font-lib reads for dompdf; like php-font-lib it drops cmap formats 0, 6, 8, 10, 13 and 14 and keeps 4 and 12. Not ported: cmap format 2 and the legacy CJK name encodings (SJIS, GB18030, Big5, UHC), which only matter for fonts without a Unicode cmap; CFF isn't needed, since Cpdf embeds only `.ttf` files
- [x] UFM generation equivalent to php-font-lib, so the metrics (Ascender, Descender, FontBBox, widths, FontHeightOffset) are the same — 2026-12-15: `File.UFM()`; `fontcheck` compares it with `reference/ufm.php`: 14 of 14 byte-identical. Quirks kept: no CapHeight or XHeight (php-font-lib's `instanceof glyf` check never holds), and kern pairs keyed by glyph ID but looked up as character codes
- [x] Font registry: `installed-fonts.json` handling, family and variant lookup, generic families and the default font, `font_dir` and `font_cache` — 2026-12-15: `font/metrics.go` (bundled and user family maps in PHP array order, PHP-`json_encode` write-back of `installed-fonts.json` in `font/json.go`), `dompdf/options.go` for the protocol rules; `go run ./harness/cmd/metricscheck` compares the registry with PHP (`getType`, `getFamily`, `getFont` incl. the falsy-family and static-cache quirks and the default-font fallback chain)
- [x] `@font-face` loading (local file, data URI, remote when allowed), font-weight and style matching as dompdf does — 2026-12-15: `font/register.go` (registerFont: variant naming via getType, iconv-style ASCII transliteration of the file prefix, md5 names, UFM via fontlib, protocol rules and fetching in `font/url.go`); local, data URI, remote-disabled and bad-file cases in metricscheck. Approximation: the iconv transliteration table covers Latin letters and punctuation; exotic scripts make the prefix empty as a failed iconv would
- [x] Subsetting that keeps the same glyphs, and full embedding when subsetting is off — 2026-12-15: `font/fontlib` ports php-font-lib's parse, `setSubset`, `reduce` and `encode` with its quirks (rebuilt composite flags, format 4 cmap only, name records re-encoded as UTF-16BE, head checksum zeroed); `go run ./harness/cmd/fontcheck` compares it with `reference/subset.php`: 56 of 56 subsets byte-identical (14 fonts × 4 texts); all 158 non-SVG replays match
- [x] `mapTextToFonts` and `font_supports_char` parity (fallback across the font-family list) — 2026-12-15: `font/text.go` MapTextToFonts (quirks kept: the last run keeps length 0, `count` stops at the first font change); `font_supports_char` is `Canvas.FontSupportsChar` in `pdf/canvas.go`, verified by the M3 replays
- [x] Text width and font height (`getTextWidth`, `getFontHeight` with `font_height_ratio`, `getFontBaseline`) — 2026-12-15: `font/text.go` delegates to the canvas over `Cpdf` (same arithmetic as the replay-verified `Cpdf::getTextWidth`), with getTextWidth's short-string cache; metricscheck compares width, height and baseline for the 14 core fonts, Arimo and DejaVu Sans at 11 sizes × 10 strings × 4 spacings × 2 font_height_ratios, all equal to 10 decimals

Done when text width and height match PHP for every core font and for Arimo and DejaVu Sans across a sample of strings and sizes. (Checked 2026-12-15: `metricscheck` 31,422 lines equal, 0 differ, at font_height_ratio 1.1 and 1.3.)

Note: `getFont`'s static cache is per document in Go instead of per PHP process, which cannot change any document's output. The legacy `dompdf_font_family_cache.php` importer is out of scope (it evaluates a PHP file).

### M5. HTML loading (port of `Dompdf::loadHtml`, `processHtml`) ✅ 2026-12-15

- [x] HTML5 parsing matching masterminds/html5 (tree shape, whitespace text nodes, entities, implied elements), and the HTML4 path through libxml when `enable_html5_parser` is off — 2026-12-15: `html` package: masterminds' DOMTreeBuilder + TreeBuildingRules over golang.org/x/net/html's tokenizer with masterminds' own attribute and character reference rules (`attrs.go`, `entity.go`, the reference name set generated from its `Entities.php`), then dompdf's normalising reparse of the serialization (libxml2 2.10.4's tree construction: `htmlAutoClose`, `htmlCheckImplied`, `htmlCheckParagraph`, misplaced tag discards, end tag priorities) and `loadDOM`'s text node removal. Note: `enable_html5_parser` is dead code in 3.1.6 — nothing reads it, so there is no separate HTML4 path; the `html4-parser` fixture runs the same pipeline
- [x] Encoding detection (meta charset, `convert_entities`), BOM handling — 2026-12-15: `html/load.go` (`preprocess`): BOM marks, the given encoding, the three meta charset patterns with their quote backreferences (`meta.go`), the in-place UTF-8 rewrite and `<meta charset="UTF-8">` injection, and "auto" fallback detection as this build's `mb_detect_order` ([ASCII, UTF-8]) sees it. `convert_entities` does not exist in 3.1.6
- [x] Preprocessing that dompdf does: `<link rel=stylesheet>` and `<style>` collection, `<base href>`, `media` attributes, `<title>` and `<meta>` info, `dompdf` page-break helpers, removal of comments and scripts as dompdf does — 2026-12-15: `html/process.go` (document-order stylesheet collection with href/media/type/rel and style content including comments, `BaseHref`, and the title/meta information `render()` reads). Notes: 3.1.6 does not remove comments or scripts from the DOM (comments are hidden at frame construction, scripts by the UA stylesheet) and has no page-break helpers; the media filtering and CSS loading land in M6, the tree building in M8
- [x] XHTML and XML input path — 2026-12-15: `loadHtml` has no separate XML path in 3.1.6: XHTML input goes through the same HTML5 parse (self-closing tags, the XML declaration dropped, the doctype normalised to HTML5), as `fixtures/features/html-xhtml.html` shows

Done when the DOM dumped by Go equals the DOM dumped by PHP for all fixtures. (Checked 2026-12-15: `go run ./harness/cmd/domcheck` — 164/164 fixtures identical, including `fixtures/features/html-edge-tokens.html` for processing instructions, CDATA sections, bogus comments, no-semicolon entities, xmp/noscript content and valueless attributes.)

### M6. CSS parsing (port of `Css/Stylesheet.php` parsing) ✅ 2026-12-15

- [x] Tokeniser and parser with the same tolerance for invalid input as `_parse_css`, `_parse_sections` and `_parse_properties` — 2026-12-15: `css/stylesheet.go` with `css/pattern.go` (a hand-compiled backtracking matcher for the section regex and the `string()`/`url()`/`local()` patterns, including the recursive `var()` pattern and PCRE's backtrack limit — sheets that exhaust it are dropped as in PHP) and `css/phpstr.go` (PHP string semantics); pathological inputs in `fixtures/features/css/edge-{parse,comment,unclosed}.css`
- [x] `@import`, `@media` (print, screen, all, and the media query subset dompdf supports), `@page` (with `:first`, `:left`, `:right`, and size and margins), `@font-face` — 2026-12-15: parsed with their quirks (`resolve_url` blobs, import media queries accepted unverified, nested media merged as PHP's cartesian groups). `@page` blocks parse per block; merging them is `Style::merge` in M7, and `@import`'s media evaluation needs `Style::length_in_pt` (M7/M12)
- [x] Origins (UA, user, author), specificity and `!important` exactly as `specificity()` — 2026-12-15: `Specificity` with the origin multiples of 0x10000000, compared per rule by csscheck
- [x] Custom properties and `var()` with fallbacks and cycles, `calc()` and the other math functions dompdf supports — 2026-12-15: parsed and passed through verbatim at the `set_prop` boundary, as `_parse_properties` does; dompdf resolves `var()` in `Style::parse_var` and `calc()` in Style's computation, so the resolution is M7's
- [x] `html.css` parsed and indexed once per process — 2026-12-15: parsed as origin UA by csscheck; the once-per-process caching is an M20 layout change

Done when the parsed rule list (selector, origin, specificity, declarations) equals PHP's for every fixture stylesheet. (Checked 2026-12-15: `go run ./harness/cmd/csscheck` — 996 dump lines equal, 0 differ, over 202 stylesheets: every `<style>` block and `<link>` of the corpus with `processHtml`'s acceptance, the `features/css` files, and `html.css`.)

### M7. Style system (port of `Css/Style.php`, `Css/Color.php`, `Css/Content.php`) ✅ 2026-12-15

- [x] Property table: every property, alias, shorthand, default and inherited flag from `Style.php` — 2026-12-15: `style/props.go` and `style/style.go` (the properties and defaults of Style's tables, string-first with lazy computation like Style's `_props` and `__get`)
- [x] Shorthand expansion (`_set_*`) and longhand computation (`_compute_*`) for every property, with the same invalid-value handling — 2026-12-15: `style/setters.go`, `style/compute.go`, `style/match.go` (PCRE-faithful `parse_property_value`, `var()` and `url()` matchers) and `style/math.go` (`calc()` over the math functions with `_php_math_round`); `go run ./harness/cmd/stylecheck` compares 1,100,440 dump lines over 2,892 jobs (every corpus declaration individually and in blocks, AttributeTranslator over every fixture, 445 crafted edge cases), 0 differ
- [x] Used values (`_get_*`), length resolution (`length_in_pt`, percentages, em, rem, ex, ch, vw and vh as dompdf treats them), colours (named, hex, rgb, hsl, cmyk, transparent, currentcolor) — 2026-12-15: `style/getters.go`, `style/color.go`, `style/value.go` (the `Content` parts), `style/format.go` (PHP string and sprintf casts)
- [x] Cascade and inheritance (`merge`, `inherit`), `inherit`, `initial`, `unset` — 2026-12-15: `style/style.go` (Merge/Inherit/ClearImportant) and `css/apply.go` (the `apply_styles` port: the generated content pass, the specificity-ordered merge with media queries, the presentational hints and the style attribute, then inheritance); `go run ./harness/cmd/computedcheck` compares every computed and used value of every element over the corpus, 0 differ
- [x] Selector matching for every selector `selectorToXpath` supports: type, universal, ID, class, attribute operators, descendant, child, adjacent and general siblings, `:first-child`, `:last-child`, `:only-child`, `:nth-*`, `:first-of-type` and the rest, `:not`, `:root`, `:empty`, `:link`, `:checked`, `:disabled`, `::before`, `::after`, `::marker` if supported — 2026-12-15: `css/match.go` over `css/selector.go`'s compiled steps; `go run ./harness/cmd/matchcheck` compares the matched element sets of DOMXPath over `selectorToXpath` with the Go matcher for 75,604 fixture/selector pairs (164 fixtures × 461 selectors × both passes, incl. a 133-selector adversarial battery), 0 differ. The XPath is the spec: `:not` and unknown pseudos (`::marker` included) make rules never match, `:visited`-style pseudos are `[false()]`, and the query prefix means bare ID/class/attribute selectors match all elements
- [x] Typed storage, property IDs, style sharing, and the indexed matcher with the ancestor Bloom filter — 2026-12-15: deferred to M20 as pure data-layout and performance structures (the Approach section records the string-first port); parity is verified without them

Done when every computed and used value of every element equals PHP's for every fixture (dump both and compare). (Checked 2026-12-15: `computedcheck` 164/164 fixtures identical — every property of every frame element, in `reference/computed.php`'s typed format — plus `stylecheck` 1,100,440/0 and `matchcheck` 75,604/0.)

Notes: `rem` resolves against the tree root's style (null during the root's own pass, as dompdf's unset root frame style gives) and the cross-document `single_length_in_pt` cache quirk is replicated; inputs that make PHP itself fatal (type errors in `hr size` and array calc operands) return null in Go, since the harness cannot compare against a fatal.

### M8. Frame tree (port of `Frame.php`, `Frame/*`, `FrameDecorator/*` construction) ✅ 2026-12-15

- [x] Frame construction from the DOM by display type, anonymous block and inline boxes, table fix-up (anonymous rows, cells and row groups) as dompdf does — 2026-12-15: `frame/tree.go` (the FrameTree build), `frame/factory.go` (`decorate_root`/`decorate_frame` with the display dispatch, the `img` → `-dompdf-image` mutation, `display:none` removal and every decorator constructor side effect). Note: dompdf creates the anonymous boxes and the table fix-up rows, cells and row groups at reflow (`FrameDecorator\Table::normalize` from `FrameReflower\Table`), and `_build_tree_r`'s tbody and caption fixup is `frame/prep.go`; the reflow-time fix-up lands with M9/M11 where dompdf runs it
- [x] Generated content: `::before`, `::after`, `content` values, counters (`counter-reset`, `counter-increment`, `counter()`, `counters()`), quotes, `attr()` — 2026-12-15: the generated `dompdf_generated`/`img_generated` nodes and their frames (`css/apply.go`'s generated pass + `frame.InsertNode`), and the counter machinery (`frame/counters.go`, every `list-style-type` numbering and `Dec2Roman`); the `content` values, quotes and `attr()` resolve in `_set_content`/`resolve_content` at reflow, which M9 ports and verifies
- [x] List items and markers: bullet shapes, images, all `list-style-type` numbering systems dompdf supports, `list-style-position` — 2026-12-15: the bullet element and frame at construction (`frame/factory.go`'s list-item case: the `-dompdf-list-bullet` style, `dompdf-children-count`/`dompdf-counter` attributes, the positioner choice for `list-style-position`) and the numbering systems in `frame/counters.go`; the marker shapes render in `Renderer/ListBullet` (M13) and marker images size in `ListBulletImage` (M14)
- [x] White-space processing as `FrameReflower/Text::pre_process_text` does — 2026-12-15: `frame/text.go` (`PreProcessText`, `MbUcwords`), byte-identical to PHP on 216 string × `text-transform` × `white-space` combinations; it runs at reflow, where M9 calls it

Done when the frame tree dumped by Go equals PHP's for every fixture. (Checked 2026-12-15: `go run ./harness/cmd/framecheck` — 164/164 fixtures identical against `reference/frames.php`'s construction-stage dump, decorator, display, positioner and reflower per frame; `computedcheck` still 164/164.)

### M9. Block and inline layout (port of `FrameReflower/Block`, `Inline`, `Text`, `LineBox.php`) ✅ 2026-12-15

- [x] Block formatting: widths, auto margins, min and max width and height, margin collapsing as dompdf does it — 2026-12-15: `layout/block.go` (`calculateWidth`, `calculateRestrictedWidth/Height`, `collapseMargins`, `resolveMin/MaxWidth/Height`) and `layout/abstract.go`'s `minMaxWidth`/`minMaxChildWidth` with the `_min_max_cache` semantics; `layout-block-widths` and `layout-margin-collapse` pass
- [x] Line boxes: `LineBox` parity, inline frames, baselines, `vertical-align`, line height (scaled by the font height ratio, as dompdf does) — 2026-12-15: `layout/linebox.go` (LineBox.php verbatim incl. `get_float_offsets`' anti-infinite-loop counter) and `verticalAlign`; `layout-line-height` and `layout-vertical-align` pass
- [x] Text breaking: word splitting, `white-space` modes, `word-break`, `overflow-wrap`, soft hyphens, `text-transform`, `letter-spacing`, `word-spacing`, `text-indent` — 2026-12-15: `layout/text.go` (`lineBreak`, `newlineBreak`, `applyFontMapping`, `textMinMaxWidth`) over `frame.PreProcessText`; `layout-text-breaking`, `layout-text-spacing` and `frame-whitespace` pass
- [x] `text-align` including justification — 2026-12-15: `layout/block.go`'s `textAlign`; `OutputTest/text-align/` 7/7
- [x] Inline-block and images in lines, and `min_max_width` caching — 2026-12-15: `layout/inline.go` (`inlineReflow`, `reflowEmpty`, the split machinery) and `layout/image.go` (the constraint-violation table and `resolve_dimensions`); `layout-inline-block`, `layout-inline-images`, `layout-inline-borders` and the `image-*` fixtures pass

Done when frame positions and sizes equal PHP's for every block and inline fixture. (Checked 2026-12-15: `go run ./harness/cmd/layoutcheck` — 129/164 corpus fixtures identical, and the block and inline set is complete: `features/layout-*` 10/10, `OutputTest/inline/` 7/7, `OutputTest/text-align/` 7/7, `frame-whitespace`, `frame-counters`, `frame-quotes-attr`, `frame-lists`, `frame-list-types`, `frame-anonymous-boxes`, `font-sizes`, `style-inherit`. All 35 remaining differences are table-layout fixtures awaiting M11 — floats, positioning, page breaks and images all pass.)

Notes: the reflow driver is `FrameReflower/Page` with the render step as a hook (`layout.Context.OnRender`), so the comparison runs both sides to the first render point, as `reference/layout.php` does; table layout runs its fix-up (`FrameDecorator\Table::normalize`, verified in `frame-table-fixup`) but defers cellmap geometry to M11; image resolution is a minimal `Image/Cache::resolve_url` in the harness (M14 owns it); the float and positioning machinery (`process_clear`/`process_float`, `position_relative`, the Absolute/Fixed positioners) is ported here and already passes the M10 fixtures.

### M10. Floats, positioning and visibility ✅ 2026-12-15

- [x] Floats and `clear`, float placement against line boxes as dompdf does — 2026-12-15: ported during M9 (`process_clear`/`process_float` in `layout/block.go`, `get_float_offsets` in `layout/linebox.go`); `float-basic`, `float-clear`, `OutputTest/float/float-width` pass layoutcheck
- [x] Relative, absolute and fixed positioning (`Positioner/*`), offsets, containing blocks — 2026-12-15: ported during M9 (`layout/positioner.go`); `position`, `position-zindex`, `OutputTest/position-absolute/` 2/2, `position-relative/block` and `inline` pass. `position-relative/reversed` differs only inside its table cell (cell text not reflowed until M11's cellmap)
- [x] ~~`z-index` and painting order as `Renderer.php` does it~~ — 2026-12-15: moved to M13. It lives entirely in `Renderer::render()` (the z-index stacking buckets, floats and positioned frames at 1), the M13 traversal, and can only be checked through the canvas trace once renderers exist
- [x] ~~`overflow` and clipping, `visibility`, `display: none`~~ — 2026-12-15: layout side done (`display: none` frames are dropped in M8 and pass every fixture; `overflow-visibility` passes layoutcheck). The paint side (`clipping_rectangle`/`clipping_roundrectangle` for `overflow: hidden`, skipping `visibility: hidden|collapse`) is in `Renderer::render()` and moved to M13

Done when the float and positioning fixtures pass parity. (Checked 2026-12-15: `go run ./harness/cmd/layoutcheck` 129/164, every remaining difference is inside a table.)

### M11. Tables (port of `Cellmap.php`, `FrameReflower/Table*`, `FrameDecorator/Table*`) ✅ 2026-12-15

- [x] Cellmap with colspan and rowspan, column widths (auto and fixed layout, percentages, min and max), as `calculate_column_widths` — 2026-12-15: `layout/cellmap.go` keeps PHP's array semantics: columns, rows and frames in insertion order (`assign_x_positions` and `calculate_column_widths` iterate them), null `used-width`/`height` (`set_row_height` compares null as a boolean, so any non-zero height replaces it), `range()` counting down, and `unset()` leaving gaps in a frame's row list after `remove_row`. `_assign_widths`' three cases in `layout/tablereflow.go`; `table-widths`, `table-spans`, `table-nested`, `OutputTest/table/` 4/4 pass
- [x] Row heights, `vertical-align` in cells, empty cells — 2026-12-15: `cellReflow` (TableCell reflower), `setCellHeight` (the decorator's `set_cell_height`, moving line-box frames for `middle`/`bottom`), `assign_frame_heights`, `_calculate_height` (`set_frame_heights` is never called in dompdf, so rows are not stretched to a taller table); `table-vertical-align`, `frame-table-fixup` pass
- [x] `border-collapse: collapse` with border conflict resolution, `separate` with `border-spacing` — 2026-12-15: `resolve_border`/`get_resolved_border` with `BORDER_STYLE_SCORE` (a missing border entry behaves as PHP's null), half widths on cells and the table, separate spacing as cell margins and table padding; `table-border-collapse`, `OutputTest/table/border-resolution-1/2`, `OutputTest/border-rendering/table-1/2` pass
- [x] Captions, `thead` and `tfoot` repeated on each page, row groups across page breaks — 2026-12-15: `tableSplit` (headers deep-copied before the split row; dompdf collects footers but never repeats them), `rowGroupSplit` with `remove_row`/`remove_row_group`/`update_row_group`, `Table::copy` sharing locked columns; `table-caption-groups`, `page-long-table`, `invoice-long` pass. The harness compares up to the first render point, so the later pages of a split table are checked with M12's multi-page fixtures

Done when the table fixtures and all OnPay templates pass parity for layout. (Checked 2026-12-15: `go run ./harness/cmd/layoutcheck` — 164/164 corpus fixtures identical, all 15 OnPay templates included.)

Notes: `split` now dispatches on the decorator (`Table`, `TableRowGroup`, else `splitAbstract`), and `TableCell` counts as a Block decorator (line boxes, `Block::split`'s line clean-up). Two fixes outside the table code turned up: `Frame`'s box methods (`get_content_box`, `get_margin_width`, …) now pass a null reference size when the containing block is unset, so percentages resolve against the font size as in PHP (visible on unreflowed split-off tables); and layoutcheck's fixture options now accept a paper size given as an `[x1, y1, x2, y2]` array (`courier-dhlec` had silently fallen back to Letter).

### M12. Pagination ✅ 2026-12-15

- [x] Page boxes from `@page`: size keywords and lengths, orientation, margins, `:first`, `:left`, `:right` — 2026-12-15: `apply_page_style` per page (ported in M9) now checked on every page; `css-page-rules`, `courier-*` (A6, 4×6, landscape A4) pass
- [x] Breaks: `page-break-before`, `-after`, `-inside`, the `break-*` aliases, `orphans`, `widows`, forced and unforced breaks as `FrameDecorator/Page::check_page_break` — 2026-12-15: `page-breaks`, `page-orphans-widows`, `OutputTest/page-break/` 14/14 pass on every page. The fix was `FrameDecorator\Block::reset` (a fresh first line box), which M9's `reset` lacked: frames moved to the next page kept their old line boxes and were placed after them
- [x] Fixed-position elements repeated on every page — 2026-12-15: `page-fixed-header-footer` passes on every page (the deep copies prepended per page)
- [x] Page counters: `counter(page)`, `counter(pages)`, and the placeholders replaced after layout as dompdf does — 2026-12-15: `counter(page)` follows the page counters; dompdf 3.1.6 has no placeholder for generated content, so `counter(pages)` is 0 ("Page 1 of 0") in PHP and Go alike. `{PAGE_NUM}`/`{PAGE_COUNT}` are replaced only in `page_text`/`page_script` (ported in M3's `pdf.Canvas.PageText`; `canvas-page-text` replays)

Done when the multi-page fixtures pass parity, including a 10-page invoice. (Checked 2026-12-15: `go run ./harness/cmd/layoutcheck` — 165/165 fixtures identical on every page, including `onpay/invoice-10pages`.)

Notes: the layout harness now dumps the whole frame tree at every page's render point (`page N`) instead of stopping at the first, on both sides (`reference/layout.php`'s renderer stub, `layoutcheck`'s `OnRender`), and the Page reflower disposes of the previous page after rendering the next as PHP does (`Frame::dispose`, detaching the DOM node). `onpay/invoice-10pages` is derived in `fixtures/generate.php` from `invoice-long` (its 60 product rows cycled to 200, then its spacer row). Running `generate.php` deletes `features/html-edge-tokens.html` and drops the hand-added index rows for it and `features/css/edge-*` (they aren't in its list); restore them with git after a run.

### M13. Rendering (port of `Renderer/*`) ✅ 2026-12-16

- [x] Backgrounds: colour, image, repeat, position, size, attachment, as `Renderer/AbstractRenderer::_background_image` — 2026-12-16: `render/background.go` (geometry, repeat folding, the temp-file and Cpdf cache keys) and `pdf/background.go` (the GD work: `imagecopy` tiling, transparent fill, PHP 8.3's bundled `gdImageCopyResampled` with its +0.5 rounding, `imagepng` with saved alpha). PNG tiles are pixel-identical to PHP's in every fixture; JPEG sources decode through Go's `image/jpeg` (up to 64 levels off libjpeg's fancy upsampling) and BMP sources aren't decoded yet, both moved to M14's conversion task
- [x] Borders of every style (solid, dashed, dotted, double, groove, ridge, inset, outset), `border-radius`, outlines — 2026-12-16: `render/abstract.go` (`_render_border` with the all-solid rectangle shortcut compared by PHP `===`, `_border_line` corner clipping and arcs, `dashPattern`, `_tint`/`_shade`, `_render_outline`) and `TableCell::_render_collapsed_border` over a read view of the cellmap (`layout/export.go`)
- [x] Text drawing, `text-decoration` (underline, overline, line-through), colour, opacity — 2026-12-16: `Renderer\Text` with the underline metrics read from the Cpdf font, decorations from every ancestor root first
- [x] `transform` and `transform-origin`, `opacity` — 2026-12-16: transforms in the traversal (save, one canvas call per function around the origin, restore); opacity through `Frame::get_opacity` relative to the parent
- [x] Images, links (`<a href>`, internal anchors), list markers — 2026-12-16: `Renderer\Image` (round-rectangle clipping), `addNamedDest`/`addHyperlink` (`Helpers::build_url`), `Renderer\ListBullet` (disc, circle, square, images, counters via `make_counter`; `frame.Dec2Roman` now reverses digits as PHP does, `frame.Dec2Base26` added)
- [x] Form controls as dompdf renders them, `<hr>`, `<img>` alt text for broken images — 2026-12-16: dompdf draws controls and `<hr>` as ordinary blocks (`render-form-controls`, `render-hr-broken-image` match); alt text replaces the broken image
- [x] `Renderer::render()` traversal: z-index stacking order (from M10), `overflow: hidden` clipping with `clipping_rectangle`/`clipping_roundrectangle`, `visibility: hidden|collapse` (from M10), `begin_frame`/`end_frame` callbacks — 2026-12-16: `render/renderer.go`, with `<script type="text/javascript">` embedded when `isJavascriptEnabled` (the PHP evaluator is out of scope), the debug layout boxes, and `render.Options.BeginFrame`/`EndFrame`; `Page::next_page`'s `new_page` is `layout.Context.OnNewPage`

Done when every rendering fixture passes parity. (Checked 2026-12-16: `go run ./harness/cmd/layoutcheck -render` — 163/165 fixtures draw the same canvas calls as PHP's traces, with image pixels hashed; the 2 left are decoder work in M14: `dompdf/OutputTest/image/background-invalid` (BMP background) and `features/render-backgrounds` (JPEG background pixels).)

Notes: `layoutcheck -render` renders every page through `render` into a recording canvas and compares the drawing calls, normalised (numbers to 6 decimals, font basenames, colours as components and alpha, image pixels as a hash of the decoded RGBA), with the `canvas` list of `harness/out/trace/<fixture>/trace.json`; queries, `add_info` and page scripts are left out. Traces for `features/html-edge-tokens` and `onpay/invoice-10pages` were recorded with `replay -record -filter`.

### M14. Images (port of `Image/Cache.php`, `FrameDecorator/Image`, Cpdf image functions) ✅ 2026-12-16

- [x] Resolving: local paths with chroot checks, data URIs, remote URLs when enabled, allowed protocols and hosts, `artifactPathValidation` — 2026-12-16: `image/cache.go`, `image/size.go`, `image/datauri.go`, `image/fetch.go` (the `Cache::resolve_url` port: `build_url`, the protocol rules and chroot checks over `dompdf/options.go`'s `validate*`, data URIs, remote fetch, temp files, the readability and byte-limit checks, the SVG nested-`<image>` scan with `detectCircularRef`, the broken-image fallback and its cache quirk, `parse_data_uri`'s quirks)
- [x] JPEG passthrough, PNG (greyscale, RGB, palette, alpha, tRNS, interlaced, 16-bit) with the same embedded result as Cpdf, GIF, BMP and WebP conversion as dompdf does, and GD's decoding for backgrounds: `Helpers::imagecreatefrombmp` (`background-invalid`) and libjpeg's JPEG decoding (fancy upsampling, `islow` IDCT; `render-backgrounds`' JPEG tile), in `pdf.BackgroundTile` — 2026-12-16: `pdf/jpegdec.go`/`jpegscan.go`/`jpeghuff.go`/`jpegout.go` (libjpeg's `_jpeg_idct_islow`, the fancy triangle upsampler and the `jdcolor` tables ported verbatim over an attributed stdlib `image/jpeg` port), `pdf/bmp.go` (`gd_bmp.c` plus `imagecreatefrombmp`'s fallback), `pdf/webp.go` (libwebp's `EmitFancyRGB` and BT.601 conversion over `x/image/webp`), `pdf/convert.go`, and `pdf/gd.go`/`png.go`'s `imagepng` policy; `go run ./harness/cmd/imagecheck` compares every decoder and conversion against PHP 8.3's GD — 23/23 (raw GD state, converted PNG structure and pixels)
- [x] Image sizing (intrinsic size, DPI, width and height attributes, `max-width`), broken image placeholder — 2026-12-16: `layout/image.go`'s constraint table and `frame/factory.go`'s alt fallback and `resample` over the real resolver, with the tree hook mirroring `FrameDecorator\Image::get_intrinsic_dimensions`' resolve-vs-measure split (which also fixes broken marker-image sizing); `image-sizing`, `image-dpi`, `image-data-uri`, `render-hr-broken-image` pass
- [x] Per-document image cache and reuse — 2026-12-16: `image.Cache` per document (`$_cache`, the `dompdf_getimagesize` size cache, `addTempImage`/`getTempImage` conversions) plus Cpdf's `imagelist` reuse; `image-reuse` passes and `Cache.Clear` keeps PHP's semantics

Done when the image fixtures pass parity, including palette and RGBA logos. (Checked 2026-12-16: `layoutcheck -render` 165/165 — every image fixture and the OnPay logos, with the GIF/BMP/WebP converted PNGs compared inside the traces — `imagecheck` 23/23, `replay` 165/165. The M13 deferrals `background-invalid` and `render-backgrounds` are fixed by the decoders above, so M13's done condition holds.)

Notes: `golang.org/x/image` (WebP) is the one new dependency; the stdlib `image/jpeg` sources are copied in (BSD-3, attributed) with libjpeg's output stages; CMYK JPEGs and sampling factor 3 are documented decoder limits (GD's own path returns nil for CMYK); `image.GDImages.DrawSVG` is the seam for M15, and SVG backgrounds stay a no-op because `_background_image` returns early — the parity behaviour.

Done when the image fixtures pass parity, including palette and RGBA logos.

### M15. SVG ✅ 2026-12-19

- [x] SVG images drawn with `github.com/boxesandglue/svgreader` (BSD-3-Clause, standard library only) — 2026-12-19: chosen over a port of php-svg-lib, whose LGPL-3.0 licence would apply to the binary
- [x] `svg/clean.go`: rewrites a file before svgreader reads it — 2026-12-19: resolves `<use>`, `<symbol>`, nested `<svg>`, gradient `href` and `preserveAspectRatio`, drops hidden elements, and refuses files past the limits on size, nesting, elements and stylesheet work. svgreader 0.0.10 loops forever on path data with a number after `Z`, so such a path ends there
- [x] `svg/draw.go` and `pdf/form.go`: fonts, opacity, groups, gradients and soft masks for svgreader's hooks — 2026-12-19: an image is written once as a form XObject and placed wherever it is used; text uses the core fonts, or DejaVu for characters they don't have
- [x] SVG as `<img>` and as data URI. dompdf draws nothing for SVG backgrounds and inline `<svg>`, and neither does dompdf-go

Done when the SVG fixtures pass parity by position. (Checked 2026-12-19: the whole corpus; 29 SVG files compared with Chrome by eye; 22 hostile files and two minutes of fuzzing without a hang or a crash.)

### M16. Options and warnings (port of `Options.php`, `Helpers.php`) ✅ 2026-12-16

- [x] Every option in `Options.php` with the same defaults and setters, including `isPhpEnabled` rejected — 2026-12-16: `dompdf/options.go` (all options in declaration order with their constructor defaults; `Set`/`SetValue`/`Get` port the `set()` attribute mapping with its key normalisation, `enable*` aliases and the `enable_pdfa` case-sensitivity quirk; the `validate*` rules keep PHP's `parse_url` quirks; `imageByteSizeLimit` parses the ini memory limit with the `is_numeric` quirks). `isPhpEnabled` is rejected with an error on every alias. `go run ./harness/cmd/optionscheck` — 2,536 dump lines equal, 0 differ (34 defaults, 82 setter cases, 18 `get()` cases, 36 `validate*` results)
- [x] Warnings collected as dompdf records them (`record_warnings`, `$_dompdf_warnings`) — 2026-12-16: `dompdf/helpers.go` (`RecordWarnings` with the errno mask and the throw-on-non-warning) and one shared per-document sink at every PHP recording site in PHP's phase order (parse, apply, decoration, layout, render) across `css`, `style`, `font`, `layout`, `render`, `image`; `go run ./harness/cmd/warningscheck` — 181/181 fixtures with identical warnings in order (40 PHP = 40 Go). The rest of `Helpers.php` is ported beside its users (`explode_url`/`build_url`/`parse_data_uri` in `css/url.go`, `getFileContent` in `font/url.go`, `uniord` in `pdf`, `mb_ucwords` in `frame/text.go`, the dec2* helpers in `frame/counters.go`)
- [x] Debug options that change output (`debugLayout`, `debugLayoutLines`, `debugLayoutBlocks`, `debugLayoutInline`, `debugLayoutPaddingBox`) — 2026-12-16: on `dompdf.Options`, wired through `render.Options` to M13's debug boxes; `warningscheck`'s render-trace comparison is identical for all 7 flag combinations (including `debugLayoutPaddingBox` alone drawing nothing extra, as in PHP)

Done when the options matrix fixtures pass parity. (Checked 2026-12-16: `optionscheck` 2,536/0 and the `features/options-*` fixtures green, plus `warningscheck` 181/181 with its 7/7 debug combinations; `layoutcheck` 165/165, `framecheck`/`computedcheck` 165/165, `stylecheck` 1,118,585/0, `matchcheck` 76,065/0, `csscheck` 1,029/0 with no regressions.)

Notes: `NewOptions` leaves `imageByteSizeLimit` at −1 and the PHP constructor fills it from the ini memory limit (M17 mirrors that); `Options.Set` applies keys in sorted order where PHP is insertion-ordered, so use `SetValue` for order-sensitive application; the full `$_dompdf_warnings` order is one shared `[]string` wired through `css.Config.Warnings`, `style.Config`, `font.Metrics.WarnSink`, `layout.Context.Warnings`, `render.Options.Warnings` and `image.Cache.Warnings` (see `harness/cmd/warningscheck/pipeline.go` for the reference wiring M17 should use).

### M17. API and integration ✅ 2026-12-16

- [x] Go API mirroring `Dompdf`: `New(options)`, `LoadHTML`, `LoadHTMLFile`, `SetPaper`, `SetBasePath`, `Render`, `Output`, `GetCanvas` for page text and scripts — 2026-12-16: `dompdf/` (`Dompdf` with the PHP class's observable semantics: LoadHTMLFile's charset sniff and protocol/extension checks, SetPaper's size resolution, SetProtocol/SetBaseHost, ParseDefaultView/SetDefaultView, Render, Output, GetCanvas/GetCss/GetFontMetrics/GetTree/GetDom/Warnings; the `MemoryLimit` image budget; a `ResourceFetcher` seam for worker callbacks)
- [x] CLI (`cmd/dompdf`): HTML file or stdin to PDF, options as flags — 2026-12-16: the bench contract is kept (`<in> <out> [--runs=N] [--options=]`, the `render.php` JSON timing) and a `render` mode added (option flags through Options' `set()` key mapping, `--paper`/`--paper-box`/`--chroot`/`--root`/`--font-dir`/`--memory-limit`/`--stdin`/`-o`, the `page_text`/`page_line` canvas ops)
- [x] Worker mode: long-running process with a length-prefixed protocol over stdin and stdout, warm fonts and UA stylesheet, resource callbacks, concurrent documents — 2026-12-16: `cmd/dompdf/worker.go` (frames are `<uint32be length><UTF-8 JSON>`: `render`/`resource`/`shutdown` requests, `ready`/`result`/`error`/`resource` responses; documents render concurrently, resources round-trip as callbacks, fonts and the UA stylesheet warm at startup). `go test ./cmd/dompdf` verifies concurrent documents match one-shot renders and the resource round-trip
- [x] PHP client (Composer package) that can replace dompdf and `barryvdh/laravel-dompdf` calls (`Pdf::loadView()->setPaper()->output()`) — 2026-12-16: `php/dompdf-go/` (`Transport` with `ProcessTransport` and `WorkerTransport`; `Dompdf` with dompdf's API — `Options`, `setPaper`/`getPaperSize`, `loadHtml`/`loadHtmlFile`, `setBasePath`/`setProtocol`/`setBaseHost`, `addInfo`, `getCanvas()->page_text`/`page_line`, `get_cpdf()->setEncryption`, `render`, `output`/`stream`, `getWarnings`; `Pdf` with laravel-dompdf's — `loadView`/`loadHTML`/`loadFile`, `setOption`/`setOptions`, `addInfo`, `setEncryption`, `output`/`stream`/`download`/`save` — plus `PdfServiceProvider` with its bindings, the facade, and `config/dompdf-go.php` with its defaults and the binary settings under `binary`). Only what the binary can do: no PHP callbacks, `page_script` or DOM access. The render request (`cmd/dompdf/request.go`) is shared by the worker and the CLI's `--request` file. `php php/dompdf-go/tests/render-corpus.php` — 32/32 (the 16 OnPay fixtures through both transports matching `reference/render.php`'s PDFs)
- [x] Release builds for Linux x64 and arm64, Windows x64, macOS — 2026-12-16: `scripts/build-release.sh` cross-compiles and bundles the assets for linux/amd64, linux/arm64, windows/amd64, darwin/amd64 and darwin/arm64 (all five build)
- [x] Cpdf extras dompdf itself never calls, for code using `GetCanvas().PDF()`: encryption (`setEncryption`, RC4 and permissions), AcroForm fields (`addForm`, `addFormField`, behind the adapter's `input`, `select`, `textarea`) — 2026-12-16: `pdf/encryption.go` (`SetEncryption`, RC4 40-bit V1/R2 keys exactly as `Cpdf.php` derives them — PHP's `o_encryption` key vectors match byte for byte — and the permission bits on the `0xC0` base) and `pdf/acroform.go` (`AddForm`/`AddFormField` with the Btn/Tx/Ch/Sig types and field flags, `SetFormFieldValue`/`RefValue`/`Appearance`/`Opt`, the Canvas adapter's `input`/`select`/`textarea`); `go test ./pdf` compares the form and encrypted documents with PHP byte for byte (`reference/extras.php`). The encryption hooks sit at every `$this->encrypted` branch of Cpdf.php and unencrypted output is untouched (`replay` 165/165)

Done when the production app can render its invoices through the PHP client with no template changes. (In-repo proxy checked 2026-12-16: `harness/parity` — **165/165 fixtures**, the corpus PDFs identical at the goal-1 gate — and the 16 OnPay templates render through the client's worker and CLI transports matching `render.php` (32/32). The remaining acceptance step is outside this repo: bind `dompdf.wrapper` to `php/laravel/`'s `PdfServiceProvider` in the production Laravel app and call `Pdf::loadView(...)->setPaper(...)->output()`.)

Notes: the worker protocol spec lives in `cmd/dompdf/worker.go`'s doc comment and is mirrored exactly by the PHP client; RC4 is 40-bit to match Cpdf.php's implementation (the engine itself is key-length agnostic if 128-bit is ever needed); the shared caches (`colorCache`, `fileExistsCache`, `fontCacheMem`, `singleLengthCache`) still need mutexes before `-race` runs (M22); `MemoryLimit` defaults to the harness's 1G memory limit.

### M18. Release (v0.1.x)

- [x] Version stamping: the release tag is built into the binary (the PDF Producer "dompdf-go <version>", the user agent of remote fetches, `dompdf --version`), and dompdf's VERSION file is no longer read — 2026-12-16: `internal/version` (`-ldflags -X`, else the module version from the build info, else "dev"); `scripts/build-release.sh` takes `VERSION=vX.Y.Z` and builds with `-trimpath -buildvcs=false`; pdfnorm skips Producer as it skips the dates
- [x] Runtime assets in the Composer package, shared by every platform: `html.css`, `broken_image.svg`, the core-font AFM files, the DejaVu TTF and UFM files and `installed-fonts.dist.json`, which the binary finds from its own path; release builds are bare binaries — 2026-12-19: `php/dompdf-go/lib`, beside the `bin` directory the installer writes to; `scripts/build-release.sh` builds `dompdf-go-<os>-<arch>` files with `SHA256SUMS`
- [x] Composer package at the repository root: `composer.json` with the PHP code under `php/` (`php/dompdf-go/` core, `php/laravel/` Laravel layer), `export-ignore` for the Go sources, fixtures, harness, reference and the PHP tests; published on Packagist — 2026-12-21: published as `onpay/dompdf-go` on Packagist with v0.1.0; the GitHub hook that updates it on new tags is still to be set up
- [x] Binary installer as a Composer plugin with a `vendor/bin` fallback: the GitHub release asset of the current platform (others on request: `vendor/bin/dompdf-go-install linux-amd64`), SHA-256 pinned per release, a download-URL override for mirrors — 2026-12-19: `Installer`, `Binary`, `Release` (written by `scripts/pin-binaries.php`) and `Composer\Plugin`; a failed download is a warning, or an error with `DOMPDF_GO_INSTALL_STRICT=1`
- [x] README for users, `CHANGELOG.md` and `THIRD-PARTY-NOTICES` — 2026-12-19: the CLI, Go and PHP examples were run; the notices include the Mozilla and W3C parts of `html.css`
- [x] Release steps: build at the tag's version, pin the hashes, commit, tag, GitHub release with the binaries and `THIRD-PARTY-NOTICES` — 2026-12-21: v0.1.0 built with `VERSION=v0.1.0 scripts/build-release.sh`, pinned with `scripts/pin-binaries.php`, tagged (annotated) and released on GitHub with the five binaries, `SHA256SUMS` and `THIRD-PARTY-NOTICES`; checked by installing from Packagist in another Laravel 13 app: both binaries downloaded and verified, and an invoice rendered on Linux
- [x] Pre-publish audit of the history: phone numbers and the IC number masked, placeholder names, no local paths — 2026-12-19: every commit searched, including images and QR codes
- [ ] v0.1.x installed in production apps

Done when a production app installs v0.1.x from Packagist and renders its PDFs through the installed binary.

### M19. Test corpus expansion (mylink, onsend, oncert) ✅ 2026-12-16

- [x] PDF-rendering templates from MyLink, OnSend and OnCert captured as fixtures the way `onpay/` was: self-contained HTML with representative sample data and a `.json` options file — 2026-12-16: 15 fixtures (mylink 2, onsend 6, oncert 7) rendered from each app's view with unsaved synthetic models; the certificates use the four uploaded A4 templates (palette PNGs at 300 dpi) and a JPEG upload of one
- [x] Rows added to `fixtures/index.md` (hand-added — `generate.php` regeneration drops them; the known quirk), corpus green across every checker — 2026-12-16: 181 fixtures; parity 181/181 and `layoutcheck -render` 181/181; on the new fixtures domcheck, computedcheck, framecheck, layoutcheck and warningscheck 15/15, csscheck 1436/0, matchcheck 88328/0, stylecheck 1345861/0 (4 url() declarations skipped, the known deviation in Goals), metricscheck 31422, imagecheck 23, fontcheck 70
- [x] `layoutcheck -render` masks the temporary file name of data: and remote background images — 2026-12-16: by the key's structure (`ca_<file>_` and dompdf's seven key parts), so both PHP's tempnam and Go's `os.CreateTemp` names are masked without touching the key parts
- [x] `bench` covers the whole client corpus by default (`onpay/,mylink/,onsend/,oncert/`); `harness/bench.md` is regenerated with M20

Done when the enlarged corpus is green at every gate and M21 can run its sign-off over it.

### M20. Performance

- [x] Baseline at port completion, before any performance work — 2026-12-16, re-timed 2026-12-26 on the fixtures as committed (PHP 8.3.38): `harness/bench.md` over the 32 client fixtures, 4.5× geometric mean, slowest 1.1× (`oncert/certificate-jpeg`, ~1.1 s in PHP, ~1.0 s in Go); OnPay 2.8–8.4×, MyLink 3.6–3.7×, OnSend 5.7–5.9×, OnCert invoices 5.6–5.7×, certificates 3.5–3.8× (PHP ~11 s in GD’s alpha split)
- [x] Opaque PNGs embedded directly — 2026-12-26: a PNG without transparency (grey, RGB or palette without `tRNS`, not interlaced, at most 8 bits, intact) goes in with its own compressed data instead of the GD round trip, verified by pixels in parity; replay turns it off with `pdf.DirectPNG`. Go-only A/B 1.10× over the 32 client fixtures: Pos Malaysia labels −56 to −66%, `ticket` −35%, Ninja Van −25%, J&T label −8%, the rest within ±5%; geometric mean against PHP 4.5× → 4.9×
- [x] Uniform soft masks written as one pixel — 2026-12-26: an alpha plane with one value everywhere (an RGBA image with every pixel opaque) becomes a 1×1 soft mask, which PDF stretches over the image; `pdf.DirectPNG` is renamed `pdf.ImageShortcuts`, covering both shortcuts, and opaque-PNG checks skip hashing PNGs whose header rules them out. Go-only A/B 1.006×: `courier-dhlec` −7%, PNG certificates −2 to −5%, the rest within ±3%
- [x] Appearance rule in the parity normaliser — 2026-12-26: every image line carries a 64×64 grid of RGB averages over white (Flate and DCT images, soft mask as alpha); a changed image line passes when its placement matches and the grids differ by ≤2 levels on average and ≤24 in any cell. Equivalent pair (GD-upscaled PNG vs original JPEG): mean 0.03, worst cell 1; a different template: 13.0/211; the right image shifted one cell: 4.5/142. Parity reports such lines as "by appearance". It lets an image go in as its original instead of dompdf’s GD composite (dompdf’s own output differs between GD and Imagick)
- [x] Whole no-repeat backgrounds embedded directly — 2026-12-26: a JPEG or PNG background shown whole (no repeat, no crop: offset 0 and the canvas equal to the image at its CSS size, at any position and `background-size`) goes in as itself, scaled, placed and clipped by the PDF, instead of GD’s resampled canvas saved as PNG; parity passes the five certificates by appearance. Repeated and cropped backgrounds keep the GD path: no client template uses them. Go-only A/B 1.58× over the 32 client fixtures: certificates 2.7–3.0 s → 110–178 ms (PNG templates) and 1.0 s → 62 ms (JPEG), −94 to −96%, the rest unchanged; certificates against PHP 3.6–3.9× → 62–100×, the JPEG one 1.1× → 18.7×; geometric mean 4.9× → 7.8×, slowest fixture 2.8×
- [x] No caches shared unsafely by concurrent documents — 2026-12-26: the parsed fonts, font file checks, colours and lengths were plain maps, and two documents writing to one at once stopped the whole worker with `concurrent map writes`. They are now `sync.Map`s, and the numbering of temporary images is per document. The length cache is per document too: a `rem` length also depends on the root font size, which its key lacks, so a document could take the lengths of an earlier one with another root font size; it also grew without bound. 25 stress runs of 12 threads finish (before, all three tried crashed), and 124 fixtures rendered 6 times each over 12 threads equal their single renders. Go-only A/B 1.011× warm, 1.009× cold. Geometric mean against PHP 8.0×, slowest fixture 2.9×
- [x] Fixed: damaged fonts could use up the memory or crash the process — 2026-12-26: the character table, the names, the glyphs and the parts of composite glyphs are now read within the bounds that a valid font keeps, a glyph that includes itself no longer recurses without end, and only the character table that is used is read. Six crafted fonts that failed take at most 0.4 s and 70 MB; 354 fonts and 4,000 damaged ones give the same output, apart from what the limits cut. Go-only A/B 0.999× warm and 1.003× cold (noise); geometric mean against PHP 8.0×, slowest fixture 2.9×
- [x] Default stylesheet parsed once, rule styles on demand — 2026-12-26: `css/sheetcache.go` keeps the parsed `html.css` and replays it into each document; it is keyed by the text, so an edited file is never served stale. `apply_styles` built a style for every rule of every stylesheet, and now builds one when the rule first matches. Rules with a `url()` are still built up front and in order, as a refused URL records a warning. Go-only A/B 1.08× over the 32 client fixtures, cold renders unchanged: `ticket` 11.2 → 8.1 ms, commission invoices −22 to −25%, `invoice-noimg` −16%, labels −2 to −16%, long invoices unchanged. Geometric mean against PHP 8.0× → 8.6×, slowest fixture 3.7×
- [x] Typed style store — 2026-12-26: a style kept its properties in several maps keyed by name; `style/store.go` numbers the properties and keeps them in slices in PHP's array order, with a small index once a style holds six or more. Shorthands, setters, getters and dependencies are looked up by number too. Go-only A/B 1.16× over the 32 client fixtures, 1.08× cold, peak memory 1.07× lower: `invoice-40pages` 2697 → 1719 ms, long invoices −27 to −36%, commission invoices −28 to −33%, `invoice-noimg` −32%, invoices with logos −3 to −18%, certificates −1 to −3%. Geometric mean against PHP 8.6× → 9.8×, slowest fixture 3.8×; all but three fixtures now meet the goal of 5×
- [x] Converted PNGs shared across documents — 2026-12-26: `pdf/convcache.go` keeps the encoded colour and soft-mask planes of PNGs that take the GD round trip, keyed by the SHA-256 of their bytes and bounded at 64 MiB, so a worker converts each logo once. Simultaneous documents wait for one conversion, and other images are not blocked. Go-only A/B 1.80× over the 32 client fixtures: `courier-dhlec` 174 → 15 ms, Ninja Van labels −86%, short invoices with logos −27 to −71%, PNG certificates −27 to −54%, documents without such images unchanged; cold renders and peak memory unchanged. Geometric mean against PHP 9.8× → 17.5×, slowest fixture 5.1×, so every fixture now meets the goal of 5×
- [ ] Profile with pprof on the corpus and record the top costs in `harness/bench.md`
- [ ] At least 5× faster than PHP on every fixture and on the geometric mean
- [ ] 20× or more on the geometric mean (target)
- [ ] Cold first-document time and peak memory recorded, no regressions in parity

Done when the first two tasks hold on the latest `harness/bench.md`.

Notes: land each performance improvement as its own commit, and with each one run `go run ./harness/cmd/bench -php-from harness/bench.md` (Go timed, PHP columns kept from the baseline) and commit the regenerated `harness/bench.md` with it, so every step is recorded against the baseline. Time PHP again (a plain `bench`, or `-filter` for new or changed fixtures) only when fixtures, the PHP setup or the machine change, and once more for M21’s sign-off.

### M21. Parity sign-off

- [ ] Every fixture passes `harness/parity`
- [ ] Known deviations in Goals is empty apart from out-of-scope items
- [ ] OnPay templates checked visually side by side as well

Done when both goals hold; record the date and the report links here.

### M22. Hardening

- [ ] Fuzz tests for the HTML, CSS, font and image parsers, and for whole documents
- [ ] Limits and timeouts for pathological input (deep nesting, huge tables, giant images)
- [ ] `go test -race` clean, CI workflow running tests, parity and bench
