package gov

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	govtypesv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	govtypesv1beta1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1beta1"
	minttypes "github.com/cosmos/cosmos-sdk/x/mint/types"
	"github.com/rs/zerolog/log"

	upgradetypes "cosmossdk.io/x/upgrade/types"
	distrtypes "github.com/cosmos/cosmos-sdk/x/distribution/types"
	proposaltypes "github.com/cosmos/cosmos-sdk/x/params/types/proposal"
	slashingtypes "github.com/cosmos/cosmos-sdk/x/slashing/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	"google.golang.org/grpc/codes"

	"github.com/xrplevm/cosmos-explorer/apps/callisto/types"

	gov "github.com/cosmos/cosmos-sdk/x/gov/types"
)

// VotingEndHeight finds the first block at or after the final voting deadline.
// The caller has seen the final result at latest, so that block is an upper bound.
func VotingEndHeight(first, latest int64, deadline time.Time, blockTime func(int64) (time.Time, error)) (int64, error) {
	if first <= 0 || first > latest {
		return 0, fmt.Errorf("invalid submission height %d for block %d", first, latest)
	}
	for first < latest {
		mid := first + (latest-first)/2
		t, err := blockTime(mid)
		if err != nil {
			return 0, fmt.Errorf("locating voting deadline at block %d: %w", mid, err)
		}
		if t.Before(deadline) {
			first = mid + 1
		} else {
			latest = mid
		}
	}
	return latest, nil
}

// ProposalAtHeight returns nil after marking a deleted proposal invalid.
func (m *Module) ProposalAtHeight(height int64, id uint64) (*govtypesv1.Proposal, error) {
	// Get the proposal
	proposal, err := m.source.Proposal(height, id)
	if err != nil {
		// Check if proposal exist on the chain
		if strings.Contains(err.Error(), codes.NotFound.String()) && strings.Contains(err.Error(), "doesn't exist") {
			// Handle case when a proposal is deleted from the chain (did not pass deposit period)
			return nil, m.updateDeletedProposalStatus(height, id)
		}

		return nil, fmt.Errorf("error while getting proposal: %w", err)
	}

	return proposal, nil
}

// ApplyProposal takes the closing block for a final result and the query height otherwise.
func (m *Module) ApplyProposal(height int64, proposal *govtypesv1.Proposal) error {
	if err := m.updateProposalStatus(height, proposal); err != nil {
		return fmt.Errorf("error while updating proposal status: %w", err)
	}
	return m.handlePassedProposal(proposal, height)
}

// updateProposalStatus updates given proposal status, and its messages: the chain can
// rewrite them after submission (x/fastupgrade sets the upgrade plan height when it
// closes a vote early), so the stored content follows the chain's copy.
func (m *Module) updateProposalStatus(height int64, proposal *govtypesv1.Proposal) error {
	update, err := types.ProposalUpdateAt(proposal, height)
	if err != nil {
		return err
	}

	// x/gov clears the messages of a proposal it fails as unsupported: keep the stored ones
	if len(proposal.Messages) == 0 {
		return m.db.UpdateProposal(update)
	}

	return m.db.UpdateProposalWithContent(update, proposal.Messages)
}

func (m *Module) refreshOpenProposals() error {
	log.Debug().Str("module", "gov").Msg("refreshing open proposal voting data")
	block, err := m.db.GetLastBlockHeightAndTimestamp()
	if err != nil {
		return err
	}

	ids, err := m.db.GetOpenProposalsIds(block.BlockTimestamp)
	if err != nil {
		return err
	}
	live := make(map[uint64]struct{}, len(ids))
	var refreshErr error
	for _, id := range ids {
		// The block row can be visible before its closing events are processed.
		proposal, err := m.source.Proposal(block.Height, id)
		if err != nil {
			refreshErr = errors.Join(refreshErr, fmt.Errorf("checking proposal %d: %w", id, err))
		} else if proposal.Status == govtypesv1.StatusVotingPeriod {
			live[id] = struct{}{}
		}
	}
	return errors.Join(refreshErr, m.updateVotingData(block.Height, live, false))
}

