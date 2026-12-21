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
    public const string VERSION = '0.1.1';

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
        'darwin-amd64' => '7ef9def6f32234609ce8ac2e7bbc9e5c24286fb4107db95de5ed8ae3a34b18ed',
        'darwin-arm64' => '3862fa943ba3024a0dbd59f9af61266c4db819aed8b8277ab57fcdc17e2e2fdd',
        'linux-amd64' => 'cd289e377b3cd2289ffe0621428218f82beaa9c71fbfb20ca2082d369db8977a',
        'linux-arm64' => 'e6f598e4a71f182da74fe857c1176f6f0a337b3167e033e46d31823c8fb7e77c',
        'windows-amd64' => '4ec808e648e0c778a8e40e35c75a3bdf6d0689e379d2da54f6a0ea26ff7dd743',
    ];
}
