package database

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	upgradetypes "cosmossdk.io/x/upgrade/types"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	govtypesv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	dbtypes "github.com/xrplevm/cosmos-explorer/apps/callisto/database/types"
	"github.com/xrplevm/cosmos-explorer/apps/callisto/types"
)

// SaveGovParams saves the given x/gov parameters inside the database
func (db *Db) SaveGovParams(params *types.GovParams) error {
	paramsBz, err := json.Marshal(&params.Params)
	if err != nil {
		return fmt.Errorf("error while marshalling gov params: %s", err)
	}

	stmt := `
INSERT INTO gov_params(params, height) 
VALUES ($1, $2) 
ON CONFLICT (one_row_id) DO UPDATE
	SET params = excluded.params,
		height = excluded.height
WHERE gov_params.height <= excluded.height`
	_, err = db.SQL.Exec(stmt, string(paramsBz), params.Height)
	if err != nil {
		return fmt.Errorf("error while storing gov params: %s", err)
	}

	return nil
}

// GetGovParams returns the most recent governance parameters
func (db *Db) GetGovParams() (*types.GovParams, error) {
	var rows []dbtypes.GovParamsRow
	err := db.Sqlx.Select(&rows, `SELECT * FROM gov_params`)
	if err != nil {
		return nil, err
	}

	if len(rows) == 0 {
		return nil, nil
	}

	row := rows[0]

	var params govtypesv1.Params
	err = json.Unmarshal([]byte(row.Params), &params)
	if err != nil {
		return nil, err
	}

	return types.NewGovParams(&params, row.Height), nil
}

// --------------------------------------------------------------------------------------------------------------------

// marshalProposalMessages returns the JSON array stored in proposal.content
func (db *Db) marshalProposalMessages(messages []*codectypes.Any) (string, error) {
	jsonMessages := make([]string, 0, len(messages))
	for _, msg := range messages {
		contentBz, err := db.cdc.MarshalJSON(msg)
		if err != nil {
			return "", fmt.Errorf("error while marshalling proposal msg: %s", err)
		}
		jsonMessages = append(jsonMessages, string(contentBz))
	}
	return fmt.Sprintf("[%s]", strings.Join(jsonMessages, ",")), nil
}

// Once voting ends, proposal.height is the closing block, even after a later repair.
const votingClosed = `status IN ('PROPOSAL_STATUS_PASSED', 'PROPOSAL_STATUS_REJECTED', 'PROPOSAL_STATUS_FAILED')`

// SaveProposals stores proposals without replacing newer state on block replay.
func (db *Db) SaveProposals(proposals []types.Proposal) error {
	if len(proposals) == 0 {
		return nil
	}

	var accounts []types.Account

	proposalsQuery := `
INSERT INTO proposal(
	id, title, description, metadata, content, proposer_address, status,
	submit_time, deposit_end_time, voting_start_time, voting_end_time, expedited, height
) VALUES`
	var proposalsParams []interface{}

	for i, proposal := range proposals {
		// Prepare the account query
		accounts = append(accounts, types.NewAccount(proposal.Proposer))

		// Prepare the proposal query
		vi := i * 13
		proposalsQuery += fmt.Sprintf("($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d),",
			vi+1, vi+2, vi+3, vi+4, vi+5, vi+6, vi+7, vi+8, vi+9, vi+10, vi+11, vi+12, vi+13)

		content, err := db.marshalProposalMessages(proposal.Messages)
		if err != nil {
			return err
		}

		proposalsParams = append(proposalsParams,
			proposal.ID,
			proposal.Title,
			proposal.Summary,
			proposal.Metadata,
			content,
			proposal.Proposer,
			proposal.Status,
			proposal.SubmitTime,
			proposal.DepositEndTime,
			proposal.VotingStartTime,
			proposal.VotingEndTime,
			proposal.Expedited,
			proposal.Height,
		)
	}

	// Store the proposers accounts
	err := db.SaveAccounts(accounts)
	if err != nil {
		return fmt.Errorf("error while storing proposers accounts: %s", err)
	}

	// Store the proposals
	proposalsQuery = proposalsQuery[:len(proposalsQuery)-1] // Remove trailing ","
	proposalsQuery += `
ON CONFLICT (id) DO UPDATE 
	SET title = excluded.title,
  		description = excluded.description,
		content = excluded.content,
		proposer_address = excluded.proposer_address,
		status = excluded.status,
		submit_time = excluded.submit_time,
		deposit_end_time = excluded.deposit_end_time,
		voting_start_time = excluded.voting_start_time,
		voting_end_time = excluded.voting_end_time,
		expedited = excluded.expedited,
		height = excluded.height
WHERE proposal.height <= excluded.height AND (proposal.` + votingClosed + `) IS NOT TRUE`
	_, err = db.SQL.Exec(proposalsQuery, proposalsParams...)
	if err != nil {
		return fmt.Errorf("error while storing proposals: %s", err)
	}

	return nil
}

