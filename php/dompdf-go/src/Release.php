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
    public const string VERSION = '0.1.2';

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
        'darwin-amd64' => '236516979a9b2949f5bfd59942f70b0ae36a41adf866c79d0f3d090dcc33b8f1',
        'darwin-arm64' => '6f21dcc75658a644ced4c6705471658817cc5705c4db2976ec968aac4b44a8dd',
        'linux-amd64' => 'c3c95873e9ee3012458275a59aa3fd9f71293db2a7e4b4ef32d94309ee4d2cbf',
        'linux-arm64' => 'dcfc570c3806bf046c71138e580517df924b4d50c567e6124c0acefb030ed014',
        'windows-amd64' => 'cce7859093f368f1ae25c41de9ac97ee9b9de092b88d6adc6940f2117787713b',
    ];
}
