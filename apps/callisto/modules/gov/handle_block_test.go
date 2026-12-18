package gov

import (
	"errors"
	"testing"

	abci "github.com/cometbft/cometbft/abci/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	govtypesv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	"github.com/stretchr/testify/require"

	"github.com/xrplevm/cosmos-explorer/apps/callisto/modules/gov/source"
	"github.com/xrplevm/cosmos-explorer/apps/callisto/types"
)

type votingSource struct {
	source.Source
	tallies []uint64
	pools   []int64
	poolErr error
}

func (s *votingSource) TallyResult(_ int64, id uint64) (*govtypesv1.TallyResult, error) {
	s.tallies = append(s.tallies, id)
	return nil, errors.New("tally unavailable")
}

func (s *votingSource) GetStakingPoolSnapshot(height int64) (*types.PoolSnapshot, error) {
	s.pools = append(s.pools, height)
	if s.poolErr != nil {
		return nil, s.poolErr
	}
	return &types.PoolSnapshot{Height: height}, nil
}

func (s *votingSource) UpdateParams(int64) error { return nil }

func TestRefreshProposalVotingDataAtClose(t *testing.T) {
	s := &votingSource{poolErr: errors.New("pool unavailable")}
	m := &Module{source: s, stakingModule: s}
	require.ErrorContains(t, m.RefreshProposalVotingData(42, 7, true), "pool unavailable")
	require.Equal(t, []int64{41}, s.pools)
	require.Empty(t, s.tallies)
}

func TestBlockRefreshesEachVotedProposalOnce(t *testing.T) {
	vote := func(id string) abci.Event {
		return abci.Event{Type: govtypes.EventTypeProposalVote, Attributes: []abci.EventAttribute{
			{Key: govtypes.AttributeKeyProposalID, Value: id},
		}}
	}
	s := &votingSource{}
	m := &Module{source: s, stakingModule: s}
	err := m.updateProposalsStatus(42, []abci.Event{vote("7"), vote("7"), vote("8")}, nil)
	require.ErrorContains(t, err, "tally unavailable")
	require.ElementsMatch(t, []uint64{7, 8}, s.tallies)
	require.Equal(t, []int64{42}, s.pools)
}
