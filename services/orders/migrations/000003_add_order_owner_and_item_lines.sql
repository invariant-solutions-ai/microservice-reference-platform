-- +goose Up

-- Orders created before ownership was recorded keep a null owner and cannot be
-- read through the API. NOT VALID enforces an owner on new rows only.
ALTER TABLE orders ADD COLUMN owner_subject TEXT;
ALTER TABLE orders ADD CONSTRAINT chk_orders_owner_subject
    CHECK (owner_subject IS NOT NULL AND owner_subject <> '') NOT VALID;

-- Insertion order was not recorded before, so existing items are numbered in the
-- product order that the API previously returned.
ALTER TABLE order_items ADD COLUMN line_number INTEGER;
UPDATE order_items AS item
SET line_number = numbered.line_number
FROM (
    SELECT ctid, row_number() OVER (PARTITION BY order_id ORDER BY product_id, ctid) AS line_number
    FROM order_items
) AS numbered
WHERE item.ctid = numbered.ctid;
ALTER TABLE order_items ADD PRIMARY KEY (order_id, line_number);

DROP PROCEDURE create_order_with_event(UUID, UUID, JSONB, TIMESTAMPTZ, UUID, TEXT);

-- +goose StatementBegin
CREATE PROCEDURE create_order_with_event(
    p_order_id UUID,
    p_owner_subject TEXT,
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

    INSERT INTO orders (order_id, owner_subject, customer_id, status, created_at)
    VALUES (p_order_id, p_owner_subject, p_customer_id, 'pending', p_created_at);

    INSERT INTO order_items (order_id, line_number, product_id, quantity)
    SELECT p_order_id, item.line_number, item.product_id, item.quantity
    FROM ROWS FROM (jsonb_to_recordset(p_items) AS (product_id UUID, quantity INTEGER))
        WITH ORDINALITY AS item(product_id, quantity, line_number);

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

-- +goose Down

DROP PROCEDURE IF EXISTS create_order_with_event(UUID, TEXT, UUID, JSONB, TIMESTAMPTZ, UUID, TEXT);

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

ALTER TABLE order_items DROP CONSTRAINT order_items_pkey;
ALTER TABLE order_items DROP COLUMN line_number;
ALTER TABLE orders DROP COLUMN owner_subject;
