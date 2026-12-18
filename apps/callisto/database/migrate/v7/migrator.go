package v7

import (
	"github.com/jmoiron/sqlx"

	"github.com/xrplevm/cosmos-explorer/apps/callisto/types"
	"github.com/xrplevm/cosmos-explorer/packages/juno/database"
	"github.com/xrplevm/cosmos-explorer/packages/juno/database/postgresql"
)

var _ database.Migrator = &Migrator{}

// Migrator represents the database migrator that should be used to migrate from v6 to v7
type Migrator struct {
	SQL     *sqlx.DB
	updates []types.ProposalUpdate
	height  int64
}

func NewMigrator(db *postgresql.Database, updates []types.ProposalUpdate, height int64) *Migrator {
	return &Migrator{
		SQL:     db.SQL,
		updates: updates,
		height:  height,
	}
}
