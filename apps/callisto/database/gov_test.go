package database_test

import (
	"fmt"
	"time"

	"cosmossdk.io/math"
	upgradetypes "cosmossdk.io/x/upgrade/types"
	gov "github.com/cosmos/cosmos-sdk/x/gov/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"

	codectypes "github.com/cosmos/cosmos-sdk/codec/types"

	v7 "github.com/xrplevm/cosmos-explorer/apps/callisto/database/migrate/v7"
	govmodule "github.com/xrplevm/cosmos-explorer/apps/callisto/modules/gov"
	"github.com/xrplevm/cosmos-explorer/apps/callisto/testutils"
	"github.com/xrplevm/cosmos-explorer/apps/callisto/types"

	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	govtypesv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"

	dbtypes "github.com/xrplevm/cosmos-explorer/apps/callisto/database/types"
)

func (suite *DbTestSuite) TestBigDipperDb_SaveGovParams() {
	params := govtypesv1.Params{
		MinDeposit:                 []sdk.Coin{sdk.NewCoin("uatom", math.NewInt(1000))},
		MaxDepositPeriod:           testutils.NewDurationPointer(time.Duration(int64(300000000000))),
		VotingPeriod:               testutils.NewDurationPointer(time.Duration(int64(300000))),
		Quorum:                     "0.5",
		Threshold:                  "0.3",
		VetoThreshold:              "0.15",
		MinInitialDepositRatio:     "0",
		BurnVoteQuorum:             false,
		BurnProposalDepositPrevote: false,
		BurnVoteVeto:               false,
	}

	original := types.NewGovParams(&params, 10)

	err := suite.database.SaveGovParams(original)
	suite.Require().NoError(err)

	stored, err := suite.database.GetGovParams()
	suite.Require().NoError(err)
	suite.Require().Equal(original, stored)

	// ----------------------------------------------------------------------------------------------------------------
	// Try updating with a lower height
	params.BurnVoteQuorum = false
	updated := types.NewGovParams(&params, 9)

	err = suite.database.SaveGovParams(updated)
	suite.Require().NoError(err)

	stored, err = suite.database.GetGovParams()
	suite.Require().NoError(err)
	suite.Require().Equal(original, stored)

	// ----------------------------------------------------------------------------------------------------------------
	// Try updating with the same height
	params.BurnProposalDepositPrevote = true
	updated = types.NewGovParams(&params, 10)

	err = suite.database.SaveGovParams(updated)
	suite.Require().NoError(err)

	stored, err = suite.database.GetGovParams()
	suite.Require().NoError(err)
	suite.Require().Equal(updated, stored)

	// ----------------------------------------------------------------------------------------------------------------
	// Try updating with a higher height
	params.BurnVoteVeto = true
	updated = types.NewGovParams(&params, 11)

	err = suite.database.SaveGovParams(updated)
	suite.Require().NoError(err)

	stored, err = suite.database.GetGovParams()
	suite.Require().NoError(err)
	suite.Require().Equal(updated, stored)
}

// -------------------------------------------------------------------------------------------------------------------

func (suite *DbTestSuite) getProposalRow(id int) types.Proposal {
	proposer := suite.getAccount("cosmos1z4hfrxvlgl4s8u4n5ngjcw8kdqrcv43599amxs")

	msgAny, err := codectypes.NewAnyWithValue(&govtypesv1.MsgUpdateParams{
		Authority: authtypes.NewModuleAddress(gov.ModuleName).String(),
		Params: govtypesv1.Params{
			MinDeposit:                 []sdk.Coin{sdk.NewCoin("uatom", math.NewInt(1000))},
			MaxDepositPeriod:           testutils.NewDurationPointer(time.Duration(int64(300000000000))),
			VotingPeriod:               testutils.NewDurationPointer(time.Duration(int64(300000))),
			Quorum:                     "0.5",
			Threshold:                  "0.3",
			VetoThreshold:              "0.15",
			MinInitialDepositRatio:     "0",
			BurnVoteQuorum:             false,
			BurnProposalDepositPrevote: false,
			BurnVoteVeto:               false,
		},
	})
	suite.Require().NoError(err)

	proposal := types.NewProposal(
		uint64(id),
		fmt.Sprintf("Proposal %d", id),
		fmt.Sprintf("Description of proposal %d", id),
		fmt.Sprintf("Metadata of proposal %d", id),
		[]*codectypes.Any{msgAny},
		govtypesv1.StatusVotingPeriod.String(),
		time.Date(2020, 1, 1, 00, 00, 00, 000, time.UTC),
		time.Date(2020, 1, 1, 01, 00, 00, 000, time.UTC),
		testutils.NewTimePointer(time.Date(2020, 1, 1, 02, 00, 00, 000, time.UTC)),
		testutils.NewTimePointer(time.Date(2020, 1, 1, 03, 00, 00, 000, time.UTC)),
		proposer.String(),
		false,
		10,
	)

	err = suite.database.SaveProposals([]types.Proposal{proposal})
	suite.Require().NoError(err)

	return proposal
}

func (suite *DbTestSuite) TestBigDipperDb_MigrateV7() {
	one := suite.getProposalRow(1)
	two := suite.getProposalRow(2)
	_, err := suite.database.SQL.Exec(`ALTER TABLE proposal DROP COLUMN expedited, DROP COLUMN height; DROP TABLE fast_upgrade_event`)
	suite.Require().NoError(err)

	for _, flags := range []map[uint64]bool{{1: true, 2: false}, {1: false, 2: true}} {
		updates := []types.ProposalUpdate{
			types.NewProposalUpdate(1, one.Status, one.VotingStartTime, one.VotingEndTime, flags[1], 20),
			types.NewProposalUpdate(2, two.Status, two.VotingStartTime, two.VotingEndTime, flags[2], 20),
		}
		migrator := v7.NewMigrator(suite.database.Database, updates, 20)
		suite.Require().NoError(migrator.Migrate())

		var expedited []bool
		err = suite.database.SQL.Select(&expedited, `SELECT expedited FROM proposal ORDER BY id`)
		suite.Require().NoError(err)
		suite.Require().Equal([]bool{flags[1], flags[2]}, expedited)
	}

	stale := v7.NewMigrator(suite.database.Database, []types.ProposalUpdate{
		types.NewProposalUpdate(1, one.Status, one.VotingStartTime, one.VotingEndTime, true, 19),
	}, 19)
	suite.Require().NoError(stale.Migrate())
	var heights []int64
	err = suite.database.SQL.Select(&heights, `SELECT height FROM proposal WHERE NOT expedited ORDER BY id`)
	suite.Require().NoError(err)
	suite.Require().Equal([]int64{20}, heights)
}

