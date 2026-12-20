-- +goose Up
CREATE TABLE dealerships (
    id   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL
);

CREATE TABLE vehicles (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    dealership_id uuid NOT NULL REFERENCES dealerships (id),
    vin           text NOT NULL UNIQUE,
    make          text NOT NULL,
    model         text NOT NULL,
    year          integer NOT NULL CHECK (year BETWEEN 1900 AND 2100),
    stocked_on    date NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);

-- Serves the dealership filter, the stocked-on date cutoffs, the oldest-first
-- sort with its id tie-breaker, and the aging count.
CREATE INDEX vehicles_dealership_stocked_on_idx ON vehicles (dealership_id, stocked_on, id);

CREATE TABLE vehicle_actions (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    vehicle_id  uuid NOT NULL REFERENCES vehicles (id),
    action_type text NOT NULL CHECK (action_type IN (
        'PRICE_REDUCTION_PLANNED', 'TRANSFER_TO_ANOTHER_LOT', 'SEND_TO_AUCTION',
        'MARKETING_PROMOTION', 'HOLD', 'OTHER')),
    note        text NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    created_by  text NOT NULL CHECK (char_length(created_by) BETWEEN 1 AND 100),
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- Serves the latest-action lookup, which runs once per listed vehicle.
-- PostgreSQL does not index foreign keys on its own.
CREATE INDEX vehicle_actions_vehicle_latest_idx ON vehicle_actions (vehicle_id, created_at DESC, id DESC);

-- +goose Down
DROP TABLE vehicle_actions;
DROP TABLE vehicles;
DROP TABLE dealerships;
