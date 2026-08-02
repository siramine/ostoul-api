-- +goose Up
-- I15: LISTEN/NOTIFY wake signals for live SSE/WS (ADR-0012).

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION notify_ostoul_position() RETURNS trigger AS $$
BEGIN
    PERFORM pg_notify('ostoul_position', NEW.tenant_id || '|' || NEW.vehicle_id);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS vehicle_current_state_notify ON vehicle_current_state;
CREATE TRIGGER vehicle_current_state_notify
    AFTER INSERT OR UPDATE ON vehicle_current_state
    FOR EACH ROW
    EXECUTE FUNCTION notify_ostoul_position();

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION notify_ostoul_alert() RETURNS trigger AS $$
BEGIN
    PERFORM pg_notify('ostoul_alert', NEW.tenant_id || '|' || NEW.id);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS alerts_notify ON alerts;
CREATE TRIGGER alerts_notify
    AFTER INSERT OR UPDATE ON alerts
    FOR EACH ROW
    EXECUTE FUNCTION notify_ostoul_alert();

-- +goose Down
DROP TRIGGER IF EXISTS alerts_notify ON alerts;
DROP FUNCTION IF EXISTS notify_ostoul_alert();
DROP TRIGGER IF EXISTS vehicle_current_state_notify ON vehicle_current_state;
DROP FUNCTION IF EXISTS notify_ostoul_position();
