<?php
declare(strict_types=1);

const HELENATRIX_SUPPORTED_LANGUAGES = ['de', 'en'];

function languageCookiePath(): string
{
    $path = (string) (getenv('HELENATRIX_SESSION_PATH') ?: '/');
    return str_starts_with($path, '/') ? $path : '/';
}

function currentLanguage(): string
{
    $language = (string) ($_COOKIE['helenatrix_language'] ?? 'de');
    return in_array($language, HELENATRIX_SUPPORTED_LANGUAGES, true) ? $language : 'de';
}

function setCurrentLanguage(string $language): void
{
    if (!in_array($language, HELENATRIX_SUPPORTED_LANGUAGES, true)) {
        throw new InvalidArgumentException('Unsupported language.');
    }
    setcookie('helenatrix_language', $language, [
        'expires' => time() + 31536000,
        'path' => languageCookiePath(),
        'secure' => isset($_SERVER['HTTPS']) && $_SERVER['HTTPS'] !== 'off',
        'httponly' => true,
        'samesite' => 'Strict',
    ]);
    $_COOKIE['helenatrix_language'] = $language;
}
