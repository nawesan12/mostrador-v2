import { chromium } from '/Users/nahuelsantillan/Trabajo/vimo/mostrador-v2/node_modules/playwright/index.mjs';
import { execFileSync } from 'node:child_process';
const API = process.env.API ?? 'http://127.0.0.1:4011', WEB = process.env.WEB ?? 'http://localhost:4175', CAP = process.argv[2];
const PG = process.env.PG ?? 'tlw-sugerencias-pg';
const sql = (q) => execFileSync('docker', ['exec', PG, 'psql', '-U', 'mostrador', '-d', 'mostrador_dev', '-tAc', q]).toString().trim();
const r = () => Math.floor(Math.random() * 250) + 1;
async function api(m, ruta, cuerpo, token) {
  const res = await fetch(API + ruta, { method: m, headers: { 'content-type': 'application/json', 'x-mostrador-bff': 'clave-bff-e2e', 'x-cliente-ip': `10.${r()}.${r()}.${r()}`, ...(token ? { authorization: `Bearer ${token}` } : {}) }, body: cuerpo ? JSON.stringify(cuerpo) : undefined });
  const t = await res.text(); if (!res.ok) throw new Error(`${m} ${ruta} ${res.status} ${t}`); return t ? JSON.parse(t) : null;
}
const ok = (c, m) => { if (!c) { console.log('FALLA:', m); process.exitCode = 1; } else console.log('ok:', m); };
const s = Date.now();
async function tienda(nombre, rubro) {
  const email = `${nombre.toLowerCase()}+${s}@prueba.com.ar`;
  const a = await api('POST', '/v1/auth/registro', { nombre: 'Vale', tienda: `${nombre} ${s}`, email, clave: 'Abcdefghijk1' });
  const id = a.tiendaId;
  sql(`UPDATE tiendas SET rubro='${rubro}', creada_en=now()-interval '40 days', onboarding_terminado_en=now() WHERE id='${id}'`);
  for (const [n, p] of [['Empanada de carne', 150000], ['Fernet con coca', 450000], ['Pizza muzza', 1200000]])
    await api('POST', '/v1/panel/productos', { nombre: n, precio: p, stock: 20 }, a.token).catch((e) => console.log('producto:', e.message));
  return { email, id, token: a.token, slug: sql(`SELECT slug FROM tiendas WHERE id='${id}'`) };
}
const b = await chromium.launch({ channel: 'chrome' });
async function panel(email, tema) {
  const ctx = await b.newContext({ baseURL: WEB, viewport: { width: 375, height: 812 }, deviceScaleFactor: 2 });
  await ctx.addCookies([{ name: 'panel_tema', value: tema, url: WEB }]);
  await ctx.addInitScript(() => localStorage.setItem('tlw-cookies', 'nec'));
  const p = await ctx.newPage();
  await p.goto('/ingresar'); await p.locator('html[data-listo]').waitFor({ state: 'attached' });
  await p.getByRole('textbox', { name: 'Email' }).fill(email);
  await p.getByLabel('Contraseña', { exact: true }).fill('Abcdefghijk1');
  await p.getByRole('button', { name: 'Ingresar', exact: true }).click();
  await p.waitForURL(/\/panel/); await p.goto('/panel'); await p.waitForLoadState('networkidle');
  return p;
}
const tarjeta = (p) => p.locator('.sug.lista');
const gastro = await tienda('Bodegon', 'gastronomia');
const moda = await tienda('Ropita', 'moda');
console.log('productos gastro:', sql(`SELECT count(*) FROM productos WHERE tienda_id='${gastro.id}'`));

