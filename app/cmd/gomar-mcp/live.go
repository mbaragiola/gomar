package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"

	"github.com/mbaragiola/gomar/app/internal/gomarmcp"
	"github.com/mbaragiola/gomar/app/internal/mcpclient"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const liveUsage = "uso: gomar-mcp --origin=<origen de Gomar> --token-file=<ruta absoluta privada> [--diagnostics] [--wiki-proposal-token-file=<ruta privada>] [--document-proposal-token-file=<ruta privada>] [--wiki-edit-proposal-token-file=<ruta privada>] [--stock-receipt-proposal-token-file=<ruta privada>] [--proposal-session-token-file=<ruta privada> --proposal-session-action=<acción autorizada>]"

type outletArgs = gomarmcp.OutletArgs

func liveServer(client *mcpclient.Client) *mcp.Server {
	return gomarmcp.NewReadServer(client)
}

type quietWriter struct{ io.Writer }

func (quietWriter) Close() error { return nil }

func runLive(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	fs := flag.NewFlagSet("gomar-mcp", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	origin := fs.String("origin", "", "")
	diagnostics := fs.Bool("diagnostics", false, "")
	tokenFile := fs.String("token-file", "", "")
	proposalFile := fs.String("wiki-proposal-token-file", "", "")
	documentProposalFile := fs.String("document-proposal-token-file", "", "")
	wikiEditProposalFile := fs.String("wiki-edit-proposal-token-file", "", "")
	stockReceiptProposalFile := fs.String("stock-receipt-proposal-token-file", "", "")
	proposalSessionFile := fs.String("proposal-session-token-file", "", "")
	proposalSessionAction := fs.String("proposal-session-action", "pos_product_rename", "")
	var laneFlags proposalLaneFlag
	fs.Var(&laneFlags, "proposal-lane", "")
	laneEntity := fs.Int64("proposal-entity", 0, "")
	laneOutlet := fs.Int64("proposal-outlet", 0, "")
	if fs.Parse(args) != nil || fs.NArg() != 0 || *origin == "" || !filepath.IsAbs(*tokenFile) {
		return errors.New(liveUsage)
	}
	if len(laneFlags) > 0 && repeatedProposalLaneScope(args) {
		return invalidProposalLanes
	}
	lanes, err := parseProposalLanes(fs, laneFlags, *tokenFile, *laneEntity, *laneOutlet)
	if err != nil {
		return err
	}
	var token string
	var pins []os.FileInfo
	if len(lanes) != 0 {
		pins, err = validateProposalLaneFiles(*tokenFile, lanes)
		if err != nil {
			return err
		}
		token, err = readBoundLaneToken(*tokenFile, pins[0])
	} else {
		token, err = mcpclient.ReadToken(*tokenFile)
	}
	if err != nil {
		return err
	}
	client, err := mcpclient.New(*origin, token)
	if err != nil {
		return err
	}
	server := liveServer(client)
	if *diagnostics {
		server.AddReceivingMiddleware(toolDiagnostics(os.Stderr))
	}
	if len(lanes) != 0 {
		if err := attachProposalLanes(server, lanes, pins, *origin, *laneEntity, *laneOutlet, token); err != nil {
			return err
		}
		return server.Run(ctx, &mcp.IOTransport{Reader: io.NopCloser(in), Writer: quietWriter{out}, MaxLineLength: 16 * 1024})
	}
	var addSessionTool func(*mcp.Server, *mcpclient.ProposalClient)
	switch *proposalSessionAction {
	case "pos_product_rename":
		addSessionTool = addPOSRenameProposalTool
	case "document_draft_review":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addDocumentReviewProposalTool
	case "reconciliation_draft_create":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addReconciliationDraftProposalTool
	case "document_draft_point_of_sale_change":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addDocumentPointOfSaleProposalTool
	case "document_draft_number_change":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addDocumentNumberProposalTool
	case "document_draft_edit":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addDocumentEditProposalTool
	case "stock_waste_record":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addStockWasteProposalTool
	case "stock_physical_count":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addStockPhysicalCountProposalTool
	case "pos_product_price_change":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addPOSPriceProposalTool
	case "pos_product_barcode_change":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addPOSBarcodeProposalTool
	case "pos_product_availability_change":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addPOSAvailabilityProposalTool
	case "outlet_display_label_change":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addOutletDisplayLabelProposalTool
	case "reservation_cancellation_policy_change":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addReservationPolicyNoticeProposalTool
	case "reservation_slot_add":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addReservationSlotAddProposalTool
	case "reservation_table_add":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addReservationTableAddProposalTool
	case "reservation_confirm":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addReservationConfirmProposalTool
	case "reservation_cancel":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addReservationCancelProposalTool
	case "pos_product_create":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addPOSCreateProposalTool
	case "stock_product_setup":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addStockProductSetupProposalTool
	case "stock_tracking_change":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addStockTrackingProposalTool
	case "stock_minimum_change":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addStockMinimumProposalTool
	case "supplier_legal_name_change":
		if *proposalSessionFile == "" {
			return errors.New(liveUsage)
		}
		addSessionTool = addSupplierLegalNameProposalTool
	default:
		return errors.New(liveUsage)
	}
	maxLine := 16 * 1024
	usedTokens := map[string]bool{token: true}
	for _, cfg := range []struct {
		file string
		add  func(*mcp.Server, *mcpclient.ProposalClient)
	}{
		{*proposalFile, addWikiProposalTool},
		{*documentProposalFile, gomarmcp.AddDocumentProposalTool},
		{*wikiEditProposalFile, addWikiEditProposalTool},
		{*stockReceiptProposalFile, gomarmcp.AddStockReceiptProposalTool},
		{*proposalSessionFile, addSessionTool},
	} {
		if cfg.file == "" {
			continue
		}
		if !filepath.IsAbs(cfg.file) {
			return errors.New(liveUsage)
		}
		proposalToken, err := mcpclient.ReadToken(cfg.file)
		if err != nil {
			return err
		}
		if usedTokens[proposalToken] {
			return errors.New("cada tipo de consulta o propuesta requiere su propia clave")
		}
		proposals, err := mcpclient.NewProposalClient(*origin, proposalToken)
		if err != nil {
			return err
		}
		usedTokens[proposalToken] = true
		cfg.add(server, proposals)
	}
	if *proposalFile != "" || *wikiEditProposalFile != "" {
		maxLine = 128 * 1024
	}
	return server.Run(ctx, &mcp.IOTransport{Reader: io.NopCloser(in), Writer: quietWriter{out}, MaxLineLength: maxLine})
}
