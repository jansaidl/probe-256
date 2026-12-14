<?php

header('Content-Type: text/plain; charset=utf-8');

$raw = ini_get('session.upload_progress.enabled');
$enabled = filter_var($raw, FILTER_VALIDATE_BOOLEAN);

echo 'session.upload_progress.enabled = ' . ($enabled ? 'On' : 'Off') . PHP_EOL;
echo 'raw ini_get value: ' . var_export($raw, true) . PHP_EOL;
echo 'loaded php.ini: ' . (php_ini_loaded_file() ?: '(none)') . PHP_EOL;
echo 'additional ini files: ' . (php_ini_scanned_files() ?: '(none)') . PHP_EOL;
