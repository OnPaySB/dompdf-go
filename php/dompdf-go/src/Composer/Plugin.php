<?php

namespace Onpay\DompdfGo\Composer;

use Composer\Composer;
use Composer\EventDispatcher\EventSubscriberInterface;
use Composer\IO\IOInterface;
use Composer\Plugin\PluginInterface;
use Composer\Script\ScriptEvents;
use Onpay\DompdfGo\Installer;
use Onpay\DompdfGo\Release;
use RuntimeException;
use Throwable;

/**
 * Installs the binary for the current platform after `composer install` and
 * `composer update`. When that fails, Composer goes on with a warning, or
 * stops if DOMPDF_GO_INSTALL_STRICT=1 is set, so a deployment fails there and
 * not at its first PDF.
 */
class Plugin implements EventSubscriberInterface, PluginInterface
{
    protected Composer $composer;
    protected IOInterface $io;

    /**
     * The installer is created later, in installBinary(): an update replaces
     * this package's files after the plugin is activated, and Release must be
     * the new one.
     */
    public function activate(Composer $composer, IOInterface $io): void
    {
        $this->composer = $composer;
        $this->io = $io;
    }

    public function deactivate(Composer $composer, IOInterface $io): void {}

    public function uninstall(Composer $composer, IOInterface $io): void {}

    /**
     * @return array<string, string>
     */
    public static function getSubscribedEvents(): array
    {
        return [
            ScriptEvents::POST_INSTALL_CMD => 'installBinary',
            ScriptEvents::POST_UPDATE_CMD => 'installBinary',
        ];
    }

    public function installBinary(): void
    {
        // Removing the package fires the event too, when its files are gone
        if ($this->composer->getRepositoryManager()->getLocalRepository()->findPackage('onpay/dompdf-go', '*') === null) {
            return;
        }

        $downloader = $this->composer->getLoop()->getHttpDownloader();
        $installer = new Installer(
            $this->composer->getConfig()->get('cache-dir') . '/dompdf-go',
            fn (string $url): string => (string) $downloader->get($url)->getBody(),
        );

        try {
            $path = $installer->install();
            $how = match ($installer->source()) {
                'download' => 'downloaded and verified',
                'cache' => 'copied from the Composer cache',
                default => null,
            };

            // An up-to-date binary is reported only in verbose mode, as it is on every install
            if ($how === null) {
                $this->io->write("dompdf-go: the binary is up to date at {$path}", true, IOInterface::VERBOSE);
            } else {
                $this->io->write(sprintf('<info>dompdf-go: the %s binary for %s is installed (%s)</info>', Release::VERSION, Installer::platform(), $how));
            }
        } catch (Throwable $e) {
            if (filter_var(getenv('DOMPDF_GO_INSTALL_STRICT'), FILTER_VALIDATE_BOOL)) {
                throw new RuntimeException('dompdf-go: ' . $e->getMessage(), 1, $e);
            }

            $this->io->writeError('<warning>dompdf-go: ' . $e->getMessage() . '</warning>');
            $this->io->writeError('<warning>dompdf-go: run vendor/bin/dompdf-go-install to try again.</warning>');
        }
    }
}