// GetProposal returns the proposal with the given id, or nil if not found
func (db *Db) GetProposal(id uint64) (types.Proposal, error) {
	var rows []*dbtypes.ProposalRow
	err := db.SQL.Select(&rows, `SELECT * FROM proposal WHERE id = $1`, id)
	if err != nil {
		return types.Proposal{}, fmt.Errorf("error while getting proposal %d: %s", id, err)
	}

	if len(rows) == 0 {
		return types.Proposal{}, nil
	}

	row := rows[0]

	trimContent := strings.TrimPrefix(row.Content, "{")
	trimContent = strings.TrimPrefix(trimContent, "}")
	jsonMessages := strings.Split(trimContent, ",")

	var messages []*codectypes.Any
	for _, jsonMessage := range jsonMessages {
		var msg codectypes.Any
		err = db.cdc.UnmarshalJSON([]byte(jsonMessage), &msg)
		if err != nil {
			return types.Proposal{}, err
		}
		messages = append(messages, &msg)
	}

	proposal := types.NewProposal(
		row.ProposalID,
		row.Title,
		row.Description,
		row.Metadata,
		messages,
		row.Status,
		row.SubmitTime,
		row.DepositEndTime,
		dbtypes.NullTimeToTime(row.VotingStartTime),
		dbtypes.NullTimeToTime(row.VotingEndTime),
		row.Proposer,
		row.Expedited,
		row.Height,
	)
	return proposal, nil
}

// ProposalClosingHeight returns zero while the proposal is open.
func (db *Db) ProposalClosingHeight(id uint64) (int64, error) {
	var height int64
	err := db.SQL.Get(&height, `SELECT CASE WHEN `+votingClosed+` THEN height ELSE 0 END FROM proposal WHERE id = $1`, id)
	return height, err
}

type PendingProposalPool struct {
	ProposalID uint64 `db:"id"`
	Height     int64  `db:"height"`
}

func (db *Db) PendingProposalPools() ([]PendingProposalPool, error) {
	var rows []PendingProposalPool
	err := db.SQL.Select(&rows, `
SELECT p.id, p.height FROM proposal p
LEFT JOIN proposal_staking_pool_snapshot s ON s.proposal_id = p.id
WHERE `+votingClosed+` AND p.height > 1 AND s.height IS DISTINCT FROM p.height - 1`)
	return rows, err
}

// GetOpenProposalsIds returns all the ids of the proposals that are in deposit or voting period at the given block time
func (db *Db) GetOpenProposalsIds(blockTime time.Time) ([]uint64, error) {
	var ids []uint64
	stmt := `SELECT id FROM proposal WHERE status = $1 OR status = $2`
	err := db.Sqlx.Select(&ids, stmt, govtypesv1.StatusDepositPeriod.String(), govtypesv1.StatusVotingPeriod.String())
	if err != nil {
		return ids, err
	}

	// Get also the invalid status proposals due to gRPC failure but still are in deposit period or voting period
	var idsInvalid []uint64
	stmt = `SELECT id FROM proposal WHERE status = $1 AND (voting_end_time > $2 OR deposit_end_time > $2)`
	err = db.Sqlx.Select(&idsInvalid, stmt, types.ProposalStatusInvalid, blockTime)
	ids = append(ids, idsInvalid...)

	return ids, err
}

// --------------------------------------------------------------------------------------------------------------------

// UpdateProposal updates a proposal stored inside the database
func (db *Db) UpdateProposal(update types.ProposalUpdate) error {
	return StoreProposalUpdate(db.SQL, update, nil, update.Height)
}

