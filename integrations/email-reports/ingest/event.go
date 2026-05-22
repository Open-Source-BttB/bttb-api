package ingest

import "time"

type EventType string

const (
	EventTypeSend             EventType = "send"
	EventTypeDelivery         EventType = "delivery"
	EventTypeBounce           EventType = "bounce"
	EventTypeComplaint        EventType = "complaint"
	EventTypeReject           EventType = "reject"
	EventTypeOpen             EventType = "open"
	EventTypeClick            EventType = "click"
	EventTypeRenderingFailure EventType = "rendering_failure"
	EventTypeDeliveryDelay    EventType = "delivery_delay"
)

type Event struct {
	EventType     EventType
	EmailSendID   *int64
	EmailID       *string
	ProviderID    *string
	LinkID        *int // click events; URL resolved via email_tracking_links_lookup
	UserAgent     *string
	IP            *string
	Payload       []byte
	OccurredAt    time.Time
	BounceType    *string
	BounceSubtype *string
	ComplaintType *string
}