func (m *Module) refreshPendingPools() error {
	pending, err := m.db.PendingProposalPools()
	if err != nil {
		return err
	}
	var refreshErr error
	for _, row := range pending {
		if err := m.RefreshProposalVotingData(row.Height, row.ProposalID, true); err != nil {
			refreshErr = errors.Join(refreshErr, fmt.Errorf("recovering proposal %d pool: %w", row.ProposalID, err))
		}
	}
	return refreshErr
}

// RefreshProposalVotingData refreshes a single proposal at its live or closing height.
func (m *Module) RefreshProposalVotingData(height int64, id uint64, closed bool) error {
	return m.updateVotingData(height, map[uint64]struct{}{id: {}}, closed)
}

func (m *Module) updateVotingData(height int64, ids map[uint64]struct{}, closed bool) error {
	if len(ids) == 0 {
		return nil
	}
	// In XRPL EVM, gov counts votes before staking applies validator changes at EndBlock.
	poolHeight := height
	if closed {
		poolHeight--
	}
	if poolHeight <= 0 {
		return fmt.Errorf("no staking history before block %d", height)
	}
	pool, err := m.stakingModule.GetStakingPoolSnapshot(poolHeight)
	if err != nil {
		return fmt.Errorf("getting staking pool at height %d: %w", poolHeight, err)
	}
	var updateErr error
	for id := range ids {
		if closed {
			err = m.db.SaveClosingPool(id, pool)
		} else {
			var result *govtypesv1.TallyResult
			result, err = m.source.TallyResult(height, id)
			if err == nil {
				tally := types.NewTallyResult(id, result.YesCount, result.AbstainCount, result.NoCount, result.NoWithVetoCount, height)
				err = m.db.SaveProposalVotingData(tally, pool)
			}
		}
		if err != nil {
			updateErr = errors.Join(updateErr, fmt.Errorf("updating proposal %d at height %d: %w", id, height, err))
		}
	}
	return updateErr
}

// updateDeletedProposalStatus updates the proposal having the given id by setting its status
// to the one that represents a deleted proposal
func (m *Module) updateDeletedProposalStatus(height int64, id uint64) error {
	stored, err := m.db.GetProposal(id)
	if err != nil {
		return err
	}

	return m.db.UpdateProposal(
		types.NewProposalUpdate(
			stored.ID,
			types.ProposalStatusInvalid,
			stored.VotingStartTime,
			stored.VotingEndTime,
			stored.Expedited,
			height,
		),
	)
}

// handleParamChangeProposal updates params to the corresponding modules if a ParamChangeProposal has passed
func (m *Module) handleParamChangeProposal(height int64, moduleName string) (err error) {
	switch moduleName {
	case distrtypes.ModuleName:
		err = m.distrModule.UpdateParams(height)
		if err != nil {
			return fmt.Errorf("error while updating ParamChangeProposal %s params : %s", distrtypes.ModuleName, err)
		}
	case gov.ModuleName:
		err = m.UpdateParams(height)
		if err != nil {
			return fmt.Errorf("error while updating ParamChangeProposal %s params : %s", gov.ModuleName, err)
		}
	case minttypes.ModuleName:
		err = m.mintModule.UpdateParams(height)
		if err != nil {
			return fmt.Errorf("error while updating ParamChangeProposal %s params : %s", minttypes.ModuleName, err)
		}

		// Update the inflation
		err = m.mintModule.UpdateInflation()
		if err != nil {
			return fmt.Errorf("error while updating inflation with ParamChangeProposal: %s", err)
		}
	case slashingtypes.ModuleName:
		err = m.slashingModule.UpdateParams(height)
		if err != nil {
			return fmt.Errorf("error while updating ParamChangeProposal %s params : %s", slashingtypes.ModuleName, err)
		}
	case stakingtypes.ModuleName:
		err = m.stakingModule.UpdateParams(height)
		if err != nil {
			return fmt.Errorf("error while updating ParamChangeProposal %s params : %s", stakingtypes.ModuleName, err)
		}
	}

	return nil
}

