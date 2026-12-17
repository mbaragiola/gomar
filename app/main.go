package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:8080", "numeric loopback IP and port")
	unixPath := flag.String("listen-unix", "", "protected owner-only Linux Unix socket, mutually exclusive with -listen")
	unixAuthority := flag.String("unix-https-authority", "", "exact lowercase HTTPS authority for protected Unix ingress")
	state := flag.String("state", "", "directory for private application files")
	initOnly := flag.Bool("init", false, "apply migrations and exit")
	checkOnly := flag.Bool("check", false, "verify the PostgreSQL schema and existing state without changing them")
	admin := flag.String("create-admin", "", "create a local platform administrator (password on stdin)")
	admitOwner := flag.Bool("admit-owner", false, "verify a new owner by email and create one organization and outlet from private stdin")
	enableDelivery := flag.Bool("enable-delivery", false, "enable the prototype delivery inbox for permitted staff")
	liveFiscal := flag.Bool("enable-live-fiscal", false, "reserved for approved ARCA issuance (unavailable)")
	enablePOS := flag.Bool("enable-pos", false, "enable the prototype POS for permitted staff")
	enablePOSTableFinalization := flag.Bool("enable-pos-table-finalization", false, "allow authorized staff to finalize covered saved checks as POS sales")
	enablePOSManualTender := flag.Bool("enable-pos-manual-tender", false, "allow staff to note and correct outside payments in the POS preview")
	enablePOSTableChecks := flag.Bool("enable-pos-table-checks", false, "enable online untendered table checks for authorized POS staff")
	enableMCPRemote := flag.Bool("enable-mcp-remote", false, "serve read-only MCP over HTTPS with OAuth")
	enableMCP := flag.Bool("enable-mcp", false, "allow scoped staff read-only MCP access")
	enableWikiProposals := flag.Bool("enable-mcp-wiki-proposals", false, "allow administrators to propose new wiki articles for browser approval")
	enableDocumentProposals := flag.Bool("enable-mcp-document-proposals", false, "allow staff to propose document drafts for browser approval")
	enableWikiEditProposals := flag.Bool("enable-mcp-wiki-edit-proposals", false, "allow administrators to propose wiki edits for browser approval")
	enableStockReceiptProposals := flag.Bool("enable-mcp-stock-receipt-proposals", false, "allow staff to propose stock receipts for browser approval")
	enableProposalSessions := flag.Bool("enable-mcp-proposal-sessions", false, "allow selected chat proposals for browser approval")
	enableProviderAuth := flag.Bool("enable-provider-auth", false, "allow explicitly configured OpenID Connect login providers")
	enableAdminRecovery := flag.Bool("enable-admin-recovery-realm", false, "use a separate browser password session for administration")
	employeeOnboarding := flag.Bool("enable-employee-onboarding", false, "enable organization-managed employee accounts")
	providerEmployee := flag.Bool("provider-employee-sign-in", false, "allow configured providers and managed employee sign-in, but not ordinary passwords")
	providerOnly := flag.Bool("provider-only-sign-in", false, "allow only configured providers for normal application sign-in")
	googleOnly := flag.Bool("allow-google-only-sign-in", false, "require only Google with -provider-only-sign-in")
	enableStock := flag.Bool("enable-stock", false, "enable optional finished-item stock for the prototype POS")
	enableSupplierNameProposals := flag.Bool("enable-mcp-supplier-legal-name-proposals", false, "allow proposing a business-wide supplier legal name for browser approval")
	enableStockProductSetupProposals := flag.Bool("enable-mcp-stock-product-setup-proposals", false, "allow proposing first-time disabled stock setup for browser approval")
	enableStockTrackingProposals := flag.Bool("enable-mcp-stock-tracking-proposals", false, "allow proposing a stock tracking change for browser approval")
	enableStockMinimumProposals := flag.Bool("enable-mcp-stock-minimum-proposals", false, "allow proposing a stock minimum for browser approval")
	enablePOSCreateProposals := flag.Bool("enable-mcp-pos-create-proposals", false, "allow proposing creation of one POS catalog item for browser approval")
	enableReservationCancelProposals := flag.Bool("enable-mcp-reservation-cancel-proposals", false, "allow proposing cancellation of one future reservation for browser approval")
	enableOutletDisplayLabelProposals := flag.Bool("enable-mcp-outlet-display-label-proposals", false, "allow proposing an outlet display label for browser approval")
	enableReservationPolicyNoticeProposals := flag.Bool("enable-mcp-reservation-policy-notice-proposals", false, "allow proposing informational notice hours for one disabled reservation venue")
	enableReservationSlotAddProposals := flag.Bool("enable-mcp-reservation-slot-add-proposals", false, "allow proposing one future slot for a disabled reservation venue")
	enableReservationTableAddProposals := flag.Bool("enable-mcp-reservation-table-add-proposals", false, "allow proposing one table for a disabled reservation venue")
	enableReservationConfirmProposals := flag.Bool("enable-mcp-reservation-confirm-proposals", false, "allow proposing confirmation of one pending reservation for browser approval")
	publicationOriginSecretFile := flag.String("reservation-publication-secret-file", "", "serve published reservations through protected HTTPS ingress")
	mailDomain := flag.String("staff-email-domain", "", "dedicated incoming mail subdomain")
	mailKey := flag.String("staff-email-key-file", "", "private relay signing key file")
	var whatsappFiles []string
	flag.Func("whatsapp-config", "private WhatsApp Business config file per number (repeatable, protected Unix ingress only)", func(path string) error {
		whatsappFiles = append(whatsappFiles, path)
		return nil
	})
	publicReservations := flag.Bool("public-reservations", false, "enable the guest reservation routes for explicitly enabled venues")
	reservationContacts := flag.Bool("enable-reservation-contacts", false, "collect reservation contacts only at configured public venues")
	enableReconciliationDraftProposals := flag.Bool("enable-mcp-reconciliation-draft-proposals", false, "allow an empty single-branch draft proposal for browser approval")
	enablePOSCatalogProposals := flag.Bool("enable-mcp-pos-catalog-proposals", false, "allow proposing POS price and availability changes for browser approval")
	enableStockAdjustmentProposals := flag.Bool("enable-mcp-stock-adjustment-proposals", false, "allow proposing stock waste and physical counts for browser approval")
	enableDocumentPointOfSaleProposals := flag.Bool("enable-mcp-document-point-of-sale-proposals", false, "allow proposing one draft document printed point-of-sale correction")
	enableDocumentNumberProposals := flag.Bool("enable-mcp-document-number-proposals", false, "allow proposing one draft document number correction for browser approval")
	enableDocumentEditProposals := flag.Bool("enable-mcp-document-edit-proposals", false, "allow proposing draft document date and amount edits for browser approval")
	enableDocumentReviewProposals := flag.Bool("enable-mcp-document-review-proposals", false, "allow staff to propose draft document review for browser approval")
	flag.Parse()
	if err := validateFiscalConfig(*liveFiscal, os.Getenv); err != nil {
		log.Fatal(err)
	}
	explicitTCP, unixMode, createAdmin := false, false, false
	flag.Visit(func(f *flag.Flag) {
		if !*enableMCP && strings.HasPrefix(f.Name, "enable-mcp-") && f.Value.String() == "true" {
			log.Fatalf("-%s requires -enable-mcp", f.Name)
		}
		explicitTCP = explicitTCP || f.Name == "listen"
		unixMode = unixMode || f.Name == "listen-unix" || f.Name == "unix-https-authority"
		createAdmin = createAdmin || f.Name == "create-admin"
	})
	if *enableMCPRemote && (!*enableMCP || !unixMode) {
		log.Fatal("-enable-mcp-remote requires -enable-mcp and protected HTTPS Unix ingress")
	}
	if *reservationContacts && !*publicReservations {
		log.Fatal("-enable-reservation-contacts requires -public-reservations")
	}
	if *enableStockProductSetupProposals && (!*enablePOS || !*enableStock) {
		log.Fatal("-enable-mcp-stock-product-setup-proposals requires -enable-pos and -enable-stock")
	}
	if *enableStockTrackingProposals && (!*enablePOS || !*enableStock) {
		log.Fatal("-enable-mcp-stock-tracking-proposals requires -enable-pos and -enable-stock")
	}
	if *enableStockMinimumProposals && (!*enablePOS || !*enableStock) {
		log.Fatal("-enable-mcp-stock-minimum-proposals requires -enable-pos and -enable-stock")
	}
	if *enablePOSCreateProposals && !*enablePOS {
		log.Fatal("-enable-mcp-pos-create-proposals requires -enable-pos")
	}
	if *enableReservationCancelProposals && !*publicReservations {
		log.Fatal("-enable-mcp-reservation-cancel-proposals requires -public-reservations")
	}
	if *enableReservationConfirmProposals && !*publicReservations {
		log.Fatal("-enable-mcp-reservation-confirm-proposals requires -public-reservations")
	}
	if *enableProposalSessions && !*enablePOS {
		log.Fatal("-enable-mcp-proposal-sessions requires -enable-pos")
	}
	if *enablePOSCatalogProposals && !*enablePOS {
		log.Fatal("-enable-mcp-pos-catalog-proposals requires -enable-pos")
	}
	if *enableStockAdjustmentProposals && (!*enablePOS || !*enableStock) {
		log.Fatal("-enable-mcp-stock-adjustment-proposals requires -enable-pos and -enable-stock")
	}
	if *enableStockReceiptProposals && (!*enablePOS || !*enableStock) {
		log.Fatal("-enable-mcp-stock-receipt-proposals requires -enable-pos and -enable-stock")
	}
	if *enablePOSTableFinalization && (!*enablePOSManualTender || !*enablePOSTableChecks || !*enablePOS) {
		log.Fatal("table finalization requires POS, saved checks and manual tender")
	}
	if *enablePOSManualTender && (!*enablePOSTableChecks || !*enablePOS) {
		log.Fatal("-enable-pos-manual-tender requires -enable-pos and -enable-pos-table-checks")
	}
	if *enablePOSTableChecks && !*enablePOS {
		log.Fatal("table checks require POS")
	}
	if *enableStock && !*enablePOS {
		log.Fatal("-enable-stock requires -enable-pos")
	}
	modes := 0
	for _, enabled := range []bool{*initOnly, *checkOnly, createAdmin, *admitOwner} {
		if enabled {
			modes++
		}
	}
	if *state == "" || flag.NArg() != 0 || modes > 1 || modes != 0 && (explicitTCP || unixMode || *publicReservations || *reservationContacts || *enableReservationConfirmProposals || *enableReservationTableAddProposals || *enableReservationSlotAddProposals || *enableReservationPolicyNoticeProposals || *enableOutletDisplayLabelProposals || *enableReservationCancelProposals || *enablePOSCreateProposals || *enableStockMinimumProposals || *enableStockTrackingProposals || *enableStockProductSetupProposals || *enableSupplierNameProposals || *enablePOS || *enableDelivery || *enableMCP || *enableWikiProposals || *enableDocumentProposals || *enableWikiEditProposals || *enableStockReceiptProposals || *enableProposalSessions || *enableDocumentReviewProposals || *enableDocumentEditProposals || *enableDocumentNumberProposals || *enableDocumentPointOfSaleProposals || *enableStockAdjustmentProposals || *enablePOSCatalogProposals || *enableReconciliationDraftProposals || *enableProviderAuth || *enableAdminRecovery || *providerOnly || *googleOnly || *providerEmployee || *employeeOnboarding) {
		log.Fatal("provide -state; choose at most one of -init, -check, -create-admin and -admit-owner without server flags")
	}
	if len(whatsappFiles) > 0 && (modes != 0 || !unixMode || *publicReservations) {
		log.Fatal("WhatsApp requires protected Unix serving without direct public reservation routes")
	}
	var relayKey string
	if *mailDomain != "" || *mailKey != "" {
		if modes != 0 || !unixMode || !menuDomain.MatchString(*mailDomain) || strings.ToLower(*mailDomain) != *mailDomain {
			log.Fatal("staff mail needs a dedicated domain and protected Unix listener")
		}
		var err error
		relayKey, err = readProviderSecretFile(*mailKey)
		if err != nil || len(relayKey) < 32 {
			log.Fatal("invalid staff mail key file")
		}
	}
	var publicationOriginSecret string
	if *publicationOriginSecretFile != "" {
		if modes != 0 || !unixMode || *publicReservations {
			log.Fatal("published reservations require protected Unix serving without direct public reservation routes")
		}
		var err error
		publicationOriginSecret, err = readProviderSecretFile(*publicationOriginSecretFile)
		if err != nil || !validReservationPublicationSecret(publicationOriginSecret) {
			log.Fatal("invalid reservation publication secret file")
		}
	}
	adminUsername := strings.TrimSpace(*admin)
	if createAdmin && adminUsername == "" {
		log.Fatal("provide a local administrator username")
	}
	var addr netip.AddrPort
	if unixMode {
		if explicitTCP || !validUnixSocketPath(*unixPath) || !validUnixAuthority(*unixAuthority) {
			log.Fatal("provide a protected -listen-unix path and -unix-https-authority, with no other listener or mode")
		}
	} else {
		var err error
		addr, err = netip.ParseAddrPort(*listen)
		if err != nil || addr.Addr().Zone() != "" || !addr.Addr().IsLoopback() {
			log.Fatal("-listen must use a numeric loopback IP and port")
		}
	}
	if *googleOnly && !*providerOnly {
		log.Fatal(errGoogleOnlyMode)
	}
	if err := employeeSignInFlags(*employeeOnboarding, *providerOnly, *providerEmployee, *enableProviderAuth, *enableAdminRecovery); err != nil {
		log.Fatal(err)
	}
	if err := validateAdminRecovery(*enableAdminRecovery, unixMode, postgresMigrationNames); err != nil {
		log.Fatal(err)
	}
	providerAuth, err := providerRuntimeAuth(providerRuntimeSettings{
		enabled: *enableProviderAuth, protectedIngress: unixMode, authority: *unixAuthority,
		migrations: postgresMigrationNames, env: os.Getenv, readSecret: readProviderSecretFile,
	})
	if err != nil {
		log.Fatal(err)
	}
	if err = validateProviderSignIn(*enableAdminRecovery, *providerOnly || *providerEmployee, *googleOnly, postgresMigrationNames, providerAuth); err != nil {
		log.Fatal(err)
	}
	// Resolve and reserve the exact protected listener before opening (or
	// migrating) state. An invalid, unsafe, or occupied path cannot cause
	// any state writes. The verified socket is deliberately retained if a
	// later startup step fails; never unlink a path on fatal startup.
	var ingress *unixIngress
	if unixMode {
		var err error
		ingress, err = listenProtectedUnix(*unixPath)
		if err != nil {
			log.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	db, err := connectPostgres(ctx, os.Getenv("GOMAR_POSTGRES_DSN"))
	if err == nil {
		if *initOnly {
			err = preparePostgresState(*state)
		} else {
			err = verifyPostgresState(*state)
		}
	}
	if err == nil {
		if *initOnly {
			err = migratePostgres(ctx, db)
		} else {
			err = verifyPostgresMigrations(ctx, db)
		}
	}
	if err == nil && *enableAdminRecovery {
		err = verifyLocalAdminRecoveryAccount(ctx, db)
	}
	cancel()
	if err != nil {
		log.Fatalf("open foundation state: %v", err)
	}
	defer db.Close()
	if *initOnly || *checkOnly {
		return
	}
	if *admitOwner {
		if err := admitFirstOwner(db, os.Stdin, os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	if createAdmin {
		password, err := readLocalAdminPassword(os.Stdin, adminUsername)
		if err != nil {
			log.Fatal(err)
		}
		encoded := encodePassword(password)
		if _, err := db.ExecContext(context.Background(), `INSERT INTO users(username,password,active,staff,superuser,record_id)
			VALUES ($1, $2, TRUE, TRUE, TRUE, $3)`, adminUsername, encoded, newRecordUUIDv7(time.Now())); err != nil {
			log.Fatal("could not create local administrator")
		}
		return
	}
	privateRoot, err := os.OpenRoot(filepath.Join(*state, "private"))
	if err != nil {
		log.Fatalf("open private storage: %v", err)
	}
	defer privateRoot.Close()
	var listener net.Listener
	server := &http.Server{
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	application := &app{db: db, reservationContacts: *reservationContacts, employeeOnboarding: *employeeOnboarding, providerEmployee: *providerEmployee, providerAuth: providerAuth, adminRecovery: *enableAdminRecovery, providerOnly: *providerOnly, googleOnlySignIn: *googleOnly, privateRoot: privateRoot, publicReservations: *publicReservations, enableMCPReservationConfirmProposals: *enableReservationConfirmProposals, enableMCPReservationTableAddProposals: *enableReservationTableAddProposals, enableMCPReservationSlotAddProposals: *enableReservationSlotAddProposals, enableMCPReservationPolicyNoticeProposals: *enableReservationPolicyNoticeProposals, enableMCPOutletDisplayLabelProposals: *enableOutletDisplayLabelProposals, enableMCPReservationCancelProposals: *enableReservationCancelProposals, enableMCPPOSCreateProposals: *enablePOSCreateProposals, enableMCPStockMinimumProposals: *enableStockMinimumProposals, enableMCPStockTrackingProposals: *enableStockTrackingProposals, enableMCPStockProductSetupProposals: *enableStockProductSetupProposals, enableMCPSupplierNameProposals: *enableSupplierNameProposals, enablePOS: *enablePOS, enablePOSTableChecks: *enablePOSTableChecks, enablePOSManualTender: *enablePOSManualTender, enablePOSTableFinalization: *enablePOSTableFinalization,
		enableDelivery: *enableDelivery, enableStock: *enableStock, enableMCP: *enableMCP, enableMCPRemote: *enableMCPRemote, enableMCPWikiProposals: *enableWikiProposals, enableMCPDocumentProposals: *enableDocumentProposals, enableMCPWikiEditProposals: *enableWikiEditProposals, enableMCPStockReceiptProposals: *enableStockReceiptProposals, enableMCPProposalSessions: *enableProposalSessions, enableMCPDocumentReviewProposals: *enableDocumentReviewProposals, enableMCPDocumentEditProposals: *enableDocumentEditProposals, enableMCPDocumentNumberProposals: *enableDocumentNumberProposals, enableMCPDocumentPointOfSaleProposals: *enableDocumentPointOfSaleProposals, enableMCPPOSCatalogProposals: *enablePOSCatalogProposals, enableMCPStockAdjustmentProposals: *enableStockAdjustmentProposals, enableMCPReconciliationDraftProposals: *enableReconciliationDraftProposals}
	if ingress != nil {
		server.DisableGeneralOptionsHandler = true
		server.BaseContext = ingress.baseContext
		server.ConnContext = ingress.connContext
		application.host = *unixAuthority
		application.mailDomain, application.mailKey = *mailDomain, relayKey
		handler := application.routes()
		if relayKey != "" {
			ordinary := handler
			handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/webhooks/staff-email" {
					application.staffMail(w, r)
					return
				}
				ordinary.ServeHTTP(w, r)
			})
		}
		if publicationOriginSecret != "" {
			guest, err := reservationPublicationOrigin(db, publicationOriginSecret, time.Now)
			if err != nil {
				log.Fatal(err)
			}
			handler = withReservationPublicationOrigin(handler, guest)
		}
		if len(whatsappFiles) > 0 {
			bot, err := newWhatsApp(db, whatsappFiles...)
			if err != nil {
				log.Fatal("invalid WhatsApp reservation configuration")
			}
			bot.configureMenus(application)
			workers, stopWorkers := context.WithCancel(context.Background())
			defer stopWorkers()
			for _, number := range bot.numbers {
				for range 2 {
					go number.queueWorker(workers)
				}
			}
			ordinary := handler
			handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/webhooks/whatsapp" {
					bot.ServeHTTP(w, r)
					return
				}
				ordinary.ServeHTTP(w, r)
			})
		}
		server.Handler = ingress.wrapHTTPS(*unixAuthority, handler)
	} else {
		listener, err = net.Listen("tcp", addr.String())
		if err != nil {
			log.Fatal(err)
		}
		application.host = listener.Addr().String()
		server.Handler = application.routes()
		fmt.Printf("http://%s\n", listener.Addr())
	}
	pruneContext, stopPruning := context.WithCancel(context.Background())
	defer stopPruning()
	go application.pruneWikiProposalsLoop(pruneContext)
	go application.stagedIntakeSweepLoop(pruneContext)
	go application.sweepInbox(pruneContext)
	go application.credentialPruneLoop(pruneContext)
	go application.reservationExpiryLoop(pruneContext)
	go application.pruneReceipts(pruneContext)
	go application.sweepWhatsAppQueue(pruneContext)
	if ingress != nil {
		if err := ingress.serve(server, protectedUnixShutdownGrace, func() {
			fmt.Printf("unix://%s\n", *unixPath)
		}); err != nil {
			log.Fatal(err)
		}
		return
	}
	log.Fatal(server.Serve(listener))
}
