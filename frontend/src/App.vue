<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useFieldFeedback } from './fieldFeedback'
import { appName } from './app-brand'
import { lockOfflinePOS } from './pos/storage'
import { carryWorkspaceEntry, clearWorkspaceEntry, initialWorkspaceEntry, matchesWorkspaceReference, workspaceHref, workspaceQuery } from './workspace-selection'
import type { WorkspaceEntry, WorkspaceReference } from './workspace-selection'
import { ApiError, download, observeSessionRejection, request } from './api'
import { beginSignOut, completeSignOut, isPendingSignOut, pendingSignOut, withSignOutLock } from './session-revocation'
import { draftAttachmentHandoffHref, draftHandoffPrefix, parseDraftAttachmentHandoff } from './document-attachment-handoff'
import type { AttachmentHandoffDetail, DraftAttachmentHandoff } from './document-attachment-handoff'
import ThemeSelect from './components/ThemeSelect.vue'
import McpDocumentProposals from './components/McpDocumentProposals.vue'
import McpProposalSessions from './components/McpProposalSessions.vue'
import McpStockReceiptProposals from './components/McpStockReceiptProposals.vue'
import McpWikiEditProposals from './components/McpWikiEditProposals.vue'
import McpWikiProposals from './components/McpWikiProposals.vue'
import McpConnect from './components/McpConnect.vue'
import McpRemoteConnect from './components/McpRemoteConnect.vue'
import antigravityLogo from './assets/antigravity.png'
import claudeLogo from './assets/claude.svg'
import codexLogo from './assets/codex.svg'
import StockPanel from './components/StockPanel.vue'
import StaffInbox from './components/StaffInbox.vue'
import PurchaseTotals from './components/PurchaseTotals.vue'
import DeliveryInbox from './components/DeliveryInbox.vue'
import KnowledgePanel from './components/KnowledgePanel.vue'
import ProviderSignIn from './components/ProviderSignIn.vue'
import EmployeeSignIn from './components/EmployeeSignIn.vue'
import ManageEmployees from './components/ManageEmployees.vue'
import StaffModuleGrid from './components/StaffModuleGrid.vue'
import StaffReservations from './components/StaffReservations.vue'
import ReconciliationPanel from './components/ReconciliationPanel.vue'
import RestoreRemovedDraft from './components/RestoreRemovedDraft.vue'
import { restoreHandoffPrefix, parseRestoreHandoff } from './document-restore-handoff'
import type { RemovedDraft } from './document-restore-handoff'
import { localDate, localDateTime, money, todayInBuenosAires } from './format'
import { blankPrintedReference, parsePrintedReference, printedDocumentTypes, printedReferenceLabel, printedReferenceResponse } from './document-reference'
import type { PrintedReference, PrintedReferenceMatch } from './document-reference'
import { draftQueueResponse } from './document-draft-queue'
import type { DraftQueueRow } from './document-draft-queue'
import type { Document, Entity, EntityManagement, IntakeOperation, OcrConfig, OcrDraft, Outlet, Payable, Payment, Supplier } from './types'

const authenticated = ref(false)
const revokingSession = ref(false)
const providerSignInBusy = ref(false)
const employeeSignIn = ref(false)
const signInOptions = ref<{ passwordEnabled: boolean; recoveryEnabled: boolean; employeeEnabled: boolean } | null>(null)
function receiveSignInOptions(options: { passwordEnabled: boolean; recoveryEnabled: boolean; employeeEnabled: boolean }) {
  signInOptions.value = options
  if (!options.passwordEnabled) Object.assign(loginForm, { usuario: '', clave: '' })
}
const loading = ref(true)
const busy = ref(false)
const error = ref('')
const username = ref('')
const entities = ref<Entity[]>([])
const workspaceEntry = ref<WorkspaceEntry>(initialWorkspaceEntry(window))
const workspaceDenied = ref(false)
const workspaceRetentionError = ref(false)
const discoveringOutlets = ref(false)
const scopeReady = ref(false)
let workspaceReturn: { query: string; module: 'caja' | 'ventas' } | undefined
function keepWorkspaceForProvider() {
  const target = workspaceEntry.value ?? workspaceQuery(workspaceReturn?.query ?? '')
  if (!target || target === 'invalid') return true
  workspaceRetentionError.value = !carryWorkspaceEntry(window, target)
  return !workspaceRetentionError.value
}

const outlets = ref<Outlet[]>([])
const suppliers = ref<Supplier[]>([])
const supplierOptionsState = ref<'loading' | 'ready' | 'error'>('loading')
const savingSuppliers = reactive(new WeakSet<Supplier>())
const documents = ref<Document[]>([])
const referenceForm = reactive(blankPrintedReference())
const appliedReference = ref<PrintedReference | null>(null)
const referenceMatches = ref<PrintedReferenceMatch[]>([])
const referenceNextID = ref(0)
const referenceLoading = ref(false)
const referenceError = ref('')
let referenceGeneration = 0
const draftQueueActive = ref(false)
const draftQueueRows = ref<DraftQueueRow[]>([])
const draftQueueNextID = ref(0)
const draftQueueLoading = ref(false)
const draftQueueError = ref('')
let draftQueueGeneration = 0
const total = ref<{ cantidad: number; totales: { moneda: string; cantidad: number; total: string }[] }>({ cantidad: 0, totales: [] })
const selectedEntityId = ref<number | null>(null)
const selectedOutletId = ref<number | null>(null)
const selectedDocument = ref<Document | null>(null)
const shownHandoff = ref<AttachmentHandoffDetail | null>(null)
const attachmentHeading = ref<HTMLHeadingElement | null>(null)
let handoffGeneration = 0
const restoreTarget = ref<RemovedDraft>()
const payables = ref<Payable[]>([])
const payments = ref<Payment[]>([])
const treasuryListsState = ref<'loading' | 'ready' | 'error'>('loading')
let treasuryListsGeneration = 0
const selectedPaymentId = ref<number | null>(null)
const activePaymentDetail = ref<Payment | null>(null)
const confirmedReversalLabels = reactive(new Map<number, string>())
const activePayment = computed(() => activePaymentDetail.value && withConfirmedReversal(activePaymentDetail.value))
const openingPayment = ref(false)
const paymentWriteState = reactive(new Map<number, 'pending' | 'detailRequired'>())
const historyPayments = computed(() => payments.value.map(payment =>
  activePayment.value?.id === payment.id ? activePayment.value : withConfirmedReversal(payment)))
const archivedPayable = ref<Payable | null>(null)
const archivedPayment = ref<Payment | null>(null)
let treasuryHistoryGeneration = 0
const showAccountsPayable = ref(false)
const showReconciliation = ref(false)
const paymentReceiptInput = ref<HTMLInputElement | null>(null)
const paymentReceipt = ref<{ paymentId: number; file: File } | null>(null)
const activePaymentReceipt = computed(() => paymentReceipt.value?.paymentId === activePayment.value?.id
  ? paymentReceipt.value : null)
type StaffPanel = 'documents' | 'payables' | 'reconciliation' | 'stock' | 'delivery' | 'reservations' | 'knowledge' | 'chat' | 'suppliers' | 'access'
type StaffView = 'dashboard' | StaffPanel
type StaffModule = {
  id: 'caja' | 'documentos' | 'pagos' | 'conciliacion' | 'ventas' | 'stock' | 'delivery' | 'reservas' | 'empleados' | 'manual' | 'proveedores' | 'accesos'
  label: string
  href?: string
  panel?: StaffPanel
}
const staffView = ref<StaffView>('dashboard')
let staffViewGeneration = 0
const staffDashboard = ref<HTMLElement | null>(null)
const managementPanel = ref<HTMLElement | null>(null)
const staffHeading = ref<HTMLHeadingElement | null>(null)
let returnModule: StaffModule['id'] | undefined
let returnControl: HTMLElement | undefined
const documentHeading = ref<HTMLHeadingElement | null>(null)
const mobileDetail = ref(false)
const showCreate = ref(false)
const showSupplier = ref(false)
const showSupplierManagement = ref(false)
const showManagement = ref(false)
const showKnowledge = ref(false)
const showDelivery = ref(false)
const showStock = ref(false)
const showReservations = ref(false)
const management = ref<EntityManagement | null>(null)
const uploadFile = ref<File | null>(null)
const intakeFile = ref<File | null>(null)
const intakeOperation = ref<IntakeOperation | null>(null)
const ocrDraft = ref<OcrDraft | null>(null)
const disabledOcrConfig: OcrConfig = {
  habilitado: false,
  proveedor: 'Gemini API',
  version_aviso: '',
  aviso: '',
  mensaje: 'OCR no está habilitado, aprobado o configurado. Cargá los datos a mano y después adjuntá el archivo.',
}
const ocrConfig = ref<OcrConfig>(disabledOcrConfig)
const ocrDisclosureAcceptedVersion = ref<string | null>(null)
const createSupplierOnConfirm = ref(false)
let sessionGeneration = 0
let contextGeneration = 0
let listGeneration = 0
let detailGeneration = 0
let paymentDetailGeneration = 0
let busyGeneration = 0
let purchaseCreationGeneration = 0

const { fieldForm: loginElement, fieldId: loginErrorId, fieldError: loginError, fieldAttrs: loginAttrs, clearField: clearLoginError, rejectField: rejectLogin } = useFieldFeedback<'credentials'>()
const loginForm = reactive({ usuario: '', clave: '' })
const supplierForm = reactive({ razon_social: '', cuit: '' })
const newOutletForm = reactive({ nombre: '', activa: true })
const newMembershipForm = reactive({ usuario: '', rol: 'unassigned', activa: true, outlet_ids: [] as number[] })
const documentForm = reactive({
  supplier_id: 0,
  issuer_cuit: '',
  tipo: 'invoice',
  letra: '',
  punto_venta: 1,
  numero: 1,
  fecha_emision: todayInBuenosAires(),
  fecha_vencimiento: '',
  moneda: 'ARS',
  neto: '',
  iva: '',
  total: '',
  descripcion: '',
})

const currentEntity = computed(() => entities.value.find((item) => item.id === selectedEntityId.value) ?? null)
const hasCapability = (name: string) => scopeReady.value && (currentEntity.value?.capacidades?.includes(name) ?? false)
const canManageDrafts = computed(() => hasCapability('manage_draft_documents'))
const canReview = computed(() => hasCapability('review_documents'))
const canDownload = computed(() => hasCapability('download_attachments'))
const canManageSuppliers = computed(() => hasCapability('manage_suppliers'))
const canSellAtSelectedOutlet = computed(() => hasCapability('sell_pos') && hasOutlet.value)
const canReadStock = computed(() => hasCapability('read_pos_stock'))
const canReadDelivery = computed(() => hasCapability('read_delivery_orders'))
const canReviewDocumentProposals = computed(() => hasCapability('mcp_document_proposals'))
const canRenameViaMcp = computed(() => hasCapability('mcp_pos_rename_proposals'))
const canReviewDocViaMcp = computed(() => hasCapability('mcp_document_review_proposals'))
const canCreateReconciliationViaMcp = computed(() => hasCapability('mcp_reconciliation_draft_proposals'))
const canCorrectDocPointViaMcp = computed(() => hasCapability('mcp_document_draft_point_of_sale_proposals'))
const canCorrectDocNumberViaMcp = computed(() => hasCapability('mcp_document_draft_number_proposals'))
const canEditDocViaMcp = computed(() => hasCapability('mcp_document_edit_proposals'))
const canAdjustStockViaMcp = computed(() => hasCapability('mcp_stock_adjustment_proposals'))
const canChangeCatalogViaMcp = computed(() => hasCapability('mcp_pos_catalog_proposals'))
const canChangeOutletDisplayLabelViaMcp = computed(() => hasCapability('mcp_outlet_display_label_proposals'))
const canChangeReservationPolicyViaMcp = computed(() => hasCapability('mcp_reservation_policy_notice_proposals'))
const canAddReservationSlotViaMcp = computed(() => hasCapability('mcp_reservation_slot_add_proposals'))
const canAddReservationTableViaMcp = computed(() => hasCapability('mcp_reservation_table_add_proposals'))
const canConfirmReservationsViaMcp = computed(() => hasCapability('mcp_reservation_confirm_proposals'))
const canCancelReservationsViaMcp = computed(() => hasCapability('mcp_reservation_cancel_proposals'))
const canCreateProductsViaMcp = computed(() => hasCapability('mcp_pos_create_proposals'))
const canSetupStockProductViaMcp = computed(() => hasCapability('mcp_stock_product_setup_proposals'))
const canChangeStockTrackingViaMcp = computed(() => hasCapability('mcp_stock_tracking_proposals'))
const canSetStockMinimumViaMcp = computed(() => hasCapability('mcp_stock_minimum_proposals'))
const canChangeSupplierNameViaMcp = computed(() => hasCapability('mcp_supplier_legal_name_proposals'))
const canManageMcpProposalSessions = computed(() => hasCapability('mcp_proposal_session_management') || canRenameViaMcp.value || canReviewDocViaMcp.value || canCreateReconciliationViaMcp.value || canEditDocViaMcp.value || canCorrectDocNumberViaMcp.value || canCorrectDocPointViaMcp.value || canAdjustStockViaMcp.value || canChangeCatalogViaMcp.value || canConfirmReservationsViaMcp.value || canAddReservationTableViaMcp.value || canAddReservationSlotViaMcp.value || canChangeReservationPolicyViaMcp.value || canChangeOutletDisplayLabelViaMcp.value || canCancelReservationsViaMcp.value || canCreateProductsViaMcp.value || canSetStockMinimumViaMcp.value || canChangeStockTrackingViaMcp.value || canSetupStockProductViaMcp.value || canChangeSupplierNameViaMcp.value)
const canReviewStockReceiptProposals = computed(() => hasCapability('mcp_stock_receipt_proposals'))
const canReviewWikiEditProposals = computed(() => hasCapability('mcp_wiki_edit_proposals'))
const canReviewWikiProposals = computed(() => hasCapability('mcp_wiki_proposals'))
const canConnectMCP = computed(() => hasCapability('mcp_read'))
const canConnectRemote = computed(() => hasCapability('mcp_remote'))
const mcpClient = ref<'claude' | 'codex' | 'antigravity'>('claude')
type RemoteConsent = { client: string; request_id: string; proposals_allowed?: boolean }
const remoteConsent = ref<RemoteConsent>()
const canAuthorizeRemoteProposals = computed(() => remoteConsent.value?.proposals_allowed === true &&
  (canReviewDocumentProposals.value || canReviewStockReceiptProposals.value))
const remoteCanPropose = ref(false)
watch([selectedEntityId, selectedOutletId], () => { remoteCanPropose.value = false })
const remoteConsentError = ref('')
const remoteConsentStale = ref(false)
const consentBusy = ref(false)
const activeOutletName = computed(() => outlets.value.find(item => item.id === selectedOutletId.value)?.nombre ?? '')

watch(() => authenticated.value && entities.value.some(entity => entity.capacidades?.includes('mcp_remote')), async (enabled, _, cleanup) => {
  remoteConsent.value = undefined
  remoteCanPropose.value = false
  remoteConsentStale.value = false
  remoteConsentError.value = ''
  if (!enabled) return
  const controller = new AbortController()
  cleanup(() => controller.abort())
  try {
    const flow = await request<RemoteConsent>('/auth/mcp-remote-consent', { cache: 'no-store', signal: controller.signal })
    if (!controller.signal.aborted && flow) remoteConsent.value = flow
  } catch {
    if (!controller.signal.aborted) remoteConsentError.value = 'No pudimos verificar si hay una conexión pendiente.'
  }
})

function openConnection(client: 'claude' | 'codex' | 'antigravity', event: MouseEvent) {
  mcpClient.value = client
  openStaffPanel('chat', event)
}

async function approveRemote() {
  if (!remoteConsent.value || !canConnectRemote.value || !activeOutletName.value || consentBusy.value || remoteConsentStale.value) return
  consentBusy.value = true
  remoteConsentError.value = ''
  try {
    const result = await request<{ redirect: string }>('/auth/mcp-remote-consent', {
      method: 'POST',
      body: JSON.stringify({
        entity_id: selectedEntityId.value, outlet_id: selectedOutletId.value, request_id: remoteConsent.value.request_id,
        can_propose: remoteCanPropose.value && canAuthorizeRemoteProposals.value,
      }),
    })
    const callback = new URL(result.redirect)
    const allowed = remoteConsent.value?.client === 'Antigravity Desktop'
      ? callback.origin === 'https://antigravity.google' && callback.pathname === '/oauth-callback'
      : callback.protocol === 'http:' && ['127.0.0.1', '[::1]', 'localhost'].includes(callback.hostname) && !!callback.port
        && /^\/callback(?:\/[A-Za-z0-9_-]{12})?$/.test(callback.pathname)
    if (!allowed || callback.username || callback.password || callback.hash) {
      throw new Error('Invalid MCP callback')
    }
    window.location.assign(callback.href)
  } catch (err) {
    if (err instanceof ApiError && err.status === 409) remoteConsentStale.value = true
    remoteConsentError.value = err instanceof ApiError ? err.message : 'No pudimos autorizar la conexión.'
  } finally {
    consentBusy.value = false
  }
}
const canReadBusiness = computed(() => hasCapability('read_business_data'))
const canManageAccess = computed(() => hasCapability('manage_entity_access'))
const canRecordPayments = computed(() => hasCapability('record_supplier_payments'))
const canReversePayments = computed(() => hasCapability('reverse_supplier_payments'))
const canReconcile = computed(() => hasCapability('reconcile_financial_data'))
const showDocumentDetail = computed(() => mobileDetail.value && !!(selectedDocument.value || shownHandoff.value))
const hasOutlet = computed(() => !!selectedOutletId.value && outlets.value.some(item => item.id === selectedOutletId.value))
const canCreatePurchase = computed(() => staffView.value === 'documents' && canManageDrafts.value && hasOutlet.value && supplierOptionsState.value === 'ready')
const hasDocumentSupplier = computed(() => suppliers.value.some(item => item.id === documentForm.supplier_id))
const canWritePayment = computed(() => showAccountsPayable.value && canRecordPayments.value && hasOutlet.value && supplierOptionsState.value === 'ready')
const canUseChat = computed(() => hasOutlet.value && (canConnectMCP.value || canReviewWikiProposals.value ||
  canReviewWikiEditProposals.value || canReviewDocumentProposals.value || canReviewStockReceiptProposals.value || canManageMcpProposalSessions.value))