func (m *Module) handlePassedProposal(proposal *govtypesv1.Proposal, height int64) error {
	if proposal.Status != govtypesv1.StatusPassed {
		// If proposal status is not passed, do nothing
		return nil
	}

	for _, msg := range proposal.Messages {
		var sdkMsg sdk.Msg
		err := m.cdc.UnpackAny(msg, &sdkMsg)
		if err != nil {
			return fmt.Errorf("error while unpacking proposal message: %s", err)
		}

		switch msg := sdkMsg.(type) {
		case *govtypesv1.MsgExecLegacyContent:
			err := m.handlePassedV1Beta1Proposal(proposal, msg, height)
			if err != nil {
				return err
			}

		default:
			err := m.handlePassedV1Proposal(proposal, msg, height)
			if err != nil {
				return err
			}
		}
	}

	return nil
}

// handlePassedV1Proposal handles a passed proposal that contains a v1 message (new version)
func (m *Module) handlePassedV1Proposal(proposal *govtypesv1.Proposal, msg sdk.Msg, height int64) error {
	switch msg := msg.(type) {
	case *upgradetypes.MsgSoftwareUpgrade:
		// Store software upgrade plan while SoftwareUpgradeProposal passed
		err := m.db.SaveSoftwareUpgradePlan(proposal.Id, msg.Plan, height)
		if err != nil {
			return fmt.Errorf("error while storing software upgrade plan: %s", err)
		}

	case *upgradetypes.MsgCancelUpgrade:
		// Delete software upgrade plan while CancelSoftwareUpgradeProposal passed
		err := m.db.DeleteSoftwareUpgradePlan(proposal.Id)
		if err != nil {
			return fmt.Errorf("error while deleting software upgrade plan: %s", err)
		}

	default:
		// Try to see if it's a param change proposal. This should be handled as last case
		// because it's the most generic one
		subspace, ok := getParamChangeSubspace(msg)
		if ok {
			err := m.handleParamChangeProposal(height, subspace)
			if err != nil {
				return err
			}
		}
	}

	return nil
}

// getParamChangeSubspace returns the subspace of the param change proposal, if any.
// If the message is not a param change proposal, it returns false
func getParamChangeSubspace(msg sdk.Msg) (string, bool) {
	switch msg.(type) {
	case *distrtypes.MsgUpdateParams:
		return distrtypes.ModuleName, true
	case *govtypesv1.MsgUpdateParams:
		return gov.ModuleName, true
	case *minttypes.MsgUpdateParams:
		return minttypes.ModuleName, true
	case *slashingtypes.MsgUpdateParams:
		return slashingtypes.ModuleName, true
	case *stakingtypes.MsgUpdateParams:
		return stakingtypes.ModuleName, true

	default:
		return "", false
	}
}

// handlePassedV1Beta1Proposal handles a passed proposal with a v1beta1 message (legacy)
func (m *Module) handlePassedV1Beta1Proposal(proposal *govtypesv1.Proposal, msg *govtypesv1.MsgExecLegacyContent, height int64) error {
	// Unpack proposal
	var content govtypesv1beta1.Content
	var protoCodec codec.ProtoCodec
	err := protoCodec.UnpackAny(msg.Content, &content)
	if err != nil {
		return fmt.Errorf("error while handling ParamChangeProposal: %s", err)
	}

	switch p := content.(type) {
	case *proposaltypes.ParameterChangeProposal:
		// Update params while ParameterChangeProposal passed
		for _, change := range p.Changes {
			err = m.handleParamChangeProposal(height, change.Subspace)
			if err != nil {
				return fmt.Errorf("error while updating params from ParamChangeProposal: %s", err)
			}
		}
	case *upgradetypes.SoftwareUpgradeProposal:
		// Store software upgrade plan while SoftwareUpgradeProposal passed
		err = m.db.SaveSoftwareUpgradePlan(proposal.Id, p.Plan, height)
		if err != nil {
			return fmt.Errorf("error while storing software upgrade plan: %s", err)
		}
	case *upgradetypes.CancelSoftwareUpgradeProposal:
		// Delete software upgrade plan while CancelSoftwareUpgradeProposal passed
		err = m.db.DeleteSoftwareUpgradePlan(proposal.Id)
		if err != nil {
			return fmt.Errorf("error while deleting software upgrade plan: %s", err)
		}
	}
	return nil
}
