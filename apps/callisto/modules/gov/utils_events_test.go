package gov_test

import (
	"testing"

	abci "github.com/cometbft/cometbft/abci/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	govtypesv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	"github.com/stretchr/testify/require"

	"github.com/xrplevm/cosmos-explorer/apps/callisto/modules/gov"
	"github.com/xrplevm/cosmos-explorer/apps/callisto/types"
)

func TestFastUpgradeEventsFromEvents(t *testing.T) {
	attrs := func(pairs ...string) []abci.EventAttribute {
		var attributes []abci.EventAttribute
		for i := 0; i < len(pairs); i += 2 {
			attributes = append(attributes, abci.EventAttribute{Key: pairs[i], Value: pairs[i+1]})
		}
		return attributes
	}

	tests := []struct {
		name      string
		events    []abci.Event
		expected  []types.FastUpgradeEvent
		shouldErr bool
	}{
		{
			"other block events are ignored",
			[]abci.Event{{Type: "active_proposal", Attributes: attrs("proposal_id", "7")}},
			nil,
			false,
		},
		{
			"early close and dropped events return properly",
			[]abci.Event{
				{Type: "fastupgrade_early_close", Attributes: attrs("proposal_id", "7", "plan_name", "v12.1.0", "upgrade_height", "1150")},
				{Type: "fastupgrade_dropped", Attributes: attrs("proposal_id", "8", "upgrade_height", "1300", "reason", "gov_tally_rejected")},
			},
			[]types.FastUpgradeEvent{
				types.NewFastUpgradeEvent(7, "fastupgrade_early_close", 1150, "", 1149),
				types.NewFastUpgradeEvent(8, "fastupgrade_dropped", 1300, "gov_tally_rejected", 1149),
			},
			false,
		},
		{
			"invalid proposal id returns error",
			[]abci.Event{{Type: "fastupgrade_started", Attributes: attrs("proposal_id", "seven", "upgrade_height", "1150")}},
			nil,
			true,
		},
		{
			"missing proposal id returns error",
			[]abci.Event{{Type: "fastupgrade_started", Attributes: attrs("upgrade_height", "1150")}},
			nil,
			true,
		},
		{
			"missing upgrade height returns error",
			[]abci.Event{{Type: "fastupgrade_started", Attributes: attrs("proposal_id", "7")}},
			nil,
			true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := gov.FastUpgradeEventsFromEvents(test.events, 1149)
			if test.shouldErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, test.expected, result)
			}
		})
	}
}

func TestWeightVoteOptionFromEvents(t *testing.T) {
	tests := []struct {
		name      string
		events    sdk.StringEvents
		expected  []govtypesv1.WeightedVoteOption
		shouldErr bool
	}{
		{
			"json option from vote event returns properly",
			sdk.StringEvents{
				sdk.StringEvent{
					Type: "vote",
					Attributes: []sdk.Attribute{
						sdk.NewAttribute(govtypes.AttributeKeyOption, "{\"option\":1,\"weight\":\"1.000000000000000000\"}"),
					},
				},
			},
			[]govtypesv1.WeightedVoteOption{{Option: govtypesv1.OptionYes, Weight: "1.000000000000000000"}},
			false,
		},
		{
			"string option from vote event returns properly",
			sdk.StringEvents{
				sdk.StringEvent{
					Type: "vote",
					Attributes: []sdk.Attribute{
						sdk.NewAttribute(govtypes.AttributeKeyOption, "option:VOTE_OPTION_NO weight:\"1.000000000000000000\""),
					},
				},
			},
			[]govtypesv1.WeightedVoteOption{{Option: govtypesv1.OptionNo, Weight: "1.000000000000000000"}},
			false,
		},
		{
			"invalid option from vote event returns error",
			sdk.StringEvents{
				sdk.StringEvent{
					Type: "vote",
					Attributes: []sdk.Attribute{
						sdk.NewAttribute("other", "value"),
					},
				},
			},
			[]govtypesv1.WeightedVoteOption{},
			true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := gov.WeightVoteOptionsFromEvents(test.events)
			if test.shouldErr {
				require.Error(t, err)
			} else {
				require.Equal(t, test.expected, result)
			}
		})
	}
}