func (suite *DbTestSuite) TestMigrateV7ClosedProposal() {
	proposal := suite.getProposalRow(1)
	live := types.NewTallyResult(1, "1", "2", "3", "4", 101)
	pool := types.NewPoolSnapshot(math.NewInt(100), math.NewInt(200), 101)
	suite.Require().NoError(suite.database.SaveProposalVotingData(live, pool))
	_, err := suite.database.SQL.Exec(`UPDATE proposal SET status = $1, height = 101`, govtypesv1.StatusPassed.String())
	suite.Require().NoError(err)

	closed := types.NewProposalUpdate(1, govtypesv1.StatusPassed.String(), proposal.VotingStartTime, proposal.VotingEndTime, true, 20)
	closed.FinalTally = &govtypesv1.TallyResult{YesCount: "5", AbstainCount: "2", NoCount: "3", NoWithVetoCount: "4"}
	for _, asOf := range []int64{101, 102} {
		migrator := v7.NewMigrator(suite.database.Database, []types.ProposalUpdate{closed}, asOf)
		suite.Require().NoError(migrator.Migrate())
		height, err := suite.database.ProposalClosingHeight(1)
		suite.Require().NoError(err)
		suite.Require().Equal(int64(20), height)
		suite.requireVotingData("5", 20, 100, 200, 101)
	}
}

func (suite *DbTestSuite) TestBigDipperDb_SaveProposals() {
	proposer1 := suite.getAccount("cosmos1z4hfrxvlgl4s8u4n5ngjcw8kdqrcv43599amxs")
	msgAny, err := codectypes.NewAnyWithValue(&govtypesv1.MsgUpdateParams{
		Authority: authtypes.NewModuleAddress(gov.ModuleName).String(),
		Params: govtypesv1.Params{
			MinDeposit:                 []sdk.Coin{sdk.NewCoin("uatom", math.NewInt(1000))},
			MaxDepositPeriod:           testutils.NewDurationPointer(time.Duration(int64(300000000000))),
			VotingPeriod:               testutils.NewDurationPointer(time.Duration(int64(300000))),
			Quorum:                     "0.5",
			Threshold:                  "0.3",
			VetoThreshold:              "0.15",
			MinInitialDepositRatio:     "0",
			BurnVoteQuorum:             false,
			BurnProposalDepositPrevote: false,
			BurnVoteVeto:               false,
		},
	})
	suite.Require().NoError(err)

	proposer2 := suite.getAccount("cosmos184ma3twcfjqef6k95ne8w2hk80x2kah7vcwy4a")

	input := []types.Proposal{
		types.NewProposal(
			1,
			"Proposal Title 1",
			"Proposal Description 1",
			"Proposal Metadata 1",
			[]*codectypes.Any{msgAny},
			govtypesv1.StatusDepositPeriod.String(),
			time.Date(2020, 1, 1, 00, 00, 00, 000, time.UTC),
			time.Date(2020, 1, 1, 01, 00, 00, 000, time.UTC),
			testutils.NewTimePointer(time.Date(2020, 1, 1, 02, 00, 00, 000, time.UTC)),
			testutils.NewTimePointer(time.Date(2020, 1, 1, 03, 00, 00, 000, time.UTC)),
			proposer1.String(),
			false,
			10,
		),
		types.NewProposal(
			2,
			"Proposal Title 2",
			"Proposal Description 2",
			"Proposal Metadata 2",
			nil,
			govtypesv1.StatusPassed.String(),
			time.Date(2020, 1, 2, 00, 00, 00, 000, time.UTC),
			time.Date(2020, 1, 2, 01, 00, 00, 000, time.UTC),
			testutils.NewTimePointer(time.Date(2020, 1, 2, 02, 00, 00, 000, time.UTC)),
			testutils.NewTimePointer(time.Date(2020, 1, 2, 03, 00, 00, 000, time.UTC)),
			proposer2.String(),
			true,
			11,
		),
	}

	err = suite.database.SaveProposals(input)
	suite.Require().NoError(err)

	var proposalRow []dbtypes.ProposalRow
	err = suite.database.Sqlx.Select(&proposalRow, `SELECT * FROM proposal ORDER BY id`)
	suite.Require().NoError(err)

	expected := []dbtypes.ProposalRow{
		dbtypes.NewProposalRow(
			1,
			"Proposal Title 1",
			"Proposal Description 1",
			"Proposal Metadata 1",
			"[{\"@type\": \"/cosmos.gov.v1.MsgUpdateParams\", \"params\": {\"quorum\": \"0.5\", \"threshold\": \"0.3\", \"min_deposit\": [{\"denom\": \"uatom\", \"amount\": \"1000\"}], \"voting_period\": \"0.000300s\", \"burn_vote_veto\": false, \"veto_threshold\": \"0.15\", \"burn_vote_quorum\": false, \"min_deposit_ratio\": \"\", \"max_deposit_period\": \"300s\", \"expedited_threshold\": \"\", \"proposal_cancel_dest\": \"\", \"expedited_min_deposit\": [], \"proposal_cancel_ratio\": \"\", \"expedited_voting_period\": null, \"min_initial_deposit_ratio\": \"0\", \"burn_proposal_deposit_prevote\": false}, \"authority\": \"cosmos10d07y265gmmuvt4z0w9aw880jnsr700j6zn9kn\"}]",
			time.Date(2020, 1, 1, 00, 00, 00, 000, time.UTC),
			time.Date(2020, 1, 1, 01, 00, 00, 000, time.UTC),
			testutils.NewTimePointer(time.Date(2020, 1, 1, 02, 00, 00, 000, time.UTC)),
			testutils.NewTimePointer(time.Date(2020, 1, 1, 03, 00, 00, 000, time.UTC)),
			proposer1.String(),
			govtypesv1.StatusDepositPeriod.String(),
			false,
			10,
		),
		dbtypes.NewProposalRow(
			2,
			"Proposal Title 2",
			"Proposal Description 2",
			"Proposal Metadata 2",
			"[]",
			time.Date(2020, 1, 2, 00, 00, 00, 000, time.UTC),
			time.Date(2020, 1, 2, 01, 00, 00, 000, time.UTC),
			testutils.NewTimePointer(time.Date(2020, 1, 2, 02, 00, 00, 000, time.UTC)),
			testutils.NewTimePointer(time.Date(2020, 1, 2, 03, 00, 00, 000, time.UTC)),
			proposer2.String(),
			govtypesv1.StatusPassed.String(),
			true,
			11,
		),
	}
	for i, expect := range expected {
		suite.Require().True(proposalRow[i].Equals(expect))
	}
}

func (suite *DbTestSuite) TestBigDipperDb_GetProposal() {
	proposer := suite.getAccount("cosmos1z4hfrxvlgl4s8u4n5ngjcw8kdqrcv43599amxs")
	msgAny, err := codectypes.NewAnyWithValue(&govtypesv1.MsgUpdateParams{
		Authority: authtypes.NewModuleAddress(gov.ModuleName).String(),
		Params: govtypesv1.Params{
			MinDeposit:                 []sdk.Coin{sdk.NewCoin("uatom", math.NewInt(1000))},
			MaxDepositPeriod:           testutils.NewDurationPointer(time.Duration(int64(300000000000))),
			VotingPeriod:               testutils.NewDurationPointer(time.Duration(int64(300000))),
			Quorum:                     "0.5",
			Threshold:                  "0.3",
			VetoThreshold:              "0.15",
			MinInitialDepositRatio:     "0",
			BurnVoteQuorum:             false,
			BurnProposalDepositPrevote: false,
			BurnVoteVeto:               false,
		},
	})
	suite.Require().NoError(err)
	proposal := types.NewProposal(
		1,
		"Proposal Title 1",
		"Proposal Description 1",
		"Proposal Metadata 1",
		[]*codectypes.Any{msgAny},
		govtypesv1.StatusDepositPeriod.String(),
		time.Date(2020, 1, 1, 00, 00, 00, 000, time.UTC),
		time.Date(2020, 1, 1, 01, 00, 00, 000, time.UTC),
		testutils.NewTimePointer(time.Date(2020, 1, 1, 02, 00, 00, 000, time.UTC)),
		testutils.NewTimePointer(time.Date(2020, 1, 1, 03, 00, 00, 000, time.UTC)),
		proposer.String(),
		false,
		10,
	)
	input := []types.Proposal{proposal}

	err = suite.database.SaveProposals(input)
	suite.Require().NoError(err)

	var rows []dbtypes.ProposalRow
	err = suite.database.Sqlx.Select(&rows, `SELECT * FROM proposal`)
	suite.Require().NoError(err)
	suite.Require().Len(rows, 1)
}

