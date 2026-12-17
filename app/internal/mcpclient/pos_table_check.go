package mcpclient

import (
	"context"
	"errors"
	"strconv"

	"github.com/mbaragiola/gomar/app/internal/tablecheck"
)

type POSTableCheck struct {
	TableNumber  int64  `json:"table_number"`
	TotalMinor   int64  `json:"total_minor"`
	State        string `json:"state"`
	HandoffURL   string `json:"handoff_url"`
	FiscalStatus string `json:"fiscal_status"`
}

func (c *Client) ReadPOSTableCheck(ctx context.Context, entity, outlet, table int64) (POSTableCheck, error) {
	if table < 1 || table > tablecheck.MaxTable {
		return POSTableCheck{}, errors.New("indicá un número de mesa entre 1 y 9999")
	}
	var wire struct {
		POSTableCheck
		CheckRef string `json:"check_ref"`
	}
	if err := c.getWorkspace(ctx, entity, outlet, "/pos-table-checks/"+strconv.FormatInt(table, 10), nil, &wire); err != nil {
		return POSTableCheck{}, err
	}
	result := wire.POSTableCheck
	if result.TableNumber != table || result.TotalMinor < 1 || result.TotalMinor > tablecheck.MaxTotalMinor ||
		(result.State != "untendered" && result.State != "manual_records" && result.State != "ready_for_review") ||
		(result.FiscalStatus != "pending" && result.FiscalStatus != "issued" && result.FiscalStatus != "needs_reconciliation") ||
		result.HandoffURL != tablecheck.TableLink(entity, outlet, table) || !tablecheck.ValidCheckReference(wire.CheckRef) {
		return POSTableCheck{}, invalidResponse
	}
	result.HandoffURL += "&check=" + wire.CheckRef
	return result, nil
}
