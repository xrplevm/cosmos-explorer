package gov

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/xrplevm/cosmos-explorer/apps/callisto/types"
	"github.com/xrplevm/cosmos-explorer/apps/callisto/utils"

	sdk "github.com/cosmos/cosmos-sdk/types"
	distrtypes "github.com/cosmos/cosmos-sdk/x/distribution/types"
	govtypesv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	govtypesv1beta1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1beta1"

	juno "github.com/xrplevm/cosmos-explorer/packages/juno/types"
)

var msgFilter = map[string]bool{
	"/cosmos.gov.v1.MsgSubmitProposal": true,
	"/cosmos.gov.v1.MsgDeposit":        true,
	"/cosmos.gov.v1.MsgVote":           true,
	"/cosmos.gov.v1.MsgVoteWeighted":   true,

	"/cosmos.gov.v1beta1.MsgSubmitProposal": true,
	"/cosmos.gov.v1beta1.MsgDeposit":        true,
	"/cosmos.gov.v1beta1.MsgVote":           true,
	"/cosmos.gov.v1beta1.MsgVoteWeighted":   true,
}

// HandleMsgExec implements modules.AuthzMessageModule
func (m *Module) HandleMsgExec(index int, _ int, executedMsg juno.Message, tx *juno.Transaction) error {
	return m.HandleMsg(index, executedMsg, tx)
}

// HandleMsg implements modules.MessageModule
func (m *Module) HandleMsg(index int, msg juno.Message, tx *juno.Transaction) error {
	if _, ok := msgFilter[msg.GetType()]; !ok {
		return nil
	}

	switch msg.GetType() {
	case "/cosmos.gov.v1.MsgSubmitProposal":
		cosmosMsg := utils.UnpackMessage(m.cdc, msg.GetBytes(), &govtypesv1.MsgSubmitProposal{})
		return m.handleSubmitProposalEvent(tx, cosmosMsg.Proposer, sdk.StringifyEvents(tx.Events))
	case "/cosmos.gov.v1beta1.MsgSubmitProposal":
		cosmosMsg := utils.UnpackMessage(m.cdc, msg.GetBytes(), &govtypesv1beta1.MsgSubmitProposal{})
		return m.handleSubmitProposalEvent(tx, cosmosMsg.Proposer, sdk.StringifyEvents(tx.Events))

	case "/cosmos.gov.v1.MsgDeposit":
		cosmosMsg := utils.UnpackMessage(m.cdc, msg.GetBytes(), &govtypesv1.MsgDeposit{})
		return m.handleDepositEvent(tx, cosmosMsg.Depositor, sdk.StringifyEvents(tx.Events))
	case "/cosmos.gov.v1beta1.MsgDeposit":
		cosmosMsg := utils.UnpackMessage(m.cdc, msg.GetBytes(), &govtypesv1beta1.MsgDeposit{})
		return m.handleDepositEvent(tx, cosmosMsg.Depositor, sdk.StringifyEvents(tx.Events))

	case "/cosmos.gov.v1.MsgVote":
		cosmosMsg := utils.UnpackMessage(m.cdc, msg.GetBytes(), &govtypesv1.MsgVote{})
		return m.handleVoteEvent(tx, cosmosMsg.Voter, sdk.StringifyEvents(tx.Events))
	case "/cosmos.gov.v1beta1.MsgVote":
		cosmosMsg := utils.UnpackMessage(m.cdc, msg.GetBytes(), &govtypesv1beta1.MsgVote{})
		return m.handleVoteEvent(tx, cosmosMsg.Voter, sdk.StringifyEvents(tx.Events))

	case "/cosmos.gov.v1.MsgVoteWeighted":
		cosmosMsg := utils.UnpackMessage(m.cdc, msg.GetBytes(), &govtypesv1.MsgVoteWeighted{})
		return m.handleVoteEvent(tx, cosmosMsg.Voter, sdk.StringifyEvents(tx.Events))
	case "/cosmos.gov.v1beta1.MsgVoteWeighted":
		cosmosMsg := utils.UnpackMessage(m.cdc, msg.GetBytes(), &govtypesv1beta1.MsgVoteWeighted{})

		return m.handleVoteEvent(tx, cosmosMsg.Voter, sdk.StringifyEvents(tx.Events))
	}

	return nil
}