const viewNames: Record<StaffPanel, string> = {
  documents: 'Comprobantes', payables: 'Cuentas a pagar', reconciliation: 'Conciliación financiera',
  stock: 'Stock del local', delivery: 'Bandeja de delivery', reservations: 'Reservas del local', knowledge: 'Manual del local',
  chat: 'Integraciones', suppliers: 'Proveedores', access: 'Accesos y locales',
}

const pageTitle = computed(() => {
  if (loading.value) return 'Cargando'
  if (pendingSignOut.value) return 'Sesión bloqueada'
  if (workspaceEntry.value === 'invalid' || workspaceDenied.value) return 'Local no disponible'
  if (!authenticated.value) return 'Iniciar sesión'
  return staffView.value === 'dashboard' ? 'Inicio' : viewNames[staffView.value]
})
watch(pageTitle, title => { document.title = `${appName} · ${title}` }, { immediate: true })

function skipNavigation() {
  const target = staffHeading.value ?? staffDashboard.value ?? document.getElementById('contenido')
  target?.focus()
  target?.scrollIntoView?.()
}

const staffModules = computed<readonly StaffModule[]>(() => {
  const entity = currentEntity.value
  const outlet = outlets.value.find(item => item.id === selectedOutletId.value)
  if (!scopeReady.value || discoveringOutlets.value || workspaceDenied.value || !entity) return []
  if (!outlet) return canRecordPayments.value ? [{ id: 'pagos', label: 'Historial de tesorería', panel: 'payables' }] : []
  const modules: StaffModule[] = []
  if (canSellAtSelectedOutlet.value) modules.push({
    id: 'caja', label: 'Caja', href: workspaceHref({ entity: entity.uuid ?? entity.id, outlet: outlet.uuid ?? outlet.id }, true),
  })
  if (canReadBusiness.value) modules.push({ id: 'documentos', label: 'Comprobantes de compras', panel: 'documents' })
  if (canRecordPayments.value) modules.push({ id: 'pagos', label: 'Pagos a proveedores', panel: 'payables' })
  if (canReconcile.value) modules.push({ id: 'conciliacion', label: 'Conciliación financiera', panel: 'reconciliation' })
  if (hasCapability('export_financial_reports')) modules.push({
    id: 'ventas', label: 'Exportar ventas', href: `/exportaciones/ventas/${entity.id}/${outlet.id}`,
  })
  if (canReadStock.value) modules.push({ id: 'stock', label: 'Stock', panel: 'stock' })
  if (canReadDelivery.value) modules.push({ id: 'delivery', label: 'Delivery', panel: 'delivery' })
  if (canManageAccess.value) {
    modules.push({ id: 'reservas', label: 'Reservas', panel: 'reservations' })
    if (hasCapability('manage_organization_employees')) modules.push({ id: 'empleados', label: 'Empleados', panel: 'access' })
  }
  if (canReadBusiness.value) modules.push({ id: 'manual', label: 'Manual del local', panel: 'knowledge' })
  if (canManageSuppliers.value) modules.push({ id: 'proveedores', label: 'Proveedores', panel: 'suppliers' })
  if (canManageAccess.value) modules.push({ id: 'accesos', label: 'Accesos y locales', panel: 'access' })
  return modules
})

function focusStaffHeading() {
  const context = contextGeneration
  const view = staffView.value
  void nextTick(() => {
    if (context === contextGeneration && view === staffView.value) staffHeading.value?.focus()
  })
}
async function selectStaffView(view: StaffView, preserveHandoff = false) {
  if (!preserveHandoff) clearHandoffLocation()
  if (staffView.value === view) return
  suppliers.value = []
  supplierOptionsState.value = 'loading'
  if (staffView.value === 'documents') clearPurchaseCreation()
  if (staffView.value === 'payables') {
    paymentDetailGeneration += 1
    activePaymentDetail.value = null
    openingPayment.value = false
    paymentReceipt.value = null
  }
  const visit = ++staffViewGeneration
  staffView.value = view
  mobileDetail.value = false
  showManagement.value = view === 'access'
  showAccountsPayable.value = view === 'payables'
  showReconciliation.value = view === 'reconciliation'
  showStock.value = view === 'stock'
  showDelivery.value = view === 'delivery'
  showReservations.value = view === 'reservations'
  showKnowledge.value = view === 'knowledge'
  showSupplierManagement.value = view === 'suppliers'
  if (view !== 'dashboard') focusStaffHeading()

  const session = sessionGeneration
  const context = contextGeneration
  const entity = selectedEntityId.value
  const outlet = selectedOutletId.value
  if (!entity) return
  const current = () => visit === staffViewGeneration && contextIsCurrent(session, context, entity) && selectedOutletId.value === outlet
  try {
    if (view === 'access' && canManageAccess.value) await loadManagement(session, context)
    if (view === 'suppliers' && canManageSuppliers.value && hasOutlet.value) await loadStaffSuppliers(entity, current)
    if (view === 'payables' && canRecordPayments.value) {
      treasuryHistoryGeneration += 1
      archivedPayable.value = null
      archivedPayment.value = null
      payables.value = []
      payments.value = []
      treasuryListsState.value = 'loading'
      await Promise.allSettled([
        loadAccountsPayable(session, context),
        hasOutlet.value ? loadStaffSuppliers(entity, current) : undefined,
        selectedPaymentId.value ? loadSelectedPayment(selectedPaymentId.value) : undefined,
      ])
    }
    if (view === 'documents' && hasOutlet.value && canReadBusiness.value) {
      ocrConfig.value = disabledOcrConfig
      await Promise.all([
        loadDocuments(session, context),
        canManageDrafts.value ? loadDocumentSetup(entity, current) : undefined,
      ])
    }
  } catch (value) {
    if (current()) showError(value)
  }
}

async function selectStaffModule(id: string) {
  const module = staffView.value === 'dashboard' ? staffModules.value.find(item => item.id === id) : undefined
  if (!module?.panel) return
  returnModule = module.id
  returnControl = undefined
  const context = contextGeneration
  await selectStaffView(module.panel)
  if (module.id !== 'empleados' || context !== contextGeneration || staffView.value !== 'access' ||
      returnModule !== module.id || document.activeElement !== staffHeading.value) return
  const heading = managementPanel.value?.querySelector<HTMLElement>('[aria-label="Empleados de la organización"] h3')
  if (heading) {
    heading.tabIndex = -1
    heading.focus()
  }
}

function openStaffPanel(view: StaffPanel, event: MouseEvent) {
  returnModule = undefined
  returnControl = event.currentTarget as HTMLElement
  void selectStaffView(view)
}

function focusDashboard(id?: StaffModule['id'], control?: HTMLElement) {
  const context = contextGeneration
  void nextTick(() => {
    if (context !== contextGeneration || staffView.value !== 'dashboard') return
    const tile = id ? staffDashboard.value?.querySelector<HTMLElement>(`[data-module="${id}"]`) : undefined
    if (tile) tile.focus()
    else if (control?.isConnected) control.focus()
    else {
      const heading = staffDashboard.value?.querySelector<HTMLElement>('h1, h2')
      if (heading) heading.tabIndex = -1
      heading?.focus()
    }
  })
}

function returnToDashboard() {
  const module = returnModule
  const control = returnControl
  returnModule = undefined
  returnControl = undefined
  void selectStaffView('dashboard')
  focusDashboard(module, control)
}

