<?php

namespace Onpay\DompdfGo;

use Closure;
use RuntimeException;

/**
 * Installs the binary of this package's release. It comes from the GitHub
 * release, or from the directory or URL in DOMPDF_GO_DOWNLOAD_URL, and is
 * installed only when its SHA-256 is the one pinned in Release.
 */
class Installer
{
    /**
     * How the last install() got the binary: kept (already up to date), cache
     * or download.
     */
    protected string|null $source = null;

    /**
     * @param string|null $cacheDirectory where downloads are kept for the next install
     * @param Closure|null $fetch function (string $url): string, to download with another HTTP client
     */
    public function __construct(
        protected string|null $cacheDirectory = null,
        protected Closure|null $fetch = null,
    ) {}

    /**
     * Installs the binary for a platform, by default the one PHP runs on, and
     * returns its path. A binary that is already up to date is kept.
     */
    public function install(string|null $platform = null): string
    {
        $platform ??= static::platform();
        $this->source = null;
        if (Release::BINARIES === []) {
            throw new RuntimeException('This development version has no binaries to install. Build one with `go build ./cmd/dompdf` and set DOMPDF_GO_BIN to its path.');
        }

        $expected = Release::BINARIES[$platform] ?? null;
        if ($expected === null) {
            throw new RuntimeException("There is no binary for {$platform}. Available: " . implode(', ', array_keys(Release::BINARIES)) . '.');
        }

        $path = Binary::directory() . DIRECTORY_SEPARATOR . Binary::name($platform);
        if ($this->matches($path, $expected)) {
            $this->source = 'kept';

            return $path;
        }

        $asset = static::asset($platform);
        $cached = $this->cacheDirectory === null ? null : $this->cacheDirectory . '/' . Release::VERSION . '/' . $asset;
        if ($cached !== null && $this->matches($cached, $expected)) {
            $this->write($path, (string) file_get_contents($cached));
            $this->source = 'cache';

            return $path;
        }

        $bytes = $this->download($asset);
        $actual = hash('sha256', $bytes);
        if (!hash_equals($expected, $actual)) {
            throw new RuntimeException("The checksum of {$asset} is wrong: expected {$expected}, got {$actual}.");
        }

        $this->write($path, $bytes);
        $this->source = 'download';
        if ($cached !== null) {
            try {
                $this->write($cached, $bytes);
            } catch (RuntimeException) {
                // The cache only saves a download
            }
        }

        return $path;
    }

    /**
     * How the last install() got the binary: kept, cache or download, or null
     * when it failed.
     */
    public function source(): string|null
    {
        return $this->source;
    }

    /**
     * The platform PHP runs on, named as Go does (linux-amd64).
     */
    public static function platform(): string
    {
        $os = match (PHP_OS_FAMILY) {
            'Linux' => 'linux',
            'Darwin' => 'darwin',
            'Windows' => 'windows',
            default => strtolower(PHP_OS_FAMILY),
        };
        $machine = strtolower(php_uname('m'));
        $arch = match ($machine) {
            'x86_64', 'amd64', 'x64' => 'amd64',
            'aarch64', 'arm64' => 'arm64',
            default => $machine,
        };

        return "{$os}-{$arch}";
    }

    /**
     * The file of a platform's binary in a release.
     */
    public static function asset(string $platform): string
    {
        return "dompdf-go-{$platform}" . (str_starts_with($platform, 'windows') ? '.exe' : '');
    }

    protected function matches(string $path, string $sha256): bool
    {
        return is_file($path) && hash_file('sha256', $path) === $sha256;
    }

    protected function download(string $asset): string
    {
        $source = getenv('DOMPDF_GO_DOWNLOAD_URL') ?: 'https://github.com/' . Release::REPOSITORY . '/releases/download/v' . Release::VERSION;
        $location = rtrim($source, '/\\') . '/' . $asset;

        if ($this->fetch !== null && preg_match('{^https?://}i', $location)) {
            return ($this->fetch)($location);
        }

        $context = stream_context_create(['http' => ['user_agent' => 'dompdf-go-installer', 'timeout' => 120]]);
        $bytes = @file_get_contents($location, false, $context);
        if ($bytes === false) {
            throw new RuntimeException("Cannot download {$location}: " . (error_get_last()['message'] ?? 'unknown error'));
        }

        return $bytes;
    }

    /**
     * Writes an executable through a temporary file, so it is never seen half
     * written.
     */
    protected function write(string $path, string $bytes): void
    {
        $directory = dirname($path);
        if (!is_dir($directory) && !@mkdir($directory, 0755, true) && !is_dir($directory)) {
            throw new RuntimeException("Cannot create {$directory}.");
        }

        $temporary = $path . '.' . bin2hex(random_bytes(4)) . '.tmp';
        if (@file_put_contents($temporary, $bytes) !== strlen($bytes) || !@chmod($temporary, 0755) || !@rename($temporary, $path)) {
            @unlink($temporary);

            throw new RuntimeException("Cannot write {$path}. If a worker is running it, stop the worker and try again.");
        }
    }
}
