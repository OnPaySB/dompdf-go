<?php

namespace Onpay\DompdfGo;

/**
 * The release of the binary this package works with. Written by
 * scripts/pin-binaries.php when the binaries of a release are built.
 */
class Release
{
    /**
     * The version of the binary.
     */
    public const string VERSION = '0.1.0';

    /**
     * The GitHub repository whose releases hold the binaries.
     */
    public const string REPOSITORY = 'onpaysb/dompdf-go';

    /**
     * The SHA-256 of the binary for each platform, empty until the first
     * release is pinned.
     *
     * @var array<string, string>
     */
    public const array BINARIES = [
    ];
}
