<?php

return [

    /*
    |--------------------------------------------------------------------------
    | Warnings
    |--------------------------------------------------------------------------
    |
    | When enabled, rendering throws an exception listing the warnings from
    | the render (missing images, unsupported CSS and so on) instead of
    | ignoring them.
    |
    */

    'show_warnings' => false,

    /*
    |--------------------------------------------------------------------------
    | Public Path
    |--------------------------------------------------------------------------
    |
    | The base path relative URLs in the HTML resolve against. When null,
    | the application's public directory is used.
    |
    */

    'public_path' => null,

    /*
    |--------------------------------------------------------------------------
    | Convert Entities
    |--------------------------------------------------------------------------
    |
    | Replaces the € and £ signs with HTML entities before rendering. Turn it
    | off if your font has glyphs for them, as DejaVu Sans lacks the
    | converted ones.
    |
    */

    'convert_entities' => true,

    /*
    |--------------------------------------------------------------------------
    | Disk
    |--------------------------------------------------------------------------
    |
    | The filesystem disk save() writes to. When null, the path given to
    | save() is written on the local filesystem.
    |
    */

    'disk' => null,

    /*
    |--------------------------------------------------------------------------
    | Dompdf Options
    |--------------------------------------------------------------------------
    |
    | The dompdf options every document starts with, passed to the binary.
    | They are the defaults of barryvdh/laravel-dompdf. The font directories
    | must exist and be writable; the chroot limits the local files a
    | document may read.
    |
    */

    'options' => [
        'font_dir' => storage_path('fonts'),
        'font_cache' => storage_path('fonts'),
        'temp_dir' => sys_get_temp_dir(),
        'chroot' => realpath(base_path()),
        'allowed_protocols' => [
            'data://' => ['rules' => []],
            'file://' => ['rules' => []],
            'http://' => ['rules' => []],
            'https://' => ['rules' => []],
        ],
        'artifactPathValidation' => null,
        'log_output_file' => null,
        'enable_font_subsetting' => false,
        'pdf_backend' => 'CPDF',
        'default_media_type' => 'screen',
        'default_paper_size' => 'a4',
        'default_paper_orientation' => 'portrait',
        'default_font' => 'serif',
        'dpi' => 96,
        'enable_php' => false,
        'enable_javascript' => true,
        'enable_remote' => false,
        'allowed_remote_hosts' => null,
        'font_height_ratio' => 1.1,
        'enable_html5_parser' => true,
    ],

    /*
    |--------------------------------------------------------------------------
    | Binary
    |--------------------------------------------------------------------------
    |
    | The dompdf-go binary: its path (null for the one Composer installed),
    | whether to keep a warm worker process instead of starting one per
    | document, and extra flags such as --root, --font-dir or --memory-limit.
    |
    */

    'binary' => [
        'path' => env('DOMPDF_GO_BIN'),
        'worker' => env('DOMPDF_GO_WORKER', true),
        'flags' => [],
    ],

];
