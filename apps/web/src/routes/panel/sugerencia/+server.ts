import { error, json } from '@sveltejs/kit';
import { datosDe } from '#lib/server/datos/index.ts';
import type { RequestHandler } from './$types';

/**
 * La sugerencia de la casa del Inicio (TarjetaSugerencia la pide al montarse, así no frena el
 * Resumen ni se vuelve a pedir con el tiempo real). Si algo falla, null: no se dibuja nada.
 */
export const GET: RequestHandler = async ({ locals }) => {
	const sugerencia = await datosDe(locals)
		.sugerencia()
		.catch(() => null);
	return json({ sugerencia }, { headers: { 'cache-control': 'private, no-store' } });
};

/** Cerrar («30d» o «siempre»), o contar el clic o la vista (la tarjeta ya dibujada). */
export const POST: RequestHandler = async ({ locals, request }) => {
	const c = (await request.json().catch(() => null)) as {
		id?: unknown;
		accion?: unknown;
		hasta?: unknown;
	} | null;
	if (typeof c?.id !== 'string' || !/^[a-z-]{3,40}$/.test(c.id)) error(400, 'Falta la sugerencia.');
	const d = datosDe(locals);
	if (c.accion === 'clic') await d.clicSugerencia(c.id);
	else if (c.accion === 'vista') await d.vistaSugerencia(c.id);
	else if (c.accion === 'cerrar' && (c.hasta === '30d' || c.hasta === 'siempre'))
		await d.cerrarSugerencia(c.id, c.hasta);
	else error(400, 'Falta qué hacer.');
	return new Response(null, { status: 204 });
};

/** El interruptor «Sugerencias» de Configuración › Notificaciones. */
export const PUT: RequestHandler = async ({ locals, request }) => {
	const c = (await request.json().catch(() => null)) as { activas?: unknown } | null;
	if (typeof c?.activas !== 'boolean') error(400, 'Falta si van prendidas.');
	await datosDe(locals).fijarSugerenciasActivas(c.activas);
	return new Response(null, { status: 204 });
};
