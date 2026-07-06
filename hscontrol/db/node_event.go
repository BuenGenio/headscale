package db

import (
	"github.com/juanfont/headscale/hscontrol/types"
	"github.com/rs/zerolog/log"
	"gorm.io/gorm"
)

// RecordNodeEvent stores an activity record for a node inside the given
// transaction. Best-effort: it logs and swallows errors so it can be called
// from within an operation without risking the parent transaction. Call this
// as the last step of a successful operation.
func RecordNodeEvent(tx *gorm.DB, nodeID types.NodeID, typ types.NodeEventType, detail string) {
	if err := tx.Create(&types.NodeEvent{
		NodeID: nodeID,
		Type:   typ,
		Detail: detail,
	}).Error; err != nil {
		log.Warn().Err(err).
			Uint64("node.id", uint64(nodeID)).
			Str("event.type", string(typ)).
			Msg("failed to record node event")
	}
}

// ListNodeEvents returns the most recent events for a node, newest first.
func ListNodeEvents(tx *gorm.DB, nodeID types.NodeID, limit int) ([]types.NodeEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}

	var events []types.NodeEvent
	err := tx.
		Where("node_id = ?", nodeID).
		Order("id DESC").
		Limit(limit).
		Find(&events).Error

	return events, err
}

// ListNodeEvents returns the most recent events for a node, newest first.
func (hsdb *HSDatabase) ListNodeEvents(nodeID types.NodeID, limit int) ([]types.NodeEvent, error) {
	return Read(hsdb.DB, func(rx *gorm.DB) ([]types.NodeEvent, error) {
		return ListNodeEvents(rx, nodeID, limit)
	})
}
