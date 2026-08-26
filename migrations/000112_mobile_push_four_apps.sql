-- +goose Up
-- M0: four-app mobile_push_tokens app_id + org user subject.

ALTER TABLE mobile_push_tokens
    DROP CONSTRAINT IF EXISTS mobile_push_tokens_app_id_chk;

UPDATE mobile_push_tokens
SET app_id = 'ostoul_driver'
WHERE app_id = 'school_driver';

ALTER TABLE mobile_push_tokens
    ADD CONSTRAINT mobile_push_tokens_app_id_chk
        CHECK (app_id IN ('fleet_manager', 'ostoul_driver', 'school_parent', 'ostoul_install'));

ALTER TABLE mobile_push_tokens
    DROP CONSTRAINT IF EXISTS mobile_push_tokens_subject_type_chk;

ALTER TABLE mobile_push_tokens
    ADD CONSTRAINT mobile_push_tokens_subject_type_chk
        CHECK (subject_type IN ('user', 'driver_user', 'guardian'));

-- +goose Down
ALTER TABLE mobile_push_tokens
    DROP CONSTRAINT IF EXISTS mobile_push_tokens_app_id_chk;

UPDATE mobile_push_tokens
SET app_id = 'school_driver'
WHERE app_id = 'ostoul_driver';

DELETE FROM mobile_push_tokens
WHERE app_id IN ('fleet_manager', 'ostoul_install')
   OR subject_type = 'user';

ALTER TABLE mobile_push_tokens
    ADD CONSTRAINT mobile_push_tokens_app_id_chk
        CHECK (app_id IN ('school_driver', 'school_parent'));

ALTER TABLE mobile_push_tokens
    DROP CONSTRAINT IF EXISTS mobile_push_tokens_subject_type_chk;

ALTER TABLE mobile_push_tokens
    ADD CONSTRAINT mobile_push_tokens_subject_type_chk
        CHECK (subject_type IN ('driver_user', 'guardian'));
