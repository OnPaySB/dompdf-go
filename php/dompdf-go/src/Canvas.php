<?php

namespace Onpay\DompdfGo;

/**
 * The canvas of a Dompdf document (Dompdf\Adapter\CPDF), for what the binary
 * draws after rendering: page_text() and page_line() go on every page, and
 * setEncryption() applies before output. get_cpdf() returns the canvas, so
 * `$canvas->get_cpdf()->setEncryption(...)` works as with CPDF.
 */
class Canvas
{
    /**
     * The page_text and page_line operations, in call order.
     */
    protected array $operations = [];

    /**
     * The setEncryption arguments, or null for no encryption.
     */
    protected array|null $encryption = null;

    public function __construct(protected Dompdf $dompdf) {}

    /**
     * Writes text on every page (CPDF::page_text). The font comes from
     * getFontMetrics()->getFont(), or is a family name.
     */
    public function page_text(float $x, float $y, string $text, array|string $font, float $size, array $color = [0, 0, 0], float $word_space = 0.0, float $char_space = 0.0, float $angle = 0.0): void
    {
        $this->operations[] = ['page_text', $x, $y, $text, $font, $size, $color, $word_space, $char_space, $angle];
        $this->dompdf->invalidate();
    }

    /**
     * Draws a line on every page (CPDF::page_line).
     */
    public function page_line(float $x1, float $y1, float $x2, float $y2, array $color, float $width, array $style = []): void
    {
        $this->operations[] = ['page_line', $x1, $y1, $x2, $y2, $color, $width, $style];
        $this->dompdf->invalidate();
    }

    /**
     * Adds a document information entry (CPDF::add_info).
     */
    public function add_info(string $label, string $value): void
    {
        $this->dompdf->addInfo($label, $value);
    }

    /**
     * Returns the canvas width in points (CPDF::get_width).
     */
    public function get_width(): float
    {
        $size = $this->dompdf->getPaperSize();

        return $size[2] - $size[0];
    }

    /**
     * Returns the canvas height in points (CPDF::get_height).
     */
    public function get_height(): float
    {
        $size = $this->dompdf->getPaperSize();

        return $size[3] - $size[1];
    }

    /**
     * Returns the object that takes setEncryption (CPDF::get_cpdf).
     */
    public function get_cpdf(): self
    {
        return $this;
    }

    /**
     * Encrypts the document (Cpdf::setEncryption). The permissions are
     * "print", "modify", "copy" and "add".
     */
    public function setEncryption(string $userPass = '', string $ownerPass = '', array $pc = []): void
    {
        $this->encryption = ['password' => $userPass, 'owner_password' => $ownerPass, 'permissions' => array_values($pc)];
        $this->dompdf->invalidate();
    }

    /**
     * Returns the operations and encryption for the render request.
     *
     * @internal
     */
    public function toRequest(): array
    {
        $request = ['canvas' => $this->operations];
        if ($this->encryption !== null) {
            $request['encryption'] = $this->encryption;
        }

        return $request;
    }
}
