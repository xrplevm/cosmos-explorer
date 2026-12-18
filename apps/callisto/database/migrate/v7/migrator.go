package v7

import (
	"github.com/jmoiron/sqlx"

	"github.com/xrplevm/cosmos-explorer/packages/juno/database"
	"github.com/xrplevm/cosmos-explorer/packages/juno/database/postgresql"
)

var _ database.Migrator = &Migrator{}

// Migrator represents the database migrator that should be used to migrate from v6 to v7
type Migrator struct {
	SQL       *sqlx.DB
	expedited map[uint64]bool
	height    int64
}

func NewMigrator(db *postgresql.Database, expedited map[uint64]bool, height int64) *Migrator {
	return &Migrator{
		SQL:       db.SQL,
		expedited: expedited,
		height:    height,
	}
}
