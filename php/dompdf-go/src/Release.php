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
        'darwin-amd64' => '0c10150e3cd3fbee15b0c3cc425d451b31e9b50b4c95b938f85aaa8ab770801e',
        'darwin-arm64' => '36f96a35f2a1ebfface2cfbebac49ae09cb7e5a0950daee4f64d6fc4c2926b68',
        'linux-amd64' => 'a13e1085e81d6881cb859aff0c04243debb77bd05bc712b8bd8928f1584f1a90',
        'linux-arm64' => 'f8bbb60c0bf9377c292a2ff5bca430afdc0d80d41cd3753746c0b8037f300f75',
        'windows-amd64' => 'c7a06148aa84e65c21881f21a2f1b5f9f1cdb3f45361f049ece09c6ef5825a5f',
    ];
}