func (suite *DbTestSuite) TestBigDipperDb_GetOpenProposalsIds() {
	proposer1 := suite.getAccount("cosmos1z4hfrxvlgl4s8u4n5ngjcw8kdqrcv43599amxs")
	proposer2 := suite.getAccount("cosmos184ma3twcfjqef6k95ne8w2hk80x2kah7vcwy4a")

	invalidProposal := types.NewProposal(
		6,
		"Proposal Title 6",
		"Proposal Description 6",
		"Proposal Metadata 6",
		nil,
		types.ProposalStatusInvalid,
		time.Date(2020, 1, 2, 00, 00, 00, 000, time.UTC),
		time.Date(2020, 1, 2, 01, 00, 00, 000, time.UTC),
		testutils.NewTimePointer(time.Date(2020, 1, 2, 02, 00, 00, 000, time.UTC)),
		testutils.NewTimePointer(time.Date(2020, 1, 2, 03, 00, 00, 000, time.UTC)),
		proposer2.String(),
		false,
		10,
	)

	input := []types.Proposal{
		types.NewProposal(
			1,
			"Proposal Title 2",
			"Proposal Description 2",
			"Proposal Metadata 2",
			nil,
			govtypesv1.StatusVotingPeriod.String(),
			time.Date(2020, 1, 1, 00, 00, 00, 000, time.UTC),
			time.Date(2020, 1, 1, 01, 00, 00, 000, time.UTC),
			testutils.NewTimePointer(time.Date(2020, 1, 1, 02, 00, 00, 000, time.UTC)),
			testutils.NewTimePointer(time.Date(2020, 1, 1, 03, 00, 00, 000, time.UTC)),
			proposer1.String(),
			false,
			10,
		),
		types.NewProposal(
			2,
			"Proposal Title 2",
			"Proposal Description 2",
			"Proposal Metadata 2",
			nil,
			govtypesv1.StatusDepositPeriod.String(),
			time.Date(2020, 1, 1, 00, 00, 00, 000, time.UTC),
			time.Date(2020, 1, 1, 01, 00, 00, 000, time.UTC),
			testutils.NewTimePointer(time.Date(2020, 1, 1, 02, 00, 00, 000, time.UTC)),
			testutils.NewTimePointer(time.Date(2020, 1, 1, 03, 00, 00, 000, time.UTC)),
			proposer1.String(),
			false,
			10,
		),
		types.NewProposal(
			3,
			"Proposal Title 3",
			"Proposal Description 3",
			"Proposal Metadata 3",
			nil,
			govtypesv1.StatusPassed.String(),
			time.Date(2020, 1, 2, 00, 00, 00, 000, time.UTC),
			time.Date(2020, 1, 2, 01, 00, 00, 000, time.UTC),
			testutils.NewTimePointer(time.Date(2020, 1, 2, 02, 00, 00, 000, time.UTC)),
			testutils.NewTimePointer(time.Date(2020, 1, 2, 03, 00, 00, 000, time.UTC)),
			proposer2.String(),
			false,
			10,
		),
		types.NewProposal(
			5,
			"Proposal Title 5",
			"Proposal Description 5",
			"Proposal Metadata 5",
			nil,
			govtypesv1.StatusRejected.String(),
			time.Date(2020, 1, 2, 00, 00, 00, 000, time.UTC),
			time.Date(2020, 1, 2, 01, 00, 00, 000, time.UTC),
			testutils.NewTimePointer(time.Date(2020, 1, 2, 02, 00, 00, 000, time.UTC)),
			testutils.NewTimePointer(time.Date(2020, 1, 2, 03, 00, 00, 000, time.UTC)),
			proposer2.String(),
			false,
			10,
		),
		invalidProposal,
	}

	err := suite.database.SaveProposals(input)
	suite.Require().NoError(err)

	timeBeforeDepositEnd := invalidProposal.DepositEndTime.Add(-1 * time.Hour)
	ids, err := suite.database.GetOpenProposalsIds(timeBeforeDepositEnd)
	suite.Require().NoError(err)
	suite.Require().Equal([]uint64{1, 2, 6}, ids)
}

func (suite *DbTestSuite) TestBigDipperDb_UpdateProposal() {
	proposal := suite.getProposalRow(1)
	proposer, err := sdk.AccAddressFromBech32(proposal.Proposer)
	suite.Require().NoError(err)

	timestamp1 := testutils.NewTimePointer(time.Date(2020, 1, 1, 00, 00, 00, 000, time.UTC))
	timestamp2 := testutils.NewTimePointer(time.Date(2020, 1, 1, 01, 00, 00, 000, time.UTC))

	update := types.NewProposalUpdate(
		proposal.ID,
		govtypesv1.StatusPassed.String(),
		timestamp1,
		timestamp2,
		true,
		20,
	)

	err = suite.database.UpdateProposal(update)
	suite.Require().NoError(err)

	expected := dbtypes.NewProposalRow(
		proposal.ID,
		"Proposal 1",
		"Description of proposal 1",
		"Metadata of proposal 1",
		"[{\"@type\": \"/cosmos.gov.v1.MsgUpdateParams\", \"params\": {\"quorum\": \"0.5\", \"threshold\": \"0.3\", \"min_deposit\": [{\"denom\": \"uatom\", \"amount\": \"1000\"}], \"voting_period\": \"0.000300s\", \"burn_vote_veto\": false, \"veto_threshold\": \"0.15\", \"burn_vote_quorum\": false, \"min_deposit_ratio\": \"\", \"max_deposit_period\": \"300s\", \"expedited_threshold\": \"\", \"proposal_cancel_dest\": \"\", \"expedited_min_deposit\": [], \"proposal_cancel_ratio\": \"\", \"expedited_voting_period\": null, \"min_initial_deposit_ratio\": \"0\", \"burn_proposal_deposit_prevote\": false}, \"authority\": \"cosmos10d07y265gmmuvt4z0w9aw880jnsr700j6zn9kn\"}]",
		proposal.SubmitTime,
		proposal.DepositEndTime,
		timestamp1,
		timestamp2,
		proposer.String(),
		govtypesv1.StatusPassed.String(),
		true,
		20,
	)

	var stored dbtypes.ProposalRow
	err = suite.database.SQL.Get(&stored, `SELECT * FROM proposal LIMIT 1`)
	suite.Require().NoError(err)
	suite.T().Logf("actual: %v\nexpected: %v", stored, expected)
	suite.Require().True(expected.Equals(stored))
}

