-- The connection an explorer read actually answered on, per gateway, so the
-- dashboard can offer it as a saved source instead of asking someone to retype
-- a port, baud rate and address. It holds only what a successful read proved;
-- there is no default row and a failed read writes nothing.
CREATE TABLE IF NOT EXISTS edge_verified_connections (
 gateway_id text PRIMARY KEY REFERENCES gateways(id),
 tenant_id text NOT NULL REFERENCES tenants(id),
 payload jsonb NOT NULL,
 verified_at timestamptz NOT NULL,
 reported_at timestamptz NOT NULL DEFAULT now()
);
