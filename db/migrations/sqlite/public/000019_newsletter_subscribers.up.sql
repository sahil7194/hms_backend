-- SQLite mirror of postgres/public/000019_newsletter_subscribers.up.sql (tests / local dev). Keep names identical.
-- Email addresses signed up for the newsletter on the website's blog.
CREATE TABLE newsletter_subscribers (
    id          INTEGER PRIMARY KEY,
    email       VARCHAR(255) NOT NULL UNIQUE,  -- lower case
    created_at  TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP
);
