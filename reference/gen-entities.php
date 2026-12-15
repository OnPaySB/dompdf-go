<?php

/**
 * Generates html/entity_names.go, the named character reference set of
 * masterminds/html5's Entities.php, for the html package's entity decoding.
 *
 * Usage: php gen-entities.php
 */

require __DIR__ . '/vendor/autoload.php';

$p = new ReflectionProperty(Masterminds\HTML5\Entities::class, 'byName');
$p->setAccessible(true);
$map = $p->getValue();
$names = array_keys($map);
sort($names, SORT_STRING);

$go = "// Code generated from masterminds/html5's Entities.php by reference/gen-entities.php. DO NOT EDIT.\n\npackage html\n\n// entityNames is the key set of Entities::\$byName: masterminds' named character references,\n// without their semicolons. The lookup is exact: `&name;` decodes only for these names.\nvar entityNames = map[string]bool{\n";
foreach ($names as $n) {
    $go .= "\t\"" . addslashes($n) . "\": true,\n";
}
$go .= "}\n";

file_put_contents(__DIR__ . '/../html/entity_names.go', $go);
echo count($names), " names written\n";
