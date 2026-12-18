package types

import (
	"fmt"
	"time"

	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"

	govtypesv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
)

const (
	ProposalStatusInvalid = "PROPOSAL_STATUS_INVALID"
)

// GovParams contains the data of the x/gov module parameters
type GovParams struct {
	*govtypesv1.Params
	Height int64 `json:"height" ymal:"height"`
}

func NewGovParams(params *govtypesv1.Params, height int64) *GovParams {
	return &GovParams{
		Params: params,
		Height: height,
	}
}

// --------------------------------------------------------------------------------------------------------------------

func VotingClosed(status govtypesv1.ProposalStatus) bool {
	return status == govtypesv1.StatusPassed || status == govtypesv1.StatusRejected || status == govtypesv1.StatusFailed
}

// Proposal represents a single governance proposal
type Proposal struct {
	ID              uint64
	Title           string
	Summary         string
	Metadata        string
	Messages        []*codectypes.Any
	Status          string
	SubmitTime      time.Time
	DepositEndTime  time.Time
	VotingStartTime *time.Time
	VotingEndTime   *time.Time
	Proposer        string
	Expedited       bool
	Height          int64
}

// NewProposal return a new Proposal instance
func NewProposal(
	proposalID uint64,
	title string,
	summary string,
	metadata string,
	messages []*codectypes.Any,
	status string,
	submitTime time.Time,
	depositEndTime time.Time,
	votingStartTime *time.Time,
	votingEndTime *time.Time,
	proposer string,
	expedited bool,
	height int64,
) Proposal {
	return Proposal{
		ID:              proposalID,
		Title:           title,
		Summary:         summary,
		Metadata:        metadata,
		Messages:        messages,
		Status:          status,
		SubmitTime:      submitTime,
		DepositEndTime:  depositEndTime,
		VotingStartTime: votingStartTime,
		VotingEndTime:   votingEndTime,
		Proposer:        proposer,
		Expedited:       expedited,
		Height:          height,
	}
}

func ProposalUpdateAt(proposal *govtypesv1.Proposal, height int64) (ProposalUpdate, error) {
	update := NewProposalUpdate(proposal.Id, proposal.Status.String(), proposal.VotingStartTime, proposal.VotingEndTime, proposal.Expedited, height)
	if VotingClosed(proposal.Status) {
		if proposal.FinalTallyResult == nil {
			return ProposalUpdate{}, fmt.Errorf("proposal %d has no final tally", proposal.Id)
		}
		update.FinalTally = proposal.FinalTallyResult
	}
	return update, nil
}

// ProposalUpdate contains the data that should be used when updating a governance proposal.
// Expedited is part of it: x/gov turns an expedited proposal that fails into a regular one.
type ProposalUpdate struct {
	FinalTally      *govtypesv1.TallyResult
	ProposalID      uint64
	Status          string
	VotingStartTime *time.Time
	VotingEndTime   *time.Time
	Expedited       bool
	Height          int64
}

// NewProposalUpdate allows to build a new ProposalUpdate instance
func NewProposalUpdate(
	proposalID uint64, status string, votingStartTime, votingEndTime *time.Time, expedited bool, height int64,
) ProposalUpdate {
	return ProposalUpdate{
		ProposalID:      proposalID,
		Status:          status,
		VotingStartTime: votingStartTime,
		VotingEndTime:   votingEndTime,
		Expedited:       expedited,
		Height:          height,
	}
}

// -------------------------------------------------------------------------------------------------------------------

// Deposit contains the data of a single deposit made towards a proposal
type Deposit struct {
	ProposalID      uint64
	Depositor       string
	Amount          sdk.Coins
	Timestamp       time.Time
	TransactionHash string
	Height          int64
}

// NewDeposit return a new Deposit instance
func NewDeposit(
	proposalID uint64,
	depositor string,
	amount sdk.Coins,
	timestamp time.Time,
	transactionHash string,
	height int64,
) Deposit {
	return Deposit{
		ProposalID:      proposalID,
		Depositor:       depositor,
		Amount:          amount,
		Timestamp:       timestamp,
		TransactionHash: transactionHash,
		Height:          height,
	}
}

// -------------------------------------------------------------------------------------------------------------------

// Vote contains the data of a single proposal vote
type Vote struct {
	ProposalID uint64
	Voter      string
	Option     govtypesv1.VoteOption
	Weight     string
	Timestamp  time.Time
	Height     int64
}

// NewVote return a new Vote instance
func NewVote(
	proposalID uint64,
	voter string,
	option govtypesv1.VoteOption,
	weight string,
	timestamp time.Time,
	height int64,
) Vote {
	return Vote{
		ProposalID: proposalID,
		Voter:      voter,
		Option:     option,
		Weight:     weight,
		Timestamp:  timestamp,
		Height:     height,
	}
}

// -------------------------------------------------------------------------------------------------------------------

// FastUpgradeEvent is a block event that x/fastupgrade emitted about a proposal.
// Type is the chain's event type, and Reason is set only when the timer was dropped.
type FastUpgradeEvent struct {
	ProposalID    uint64
	Type          string
	UpgradeHeight int64
	Reason        string
	Height        int64
}

// NewFastUpgradeEvent return a new FastUpgradeEvent instance
func NewFastUpgradeEvent(proposalID uint64, eventType string, upgradeHeight int64, reason string, height int64) FastUpgradeEvent {
	return FastUpgradeEvent{
		ProposalID:    proposalID,
		Type:          eventType,
		UpgradeHeight: upgradeHeight,
		Reason:        reason,
		Height:        height,
	}
}

// -------------------------------------------------------------------------------------------------------------------

// TallyResult contains the data about the final results of a proposal
type TallyResult struct {
	ProposalID uint64
	Yes        string
	Abstain    string
	No         string
	NoWithVeto string
	Height     int64
}

// NewTallyResult return a new TallyResult instance
func NewTallyResult(
	proposalID uint64,
	yes string,
	abstain string,
	no string,
	noWithVeto string,
	height int64,
) TallyResult {
	return TallyResult{
		ProposalID: proposalID,
		Yes:        yes,
		Abstain:    abstain,
		No:         no,
		NoWithVeto: noWithVeto,
		Height:     height,
	}
}

// -------------------------------------------------------------------------------------------------------------------

// ProposalValidatorStatusSnapshot represents a single snapshot of the status of a validator associated
// with a single proposal
type ProposalValidatorStatusSnapshot struct {
	ProposalID           uint64
	ValidatorConsAddress string
	ValidatorVotingPower int64
	ValidatorStatus      stakingtypes.BondStatus
	ValidatorJailed      bool
	Height               int64
}

// NewProposalValidatorStatusSnapshot returns a new ProposalValidatorStatusSnapshot instance
func NewProposalValidatorStatusSnapshot(
	proposalID uint64,
	validatorConsAddr string,
	validatorVotingPower int64,
	validatorStatus stakingtypes.BondStatus,
	validatorJailed bool,
	height int64,
) ProposalValidatorStatusSnapshot {
	return ProposalValidatorStatusSnapshot{
		ProposalID:           proposalID,
		ValidatorStatus:      validatorStatus,
		ValidatorConsAddress: validatorConsAddr,
		ValidatorVotingPower: validatorVotingPower,
		ValidatorJailed:      validatorJailed,
		Height:               height,
	}
}