func (suite *DbTestSuite) TestBigDipperDb_UpdateProposalWithContent() {
	proposal := suite.getProposalRow(1)
	votingEnd := testutils.NewTimePointer(time.Date(2020, 1, 1, 01, 00, 00, 000, time.UTC))
	update := types.NewProposalUpdate(proposal.ID, govtypesv1.StatusPassed.String(), proposal.VotingStartTime, votingEnd, true, 20)

	var stored dbtypes.ProposalRow
	get := func() {
		suite.Require().NoError(suite.database.SQL.Get(&stored, `SELECT * FROM proposal WHERE id = $1`, proposal.ID))
	}
	get()
	before := stored

	// A message that cannot be marshalled fails before anything is written
	bad := &codectypes.Any{TypeUrl: "/unknown.Msg", Value: []byte{1}}
	suite.Require().Error(suite.database.UpdateProposalWithContent(update, []*codectypes.Any{bad}))
	get()
	suite.Require().True(before.Equals(stored))

	// x/fastupgrade rewrites the plan height of the proposal's message when it closes the vote early
	msgAny, err := codectypes.NewAnyWithValue(&upgradetypes.MsgSoftwareUpgrade{
		Authority: "cosmos10d07y265gmmuvt4z0w9aw880jnsr700j6zn9kn",
		Plan:      upgradetypes.Plan{Name: "v12.1.0", Height: 1150},
	})
	suite.Require().NoError(err)
	suite.Require().NoError(suite.database.UpdateProposalWithContent(update, []*codectypes.Any{msgAny}))

	get()
	suite.Require().Equal(govtypesv1.StatusPassed.String(), stored.Status)
	suite.Require().True(stored.Expedited)
	suite.Require().True(votingEnd.Equal(stored.VotingEndTime.Time))
	suite.Require().JSONEq(
		`[{"@type": "/cosmos.upgrade.v1beta1.MsgSoftwareUpgrade", "authority": "cosmos10d07y265gmmuvt4z0w9aw880jnsr700j6zn9kn", "plan": {"name": "v12.1.0", "time": "0001-01-01T00:00:00Z", "height": "1150", "info": "", "upgraded_client_state": null}}]`,
		stored.Content,
	)

	closed := stored
	suite.Require().NoError(suite.database.SaveProposals([]types.Proposal{proposal}))
	get()
	suite.Require().Equal(closed, stored)

	stale := types.NewProposalUpdate(proposal.ID, proposal.Status, proposal.VotingStartTime, proposal.VotingEndTime, proposal.Expedited, 19)
	suite.Require().NoError(suite.database.UpdateProposal(stale))
	get()
	suite.Require().Equal(closed, stored)

	suite.Require().NoError(suite.database.UpdateProposalWithContent(stale, proposal.Messages))
	get()
	suite.Require().Equal(closed, stored)

	update.Expedited = false
	suite.Require().NoError(suite.database.UpdateProposal(update))
	get()
	suite.Require().False(stored.Expedited)
	suite.Require().Equal(closed.Content, stored.Content)
	suite.Require().Equal(update.Height, stored.Height)
}

// -------------------------------------------------------------------------------------------------------------------

func (suite *DbTestSuite) TestBigDipperDb_SaveDeposits() {
	_ = suite.getBlock(9)
	_ = suite.getBlock(10)
	_ = suite.getBlock(11)

	proposal := suite.getProposalRow(1)

	depositor := suite.getAccount("cosmos1z4hfrxvlgl4s8u4n5ngjcw8kdqrcv43599amxs")
	amount := sdk.NewCoins(sdk.NewCoin("desmos", math.NewInt(10000)))
	txHash := "D40FE0C386FA85677FFB9B3C4CECD54CF2CD7ABECE4EF15FAEF328FCCBF4C3A8"

	depositor2 := suite.getAccount("cosmos184ma3twcfjqef6k95ne8w2hk80x2kah7vcwy4a")
	amount2 := sdk.NewCoins(sdk.NewCoin("desmos", math.NewInt(30000)))
	txHash2 := "40A9812A137256E88593E19428E006C01D87DB35F60F8D14739B4A46AC3C67A5"

	depositor3 := suite.getAccount("cosmos1gyds87lg3m52hex9yqta2mtwzw89pfukx3jl7g")
	amount3 := sdk.NewCoins(sdk.NewCoin("desmos", math.NewInt(50000)))
	txHash3 := "086CFE10741EF3800DB7F72B1666DE298DD40913BBB84C5530C87AF5EDE8027A"

	timestamp1 := time.Date(2020, 1, 1, 15, 00, 00, 000, time.UTC)
	timestamp2 := time.Date(2020, 1, 1, 16, 00, 00, 000, time.UTC)
	timestamp3 := time.Date(2020, 1, 1, 17, 00, 00, 000, time.UTC)

	deposit := []types.Deposit{
		types.NewDeposit(proposal.ID, depositor.String(), amount, timestamp1, txHash, 10),
		types.NewDeposit(proposal.ID, depositor2.String(), amount2, timestamp2, txHash2, 10),
		types.NewDeposit(proposal.ID, depositor3.String(), amount3, timestamp3, txHash3, 10),
	}

	err := suite.database.SaveDeposits(deposit)
	suite.Require().NoError(err)

	expected := []dbtypes.DepositRow{
		dbtypes.NewDepositRow(1, depositor.String(), dbtypes.NewDbCoins(amount), timestamp1, txHash, 10),
		dbtypes.NewDepositRow(1, depositor2.String(), dbtypes.NewDbCoins(amount2), timestamp2, txHash2, 10),
		dbtypes.NewDepositRow(1, depositor3.String(), dbtypes.NewDbCoins(amount3), timestamp3, txHash3, 10),
	}
	var result []dbtypes.DepositRow
	err = suite.database.Sqlx.Select(&result, `SELECT * FROM proposal_deposit`)
	suite.Require().NoError(err)
	for i, r := range result {
		suite.Require().True(expected[i].Equals(r))
	}

	// ----------------------------------------------------------------------------------------------------------------
	// Update values

	deposit = []types.Deposit{
		types.NewDeposit(proposal.ID, depositor.String(), amount, timestamp1, "8E6EA32C656A6EED84132425533E897D458F1B877080DF842B068C4AS92WP01A", 9),
		types.NewDeposit(proposal.ID, depositor2.String(), amount2, timestamp2, txHash2, 11),
		types.NewDeposit(proposal.ID, depositor3.String(), sdk.NewCoins(sdk.NewCoin("desmos", math.NewInt(30))), timestamp3, txHash3, 11),
	}

	err = suite.database.SaveDeposits(deposit)
	suite.Require().NoError(err)

	expected = []dbtypes.DepositRow{
		dbtypes.NewDepositRow(1, depositor.String(), dbtypes.NewDbCoins(amount), timestamp1, txHash, 10),
		dbtypes.NewDepositRow(1, depositor.String(), dbtypes.NewDbCoins(amount), timestamp1, "8E6EA32C656A6EED84132425533E897D458F1B877080DF842B068C4AS92WP01A", 9),
		dbtypes.NewDepositRow(1, depositor2.String(), dbtypes.NewDbCoins(amount2), timestamp2, txHash2, 11),
		dbtypes.NewDepositRow(1, depositor3.String(), dbtypes.NewDbCoins(sdk.NewCoins(sdk.NewCoin("desmos", math.NewInt(30)))), timestamp3, txHash3, 11),
	}

	result = []dbtypes.DepositRow{}
	err = suite.database.SQL.Select(&result, `SELECT * FROM proposal_deposit`)
	suite.Require().NoError(err)
	for i, r := range result {
		suite.Require().True(expected[i].Equals(r))
	}
}

