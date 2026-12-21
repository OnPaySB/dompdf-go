<?php

namespace Onpay\DompdfGo;

use RuntimeException;

/**
 * Finds the dompdf-go binary.
 */
class Binary
{
    /**
     * Returns the given path or command, else DOMPDF_GO_BIN, else the binary
     * the installer put in this package, else the one on PATH.
     */
    public static function locate(string|null $path = null): string
    {
        $given = $path ?: getenv('DOMPDF_GO_BIN');
        if ($given) {
            return $given;
        }

        $name = static::name(Installer::platform());
        $directories = [static::directory()];
        foreach (explode(PATH_SEPARATOR, (string) getenv('PATH')) as $directory) {
            // Windows allows quotes around the directories of PATH
            $directories[] = trim($directory, '"');
        }

        foreach (array_filter($directories) as $directory) {
            $file = rtrim($directory, '/\\') . DIRECTORY_SEPARATOR . $name;
            if (is_file($file)) {
                return $file;
            }
        }

        throw new RuntimeException('The dompdf-go binary is not installed. Run vendor/bin/dompdf-go-install, or set DOMPDF_GO_BIN to its path.');
    }

    /**
     * The directory the installer puts the binary in. The binary finds its
     * runtime assets in the lib directory next to it.
     */
    public static function directory(): string
    {
        return dirname(__DIR__) . DIRECTORY_SEPARATOR . 'bin';
    }

    /**
     * The file name of the binary on a platform such as linux-amd64.
     */
    public static function name(string $platform): string
    {
        return 'dompdf-go' . (str_starts_with($platform, 'windows') ? '.exe' : '');
    }
}
