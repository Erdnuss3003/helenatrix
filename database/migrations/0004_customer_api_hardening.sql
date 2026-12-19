CREATE TABLE IF NOT EXISTS api_idempotency_keys (
    token_id BIGINT UNSIGNED NOT NULL,
    idempotency_key CHAR(64) NOT NULL,
    operation VARCHAR(80) NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (token_id, idempotency_key),
    KEY idx_api_idempotency_created (created_at),
    CONSTRAINT fk_api_idempotency_token FOREIGN KEY (token_id) REFERENCES api_tokens (id) ON DELETE CASCADE
) ENGINE=InnoDB;
