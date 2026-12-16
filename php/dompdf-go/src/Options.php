<?php

namespace Onpay\DompdfGo;

use BadMethodCallException;

/**
 * Dompdf options, with the key mapping of Dompdf\Options: set() and get()
 * accept snake case, camel case and the enable_* aliases, and the setX(),
 * getX() and isX() accessors work too. The binary applies the values with
 * dompdf's own validation; get() falls back to dompdf's defaults for the
 * options that don't depend on the installation.
 */
class Options
{
    /**
     * The set() and get() names that map to a different property.
     */
    protected const array ALIASES = [
        'enablePhp' => 'isPhpEnabled',
        'enableRemote' => 'isRemoteEnabled',
        'enablePdfA' => 'isPdfAEnabled',
        'enableJavascript' => 'isJavascriptEnabled',
        'enableHtml5Parser' => 'isHtml5ParserEnabled',
        'enableFontSubsetting' => 'isFontSubsettingEnabled',
    ];

    /**
     * dompdf's defaults, except the ones that depend on the installation.
     */
    protected const array DEFAULTS = [
        'artifactPathValidation' => null,
        'logOutputFile' => '',
        'defaultMediaType' => 'screen',
        'defaultPaperSize' => 'letter',
        'defaultPaperOrientation' => 'portrait',
        'defaultFont' => 'serif',
        'dpi' => 96,
        'fontHeightRatio' => 1.1,
        'isPhpEnabled' => false,
        'isRemoteEnabled' => false,
        'allowedRemoteHosts' => null,
        'isPdfAEnabled' => false,
        'isJavascriptEnabled' => true,
        'isHtml5ParserEnabled' => true,
        'isFontSubsettingEnabled' => true,
        'debugPng' => false,
        'debugKeepTemp' => false,
        'debugCss' => false,
        'debugLayout' => false,
        'debugLayoutLines' => true,
        'debugLayoutBlocks' => true,
        'debugLayoutInline' => true,
        'debugLayoutPaddingBox' => true,
        'pdfBackend' => 'CPDF',
        'pdflibLicense' => '',
    ];

    /**
     * The options set so far, by property name.
     */
    protected array $attributes = [];

    public function __construct(array|null $attributes = null)
    {
        if ($attributes !== null) {
            $this->set($attributes);
        }
    }

    /**
     * Sets one option, or several from an array (Options::set).
     */
    public function set(array|string $attributes, mixed $value = null): self
    {
        if (!is_array($attributes)) {
            $attributes = [$attributes => $value];
        }

        foreach ($attributes as $key => $item) {
            $this->attributes[static::property($key)] = $item;
        }

        return $this;
    }

    /**
     * Returns an option (Options::get).
     */
    public function get(string $key): mixed
    {
        $property = static::property($key);

        return array_key_exists($property, $this->attributes)
            ? $this->attributes[$property]
            : static::DEFAULTS[$property] ?? null;
    }

    /**
     * Returns the options set so far, as sent to the binary. It rejects
     * isPhpEnabled whatever the value, so one that is off is left out.
     */
    public function toArray(): array
    {
        $attributes = $this->attributes;
        if (empty($attributes['isPhpEnabled'])) {
            unset($attributes['isPhpEnabled']);
        }

        return $attributes;
    }

    /**
     * Handles the setX(), getX() and isX() accessors of Dompdf\Options.
     */
    public function __call(string $method, array $parameters): mixed
    {
        if (str_starts_with($method, 'set') && count($parameters) === 1) {
            return $this->set(lcfirst(substr($method, 3)), $parameters[0]);
        }

        if (str_starts_with($method, 'get') && $parameters === []) {
            return $this->get(lcfirst(substr($method, 3)));
        }

        if (str_starts_with($method, 'is') && $parameters === []) {
            return (bool) $this->get($method);
        }

        throw new BadMethodCallException("Method [{$method}] does not exist on Options.");
    }

    /**
     * Maps an option name to its property, as Options::set does.
     */
    protected static function property(string $key): string
    {
        $name = lcfirst(str_replace(' ', '', ucwords(str_replace('_', ' ', $key))));

        return static::ALIASES[$name] ?? $name;
    }
}
