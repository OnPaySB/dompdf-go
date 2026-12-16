<?php

/**
 * Reference for the Cpdf extras dompdf never calls: encryption and AcroForm.
 *
 * Builds two small documents through the pinned Cpdf with a fixed file
 * identifier (so the output is deterministic) and writes them beside this
 * script's out directory, plus a JSON file of the RC4 key-derivation vectors
 * (O, U, file key) that the Go test compares against.
 *
 * Usage: php reference/extras.php <out-dir> [font-afm]
 *
 * The Go side reproduces the same documents in pdf/extras_test.go; the two
 * must match byte for byte once the file identifier is fixed.
 */

require __DIR__ . '/vendor/autoload.php';

use Dompdf\Cpdf;

$outDir = $argv[1] ?? (__DIR__ . '/../out');
$fontAfm = $argv[2] ?? (__DIR__ . '/vendor/dompdf/dompdf/lib/fonts/Helvetica.afm');
@mkdir($outDir, 0777, true);

// A fixed 16 byte file identifier (32 hex chars) for deterministic output.
$fixedId = '0123456789abcdef0123456789abcdef';

function makeDoc(): Cpdf
{
    // [x0, y0, x1, y1] media box, matching pdf.New's default page.
    return new Cpdf([0, 0, 612, 792], false, '', '');
}

// --- Document 1: AcroForm, no encryption -------------------------------
$form = makeDoc();
$form->fileIdentifier = $fixedId;
$form->selectFont($fontAfm);
$form->addForm(0, false);
$text = $form->addFormField(Cpdf::ACROFORM_FIELD_TEXT, 'fullname', 100, 700, 300, 715,
    Cpdf::ACROFORM_FIELD_TEXT_MULTILINE, 12.0, [0, 0, 0]);
$form->setFormFieldValue($text, 'Ada Lovelace');
$choice = $form->addFormField(Cpdf::ACROFORM_FIELD_CHOICE, 'colour', 100, 650, 300, 665,
    Cpdf::ACROFORM_FIELD_CHOICE_COMBO, 10.0, [0, 0, 0]);
$form->setFormFieldOpt($choice, ['red', 'green', 'blue']);
file_put_contents($outDir . '/extras-form.pdf', $form->output(true));

// --- Document 2: encryption + a form field ----------------------------
$enc = makeDoc();
$enc->fileIdentifier = $fixedId;
$enc->selectFont($fontAfm);
$enc->setEncryption('userpw', 'ownerpw', ['print', 'copy']);
$enc->addForm(0, false);
$secret = $enc->addFormField(Cpdf::ACROFORM_FIELD_TEXT, 'secret', 100, 700, 300, 715, 0, 12.0, [0, 0, 0]);
$enc->setFormFieldValue($secret, 'top secret');
file_put_contents($outDir . '/extras-enc.pdf', $enc->output(true));

// --- Crypto vectors: O, U and the file key of document 2 --------------
// Re-run the o_encryption 'keys' step in isolation to expose the values that
// the Go side must reproduce for the same passwords and file identifier.
$pad = chr(0x28) . chr(0xBF) . chr(0x4E) . chr(0x5E) . chr(0x4E) . chr(0x75) . chr(0x8A) . chr(0x41)
    . chr(0x64) . chr(0x00) . chr(0x4E) . chr(0x56) . chr(0xFF) . chr(0xFA) . chr(0x01) . chr(0x08)
    . chr(0x2E) . chr(0x2E) . chr(0x00) . chr(0xB6) . chr(0xD0) . chr(0x68) . chr(0x3E) . chr(0x80)
    . chr(0x2F) . chr(0x0C) . chr(0xA9) . chr(0xFE) . chr(0x64) . chr(0x53) . chr(0x69) . chr(0x7A);

$uPass = 'userpw';
$oPass = 'ownerpw';
$p = bindec('11000000') + 4 + 16; // print + copy
$owner = $oPass . substr($pad, 0, max(0, 32 - strlen($oPass)));
$user = $uPass . substr($pad, 0, max(0, 32 - strlen($uPass)));

$md5 = function ($s) { return md5($s, true); };
$okey = substr($md5($owner), 0, 5);
$enc2 = new Cpdf([0, 0, 612, 792], false, '', '');
$ref = new ReflectionMethod(Cpdf::class, 'ARC4_init');
$ref->invoke($enc2, $okey);
$arc4 = new ReflectionMethod(Cpdf::class, 'ARC4');
$ovalue = $arc4->invoke($enc2, $user);

$tmp = $md5($user . $ovalue . chr($p) . chr(255) . chr(255) . chr(255) . hex2bin($fixedId));
$ukey = substr($tmp, 0, 5);
$ref->invoke($enc2, $ukey);
$uvalue = $arc4->invoke($enc2, $pad);

file_put_contents($outDir . '/extras-crypto.json', json_encode([
    'fileIdentifier' => $fixedId,
    'p' => $p,
    'O' => bin2hex($ovalue),
    'U' => bin2hex($uvalue),
    'key' => bin2hex($ukey),
], JSON_PRETTY_PRINT));

echo "wrote extras-form.pdf, extras-enc.pdf, extras-crypto.json to $outDir\n";
