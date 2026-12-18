package gov

import (
	"errors"
	"fmt"
	"strconv"

	juno "github.com/xrplevm/cosmos-explorer/packages/juno/types"

	tmctypes "github.com/cometbft/cometbft/rpc/core/types"

	abci "github.com/cometbft/cometbft/abci/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	govtypesv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
)

// AfterTransactions runs after submission messages have created the proposals voted on in this block.
func (m *Module) AfterTransactions(height int64, results *tmctypes.ResultBlockResults, txs []*juno.Transaction) error {
	return errors.Join(
		m.updateProposalsStatus(height, collectTxEvents(txs), results.FinalizeBlockEvents),
		m.saveFastUpgradeEvents(height, results.FinalizeBlockEvents),
	)
}

// updateProposalsStatus updates the status of proposals if they have been included in the EndBlockEvents or status
// was changed from deposit to voting
func (m *Module) updateProposalsStatus(height int64, txEvents, endBlockEvents []abci.Event) error {
	endBlockIDs, err := findProposalIDsInEvents(endBlockEvents, govtypes.EventTypeActiveProposal, govtypes.AttributeKeyProposalID)
	if err != nil {
		return err
	}

	// the proposal changes state from the submit to voting
	idsInSubmitTxs, err := findProposalIDsInEvents(txEvents, govtypes.EventTypeSubmitProposal, govtypes.AttributeKeyVotingPeriodStart)
	if err != nil {
		return err
	}

	// the proposal changes state from the deposit to voting
	idsInDepositTxs, err := findProposalIDsInEvents(txEvents, govtypes.EventTypeProposalDeposit, govtypes.AttributeKeyVotingPeriodStart)
	if err != nil {
		return err
	}

	votes, err := findProposalIDsInEvents(txEvents, govtypes.EventTypeProposalVote, govtypes.AttributeKeyProposalID)
	if err != nil {
		return err
	}
	live := make(map[uint64]struct{}, len(votes))
	for _, id := range votes {
		live[id] = struct{}{}
	}

	changed := make(map[uint64]bool, len(endBlockIDs)+len(idsInSubmitTxs)+len(idsInDepositTxs))
	for _, id := range append(idsInSubmitTxs, idsInDepositTxs...) {
		changed[id] = false
	}
	for _, id := range endBlockIDs {
		changed[id] = true
	}

	var updateErr error
	closed := make(map[uint64]struct{}, len(endBlockIDs))
	for id, ended := range changed {
		proposal, err := m.ProposalAtHeight(height, id)
		if ended {
			delete(live, id)
		}
		if proposal != nil {
			err = m.ApplyProposal(height, proposal)
			if ended && proposal.Status == govtypesv1.StatusVotingPeriod {
				// A rejected expedited vote can continue as a regular vote.
				live[id] = struct{}{}
			} else if ended {
				closed[id] = struct{}{}
			}
		}
		if err != nil {
			updateErr = errors.Join(updateErr, fmt.Errorf("updating proposal %d status: %w", id, err))
		}
	}
	return errors.Join(updateErr, m.updateVotingData(height, live, false), m.updateVotingData(height, closed, true))
}

// saveFastUpgradeEvents stores what x/fastupgrade did to a proposal in this block, so the
// fast path of a proposal can be told after the vote is closed
func (m *Module) saveFastUpgradeEvents(height int64, endBlockEvents []abci.Event) error {
	events, err := FastUpgradeEventsFromEvents(endBlockEvents, height)
	if err != nil {
		return err
	}

	return m.db.SaveFastUpgradeEvents(events)
}

func findProposalIDsInEvents(events []abci.Event, eventType, attrKey string) ([]uint64, error) {
	ids := make([]uint64, 0)
	for _, event := range events {
		if event.Type != eventType {
			continue
		}
		for _, attr := range event.Attributes {
			if attr.Key != attrKey {
				continue
			}
			// parse proposal ID from []byte to unit64
			id, err := strconv.ParseUint(attr.Value, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("error while parsing proposal id: %s", err)
			}
			// add proposal ID to ids array
			ids = append(ids, id)
		}
	}

	return ids, nil
}

func collectTxEvents(txs []*juno.Transaction) []abci.Event {
	events := make([]abci.Event, 0)
	for _, tx := range txs {
		for _, ev := range tx.Events {
			events = append(events, abci.Event{Type: ev.Type, Attributes: ev.Attributes})
		}
	}

	return events
}
