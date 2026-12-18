"""Test persisted, untendered POS table checks through Chrome and packaged MCP."""
import re
from urllib.parse import urlsplit

from playwright.sync_api import expect

from pos_prebill_checks import use_fixture_connection

tool = "gomar_read_pos_table_check"
scope = {"entity_id": 1, "outlet_id": 1}
target = {**scope, "table_number": 7}
handoff = "/pos#entity=1&outlet=1&table=7"


def assert_table_handoff(result, table, total, state):
    base = f"/pos#entity=1&outlet=1&table={table}&check="
    link = result["handoff_url"]
    ref = link.removeprefix(base)
    assert re.fullmatch(r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}", ref), result
    assert result == {"table_number": table, "total_minor": total, "state": state, "fiscal_status": "pending", "handoff_url": base + ref}
    return ref


def short_snapshot(psql):
    return psql("""SELECT (SELECT count(*) FROM gomar.pos_table_checks),
   (SELECT count(*) FROM gomar.pos_table_check_items),
   (SELECT count(*) FROM gomar.pos_table_check_slots),
   (SELECT count(*) FROM gomar.pos_table_check_retirements),
   (SELECT count(*) FROM gomar.pos_sales),
   (SELECT count(*) FROM gomar.stock_movements),
   (SELECT count(*) FROM gomar.ap_payments),
   (SELECT count(*) FROM gomar.reservation_requests);""")


def check_handoff_queue(page, origin, link, psql, expected):
    page.add_init_script("Object.defineProperty(Navigator.prototype, 'onLine', {get: () => !window.qaOffline})")
    page.goto(origin + "/pos")
    page.get_by_role("button", name="Habilitar caja en esta pestaña").click()
    expect(page.get_by_text("Caja habilitada en esta pestaña por hasta 8 horas.")).to_be_visible()
    lease = page.evaluate("sessionStorage.getItem('gomar-pos-active-lease')")
    assert lease
    page.evaluate("window.qaOffline = true; window.dispatchEvent(new Event('offline'))")
    page.context.set_offline(True)
    expect(page.get_by_text("Sin conexión", exact=True)).to_be_visible()
    page.get_by_role("button", name="Agregar QA Pan de campo").click()
    page.get_by_label("Medio de pago").select_option("efectivo")
    page.get_by_role("button", name="Registrar venta", exact=True).click()
    page.get_by_role("button", name="Confirmar y guardar venta").click()
    pending = page.get_by_text("Pendiente de sincronizar", exact=False)
    expect(pending).to_be_visible()

    def queue():
        return page.evaluate("""() => new Promise((resolve, reject) => {
          const open = indexedDB.open('gomar-pos-v1');
          open.onerror = () => reject(open.error);
          open.onsuccess = () => {
            const db = open.result;
            const rows = db.transaction('sales').objectStore('sales').getAll();
            rows.onerror = () => { db.close(); reject(rows.error) };
            rows.onsuccess = () => { db.close(); resolve(rows.result) };
          };
        })""")

    saved = queue()
    assert len(saved) == 1 and saved[0]["status"] == "pending"
    assert short_snapshot(psql) == expected
    writes, table_requests = [], []

    def track(request):
        if request.url.startswith(origin + "/api/") and request.method not in ("GET", "HEAD", "OPTIONS"):
            writes.append(request.url)
        if "/pos/table-checks" in request.url:
            table_requests.append(urlsplit(request.url).query)

    # Observe a deliberate retry at the browser boundary while preserving the
    # queued sale and the shared database fixture for later scenarios.
    sale_url = origin + "/api/v1/entities/1/outlets/1/pos/sales"
    page.route(sale_url, lambda route: route.fulfill(status=503))
    page.on("request", track)
    page.evaluate("link => history.replaceState(null, '', link)", link)
    page.context.set_offline(False)
    page.reload()
    assert page.evaluate("navigator.onLine && !window.qaOffline")
    assert page.evaluate("sessionStorage.getItem('gomar-pos-active-lease')") == lease
    panel = page.get_by_role("region", name="Cuentas guardadas de mesa")
    expect(panel.get_by_label("Número de mesa")).to_have_value("7")
    expect(pending).to_be_visible()
    expect(panel.get_by_role("list", name="Productos de la cuenta guardada")).to_have_count(0)
    assert not writes and not table_requests and queue() == saved
    assert short_snapshot(psql) == expected
    panel.get_by_role("button", name="Consultar mesa").click()
    expect(panel.get_by_role("heading", name="Cuenta guardada: mesa 7")).to_be_visible()
    assert table_requests[0] == "check=" + link.split("&check=", 1)[1], table_requests
    assert not writes and queue() == saved and short_snapshot(psql) == expected
    with page.expect_request(sale_url) as send:
        page.get_by_role("button", name="Sincronizar pendientes").click()
    assert send.value.post_data_json["id_solicitud"] == saved[0]["id"]
    expect(page.get_by_role("alert")).to_have_text("No se pudo sincronizar. Las ventas pendientes quedan guardadas.")
    assert writes == [sale_url] and queue() == saved and short_snapshot(psql) == expected


