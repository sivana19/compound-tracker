CREATE TABLE IF NOT EXISTS units (
    id SERIAL PRIMARY KEY,
    block TEXT NOT NULL,
    room_number TEXT NOT NULL,
    resident_name TEXT NOT NULL,
    UNIQUE (block, room_number)
);

CREATE TABLE IF NOT EXISTS bills (
    id SERIAL PRIMARY KEY,
    unit_id INT NOT NULL REFERENCES units(id) ON DELETE CASCADE,
    month TEXT NOT NULL,
    amount_due NUMERIC(12, 2) NOT NULL CHECK (amount_due > 0),
    status TEXT NOT NULL DEFAULT 'unpaid' CHECK (status IN ('unpaid', 'paid')),
    tx_reference TEXT UNIQUE
);

CREATE TABLE IF NOT EXISTS expenses (
    id SERIAL PRIMARY KEY,
    category TEXT NOT NULL CHECK (category IN ('guards', 'water', 'garbage', 'maintenance')),
    description TEXT NOT NULL,
    amount NUMERIC(12, 2) NOT NULL CHECK (amount > 0),
    month TEXT NOT NULL
);

INSERT INTO units (block, room_number, resident_name)
VALUES ('Block A', '101', 'Abebe Kebede')
ON CONFLICT (block, room_number) DO NOTHING;