package v7

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/cosmos/cosmos-sdk/client/grpc/cmtservice"
	"github.com/cosmos/cosmos-sdk/types/query"
	govtypesv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	parse "github.com/xrplevm/cosmos-explorer/packages/juno/cmd/parse/types"
	"github.com/xrplevm/cosmos-explorer/packages/juno/database"
	"github.com/xrplevm/cosmos-explorer/packages/juno/database/postgresql"
	nodeconfig "github.com/xrplevm/cosmos-explorer/packages/juno/node/config"
	"github.com/xrplevm/cosmos-explorer/packages/juno/node/remote"
	"github.com/xrplevm/cosmos-explorer/packages/juno/types/config"

	v7db "github.com/xrplevm/cosmos-explorer/apps/callisto/database/migrate/v7"
	"github.com/xrplevm/cosmos-explorer/apps/callisto/modules/gov"
	"github.com/xrplevm/cosmos-explorer/apps/callisto/types"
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
	updates, err := proposalUpdates(pg, cfg.Node, height)
	if err != nil {
		return err
	}
	return v7db.NewMigrator(pg, updates, height).Migrate()
}

func proposalUpdates(pg *postgresql.Database, node nodeconfig.Config, height int64) ([]types.ProposalUpdate, error) {
	details, ok := node.Details.(*remote.Details)
	if !ok || details.GRPC == nil || details.GRPC.Address == "" {
		return nil, fmt.Errorf("migration v7 requires a remote node with a gRPC address")
	}

	conn, err := remote.CreateGrpcConnection(details.GRPC)
	if err != nil {
		return nil, fmt.Errorf("connecting to the governance node: %w", err)
	}
	defer conn.Close()

	var ids []uint64
	if err := pg.SQL.Select(&ids, `SELECT id FROM proposal`); err != nil {
		return nil, err
	}
	indexed := make(map[uint64]bool, len(ids))
	for _, id := range ids {
		indexed[id] = true
	}

	blocks := cmtservice.NewServiceClient(conn)
	blockTime := func(h int64) (time.Time, error) {
		var timestamp time.Time
		err := pg.SQL.Get(&timestamp, `SELECT timestamp FROM block WHERE height = $1`, h)
		if err != sql.ErrNoRows {
			return timestamp, err
		}
		// The indexer may have started after the first proposals closed.
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		res, err := blocks.GetBlockByHeight(ctx, &cmtservice.GetBlockByHeightRequest{Height: h})
		if err != nil {
			return time.Time{}, err
		}
		if res.SdkBlock == nil {
			return time.Time{}, fmt.Errorf("no block returned for height %d", h)
		}
		return res.SdkBlock.Header.Time.Round(time.Microsecond), nil
	}

	client := govtypesv1.NewQueryClient(conn)
	updates := make([]types.ProposalUpdate, 0, len(ids))
	page := &query.PageRequest{Limit: query.DefaultLimit}
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		res, err := client.Proposals(remote.GetHeightRequestContext(ctx, height), &govtypesv1.QueryProposalsRequest{Pagination: page})
		cancel()
		if err != nil {
			return nil, fmt.Errorf("querying governance proposals: %w", err)
		}
		for _, proposal := range res.Proposals {
			if !indexed[proposal.Id] {
				continue
			}
			at := height
			if types.VotingClosed(proposal.Status) {
				if proposal.VotingEndTime == nil {
					return nil, fmt.Errorf("proposal %d has no voting end time", proposal.Id)
				}
				// PostgreSQL stores the indexed timestamps at microsecond precision.
				at, err = gov.VotingEndHeight(1, height, proposal.VotingEndTime.Round(time.Microsecond), blockTime)
				if err != nil {
					return nil, fmt.Errorf("proposal %d: %w", proposal.Id, err)
				}
			}
			update, err := types.ProposalUpdateAt(proposal, at)
			if err != nil {
				return nil, err
			}
			updates = append(updates, update)
		}

		page.Key = res.Pagination.GetNextKey()
		if len(page.Key) == 0 {
			return updates, nil
		}
	}
}
