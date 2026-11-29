-- +goose Up

CREATE TABLE order_outbox (
    event_id UUID PRIMARY KEY,
    order_id UUID NOT NULL UNIQUE REFERENCES orders (order_id),
    event_type TEXT NOT NULL,
    schema_version INTEGER NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    trace_id TEXT CHECK (
        trace_id IS NULL OR (trace_id ~ '^[0-9a-f]{32}$' AND trace_id <> repeat('0', 32))
    ),
    published_at TIMESTAMPTZ
);

-- +goose StatementBegin
CREATE PROCEDURE create_order_with_event(
    p_order_id UUID,
    p_customer_id UUID,
    p_items JSONB,
    p_created_at TIMESTAMPTZ,
    p_event_id UUID,
    p_trace_id TEXT DEFAULT NULL
)
LANGUAGE plpgsql
AS $$
BEGIN
    IF jsonb_typeof(p_items) IS DISTINCT FROM 'array' OR jsonb_array_length(p_items) = 0 THEN
        RAISE EXCEPTION 'order items must be a non-empty array' USING ERRCODE = '22023';
    END IF;

    INSERT INTO orders (order_id, customer_id, status, created_at)
    VALUES (p_order_id, p_customer_id, 'pending', p_created_at);

    INSERT INTO order_items (order_id, product_id, quantity)
    SELECT p_order_id, item.product_id, item.quantity
    FROM jsonb_to_recordset(p_items) AS item(product_id UUID, quantity INTEGER);

    INSERT INTO order_outbox (event_id, order_id, event_type, schema_version, occurred_at, trace_id)
    VALUES (
        p_event_id,
        p_order_id,
        'order.created',
        1,
        p_created_at,
        p_trace_id
    );
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE PROCEDURE update_order_status(p_order_id UUID, p_status TEXT)
LANGUAGE plpgsql
AS $$
BEGIN
    IF p_status IS NULL OR p_status NOT IN (
        'pending', 'queued', 'processing', 'completed', 'cancelled',
        'queuing_failed', 'processing_failed', 'undetermined'
    ) THEN
        RAISE EXCEPTION 'invalid order status' USING ERRCODE = '22023';
    END IF;

    UPDATE orders SET status = p_status WHERE order_id = p_order_id;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'order not found' USING ERRCODE = 'P0002';
    END IF;
END;
$$;
-- +goose StatementEnd

-- +goose Down

DROP PROCEDURE IF EXISTS update_order_status(UUID, TEXT);
DROP PROCEDURE IF EXISTS create_order_with_event(UUID, UUID, JSONB, TIMESTAMPTZ, UUID, TEXT);
DROP TABLE IF EXISTS order_outbox;
