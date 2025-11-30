CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TABLE accounts (
    id INTEGER PRIMARY KEY,
    balance NUMERIC(20,8) NOT NULL DEFAULT 0,
    reserved_balance NUMERIC(20,8) NOT NULL DEFAULT 0
);

CREATE TABLE transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    destination_account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    amount NUMERIC(20,8) NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    created_at TIMESTAMP DEFAULT now()
);