// UpdateProposalWithContent is UpdateProposal that also replaces the stored messages, in one
// statement. The chain can rewrite a proposal's messages after submission: x/fastupgrade sets
// the upgrade plan height when it closes a vote early.
func (db *Db) UpdateProposalWithContent(update types.ProposalUpdate, messages []*codectypes.Any) error {
	content, err := db.marshalProposalMessages(messages)
	if err != nil {
		return err
	}

	return StoreProposalUpdate(db.SQL, update, &content, update.Height)
}

// StoreProposalUpdate also accepts a migration transaction. A backfill can observe
// a final result at a later block than the height it must store.
func StoreProposalUpdate(db sqlx.Execer, update types.ProposalUpdate, content *string, asOf int64) error {
	const stmt = `
UPDATE proposal
SET status = $1, voting_start_time = $2, voting_end_time = $3, expedited = $4,
    content = COALESCE($5, content), height = $6
WHERE id = $7 AND height <= $8`
	args := []any{update.Status, update.VotingStartTime, update.VotingEndTime, update.Expedited, content, update.Height, update.ProposalID, asOf}
	query := stmt + ` AND ((` + votingClosed + `) IS NOT TRUE OR (height = $6 AND status = $1))`
	if tally := update.FinalTally; tally != nil {
		// A confirmed close supersedes legacy tallies saved at the chain tip.
		query = `WITH closed AS (` + stmt + ` RETURNING id, height)
` + insertTally + `SELECT id, $9, $10, $11, $12, height FROM closed` + replaceTally
		args = append(args, tally.YesCount, tally.AbstainCount, tally.NoCount, tally.NoWithVetoCount)
	}
	_, err := db.Exec(query, args...)
	if err != nil {
		return fmt.Errorf("error while updating proposal %d: %s", update.ProposalID, err)
	}

	return nil
}

// SaveDeposits allows to save multiple deposits
func (db *Db) SaveDeposits(deposits []types.Deposit) error {
	if len(deposits) == 0 {
		return nil
	}

	query := `INSERT INTO proposal_deposit (proposal_id, depositor_address, 
		amount, timestamp, transaction_hash, height) VALUES `
	var param []interface{}
	var accounts []types.Account
	for i, deposit := range deposits {
		vi := i * 6

		accounts = append(accounts, types.NewAccount(deposit.Depositor))

		query += fmt.Sprintf("($%d,$%d,$%d,$%d,$%d,$%d),", vi+1, vi+2, vi+3, vi+4, vi+5, vi+6)
		param = append(param, deposit.ProposalID,
			deposit.Depositor,
			pq.Array(dbtypes.NewDbCoins(deposit.Amount)),
			deposit.Timestamp,
			deposit.TransactionHash,
			deposit.Height,
		)
	}

	// Store depositors accounts
	err := db.SaveAccounts(accounts)
	if err != nil {
		return fmt.Errorf("error while storing depositors accounts: %s", err)
	}

	query = query[:len(query)-1] // Remove trailing ","
	query += `
ON CONFLICT ON CONSTRAINT unique_deposit DO UPDATE
	SET amount = excluded.amount,
		timestamp = excluded.timestamp,
		height = excluded.height
WHERE proposal_deposit.height <= excluded.height`
	_, err = db.SQL.Exec(query, param...)
	if err != nil {
		return fmt.Errorf("error while storing deposits: %s", err)
	}

	return nil
}

// --------------------------------------------------------------------------------------------------------------------

// SaveVote allows to save for the given height and the message vote
func (db *Db) SaveVote(vote types.Vote) error {
	query := `
INSERT INTO proposal_vote (proposal_id, voter_address, option, weight, timestamp, height)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT ON CONSTRAINT unique_vote DO UPDATE
	SET weight = excluded.weight, 
		timestamp = excluded.timestamp,
		height = excluded.height
WHERE proposal_vote.height <= excluded.height`

	// Store the voter account
	err := db.SaveAccounts([]types.Account{types.NewAccount(vote.Voter)})
	if err != nil {
		return fmt.Errorf("error while storing voter account: %s", err)
	}

	_, err = db.SQL.Exec(query, vote.ProposalID, vote.Voter, vote.Option.String(), vote.Weight, vote.Timestamp, vote.Height)
	if err != nil {
		return fmt.Errorf("error while storing vote for proposal %d: %s", vote.ProposalID, err)
	}

	return nil
}

