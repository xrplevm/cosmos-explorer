package gov

import (
	"database/sql"
	"encoding/hex"
	"fmt"
	"strconv"
	"time"

	govtypesv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	"github.com/xrplevm/cosmos-explorer/packages/juno/node"

	"github.com/rs/zerolog/log"

	modulestypes "github.com/xrplevm/cosmos-explorer/apps/callisto/modules/types"

	"github.com/spf13/cobra"
	parsecmdtypes "github.com/xrplevm/cosmos-explorer/packages/juno/cmd/parse/types"
	"github.com/xrplevm/cosmos-explorer/packages/juno/parser"
	"github.com/xrplevm/cosmos-explorer/packages/juno/types/config"

	"github.com/xrplevm/cosmos-explorer/apps/callisto/database"
	"github.com/xrplevm/cosmos-explorer/apps/callisto/modules/distribution"
	"github.com/xrplevm/cosmos-explorer/apps/callisto/modules/gov"
	"github.com/xrplevm/cosmos-explorer/apps/callisto/modules/mint"
	"github.com/xrplevm/cosmos-explorer/apps/callisto/modules/slashing"
	"github.com/xrplevm/cosmos-explorer/apps/callisto/modules/staking"
	"github.com/xrplevm/cosmos-explorer/apps/callisto/types"
	"github.com/xrplevm/cosmos-explorer/apps/callisto/utils"
)

// proposalCmd returns the Cobra command allowing to fix all things related to a proposal
func proposalCmd(parseConfig *parsecmdtypes.Config) *cobra.Command {
	return &cobra.Command{
		Use:   "proposal [id]",
		Short: "Get the description, votes and everything related to a proposal given its id",
		RunE: func(cmd *cobra.Command, args []string) error {
			proposalID, err := strconv.ParseUint(args[0], 10, 64)
			if err != nil {
				return err
			}

			parseCtx, err := parsecmdtypes.GetParserContext(config.Cfg, parseConfig)
			if err != nil {
				return err
			}

			cdc := utils.GetCodec()
			sources, err := modulestypes.BuildSources(config.Cfg.Node, cdc)
			if err != nil {
				return err
			}

			// Get the database
			db := database.Cast(parseCtx.Database)

			// Build expected modules of gov modules for handleParamChangeProposal
			distrModule := distribution.NewModule(sources.DistrSource, cdc, db)
			mintModule := mint.NewModule(sources.MintSource, cdc, db)
			slashingModule := slashing.NewModule(sources.SlashingSource, cdc, db)
			stakingModule := staking.NewModule(sources.StakingSource, cdc, db)

			// Build the gov module
			govModule := gov.NewModule(sources.GovSource, distrModule, mintModule, slashingModule, stakingModule, cdc, db)

			closingHeight, err := db.ProposalClosingHeight(proposalID)
			if err != nil && err != sql.ErrNoRows {
				return err
			}
			submitted, err := refreshProposalDetails(parseCtx, proposalID, govModule, err == sql.ErrNoRows)
			if err != nil {
				return err
			}

			err = refreshProposalDeposits(parseCtx, proposalID, govModule)
			if err != nil {
				return err
			}

			err = refreshProposalVotes(parseCtx, proposalID, govModule)
			if err != nil {
				return err
			}

			// Update the proposal to the latest status
			height, err := parseCtx.Node.LatestHeight()
			if err != nil {
				return fmt.Errorf("error while getting chain latest block height: %s", err)
			}

			proposal, err := govModule.ProposalAtHeight(height, proposalID)
			if err != nil || proposal == nil {
				return err
			}
			closed := types.VotingClosed(proposal.Status)
			if closed {
				if closingHeight == 0 {
					if proposal.VotingEndTime == nil {
						return fmt.Errorf("proposal %d has no voting end time", proposalID)
					}
					closingHeight, err = votingEndHeight(parseCtx.Node, submitted, height, *proposal.VotingEndTime)
					if err != nil {
						return err
					}
				}
				height = closingHeight
			}
			if err := govModule.ApplyProposal(height, proposal); err != nil {
				return err
			}
			if closed || proposal.Status == govtypesv1.StatusVotingPeriod {
				return govModule.RefreshProposalVotingData(height, proposalID, closed)
			}
			return nil
		},
	}
}

func votingEndHeight(n node.Node, submitted, latest int64, deadline time.Time) (int64, error) {
	return gov.VotingEndHeight(submitted, latest, deadline, func(height int64) (time.Time, error) {
		block, err := n.Block(height)
		if err != nil {
			return time.Time{}, err
		}
		return block.Block.Time, nil
	})
}

func refreshProposalDetails(parseCtx *parser.Context, proposalID uint64, govModule *gov.Module, required bool) (int64, error) {
	log.Debug().Msg("refreshing proposal details")

	// Get the tx that created the proposal
	txs, err := utils.QueryTxs(parseCtx.Node, fmt.Sprintf("submit_proposal.proposal_id=%d", proposalID))
	if err != nil {
		return 0, err
	}
	if len(txs) == 0 && !required {
		return 0, nil
	}
	if len(txs) != 1 {
		return 0, fmt.Errorf("expected one submission transaction for proposal %d, found %d", proposalID, len(txs))
	}

	tx, err := parseCtx.Node.Tx(hex.EncodeToString(txs[0].Tx.Hash()))
	if err != nil {
		return 0, err
	}

	// Handle the MsgSubmitProposal messages
	for index := range tx.Body.Messages {
		err = govModule.HandleMsg(index, tx.Body.Messages[index], tx)
		if err != nil {
			return 0, fmt.Errorf("error while handling MsgSubmitProposal: %w", err)
		}
	}

	return tx.Height, nil
}

func refreshProposalDeposits(parseCtx *parser.Context, proposalID uint64, govModule *gov.Module) error {
	log.Debug().Msg("refreshing proposal deposits")

	// Get the tx that deposited to the proposal
	txs, err := utils.QueryTxs(parseCtx.Node, fmt.Sprintf("proposal_deposit.proposal_id=%d", proposalID))
	if err != nil {
		return err
	}

	for _, tx := range txs {
		// Get the tx details
		junoTx, err := parseCtx.Node.Tx(hex.EncodeToString(tx.Tx.Hash()))
		if err != nil {
			return err
		}

		// Handle the MsgDeposit messages
		for index := range junoTx.Body.Messages {
			err = govModule.HandleMsg(index, junoTx.Body.Messages[index], junoTx)
			if err != nil {
				return fmt.Errorf("error while handling MsgDeposit: %s", err)
			}
		}
	}

	return nil
}

func refreshProposalVotes(parseCtx *parser.Context, proposalID uint64, govModule *gov.Module) error {
	log.Debug().Msg("refreshing proposal votes")

	// Get the tx that voted the proposal
	txs, err := utils.QueryTxs(parseCtx.Node, fmt.Sprintf("proposal_vote.proposal_id=%d", proposalID))
	if err != nil {
		return err
	}

	for _, tx := range txs {
		// Get the tx details
		junoTx, err := parseCtx.Node.Tx(hex.EncodeToString(tx.Tx.Hash()))
		if err != nil {
			return err
		}

		for index, msg := range junoTx.Body.Messages {
			err = govModule.HandleMsg(index, msg, junoTx)
			if err != nil {
				return fmt.Errorf("error while handling MsgVote: %s", err)
			}
		}
	}

	return nil
}
