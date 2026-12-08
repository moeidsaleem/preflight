-- +goose Up
-- Demo mode only: lets a reviewer see the hash chain notice a changed audit row, then put it back.
CREATE TABLE demo_tamper (
  id int PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  seq bigint NOT NULL,
  original_summary text NOT NULL,
  tampered_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS demo_tamper;
