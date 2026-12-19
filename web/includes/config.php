<?php
declare(strict_types=1);

function helenatrixApiUrl(string $path = ''): string
{
    $base = rtrim(getenv('HELENATRIX_API_URL') ?: 'http://127.0.0.1:8081', '/');
    return $base . '/api' . ($path === '' ? '' : '/' . ltrim($path, '/'));
}

function db(): PDO
{
    static $connection = null;
    if ($connection instanceof PDO) {
        return $connection;
    }
    $connection = new PDO(
        getenv('HELENATRIX_DB_DSN') ?: 'mysql:host=127.0.0.1;port=3306;dbname=helenatrix;charset=utf8mb4',
        getenv('HELENATRIX_DB_USER') ?: 'root',
        getenv('HELENATRIX_DB_PASSWORD') ?: '',
        [
            PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION,
            PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC,
            PDO::ATTR_EMULATE_PREPARES => false,
        ]
    );
    return $connection;
}
