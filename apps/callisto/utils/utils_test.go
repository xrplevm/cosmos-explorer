package utils

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRemoveDuplicateValues(t *testing.T) {
	require.Equal(t, []string{"a", "b", "c"}, RemoveDuplicateValues([]string{"a", "b", "a", "c", "b"}))

	// A failed transaction has no events, so no involved addresses: the result
	// must be an empty slice, not nil, or the message insert stores NULL in
	// involved_accounts_addresses and fails its NOT NULL constraint.
	for _, in := range [][]string{nil, {}} {
		out := RemoveDuplicateValues(in)
		require.NotNil(t, out)
		require.Empty(t, out)
	}
}
