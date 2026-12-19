CREATE DATABASE IF NOT EXISTS helenatrix
  CHARACTER SET utf8mb4
  COLLATE utf8mb4_unicode_ci;

USE helenatrix;

CREATE TABLE IF NOT EXISTS schema_migrations (
    version VARCHAR(100) NOT NULL,
    checksum CHAR(64) NOT NULL,
    applied_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (version)
) ENGINE=InnoDB;