// -------------------------------------------------------------------------------------------------------------------

func (suite *DbTestSuite) TestBigDipperDb_SaveVote() {
	_ = suite.getBlock(0)
	_ = suite.getBlock(1)
	_ = suite.getBlock(2)

	proposal := suite.getProposalRow(1)
	voter := suite.getAccount("cosmos1z4hfrxvlgl4s8u4n5ngjcw8kdqrcv43599amxs")

	timestamp := time.Date(2020, 1, 1, 15, 00, 00, 000, time.UTC)

	vote := types.NewVote(1, voter.String(), govtypesv1.OptionYes, "0.5", timestamp, 1)
	err := suite.database.SaveVote(vote)
	suite.Require().NoError(err)

	vote2 := types.NewVote(1, voter.String(), govtypesv1.OptionNo, "0.5", timestamp, 1)
	err = suite.database.SaveVote(vote2)
	suite.Require().NoError(err)

	expected := []dbtypes.VoteRow{
		dbtypes.NewVoteRow(int64(proposal.ID), voter.String(), govtypesv1.OptionYes.String(), "0.5", timestamp, 1),
		dbtypes.NewVoteRow(int64(proposal.ID), voter.String(), govtypesv1.OptionNo.String(), "0.5", timestamp, 1),
	}

	var result []dbtypes.VoteRow
	err = suite.database.SQL.Select(&result, `SELECT * FROM proposal_vote`)
	suite.Require().NoError(err)
	suite.Require().Len(result, 2)
	for i, r := range result {
		suite.Require().True(expected[i].Equals(r))
	}

	// Update with lower height should not change option
	vote = types.NewVote(1, voter.String(), govtypesv1.OptionYes, "0.7", timestamp, 0)
	err = suite.database.SaveVote(vote)
	suite.Require().NoError(err)

	vote2 = types.NewVote(1, voter.String(), govtypesv1.OptionNo, "0.3", timestamp, 0)
	err = suite.database.SaveVote(vote2)
	suite.Require().NoError(err)

	result = []dbtypes.VoteRow{}
	err = suite.database.SQL.Select(&result, `SELECT * FROM proposal_vote`)
	suite.Require().NoError(err)
	suite.Require().Len(result, 2)
	for i, r := range result {
		suite.Require().True(expected[i].Equals(r))
	}

	// Update with same height should change option
	vote = types.NewVote(1, voter.String(), govtypesv1.OptionYes, "0.6", timestamp, 1)
	err = suite.database.SaveVote(vote)
	suite.Require().NoError(err)

	vote2 = types.NewVote(1, voter.String(), govtypesv1.OptionNo, "0.4", timestamp, 1)
	err = suite.database.SaveVote(vote2)
	suite.Require().NoError(err)

	expected = []dbtypes.VoteRow{
		dbtypes.NewVoteRow(int64(proposal.ID), voter.String(), govtypesv1.OptionYes.String(), "0.6", timestamp, 1),
		dbtypes.NewVoteRow(int64(proposal.ID), voter.String(), govtypesv1.OptionNo.String(), "0.4", timestamp, 1),
	}

	result = []dbtypes.VoteRow{}
	err = suite.database.Sqlx.Select(&result, `SELECT * FROM proposal_vote`)
	suite.Require().NoError(err)
	suite.Require().Len(result, 2)
	for i, r := range result {
		suite.Require().True(expected[i].Equals(r))
	}

	// Update with higher height should change option
	vote = types.NewVote(1, voter.String(), govtypesv1.OptionYes, "0.6", timestamp, 3)
	err = suite.database.SaveVote(vote)
	suite.Require().NoError(err)

	vote2 = types.NewVote(1, voter.String(), govtypesv1.OptionNo, "0.4", timestamp, 3)
	err = suite.database.SaveVote(vote2)
	suite.Require().NoError(err)

	expected = []dbtypes.VoteRow{
		dbtypes.NewVoteRow(int64(proposal.ID), voter.String(), govtypesv1.OptionYes.String(), "0.6", timestamp, 3),
		dbtypes.NewVoteRow(int64(proposal.ID), voter.String(), govtypesv1.OptionNo.String(), "0.4", timestamp, 3),
	}
	result = []dbtypes.VoteRow{}
	err = suite.database.Sqlx.Select(&result, `SELECT * FROM proposal_vote`)
	suite.Require().NoError(err)
	suite.Require().Len(result, 2)
	for i, r := range result {
		suite.Require().True(expected[i].Equals(r))
	}
}

func (suite *DbTestSuite) TestBigDipperDb_SaveTallyResults() {
	suite.getProposalRow(1)
	suite.getProposalRow(2)
	suite.getProposalRow(3)

	// Store the data
	err := suite.database.SaveTallyResults([]types.TallyResult{
		types.NewTallyResult(1, "1", "1", "1", "1", 2),
		types.NewTallyResult(2, "2", "2", "2", "2", 2),
		types.NewTallyResult(3, "3", "3", "3", "3", 2),
	})
	suite.Require().NoError(err)

	// Verify the data
	var result []dbtypes.TallyResultRow
	err = suite.database.Sqlx.Select(&result, `SELECT * FROM proposal_tally_result`)
	suite.Require().NoError(err)

	expected := []dbtypes.TallyResultRow{
		dbtypes.NewTallyResultRow(1, "1", "1", "1", "1", 2),
		dbtypes.NewTallyResultRow(2, "2", "2", "2", "2", 2),
		dbtypes.NewTallyResultRow(3, "3", "3", "3", "3", 2),
	}
	for i, r := range result {
		suite.Require().True(r.Equals(expected[i]))
	}

	// ----------------------------------------------------------------------------------------------------------------
	// Update the data
	err = suite.database.SaveTallyResults([]types.TallyResult{
		types.NewTallyResult(1, "10", "10", "10", "10", 1),
		types.NewTallyResult(2, "20", "20", "20", "20", 2),
		types.NewTallyResult(3, "30", "30", "30", "30", 3),
	})
	suite.Require().NoError(err)

	// Verify the data
	result = []dbtypes.TallyResultRow{}
	err = suite.database.Sqlx.Select(&result, `SELECT * FROM proposal_tally_result`)
	suite.Require().NoError(err)

	expected = []dbtypes.TallyResultRow{
		dbtypes.NewTallyResultRow(1, "1", "1", "1", "1", 2),
		dbtypes.NewTallyResultRow(2, "20", "20", "20", "20", 2),
		dbtypes.NewTallyResultRow(3, "30", "30", "30", "30", 3),
	}
	for i, r := range result {
		suite.Require().True(r.Equals(expected[i]))
	}
}

