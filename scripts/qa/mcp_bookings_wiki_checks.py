"""A synthetic staff reservation approval and scoped wiki reads, never public intake."""
from pathlib import Path
from datetime import datetime, timedelta
from zoneinfo import ZoneInfo

from playwright.sync_api import expect

zone = ZoneInfo("America/Argentina/Buenos_Aires")
start = (datetime.now(zone) + timedelta(days=1)).replace(hour=21, minute=0, second=0, microsecond=0)
date = start.date().isoformat()
reference = "00000000000000000000000000000001"
foreign = "00000000000000000000000000000002"
wiki_body = "Ejemplo local sin datos de clientes."
confirmation_tool = "gomar_propose_reservation_confirmation"


def booking_seed(sql):
    sql(f"""
BEGIN;
SET search_path=gomar,public;
INSERT INTO reservation_venues VALUES
 (1,'qa-centro','QA Centro','qa-booking-hidden-policy',true),
 (2,'qa-norte','QA Norte','qa-booking-hidden-policy',true);
INSERT INTO reservation_tables VALUES (1,'Mesa 1',4),(2,'Mesa 2',4);
INSERT INTO reservation_slots VALUES
 (1,'{start.astimezone(ZoneInfo("UTC")).strftime("%Y-%m-%dT%H:%M:%SZ")}'),(2,'{start.astimezone(ZoneInfo("UTC")).strftime("%Y-%m-%dT%H:%M:%SZ")}');
INSERT INTO reservation_requests(id,outlet_id,start_at,guest_name,party_size,status,created_at)
 SELECT id::uuid,outlet,start_at,'qa-booking-hidden-synthetic',4,'pending','2026-11-01T00:00:00Z'
 FROM reservation_slots JOIN (VALUES
 (1,'{reference}'),(2,'{foreign}')) AS hints(outlet,id) ON outlet_id=outlet;
INSERT INTO knowledge_articles(legacy_id,id,outlet_id,title,body,search_text,version,created_at,updated_at) VALUES
 (1,gomar.legacy_record_uuid('knowledge_articles',1),1,'QA Apertura','{wiki_body}','qa apertura',1,'2026-11-01T00:00:00Z','2026-11-01T00:00:00Z'),
 (2,gomar.legacy_record_uuid('knowledge_articles',2),2,'QA Apertura Norte','qa-booking-hidden-wiki','qa apertura norte',1,'2026-11-01T00:00:00Z','2026-11-01T00:00:00Z');
INSERT INTO knowledge_article_versions(article_id,version,actor_id,recorded_at)
 SELECT a.id,1,u.id,'2026-11-01T00:00:00Z' FROM users u CROSS JOIN knowledge_articles a
 WHERE u.username='qa-admin' AND a.legacy_id IN (1,2);
COMMIT;
""")


def booking_tools(call, scope, allowed):
    article = {"id": 1, "title": "QA Apertura", "version": 1, "updated_at": "2026-11-01T00:00:00Z"}
    found = call("gomar_search_knowledge", {**scope, "query": "apertura"})
    assert not found["truncated"] and len(found["articles"]) == 1
    reference = found["articles"][0]["uuid"]
    assert len(reference) == 36 and reference[14] == "8"
    article["uuid"] = reference
    assert found["articles"] == [article]
    assert call("gomar_read_knowledge_article", {**scope, "article_id": 1}) == {**article, "body": wiki_body}
    assert call("gomar_read_knowledge_article", {**scope, "article_uuid": reference}) == {**article, "body": wiki_body}
    call("gomar_read_knowledge_article", {**scope, "article_uuid": reference, "outlet_id": 2}, denied=True)
    call("gomar_read_knowledge_article", {**scope, "article_id": 2}, denied=True)
    call("gomar_read_knowledge_article", {**scope, "article_id": 2, "outlet_id": 2}, denied=True)
    call("gomar_search_knowledge", {**scope, "entity_id": 2}, denied=True)
    args = {**scope, "date": date}
    call("gomar_open_staff_inbox", {**scope, "outlet_id": 2}, denied=True)
    call("gomar_open_staff_inbox", {**scope, "entity_id": 2}, denied=True)
    call("gomar_open_whatsapp_settings", {**scope, "outlet_id": 2}, denied=True)
    call("gomar_open_whatsapp_settings", {**scope, "entity_id": 2}, denied=True)
    if not allowed:
        call("gomar_open_staff_inbox", scope, denied=True)
        call("gomar_open_whatsapp_settings", scope, denied=True)
        call("gomar_list_reservation_requests", args, denied=True)
        return

    call("gomar_list_reservation_requests", {**args, "outlet_id": 2}, denied=True)
    call("gomar_read_reservation_request", {**args, "reservation_id": foreign}, denied=True)


