package gov

import (
	"fmt"

	"github.com/go-co-op/gocron"
	"github.com/rs/zerolog/log"

	"github.com/xrplevm/cosmos-explorer/apps/callisto/modules/utils"
)

// RegisterPeriodicOperations implements modules.PeriodicOperationsModule
func (m *Module) RegisterPeriodicOperations(scheduler *gocron.Scheduler) error {
	log.Debug().Str("module", "gov").Msg("setting up periodic tasks")

	if _, err := scheduler.Every(5).Minutes().Do(func() {
		utils.WatchMethod(m.refreshOpenProposals)
		utils.WatchMethod(m.refreshPendingPools)
	}); err != nil {
		return fmt.Errorf("error while setting up gov period operations: %s", err)
	}

	return nil
}
