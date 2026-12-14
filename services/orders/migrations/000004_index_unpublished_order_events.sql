-- +goose Up

CREATE INDEX idx_order_outbox_unpublished
    ON order_outbox (occurred_at, event_id)
    WHERE published_at IS NULL;

-- +goose Down

DROP INDEX IF EXISTS idx_order_outbox_unpublished;