// -------------------------------------------------------------------------------------------------------------------

func (suite *DbTestSuite) requireVotingData(yes string, tallyHeight, bonded, notBonded, poolHeight int64) {
	suite.T().Helper()
	var tally dbtypes.TallyResultRow
	var pool dbtypes.ProposalStakingPoolSnapshotRow
	suite.Require().NoError(suite.database.Sqlx.Get(&tally, `SELECT * FROM proposal_tally_result WHERE proposal_id = 1`))
	suite.Require().NoError(suite.database.Sqlx.Get(&pool, `SELECT * FROM proposal_staking_pool_snapshot WHERE proposal_id = 1`))
	suite.Require().Equal(dbtypes.NewTallyResultRow(1, yes, "2", "3", "4", tallyHeight), tally)
	suite.Require().Equal(dbtypes.NewProposalStakingPoolSnapshotRow(1, bonded, notBonded, poolHeight), pool)
}

func (suite *DbTestSuite) TestSaveProposalVotingDataReplay() {
	suite.getProposalRow(1)
	save := func(yes string, bonded, notBonded, height int64) {
		suite.T().Helper()
		suite.Require().NoError(suite.database.SaveProposalVotingData(
			types.NewTallyResult(1, yes, "2", "3", "4", height),
			types.NewPoolSnapshot(math.NewInt(bonded), math.NewInt(notBonded), height),
		))
	}

	save("1", 100, 200, 10)
	suite.requireVotingData("1", 10, 100, 200, 10)
	save("2", 200, 500, 9)
	suite.requireVotingData("1", 10, 100, 200, 10)
	save("3", 500, 1000, 10)
	suite.requireVotingData("3", 10, 500, 1000, 10)
	save("4", 1000, 2000, 11)
	suite.requireVotingData("4", 11, 1000, 2000, 11)
}

func (suite *DbTestSuite) TestSaveProposalVotingDataSkipsStalePairs() {
	suite.getProposalRow(1)
	tally := types.NewTallyResult(1, "1", "2", "3", "4", 10)
	pool := types.NewPoolSnapshot(math.NewInt(100), math.NewInt(200), 10)
	suite.Require().NoError(suite.database.SaveProposalVotingData(tally, pool))

	// Legacy writes could leave either side ahead of the other.
	_, err := suite.database.SQL.Exec(`UPDATE proposal_staking_pool_snapshot SET height = 12 WHERE proposal_id = 1`)
	suite.Require().NoError(err)
	tally.Yes, tally.Height = "5", 11
	pool.BondedTokens, pool.Height = math.NewInt(500), 11
	suite.Require().NoError(suite.database.SaveProposalVotingData(tally, pool))
	suite.requireVotingData("1", 10, 100, 200, 12)

	suite.Require().NoError(suite.database.SaveTallyResults([]types.TallyResult{
		types.NewTallyResult(1, "6", "2", "3", "4", 14),
	}))
	tally.Height, pool.Height = 13, 13
	suite.Require().NoError(suite.database.SaveProposalVotingData(tally, pool))
	suite.requireVotingData("6", 14, 100, 200, 12)

	tally.Height, pool.Height = 14, 14
	suite.Require().NoError(suite.database.SaveProposalVotingData(tally, pool))
	suite.requireVotingData("5", 14, 500, 200, 14)
}

func (suite *DbTestSuite) TestProposalCloseBeforePoolRecovery() {
	proposal := suite.getProposalRow(1)
	tally := types.NewTallyResult(1, "1", "2", "3", "4", 100)
	pool := types.NewPoolSnapshot(math.NewInt(100), math.NewInt(200), 100)
	suite.Require().NoError(suite.database.SaveProposalVotingData(tally, pool))

	module := govmodule.NewModule(nil, nil, nil, nil, nil, nil, suite.database)
	closed := &govtypesv1.Proposal{
		Id: proposal.ID, Status: govtypesv1.StatusPassed,
		VotingStartTime: proposal.VotingStartTime, VotingEndTime: proposal.VotingEndTime,
		FinalTallyResult: &govtypesv1.TallyResult{YesCount: "5", AbstainCount: "2", NoCount: "3", NoWithVetoCount: "4"},
	}
	suite.Require().NoError(module.ApplyProposal(20, closed))
	suite.requireVotingData("5", 20, 100, 200, 100)
	var stored dbtypes.ProposalRow
	suite.Require().NoError(suite.database.SQL.Get(&stored, `SELECT * FROM proposal WHERE id = 1`))
	suite.Require().Equal(int64(20), stored.Height)
	height, err := suite.database.ProposalClosingHeight(1)
	suite.Require().NoError(err)
	suite.Require().Equal(int64(20), height)

	pending, err := suite.database.PendingProposalPools()
	suite.Require().NoError(err)
	suite.Require().Len(pending, 1)
	suite.Require().Equal(uint64(1), pending[0].ProposalID)
	suite.Require().Equal(height, pending[0].Height)
	pool.Height = 19
	suite.Require().NoError(suite.database.SaveClosingPool(1, pool))
	pending, err = suite.database.PendingProposalPools()
	suite.Require().NoError(err)
	suite.Require().Empty(pending)

	// Replaying a submission or a live update must not reopen the proposal.
	proposal.Height = 101
	suite.Require().NoError(suite.database.SaveProposals([]types.Proposal{proposal}))
	live := types.NewProposalUpdate(1, proposal.Status, proposal.VotingStartTime, proposal.VotingEndTime, false, 101)
	suite.Require().NoError(suite.database.UpdateProposal(live))
	suite.Require().NoError(suite.database.SQL.Get(&stored, `SELECT * FROM proposal WHERE id = 1`))
	suite.Require().Equal(int64(20), stored.Height)
	suite.Require().Equal(govtypesv1.StatusPassed.String(), stored.Status)

	tally.Height, pool.Height = 21, 21
	suite.Require().NoError(suite.database.SaveProposalVotingData(tally, pool))
	suite.requireVotingData("5", 20, 100, 200, 19)
}

func (suite *DbTestSuite) TestProposalCloseRollsBackOnTallyError() {
	proposal := suite.getProposalRow(1)
	update := types.NewProposalUpdate(1, govtypesv1.StatusPassed.String(), proposal.VotingStartTime, proposal.VotingEndTime, false, 20)
	update.FinalTally = &govtypesv1.TallyResult{YesCount: "1", AbstainCount: "2", NoCount: "3", NoWithVetoCount: "4"}
	_, err := suite.database.SQL.Exec(`ALTER TABLE proposal_tally_result ADD CHECK (height < 20)`)
	suite.Require().NoError(err)
	suite.Require().Error(suite.database.UpdateProposalWithContent(update, proposal.Messages))
	var stored dbtypes.ProposalRow
	suite.Require().NoError(suite.database.SQL.Get(&stored, `SELECT * FROM proposal WHERE id = 1`))
	suite.Require().Equal(proposal.Status, stored.Status)
	suite.Require().Equal(proposal.Height, stored.Height)
}

