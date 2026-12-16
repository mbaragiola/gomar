package mcpclient

import (
	"context"
	"fmt"
)

type DeliverySummary struct {
	Delayed     bool  `json:"delayed"`
	Accepted    int   `json:"accepted"`
	Delivered   int   `json:"delivered"`
	Read        int   `json:"read"`
	Failed      int   `json:"failed"`
	Unknown     int   `json:"unknown"`
	LastFailure int64 `json:"last_failure"`
}
type WhatsAppSettings struct {
	AnswersRevision int64           `json:"answers_revision"`
	DietaryReview   bool            `json:"dietary_review"`
	Waiting         int             `json:"waiting"`
	Delivery        DeliverySummary `json:"delivery"`
	Ziggy           bool            `json:"ziggy"`
	Configured      bool            `json:"configured"`
	SharePDF        bool            `json:"share_pdf"`
	ExternalMenu    bool            `json:"external_menu"`
	ContactCount    int             `json:"contact_count"`
	HandoffURL      string          `json:"handoff_url"`
	FirstContact    int             `json:"first_contact"`
}

func WhatsAppURL(entity, outlet int64) string { return fmt.Sprintf("/#whatsapp/%d/%d", entity, outlet) }
func (c *Client) WhatsAppSettings(ctx context.Context, entity, outlet int64) (WhatsAppSettings, error) {
	var out WhatsAppSettings
	if err := c.getWorkspace(ctx, entity, outlet, "/whatsapp-settings", nil, &out); err != nil {
		return WhatsAppSettings{}, err
	}
	if out.HandoffURL != WhatsAppURL(entity, outlet) || out.ContactCount < 0 || out.ContactCount > 8 {
		return WhatsAppSettings{}, invalidResponse
	}
	return out, nil
}

type StaffInbox struct {
	Pending    int    `json:"pending"`
	CanManage  bool   `json:"can_manage"`
	HandoffURL string `json:"handoff_url"`
}

func InboxURL(entity, outlet int64) string { return fmt.Sprintf("/#inbox/%d/%d", entity, outlet) }
func (c *Client) StaffInbox(ctx context.Context, entity, outlet int64) (StaffInbox, error) {
	var out StaffInbox
	if err := c.getWorkspace(ctx, entity, outlet, "/staff-inbox", nil, &out); err != nil {
		return StaffInbox{}, err
	}
	if out.Pending < 0 || out.HandoffURL != InboxURL(entity, outlet) {
		return StaffInbox{}, invalidResponse
	}
	return out, nil
}
