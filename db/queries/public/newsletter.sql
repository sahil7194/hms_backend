-- name: AddSubscriber :exec
-- Signing up twice keeps the first row.
INSERT INTO newsletter_subscribers (email, created_at)
VALUES (sqlc.arg('email'), sqlc.arg('now'))
ON CONFLICT (email) DO NOTHING;
