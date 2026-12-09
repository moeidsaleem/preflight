-- +goose Up
-- The last Teams card shown in admin could have been about a sensitive request; the notifier no longer stores those.
UPDATE notification_settings SET last_teams_payload = NULL;

-- +goose Down
SELECT 1;