const insertTally = `INSERT INTO proposal_tally_result(proposal_id, yes, abstain, no, no_with_veto, height) `

const replaceTally = `
ON CONFLICT ON CONSTRAINT unique_tally_result DO UPDATE
	SET yes = excluded.yes,
	    abstain = excluded.abstain,
	    no = excluded.no,
	    no_with_veto = excluded.no_with_veto,
	    height = excluded.height`
const updateTally = replaceTally + ` WHERE proposal_tally_result.height <= excluded.height`

// SaveTallyResults stores genesis tallies without staking pool snapshots.
func (db *Db) SaveTallyResults(tallys []types.TallyResult) error {
	if len(tallys) == 0 {
		return nil
	}

	query := insertTally + `VALUES`

	var param []interface{}
	for i, tally := range tallys {
		vi := i * 6
		query += fmt.Sprintf("($%d,$%d,$%d,$%d,$%d,$%d),", vi+1, vi+2, vi+3, vi+4, vi+5, vi+6)
		param = append(param, tally.ProposalID,
			tally.Yes,
			tally.Abstain,
			tally.No,
			tally.NoWithVeto,
			tally.Height,
		)
	}

	query = query[:len(query)-1] // Remove trailing ","
	query += updateTally
	_, err := db.SQL.Exec(query, param...)
	if err != nil {
		return fmt.Errorf("error while storing tally result: %s", err)
	}

	return nil
}

// --------------------------------------------------------------------------------------------------------------------

const insertPool = `INSERT INTO proposal_staking_pool_snapshot (proposal_id, bonded_tokens, not_bonded_tokens, height) `
const replacePool = `
ON CONFLICT ON CONSTRAINT unique_staking_pool_snapshot DO UPDATE
	SET bonded_tokens = excluded.bonded_tokens,
	    not_bonded_tokens = excluded.not_bonded_tokens,
	    height = excluded.height`

func (db *Db) SaveClosingPool(id uint64, pool *types.PoolSnapshot) error {
	_, err := db.SQL.Exec(insertPool+`SELECT id, $2, $3, $4 FROM proposal
WHERE id = $1 AND `+votingClosed+` AND height = $4::bigint + 1`+replacePool,
		id, pool.BondedTokens.String(), pool.NotBondedTokens.String(), pool.Height)
	return err
}

// SaveProposalVotingData atomically stores a live tally and its pool.
func (db *Db) SaveProposalVotingData(tally types.TallyResult, pool *types.PoolSnapshot) error {
	if pool == nil {
		return fmt.Errorf("missing staking pool for proposal %d", tally.ProposalID)
	}
	if pool.Height != tally.Height {
		return fmt.Errorf("proposal %d: expected staking pool height %d, got %d", tally.ProposalID, tally.Height, pool.Height)
	}

	const stmt = `
WITH saved_tally AS (
	` + insertTally + `SELECT id, $2, $3, $4, $5, $6 FROM proposal
	WHERE id = $1 AND (` + votingClosed + `) IS NOT TRUE AND NOT EXISTS (
		SELECT 1 FROM proposal_staking_pool_snapshot WHERE proposal_id = $1 AND height > $6
	) FOR UPDATE
	` + updateTally + `
	RETURNING proposal_id
)
` + insertPool + `SELECT proposal_id, $7, $8, $6 FROM saved_tally` + replacePool

	_, err := db.SQL.Exec(stmt, tally.ProposalID, tally.Yes, tally.Abstain, tally.No, tally.NoWithVeto,
		tally.Height, pool.BondedTokens.String(), pool.NotBondedTokens.String())
	if err != nil {
		return fmt.Errorf("storing voting data for proposal %d: %w", tally.ProposalID, err)
	}
	return nil
}