// handleSubmitProposalEvent allows to properly handle a handleSubmitProposalEvent
func (m *Module) handleSubmitProposalEvent(tx *juno.Transaction, proposer string, events sdk.StringEvents) error {
	// Get the proposal id
	proposalID, err := ProposalIDFromEvents(events)
	if err != nil {
		return fmt.Errorf("error while getting proposal id: %s", err)
	}

	// Get the proposal
	height := tx.Height
	proposal, err := m.source.Proposal(height, proposalID)
	if err != nil {
		if strings.Contains(err.Error(), codes.NotFound.String()) {
			// query the proposal details using the latest height stored in db
			// to fix the rpc error returning code = NotFound desc = proposal x doesn't exist
			block, err := m.db.GetLastBlockHeightAndTimestamp()
			if err != nil {
				return fmt.Errorf("error while getting latest block height: %s", err)
			}
			height = block.Height
			proposal, err = m.source.Proposal(height, proposalID)
			if err != nil {
				return fmt.Errorf("error while getting proposal: %s", err)
			}
		} else {
			return fmt.Errorf("error while getting proposal: %s", err)
		}
	}

	var addresses []types.Account
	for _, msg := range proposal.Messages {
		var sdkMsg sdk.Msg
		err := m.cdc.UnpackAny(msg, &sdkMsg)
		if err != nil {
			return fmt.Errorf("error while unpacking proposal message: %s", err)
		}

		switch msg := sdkMsg.(type) {
		case *distrtypes.MsgCommunityPoolSpend:
			addresses = append(addresses, types.NewAccount(msg.Recipient))
		case *govtypesv1.MsgExecLegacyContent:
			content, ok := msg.Content.GetCachedValue().(*distrtypes.CommunityPoolSpendProposal)
			if ok {
				addresses = append(addresses, types.NewAccount(content.Recipient))
			}
		}
	}

	err = m.db.SaveAccounts(addresses)
	if err != nil {
		return fmt.Errorf("error while storing proposal recipient: %s", err)
	}

	// Unpack the proposal interfaces
	err = proposal.UnpackInterfaces(m.cdc)
	if err != nil {
		return fmt.Errorf("error while unpacking proposal interfaces: %s", err)
	}

	// Store the proposal
	proposalObj := types.NewProposal(
		proposal.Id,
		proposal.Title,
		proposal.Summary,
		proposal.Metadata,
		proposal.Messages,
		proposal.Status.String(),
		*proposal.SubmitTime,
		*proposal.DepositEndTime,
		proposal.VotingStartTime,
		proposal.VotingEndTime,
		proposer,
		proposal.Expedited,
		height,
	)

	err = m.db.SaveProposals([]types.Proposal{proposalObj})
	if err != nil {
		return fmt.Errorf("error while saving proposal: %s", err)
	}

	// Submit proposal must have a deposit event with depositor equal to the proposer
	return m.handleDepositEvent(tx, proposer, events)
}

// handleDepositEvent allows to properly handle a handleDepositEvent
func (m *Module) handleDepositEvent(tx *juno.Transaction, depositor string, events sdk.StringEvents) error {
	// Get the proposal id
	proposalID, err := ProposalIDFromEvents(events)
	if err != nil {
		return fmt.Errorf("error while getting proposal id: %s", err)
	}

	deposit, err := m.source.ProposalDeposit(tx.Height, proposalID, depositor)
	if err != nil {
		return fmt.Errorf("error while getting proposal deposit: %s", err)
	}
	txTimestamp, err := time.Parse(time.RFC3339, tx.Timestamp)
	if err != nil {
		return fmt.Errorf("error while parsing time: %s", err)
	}

	return m.db.SaveDeposits([]types.Deposit{
		types.NewDeposit(proposalID, depositor, deposit.Amount, txTimestamp, tx.TxHash, tx.Height),
	})
}

// handleVoteEvent allows to properly handle a handleVoteEvent
func (m *Module) handleVoteEvent(tx *juno.Transaction, voter string, events sdk.StringEvents) error {
	// Get the proposal id
	proposalID, err := ProposalIDFromEvents(events)
	if err != nil {
		return fmt.Errorf("error while getting proposal id: %s", err)
	}

	txTimestamp, err := time.Parse(time.RFC3339, tx.Timestamp)
	if err != nil {
		return fmt.Errorf("error while parsing time: %s", err)
	}

	// Get the vote option
	weightVoteOptions, err := WeightVoteOptionsFromEvents(events)
	if err != nil {
		return fmt.Errorf("error while getting vote option: %s", err)
	}

	// Refresh turnout before showing the vote. Voting can close before the next periodic snapshot.
	refreshErr := errors.Join(
		m.UpdateProposalStakingPoolSnapshot(tx.Height, proposalID),
		m.UpdateProposalTallyResult(proposalID, tx.Height),
	)

	for _, weightVoteOption := range weightVoteOptions {
		vote := types.NewVote(proposalID, voter, weightVoteOption.Option, weightVoteOption.Weight, txTimestamp, tx.Height)
		err = m.db.SaveVote(vote)

		if err != nil {
			return errors.Join(refreshErr, fmt.Errorf("error while saving vote: %w", err))
		}
	}

	return refreshErr
}
