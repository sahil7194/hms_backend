-- SQLite mirror of postgres/public/000004_user_sessions.up.sql (tests / local dev). Keep names identical.
CREATE TABLE user_sessions (
    id                 INTEGER PRIMARY KEY,
    user_id            INTEGER      NOT NULL REFERENCES users (id),
    refresh_token_hash VARCHAR(255) NOT NULL UNIQUE,
    user_agent         VARCHAR(255),
    ip_address         VARCHAR(45),
    expires_at         TIMESTAMP    NOT NULL,
    revoked_at         TIMESTAMP,
    created_at         TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX user_sessions_user_id_idx ON user_sessions (user_id);
CREATE INDEX user_sessions_expires_at_idx ON user_sessions (expires_at);