function rememberNativeModule(event: MouseEvent) {
  const link = (event.target as Element).closest<HTMLAnchorElement>('a[data-module]')
  if (!link) return
  const module = staffModules.value.find(item => item.id === link.dataset.module)
  const entity = currentEntity.value
  const outlet = outlets.value.find(item => item.id === selectedOutletId.value)
  if (!entity || !outlet || (module?.id !== 'caja' && module?.id !== 'ventas') || module.href !== link.getAttribute('href')) {
    event.preventDefault()
    return
  }
  if (event.defaultPrevented || event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return
  const query = workspaceHref({ entity: entity.uuid ?? entity.id, outlet: outlet.uuid ?? outlet.id }).slice(1)
  window.history.replaceState({ ...window.history.state, staffWorkspaceReturn: { query, module: module.id } }, '')
}

function clearStaffWorkspaceEntry() {
  workspaceReturn = undefined
  if (window.history.state?.staffWorkspaceReturn) {
    const state = { ...window.history.state }
    delete state.staffWorkspaceReturn
    window.history.replaceState(state, '')
  }
  clearWorkspaceEntry(window)
  workspaceEntry.value = undefined
}

function readWorkspaceReturn() {
  const marker = window.history.state?.staffWorkspaceReturn
  workspaceReturn = marker && typeof marker.query === 'string' && (marker.module === 'caja' || marker.module === 'ventas')
    ? { query: marker.query, module: marker.module } : undefined
}

function revalidateRestoredWorkspace(event: PageTransitionEvent) {
  if (!event.persisted) return
  workspaceEntry.value = initialWorkspaceEntry(window)
  readWorkspaceReturn()
  void initialize(true)
}
function showMobileDocument() {
  if (staffView.value !== 'documents' || (!selectedDocument.value && !shownHandoff.value)) return
  mobileDetail.value = true
  if (!shownHandoff.value && window.matchMedia?.('(max-width: 850px)').matches) {
    const context = contextGeneration
    const record = selectedDocument.value
    void nextTick(() => {
      if (context === contextGeneration && staffView.value === 'documents' && mobileDetail.value && selectedDocument.value === record) {
        documentHeading.value?.focus()
      }
    })
  }
}
function returnToDocuments() {
  clearHandoffLocation()
  mobileDetail.value = false
  focusStaffHeading()
}
const canManageSelectedDocument = computed(() => selectedDocument.value?.estado === 'reviewed'
  ? hasCapability('manage_reviewed_documents')
  : canManageDrafts.value)
const attachmentHandoffHref = computed(() => {
  const doc = selectedDocument.value
  const entity = selectedEntityId.value
  const outlet = selectedOutletId.value
  if (!doc || !entity || !outlet || doc.estado !== 'draft' || doc.outlet.id !== outlet || doc.payable_id ||
      (!canManageDrafts.value && !canDownload.value)) return undefined
  return draftAttachmentHandoffHref({ entity, outlet, document: doc.id })
})
const attachmentDocumentID = computed(() => shownHandoff.value?.document_id ?? selectedDocument.value?.id)
const visibleAttachments = computed(() => shownHandoff.value?.adjuntos ?? selectedDocument.value?.adjuntos ?? [])
const canDownloadVisibleAttachment = computed(() => shownHandoff.value?.can_download ?? canDownload.value)
const canUploadVisibleAttachment = computed(() => shownHandoff.value?.can_upload ?? canManageSelectedDocument.value)
const paymentForm = reactive({ supplier_id: 0, moneda: 'ARS', total: '', metodo: 'bank_transfer', referencia: '' })
const allocationAmounts = reactive<Record<number, string>>({})
const eligiblePayables = computed(() => {
  const payment = activePayment.value
  return payment ? payables.value.filter(item => !item.archivada && item.supplier.id === payment.supplier.id &&
    item.moneda === payment.moneda && item.estado !== 'settled') : []
})
const allocatedTotal = computed(() => eligiblePayables.value.reduce((sum, item) => {
  const parsed = Number((allocationAmounts[item.id] || '0').replace(',', '.'))
  return sum + (Number.isFinite(parsed) ? parsed : 0)
}, 0))

function resetForms() {
  Object.assign(supplierForm, { razon_social: '', cuit: '' })
  Object.assign(documentForm, {
    supplier_id: 0,
    issuer_cuit: '',
    tipo: 'invoice',
    letra: '',
    punto_venta: 1,
    numero: 1,
    fecha_emision: todayInBuenosAires(),
    fecha_vencimiento: '',
    moneda: 'ARS',
    neto: '',
    iva: '',
    total: '',
    descripcion: '',
  })
}

function startBusy(): number {
  busyGeneration += 1
  busy.value = true
  return busyGeneration
}

function clearBusy() {
  busyGeneration += 1
  busy.value = false
}

function finishBusy(token: number) {
  if (token === busyGeneration) busy.value = false
}

function clearReferenceSearch(resetForm = true) {
  referenceGeneration += 1
  appliedReference.value = null
  referenceMatches.value = []
  referenceNextID.value = 0
  referenceLoading.value = false
  referenceError.value = ''
  if (resetForm) Object.assign(referenceForm, blankPrintedReference())
}

function clearDraftQueue() {
  draftQueueGeneration += 1
  draftQueueActive.value = false
  draftQueueRows.value = []
  draftQueueNextID.value = 0
  draftQueueLoading.value = false
  draftQueueError.value = ''
}

function clearDocumentState(resetBusy = true) {
  if (resetBusy) clearBusy()
  clearReferenceSearch()
  clearDraftQueue()
  documents.value = []
  total.value = { cantidad: 0, totales: [] }
  selectedDocument.value = null
  shownHandoff.value = null
  showSupplierManagement.value = false
  uploadFile.value = null
  ocrConfig.value = disabledOcrConfig
  detailGeneration += 1
  clearPurchaseCreation()
}

function clearPurchaseCreation() {
  purchaseCreationGeneration += 1
  showCreate.value = false
  showSupplier.value = false
  intakeFile.value = null
  intakeOperation.value = null
  ocrDraft.value = null
  ocrDisclosureAcceptedVersion.value = null
  createSupplierOnConfirm.value = false
  resetForms()
  documentForm.supplier_id = suppliers.value[0]?.id ?? 0
  documentForm.issuer_cuit = suppliers.value[0]?.cuit ?? ''
}

function clearContextState(resetBusy = true) {
  staffView.value = 'dashboard'
  returnModule = undefined
  returnControl = undefined
  discoveringOutlets.value = false
  scopeReady.value = false
  mobileDetail.value = false
  outlets.value = []
  suppliers.value = []
  supplierOptionsState.value = 'loading'
  selectedOutletId.value = null
  showManagement.value = false
  showKnowledge.value = false
  showDelivery.value = false
  showStock.value = false
  showReservations.value = false
  management.value = null
  clearPaymentContext()
  showReconciliation.value = false
  Object.assign(newOutletForm, { nombre: '', activa: true })
  Object.assign(newMembershipForm, { usuario: '', rol: 'unassigned', activa: true, outlet_ids: [] })
  clearDocumentState(resetBusy)
}

function resetUserState(): number {
  sessionGeneration += 1
  contextGeneration += 1
  listGeneration += 1
  authenticated.value = false
  error.value = ''
  username.value = ''
  entities.value = []
  selectedEntityId.value = null
  clearContextState()
  Object.assign(loginForm, { usuario: '', clave: '' })
  clearLoginError()
  return sessionGeneration
}

function sessionIsCurrent(sessionToken: number) {
  return sessionToken === sessionGeneration
}

function contextIsCurrent(sessionToken: number, contextToken: number, entityId: number) {
  return sessionIsCurrent(sessionToken) && contextToken === contextGeneration && selectedEntityId.value === entityId
}

function showError(value: unknown) {
  error.value = value instanceof ApiError ? value.message : 'Ocurrió un error inesperado.'
}

async function initialize(restoring = false) {
  if (pendingSignOut.value) {
    lockOfflinePOS()
    loading.value = false
    return
  }
  const sessionToken = resetUserState()
  loading.value = true
  try {
    // Finish cookie setup even if the logged-out response arrives first.
    const [csrf, me] = await Promise.allSettled([
      request('/auth/csrf'),
      request<{ usuario: string }>('/auth/me', { cache: 'no-store' }),
    ])
    if (!sessionIsCurrent(sessionToken)) return
    if (me.status === 'rejected') throw me.reason
    if (csrf.status === 'rejected') throw csrf.reason
    username.value = me.value.usuario
    await loadEntities(sessionToken)
    if (sessionIsCurrent(sessionToken)) {
      authenticated.value = true
      await syncAttachmentHandoff()
    }
  } catch (value) {
    if (!sessionIsCurrent(sessionToken)) return
    if (value instanceof ApiError && value.status === 401) {
      if (restoring || workspaceReturn) rejectLocalSession()
    } else showError(value)
  } finally {
    if (sessionIsCurrent(sessionToken)) {
      loading.value = false
      if (shownHandoff.value) void nextTick(() => { if (shownHandoff.value) attachmentHeading.value?.focus() })
      else if (workspaceReturn && !workspaceDenied.value) focusDashboard(workspaceReturn.module)
    }
  }
}

async function signIn() {
  if (signInOptions.value?.passwordEnabled !== true || providerSignInBusy.value || busy.value) return
  const credentials = { ...loginForm }
  let accepted = false
  const sessionToken = resetUserState()
  const busyToken = startBusy()
  try {
    const result = await request<{ usuario: string }>('/auth/login', { method: 'POST', body: JSON.stringify(credentials) })
    if (!sessionIsCurrent(sessionToken)) return
    accepted = true
    lockOfflinePOS()
    username.value = result.usuario
    await loadEntities(sessionToken)
    if (sessionIsCurrent(sessionToken)) {
      authenticated.value = true
      await syncAttachmentHandoff()
    }
  } catch (value) {
    if (sessionIsCurrent(sessionToken)) {
      resetUserState()
      if (!accepted && value instanceof ApiError && value.status === 401) rejectLogin('credentials', value.message)
      else showError(value)
    }
  } finally {
    finishBusy(busyToken)
  }
}

function endLocalSession() {
  clearHandoffLocation()
  clearStaffWorkspaceEntry()
  workspaceDenied.value = false
  workspaceRetentionError.value = false
  employeeSignIn.value = false
  providerSignInBusy.value = false
  signInOptions.value = null
  lockOfflinePOS()
  resetUserState()
  loading.value = false
}

function rejectLocalSession() {
  endLocalSession()
  error.value = 'Tu sesión venció. Volvé a ingresar.'
}

watch(pendingSignOut, attempt => {
  if (attempt) endLocalSession()
}, { flush: 'sync' })

async function retrySignOut() {
  const attempt = pendingSignOut.value
  if (!attempt || revokingSession.value) return
  revokingSession.value = true
  try {
    await withSignOutLock(async () => {
      if (!isPendingSignOut(attempt)) return
      await request('/auth/csrf')
      if (!isPendingSignOut(attempt)) return
      try {
        await request('/auth/logout', { method: 'POST' })
      } catch (value) {
        if (!(value instanceof ApiError) || value.status !== 401) return
      }
      completeSignOut(attempt)
    })
  } catch {
    // Retain the pending marker until a protected request confirms closure.
  } finally {
    revokingSession.value = false
  }
}

function signOut() {
  beginSignOut()
  void retrySignOut()
}

async function loadEntities(sessionToken: number) {
  const contextToken = contextGeneration
  const values = await request<Entity[]>('/entities', { cache: 'no-store' })
  if (!sessionIsCurrent(sessionToken) || contextToken !== contextGeneration) return
  entities.value = values
  const target = workspaceEntry.value ?? workspaceQuery(workspaceReturn?.query ?? '')
  if (target) {
    workspaceDenied.value = true
    if (target === 'invalid') return
    const business = values.find(item => matchesWorkspaceReference(item, target.entity))
    if (!business) return
    selectedEntityId.value = business.id
    try {
      if (!await loadContext(sessionToken, false, target.outlet, false) || !sessionIsCurrent(sessionToken)) return
    } catch (value) {
      if (value instanceof ApiError && (value.status === 403 || value.status === 404)) return
      throw value
    }
    workspaceDenied.value = false
    if (workspaceEntry.value) {
      clearWorkspaceEntry(window)
      window.history.replaceState(window.history.state, '', workspaceHref(target))
    }
    return
  }
  workspaceDenied.value = false
  selectedEntityId.value = entities.value[0]?.id ?? null
  if (selectedEntityId.value) await loadContext(sessionToken, false, undefined, false)
}

async function openAllWorkspaces() {
  clearStaffWorkspaceEntry()
  workspaceDenied.value = false
  workspaceRetentionError.value = false
  if (!authenticated.value) return
  const sessionToken = sessionGeneration
  try { await loadEntities(sessionToken) }
  catch (value) { if (sessionIsCurrent(sessionToken)) showError(value) }
}

async function selectWorkspace(entity: number) {
  if (!entities.value.some(item => item.id === entity) || entity === selectedEntityId.value) return
  selectedEntityId.value = entity
  await changeWorkspace()
}

async function selectCurrentOutlet(outlet: number) {
  if (!outlets.value.some(item => item.id === outlet) || outlet === selectedOutletId.value) return
  await changeWorkspace(outlet)
}

async function loadContext(sessionToken = sessionGeneration, resetBusy = true, preferredOutlet?: WorkspaceReference, refreshEntities = true) {
  const contextToken = ++contextGeneration
  clearContextState(resetBusy)
  error.value = ''
  const entityId = selectedEntityId.value
  if (!entityId) return false
  discoveringOutlets.value = true
  const current = () => contextIsCurrent(sessionToken, contextToken, entityId)
  try {
    if (refreshEntities) {
      const values = await request<Entity[]>('/entities', { cache: 'no-store' })
      if (!current()) return false
      entities.value = values
      if (!currentEntity.value) return false
    }
    const nextOutlets = await request<Outlet[]>(`/entities/${entityId}/outlets`, { cache: 'no-store' })
    if (!current()) return false
    const selected = preferredOutlet === undefined ? nextOutlets[0] : nextOutlets.find(outlet => matchesWorkspaceReference(outlet, preferredOutlet))
    outlets.value = nextOutlets
    selectedOutletId.value = selected?.id ?? null
    scopeReady.value = true
    return preferredOutlet === undefined || !!selected
  } finally {
    if (current()) discoveringOutlets.value = false
  }
}

async function loadStaffSuppliers(entity: number, current: () => boolean) {
  supplierOptionsState.value = 'loading'
  try {
    const nextSuppliers = await request<Supplier[]>(`/entities/${entity}/suppliers`)
    if (!current()) return
    suppliers.value = nextSuppliers
    if (showAccountsPayable.value && !activePayment.value && !nextSuppliers.some(item => item.id === paymentForm.supplier_id)) {
      paymentForm.supplier_id = nextSuppliers[0]?.id ?? 0
    }
    supplierOptionsState.value = 'ready'
  } catch (value) {
    if (!current()) return
    supplierOptionsState.value = 'error'
    if (showSupplierManagement.value) showError(value)
  }
}

async function loadDocumentSetup(entity: number, current: () => boolean) {
  const [, config] = await Promise.all([
    loadStaffSuppliers(entity, current),
    request<OcrConfig>('/ocr/config').catch(() => disabledOcrConfig),
  ])
  if (!current()) return
  if (config.version_aviso !== ocrConfig.value.version_aviso) ocrDisclosureAcceptedVersion.value = null
  ocrConfig.value = config
}

async function loadManagement(sessionToken = sessionGeneration, contextToken = contextGeneration) {
  if (!selectedEntityId.value) return
  const entityId = selectedEntityId.value
  try {
    const value = await request<EntityManagement>(`/entities/${entityId}/management`)
    if (contextIsCurrent(sessionToken, contextToken, entityId)) management.value = value
  } catch (value) {
    if (contextIsCurrent(sessionToken, contextToken, entityId)) showError(value)
  }
}

async function saveEntity() {
  if (!selectedEntityId.value || !management.value) return
  const sessionToken = sessionGeneration
  const contextToken = contextGeneration
  const entityId = selectedEntityId.value
  try {
    const value = await request<{ nombre: string; cuit: string }>(`/entities/${entityId}`, {
      method: 'PUT', body: JSON.stringify(management.value.entidad),
    })
    if (!contextIsCurrent(sessionToken, contextToken, entityId)) return
    const entity = entities.value.find((item) => item.id === entityId)
    if (entity) Object.assign(entity, value)
  } catch (value) {
    if (contextIsCurrent(sessionToken, contextToken, entityId)) showError(value)
  }
}

async function createOutlet() {
  if (!selectedEntityId.value) return
  const sessionToken = sessionGeneration
  const contextToken = contextGeneration
  const entityId = selectedEntityId.value
  try {
    await request(`/entities/${entityId}/outlets`, { method: 'POST', body: JSON.stringify(newOutletForm) })
  } catch (value) {
    if (contextIsCurrent(sessionToken, contextToken, entityId)) showError(value)
    return
  }
  if (!contextIsCurrent(sessionToken, contextToken, entityId)) return
  const reloadContextToken = contextGeneration + 1
  try {
    await loadContext(sessionToken, true, selectedOutletId.value ?? undefined)
    if (!contextIsCurrent(sessionToken, reloadContextToken, entityId)) return
    await selectStaffView('access')
  } catch (value) {
    if (contextIsCurrent(sessionToken, reloadContextToken, entityId)) showError(value)
  }
}

async function saveOutlet(outlet: EntityManagement['locales'][number]) {
  if (!selectedEntityId.value) return
  const sessionToken = sessionGeneration
  const contextToken = contextGeneration
  const entityId = selectedEntityId.value
  try {
    await request(`/entities/${entityId}/outlets/${outlet.id}`, {
      method: 'PUT', body: JSON.stringify({ nombre: outlet.nombre, activa: outlet.activa }),
    })
  } catch (value) {
    if (contextIsCurrent(sessionToken, contextToken, entityId)) showError(value)
    return
  }
  if (!contextIsCurrent(sessionToken, contextToken, entityId)) return
  const reloadContextToken = contextGeneration + 1
  try {
    await loadContext(sessionToken)
  } catch (value) {
    if (contextIsCurrent(sessionToken, reloadContextToken, entityId)) showError(value)
  }
}

function applyCurrentOutletLabel(id: number, name: string) {
  if (selectedOutletId.value !== id) return
  const current = outlets.value.find(item => item.id === id)
  if (current) current.nombre = name
}

async function createMembership() {
  if (!selectedEntityId.value) return
  const sessionToken = sessionGeneration
  const contextToken = contextGeneration
  const entityId = selectedEntityId.value
  try {
    await request(`/entities/${entityId}/memberships`, {
      method: 'POST', body: JSON.stringify(newMembershipForm),
    })
    if (!contextIsCurrent(sessionToken, contextToken, entityId)) return
    Object.assign(newMembershipForm, { usuario: '', rol: 'unassigned', activa: true, outlet_ids: [] })
    await loadManagement(sessionToken, contextToken)
  } catch (value) {
    if (contextIsCurrent(sessionToken, contextToken, entityId)) showError(value)
  }
}

async function saveMembership(item: EntityManagement['membresias'][number]) {
  if (!selectedEntityId.value) return
  const sessionToken = sessionGeneration
  const contextToken = contextGeneration
  const entityId = selectedEntityId.value
  try {
    await request(`/entities/${entityId}/memberships/${item.id}`, {
      method: 'PUT', body: JSON.stringify({ rol: item.rol, activa: item.activa, outlet_ids: item.outlet_ids }),
    })
    if (!contextIsCurrent(sessionToken, contextToken, entityId)) return
    await loadManagement(sessionToken, contextToken)
  } catch (value) {
    if (contextIsCurrent(sessionToken, contextToken, entityId)) showError(value)
  }
}

async function saveSupplier(supplier: Supplier) {
  if (!selectedEntityId.value || savingSuppliers.has(supplier)) return
  const sessionToken = sessionGeneration
  const contextToken = contextGeneration
  const entityId = selectedEntityId.value
  const visit = staffViewGeneration
  const current = () => visit === staffViewGeneration && staffView.value === 'suppliers' && contextIsCurrent(sessionToken, contextToken, entityId)
  const submitted = { ...supplier }
  savingSuppliers.add(supplier)
  try {
    const saved = await request<Supplier>(`/entities/${entityId}/suppliers/${submitted.id}`, {
      method: 'PUT', body: JSON.stringify(submitted),
    })
    if (!current()) return
    if (supplier.razon_social === submitted.razon_social) supplier.razon_social = saved.razon_social
    if (supplier.cuit === submitted.cuit) supplier.cuit = saved.cuit
  } catch (value) {
    if (current()) showError(value)
  } finally {
    savingSuppliers.delete(supplier)
  }
}

const historyPageSize = 50

function historyPages<T extends { id: number }>(kind: 'documents' | 'payables' | 'payments', list: { value: T[] }, remember?: (row: T) => void) {
  const page = reactive({ offset: 0, loading: false, more: false })
  function reset(rows: T[]) {
    list.value = rows
    page.offset = rows.length
    page.more = rows.length === historyPageSize
    page.loading = false
  }
  async function loadMore() {
    if (page.loading || !page.more) return
    const entity = selectedEntityId.value
    const outlet = selectedOutletId.value
    const previous = list.value
    const visit = staffViewGeneration
    const generation = kind === 'documents' ? listGeneration : treasuryListsGeneration
    const current = () => list.value === previous && visit === staffViewGeneration &&
      entity === selectedEntityId.value && outlet === selectedOutletId.value &&
      generation === (kind === 'documents' ? listGeneration : treasuryListsGeneration)
    page.loading = true
    try {
      const scope = kind === 'documents' ? `&outlet_id=${outlet}` : ''
      const rows = await request<T[]>(`/entities/${entity}/${kind}?offset=${page.offset}${scope}`)
      if (!current()) return
      const seen = new Set(previous.map(row => row.id))
      if (remember) rows.forEach(remember)
      previous.push(...rows.filter(row => !seen.has(row.id)))
      page.offset += rows.length
      page.more = rows.length === historyPageSize
    } catch (value) {
      if (current()) showError(value)
    } finally {
      if (list.value === previous) page.loading = false
    }
  }
  return { page, reset, loadMore }
}

const documentPages = historyPages('documents', documents)
const payablePages = historyPages('payables', payables)
const paymentPages = historyPages('payments', payments, rememberPaymentReversal)

async function loadDocuments(sessionToken = sessionGeneration, contextToken = contextGeneration) {
  const listToken = ++listGeneration
  clearReferenceSearch(false)
  clearDraftQueue()
  documents.value = []
  total.value = { cantidad: 0, totales: [] }
  selectedDocument.value = null
  const entityId = selectedEntityId.value
  const outletId = selectedOutletId.value
  if (!entityId || !outletId || !hasOutlet.value || !canReadBusiness.value) return
  const query = `?outlet_id=${outletId}`
  const [nextDocuments, nextTotal] = await Promise.all([
    request<Document[]>(`/entities/${entityId}/documents${query}`),
    request<{ cantidad: number; totales: { moneda: string; cantidad: number; total: string }[] }>(`/entities/${entityId}/totals${query}`),
  ])
  if (!contextIsCurrent(sessionToken, contextToken, entityId) || listToken !== listGeneration || outletId !== selectedOutletId.value) return
  documentPages.reset(nextDocuments)
  total.value = nextTotal
}

async function findPrintedReference(secondPage = false) {
  const reference = secondPage ? appliedReference.value : parsePrintedReference(referenceForm)
  const entity = selectedEntityId.value
  const outlet = selectedOutletId.value
  if (!entity || !outlet) return
  if (!reference) {
    referenceError.value = 'Indicá el tipo, la letra (o Sin letra), el punto de venta y el número tal como están impresos.'
    return
  }
  const after = secondPage ? referenceNextID.value : 0
  if (secondPage && (!after || referenceLoading.value)) return

  const run = ++referenceGeneration
  const session = sessionGeneration
  const context = contextGeneration
  const current = () => run === referenceGeneration && contextIsCurrent(session, context, entity) && selectedOutletId.value === outlet
  if (!secondPage) {
    clearDraftQueue()
    clearHandoffLocation()
    detailGeneration += 1
    selectedDocument.value = null
    uploadFile.value = null
    mobileDetail.value = false
    referenceMatches.value = []
    referenceNextID.value = 0
  }
  appliedReference.value = reference
  referenceError.value = ''
  referenceLoading.value = true
  const query = new URLSearchParams({
    outlet_id: String(outlet), document_type: reference.document_type, letter: reference.letter,
    point_of_sale: String(reference.point_of_sale), number: String(reference.number),
  })
  if (after) query.set('after_id', String(after))
  try {
    const result = await request<unknown>(`/entities/${entity}/documents?${query}`, { cache: 'no-store' })
    if (!current()) return
    const page = printedReferenceResponse(result, reference, after)
    referenceMatches.value = [...referenceMatches.value, ...page.matches]
    referenceNextID.value = page.nextID
  } catch {
    if (current()) {
      referenceMatches.value = []
      referenceNextID.value = 0
      referenceError.value = 'No se pudo buscar el comprobante en este local. Verificá tu acceso e intentá de nuevo.'
    }
  } finally {
    if (current()) referenceLoading.value = false
  }
}

async function loadDraftQueue(secondPage = false) {
  const entity = selectedEntityId.value
  const outlet = selectedOutletId.value
  if (!entity || !outlet) return
  const after = secondPage ? draftQueueNextID.value : 0
  if (secondPage && (!draftQueueActive.value || !after || draftQueueLoading.value)) return

  const run = ++draftQueueGeneration
  const session = sessionGeneration
  const context = contextGeneration
  const current = () => run === draftQueueGeneration && contextIsCurrent(session, context, entity) && selectedOutletId.value === outlet
  if (!secondPage) {
    clearReferenceSearch(false)
    clearHandoffLocation()
    detailGeneration += 1
    selectedDocument.value = null
    uploadFile.value = null
    mobileDetail.value = false
    draftQueueRows.value = []
    draftQueueNextID.value = 0
  }
  draftQueueActive.value = true
  draftQueueLoading.value = true
  draftQueueError.value = ''
  const query = new URLSearchParams({ outlet_id: String(outlet), status: 'draft' })
  if (after) query.set('after_id', String(after))
  try {
    const result = await request<unknown>(`/entities/${entity}/documents?${query}`, { cache: 'no-store' })
    if (!current()) return
    const page = draftQueueResponse(result, after)
    draftQueueRows.value = [...draftQueueRows.value, ...page.drafts]
    draftQueueNextID.value = page.nextID
  } catch {
    if (current()) {
      draftQueueRows.value = []
      draftQueueNextID.value = 0
      draftQueueError.value = 'No se pudo cargar la lista de borradores de este local.'
    }
  } finally {
    if (current()) draftQueueLoading.value = false
  }
}

async function exitDraftQueue() {
  const session = sessionGeneration
  const context = contextGeneration
  const entity = selectedEntityId.value
  if (!entity) return
  detailGeneration += 1
  mobileDetail.value = false
  try {
    await loadDocuments(session, context)
  } catch (value) {
    if (contextIsCurrent(session, context, entity)) showError(value)
  }
}

async function changeWorkspace(outlet?: number) {
  clearHandoffLocation()
  clearStaffWorkspaceEntry()
  const sessionToken = sessionGeneration
  const entity = selectedEntityId.value
  const context = contextGeneration + 1
  try {
    const loaded = await loadContext(sessionToken, true, outlet)
    if (!loaded && outlet !== undefined && entity && contextIsCurrent(sessionToken, context, entity)) {
      error.value = 'Este local no está disponible.'
    }
  } catch (value) {
    if (entity && contextIsCurrent(sessionToken, context, entity)) showError(value)
  }
}

function openReferenceDocument(id: number) {
  const reference = appliedReference.value
  if (reference) void openDocument(id, reference)
}

function openDraftQueueDocument(id: number) {
  if (draftQueueActive.value) void openDocument(id, 'draft')
}

async function openDocument(id: number, selection?: PrintedReference | 'draft') {
  clearHandoffLocation()
  if (!selectedEntityId.value || selection && !selectedOutletId.value) return
  const reference = selection === 'draft' ? undefined : selection
  const draftOnly = selection === 'draft'
  const sessionToken = sessionGeneration
  const contextToken = contextGeneration
  const entityId = selectedEntityId.value
  const detailToken = ++detailGeneration
  const outlet = selectedOutletId.value
  const draftRun = draftQueueGeneration
  const current = () => contextIsCurrent(sessionToken, contextToken, entityId) && detailToken === detailGeneration &&
    (!reference || selectedOutletId.value === outlet && appliedReference.value === reference) &&
    (!draftOnly || draftQueueActive.value && draftQueueGeneration === draftRun &&
      selectedOutletId.value === outlet && staffView.value === 'documents')
  selectedDocument.value = null
  error.value = ''
  if (reference) referenceError.value = ''
  if (draftOnly) draftQueueError.value = ''
  try {
    let detail: Document
    if (reference) {
      const query = new URLSearchParams({
        document_type: reference.document_type, letter: reference.letter,
        point_of_sale: String(reference.point_of_sale), number: String(reference.number),
      })
      detail = await request<Document>(`/entities/${entityId}/outlets/${outlet}/documents/${id}/printed-reference-detail?${query}`, {
        cache: 'no-store', referrerPolicy: 'no-referrer',
      })
      if (detail.id !== id || detail.entity_id !== entityId || detail.outlet.id !== outlet ||
        detail.tipo !== reference.document_type || detail.letra !== reference.letter ||
        detail.punto_venta !== reference.point_of_sale || detail.numero !== reference.number) throw new Error('No se encontró el comprobante.')
    } else if (draftOnly) {
      detail = await request<Document>(`/entities/${entityId}/outlets/${outlet}/documents/${id}/draft-queue-detail`, {
        cache: 'no-store', referrerPolicy: 'no-referrer',
      })
      if (detail.id !== id || detail.entity_id !== entityId ||
        detail.outlet.id !== outlet || detail.estado !== 'draft') throw new Error('No se encontró el borrador.')
    } else {
      const record = documents.value.find(item => item.id === id)?.uuid ?? id
      detail = await request<Document>(`/entities/${entityId}/documents/${record}`)
    }
    if (current()) {
      selectedDocument.value = detail
      showMobileDocument()
    }
  } catch (value) {
    if (current()) {
      if (reference) referenceError.value = 'El comprobante ya no coincide en este local. Hacé la búsqueda de nuevo.'
      else if (draftOnly) draftQueueError.value = 'El comprobante ya no está disponible como borrador en este local. Actualizá la lista.'
      else showError(value)
    }
  }
}

const unavailableHandoff = 'No se pudo abrir el borrador desde este enlace. Verificá el local y tus permisos.'
const inboxHandoff = ref(false)
const whatsAppHandoff = ref(false)
const hasHandoffLocation = () => window.location.pathname === '/' &&
  (window.location.hash.startsWith('#inbox/') || window.location.hash.startsWith('#whatsapp/') || window.location.hash.startsWith(draftHandoffPrefix) || window.location.hash.startsWith(restoreHandoffPrefix))
function closeShownHandoff() {
  if (!shownHandoff.value) return
  shownHandoff.value = null
  selectedDocument.value = null
  uploadFile.value = null
  mobileDetail.value = false
  detailGeneration += 1
}

function clearHandoffLocation() {
  inboxHandoff.value = false
  whatsAppHandoff.value = false
  handoffGeneration += 1
  closeShownHandoff()
  restoreTarget.value = undefined
  if (hasHandoffLocation()) window.history.replaceState(window.history.state, '', window.location.pathname + window.location.search)
}

async function readAttachmentHandoff(target: DraftAttachmentHandoff) {
  const detail = await request<AttachmentHandoffDetail>(`/entities/${target.entity}/outlets/${target.outlet}/documents/${target.document}/attachment-handoff`, {
    cache: 'no-store', referrerPolicy: 'no-referrer',
  })
  if (detail.document_id !== target.document || detail.outlet_id !== target.outlet || detail.entity_id !== target.entity ||
      typeof detail.can_upload !== 'boolean' || typeof detail.can_download !== 'boolean' ||
      (!detail.can_upload && !detail.can_download) || !Array.isArray(detail.adjuntos)) throw new Error(unavailableHandoff)
  return detail
}

async function syncAttachmentHandoff() {
  const run = ++handoffGeneration
  if (!authenticated.value || window.location.pathname !== '/') return
  closeShownHandoff()
  restoreTarget.value = undefined
  if (!hasHandoffLocation()) return
  if (window.location.hash.startsWith('#inbox/') || window.location.hash.startsWith('#whatsapp/')) {
    const hash = window.location.hash
    const inbox = hash.startsWith('#inbox/')
    const parts = /^#(?:inbox|whatsapp)\/([1-9]\d*)\/([1-9]\d*)$/.exec(hash)
    const entity = Number(parts?.[1])
    const outlet = Number(parts?.[2])
    const session = sessionGeneration
    let context = contextGeneration
    const current = () => sessionIsCurrent(session) && run === handoffGeneration &&
      context === contextGeneration && window.location.hash === hash
    try {
      if (!Number.isSafeInteger(entity) || !Number.isSafeInteger(outlet)) throw new Error()
      await request(`/entities/${entity}/outlets/${outlet}/${inbox ? 'staff-inbox' : 'reservations/whatsapp'}`, { cache: 'no-store' })
      if (!current()) return
      if (selectedEntityId.value !== entity || selectedOutletId.value !== outlet) {
        selectedEntityId.value = entity
        const loading = loadContext(session, true, outlet)
        context = contextGeneration
        await loading
      }
      if (!current()) return
      if ((inbox ? !canManageDrafts.value && !canRecordPayments.value : !canManageAccess.value) || selectedEntityId.value !== entity || selectedOutletId.value !== outlet) throw new Error()
      inboxHandoff.value = inbox
      whatsAppHandoff.value = !inbox
      await selectStaffView(inbox ? 'documents' : 'reservations', true)
    } catch {
      if (current()) error.value = inbox ? 'No se pudo abrir la bandeja. Verificá el local y tus permisos.' : 'No se pudo abrir WhatsApp. Verificá el local y tus permisos.'
    }
    return
  }
  if (window.location.hash.startsWith(restoreHandoffPrefix)) return syncRestoreHandoff(run)
  const hash = window.location.hash
  const target = window.location.search === '' ? parseDraftAttachmentHandoff(hash) : null
  if (!target) {
    error.value = 'El enlace al borrador no es válido.'
    return
  }
  const session = sessionGeneration
  let context = contextGeneration
  const current = () => handoffGeneration === run && sessionIsCurrent(session) &&
    context === contextGeneration && window.location.hash === hash
  error.value = ''
  try {
    let detail = await readAttachmentHandoff(target)
    if (!current()) return
    if (selectedEntityId.value !== target.entity || selectedOutletId.value !== target.outlet) {
      // Only change the selector after the server verified the requested scope.
      selectedEntityId.value = target.entity
      const loadingContext = loadContext(session, true, target.outlet)
      context = contextGeneration
      await loadingContext
      if (!current()) return
      if (selectedOutletId.value !== target.outlet) throw new Error(unavailableHandoff)
      detail = await readAttachmentHandoff(target)
      if (!current()) return
    }
    clearPurchaseCreation()
    selectStaffView('documents', true)
    detailGeneration += 1
    uploadFile.value = null
    selectedDocument.value = null
    shownHandoff.value = detail
    showMobileDocument()
    void nextTick(() => { if (current()) attachmentHeading.value?.focus() })
  } catch {
    if (current()) error.value = unavailableHandoff
  }
}

function showRestoredDraft(id: number) {
  const session = sessionGeneration
  const context = contextGeneration
  const entity = selectedEntityId.value
  if (!entity) return
  void loadDocuments(session, context).catch((value) => {
    if (contextIsCurrent(session, context, entity)) showError(value)
  })
  void openDocument(id)
}

async function syncRestoreHandoff(run: number) {
  const hash = window.location.hash
  const target = window.location.search === '' ? parseRestoreHandoff(hash) : null
  const unavailable = 'No se pudo abrir el borrador dado de baja. Verificá el local y tus permisos.'
  if (!target) {
    error.value = unavailable
    return
  }
  const session = sessionGeneration
  let context = contextGeneration
  const current = () => run === handoffGeneration && sessionIsCurrent(session) &&
    context === contextGeneration && window.location.hash === hash
  const readTarget = async () => {
    const page = await request<{ items: RemovedDraft[] }>(`/entities/${target.entity}/outlets/${target.outlet}/removed-drafts?draft_id=${target.document}`, {
      cache: 'no-store', referrerPolicy: 'no-referrer',
    })
    if (page.items?.length !== 1 || page.items[0].id !== target.document) throw new Error(unavailable)
    return page.items[0]
  }
  error.value = ''
  try {
    let detail = await readTarget()
    if (!current()) return
    if (selectedEntityId.value !== target.entity || selectedOutletId.value !== target.outlet) {
      selectedEntityId.value = target.entity
      const loadingContext = loadContext(session, true, target.outlet)
      context = contextGeneration
      await loadingContext
      if (!current()) return
      if (selectedOutletId.value !== target.outlet) throw new Error(unavailable)
      detail = await readTarget()
      if (!current()) return
    }
    clearPurchaseCreation()
    selectStaffView('documents', true)
    mobileDetail.value = false
    restoreTarget.value = detail
  } catch {
    if (current()) error.value = unavailable
  }
}

async function checkShownHandoff(target: AttachmentHandoffDetail, capability: 'can_upload' | 'can_download') {
  try {
    const current = await readAttachmentHandoff({ entity: target.entity_id, outlet: target.outlet_id, document: target.document_id })
    if (!current[capability]) throw new Error(unavailableHandoff)
    return shownHandoff.value === target
  } catch {
    if (shownHandoff.value === target) {
      closeShownHandoff()
      error.value = unavailableHandoff
    }
    return false
  }
}

async function createSupplier() {
  if (!canCreatePurchase.value || !showCreate.value || busy.value || !selectedEntityId.value) return
  const sessionToken = sessionGeneration
  const contextToken = contextGeneration
  const entityId = selectedEntityId.value
  const creation = purchaseCreationGeneration
  const current = () => creation === purchaseCreationGeneration && contextIsCurrent(sessionToken, contextToken, entityId)
  const busyToken = startBusy()
  error.value = ''
  try {
    const supplier = await request<Supplier>(`/entities/${entityId}/suppliers`, {
      method: 'POST', body: JSON.stringify(supplierForm),
    })
    if (!current()) return
    suppliers.value.push(supplier)
    suppliers.value.sort((a, b) => a.razon_social.localeCompare(b.razon_social, 'es'))
    documentForm.supplier_id = supplier.id
    documentForm.issuer_cuit = supplier.cuit
    supplierForm.razon_social = ''
    supplierForm.cuit = ''
    showSupplier.value = false
  } catch (value) {
    if (current()) showError(value)
  } finally {
    finishBusy(busyToken)
  }
}

function selectSupplier() {
  const supplier = suppliers.value.find((item) => item.id === documentForm.supplier_id)
  if (supplier) documentForm.issuer_cuit = supplier.cuit
}

async function uploadForOcr() {
  if (!selectedEntityId.value || !selectedOutletId.value || !intakeFile.value) return
  const sessionToken = sessionGeneration
  const contextToken = contextGeneration
  const entityId = selectedEntityId.value
  const outletId = selectedOutletId.value
  const creation = purchaseCreationGeneration
  const current = () => creation === purchaseCreationGeneration && contextIsCurrent(sessionToken, contextToken, entityId)
  const busyToken = startBusy()
  error.value = ''
  try {
    const data = new FormData()
    data.append('archivo', intakeFile.value)
    const operation = await request<IntakeOperation>(`/entities/${entityId}/outlets/${outletId}/intake`, {
      method: 'POST', body: data,
    })
    if (!current()) return
    intakeOperation.value = operation
    ocrDraft.value = null
    ocrDisclosureAcceptedVersion.value = null
    createSupplierOnConfirm.value = false
  } catch (value) {
    if (current()) showError(value)
  } finally {
    finishBusy(busyToken)
  }
}

async function runOcr() {
  if (
    !selectedEntityId.value
    || !intakeOperation.value
    || !ocrConfig.value.version_aviso
    || ocrDisclosureAcceptedVersion.value !== ocrConfig.value.version_aviso
  ) return
  const sessionToken = sessionGeneration
  const contextToken = contextGeneration
  const entityId = selectedEntityId.value
  const operationId = intakeOperation.value.id
  const disclosureVersion = ocrDisclosureAcceptedVersion.value
  const busyToken = startBusy()
  error.value = ''
  ocrDisclosureAcceptedVersion.value = null
  try {
    const result = await request<{ estado: string; borrador: OcrDraft }>(`/entities/${entityId}/intake/${operationId}/ocr`, {
      method: 'POST',
      body: JSON.stringify({ acepta_envio_google: true, version_aviso: disclosureVersion }),
    })
    if (!contextIsCurrent(sessionToken, contextToken, entityId) || intakeOperation.value?.id !== operationId) return
    ocrDraft.value = result.borrador
    documentForm.supplier_id = 0
    documentForm.issuer_cuit = result.borrador.cuit_emisor ?? ''
    documentForm.tipo = result.borrador.tipo ?? 'invoice'
    documentForm.letra = result.borrador.letra
    documentForm.punto_venta = result.borrador.punto_venta ?? 1
    documentForm.numero = result.borrador.numero ?? 1
    documentForm.fecha_emision = result.borrador.fecha_emision ?? todayInBuenosAires()
    documentForm.fecha_vencimiento = result.borrador.fecha_vencimiento ?? ''
    documentForm.moneda = result.borrador.moneda ?? 'ARS'
    documentForm.neto = result.borrador.neto ?? ''
    documentForm.iva = result.borrador.iva ?? ''
    documentForm.total = result.borrador.total ?? ''
    Object.assign(supplierForm, {
      razon_social: result.borrador.razon_social_proveedor ?? '',
      cuit: result.borrador.cuit_emisor ?? '',
    })
    showCreate.value = true
  } catch (value) {
    if (contextIsCurrent(sessionToken, contextToken, entityId)) showError(value)
  } finally {
    finishBusy(busyToken)
  }
}

function useSuggestedSupplier() {
  const match = ocrDraft.value?.proveedor.coincidencia
  if (!match) return
  documentForm.supplier_id = match.id
  documentForm.issuer_cuit = match.cuit
  createSupplierOnConfirm.value = false
}

async function discardIntake() {
  if (!selectedEntityId.value || !intakeOperation.value) return
  const entityId = selectedEntityId.value
  const operationId = intakeOperation.value.id
  const contextToken = contextGeneration
  const creation = purchaseCreationGeneration
  const current = () => creation === purchaseCreationGeneration && contextToken === contextGeneration && entityId === selectedEntityId.value
  try {
    await request(`/entities/${entityId}/intake/${operationId}`, { method: 'DELETE' })
    if (!current()) return
    intakeOperation.value = null
    intakeFile.value = null
    ocrDraft.value = null
    ocrDisclosureAcceptedVersion.value = null
    createSupplierOnConfirm.value = false
    resetForms()
    documentForm.supplier_id = suppliers.value[0]?.id ?? 0
    documentForm.issuer_cuit = suppliers.value[0]?.cuit ?? ''
  } catch (value) {
    if (current()) showError(value)
  }
}

async function toggleCreate() {
  if (busy.value || !canCreatePurchase.value) return
  const creation = purchaseCreationGeneration
  if (showCreate.value && intakeOperation.value) {
    await discardIntake()
    if (creation !== purchaseCreationGeneration || intakeOperation.value) return
  }
  if (!showCreate.value && !hasDocumentSupplier.value) {
    documentForm.supplier_id = suppliers.value[0]?.id ?? 0
    documentForm.issuer_cuit = suppliers.value[0]?.cuit ?? ''
  }
  showCreate.value = !showCreate.value
}

async function confirmOcrDraft() {
  if (!canCreatePurchase.value || !showCreate.value || busy.value || (!createSupplierOnConfirm.value && !hasDocumentSupplier.value) ||
      !selectedEntityId.value || !selectedOutletId.value || !intakeOperation.value || !ocrDraft.value) return
  const sessionToken = sessionGeneration
  const contextToken = contextGeneration
  const entityId = selectedEntityId.value
  const outletId = selectedOutletId.value
  const operationId = intakeOperation.value.id
  const creation = purchaseCreationGeneration
  const visit = staffViewGeneration
  const panelIsCurrent = () => visit === staffViewGeneration && contextIsCurrent(sessionToken, contextToken, entityId)
  const current = () => creation === purchaseCreationGeneration && panelIsCurrent()
  const busyToken = startBusy()
  error.value = ''
  try {
    const created = await request<Document>(`/entities/${entityId}/intake/${operationId}/confirm`, {
      method: 'POST',
      body: JSON.stringify({
        ...documentForm,
        outlet_id: outletId,
        supplier_id: createSupplierOnConfirm.value ? null : documentForm.supplier_id,
        crear_proveedor: createSupplierOnConfirm.value,
        razon_social_proveedor: supplierForm.razon_social,
        fecha_vencimiento: documentForm.fecha_vencimiento || null,
        neto: documentForm.neto || null,
        iva: documentForm.iva || null,
      }),
    })
    if (!current()) return
    intakeOperation.value = null
    intakeFile.value = null
    ocrDraft.value = null
    ocrDisclosureAcceptedVersion.value = null
    createSupplierOnConfirm.value = false
    showCreate.value = false
    showSupplier.value = false
    resetForms()
    await Promise.all([loadDocuments(sessionToken, contextToken), loadDocumentSetup(entityId, panelIsCurrent)])
    if (current()) await openDocument(created.id)
  } catch (value) {
    if (current()) showError(value)
  } finally {
    finishBusy(busyToken)
  }
}

async function createDocument() {
  if (!canCreatePurchase.value || !showCreate.value || busy.value || !hasDocumentSupplier.value || !selectedEntityId.value || !selectedOutletId.value) return
  const sessionToken = sessionGeneration
  const contextToken = contextGeneration
  const entityId = selectedEntityId.value
  const outletId = selectedOutletId.value
  const creation = purchaseCreationGeneration
  const current = () => creation === purchaseCreationGeneration && contextIsCurrent(sessionToken, contextToken, entityId)
  const busyToken = startBusy()
  error.value = ''
  try {
    const created = await request<Document>(`/entities/${entityId}/documents`, {
      method: 'POST',
      body: JSON.stringify({
        ...documentForm,
        outlet_id: outletId,
        fecha_vencimiento: documentForm.fecha_vencimiento || null,
      }),
    })
    if (!current()) return
    showCreate.value = false
    documentForm.numero += 1
    documentForm.neto = ''
    documentForm.iva = ''
    documentForm.total = ''
    documentForm.descripcion = ''
    await loadDocuments(sessionToken, contextToken)
    if (current()) await openDocument(created.id)
  } catch (value) {
    if (current()) showError(value)
  } finally {
    finishBusy(busyToken)
  }
}

async function uploadAttachment() {
  if (!selectedEntityId.value || !attachmentDocumentID.value || !uploadFile.value) return
  const sessionToken = sessionGeneration
  const contextToken = contextGeneration
  const entityId = selectedEntityId.value
  const documentId = attachmentDocumentID.value
  const target = shownHandoff.value
  const busyToken = startBusy()
  error.value = ''
  try {
    if (target && !(await checkShownHandoff(target, 'can_upload'))) return
    if (!contextIsCurrent(sessionToken, contextToken, entityId) || attachmentDocumentID.value !== documentId || !uploadFile.value) return
    const data = new FormData()
    data.append('archivo', uploadFile.value)
    await request(`/entities/${entityId}/documents/${documentId}/attachments`, {
      method: 'POST', body: data,
    })
    if (!contextIsCurrent(sessionToken, contextToken, entityId) || attachmentDocumentID.value !== documentId) return
    uploadFile.value = null
    if (target) await syncAttachmentHandoff()
    else if (draftQueueActive.value) await openDocument(documentId, 'draft')
    else await openDocument(documentId)
  } catch (value) {
    if (contextIsCurrent(sessionToken, contextToken, entityId)) showError(value)
  } finally {
    finishBusy(busyToken)
  }
}

async function reviewDocument() {
  if (!selectedEntityId.value || !selectedDocument.value) return
  const sessionToken = sessionGeneration
  const contextToken = contextGeneration
  const entityId = selectedEntityId.value
  const documentId = selectedDocument.value.id
  const reviewedFromQueue = draftQueueActive.value
  const queueRun = draftQueueGeneration
  const reviewDetail = detailGeneration
  const expectedRevision = selectedDocument.value.revision
  const motivo = window.prompt('Motivo de la revisión:')?.trim()
  if (!motivo) return
  try {
    const reviewed = await request<Document>(
      `/entities/${entityId}/documents/${documentId}/review`,
      { method: 'POST', body: JSON.stringify({ motivo, expected_revision: expectedRevision }) },
    )
    if (!contextIsCurrent(sessionToken, contextToken, entityId)) return
    if (reviewedFromQueue) {
      if (staffView.value === 'documents' && draftQueueActive.value && draftQueueGeneration === queueRun) {
        if (detailGeneration === reviewDetail) await loadDraftQueue()
        else draftQueueRows.value = draftQueueRows.value.filter((draft) => draft.id !== documentId)
      }
      return
    }
    selectedDocument.value = reviewed
    await loadDocuments(sessionToken, contextToken)
    if (contextIsCurrent(sessionToken, contextToken, entityId)) await openDocument(documentId)
  } catch (value) {
    if (contextIsCurrent(sessionToken, contextToken, entityId)) showError(value)
  }
}

async function deleteDocument() {
  if (!selectedEntityId.value || !selectedDocument.value) return
  const sessionToken = sessionGeneration
  const contextToken = contextGeneration
  const entityId = selectedEntityId.value
  const documentId = selectedDocument.value.id
  const expectedRevision = selectedDocument.value.revision
  const motivo = window.prompt('Motivo de la baja:')?.trim()
  if (!motivo) return
  if (!window.confirm('¿Querés dar de baja este comprobante?')) return
  try {
    await request(`/entities/${entityId}/documents/${documentId}`, {
      method: 'DELETE', body: JSON.stringify({ motivo, expected_revision: expectedRevision }),
    })
    if (!contextIsCurrent(sessionToken, contextToken, entityId)) return
    selectedDocument.value = null
    await loadDocuments(sessionToken, contextToken)
  } catch (value) {
    if (contextIsCurrent(sessionToken, contextToken, entityId)) showError(value)
  }
}

async function downloadAttachment(id: number, name: string) {
  if (!selectedEntityId.value || !attachmentDocumentID.value) return
  const sessionToken = sessionGeneration
  const contextToken = contextGeneration
  const entityId = selectedEntityId.value
  const documentId = attachmentDocumentID.value
  const isCurrent = () => contextIsCurrent(sessionToken, contextToken, entityId) && attachmentDocumentID.value === documentId
  try {
    const target = shownHandoff.value
    if (target && !(await checkShownHandoff(target, 'can_download'))) return
    const document = selectedDocument.value
    const record = document?.uuid ?? documentId
    const attachment = document?.adjuntos?.find(item => item.id === id)?.uuid ?? id
    await download(`/entities/${entityId}/documents/${record}/attachments/${attachment}`, name, isCurrent)
  } catch (value) {
    if (isCurrent()) showError(value)
  }
}

function rememberPaymentReversal(payment: Payment) {
  if (payment.estado === 'reversed') confirmedReversalLabels.set(payment.id, payment.estado_nombre)
}

function withConfirmedReversal(payment: Payment): Payment {
  // A confirmed reversal is terminal across payment responses in this workspace.
  const label = confirmedReversalLabels.get(payment.id)
  return label !== undefined && payment.estado !== 'reversed'
    ? { ...payment, estado: 'reversed', estado_nombre: label }
    : payment
}

async function loadAccountsPayable(sessionToken = sessionGeneration, contextToken = contextGeneration) {
  if (!selectedEntityId.value || !canRecordPayments.value) return
  const entityId = selectedEntityId.value
  const visit = staffViewGeneration
  const run = ++treasuryListsGeneration
  const current = () => run === treasuryListsGeneration && visit === staffViewGeneration &&
    contextIsCurrent(sessionToken, contextToken, entityId) && canRecordPayments.value
  if (showAccountsPayable.value) treasuryListsState.value = 'loading'
  try {
    const [nextPayables, nextPayments] = await Promise.all([
      request<Payable[]>(`/entities/${entityId}/payables`),
      request<Payment[]>(`/entities/${entityId}/payments`),
    ])
    if (!current()) return
    payablePages.reset(nextPayables)
    nextPayments.forEach(rememberPaymentReversal)
    paymentPages.reset(nextPayments)
    if (showAccountsPayable.value) treasuryListsState.value = 'ready'
  } catch (value) {
    if (!current()) return
    if (showAccountsPayable.value) {
      payables.value = payables.value.filter(item => item.archivada)
      payments.value = payments.value.filter(payment => payment.archivado)
      treasuryListsState.value = 'error'
    }
    throw value
  }
}

async function postSelectedDocumentToPayable() {
  if (!selectedEntityId.value || !selectedDocument.value) return
  const motivo = window.prompt('Motivo del alta en cuentas a pagar:')?.trim()
  if (!motivo) return
  const entityId = selectedEntityId.value
  const documentId = selectedDocument.value.id
  const sessionToken = sessionGeneration
  const contextToken = contextGeneration
  try {
    await request(`/entities/${entityId}/documents/${documentId}/payable`, {
      method: 'POST', body: JSON.stringify({ motivo }),
    })
    if (!contextIsCurrent(sessionToken, contextToken, entityId) || selectedDocument.value?.id !== documentId) return
    await loadAccountsPayable(sessionToken, contextToken)
    if (contextIsCurrent(sessionToken, contextToken, entityId)) await openDocument(documentId)
  } catch (value) {
    if (contextIsCurrent(sessionToken, contextToken, entityId)) showError(value)
  }
}

async function openTreasuryHistory(collection: 'payables' | 'payments', id: number) {
  const entityId = selectedEntityId.value
  if (!entityId || !canRecordPayments.value) return
  const session = sessionGeneration
  const context = contextGeneration
  const visit = staffViewGeneration
  const run = ++treasuryHistoryGeneration
  const current = () => run === treasuryHistoryGeneration && visit === staffViewGeneration &&
    contextIsCurrent(session, context, entityId) && showAccountsPayable.value && canRecordPayments.value
  archivedPayable.value = null
  archivedPayment.value = null
  try {
    const path = `/entities/${entityId}/${collection}/${id}`
    if (collection === 'payables') {
      const detail = await request<Payable>(path)
      if (!current() || detail.id !== id) return
      if (detail.archivada) archivedPayable.value = detail
      else await loadAccountsPayable(session, context)
    } else {
      const detail = await request<Payment>(path)
      if (!current() || detail.id !== id) return
      rememberPaymentReversal(detail)
      if (detail.archivado) archivedPayment.value = withConfirmedReversal(detail)
      else await loadAccountsPayable(session, context)
    }
  } catch (value) {
    if (current()) showError(value)
  }
}

function paymentWorkspace() {
  const entityId = selectedEntityId.value
  const outletId = selectedOutletId.value
  if (!entityId || !outletId || !showAccountsPayable.value || !hasOutlet.value || !canRecordPayments.value) return null
  const sessionToken = sessionGeneration
  const contextToken = contextGeneration
  const visit = staffViewGeneration
  const contextIsCurrentForPayment = () => contextIsCurrent(sessionToken, contextToken, entityId) &&
    selectedOutletId.value === outletId && canRecordPayments.value && hasOutlet.value
  const panelIsCurrent = () => contextIsCurrentForPayment() && showAccountsPayable.value
  return {
    entityId,
    outletId,
    contextIsCurrent: contextIsCurrentForPayment,
    panelIsCurrent,
    visitIsCurrent: () => panelIsCurrent() && visit === staffViewGeneration,
    refreshHistory: () => panelIsCurrent() ? loadAccountsPayable(sessionToken, contextToken) : undefined,
  }
}

async function createPaymentDraft() {
  const scope = paymentWorkspace()
  if (!scope || !canWritePayment.value || selectedPaymentId.value !== null ||
      !suppliers.value.some(item => item.id === paymentForm.supplier_id)) return
  const { entityId, outletId } = scope
  const paymentDetailToken = ++paymentDetailGeneration
  const current = () => scope.visitIsCurrent() && paymentDetailToken === paymentDetailGeneration
  paymentReceipt.value = null
  try {
    const created = await request<Payment>(`/entities/${entityId}/payments`, {
      method: 'POST',
      body: JSON.stringify({ ...paymentForm, outlet_id: outletId }),
    })
    if (current() && created.outlet.id === outletId && !created.archivado) {
      selectedPaymentId.value = created.id
      activePaymentDetail.value = created
    }
    await scope.refreshHistory()
  } catch (value) {
    if (current()) showError(value)
  }
}

function openPayment(payment: Payment) {
  if (payment.archivado || payment.outlet.id !== selectedOutletId.value) return
  clearPaymentDraft()
  error.value = ''
  return loadSelectedPayment(payment.id)
}

async function loadSelectedPayment(id: number) {
  const scope = paymentWorkspace()
  if (!scope) return
  selectedPaymentId.value = id
  activePaymentDetail.value = null
  openingPayment.value = true
  const paymentDetailToken = ++paymentDetailGeneration
  const current = () => scope.visitIsCurrent() && paymentDetailToken === paymentDetailGeneration
  try {
    const detail = await request<Payment>(`/entities/${scope.entityId}/payments/${id}`)
    if (!current()) return
    if (detail.id !== id || detail.archivado || detail.outlet.id !== scope.outletId) {
      clearPaymentDraft()
      return
    }
    rememberPaymentReversal(detail)
    activePaymentDetail.value = detail
    if (detail.tiene_comprobante) paymentReceipt.value = null
    detail.aplicaciones?.forEach((item) => { allocationAmounts[item.payable_id] = item.importe })
  } catch (value) {
    if (current()) {
      clearPaymentDraft()
      showError(value)
    }
  } finally {
    if (current()) openingPayment.value = false
  }
}

function clearPaymentDraft() {
  paymentDetailGeneration += 1
  openingPayment.value = false
  selectedPaymentId.value = null
  activePaymentDetail.value = null
  paymentReceipt.value = null
  Object.keys(allocationAmounts).forEach((key) => delete allocationAmounts[Number(key)])
  Object.assign(paymentForm, {
    supplier_id: suppliers.value[0]?.id ?? 0, moneda: 'ARS', total: '', metodo: 'bank_transfer', referencia: '',
  })
}

function clearPaymentContext() {
  treasuryHistoryGeneration += 1
  archivedPayable.value = null
  archivedPayment.value = null
  clearPaymentDraft()
  paymentWriteState.clear()
  confirmedReversalLabels.clear()
  payables.value = []
  payments.value = []
  showAccountsPayable.value = false
}

async function postCurrentPayment() {
  const draft = activePayment.value
  if (!canWritePayment.value || treasuryListsState.value !== 'ready' || draft?.estado !== 'draft' ||
      paymentWriteState.get(draft.id) === 'pending') return
  const aplicaciones = eligiblePayables.value
    .filter((item) => allocationAmounts[item.id]?.trim())
    .map((item) => ({ payable_id: item.id, importe: allocationAmounts[item.id] }))
  if (!window.confirm(`¿Querés registrar este pago de ${draft.outlet.nombre}? Una vez registrado solo se corrige con una reversión.`)) return
  await writePayment(draft.id, 'post', JSON.stringify({ idempotency_key: draft.idempotency_key, aplicaciones }))
}

function canReversePayment(payment: Payment) {
  if (!canWritePayment.value || !canReversePayments.value || payment.archivado ||
      payment.estado !== 'posted' || payment.tipo !== 'payment') return false
  const state = paymentWriteState.get(payment.id)
  if (selectedPaymentId.value === payment.id) return activePayment.value === payment && state !== 'pending'
  return treasuryListsState.value === 'ready' && !state
}

async function reverseSupplierPayment(payment: Payment) {
  if (!canReversePayment(payment)) return
  const motivo = window.prompt('Motivo de la reversión:')?.trim()
  if (!motivo) return
  await writePayment(payment.id, 'reverse', JSON.stringify({ motivo }))
}

function selectPaymentReceipt(event: Event) {
  const payment = activePayment.value
  const input = paymentReceiptInput.value
  // A picker from a replaced payment must not supply a file for the new one.
  if (!payment || !input || event.target !== input) return
  const file = input.files?.[0]
  paymentReceipt.value = file ? { paymentId: payment.id, file } : null
}

async function uploadPaymentReceipt(event: Event) {
  const payment = activePayment.value
  const receipt = activePaymentReceipt.value
  if (!canWritePayment.value || !payment || !receipt || payment.tiene_comprobante ||
      paymentWriteState.get(payment.id) === 'pending' || event.target !== paymentReceiptInput.value?.form) return
  const form = new FormData()
  form.append('archivo', receipt.file)
  await writePayment(payment.id, 'receipt', form)
}

async function writePayment(id: number, action: 'post' | 'reverse' | 'receipt', body: string | FormData) {
  const scope = paymentWorkspace()
  const previous = paymentWriteState.get(id)
  if (!scope || previous === 'pending') return
  const paymentDetailToken = paymentDetailGeneration
  const current = () => scope.visitIsCurrent() && paymentDetailToken === paymentDetailGeneration
  paymentWriteState.set(id, 'pending')
  let result: Payment
  try {
    result = await request<Payment>(`/entities/${scope.entityId}/payments/${id}/${action}`, {
      method: 'POST', body,
    })
  } catch (value) {
    if (scope.contextIsCurrent()) {
      if (previous) paymentWriteState.set(id, previous)
      else paymentWriteState.delete(id)
    }
    if (current()) showError(value)
    return
  }
  if (!scope.contextIsCurrent()) return
  const matchesPayment = result?.id === id && result.outlet?.id === scope.outletId
  if (matchesPayment) rememberPaymentReversal(result)
  // A history row can still carry the old state after a write.
  paymentWriteState.set(id, 'detailRequired')
  const refreshDetail = scope.panelIsCurrent() && selectedPaymentId.value === id
  const useResult = action === 'post' && current() && activePayment.value?.id === id &&
    matchesPayment && !result.archivado
  if (useResult) {
    activePaymentDetail.value = result
    if (result.tiene_comprobante) paymentReceipt.value = null
  }
  await Promise.allSettled([
    refreshDetail && !useResult ? loadSelectedPayment(id) : undefined,
    scope.refreshHistory(),
  ])
}

async function downloadPaymentReceipt(payment: Payment) {
  if (payment.archivado || !selectedEntityId.value) return
  const sessionToken = sessionGeneration
  const contextToken = contextGeneration
  const visit = staffViewGeneration
  const entityId = selectedEntityId.value
  const paymentId = payment.id
  const isCurrent = () => visit === staffViewGeneration && contextIsCurrent(sessionToken, contextToken, entityId) &&
    showAccountsPayable.value && canRecordPayments.value
  try {
    await download(
      `/entities/${entityId}/payments/${paymentId}/receipt`,
      `comprobante-pago-${paymentId}`,
      isCurrent,
    )
  } catch (value) {
    if (isCurrent()) showError(value)
  }
}

let stopObservingSession: (() => void) | undefined

onMounted(() => {
  readWorkspaceReturn()
  window.addEventListener('pageshow', revalidateRestoredWorkspace)
  window.addEventListener('hashchange', syncAttachmentHandoff)
  stopObservingSession = observeSessionRejection(() => {
    if (!authenticated.value) return
    const sessionToken = sessionGeneration
    return () => {
      if (!sessionIsCurrent(sessionToken) || !authenticated.value) return
      rejectLocalSession()
    }
  })
  return initialize()
})
onBeforeUnmount(() => {
  window.removeEventListener('pageshow', revalidateRestoredWorkspace)
  window.removeEventListener('hashchange', syncAttachmentHandoff)
  stopObservingSession?.()
})
</script>

<template>
  <div v-if="loading" class="center-page" aria-live="polite">Cargando…</div>

  <main v-else-if="pendingSignOut" class="login-page">
    <section class="login-card">
      <h1>Sesión bloqueada en este dispositivo</h1>
      <p v-if="revokingSession" role="status">Confirmando el cierre con el servidor…</p>
      <p v-else role="alert">No pudimos confirmar el cierre de sesión con el servidor.</p>
      <button type="button" class="primary" :disabled="revokingSession" @click="retrySignOut">Reintentar el cierre</button>
    </section>
  </main>

  <main v-else-if="workspaceEntry === 'invalid'" class="login-page">
    <section class="login-card">
      <h1>Este local no está disponible</h1>
      <p>Revisá el enlace o entrá desde tus negocios.</p>
      <button class="primary" type="button" @click="openAllWorkspaces">Ver mis negocios</button>
    </section>
  </main>

  <main v-else-if="!authenticated" class="login-page">
    <section class="login-card">
      <div class="appearance-toolbar"><ThemeSelect /></div>
      <div class="brand-mark">G</div>
      <p class="eyebrow">GOMAR</p>
      <h1>Registro de compras</h1>
      <p class="muted">{{ signInOptions?.passwordEnabled === false ? 'Ingresá con una de las cuentas habilitadas.' : 'Ingresá con tu cuenta asignada. No hay registro público.' }}</p>
      <ProviderSignIn v-show="!employeeSignIn" :disabled="busy || employeeSignIn" :before-redirect="keepWorkspaceForProvider" @busy="providerSignInBusy = $event" @options="receiveSignInOptions" />
      <p v-if="workspaceRetentionError" class="error" role="alert">No pudimos conservar el local en esta pestaña. Permití el almacenamiento del sitio o entrá desde tus negocios.</p>
      <button v-if="workspaceRetentionError" type="button" class="text-button" @click="openAllWorkspaces">Ver mis negocios</button>
      <EmployeeSignIn v-if="employeeSignIn && signInOptions?.employeeEnabled" @cancel="employeeSignIn = false" @authenticated="initialize" />
      <button v-if="signInOptions?.employeeEnabled && !employeeSignIn" type="button" class="secondary" :disabled="providerSignInBusy || busy" @click="clearLoginError(); employeeSignIn = true">Ingresar como empleado</button>
      <form v-if="signInOptions?.passwordEnabled && !employeeSignIn" ref="loginElement" class="stack" @input="clearLoginError()" @submit.prevent="signIn">
        <label>Usuario<input v-model="loginForm.usuario" v-bind="loginAttrs('credentials')" :disabled="busy" autocomplete="username" required /></label>
        <label>Contraseña<input v-model="loginForm.clave" v-bind="loginAttrs('credentials')" :disabled="busy" type="password" autocomplete="current-password" required /></label>
        <p v-if="loginError" :id="loginErrorId" class="error" role="alert">{{ loginError }}</p>
        <button class="primary" :disabled="busy || providerSignInBusy">{{ busy ? 'Ingresando…' : 'Ingresar' }}</button>
      </form>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <p v-if="signInOptions?.recoveryEnabled"><a href="/admin/login/">Recuperación para administradores</a></p>
    </section>
  </main>

  <div v-else class="app-shell" :class="{ 'staff-dashboard-shell': staffView === 'dashboard' && !workspaceDenied && entities.length }">
    <a class="skip-link" href="#contenido" @click.prevent="skipNavigation">Saltar al contenido principal</a>
    <header class="topbar">
      <div><span class="brand-mark small" aria-hidden="true">{{ appName[0] }}</span><strong>{{ appName }}</strong></div>
      <div class="session"><span>{{ username }}</span><ThemeSelect /><button class="text-button" @click="signOut">Cerrar sesión</button></div>
    </header>

    <main id="contenido" class="workspace" tabindex="-1">
      <section v-if="workspaceDenied" class="card staff-entry" aria-labelledby="unavailable-workspace">
        <h1 id="unavailable-workspace">Este local no está disponible</h1>
        <p>No pudimos abrir el negocio y el local de este enlace con tu cuenta.</p>
        <button class="primary" type="button" @click="openAllWorkspaces">Ver mis negocios</button>
      </section>
      <details v-if="!workspaceDenied && entities.length" class="card staff-entry" :open="staffView !== 'dashboard'">
        <summary>Mis negocios y locales</summary>
        <h2 id="staff-legal-names" class="staff-entry-label">Razones sociales</h2>
        <ul class="staff-entry-list" aria-labelledby="staff-legal-names">
          <li v-for="entity in entities" :key="entity.id">
            <button
              type="button" class="secondary" :aria-current="entity.id === selectedEntityId ? 'true' : undefined"
              @click="selectWorkspace(entity.id)"
            >{{ entity.nombre }}</button>
          </li>
        </ul>
        <h2 v-if="outlets.length" id="staff-outlet-names" class="staff-entry-label">Locales comerciales</h2>
        <ul v-if="outlets.length" class="staff-entry-list" aria-labelledby="staff-outlet-names">
          <li v-for="outlet in outlets" :key="outlet.id">
            <button
              type="button" class="secondary" :aria-current="outlet.id === selectedOutletId ? 'true' : undefined"
              @click="selectCurrentOutlet(outlet.id)"
            >{{ outlet.nombre }}</button>
          </li>
        </ul>
        <p v-else-if="currentEntity && !discoveringOutlets" class="muted">No tenés locales asignados en este negocio.</p>
      </details>
      <section v-if="!workspaceDenied && entities.length" class="context card staff-context" aria-label="Lugar de trabajo">
        <div v-if="staffView === 'dashboard'" class="staff-dashboard-intro">
          <p class="staff-dashboard-kicker">Panel de trabajo</p>
          <h1>Tu local, en orden.</h1>
          <p>Elegí un local para ver los módulos a los que tenés acceso.</p>
        </div>
        <label>Razón social
          <select v-model="selectedEntityId" aria-label="Razón social" @change="changeWorkspace()">
            <option v-for="entity in entities" :key="entity.id" :value="entity.id">{{ entity.nombre }}</option>
          </select>
        </label>
        <label>Local
          <select v-model="selectedOutletId" aria-label="Local" :disabled="!outlets.length" @change="changeWorkspace(selectedOutletId ?? undefined)">
            <option v-if="!outlets.length" :value="null">{{ discoveringOutlets ? 'Cargando locales…' : 'Sin locales asignados' }}</option>
            <option v-else-if="selectedOutletId === null" :value="null" disabled>Elegí un local</option>
            <option v-for="outlet in outlets" :key="outlet.id" :value="outlet.id">{{ outlet.nombre }}</option>
          </select>
        </label>
        <span v-if="currentEntity" class="staff-role">{{ currentEntity.rol_nombre }} · CUIT {{ currentEntity.cuit }}</span>
      </section>

      <p v-if="error" class="error banner" role="alert">{{ error }} <button @click="error = ''">Cerrar</button></p>
      <p v-if="!workspaceDenied && entities.length === 0" class="empty card">No tenés accesos a entidades asignados.</p>

      <template v-if="!workspaceDenied && entities.length">
        <section v-if="remoteConsent" class="card staff-chat" aria-labelledby="mcp-consent-heading">
          <h2 id="mcp-consent-heading">Autorizar {{ remoteConsent.client }}</h2>
          <p v-if="canConnectRemote && activeOutletName">Concedé acceso de lectura a <strong>{{ activeOutletName }}</strong>. La conexión se renueva con el uso y vence después de 90 días sin renovar. Podés revocarla desde Integraciones o elegir otro local arriba.</p>
          <p v-else>Elegí arriba un local al que tengas acceso.</p>
          <label v-if="canConnectRemote && activeOutletName && canAuthorizeRemoteProposals">
            <input v-model="remoteCanPropose" type="checkbox" :disabled="consentBusy" />
            Permitir que el asistente prepare propuestas para este local
          </label>
          <p v-if="canConnectRemote && activeOutletName && remoteCanPropose && canAuthorizeRemoteProposals">
            Revisá y aprobá las propuestas desde Integraciones para aplicarlas.
          </p>
          <button type="button" class="primary" :disabled="consentBusy || remoteConsentStale || !canConnectRemote || !activeOutletName" @click="approveRemote">Autorizar conexión</button>
          <p v-if="remoteConsentError" class="error" role="alert">{{ remoteConsentError }}</p>
        </section>

        <nav v-if="hasOutlet && canConnectRemote" class="staff-integrations" aria-label="Conectar asistentes">
          <button type="button" class="staff-integration" :aria-current="staffView === 'chat' && mcpClient === 'claude' ? 'page' : undefined" @click="openConnection('claude', $event)">
            <img :src="claudeLogo" width="20" height="20" alt=""> Claude
          </button>
          <button type="button" class="staff-integration" :aria-current="staffView === 'chat' && mcpClient === 'codex' ? 'page' : undefined" @click="openConnection('codex', $event)">
            <img :src="codexLogo" width="20" height="20" alt=""> Codex
          </button>
          <button type="button" class="staff-integration" :aria-current="staffView === 'chat' && mcpClient === 'antigravity' ? 'page' : undefined" @click="openConnection('antigravity', $event)">
            <img :src="antigravityLogo" width="20" height="20" alt=""> Antigravity
          </button>
        </nav>
        <nav v-if="canUseChat && !canConnectRemote" class="staff-integrations" aria-label="Integraciones">
          <button type="button" class="staff-integration" :aria-current="staffView === 'chat' ? 'page' : undefined" @click="openStaffPanel('chat', $event)">Integraciones</button>
        </nav>
        <nav v-if="!discoveringOutlets && !hasOutlet && (canManageAccess || canManageSuppliers)" v-show="staffView === 'dashboard'" class="staff-nav" aria-label="Administración">
          <details class="staff-admin">
            <summary>Administración</summary>
            <div class="staff-admin-items">
              <button v-if="canManageAccess" type="button" @click="openStaffPanel('access', $event)">Gestionar accesos</button>
              <button v-if="canManageSuppliers" type="button" @click="openStaffPanel('suppliers', $event)">Gestionar proveedores</button>
            </div>
          </details>
        </nav>
        <p v-if="discoveringOutlets" class="card empty" role="status">Cargando locales…</p>
        <div v-else-if="staffView === 'dashboard'" ref="staffDashboard" tabindex="-1">
          <StaffModuleGrid v-if="hasOutlet" :branch="activeOutletName" :modules="staffModules" @select="selectStaffModule" @click.capture="rememberNativeModule" />
          <section v-else-if="staffModules.length" class="card">
            <button v-for="module in staffModules" :key="module.id" type="button" class="secondary" :data-module="module.id" @click="selectStaffModule(module.id)">{{ module.label }}</button>
          </section>
        </div>
        <template v-else>
          <button type="button" class="secondary staff-home" @click="returnToDashboard">Volver al inicio</button>
          <header class="staff-view-heading" :class="{ 'staff-mobile-detail': showDocumentDetail }">
            <h1 ref="staffHeading" tabindex="-1">{{ viewNames[staffView] }}</h1>
            <button v-if="staffView === 'documents' && canManageDrafts && hasOutlet" class="new-button" :class="showCreate ? 'secondary' : 'primary'" :disabled="busy || !canCreatePurchase" @click="toggleCreate">
              {{ showCreate ? 'Cancelar alta' : 'Nuevo comprobante' }}
            </button>
          </header>
          <template v-if="staffView === 'documents' && canManageDrafts && hasOutlet">
            <p v-if="supplierOptionsState === 'loading'" class="muted" :class="{ 'staff-mobile-detail': showDocumentDetail }" role="status">Cargando proveedores para el alta…</p>
            <p v-else-if="supplierOptionsState === 'error'" class="error" :class="{ 'staff-mobile-detail': showDocumentDetail }" role="alert">No se pudieron cargar los proveedores para el alta. Volvé al inicio y abrí Comprobantes de compras para reintentar.</p>
          </template>
        </template>

        <section v-if="staffView === 'chat' && (canUseChat || canConnectRemote)" class="card staff-chat" aria-label="Accesos y propuestas de chat">
          <McpRemoteConnect v-if="canConnectRemote && activeOutletName" :client="mcpClient" :outlet-name="activeOutletName" />
          <McpConnect
            v-if="canConnectMCP && selectedEntityId && selectedOutletId && outlets.some((item) => item.id === selectedOutletId)"
            :key="`mcp-${selectedEntityId}-${selectedOutletId}`"
            :manage-only="canConnectRemote"
            :entity="selectedEntityId"
            :outlet="selectedOutletId"
            :outlet-name="outlets.find((item) => item.id === selectedOutletId)?.nombre ?? 'este local'"
          />
          <McpWikiProposals
            v-if="canReviewWikiProposals && selectedEntityId && selectedOutletId && outlets.some((item) => item.id === selectedOutletId)"
            :key="`wiki-proposals-${selectedEntityId}-${selectedOutletId}`"
            :entity="selectedEntityId"
            :outlet="selectedOutletId"
            :outlet-name="outlets.find((item) => item.id === selectedOutletId)?.nombre ?? 'este local'"
          />
          <McpWikiEditProposals
            v-if="canReviewWikiEditProposals && selectedEntityId && selectedOutletId && outlets.some((item) => item.id === selectedOutletId)"
            :key="`wiki-edit-proposals-${selectedEntityId}-${selectedOutletId}`"
            :entity="selectedEntityId"
            :outlet="selectedOutletId"
            :outlet-name="outlets.find((item) => item.id === selectedOutletId)?.nombre ?? 'este local'"
          />
          <McpDocumentProposals
            v-if="canReviewDocumentProposals && selectedEntityId && selectedOutletId && outlets.some((item) => item.id === selectedOutletId)"
            :key="`document-proposals-${selectedEntityId}-${selectedOutletId}`"
            :entity="selectedEntityId"
            :outlet="selectedOutletId"
            :outlet-name="outlets.find((item) => item.id === selectedOutletId)?.nombre ?? 'este local'"
          />
          <McpStockReceiptProposals
            v-if="canReviewStockReceiptProposals && selectedEntityId && selectedOutletId && outlets.some((item) => item.id === selectedOutletId)"
            :key="`stock-receipt-proposals-${selectedEntityId}-${selectedOutletId}`"
            :entity="selectedEntityId"
            :outlet="selectedOutletId"
            :outlet-name="outlets.find((item) => item.id === selectedOutletId)?.nombre ?? 'este local'"
          />
          <McpProposalSessions
            v-if="canManageMcpProposalSessions && selectedEntityId && selectedOutletId && outlets.some((item) => item.id === selectedOutletId)"
            :key="`proposal-sessions-${selectedEntityId}-${selectedOutletId}`"
            :can-rename="canRenameViaMcp"
            :can-review-documents="canReviewDocViaMcp"
            :can-create-reconciliation-draft="canCreateReconciliationViaMcp"
            :can-edit-documents="canEditDocViaMcp"
            :can-correct-document-number="canCorrectDocNumberViaMcp"
            :can-correct-document-point-of-sale="canCorrectDocPointViaMcp"
            :can-adjust-stock="canAdjustStockViaMcp"
            :can-change-catalog="canChangeCatalogViaMcp"
            :can-confirm-reservations="canConfirmReservationsViaMcp"
            :can-add-reservation-table="canAddReservationTableViaMcp"
            :can-add-reservation-slot="canAddReservationSlotViaMcp"
            :can-change-reservation-policy="canChangeReservationPolicyViaMcp"
            :can-change-outlet-display-label="canChangeOutletDisplayLabelViaMcp"
            :can-cancel-reservations="canCancelReservationsViaMcp"
            :can-create-products="canCreateProductsViaMcp"
            :can-set-stock-minimum="canSetStockMinimumViaMcp"
            :can-change-stock-tracking="canChangeStockTrackingViaMcp"
            :can-setup-stock-product="canSetupStockProductViaMcp"
            :can-change-supplier-name="canChangeSupplierNameViaMcp"
            :business-name="currentEntity?.nombre"
            :entity="selectedEntityId"
            :outlet="selectedOutletId"
            :outlet-name="outlets.find((item) => item.id === selectedOutletId)?.nombre ?? 'este local'"
            @outlet-label-applied="applyCurrentOutletLabel"
          />
        </section>
        <StockPanel
          v-if="showStock && selectedEntityId && selectedOutletId && canReadStock"
          :key="`stock-${selectedEntityId}-${selectedOutletId}`"
          :entity="selectedEntityId"
          :outlet="selectedOutletId"
        />
        <DeliveryInbox
          v-if="showDelivery && selectedEntityId && selectedOutletId && canReadDelivery"
          :key="`delivery-${selectedEntityId}-${selectedOutletId}`"
          :entity="selectedEntityId"
          :outlet="selectedOutletId"
        />
        <StaffReservations
          v-if="showReservations && selectedEntityId && selectedOutletId && canManageAccess"
          :key="`reservations-${selectedEntityId}-${selectedOutletId}-${whatsAppHandoff}`"
          :open-whats-app="whatsAppHandoff"
          :entity="selectedEntityId"
          :outlet="selectedOutletId"
          :can-edit="canManageAccess"
        />
        <KnowledgePanel
          v-if="showKnowledge && selectedEntityId && selectedOutletId && canReadBusiness"
          :key="`knowledge-${selectedEntityId}-${selectedOutletId}`"
          :entity="selectedEntityId"
          :outlet="selectedOutletId"
          :can-edit="canManageAccess"
        />
        <section v-if="showManagement && management" ref="managementPanel" class="card management-card">
          <ManageEmployees
            v-if="hasCapability('manage_organization_employees') && selectedEntityId"
            :key="selectedEntityId"
            :organization="selectedEntityId"
            :outlets="management.locales.filter(item => item.autorizado && item.activa)"
          />
          <div class="section-heading"><div><p class="eyebrow">ENTIDAD</p><h2>Accesos y locales</h2></div></div>
          <form class="management-row" @submit.prevent="saveEntity">
            <label>Razón social<input v-model="management.entidad.nombre" required /></label>
            <label>CUIT<input v-model="management.entidad.cuit" maxlength="14" required /></label>
            <button class="secondary">Guardar entidad</button>
          </form>
          <div class="management-section">
            <h3>Locales</h3>
            <p>Al crear un local, tu membresía recibe el permiso inicial.</p>
            <form class="management-row" @submit.prevent="createOutlet">
              <label>Nuevo local<input v-model="newOutletForm.nombre" required /></label>
              <label class="check"><input v-model="newOutletForm.activa" type="checkbox" /> Activo</label>
              <button class="secondary">Crear local</button>
            </form>
            <div v-for="outlet in management.locales" :key="outlet.id" class="management-row compact">
              <label>Nombre<input v-model="outlet.nombre" :disabled="!outlet.autorizado" /></label>
              <label class="check"><input v-model="outlet.activa" type="checkbox" :disabled="!outlet.autorizado" /> Activo</label>
              <button class="secondary" :aria-label="`Guardar local ${outlet.nombre}`" :disabled="!outlet.autorizado" @click="saveOutlet(outlet)">Guardar</button>
              <small v-if="!outlet.autorizado" class="muted">Sin autorización para este local</small>
            </div>
          </div>
          <div class="management-section">
            <h3>Membresías</h3>
            <p class="muted">Ingresá el nombre de usuario exacto de una cuenta existente. Para crear una cuenta de empleado, usá la sección de empleados cuando esté habilitada.</p>
            <form class="membership-card" @submit.prevent="createMembership">
              <label>Usuario<input v-model="newMembershipForm.usuario" autocomplete="off" required /></label>
              <label>Rol<select v-model="newMembershipForm.rol"><option v-for="role in management.roles" :key="role.valor" :value="role.valor">{{ role.nombre }}</option></select></label>
              <label class="check"><input v-model="newMembershipForm.activa" type="checkbox" /> Activa</label>
              <fieldset><legend>Locales autorizados</legend><label v-for="outlet in management.locales.filter((item) => item.autorizado)" :key="outlet.id" class="check"><input v-model="newMembershipForm.outlet_ids" type="checkbox" :value="outlet.id" /> {{ outlet.nombre }}</label></fieldset>
              <button class="secondary">Agregar membresía</button>
            </form>
            <div v-for="item in management.membresias" :key="item.id" class="membership-card">
              <strong>{{ item.usuario }}</strong>
              <label>Rol<select v-model="item.rol" :disabled="!item.editable"><option v-for="role in management.roles" :key="role.valor" :value="role.valor">{{ role.nombre }}</option></select></label>
              <label class="check"><input v-model="item.activa" type="checkbox" :disabled="!item.editable" /> Activa</label>
              <fieldset><legend>Locales autorizados</legend><label v-for="outlet in management.locales.filter((value) => value.autorizado)" :key="outlet.id" class="check"><input v-model="item.outlet_ids" type="checkbox" :value="outlet.id" :disabled="!item.editable" /> {{ outlet.nombre }}</label></fieldset>
              <button class="secondary" :aria-label="`Guardar acceso de ${item.usuario}`" :disabled="!item.editable" @click="saveMembership(item)">Guardar acceso</button>
              <small v-if="item.usuario === username" class="muted">Tu propia membresía no se puede cambiar desde acá.</small>
              <small v-else-if="!item.editable" class="muted">Esta membresía incluye una cuenta de plataforma o locales fuera de tu alcance.</small>
            </div>
          </div>
        </section>

        <StaffInbox
          v-if="staffView === 'documents' && hasOutlet && (canManageDrafts || canRecordPayments)"
          :key="`inbox-${selectedEntityId}-${selectedOutletId}-${inboxHandoff}`"
          :path="`/entities/${selectedEntityId}/outlets/${selectedOutletId}/staff-inbox`"
          :open="inboxHandoff"
        />
        <PurchaseTotals
          v-if="staffView === 'documents' && canReadBusiness && hasOutlet"
          :class="{ 'staff-mobile-detail': showDocumentDetail || showCreate }"
          :entity="selectedEntityId"
          :outlet="selectedOutletId"
          :all-time="total"
        />

        <ReconciliationPanel
          v-if="showReconciliation && canReconcile && selectedEntityId"
          :entity-id="selectedEntityId"
          :outlets="outlets"
          :selected-outlet-id="selectedOutletId"
          @error="showError"
        />

        <section v-if="showAccountsPayable && canRecordPayments" class="card ap-panel">
          <div class="section-heading"><div><p class="eyebrow">TESORERÍA</p><h2>Cuentas a pagar</h2></div><span>Solo facturas registradas de forma explícita</span></div>
          <p v-if="treasuryListsState === 'loading'" class="muted" role="status">Cargando facturas y pagos…</p>
          <p v-else-if="treasuryListsState === 'error'" class="error" role="alert">No se pudieron cargar las facturas y los pagos. Volvé al inicio y abrí {{ hasOutlet ? 'Pagos a proveedores' : 'Historial de tesorería' }} para reintentar.</p>
          <div class="ap-grid">
            <div class="ap-column">
              <h3>Facturas registradas</h3>
              <div v-for="item in payables" :key="item.id" class="ap-row">
                <span><strong>{{ item.supplier.razon_social }}</strong><small>{{ item.referencia }} · {{ item.outlet.nombre }}</small></span>
                <span><strong>{{ money(item.saldo, item.moneda) }}</strong><small v-if="item.fecha_vencimiento">Vence {{ localDate(item.fecha_vencimiento) }}</small><small v-else>Sin vencimiento informado</small></span>
                <span class="status" :class="{ overdue: item.vencida, reviewed: item.estado === 'settled' }">{{ item.vencida ? 'Vencida' : item.estado_nombre }}</span>
                <button
                  v-if="item.archivada" class="text-button" :aria-label="`Ver movimientos · Local cerrado (${item.referencia})`"
                  @click="openTreasuryHistory('payables', item.id)"
                >
                  Ver movimientos · Local cerrado
                </button>
              </div>
              <button v-if="treasuryListsState === 'ready' && payablePages.page.more" class="secondary" type="button" :disabled="payablePages.page.loading" @click="payablePages.loadMore">Más facturas</button>
              <p v-if="treasuryListsState === 'ready' && !payables.length" class="empty">No hay facturas registradas en cuentas a pagar.</p>
            </div>
            <div v-if="hasOutlet" class="ap-column payment-box">
              <h3>Nuevo pago manual</h3>
              <p class="muted">Local del pago: {{ activeOutletName }}</p>
              <p class="muted">Efectivo y transferencia son solo etiquetas. Gomar no ejecuta movimientos bancarios.</p>
              <p v-if="supplierOptionsState === 'loading'" class="muted" role="status">Cargando proveedores para el pago…</p>
              <p v-else-if="supplierOptionsState === 'error'" class="error" role="alert">No se pudieron cargar los proveedores. Volvé al inicio y abrí Pagos a proveedores para reintentar.</p>
              <p v-if="openingPayment" class="muted" role="status">Cargando pago…</p>
              <form v-else-if="canWritePayment && selectedPaymentId === null && suppliers.length" class="stack" @submit.prevent="createPaymentDraft">
                <label>Proveedor<select v-model="paymentForm.supplier_id" required><option v-for="supplier in suppliers" :key="supplier.id" :value="supplier.id">{{ supplier.razon_social }}</option></select></label>
                <label>Moneda<select v-model="paymentForm.moneda"><option value="ARS">ARS</option><option value="USD">USD</option></select></label>
                <label>Total<input v-model="paymentForm.total" inputmode="decimal" placeholder="0,00" required /></label>
                <label>Medio<select v-model="paymentForm.metodo"><option value="cash">Efectivo</option><option value="bank_transfer">Transferencia bancaria</option></select></label>
                <label>Referencia manual<input v-model="paymentForm.referencia" maxlength="200" /></label>
                <button class="primary">Crear borrador</button>
              </form>
              <div v-else-if="activePayment" class="stack">
                <p><strong>Borrador #{{ activePayment.id }}</strong> · {{ money(activePayment.total, activePayment.moneda) }} · {{ activePayment.metodo_nombre }}</p>
                <template v-if="activePayment.estado === 'draft' && canWritePayment && treasuryListsState === 'ready'">
                  <label v-for="item in eligiblePayables" :key="item.id">{{ item.referencia }} · {{ item.outlet.nombre }} · saldo {{ money(item.saldo, item.moneda) }}
                    <input v-model="allocationAmounts[item.id]" inputmode="decimal" placeholder="Importe a aplicar" />
                  </label>
                  <p><strong>Aplicado:</strong> {{ money(allocatedTotal.toFixed(2), activePayment.moneda) }} / {{ money(activePayment.total, activePayment.moneda) }}</p>
                  <button class="primary" :disabled="paymentWriteState.get(activePayment.id) === 'pending'" @click="postCurrentPayment">Registrar pago</button>
                </template>
                <p v-else-if="activePayment.estado === 'posted'" class="ocr-status" role="status">Pago registrado. Para corregirlo, registrá una reversión.</p>
                <p v-else-if="activePayment.estado === 'reversed'" class="ocr-status" role="status">Pago revertido.</p>
                <form v-if="canWritePayment && !activePayment.tiene_comprobante" :key="activePayment.id" class="upload" @submit.prevent="uploadPaymentReceipt">
                  <label class="file-picker">{{ activePaymentReceipt?.file.name ?? 'Adjuntar comprobante privado' }}<input ref="paymentReceiptInput" aria-describedby="payment-receipt-format-help" type="file" accept=".png,.jpg,.jpeg,image/png,image/jpeg" required @change="selectPaymentReceipt" /></label>
                  <button class="secondary" :disabled="!activePaymentReceipt || paymentWriteState.get(activePayment.id) === 'pending'">Adjuntar</button>
                  <small id="payment-receipt-format-help">Un comprobante en PNG o JPEG. Máximo 10 MiB y 40 megapíxeles por imagen.</small>
                </form>
                <button v-else-if="activePayment.tiene_comprobante" class="secondary" @click="downloadPaymentReceipt(activePayment)">Descargar comprobante</button>
              </div>
              <p v-else-if="supplierOptionsState === 'ready'" class="empty">No hay proveedores disponibles para preparar un pago.</p>
              <button v-if="selectedPaymentId !== null" class="text-button" @click="clearPaymentDraft">Preparar otro pago</button>
            </div>
          </div>
          <div class="subsection"><h3>Historial de pagos</h3>
            <div v-for="payment in historyPayments" :key="payment.id" class="ap-row">
              <span><strong>#{{ payment.id }} · {{ payment.supplier.razon_social }}</strong><small>{{ payment.outlet.nombre }} · {{ payment.metodo_nombre }} · {{ payment.referencia || 'Sin referencia' }}</small></span>
              <span><strong>{{ money(payment.total, payment.moneda) }}</strong><small>{{ payment.tipo === 'reversal' ? `Reversión de #${payment.reversion_de}` : payment.estado_nombre }}</small></span>
              <span class="row-actions">
                <button v-if="payment.archivado" class="text-button" :aria-label="`Ver · Local cerrado (pago #${payment.id})`" @click="openTreasuryHistory('payments', payment.id)">Ver · Local cerrado</button>
                <button v-else-if="hasOutlet && payment.outlet.id === selectedOutletId" class="text-button" :aria-label="`Abrir pago #${payment.id} de ${payment.supplier.razon_social}`" @click="openPayment(payment)">Abrir</button>
                <small v-else-if="hasOutlet">Seleccioná {{ payment.outlet.nombre }} para abrir</small>
                <button v-if="hasOutlet && !payment.archivado && payment.tiene_comprobante" class="text-button" :aria-label="`Comprobante del pago #${payment.id} de ${payment.supplier.razon_social}`" @click="downloadPaymentReceipt(payment)">Comprobante</button>
                <button v-if="canReversePayment(payment)" class="danger" :aria-label="`Revertir pago #${payment.id} de ${payment.supplier.razon_social}`" @click="reverseSupplierPayment(payment)">Revertir</button>
              </span>
            </div>
            <button v-if="treasuryListsState === 'ready' && paymentPages.page.more" class="secondary" type="button" :disabled="paymentPages.page.loading" @click="paymentPages.loadMore">Más pagos</button>
            <p v-if="treasuryListsState === 'ready' && !payments.length" class="empty">Todavía no hay pagos.</p>
          </div>
          <section v-if="archivedPayable" class="subsection" aria-label="Movimientos de la factura archivada">
            <h3>{{ archivedPayable.referencia }} · {{ archivedPayable.outlet.nombre }}</h3>
            <p>Solo lectura. Para aplicar un pago, pedí a administración que reactive el local.</p>
            <ul class="gomar-feature-list">
              <li v-for="(movement, index) in archivedPayable.movimientos" :key="index">
                {{ movement.tipo_nombre }} · {{ money(movement.variacion, archivedPayable.moneda) }} · Saldo {{ money(movement.saldo, archivedPayable.moneda) }}
                · {{ localDateTime(movement.fecha) }} · {{ movement.actor }}
              </li>
            </ul>
          </section>
          <section v-if="archivedPayment" class="subsection" aria-label="Detalle del pago archivado">
            <h3>Pago #{{ archivedPayment.id }} · {{ archivedPayment.outlet.nombre }}</h3>
            <p>Solo lectura. Para corregir el pago o abrir un comprobante privado, pedí a administración que reactive los locales cerrados.</p>
            <ul class="gomar-feature-list">
              <li v-for="item in archivedPayment.aplicaciones" :key="item.payable_id">
                {{ item.referencia }} · {{ money(item.importe, archivedPayment.moneda) }}
              </li>
            </ul>
          </section>
        </section>

        <section v-if="showSupplierManagement" class="card supplier-management">
          <div class="section-heading"><div><p class="eyebrow">PROVEEDORES</p><h2>Datos de proveedores</h2></div></div>
          <div v-for="supplier in suppliers" :key="supplier.id" class="management-row compact">
            <label>Razón social<input v-model="supplier.razon_social" /></label>
            <label>CUIT<input v-model="supplier.cuit" maxlength="14" /></label>
            <button class="secondary" :aria-label="`Guardar proveedor ${supplier.razon_social}, CUIT ${supplier.cuit}`" :disabled="savingSuppliers.has(supplier)" @click="saveSupplier(supplier)">Guardar</button>
          </div>
          <p v-if="!suppliers.length" class="empty">No hay proveedores para administrar.</p>
        </section>

        <section v-if="staffView === 'documents' && showCreate" class="card form-card">
          <div class="section-heading"><div><p class="eyebrow">ALTA</p><h2>Nuevo comprobante</h2></div></div>
          <p v-if="!suppliers.length" class="empty">No hay proveedores disponibles. Creá un proveedor para guardar el comprobante.</p>
          <section class="ocr-intake" aria-label="Carga asistida por OCR">
            <div><h3>Cargar PDF o foto</h3><p class="muted">PDF, PNG o JPEG. Máximo 10 MB y 8 páginas. La carga queda privada y no inicia OCR.</p></div>
            <p class="ocr-status">{{ ocrConfig.mensaje }}</p>
            <form v-if="ocrConfig.habilitado && !intakeOperation" class="upload" @submit.prevent="uploadForOcr">
              <label class="file-picker"><span>{{ intakeFile?.name ?? 'Elegir PDF o foto' }}</span><span class="sr-only"> (archivo para OCR)</span>
                <input data-picker="ocr-intake" type="file" accept=".pdf,.png,.jpg,.jpeg" required @change="intakeFile = ($event.target as HTMLInputElement).files?.[0] ?? null" />
              </label>
              <button class="secondary" :disabled="busy || !intakeFile">Preparar carga</button>
            </form>
            <div v-if="intakeOperation && !ocrDraft" class="ocr-consent">
              <p><strong>Antes de continuar:</strong> {{ ocrConfig.aviso }}</p>
              <label class="check"><input v-model="ocrDisclosureAcceptedVersion" type="checkbox" :true-value="ocrConfig.version_aviso" :false-value="null" /> Leí este aviso y acepto enviar este archivo a Google mediante Gemini API para obtener sugerencias editables.</label>
              <div class="form-actions"><button type="button" class="secondary" :disabled="busy" @click="discardIntake">Descartar archivo</button><button type="button" class="primary" :disabled="busy || !ocrConfig.version_aviso || ocrDisclosureAcceptedVersion !== ocrConfig.version_aviso" @click="runOcr">{{ busy ? 'Procesando…' : 'Analizar con Gemini API' }}</button></div>
            </div>
            <div v-if="ocrDraft" class="ocr-draft" aria-live="polite">
              <p><strong>Borrador sin guardar.</strong> Revisá y corregí todos los datos antes de confirmar.</p>
              <ul><li v-for="warning in ocrDraft.advertencias" :key="warning">{{ warning }}</li></ul>
              <p v-if="ocrDraft.cuit_receptor">CUIT receptor sugerido: {{ ocrDraft.cuit_receptor }}</p>
              <div v-if="ocrDraft.proveedor.coincidencia" class="supplier-proposal">
                <span>Coincidencia exacta en esta entidad: {{ ocrDraft.proveedor.coincidencia.razon_social }} · {{ ocrDraft.proveedor.coincidencia.cuit }}</span>
                <button type="button" class="secondary" @click="useSuggestedSupplier">Confirmar proveedor sugerido</button>
              </div>
              <label class="check"><input v-model="createSupplierOnConfirm" type="checkbox" /> {{ ocrDraft.proveedor.coincidencia ? 'Crear otro proveedor con el CUIT emisor corregido al confirmar.' : 'Crear este proveedor al confirmar el comprobante.' }}</label>
            </div>
          </section>
          <form class="form-grid" @submit.prevent="ocrDraft ? confirmOcrDraft() : createDocument()">
            <label class="wide">Proveedor
              <select v-model="documentForm.supplier_id" :required="!createSupplierOnConfirm" @change="selectSupplier">
                <option :value="0" disabled>Seleccioná un proveedor</option>
                <option v-for="supplier in suppliers" :key="supplier.id" :value="supplier.id">{{ supplier.razon_social }} · {{ supplier.cuit }}</option>
              </select>
            </label>
            <button v-if="!ocrDraft" type="button" class="secondary align-end" @click="showSupplier = !showSupplier">Nuevo proveedor</button>
            <template v-if="showSupplier || (ocrDraft && createSupplierOnConfirm)">
              <label>Razón social<input v-model="supplierForm.razon_social" required /></label>
              <label v-if="!ocrDraft">CUIT del proveedor<input v-model="supplierForm.cuit" maxlength="14" required /></label>
              <button v-if="!ocrDraft" type="button" class="secondary align-end" :disabled="busy" @click="createSupplier">Guardar proveedor</button>
            </template>
            <label>CUIT emisor confirmado<input v-model="documentForm.issuer_cuit" maxlength="14" required /></label>
            <label>Tipo<select v-model="documentForm.tipo"><option value="invoice">Factura</option><option value="credit_note">Nota de crédito</option><option value="debit_note">Nota de débito</option></select></label>
            <label>Letra<input v-model="documentForm.letra" maxlength="1" pattern="[A-Za-z]?" /></label>
            <label>Punto de venta<input v-model.number="documentForm.punto_venta" type="number" min="1" required /></label>
            <label>Número<input v-model.number="documentForm.numero" type="number" min="1" required /></label>
            <label>Fecha de emisión<input v-model="documentForm.fecha_emision" type="date" required /></label>
            <label>Fecha de vencimiento<input v-model="documentForm.fecha_vencimiento" type="date" /></label>
            <label>Moneda<select v-model="documentForm.moneda"><option value="ARS">Peso argentino (ARS)</option><option value="USD">Dólar estadounidense (USD)</option></select></label>
            <label>Neto (opcional)<input v-model="documentForm.neto" inputmode="decimal" placeholder="Sin informar" /></label>
            <label>IVA (opcional)<input v-model="documentForm.iva" inputmode="decimal" placeholder="Sin informar" /></label>
            <label>Total<input v-model="documentForm.total" inputmode="decimal" placeholder="0,00" required /></label>
            <label class="full">Descripción<textarea v-model="documentForm.descripcion" rows="3" maxlength="2000" /></label>
            <div class="full form-actions"><button v-if="ocrDraft" type="button" class="secondary" :disabled="busy" @click="discardIntake">Rechazar borrador</button><button class="primary" :disabled="busy || (!hasDocumentSupplier && !createSupplierOnConfirm)">{{ busy ? 'Guardando…' : ocrDraft ? 'Confirmar y guardar' : 'Guardar comprobante' }}</button></div>
          </form>
        </section>

        <div v-if="staffView === 'documents' && !showCreate" class="content-grid" :class="{ 'staff-has-document': showDocumentDetail }">
          <section class="card list-card">
            <div class="section-heading"><div><p class="eyebrow">REGISTRO</p><h2>Comprobantes</h2></div><span>{{ outlets.find((o) => o.id === selectedOutletId)?.nombre }}</span></div>
            <div v-if="selectedOutletId && canReadBusiness" class="draft-queue-control">
              <button v-if="!draftQueueActive" type="button" class="secondary" @click="loadDraftQueue()">Ver borradores</button>
              <template v-else>
                <button type="button" class="secondary" @click="exitDraftQueue">Ver todos</button>
                <button type="button" class="text-button" :disabled="draftQueueLoading" @click="loadDraftQueue()">Actualizar borradores</button>
              </template>
            </div>
            <RestoreRemovedDraft
              v-if="selectedEntityId && selectedOutletId && canManageDrafts && staffView === 'documents'"
              :key="`restore:${selectedEntityId}:${selectedOutletId}:${restoreTarget?.id ?? 0}`" :entity-id="selectedEntityId"
              :outlet-id="selectedOutletId" :target="restoreTarget" @restored="showRestoredDraft"
            />
            <details v-if="selectedOutletId && canReadBusiness" class="document-reference-finder">
              <summary>Buscar por referencia impresa</summary>
              <form class="form-grid" @submit.prevent="findPrintedReference()">
                <label>Tipo de comprobante
                  <select v-model="referenceForm.document_type" required>
                    <option value="" disabled>Seleccioná el tipo</option>
                    <option v-for="(label, type) in printedDocumentTypes" :key="type" :value="type">{{ label }}</option>
                  </select>
                </label>
                <label>Letra impresa
                  <select v-model="referenceForm.letter">
                    <option value="-" disabled>Seleccioná la letra</option>
                    <option value="">Sin letra</option>
                    <option v-for="letter in 'ABCDEFGHIJKLMNOPQRSTUVWXYZ'" :key="letter" :value="letter">{{ letter }}</option>
                  </select>
                </label>
                <label>Punto de venta impreso<input v-model="referenceForm.point_of_sale" inputmode="numeric" pattern="[0-9]{1,5}" maxlength="5" required /></label>
                <label>Número impreso<input v-model="referenceForm.number" inputmode="numeric" pattern="[0-9]{1,8}" maxlength="8" required /></label>
                <div class="full form-actions">
                  <button v-if="appliedReference" type="button" class="secondary" @click="clearReferenceSearch()">Quitar búsqueda</button>
                  <button class="primary" :disabled="referenceLoading">Buscar en este local</button>
                </div>
              </form>
            </details>
            <p v-if="referenceError" class="document-reference-status" role="alert">{{ referenceError }}</p>
            <template v-if="appliedReference">
              <p class="document-reference-status" role="status">
                {{ printedReferenceLabel(appliedReference) }}:
                <template v-if="referenceLoading">Buscando en este local…</template>
                <template v-else-if="referenceMatches.length > 1 || referenceNextID">Hay varias coincidencias. Abrí la que corresponda.</template>
                <template v-else-if="referenceMatches.length === 1">Una coincidencia. Abrí el comprobante para ver el detalle.</template>
                <template v-else-if="!referenceError">No hay coincidencias en este local.</template>
              </p>
              <div v-if="referenceMatches.length" class="document-list">
                <button v-for="match in referenceMatches" :key="match.id" type="button" class="document-row" :class="{ active: selectedDocument?.id === match.id }" @click="openReferenceDocument(match.id)">
                  <span><strong>Comprobante {{ match.id }}</strong><small>{{ localDate(match.issue_date) }}</small></span>
                  <span class="status" :class="match.status">{{ match.status === 'draft' ? 'Pendiente' : 'Revisado' }}</span>
                </button>
              </div>
              <button v-if="referenceNextID" type="button" class="text-button document-reference-status" :disabled="referenceLoading" @click="findPrintedReference(true)">Más coincidencias</button>
            </template>
            <template v-else-if="draftQueueActive">
              <p v-if="draftQueueError" class="document-reference-status" role="alert">{{ draftQueueError }}</p>
              <p class="document-reference-status" role="status">
                <template v-if="draftQueueLoading">Buscando borradores de este local…</template>
                <template v-else-if="draftQueueRows.length">Borradores de este local. Abrí uno para ver el detalle.</template>
                <template v-else-if="!draftQueueError">No hay borradores en este local.</template>
              </p>
              <div v-if="draftQueueRows.length" class="document-list">
                <button v-for="row in draftQueueRows" :key="row.id" type="button" class="document-row" :class="{ active: selectedDocument?.id === row.id }" @click="openDraftQueueDocument(row.id)">
                  <span><strong>{{ row.reference || printedDocumentTypes[row.type] }}</strong><small>Comprobante {{ row.id }} · {{ localDate(row.issue_date) }}</small></span>
                  <span class="status draft">Borrador</span>
                </button>
              </div>
              <button v-if="draftQueueNextID" type="button" class="text-button document-reference-status" :disabled="draftQueueLoading" @click="loadDraftQueue(true)">Más borradores</button>
            </template>
            <div v-else-if="documents.length" class="document-list">
              <button v-for="item in documents" :key="item.id" class="document-row" :class="{ active: attachmentDocumentID === item.id }" @click="openDocument(item.id)">
                <span><strong>{{ item.supplier.razon_social }}</strong><small>{{ item.referencia }}</small></span>
                <span class="row-end"><strong>{{ money(item.total, item.moneda) }}</strong><small>{{ localDate(item.fecha_emision) }}</small></span>
                <span class="status" :class="item.estado">{{ item.estado_nombre }}</span>
              </button>
              <button v-if="documentPages.page.more" class="secondary" type="button" :disabled="documentPages.page.loading" @click="documentPages.loadMore">Más comprobantes</button>
            </div>
            <p v-else class="empty">Todavía no hay comprobantes en este local.</p>
          </section>

          <aside class="card detail-card">
            <template v-if="shownHandoff || selectedDocument">
              <button type="button" class="text-button staff-back" @click="returnToDocuments">Volver a comprobantes</button>
              <div v-if="shownHandoff" class="section-heading">
                <div><p class="eyebrow">BORRADOR</p><h2>Comprobante {{ shownHandoff.document_id }}</h2></div>
                <button type="button" class="secondary" @click="openDocument(shownHandoff.document_id)">Ver detalle completo</button>
              </div>
              <template v-else-if="selectedDocument">
                <div class="section-heading"><div><p class="eyebrow">DETALLE</p><h2 ref="documentHeading" tabindex="-1">{{ selectedDocument.tipo_nombre }}</h2></div><span class="status" :class="selectedDocument.estado">{{ selectedDocument.estado_nombre }}</span></div>
                <dl class="details">
                  <div><dt>Proveedor</dt><dd>{{ selectedDocument.supplier.razon_social }}</dd></div>
                  <div><dt>CUIT</dt><dd>{{ selectedDocument.supplier.cuit }}</dd></div>
                  <div><dt>Referencia</dt><dd>{{ selectedDocument.referencia }}</dd></div>
                  <div><dt>Emisión</dt><dd>{{ localDate(selectedDocument.fecha_emision) }}</dd></div>
                  <div><dt>Neto</dt><dd>{{ money(selectedDocument.neto, selectedDocument.moneda) }}</dd></div>
                  <div><dt>IVA</dt><dd>{{ money(selectedDocument.iva, selectedDocument.moneda) }}</dd></div>
                  <div class="total"><dt>Total {{ selectedDocument.moneda }}</dt><dd>{{ money(selectedDocument.total, selectedDocument.moneda) }}</dd></div>
                </dl>
                <p v-if="selectedDocument.descripcion" class="description">{{ selectedDocument.descripcion }}</p>
              </template>

              <div class="subsection">
                <h3 ref="attachmentHeading" tabindex="-1">Adjuntos privados</h3>
                <p v-if="attachmentHandoffHref && !shownHandoff">
                  <a :href="attachmentHandoffHref">Enlace interno a los adjuntos del borrador</a>
                </p>
                <ul v-if="visibleAttachments.length" class="attachment-list">
                  <li v-for="attachment in visibleAttachments" :key="attachment.id">
                    <span>{{ attachment.nombre }}<small>{{ Math.ceil(attachment.tamano / 1024) }} KB</small></span>
                    <button v-if="canDownloadVisibleAttachment" class="secondary" :aria-label="`Descargar ${attachment.nombre} (adjunto ${attachment.id})`" @click="downloadAttachment(attachment.id, attachment.nombre)">Descargar</button>
                  </li>
                </ul>
                <p v-else class="muted">Sin archivos adjuntos.</p>
                <form v-if="canUploadVisibleAttachment" class="upload" @submit.prevent="uploadAttachment">
                  <label class="file-picker"><span>{{ uploadFile?.name ?? 'Elegir archivo' }}</span><span class="sr-only"> (archivo adjunto)</span>
                    <input data-picker="document-attachment" aria-describedby="attachment-format-help" type="file" accept=".png,.jpg,.jpeg,image/png,image/jpeg" required @change="uploadFile = ($event.target as HTMLInputElement).files?.[0] ?? null" />
                  </label>
                  <button class="secondary" :disabled="busy || !uploadFile">Subir archivo</button>
                  <small id="attachment-format-help">Una imagen PNG o JPEG por carga. Máximo 10 MiB y 40 megapíxeles por imagen.</small>
                </form>
              </div>

              <div v-if="selectedDocument?.auditoria?.length" class="subsection"><h3>Auditoría</h3>
                <ol class="audit-list"><li v-for="(event, index) in selectedDocument.auditoria" :key="index"><strong>{{ event.accion_nombre }}</strong> · {{ event.motivo }}<small>{{ event.actor }} · {{ localDateTime(event.fecha) }}</small></li></ol>
              </div>
              <div v-if="selectedDocument && (canReview || canManageSelectedDocument || canRecordPayments)" class="detail-actions"><button v-if="canReview && selectedDocument.estado !== 'reviewed'" class="secondary" @click="reviewDocument">Marcar revisado</button><button v-if="canRecordPayments && selectedDocument.estado === 'reviewed' && !selectedDocument.payable_id && selectedDocument.tipo === 'invoice'" class="primary" @click="postSelectedDocumentToPayable">Registrar en cuentas a pagar</button><button v-if="canManageSelectedDocument && !selectedDocument.payable_id" class="danger" @click="deleteDocument">Dar de baja</button></div>
            </template>
            <div v-else class="detail-empty"><span>↗</span><p>Elegí un comprobante para ver el detalle y sus adjuntos.</p></div>
          </aside>
        </div>
      </template>
    </main>
  </div>
</template>
