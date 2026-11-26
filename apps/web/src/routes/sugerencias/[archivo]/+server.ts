import { error } from '@sveltejs/kit';
import { read } from '$app/server';
import type { RequestHandler } from './$types';

/**
 * Las imágenes de las sugerencias de la casa (las piden la web, iOS y Android; el catálogo de la API
 * apunta acá). Llevan la versión en el nombre: se cachean un año.
 */
const ARCHIVOS = import.meta.glob('/src/lib/sugerencias/*.jpg', {
	query: '?url',
	import: 'default',
	eager: true
}) as Record<string, string>;

export const GET: RequestHandler = async ({ params }) => {
	const url = ARCHIVOS[`/src/lib/sugerencias/${params.archivo}`];
	if (!url || !/^[a-z0-9-]+\.jpg$/.test(params.archivo)) error(404, 'No existe.');
	return new Response(read(url).body, {
		headers: {
			'content-type': 'image/jpeg',
			'cache-control': 'public, max-age=31536000, immutable',
			'x-content-type-options': 'nosniff'
		}
	});
};
