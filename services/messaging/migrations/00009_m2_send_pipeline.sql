-- +goose Up
-- assert_true lets a pipelined implicit-transaction batch enforce an invariant
-- that spans statements (attachments all attached, thread still OPEN, reply
-- target in the same channel): a false check raises SQLSTATE GL001 with the
-- code as message, which aborts the whole batch, so seq, message,
-- attachments, thread counters and outbox roll back together in 1 RTT.
-- No index is added by M2: every M2 query runs on indexes from 00002–00007.
-- +goose StatementBegin
CREATE FUNCTION messaging.assert_true(ok boolean, code text) RETURNS void
LANGUAGE plpgsql
AS $$
BEGIN
    IF ok IS NOT TRUE THEN
        RAISE EXCEPTION USING ERRCODE = 'GL001', MESSAGE = code;
    END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS messaging.assert_true(boolean, text);
