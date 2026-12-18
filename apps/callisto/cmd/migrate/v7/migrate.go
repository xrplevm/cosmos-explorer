package v7

import (
	"context"
	"fmt"
	"time"

	"github.com/cosmos/cosmos-sdk/types/query"
	govtypesv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	parse "github.com/xrplevm/cosmos-explorer/packages/juno/cmd/parse/types"
	"github.com/xrplevm/cosmos-explorer/packages/juno/database"
	"github.com/xrplevm/cosmos-explorer/packages/juno/database/postgresql"
	nodeconfig "github.com/xrplevm/cosmos-explorer/packages/juno/node/config"
	"github.com/xrplevm/cosmos-explorer/packages/juno/node/remote"
	"github.com/xrplevm/cosmos-explorer/packages/juno/types/config"

	v7db "github.com/xrplevm/cosmos-explorer/apps/callisto/database/migrate/v7"
)

// RunMigration runs the migrations to v7
func RunMigration(parseConfig *parse.Config) error {
	cfg, err := GetConfig()
	if err != nil {
		return fmt.Errorf("error while reading config: %s", err)
	}

	if err := migrateDb(cfg, parseConfig); err != nil {
		return fmt.Errorf("error while migrating database: %w", err)
	}

	return nil
}

func migrateDb(cfg config.Config, parseConfig *parse.Config) error {
	databaseCtx := database.NewContext(cfg.Database, parseConfig.GetLogger())
	db, err := postgresql.Builder(databaseCtx)
	if err != nil {
		return fmt.Errorf("error while building the db: %w", err)
	}

	pg := db.(*postgresql.Database)
	defer pg.SQL.Close()

	height, err := pg.GetLastBlockHeight()
	if err != nil {
		return err
	}
	expedited, err := getExpeditedFlags(cfg.Node, height)
	if err != nil {
		return err
	}
	return v7db.NewMigrator(pg, expedited, height).Migrate()
}

func getExpeditedFlags(node nodeconfig.Config, height int64) (map[uint64]bool, error) {
	details, ok := node.Details.(*remote.Details)
	if !ok || details.GRPC == nil || details.GRPC.Address == "" {
		return nil, fmt.Errorf("migration v7 requires a remote node with a gRPC address")
	}

	conn, err := remote.CreateGrpcConnection(details.GRPC)
	if err != nil {
		return nil, fmt.Errorf("connecting to the governance node: %w", err)
	}
	defer conn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ctx = remote.GetHeightRequestContext(ctx, height)

	client := govtypesv1.NewQueryClient(conn)
	flags := make(map[uint64]bool)
	page := &query.PageRequest{Limit: query.DefaultLimit}
	for {
		res, err := client.Proposals(ctx, &govtypesv1.QueryProposalsRequest{Pagination: page})
		if err != nil {
			return nil, fmt.Errorf("querying governance proposals: %w", err)
		}
		for _, proposal := range res.Proposals {
			flags[proposal.Id] = proposal.Expedited
		}

		page.Key = res.Pagination.GetNextKey()
		if len(page.Key) == 0 {
			return flags, nil
		}
	}
}
