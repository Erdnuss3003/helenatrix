<?php
$op = json_decode(file_get_contents('/data/.restore/operation.json'), true, 512, JSON_THROW_ON_ERROR);
$op['status'] = $argv[1];
$op['updatedAt'] = gmdate('c');
$op['message'] = 'Restore ' . $argv[1];
$path = '/data/config/backup-operation.json';
if (!file_put_contents($path, json_encode($op, JSON_THROW_ON_ERROR)) || !chown($path, 'helenatrix')) exit(1);
