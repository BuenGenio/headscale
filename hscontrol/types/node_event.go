package types

import "time"

// NodeEventType enumerates the kinds of recorded node activity.
type NodeEventType string

const (
	NodeEventRegistered     NodeEventType = "registered"
	NodeEventRenamed        NodeEventType = "renamed"
	NodeEventExpired        NodeEventType = "expired"
	NodeEventDeleted        NodeEventType = "deleted"
	NodeEventMoved          NodeEventType = "moved"
	NodeEventTagsSet        NodeEventType = "tags_set"
	NodeEventRoutesApproved NodeEventType = "routes_approved"
	NodeEventOnline         NodeEventType = "online"
	NodeEventOffline        NodeEventType = "offline"
)

// NodeEvent is a single activity/audit record for a node. It is written
// best-effort alongside the operation that triggered it; a failure to record an
// event must never fail the parent operation.
type NodeEvent struct {
	ID        uint64        `gorm:"primary_key"                json:"id"`
	NodeID    NodeID        `gorm:"index;not null"             json:"nodeId"`
	Type      NodeEventType `gorm:"index"                      json:"type"`
	Detail    string        `json:"detail"`
	CreatedAt time.Time     `json:"createdAt"`
}