func (suite *DbTestSuite) TestSaveProposalVotingDataRollback() {
	suite.getProposalRow(1)
	tally := types.NewTallyResult(1, "1", "2", "3", "4", 10)
	pool := types.NewPoolSnapshot(math.NewInt(100), math.NewInt(200), 10)
	suite.Require().NoError(suite.database.SaveProposalVotingData(tally, pool))

	_, err := suite.database.SQL.Exec(`ALTER TABLE proposal_staking_pool_snapshot ADD CHECK (height < 11)`)
	suite.Require().NoError(err)
	tally.Yes, tally.Height, pool.Height = "5", 11, 11
	suite.Require().Error(suite.database.SaveProposalVotingData(tally, pool))
	suite.requireVotingData("1", 10, 100, 200, 10)
}

func (suite *DbTestSuite) TestSaveProposalVotingDataRejectsMismatchedHeights() {
	suite.getProposalRow(1)
	tally := types.NewTallyResult(1, "1", "2", "3", "4", 10)
	pool := types.NewPoolSnapshot(math.NewInt(100), math.NewInt(200), 10)
	suite.Require().NoError(suite.database.SaveProposalVotingData(tally, pool))

	tally.Height = 11
	suite.Require().Error(suite.database.SaveProposalVotingData(tally, pool))
	suite.requireVotingData("1", 10, 100, 200, 10)
}

func (suite *DbTestSuite) TestBigDipperDb_SaveProposalValidatorsStatusesSnapshots() {
	_ = suite.getBlock(9)
	_ = suite.getBlock(10)
	_ = suite.getBlock(11)
	_ = suite.getProposalRow(1)

	validator1 := suite.getValidator(
		"cosmosvalcons1qqqqrezrl53hujmpdch6d805ac75n220ku09rl",
		"cosmosvaloper1rcp29q3hpd246n6qak7jluqep4v006cdsc2kkl",
		"cosmosvalconspub1zcjduepq7mft6gfls57a0a42d7uhx656cckhfvtrlmw744jv4q0mvlv0dypskehfk8",
	)
	validator2 := suite.getValidator(
		"cosmosvalcons1rtst6se0nfgjy362v33jt5d05crgdyhfvvvvay",
		"cosmosvaloper1jlr62guqwrwkdt4m3y00zh2rrsamhjf9num5xr",
		"cosmosvalconspub1zcjduepq5e8w7t7k9pwfewgrwy8vn6cghk0x49chx64vt0054yl4wwsmjgrqfackxm",
	)

	// ----------------------------------------------------------------------------------------------------------------
	// Save snapshots

	var snapshots = []types.ProposalValidatorStatusSnapshot{
		types.NewProposalValidatorStatusSnapshot(
			1,
			validator1.GetConsAddr(),
			100,
			stakingtypes.Bonded,
			false,
			10,
		),
		types.NewProposalValidatorStatusSnapshot(
			1,
			validator2.GetConsAddr(),
			100,
			stakingtypes.Unbonding,
			true,
			10,
		),
	}
	err := suite.database.SaveProposalValidatorsStatusesSnapshots(snapshots)
	suite.Require().NoError(err)

	var rows []dbtypes.ProposalValidatorVotingPowerSnapshotRow
	err = suite.database.Sqlx.Select(&rows, `SELECT * FROM proposal_validator_status_snapshot`)
	suite.Require().NoError(err)
	suite.Require().Len(rows, 2)
	suite.Require().Equal(rows, []dbtypes.ProposalValidatorVotingPowerSnapshotRow{
		dbtypes.NewProposalValidatorVotingPowerSnapshotRow(
			1,
			1,
			validator1.GetConsAddr(),
			100,
			3,
			false,
			10,
		),
		dbtypes.NewProposalValidatorVotingPowerSnapshotRow(
			2,
			1,
			validator2.GetConsAddr(),
			100,
			2,
			true,
			10,
		),
	})

	// ----------------------------------------------------------------------------------------------------------------
	// Update snapshots with lower height

	snapshots = []types.ProposalValidatorStatusSnapshot{
		types.NewProposalValidatorStatusSnapshot(
			1,
			validator1.GetConsAddr(),
			10,
			stakingtypes.Bonded,
			true,
			9,
		),
		types.NewProposalValidatorStatusSnapshot(
			1,
			validator2.GetConsAddr(),
			700,
			stakingtypes.Unbonding,
			true,
			9,
		),
	}
	err = suite.database.SaveProposalValidatorsStatusesSnapshots(snapshots)
	suite.Require().NoError(err)

	rows = []dbtypes.ProposalValidatorVotingPowerSnapshotRow{}
	err = suite.database.Sqlx.Select(&rows, `SELECT * FROM proposal_validator_status_snapshot`)
	suite.Require().NoError(err)
	suite.Require().Len(rows, 2)
	suite.Require().Equal(rows, []dbtypes.ProposalValidatorVotingPowerSnapshotRow{
		dbtypes.NewProposalValidatorVotingPowerSnapshotRow(
			1,
			1,
			validator1.GetConsAddr(),
			100,
			3,
			false,
			10,
		),
		dbtypes.NewProposalValidatorVotingPowerSnapshotRow(
			2,
			1,
			validator2.GetConsAddr(),
			100,
			2,
			true,
			10,
		),
	})

	// ----------------------------------------------------------------------------------------------------------------
	// Update snapshots with same height

	snapshots = []types.ProposalValidatorStatusSnapshot{
		types.NewProposalValidatorStatusSnapshot(
			1,
			validator1.GetConsAddr(),
			10,
			stakingtypes.Bonded,
			true,
			10,
		),
		types.NewProposalValidatorStatusSnapshot(
			1,
			validator2.GetConsAddr(),
			700,
			stakingtypes.Unbonding,
			true,
			10,
		),
	}
	err = suite.database.SaveProposalValidatorsStatusesSnapshots(snapshots)
	suite.Require().NoError(err)

	rows = []dbtypes.ProposalValidatorVotingPowerSnapshotRow{}
	err = suite.database.Sqlx.Select(&rows, `SELECT * FROM proposal_validator_status_snapshot`)
	suite.Require().NoError(err)
	suite.Require().Len(rows, 2)
	suite.Require().Equal(rows, []dbtypes.ProposalValidatorVotingPowerSnapshotRow{
		dbtypes.NewProposalValidatorVotingPowerSnapshotRow(
			1,
			1,
			validator1.GetConsAddr(),
			10,
			3,
			true,
			10,
		),
		dbtypes.NewProposalValidatorVotingPowerSnapshotRow(
			2,
			1,
			validator2.GetConsAddr(),
			700,
			2,
			true,
			10,
		),
	})

	// ----------------------------------------------------------------------------------------------------------------
	// Update snapshots with higher height

	snapshots = []types.ProposalValidatorStatusSnapshot{
		types.NewProposalValidatorStatusSnapshot(
			1,
			validator1.GetConsAddr(),
			100000,
			stakingtypes.Unspecified,
			false,
			11,
		),
		types.NewProposalValidatorStatusSnapshot(
			1,
			validator2.GetConsAddr(),
			700000,
			stakingtypes.Unbonded,
			false,
			11,
		),
	}
	err = suite.database.SaveProposalValidatorsStatusesSnapshots(snapshots)
	suite.Require().NoError(err)

	rows = []dbtypes.ProposalValidatorVotingPowerSnapshotRow{}
	err = suite.database.Sqlx.Select(&rows, `SELECT * FROM proposal_validator_status_snapshot`)
	suite.Require().NoError(err)
	suite.Require().Len(rows, 2)
	suite.Require().Equal(rows, []dbtypes.ProposalValidatorVotingPowerSnapshotRow{
		dbtypes.NewProposalValidatorVotingPowerSnapshotRow(
			1,
			1,
			validator1.GetConsAddr(),
			100000,
			0,
			false,
			11,
		),
		dbtypes.NewProposalValidatorVotingPowerSnapshotRow(
			2,
			1,
			validator2.GetConsAddr(),
			700000,
			1,
			false,
			11,
		),
	})
}

