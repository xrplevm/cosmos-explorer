package utils

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// A failed transaction has no involved addresses; nil would be stored as NULL.
func TestRemoveDuplicateValuesNeverNil(t *testing.T) {
	require.Equal(t, []string{}, RemoveDuplicateValues(nil))
	require.Equal(t, []string{"a", "b"}, RemoveDuplicateValues([]string{"a", "b", "a"}))
}
