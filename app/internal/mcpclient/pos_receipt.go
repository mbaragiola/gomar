package mcpclient

import (
	"context"
	"errors"
	"fmt"

	"github.com/mbaragiola/gomar/app/internal/postime"
)

const POSReceiptPage = "/caja/recibos/{entity}/{outlet}/{request}"

type POSReceiptHandoff struct {
	HandoffURL string `json:"handoff_url"`
}

func POSReceiptURL(entity, outlet int64, request string) string {
	return fmt.Sprintf("/caja/recibos/%d/%d/%s", entity, outlet, request)
}

func (c *Client) POSReceipt(ctx context.Context, entity, outlet int64, request string) (POSReceiptHandoff, error) {
	var result POSReceiptHandoff
	if !postime.ValidRequestID(request) {
		return result, errors.New("indicá la referencia exacta de la venta de Caja")
	}
	if err := c.getWorkspace(ctx, entity, outlet, "/pos-receipts/"+request, nil, &result); err != nil {
		return POSReceiptHandoff{}, err
	}
	if result.HandoffURL != POSReceiptURL(entity, outlet, request) {
		return POSReceiptHandoff{}, invalidResponse
	}
	return result, nil
}
