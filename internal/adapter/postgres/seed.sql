-- Demo data. Runs only when SEED_DEMO_DATA=true; safe to run repeatedly.
-- Stock dates are relative to today (UTC), so ages stay the same whenever it runs.
-- Fixed UUIDs keep the README and scripts/demo.sh commands stable.

INSERT INTO dealerships (id, name) VALUES
    ('3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90', 'Riverside Motors'),
    ('9a2b4c6d-1e3f-4a5b-8c7d-0e1f2a3b4c5d', 'Hilltop Auto')
ON CONFLICT (id) DO NOTHING;

INSERT INTO vehicles (id, dealership_id, vin, make, model, year, stocked_on)
SELECT coalesce(v.id, gen_random_uuid()), v.dealership_id, v.vin, v.make, v.model, v.year,
       (now() AT TIME ZONE 'UTC')::date - v.age_days
FROM (VALUES
    -- Riverside Motors. The first two are the demo vehicles: aging, and not aging.
    ('5c8e2f14-7a3b-4d9e-b1c6-0f2a4e6d8b13'::uuid, '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90'::uuid, 'DEMOA000000000001', 'Toyota',    'Camry',   2023, 120),
    ('e7d1a9b3-2c4f-4e8a-9b5d-6f1c3a7e2d40',       '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90',       'DEMOA000000000002', 'Honda',     'Civic',   2024,  30),
    (NULL, '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90', 'DEMOA000000000003', 'Toyota',    'Corolla', 2022,  89),
    (NULL, '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90', 'DEMOA000000000004', 'Toyota',    'RAV4',    2023,  90),
    (NULL, '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90', 'DEMOA000000000005', 'Honda',     'CR-V',    2023,  91),
    (NULL, '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90', 'DEMOA000000000006', 'Ford',      'Escape',  2022,  92),
    (NULL, '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90', 'DEMOA000000000007', 'Ford',      'F-150',   2021, 200),
    (NULL, '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90', 'DEMOA000000000008', 'Hyundai',   'Tucson',  2023, 150),
    (NULL, '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90', 'DEMOA000000000009', 'Mazda',     'CX-5',    2022,  95),
    (NULL, '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90', 'DEMOA000000000010', 'Toyota',    'Camry',   2024,  10),
    (NULL, '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90', 'DEMOA000000000011', 'Honda',     'Accord',  2024,  45),
    (NULL, '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90', 'DEMOA000000000012', 'Kia',       'Sorento', 2022, 310),
    (NULL, '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90', 'DEMOA000000000013', 'Ford',      'Mustang', 2023,  60),
    (NULL, '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90', 'DEMOA000000000014', 'Hyundai',   'Elantra', 2024,   5),
    (NULL, '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90', 'DEMOA000000000015', 'Mazda',     'Mazda3',  2023, 130),
    (NULL, '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90', 'DEMOA000000000016', 'Chevrolet', 'Malibu',  2022, 180),
    (NULL, '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90', 'DEMOA000000000017', 'Toyota',    'RAV4',    2024,  20),
    (NULL, '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90', 'DEMOA000000000018', 'Honda',     'Civic',   2023, 100),
    (NULL, '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90', 'DEMOA000000000019', 'Kia',       'Sportage',2024,  75),
    (NULL, '3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90', 'DEMOA000000000020', 'Chevrolet', 'Equinox', 2023,  98),
    -- Hilltop Auto
    (NULL, '9a2b4c6d-1e3f-4a5b-8c7d-0e1f2a3b4c5d', 'DEMOB000000000001', 'Toyota',     'Corolla', 2023,  15),
    (NULL, '9a2b4c6d-1e3f-4a5b-8c7d-0e1f2a3b4c5d', 'DEMOB000000000002', 'Nissan',     'Altima',  2022, 140),
    (NULL, '9a2b4c6d-1e3f-4a5b-8c7d-0e1f2a3b4c5d', 'DEMOB000000000003', 'Nissan',     'Rogue',   2023,  91),
    (NULL, '9a2b4c6d-1e3f-4a5b-8c7d-0e1f2a3b4c5d', 'DEMOB000000000004', 'Subaru',     'Outback', 2023,  50),
    (NULL, '9a2b4c6d-1e3f-4a5b-8c7d-0e1f2a3b4c5d', 'DEMOB000000000005', 'Subaru',     'Forester',2022, 220),
    (NULL, '9a2b4c6d-1e3f-4a5b-8c7d-0e1f2a3b4c5d', 'DEMOB000000000006', 'Volkswagen', 'Jetta',   2023,  88),
    (NULL, '9a2b4c6d-1e3f-4a5b-8c7d-0e1f2a3b4c5d', 'DEMOB000000000007', 'Volkswagen', 'Tiguan',  2022, 105),
    (NULL, '9a2b4c6d-1e3f-4a5b-8c7d-0e1f2a3b4c5d', 'DEMOB000000000008', 'Toyota',     'Camry',   2023,  35)
) AS v (id, dealership_id, vin, make, model, year, age_days)
ON CONFLICT (vin) DO NOTHING;

INSERT INTO vehicle_actions (id, vehicle_id, action_type, note, created_by, created_at)
SELECT a.id, vh.id, a.action_type, a.note, a.created_by, now() - a.age
FROM (VALUES
    ('0b1c2d3e-4f50-4a61-8b72-c3d4e5f60718'::uuid, 'DEMOA000000000007', 'PRICE_REDUCTION_PLANNED', 'Drop the price 5% this week', 'Seed data', interval '3 days'),
    ('1c2d3e4f-5061-4b72-9c83-d4e5f6071829'::uuid, 'DEMOA000000000012', 'SEND_TO_AUCTION',         'Book for next month''s auction', 'Seed data', interval '1 day'),
    ('2d3e4f50-6172-4c83-ad94-e5f60718293a'::uuid, 'DEMOA000000000008', 'MARKETING_PROMOTION',     'Feature in the weekend ad', 'Seed data', interval '2 days'),
    ('3e4f5061-7283-4d94-bea5-f60718293a4b'::uuid, 'DEMOB000000000005', 'TRANSFER_TO_ANOTHER_LOT', 'Move to Riverside Motors', 'Seed data', interval '5 days')
) AS a (id, vin, action_type, note, created_by, age)
JOIN vehicles vh ON vh.vin = a.vin
ON CONFLICT (id) DO NOTHING;
