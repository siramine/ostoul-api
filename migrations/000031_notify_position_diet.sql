-- +goose Up
-- Only wake SSE/WS when live map-relevant fields change (cuts NOTIFY/WAL under high-rate ingest).

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION notify_ostoul_position() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        PERFORM pg_notify('ostoul_position', NEW.tenant_id || '|' || NEW.vehicle_id);
        RETURN NEW;
    END IF;
    IF NEW.lat IS DISTINCT FROM OLD.lat
       OR NEW.lng IS DISTINCT FROM OLD.lng
       OR NEW.motion IS DISTINCT FROM OLD.motion
       OR NEW.presence IS DISTINCT FROM OLD.presence THEN
        PERFORM pg_notify('ostoul_position', NEW.tenant_id || '|' || NEW.vehicle_id);
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION notify_ostoul_position() RETURNS trigger AS $$
BEGIN
    PERFORM pg_notify('ostoul_position', NEW.tenant_id || '|' || NEW.vehicle_id);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
