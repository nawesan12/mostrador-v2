import { datosDe } from '#lib/server/datos/index.ts';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ locals, depends }) => {
	// Tiempo real (§44): se recarga con los avisos de lo que muestra.
	depends('tienda:configuracion', 'tienda:sesiones', 'tienda:equipo');
	const d = datosDe(locals);
	const [config, sugerencias] = await Promise.all([
		d.configuracion(),
		// El interruptor «Sugerencias» (sólo dueña y administración): si falla, no se muestra.
		d.sugerenciasActivas().catch(() => null)
	]);
	return { ...config, sugerencias };
};
