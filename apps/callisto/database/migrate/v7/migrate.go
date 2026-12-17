package v7

import "fmt"

// Migrate adds the `expedited` column to proposal and the fast_upgrade_event
// table, so the indexer can store whether a proposal is expedited and what
// x/fastupgrade did to it. Idempotent — safe to re-run.
func (db *Migrator) Migrate() error {
	stmt := `
ALTER TABLE proposal
ADD COLUMN IF NOT EXISTS expedited BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE IF NOT EXISTS fast_upgrade_event
(
    proposal_id     INTEGER NOT NULL,
    type            TEXT    NOT NULL,
    upgrade_height  BIGINT  NOT NULL,
    reason          TEXT    NOT NULL DEFAULT '',
    height          BIGINT  NOT NULL,
    CONSTRAINT unique_fast_upgrade_event UNIQUE (proposal_id, height, type)
);
CREATE INDEX IF NOT EXISTS fast_upgrade_event_height_index ON fast_upgrade_event (height);`

	if _, err := db.SQL.Exec(stmt); err != nil {
		return fmt.Errorf("error while adding expedited column and fast_upgrade_event table: %s", err)
	}
	return nil
}
