'use strict';
const modules = {
  caja: ['Caja', 'Mesas, pedidos y cobros.', 'M3 13h18v7H3z m2 0 2-7h10l2 7 M9 16h6 M9 6V3h6v3'],
  documentos: ['Comprobantes de compras', 'Facturas y notas de proveedores.', 'M5 3h9l5 5v13H5z M14 3v6h5 M8 13h8 M8 17h6'],
  stock: ['Stock', 'Inventario del local.', 'm12 3 9 5v8l-9 5-9-5V8zm0 9 9-4m-9 4v9m0-9L3 8'],
  reservas: ['Reservas', 'Turnos y mesas del salón.', 'M3 6h18v15H3z M3 10h18 M8 3v5 M16 3v5 m-7 7 2 2 4-4'],
  manual: ['Manual del local', 'Guías y procesos del equipo.', 'M12 6c-4-3-8-3-9-2v15c3-1 6 0 9 2 3-2 6-3 9-2V4c-1-1-5-1-9 2zm0 0v15'],
  accesos: ['Accesos y locales', 'Personas y permisos.', 'M12 3 4 6v6c0 5 5 8 8 9 3-1 8-4 8-9V6z M12 10a2 2 0 1 0 0 4 2 2 0 0 0 0-4Zm0 4v3'],
};
const fixtures = {centro: ['caja','documentos','stock','reservas','manual','accesos'], norte: ['caja','stock','manual'], taller: []};
const branch = document.querySelector('#branch');
const theme = document.querySelector('#theme');
const grid = document.querySelector('#module-grid');
const count = document.querySelector('#module-count');
const empty = document.querySelector('#empty');
const detail = document.querySelector('#detail');
const ns = 'http://www.w3.org/2000/svg';

function block(tag, cls, value) {
  const el = document.createElement(tag);
  if (cls) el.className = cls;
  if (value) el.textContent = value;
  return el;
}
function render() {
  const keys = fixtures[branch.value] ?? [];
  detail.hidden = true;
  detail.textContent = '';
  count.textContent = keys.length === 1 ? '1 disponible' : keys.length + ' disponibles';
  empty.hidden = keys.length > 0;
  grid.replaceChildren(...keys.map((id) => {
    const [label, description, d] = modules[id];
    const li = block('li');
    const button = block('button', 'card');
    button.type = 'button';
    button.dataset.module = id;
    button.setAttribute('aria-pressed','false');
    const icon = block('span','icon');
    icon.setAttribute('aria-hidden','true');
    const svg = document.createElementNS(ns,'svg');
    svg.setAttribute('viewBox','0 0 24 24');
    const path = document.createElementNS(ns,'path');
    path.setAttribute('d', d);
    svg.append(path);
    icon.append(svg);
    const arrow = block('span','arrow','↗');
    arrow.setAttribute('aria-hidden','true');
    button.append(icon, arrow, block('strong',null,label), block('small',null,description));
    button.addEventListener('click', () => {
      grid.querySelectorAll('button').forEach(b => b.setAttribute('aria-pressed',String(b === button)));
      detail.hidden = false;
      detail.textContent = label + ': muestra de navegación. No se realizó ninguna acción.';
    });
    li.append(button);
    return li;
  }));
}
branch.addEventListener('change', render);
theme.addEventListener('change', () => {
  if (theme.value === 'system') delete document.documentElement.dataset.theme;
  else document.documentElement.dataset.theme = theme.value;
});
render();
