package gov

import (
	"errors"
	"testing"
	"time"

	tmctypes "github.com/cometbft/cometbft/rpc/core/types"
	tmtypes "github.com/cometbft/cometbft/types"
	"github.com/stretchr/testify/require"

	"github.com/xrplevm/cosmos-explorer/packages/juno/node"
	"github.com/xrplevm/cosmos-explorer/packages/juno/parser"
)

type votingBlocks struct {
	node.Node
	pruned bool
}

func (n votingBlocks) Block(height int64) (*tmctypes.ResultBlock, error) {
	if n.pruned {
		return nil, errors.New("block pruned")
	}
	return &tmctypes.ResultBlock{Block: &tmtypes.Block{Header: tmtypes.Header{
		Height: height, Time: time.Unix(height*2, 0),
	}}}, nil
}

func (votingBlocks) TxSearch(string, *int, *int, string) (*tmctypes.ResultTxSearch, error) {
	return &tmctypes.ResultTxSearch{}, nil
}

func TestRefreshProposalWithoutSubmission(t *testing.T) {
	ctx := &parser.Context{Node: votingBlocks{}}
	height, err := refreshProposalDetails(ctx, 7, nil, false)
	require.NoError(t, err)
	require.Zero(t, height)
	_, err = votingEndHeight(ctx.Node, height, 1000, time.Unix(84, 0))
	require.ErrorContains(t, err, "submission height")
	_, err = refreshProposalDetails(ctx, 7, nil, true)
	require.ErrorContains(t, err, "expected one submission transaction")
}

func TestVotingEndHeight(t *testing.T) {
	for _, deadline := range []int64{83, 84} {
		height, err := votingEndHeight(votingBlocks{}, 10, 1000, time.Unix(deadline, 0))
		require.NoError(t, err)
		require.Equal(t, int64(42), height)
	}
	height, err := votingEndHeight(votingBlocks{pruned: true}, 10, 1000, time.Unix(84, 0))
	require.ErrorContains(t, err, "block pruned")
	require.Zero(t, height)
}