// SaveProposalValidatorsStatusesSnapshots allows to save the given validator statuses snapshots
func (db *Db) SaveProposalValidatorsStatusesSnapshots(snapshots []types.ProposalValidatorStatusSnapshot) error {
	if len(snapshots) == 0 {
		return nil
	}

	stmt := `
INSERT INTO proposal_validator_status_snapshot (proposal_id, validator_address, voting_power, status, jailed, height) 
VALUES `

	var args []interface{}
	for i, snapshot := range snapshots {
		si := i * 6

		stmt += fmt.Sprintf("($%d,$%d,$%d,$%d,$%d,$%d),", si+1, si+2, si+3, si+4, si+5, si+6)
		args = append(args,
			snapshot.ProposalID, snapshot.ValidatorConsAddress, snapshot.ValidatorVotingPower,
			snapshot.ValidatorStatus, snapshot.ValidatorJailed, snapshot.Height)
	}

	stmt = stmt[:len(stmt)-1]
	stmt += `
ON CONFLICT ON CONSTRAINT unique_validator_status_snapshot DO UPDATE 
	SET voting_power = excluded.voting_power, 
		status = excluded.status, 
		jailed = excluded.jailed,
		height = excluded.height
WHERE proposal_validator_status_snapshot.height <= excluded.height`
	_, err := db.SQL.Exec(stmt, args...)
	if err != nil {
		return fmt.Errorf("error while storing proposal validator statuses snapshots: %s", err)
	}

	return nil
}

// SaveSoftwareUpgradePlan allows to save the given software upgrade plan with its proposal id
func (db *Db) SaveSoftwareUpgradePlan(proposalID uint64, plan upgradetypes.Plan, height int64) error {

	stmt := `
INSERT INTO software_upgrade_plan(proposal_id, plan_name, upgrade_height, info, height)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (proposal_id) DO UPDATE SET
	plan_name = excluded.plan_name,
	upgrade_height = excluded.upgrade_height,
	info = excluded.info,
	height = excluded.height
WHERE software_upgrade_plan.height <= excluded.height`

	_, err := db.SQL.Exec(stmt,
		proposalID, plan.Name, plan.Height, plan.Info, height)
	if err != nil {
		return fmt.Errorf("error while storing software upgrade plan for proposal %d: %s", proposalID, err)
	}

	return nil
}

// SaveFastUpgradeEvents stores the given x/fastupgrade events. An event that is
// already stored is left as it is, so a block can be parsed again.
func (db *Db) SaveFastUpgradeEvents(events []types.FastUpgradeEvent) error {
	stmt := `
INSERT INTO fast_upgrade_event(proposal_id, type, upgrade_height, reason, height)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT ON CONSTRAINT unique_fast_upgrade_event DO NOTHING`

	for _, event := range events {
		_, err := db.SQL.Exec(stmt, event.ProposalID, event.Type, event.UpgradeHeight, event.Reason, event.Height)
		if err != nil {
			return fmt.Errorf("error while storing fast upgrade event for proposal %d: %s", event.ProposalID, err)
		}
	}

	return nil
}

// DeleteSoftwareUpgradePlan allows to delete a SoftwareUpgradePlan with proposal ID
func (db *Db) DeleteSoftwareUpgradePlan(proposalID uint64) error {
	stmt := `DELETE FROM software_upgrade_plan WHERE proposal_id = $1`

	_, err := db.SQL.Exec(stmt, proposalID)
	if err != nil {
		return fmt.Errorf("error while deleting software upgrade plan for proposal %d: %s", proposalID, err)
	}

	return nil
}

// CheckSoftwareUpgradePlan returns true if an upgrade is scheduled at the given height
func (db *Db) CheckSoftwareUpgradePlan(upgradeHeight int64) (bool, error) {
	var exist bool

	stmt := `SELECT EXISTS (SELECT 1 FROM software_upgrade_plan WHERE upgrade_height=$1)`
	err := db.SQL.QueryRow(stmt, upgradeHeight).Scan(&exist)
	if err != nil {
		return exist, fmt.Errorf("error while checking software upgrade plan existence: %s", err)
	}

	return exist, nil
}

// TruncateSoftwareUpgradePlan delete software upgrade plans once the upgrade height passed
func (db *Db) TruncateSoftwareUpgradePlan(height int64) error {
	stmt := `DELETE FROM software_upgrade_plan WHERE upgrade_height <= $1`

	_, err := db.SQL.Exec(stmt, height)
	if err != nil {
		return fmt.Errorf("error while deleting software upgrade plan: %s", err)
	}

	return nil
}
