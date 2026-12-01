<?php
namespace App;

const VERSION = 3;

/**
 * Decodes frames.
 */
abstract class Decoder implements Source
{
    public const MAX = 8;
    private int $depth = 0;
    public static ?string $name = null;

    /** Decodes bytes. */
    public function decode(string $bytes, int $off = 0): ?Frame
    {
        $s = "}{ $bytes";
        $t = <<<EOT
        } function fake() {
        EOT;
        # hash comment {
        return null;
    }

    protected static function helper() { return 1; }

    public function testDecodes() {}
}

interface Source { public function next(): Frame; }

trait Loggable { public function log($m) {} }

enum Mode { case Fast; }

function top_level(int $x): int { return $x; }