for (const tema of ['light', 'dark']) {
  const p = await panel(gastro.email, tema);
  await tarjeta(p).waitFor({ timeout: 10000 }).catch(() => {});
  ok(await tarjeta(p).isVisible(), `gastronomía ve la sugerencia (${tema})`);
  const caja = await tarjeta(p).boundingBox();
  ok(caja && caja.y > 812, `debajo del primer pliegue a 375 (${tema}, y=${caja?.y})`);
  const ancho = await p.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  // Con scrollbar-gutter el documento puede medir menos que la ventana (ancho < 0): eso tampoco desborda.
  ok(ancho <= 0, `sin scroll horizontal (${tema}, ${ancho})`);
  await tarjeta(p).scrollIntoViewIfNeeded();
  await p.evaluate(() => window.scrollBy(0, -240));
  await p.screenshot({ path: `${CAP}/inicio-375-${tema}.png` });
  await tarjeta(p).screenshot({ path: `${CAP}/tarjeta-375-${tema}.png` });
  const href = await tarjeta(p).locator('a').getAttribute('href');
  ok(href.startsWith('https://lugares.caigo.com.ar/') && href.includes('utm_source=tulocalweb') && href.includes('utm_medium=sugerencia') && href.includes('utm_content=tlw-caigo') && !href.includes('ref='), `link con utm y sin ref: ${href}`);
  ok((await tarjeta(p).locator('a').getAttribute('target')) === '_blank', 'abre en pestaña nueva');
  if (tema === 'light') {
    await tarjeta(p).getByRole('button', { name: 'Ocultar sugerencia' }).click();
    await p.waitForTimeout(300);
    await tarjeta(p).screenshot({ path: `${CAP}/menu-375-light.png`, });
    await p.screenshot({ path: `${CAP}/menu-375-light-pantalla.png` });
  }
  await p.context().close();
}
// Clic: suma sin seguir el link (se intercepta la pestaña nueva).
{
  const p = await panel(gastro.email, 'light');
  await tarjeta(p).waitFor();
  const antes = Number(sql(`SELECT coalesce(sum(clics),0) FROM app.sugerencias_metricas`));
  const [nueva] = await Promise.all([p.context().waitForEvent('page'), tarjeta(p).locator('a').click()]);
  await nueva.close().catch(() => {});
  await p.waitForTimeout(800);
  ok(Number(sql(`SELECT coalesce(sum(clics),0) FROM app.sugerencias_metricas`)) === antes + 1, 'el clic suma en las métricas');
  ok(Number(sql(`SELECT coalesce(sum(mostradas),0) FROM app.sugerencias_metricas`)) >= 1, 'la vista se cuenta al dibujarse');
  // Ocultar 30 días: desaparece en el acto y no vuelve al recargar.
  await tarjeta(p).getByRole('button', { name: 'Ocultar sugerencia' }).click();
  await p.getByRole('menuitem', { name: 'Ocultar por 30 días' }).click();
  ok(!(await p.locator('.sug').count()), 'se va en el acto al ocultar');
  await p.waitForTimeout(500);
  await p.reload(); await p.waitForLoadState('networkidle'); await p.waitForTimeout(800);
  ok(!(await p.locator('.sug').count()), 'ocultada no vuelve al recargar');
  ok(sql(`SELECT hasta > now() + interval '29 days' FROM sugerencias_cerradas WHERE tienda_id='${gastro.id}'`) === 't', 'guardada por 30 días');
  // +31 días: vuelve.
  sql(`UPDATE sugerencias_cerradas SET hasta = now() - interval '1 day' WHERE tienda_id='${gastro.id}'`);
  await p.reload(); await p.waitForLoadState('networkidle'); await tarjeta(p).waitFor({ timeout: 8000 }).catch(() => {});
  ok(await tarjeta(p).isVisible(), 'vuelve pasados los 30 días');
  // «Ya la uso / No me interesa», en Gratis (la prueba): para siempre.
  await tarjeta(p).getByRole('button', { name: 'Ocultar sugerencia' }).click();
  await p.getByRole('menuitem', { name: /Ya la uso/ }).click();
  await p.waitForTimeout(500);
  ok(sql(`SELECT hasta IS NULL FROM sugerencias_cerradas WHERE tienda_id='${gastro.id}'`) === 't', '«Ya la uso» queda para siempre (Gratis)');
  sql(`DELETE FROM sugerencias_cerradas WHERE tienda_id='${gastro.id}'`);
  ok(!(await p.getByRole('menuitem', { name: 'Apagar las sugerencias' }).count()), 'la tarjeta no ofrece apagarlas todas');
  // En Gratis el interruptor no está, y lo apagado de antes no cuenta.
  sql(`UPDATE tiendas SET sugerencias_apagadas=true WHERE id='${gastro.id}'`);
  await p.goto('/panel/configuracion?tab=avisos'); await p.waitForLoadState('networkidle');
  ok(!(await p.getByRole('switch', { name: 'Sugerencias' }).count()), 'en Gratis no hay interruptor');
  await p.goto('/panel'); await p.waitForLoadState('networkidle'); await tarjeta(p).waitFor({ timeout: 8000 }).catch(() => {});
  ok(await tarjeta(p).isVisible(), 'en Gratis, apagada de antes, se ve igual');
  sql(`UPDATE tiendas SET sugerencias_apagadas=false, plan='emprende' WHERE id='${gastro.id}'`);
  // Interruptor de Configuración.
  await p.goto('/panel/configuracion?tab=avisos'); await p.waitForLoadState('networkidle');
  const sw = p.getByRole('switch', { name: 'Sugerencias' });
  ok(await sw.isVisible(), 'con plan pago, interruptor en Configuración › Notificaciones');
  ok((await sw.getAttribute('aria-checked')) === 'true', 'arranca prendido');
  await sw.scrollIntoViewIfNeeded();
  await p.screenshot({ path: `${CAP}/ajustes-375-light.png` });
  await sw.click(); await p.waitForTimeout(800);
  ok(sql(`SELECT sugerencias_apagadas FROM tiendas WHERE id='${gastro.id}'`) === 't', 'apagar se guarda en el servidor');
  await p.goto('/panel'); await p.waitForLoadState('networkidle'); await p.waitForTimeout(800);
  ok(!(await p.locator('.sug').count()), 'apagada en Ajustes no se ve');
  sql(`UPDATE tiendas SET sugerencias_apagadas=false, plan='gratis' WHERE id='${gastro.id}'`);
  // Tienda pública y checkout: nunca.
  for (const ruta of [`/t/${gastro.slug}`, `/t/${gastro.slug}/carrito`, `/t/${gastro.slug}/checkout`]) {
    await p.goto(ruta); await p.waitForLoadState('networkidle');
    ok(!(await p.locator('.sug').count()) && !(await p.content()).includes('lugares.caigo.com.ar'), `no aparece en ${ruta}`);
  }
  // Empleado.
  sql(`UPDATE auth.membresias SET rol='ventas' WHERE tienda_id='${gastro.id}'`);
  await p.goto('/panel'); await p.waitForLoadState('networkidle'); await p.waitForTimeout(800);
  ok(!(await p.locator('.sug').count()), 'un empleado no la ve');
  sql(`UPDATE auth.membresias SET rol='duenio' WHERE tienda_id='${gastro.id}'`);
  // Cuenta nueva (menos de 14 días).
  sql(`UPDATE tiendas SET creada_en=now()-interval '3 days' WHERE id='${gastro.id}'`);
  await p.reload(); await p.waitForLoadState('networkidle'); await p.waitForTimeout(800);
  ok(!(await p.locator('.sug').count()), 'cuenta de 3 días no la ve');
  sql(`UPDATE tiendas SET creada_en=now()-interval '40 days' WHERE id='${gastro.id}'`);
  // Imagen con caché larga.
  const img = await fetch(`${WEB}/sugerencias/caigo-lugares-mini-v1.jpg`);
  ok(img.ok && img.headers.get('cache-control')?.includes('immutable') && img.headers.get('content-type') === 'image/jpeg', `imagen con caché: ${img.headers.get('cache-control')}`);
  ok((await fetch(`${WEB}/sugerencias/otra.jpg`)).status === 404, 'otra imagen: 404');
  // Escritorio: banner.
  await p.setViewportSize({ width: 1440, height: 900 });
  await p.goto('/panel'); await p.waitForLoadState('networkidle'); await tarjeta(p).waitFor({ timeout: 8000 }).catch(() => {});
  await tarjeta(p).scrollIntoViewIfNeeded();
  await p.screenshot({ path: `${CAP}/inicio-1440-light.png` });
  await p.context().close();
}
// Moda: nunca.
{
  const p = await panel(moda.email, 'light');
  await p.waitForTimeout(1500);
  ok(!(await p.locator('.sug').count()), 'moda no la ve');
  await p.goto('/panel/configuracion?tab=avisos'); await p.waitForLoadState('networkidle');
  ok(!(await p.getByRole('switch', { name: 'Sugerencias' }).count()), 'moda no ve el interruptor');
  await p.screenshot({ path: `${CAP}/moda-configuracion-avisos-375-light.png` });
  await p.context().close();
}
// /empezar con utm no suma clic de partner (destino de TLW; acá sólo se verifica que el ref no viaja).
await b.close();
