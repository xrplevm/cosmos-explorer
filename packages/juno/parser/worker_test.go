package parser

import (
	"errors"
	"testing"

	"github.com/cometbft/cometbft/crypto/ed25519"
	tmctypes "github.com/cometbft/cometbft/rpc/core/types"
	tmtypes "github.com/cometbft/cometbft/types"
	"github.com/stretchr/testify/require"

	"github.com/xrplevm/cosmos-explorer/packages/juno/database"
	"github.com/xrplevm/cosmos-explorer/packages/juno/logging"
	"github.com/xrplevm/cosmos-explorer/packages/juno/modules"
	"github.com/xrplevm/cosmos-explorer/packages/juno/types"
)

type exportDB struct {
	database.Database
	heightErr error
}

func (exportDB) SaveValidators([]*types.Validator) error       { return nil }
func (exportDB) SaveBlock(*types.Block) error                  { return nil }
func (exportDB) SaveCommitSignatures([]*types.CommitSig) error { return nil }
func (exportDB) GetTotalBlocks() int64                         { return 1 }
func (db exportDB) GetLastBlockHeight() (int64, error)         { return 0, db.heightErr }

type failingHook struct{ err error }

func (h failingHook) Name() string { return h.err.Error() }
func (h failingHook) AfterTransactions(int64, *tmctypes.ResultBlockResults, []*types.Transaction) error {
	return h.err
}

type blockErrorLog struct {
	logging.Logger
	errs []error
}

func (l *blockErrorLog) BlockError(_ modules.Module, _ *tmctypes.ResultBlock, err error) {
	l.errs = append(l.errs, err)
}

func TestExportBlockJoinsExportAndAfterTransactionsErrors(t *testing.T) {
	val := tmtypes.NewValidator(make(ed25519.PubKey, ed25519.PubKeySize), 1)
	vals := &tmctypes.ResultValidators{Validators: []*tmtypes.Validator{val}}
	block := &tmctypes.ResultBlock{Block: &tmtypes.Block{
		Header:     tmtypes.Header{Height: 1, ProposerAddress: val.Address},
		LastCommit: &tmtypes.Commit{},
	}}
	exportErr := errors.New("last block height unavailable")
	firstErr := errors.New("first hook failed")
	secondErr := errors.New("second hook failed")
	logger := &blockErrorLog{}
	worker := Worker{
		db:      exportDB{heightErr: exportErr},
		modules: []modules.Module{failingHook{firstErr}, failingHook{secondErr}},
		logger:  logger,
	}

	err := worker.ExportBlock(block, &tmctypes.ResultBlockResults{}, nil, vals)
	require.ErrorIs(t, err, exportErr)
	require.ErrorIs(t, err, firstErr)
	require.ErrorIs(t, err, secondErr)
	require.ElementsMatch(t, []error{firstErr, secondErr}, logger.errs)
}