func (suite *DbTestSuite) TestBigDipperDb_SaveSoftwareUpgradePlan() {
	_ = suite.getProposalRow(1)

	// ----------------------------------------------------------------------------------------------------------------
	// Save software upgrade plan at height 10 with upgrade height at 100
	var plan = upgradetypes.Plan{
		Name:   "name",
		Height: 100,
		Info:   "info",
	}

	err := suite.database.SaveSoftwareUpgradePlan(1, plan, 10)
	suite.Require().NoError(err)

	var rows []dbtypes.SoftwareUpgradePlanRow
	err = suite.database.Sqlx.Select(&rows, `SELECT * FROM software_upgrade_plan`)
	suite.Require().NoError(err)
	suite.Require().Len(rows, 1)
	suite.Require().Equal(rows, []dbtypes.SoftwareUpgradePlanRow{
		dbtypes.NewSoftwareUpgradePlanRow(1, plan.Name, plan.Height, plan.Info, 10),
	})

	// ----------------------------------------------------------------------------------------------------------------
	// Update software upgrade plan with lower height
	planEdit1 := upgradetypes.Plan{
		Name:   "name_edit_1",
		Height: 101,
		Info:   "info_edit_1",
	}

	err = suite.database.SaveSoftwareUpgradePlan(1, planEdit1, 9)
	suite.Require().NoError(err)

	rows = []dbtypes.SoftwareUpgradePlanRow{}
	err = suite.database.Sqlx.Select(&rows, `SELECT * FROM software_upgrade_plan`)
	suite.Require().NoError(err)
	suite.Require().Len(rows, 1)
	suite.Require().Equal(rows, []dbtypes.SoftwareUpgradePlanRow{
		dbtypes.NewSoftwareUpgradePlanRow(1, plan.Name, plan.Height, plan.Info, 10),
	})

	// ----------------------------------------------------------------------------------------------------------------
	// Update software upgrade plan with same height
	planEdit2 := upgradetypes.Plan{
		Name:   "name_edit_2",
		Height: 102,
		Info:   "info_edit_2",
	}

	err = suite.database.SaveSoftwareUpgradePlan(1, planEdit2, 10)
	suite.Require().NoError(err)

	rows = []dbtypes.SoftwareUpgradePlanRow{}
	err = suite.database.Sqlx.Select(&rows, `SELECT * FROM software_upgrade_plan`)
	suite.Require().NoError(err)
	suite.Require().Len(rows, 1)
	suite.Require().Equal(rows, []dbtypes.SoftwareUpgradePlanRow{
		dbtypes.NewSoftwareUpgradePlanRow(1, planEdit2.Name, planEdit2.Height, planEdit2.Info, 10),
	})

	// ----------------------------------------------------------------------------------------------------------------
	// Update software upgrade plan with higher height
	planEdit3 := upgradetypes.Plan{
		Name:   "name_edit_3",
		Height: 103,
		Info:   "info_edit_3",
	}

	err = suite.database.SaveSoftwareUpgradePlan(1, planEdit3, 11)
	suite.Require().NoError(err)

	rows = []dbtypes.SoftwareUpgradePlanRow{}
	err = suite.database.Sqlx.Select(&rows, `SELECT * FROM software_upgrade_plan`)
	suite.Require().NoError(err)
	suite.Require().Len(rows, 1)
	suite.Require().Equal(rows, []dbtypes.SoftwareUpgradePlanRow{
		dbtypes.NewSoftwareUpgradePlanRow(1, planEdit3.Name, planEdit3.Height, planEdit3.Info, 11),
	})
}

func (suite *DbTestSuite) TestBigDipperDb_SaveFastUpgradeEvents() {
	// No proposal row: a block's events are handled before its transactions, and blocks
	// are not always parsed in height order, so the event can come before the proposal.
	events := []types.FastUpgradeEvent{
		types.NewFastUpgradeEvent(1, "fastupgrade_started", 1150, "", 1000),
		types.NewFastUpgradeEvent(1, "fastupgrade_dropped", 1150, "gov_tally_rejected", 1149),
	}
	suite.Require().NoError(suite.database.SaveFastUpgradeEvents(events))

	// Parsing the same block again keeps one row per event
	suite.Require().NoError(suite.database.SaveFastUpgradeEvents(events))

	var rows []dbtypes.FastUpgradeEventRow
	err := suite.database.Sqlx.Select(&rows, `SELECT * FROM fast_upgrade_event ORDER BY height`)
	suite.Require().NoError(err)
	suite.Require().Equal([]dbtypes.FastUpgradeEventRow{
		{ProposalID: 1, Type: "fastupgrade_started", UpgradeHeight: 1150, Reason: "", Height: 1000},
		{ProposalID: 1, Type: "fastupgrade_dropped", UpgradeHeight: 1150, Reason: "gov_tally_rejected", Height: 1149},
	}, rows)
}

func (suite *DbTestSuite) TestBigDipperDb_DeleteSoftwareUpgradePlan() {
	_ = suite.getProposalRow(1)

	// Save software upgrade plan at height 10 with upgrade height at 100
	var plan = upgradetypes.Plan{
		Name:   "name",
		Height: 100,
		Info:   "info",
	}

	err := suite.database.SaveSoftwareUpgradePlan(1, plan, 10)
	suite.Require().NoError(err)

	// Delete software upgrade plan
	err = suite.database.DeleteSoftwareUpgradePlan(1)
	suite.Require().NoError(err)

	var rows []dbtypes.SoftwareUpgradePlanRow
	err = suite.database.Sqlx.Select(&rows, `SELECT * FROM software_upgrade_plan`)
	suite.Require().NoError(err)
	suite.Require().Len(rows, 0)

}

func (suite *DbTestSuite) TestBigDipperDb_CheckSoftwareUpgradePlan() {
	_ = suite.getProposalRow(1)

	// Save software upgrade plan at height 10 with upgrade height at 100
	var plan = upgradetypes.Plan{
		Name: "name",
		// the Height here is the upgrade height
		Height: 100,
		Info:   "info",
	}

	err := suite.database.SaveSoftwareUpgradePlan(1, plan, 10)
	suite.Require().NoError(err)

	// Check software upgrade plan at existing height
	exist, err := suite.database.CheckSoftwareUpgradePlan(100)
	suite.Require().NoError(err)
	suite.Require().Equal(true, exist)

	// Check software upgrade plan at non-existing height
	exist, err = suite.database.CheckSoftwareUpgradePlan(11)
	suite.Require().NoError(err)
	suite.Require().Equal(false, exist)
}