def assert_queue(call, scope, status):
    row = {"id": reference, "status": status, "party_size": 4, "start_at": start.isoformat()}
    args = {**scope, "date": date}
    assert call("gomar_list_reservation_requests", args) == {
        "date": date, "timezone": zone.key, "requests": [row],
    }
    assert call("gomar_read_reservation_request", {**args, "reservation_id": reference}) == row


def snapshot(sql):
    return sql("""
SELECT
 (SELECT status FROM gomar.reservation_requests WHERE outlet_id=1),
 (SELECT coalesce(table_label,'') FROM gomar.reservation_requests WHERE outlet_id=1),
 (SELECT status FROM gomar.reservation_requests WHERE outlet_id=2),
 (SELECT count(*) FROM gomar.reservation_requests),
 (SELECT count(*) FROM gomar.knowledge_article_versions);
""")


def booking_checks(call, owner, peer, origin, scope, sql, review_panel, show):
    booking_tools(call, scope, allowed=True)
    assert_queue(call, scope, "pending")
    assert snapshot(sql) == "pending||pending|2|2"
    request = {**scope, "request_id": "00000000-0000-4000-8000-000000000007",
               "confirmation": {"reservation_reference": reference}}
    call(confirmation_tool, {**request, "outlet_id": 2}, denied=True)
    call(confirmation_tool, {**request, "confirmation": {"reservation_reference": foreign}}, denied=True)
    receipt = call(confirmation_tool, request)
    assert set(receipt) == {"id", "status", "expires_at"} and receipt["status"] == "pending"
    assert_queue(call, scope, "pending")
    assert snapshot(sql) == "pending||pending|2|2"
    path = f"/api/v1/entities/1/outlets/1/reservation-confirm-proposals/{receipt['id']}"
    status, rejection = peer.evaluate("""async path => {
      const response = await fetch(path);
      return [response.status, await response.text()];
    }""", path)
    assert status == 404, f"nonissuer proposal preview returned HTTP {status}"
    assert reference not in rejection and "qa-booking-hidden" not in rejection
    forbidden = []

    def staff_only(route):
        url = route.request.url
        if not url.startswith(origin + "/"):
            route.abort()
        elif "/api/v1/public/" in url or "/notifications" in url:
            forbidden.append(route.request.method)
            route.abort()
        else:
            route.continue_()

    owner.route("**/*", staff_only)

    panel = owner.get_by_role("region", name="Sesiones de propuestas", exact=True)
    if panel.count() == 0:
        panel = review_panel(owner)
    preview = show(panel, receipt["id"], " de reserva")
    expect(preview.get_by_text(reference, exact=True)).to_be_visible()
    expect(preview.get_by_text("Mesa 1", exact=True)).to_be_visible()
    expect(preview.get_by_text("Solo se confirma esta reserva. No se envían mensajes.", exact=True)).to_be_visible()
    expect(preview).not_to_contain_text("qa-booking-hidden")
    preview.get_by_role("button", name="Continuar con la reserva").click()
    assert_queue(call, scope, "pending")
    preview.get_by_role("button", name="Confirmar reserva", exact=True).click()
    expect(panel.get_by_role("status")).to_contain_text("Reserva confirmada.")
    assert_queue(call, scope, "confirmed")
    assert snapshot(sql) == "confirmed|Mesa 1|pending|2|2"
    assert sql("SELECT count(*) FROM gomar.mcp_reservation_confirm_proposals WHERE status='approved'") == "1"
    assert sql("SELECT count(*) FROM gomar.mcp_reservation_confirm_proposals") == "1"
    assert not forbidden, "staff approval attempted public intake or notification"

    sql("""
    INSERT INTO gomar.whatsapp_handoffs(id,outlet,chat_key,suffix,requested)
    SELECT gen_random_uuid(),record_id,sha256(convert_to('fixture'||id,'UTF8')),
        CASE WHEN id=1 THEN '0100' ELSE '8901' END,extract(epoch from now())::bigint-90 FROM gomar.outlets;
    INSERT INTO gomar.whatsapp_queue(event_key,number_key,chat_key,outlet,payload,queued,expires)
    SELECT sha256('event'),sha256('number'),sha256('chat'),record_id,sha256('fixture'),
           extract(epoch from now())::bigint-60,extract(epoch from now())::bigint+1200 FROM gomar.outlets WHERE id=1;
    INSERT INTO gomar.whatsapp_receipts(attempt,outlet,recipient,started,state)
    SELECT sha256(convert_to(v.state||o.id,'UTF8')),o.record_id,sha256('guest'),extract(epoch from now())::bigint,v.state
    FROM gomar.outlets o CROSS JOIN (VALUES ('failed'),('unknown'),('read')) v(state)
    """)
    handoff = call("gomar_open_whatsapp_settings", scope)
    assert handoff["waiting"] == 1 and "0100" not in str(handoff) and "8901" not in str(handoff)
    assert handoff["delivery"]["delayed"] is True
    assert handoff["delivery"]["failed"] == handoff["delivery"]["unknown"] == handoff["delivery"]["read"] == 1
    assert handoff["delivery"]["accepted"] == handoff["delivery"]["delivered"] == 0
    assert handoff["ziggy"] is False and handoff["first_contact"] == 3
    assert handoff["handoff_url"] == "/#whatsapp/1/1" and handoff["contact_count"] == 0
    owner.goto(origin + handoff["handoff_url"])
    wa = owner.get_by_role("region", name="WhatsApp del local", exact=True)
    expect(wa).to_be_visible()
    owner.get_by_label("Fecha", exact=True).fill(date)
    owner.get_by_role("button", name="Ver reservas", exact=True).click()
    notice = owner.get_by_role("group", name="Aviso por WhatsApp")
    notice.get_by_role("button", name="Avisar al cliente · qa-booking-hidden-synthetic").click()
    expect(notice).to_contain_text(f"Tu reserva en QA Centro para el {start:%d/%m/%Y} a las 21:00 (4 personas) está confirmada.")
    expect(notice).to_contain_text("Pedile al cliente que escriba primero")
    expect(notice.get_by_role("button", name="Aprobar y enviar por WhatsApp")).to_have_count(0)
    requests = owner.get_by_role("region", name="Atención por WhatsApp")
    expect(requests).to_contain_text("Terminación · 0100")
    expect(requests).not_to_contain_text("8901")
    requests.get_by_role("button", name="Me ocupo · pedido 1 · terminación 0100").click()
    requests.get_by_role("button", name="Dejar para otro turno").click()
    requests.get_by_role("button", name="Me ocupo · pedido 1 · terminación 0100").click()
    requests.get_by_role("button", name="Cerrar pedido").click()
    expect(requests).to_contain_text("Cerró qa-admin")
    expect(requests).not_to_contain_text("0100")
    handoff["waiting"] = 0
    assert call("gomar_open_whatsapp_settings", scope) == handoff
    report = wa.get_by_role("region", name="Entrega de respuestas")
    expect(report).to_contain_text("Hay respuestas demoradas")
    expect(report).to_contain_text("No se pudo entregar · 1")
    expect(report).to_contain_text("Sin confirmar · 1")
    expect(report).to_contain_text("Leídas · 1")
    expect(wa.get_by_text("el bot se pausa", exact=False)).to_be_visible()
    links = wa.get_by_role("group", name="Links a otros números de WhatsApp")
    links.get_by_role("button", name="Agregar opción al menú").press("Enter")
    links.get_by_label("Nombre en el menú").fill("Eventos")
    preview = wa.get_by_role("region", name="Vista previa del mensaje")
    expect(preview).to_contain_text("3 · Eventos")
    expect(preview).to_contain_text("0 · Hablar con una persona")
    wa.get_by_role("textbox", name="WhatsApp con código de país").fill("+12025550100")
    expect(wa.get_by_text("Ziggy configurado.")).to_have_count(0)
    owner.route("**/reservations/menu", lambda route: route.fulfill(status=503), times=1)
    wa.get_by_role("checkbox").check()
    expect(preview).to_contain_text("No sabemos si hay un PDF disponible")
    wa.get_by_role("checkbox").uncheck()
    wa.get_by_role("checkbox").check()
    expect(wa.get_by_label("Archivo PDF")).to_be_visible()
    wa.get_by_label("Archivo PDF").set_input_files({
        "name": "carta.pdf", "mimeType": "application/pdf", "buffer": b"%PDF-1.6\n%%synthetic\n%%EOF",
    })
    expect(wa.get_by_role("link", name="Vista previa del PDF")).to_be_visible()
    expect(wa.get_by_role("button", name="Revisar cambios")).to_be_disabled()
    wa.get_by_role("button", name="Subir menú PDF").click()
    wa.get_by_role("button", name="Confirmar cambio de menú").click()
    expect(wa.get_by_text("Menú guardado.", exact=True)).to_be_visible()
    expect(preview).to_contain_text("se incluirá el enlace al PDF")
    wa.get_by_role("button", name="Retirar menú PDF").click()
    wa.get_by_role("button", name="Confirmar cambio de menú").click()
    expect(wa.get_by_text("Menú retirado.", exact=True)).to_be_visible()
    expect(preview).to_contain_text("Sin un PDF disponible")
    wa.get_by_label("Usar enlace externo").check()
    url = wa.get_by_label("Enlace a la carta PDF", exact=True)
    url.fill("http://menu.example.com/carta.pdf")
    wa.get_by_role("button", name="Revisar cambios").click()
    expect(wa.get_by_role("alert").filter(has_text="https://")).to_be_visible()
    menu_url = "https://menu.example.com/carta.pdf"
    url.fill(menu_url)
    expect(wa.get_by_role("link", name="Vista previa de la carta")).to_have_attribute("href", menu_url)
    wa.get_by_role("button", name="Revisar cambios").click()
    expect(wa.get_by_role("listitem")).to_have_text("Eventos · Link a WhatsApp +12025550100")
    wa.get_by_role("button", name="Guardar opciones").press("Enter")
    expect(wa.get_by_role("status")).to_have_text("Opciones guardadas.")
    expect(wa.get_by_role("button", name="Revisar cambios")).to_be_focused()
    info = call("gomar_open_whatsapp_settings", scope)
    assert info["external_menu"] and menu_url not in str(info)
    assert info["contact_count"] == 1 and info["share_pdf"] and "12025550100" not in str(info)
    owner.set_viewport_size({"width": 390, "height": 844})
    owner.reload()
    expect(links.get_by_label("Nombre en el menú")).to_have_value("Eventos")
    assert links.evaluate("(el) => el.scrollWidth <= el.clientWidth")
    expect(preview).to_contain_text(menu_url)
    assert preview.evaluate("(el) => el.scrollWidth <= el.clientWidth")
    wa.get_by_role("button", name="Quitar · opción 3 · Eventos").click()
    expect(url).to_have_value(menu_url)
    url.fill("http://invalid.example.org")
    wa.get_by_role("checkbox").uncheck()
    wa.get_by_role("button", name="Revisar cambios").click()
    expect(wa.get_by_text("El menú no incluirá links a otros números de WhatsApp.")).to_be_visible()
    wa.get_by_role("button", name="Guardar opciones").press("Enter")
    expect(wa.get_by_role("status")).to_have_text("Opciones guardadas.")
    expect(wa.get_by_role("button", name="Revisar cambios")).to_be_focused()

    assert call("gomar_open_whatsapp_settings", scope) == handoff

    owner.set_viewport_size({"width": 1280, "height": 900})
    answers = owner.get_by_role("region", name="Respuestas de Ziggy")
    answers.get_by_role("button", name="Revisar respuestas").click()
    hours = answers.get_by_label("¿Cuándo abren?", exact=True)
    hours.fill("Viernes de 20 a 23")
    expect(answers.get_by_text("Vista privada · Viernes de 20 a 23")).to_be_visible()
    assert call("gomar_open_whatsapp_settings", scope) == handoff
    answers.get_by_label("Probá una pregunta").select_option("allergy")
    expect(answers.get_by_text("Vista privada · Derivar al equipo")).to_be_visible()
    for version in range(1, 4):
        if version == 2:
            hours.fill("Sábados de 18 a 23")
        if version == 3:
            answers.get_by_role("button", name="Usar versión anterior como borrador").click()
            expect(hours).to_have_value("Viernes de 20 a 23")
        answers.get_by_role("button", name="Revisar borrador").click()
        answers.get_by_role("button", name="Publicar respuestas").click()
        expect(answers.get_by_text(f"Versión {version} · Revisó")).to_be_visible()
        info = call("gomar_open_whatsapp_settings", scope)
        assert info["answers_revision"] == version and "Viernes" not in str(info)
    owner.reload()
    answers.get_by_role("button", name="Revisar respuestas").click()
    expect(hours).to_have_value("Viernes de 20 a 23")

    budget = owner.get_by_role("region", name="Consumo de IA")
    expect(budget).to_contain_text("IA desactivada")
    assert info["budget"]["currency"] == "USD" and info["budget"]["cents"] == 0
    budget.get_by_label("Límite mensual en USD").fill("3.25")
    budget.get_by_role("button", name="Revisar límite").click()
    expect(budget).to_contain_text("Autorizás un límite mensual de USD 3.25")
    assert call("gomar_open_whatsapp_settings", scope)["budget"]["cents"] == 0
    budget.get_by_role("button", name="Aprobar límite").click()
    expect(budget).to_contain_text("de USD 3.25.")
    approved = call("gomar_open_whatsapp_settings", scope)["budget"]
    assert approved["cents"] == 325 and not approved["enabled"] and approved["revision"] == 1

    connection = owner.get_by_role("region", name="Conexión de WhatsApp")
    expect(connection).to_contain_text("Falta configurar reservas")
    sql("""
    INSERT INTO gomar.reservation_public_businesses VALUES ('qa',1,'QA');
    INSERT INTO gomar.reservation_public_branches VALUES ('qa','centro',1,1,'qa-centro',1,true);
    """)
    connection.get_by_role("button", name="Revisar conexión").click()
    expect(connection).to_contain_text("Conectá el teléfono")
    connection.get_by_role("button", name="Ya vinculé el teléfono").click()
    expect(connection).to_contain_text("En revisión")
    status = call("gomar_open_whatsapp_settings", scope)["connection"]
    assert status["state"] == "En revisión" and "code" not in status
    connection.get_by_role("button", name="Cancelar este paso").click()
    expect(connection).to_contain_text("Conectá el teléfono")
    sql("UPDATE gomar.whatsapp_connection SET phase='active',binding=sha256('lost-fixture-number') WHERE outlet=(SELECT record_id FROM gomar.outlets WHERE id=1)")
    connection.get_by_role("button", name="Revisar conexión").click()
    expect(connection).to_contain_text("Necesita atención")
    connection.get_by_role("button", name="Pausar asistente").click()
    expect(connection).to_contain_text("Pausado")
    assert call("gomar_open_whatsapp_settings", scope)["connection"]["state"] == "Pausado"
    sql("""
    INSERT INTO gomar.whatsapp_handoffs(id,outlet,chat_key,suffix,requested)
    SELECT gen_random_uuid(),o.record_id,sha256(convert_to('waiting-'||i,'UTF8')),
           lpad(i::text,4,'0'),extract(epoch from now())::bigint-200+i
    FROM gomar.outlets o CROSS JOIN generate_series(1,100) i WHERE o.id=1;
    """)
    refresh = requests.get_by_role("button", name="Actualizar pedidos")
    refresh.click()
    expect(requests.get_by_role("heading")).to_have_text("Necesitan respuesta · 100")
    sql("""
    INSERT INTO gomar.whatsapp_handoffs(id,outlet,chat_key,suffix,requested)
    SELECT gen_random_uuid(),record_id,sha256('next-guest'),'4321',extract(epoch from now())::bigint
    FROM gomar.outlets WHERE id=1;
    """)
    refresh.click()
    expect(requests.get_by_role("heading")).to_have_text("Necesitan respuesta · 101")
    expect(requests.get_by_role("status")).to_have_text("Nuevos pedidos de atención · 1")
    assert call("gomar_open_whatsapp_settings", scope)["waiting"] == 101
    requests.get_by_role("button", name="Siguientes").click()
    expect(requests.get_by_role("status")).to_be_empty()
    guest = requests.get_by_role("article").filter(has_text="Terminación · 4321")
    expect(guest).to_be_visible()
    requests.get_by_role("button", name="Pausar actualización automática").press("Enter")
    expect(requests).to_contain_text("Actualización automática pausada.")
    refresh.click()
    expect(refresh).to_be_enabled()
    assert call("gomar_open_whatsapp_settings", scope)["waiting"] == 101
    requests.get_by_role("button", name="Reanudar actualización automática").press("Space")
    expect(requests).to_contain_text("La lista se actualiza cada 30 segundos.")
    guest.get_by_role("button", name="Me ocupo · pedido 101 · terminación 4321").click()
    expect(guest.get_by_role("button", name="Cerrar pedido")).to_be_visible()
    expect(guest.get_by_role("button", name="Dejar para otro turno")).to_be_focused()
    requests.get_by_role("button", name="Anteriores").click()
    expect(requests).to_contain_text("Terminación · 0001")
    inbox = call("gomar_open_staff_inbox", scope)
    assert inbox == {"handoff_url": "/#inbox/1/1", "pending": 0, "can_manage": True}
    owner.goto(origin + inbox["handoff_url"])
    field = owner.get_by_label("Correo de origen")
    expect(field).to_be_visible()
    field.fill("qa@example.org")
    owner.once("dialog", lambda d: d.accept())
    owner.get_by_role("button", name="Guardar canales").click()
    expect(owner.get_by_role("button", name="Retirar canales")).to_be_enabled()
    assert call("gomar_open_staff_inbox", scope) == inbox
    owner.reload()
    expect(field).to_have_value("qa@example.org")
    owner.once("dialog", lambda d: d.accept())
    owner.get_by_role("button", name="Retirar canales").click()
    expect(field).to_have_value("")
    field.fill("qa@example.org")
    owner.once("dialog", lambda d: d.accept())
    owner.get_by_role("button", name="Guardar canales").click()
    owner.get_by_role("button", name="Suspender canales").click()
    expect(owner.get_by_text("Tus canales están suspendidos.")).to_be_visible()
    owner.once("dialog", lambda d: d.accept())
    owner.get_by_role("button", name="Verificar y reactivar").click()
    expect(owner.get_by_role("button", name="Suspender canales")).to_be_visible()
    invoice = Path(__file__).with_name("staff_invoice.png").read_bytes().hex()
    sql(f"""
    INSERT INTO gomar.staff_inbox(id,member,outlet,source,digest,kind,mime,payload,received,duplicate,conflict)
    SELECT gen_random_uuid(),member,outlet,'email',sha256(decode('{invoice}','hex')),'invoice','image/png',
           decode('{invoice}','hex'),extract(epoch from now())::bigint,true,true
    FROM gomar.staff_channels
    """)
    assert call("gomar_open_staff_inbox", scope) == {**inbox, "pending": 1}
    owner.get_by_role("button", name="Actualizar bandeja").click()
    expect(owner.get_by_text("Duplicado con conflicto", exact=False)).to_be_visible()
    files = owner.get_by_role("list", name="Archivos pendientes de revisión")
    expect(files.get_by_role("listitem")).to_have_count(1)
    files.get_by_role("button", name="Leer datos · archivo 1 · Factura · Correo sin verificar").press("Enter")
    expect(owner.get_by_text("Proveedor sugerido", exact=False)).to_be_visible()
    expect(owner.get_by_role("button", name="Leer datos")).to_be_focused()
    owner.once("dialog", lambda d: d.accept())
    owner.get_by_role("button", name="Marcar revisado y retirar").click()
    expect(owner.get_by_role("heading", level=2, name="Pendientes de revisión · 0")).to_be_focused()
    assert call("gomar_open_staff_inbox", scope) == inbox