def check_saved_table(browser, login, origin, psql, issue, connection):
    before = short_snapshot(psql).split("|")
    assert before[:4] == ["0", "0", "0", "0"], before
    unchanged = "|".join(["1", "1", "1", "0", *before[4:]])

    def open_pos(login_name, *, mobile=False, dest="/pos", branch=None):
        page = login(browser, login_name, mobile=mobile, allow_pos_worker=True)
        use_fixture_connection(page)
        page.goto(origin + dest)
        if branch:
            page.get_by_role("combobox", name="Local", exact=True).select_option(branch)
        return page

    def track_table_calls(page):
        accesses = []
        page.on("request", lambda r: accesses.append((r.method, urlsplit(r.url).query))
                if "/pos/table-checks" in r.url and (r.method != "GET" or not r.url.endswith("/tender")) else None)
        return accesses

    keeper = login(browser, "qa-admin")
    reader = login(browser, "qa-reader")
    owner_key, _ = issue(keeper, "table-owner")
    reader_key, _ = issue(reader, "table-reader")
    desktop = open_pos("qa-pos-limited")
    desktop.get_by_role("button", name="Habilitar caja en esta pestaña").click()
    panel = desktop.get_by_role("region", name="Cuentas guardadas de mesa")
    expect(panel.get_by_role("button", name="Guardar cuenta sin cobro")).to_be_disabled()
    desktop.get_by_role("button", name="Agregar QA Pan de campo").click()
    desktop.get_by_label("Medio de pago").select_option("efectivo")
    expect(desktop.get_by_role("button", name="Registrar venta", exact=True)).to_be_enabled()
    panel.get_by_label("Número de mesa").fill("7")
    panel.get_by_role("button", name="Guardar cuenta sin cobro").click()
    expect(panel.get_by_role("heading", name="Cuenta guardada: mesa 7")).to_be_visible()
    expect(panel.get_by_text("1 × QA Pan de campo", exact=False)).to_be_visible()
    expect(panel.get_by_text("comprobante fiscal: pendiente")).to_be_visible()
    expect(desktop.get_by_text("Agregá productos para empezar.")).to_be_visible()
    expect(desktop.get_by_label("Medio de pago")).to_have_value("")
    expect(desktop.get_by_role("button", name="Registrar venta", exact=True)).to_be_disabled()
    expect(panel.get_by_role("button", name="Guardar cuenta sin cobro")).to_be_disabled()
    assert short_snapshot(psql) == unchanged
    original_panel = panel

    with connection(owner_key) as call:
        first = call(tool, target)
        original_ref = assert_table_handoff(first, 7, 750, "untendered")
        call(tool, {**target, "outlet_id": 2}, denied=True)
        call(tool, {**target, "entity_id": 2}, denied=True)
        call(tool, {**target, "table_number": 8}, denied=True)
    with connection(reader_key) as call:
        call(tool, target, denied=True)

    linked = open_pos("qa-pos-limited", mobile=True)
    accesses = track_table_calls(linked)
    linked.goto(origin + first["handoff_url"])
    linked.get_by_role("button", name="Habilitar caja en esta pestaña").click()
    panel = linked.get_by_role("region", name="Cuentas guardadas de mesa")
    expect(panel.get_by_label("Número de mesa")).to_have_value("7")
    assert not accesses
    panel.get_by_role("button", name="Consultar mesa").click()
    expect(panel.get_by_role("heading", name="Cuenta guardada: mesa 7")).to_be_visible()
    expect(panel.get_by_text("1 × QA Pan de campo", exact=False)).to_be_visible()
    expect(panel.get_by_text("comprobante fiscal: pendiente")).to_be_visible()
    pinned_read = ("GET", f"check={original_ref}")
    assert accesses == [pinned_read], accesses

    # A definitive rejection cannot consume this separate local cart.
    linked.get_by_role("button", name="Agregar QA Pan de campo").click()
    linked.get_by_label("Medio de pago").select_option("efectivo")
    panel.get_by_role("button", name="Guardar cuenta sin cobro").click()
    expect(linked.get_by_role("alert")).to_contain_text("Esta mesa ya tiene una cuenta guardada.")
    expect(linked.get_by_text("QA Pan de campo × 1", exact=True)).to_be_visible()
    expect(linked.get_by_label("Medio de pago")).to_have_value("efectivo")
    expect(linked.get_by_role("button", name="Registrar venta", exact=True)).to_be_enabled()
    assert short_snapshot(psql) == unchanged
    linked.get_by_role("button", name="Quitar uno — QA Pan de campo").click()
    panel.get_by_role("button", name="Consultar mesa").click()
    expect(panel.get_by_role("heading", name="Cuenta guardada: mesa 7")).to_be_visible()
    assert accesses == [pinned_read, ("POST", ""), pinned_read], accesses
    panel.get_by_role("button", name="Retirar cuenta sin cobro").click()
    expect(panel.get_by_role("button", name="Confirmar retiro")).to_be_disabled()
    panel.get_by_label("Motivo del retiro").select_option("cancelled")
    panel.get_by_role("button", name="Volver").click()
    expect(panel.get_by_role("button", name="Retirar cuenta sin cobro")).to_be_focused()
    assert accesses == [pinned_read, ("POST", ""), pinned_read], accesses
    panel.get_by_role("button", name="Retirar cuenta sin cobro").click()
    panel.get_by_label("Motivo del retiro").select_option("cancelled")
    retirement_url = origin + "/api/v1/entities/1/outlets/1/pos/table-checks/7/retire"
    retirement = []

    def hold_retirement_reply(route):
        response = route.fetch(max_redirects=0)
        assert response.status == 200 and response.json()["estado"] == "retirada"
        assert route.request.post_data_json == {"id_cuenta": response.json()["id_cuenta"], "motivo": "cancelled"}
        retirement.append((route, response))
        linked.evaluate("window.qaRetirementCommitted = true")

    linked.route(retirement_url, hold_retirement_reply)
    expect(original_panel.get_by_role("button", name="Guardar cuenta sin cobro")).to_be_disabled()
    desktop.get_by_role("button", name="Agregar QA Galleta con limón").click()
    panel.get_by_role("button", name="Confirmar retiro").click()
    linked.wait_for_function("window.qaRetirementCommitted === true")
    assert accesses == [pinned_read, ("POST", ""), pinned_read, ("POST", "")], accesses
    assert short_snapshot(psql) == "|".join(["1", "1", "0", "1", *before[4:]])
    closed = linked.request.get(retirement_url.removesuffix("/retire") + f"?check={original_ref}")
    assert closed.status == 404 and "items" not in closed.json()

    original_panel.get_by_role("button", name="Guardar cuenta sin cobro").click()
    expect(original_panel.get_by_role("heading", name="Cuenta guardada: mesa 7")).to_be_visible()
    expect(original_panel.get_by_text("1 × QA Galleta con limón", exact=False)).to_be_visible()
    after_reuse = "|".join(["2", "2", "1", "1", *before[4:]])
    assert short_snapshot(psql) == after_reuse
    replacement_ref = psql("SELECT check_record_id::text FROM gomar.pos_table_check_slots WHERE outlet_id=1 AND table_number=7")
    assert replacement_ref != original_ref
    linked.evaluate("""hash => new Promise(resolve => {
      window.addEventListener('hashchange', () => resolve(), {once: true});
      location.hash = hash;
    })""", f"entity=1&outlet=1&table=7&check={replacement_ref}")
    consult = panel.get_by_role("button", name="Consultar mesa")
    expect(consult).to_be_disabled()
    assert len(retirement) == 1
    route, response = retirement[0]
    route.fulfill(response=response)
    expect(consult).to_be_enabled()
    expect(panel.get_by_role("heading", name="Cuenta retirada: mesa 7")).to_have_count(0)
    expect(panel.get_by_role("list", name="Productos de la cuenta guardada")).to_have_count(0)
    assert accesses == [pinned_read, ("POST", ""), pinned_read, ("POST", "")], accesses
    consult.click()
    expect(panel.get_by_text("1 × QA Galleta con limón", exact=False)).to_be_visible()
    assert accesses[-1] == ("GET", f"check={replacement_ref}") and len(accesses) == 5, accesses
    linked.context.close()
    # The same issued MCP key stops reading this handoff when the user's
    # current selling role or exact branch grant is removed.
    with connection(owner_key) as call:
        replacement = call(tool, target)
        assert assert_table_handoff(replacement, 7, 550, "untendered") == replacement_ref
        psql("UPDATE gomar.memberships SET role='read_only' WHERE id=1")
        try:
            call(tool, target, denied=True)
        finally:
            psql("UPDATE gomar.memberships SET role='administration' WHERE id=1")
        psql("DELETE FROM gomar.outlet_grants WHERE membership_id=1 AND outlet_id=1")
        try:
            call(tool, target, denied=True)
        finally:
            psql("INSERT INTO gomar.outlet_grants VALUES(1,1)")
        assert call(tool, target) == replacement
    desktop.context.close()

    def open_and_track(dest):
        page = open_pos("qa-pos-limited", mobile=True)
        reads = track_table_calls(page)
        page.goto(origin + dest)
        page.get_by_role("button", name="Habilitar caja en esta pestaña").click()
        panel = page.get_by_role("region", name="Cuentas guardadas de mesa")
        expect(panel.get_by_label("Número de mesa")).to_have_value("7")
        expect(panel.get_by_role("list", name="Productos de la cuenta guardada")).to_have_count(0)
        assert not reads
        assert short_snapshot(psql) == after_reuse
        return page, panel, reads

    stale, panel, reads = open_and_track(first["handoff_url"])
    with stale.expect_response(lambda r: "/pos/table-checks/7?check=" in r.url) as rejected:
        panel.get_by_role("button", name="Consultar mesa").click()
    assert rejected.value.status == 404
    detail = "La cuenta de este enlace ya no está disponible. Volvé a ingresar el número para consultar la cuenta actual."
    assert rejected.value.json() == {"detail": detail}
    expect(panel.get_by_role("alert")).to_have_text(detail)
    expect(panel.get_by_role("list", name="Productos de la cuenta guardada")).to_have_count(0)
    panel.get_by_role("button", name="Consultar mesa").click()
    expect(panel.get_by_role("alert")).to_have_text(detail)
    assert reads == [pinned_read, pinned_read], reads
    panel.get_by_label("Número de mesa").fill("")
    panel.get_by_label("Número de mesa").fill("7")
    panel.get_by_role("button", name="Consultar mesa").click()
    expect(panel.get_by_text("1 × QA Galleta con limón", exact=False)).to_be_visible()
    expect(panel.get_by_text("1 × QA Pan de campo", exact=False)).to_have_count(0)
    assert reads == [pinned_read, pinned_read, ("GET", "")], reads
    stale.context.close()

    for dest, query in ((replacement["handoff_url"], f"check={replacement_ref}"), (handoff, "")):
        page, panel, reads = open_and_track(dest)
        expect(panel.get_by_text("Este enlace solo identifica la mesa.", exact=False)).to_have_count(0 if query else 1)
        panel.get_by_role("button", name="Consultar mesa").click()
        expect(panel.get_by_text("1 × QA Galleta con limón", exact=False)).to_be_visible()
        assert reads == [("GET", query)], reads
        page.context.close()

    wrong = open_pos("qa-pos-limited", dest=replacement["handoff_url"].replace("&outlet=1", "&outlet=2"))
    wrong.get_by_role("button", name="Habilitar caja en esta pestaña").click()
    panel = wrong.get_by_role("region", name="Cuentas guardadas de mesa")
    expect(panel.get_by_label("Número de mesa")).to_have_value("")
    for entity, outlet, detail in ((1, 2, "No se encontró el local."), (2, 3, "No se encontró la entidad.")):
        endpoint = origin + f"/api/v1/entities/{entity}/outlets/{outlet}/pos/table-checks/7?check={replacement_ref}"
        no_access = wrong.request.get(endpoint)
        assert no_access.status == 404 and no_access.json() == {"detail": detail}
    wrong.context.close()

    denied = open_pos("qa-reader", dest=replacement["handoff_url"])
    expect(denied.get_by_role("button", name="Habilitar caja en esta pestaña")).to_be_disabled()
    expect(denied.get_by_role("region", name="Cuentas guardadas de mesa")).to_have_count(0)
    no_access = denied.request.get(origin + f"/api/v1/entities/1/outlets/1/pos/table-checks/7?check={replacement_ref}")
    assert no_access.status == 403 and "QA Galleta con limón" not in no_access.text()
    denied.context.close()
    outsider = browser.new_page()
    use_fixture_connection(outsider)
    outsider.goto(origin + replacement["handoff_url"])
    expect(outsider.get_by_role("link", name="Ingresá al espacio de trabajo")).to_be_visible()
    expect(outsider.get_by_role("region", name="Cuentas guardadas de mesa")).to_have_count(0)
    outsider.close()
    # Synthetic evidence only. Neither client can dispatch or write a CAE.
    fiscal_page = open_pos("qa-pos-limited", dest=replacement["handoff_url"])
    fiscal_page.get_by_role("button", name="Habilitar caja en esta pestaña").click()
    with connection(owner_key) as call:
        for state, label, sql in [
            ("needs_reconciliation", "requiere conciliación", f"""
                INSERT INTO gomar.pos_fiscal_attempts VALUES
                ('{replacement_ref}', 'fixture-only', 99999, 11, 1, '2026-01-01')"""),
            ("issued", "emitido", f"""
                INSERT INTO gomar.pos_fiscal_authorizations VALUES
                ('{replacement_ref}', '11111111111111', '2026-01-11')"""),
        ]:
            psql(sql)
            fiscal_page.get_by_role("button", name="Consultar mesa").click()
            expect(fiscal_page.get_by_text("comprobante fiscal: " + label)).to_be_visible()
            assert call(tool, target) == {**replacement, "fiscal_status": state}
            call(tool, {**target, "outlet_id": 2}, denied=True)
            call(tool, {**target, "entity_id": 2}, denied=True)
            with connection(reader_key) as restricted:
                restricted(tool, target, denied=True)
            assert call(tool, target) == {**replacement, "fiscal_status": state}
    fiscal_page.context.close()
    keeper.context.close()
    reader.context.close()
    assert short_snapshot(psql) == after_reuse
    queued = login(browser, "qa-pos-limited", allow_pos_worker=True)
    try:
        check_handoff_queue(queued, origin, replacement["handoff_url"], psql, after_reuse)
    finally:
        queued.context.close()
    print("PASS: scoped packaged MCP and Chrome table handoff, stale link rejected after table reuse, explicit manual recovery, no writes on open")
