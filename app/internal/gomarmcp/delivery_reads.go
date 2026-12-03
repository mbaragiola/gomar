package gomarmcp

import (
	"context"
	"errors"

	"github.com/mbaragiola/gomar/app/internal/mcpclient"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type noArgs struct{}
type discoveryEntityArgs struct {
	EntityID   int64  `json:"entity_id,omitempty" jsonschema:"ID numérico devuelto por gomar_list_entities"`
	EntityUUID string `json:"entity_uuid,omitempty" jsonschema:"UUID devuelto por gomar_list_entities"`
}
type OutletArgs struct {
	EntityID int64 `json:"entity_id" jsonschema:"ID exacto devuelto por gomar_list_entities"`
	OutletID int64 `json:"outlet_id" jsonschema:"ID exacto devuelto por gomar_list_outlets"`
}

// AddReadTool registers a read-only Gomar tool and its typed result.
func AddReadTool[I, O any](server *mcp.Server, name, description string, query func(context.Context, I) (O, error)) {
	closed := false
	mcp.AddTool(server, &mcp.Tool{
		Name: name, Description: description,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closed},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args I) (*mcp.CallToolResult, O, error) {
		value, err := query(ctx, args)
		return nil, value, err
	})
}

// AddDiscoveryTools registers the common business and outlet discoveries.
func AddDiscoveryTools(server *mcp.Server, client *mcpclient.Client) {
	AddReadTool(server, "gomar_list_entities", "Lista las razones sociales de las empresas a las que tenés acceso mediante esta conexión.", func(ctx context.Context, _ noArgs) (mcpclient.Entities, error) { return client.Entities(ctx) })
	AddReadTool(server, "gomar_list_outlets", "Lista los nombres de los locales activos y autorizados de una empresa. Usá el UUID o el ID numérico de gomar_list_entities.", func(ctx context.Context, in discoveryEntityArgs) (mcpclient.Outlets, error) {
		if in.EntityUUID != "" {
			if in.EntityID != 0 {
				return mcpclient.Outlets{}, errors.New("indicá solo entity_uuid o entity_id")
			}
			return client.OutletsByUUID(ctx, in.EntityUUID)
		}
		return client.Outlets(ctx, in.EntityID)
	})
}

// AddDeliveryTools registers the two tools for reading a delivery inbox.
func AddDeliveryTools(server *mcp.Server, client *mcpclient.Client) {
	AddReadTool(server, "gomar_list_recent_delivery", "Consultá los últimos 30 pedidos registrados en Gomar para una sucursal autorizada. Un pedido recibido no está confirmado. No consulta proveedores en vivo ni muestra datos del cliente.", func(ctx context.Context, in OutletArgs) (mcpclient.Delivery, error) {
		return client.Delivery(ctx, in.EntityID, in.OutletID)
	})
	AddReadTool(server, "gomar_delivery_status_summary", "Contá los pedidos recibidos, aceptados y cancelados entre los últimos 100 de la bandeja de delivery de una sucursal autorizada. Es el estado actual en Gomar, no todo el historial ni una consulta al proveedor. No muestra pedidos individuales ni datos de clientes.", func(ctx context.Context, in OutletArgs) (mcpclient.DeliveryStatusSummary, error) {
		return client.DeliveryStatus(ctx, in.EntityID, in.OutletID)
	})
}
