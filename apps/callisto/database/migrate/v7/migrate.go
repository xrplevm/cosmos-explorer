package v7

import "fmt"

// Migrate adds fast_upgrade_event and initializes proposal.expedited and height
// at the last indexed block. Older schemas did not record the last proposal update.
func (db *Migrator) Migrate() error {
	stmt := `
ALTER TABLE proposal
ADD COLUMN IF NOT EXISTS expedited BOOLEAN NOT NULL DEFAULT FALSE,
ADD COLUMN IF NOT EXISTS height BIGINT;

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

	tx, err := db.SQL.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(stmt); err != nil {
		return fmt.Errorf("adding proposal columns and fast_upgrade_event table: %w", err)
	}

	if _, err := tx.Exec(`UPDATE proposal SET height = $1 WHERE height IS NULL`, db.height); err != nil {
		return fmt.Errorf("initializing proposal heights: %w", err)
	}
	if _, err := tx.Exec(`ALTER TABLE proposal ALTER COLUMN height SET NOT NULL`); err != nil {
		return fmt.Errorf("requiring proposal heights: %w", err)
	}

	for id, expedited := range db.expedited {
		_, err := tx.Exec(`
UPDATE proposal SET expedited = $1, height = $3
WHERE id = $2 AND height <= $3 AND expedited <> $1`, expedited, id, db.height)
		if err != nil {
			return fmt.Errorf("updating expedited flag for proposal %d: %w", id, err)
		}
	}
	return tx.Commit()
}
