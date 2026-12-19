<?php
declare(strict_types=1);

function migrationStatements(string $sql): array
{
    $statements = [];
    $buffer = '';
    $quote = null;
    $escaped = false;
    $length = strlen($sql);
    for ($i = 0; $i < $length; $i++) {
        $character = $sql[$i];
        $next = $i + 1 < $length ? $sql[$i + 1] : '';
        if ($quote === null && $character === '-' && $next === '-') {
            while ($i < $length && $sql[$i] !== "\n") $i++;
            $buffer .= "\n";
            continue;
        }
        if ($quote !== null) {
            $buffer .= $character;
            if ($escaped) { $escaped = false; continue; }
            if ($character === '\\') { $escaped = true; continue; }
            if ($character === $quote) $quote = null;
            continue;
        }
        if ($character === "'" || $character === '"' || $character === '`') {
            $quote = $character;
            $buffer .= $character;
            continue;
        }
        if ($character === ';') {
            if (trim($buffer) !== '') $statements[] = trim($buffer);
            $buffer = '';
            continue;
        }
        $buffer .= $character;
    }
    if ($quote !== null) throw new RuntimeException('Unterminated quote in migration SQL.');
    if (trim($buffer) !== '') $statements[] = trim($buffer);
    return $statements;
}

function runMigrations(PDO $database, string $directory): array
{
    $database->exec("CREATE TABLE IF NOT EXISTS schema_migrations (
        version VARCHAR(100) NOT NULL,
        checksum CHAR(64) NOT NULL,
        applied_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
        PRIMARY KEY (version)
    ) ENGINE=InnoDB");
    $locked = (int) $database->query("SELECT GET_LOCK('helenatrix_schema_migrations', 60)")->fetchColumn();
    if ($locked !== 1) throw new RuntimeException('Could not acquire the database migration lock.');
    try {
        $files = glob(rtrim($directory, DIRECTORY_SEPARATOR) . DIRECTORY_SEPARATOR . '*.sql') ?: [];
        sort($files, SORT_STRING);
        if ($files === []) throw new RuntimeException('No database migrations were found.');
        $applied = [];
        $select = $database->prepare('SELECT checksum FROM schema_migrations WHERE version = ?');
        $insert = $database->prepare('INSERT INTO schema_migrations(version, checksum) VALUES(?, ?)');
        foreach ($files as $file) {
            $version = pathinfo($file, PATHINFO_FILENAME);
            if (!preg_match('/^[0-9]{4}_[a-z0-9_]+$/D', $version)) throw new RuntimeException("Invalid migration name: $version");
            $sql = file_get_contents($file);
            if ($sql === false) throw new RuntimeException("Could not read migration: $version");
            $checksum = hash('sha256', $sql);
            $select->execute([$version]);
            $existing = $select->fetchColumn();
            if ($existing !== false) {
                if (!hash_equals((string) $existing, $checksum)) throw new RuntimeException("Applied migration was modified: $version");
                continue;
            }
            foreach (migrationStatements($sql) as $statement) $database->exec($statement);
            $insert->execute([$version, $checksum]);
            $applied[] = $version;
        }
        return $applied;
    } finally {
        $database->query("SELECT RELEASE_LOCK('helenatrix_schema_migrations')");
    }
}

if (PHP_SAPI === 'cli' && realpath($_SERVER['SCRIPT_FILENAME'] ?? '') === __FILE__) {
    $dsn = getenv('HELENATRIX_DB_DSN') ?: 'mysql:host=127.0.0.1;port=3306;dbname=helenatrix;charset=utf8mb4';
    $user = getenv('HELENATRIX_DB_USER') ?: 'root';
    $password = getenv('HELENATRIX_DB_PASSWORD') ?: '';
    try {
        $database = new PDO($dsn, $user, $password, [PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION, PDO::ATTR_EMULATE_PREPARES => false]);
        $applied = runMigrations($database, __DIR__ . '/migrations');
        echo $applied === [] ? "Database schema is current.\n" : 'Applied database migrations: ' . implode(', ', $applied) . "\n";
    } catch (Throwable $error) {
        fwrite(STDERR, 'Database migration failed: ' . $error->getMessage() . "\n");
        exit(1);
    }
}
