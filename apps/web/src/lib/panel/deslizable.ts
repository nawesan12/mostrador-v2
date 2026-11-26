/**
 * Filas que se deslizan de costado (vistas, pestañas, chips): un degradé en el borde avisa que hay
 * más, y desaparece al llegar al final. Marca data-mas="der", "izq" o "ambos"; el CSS está en
 * app.css ([data-deslizable]).
 *
 * La pestaña elegida (aria-current o aria-selected) siempre queda a la vista: al montarse (también
 * cuando se entra con ?tab=…) y cada vez que cambia, la fila se corre hasta centrarla. Sólo se
 * mueve la fila, nunca la página.
 */
const ELEGIDA = '[aria-current]:not([aria-current="false"]), [aria-selected="true"]';

export function deslizable(el: HTMLElement) {
	el.dataset.deslizable = '';
	const medir = () => {
		const der = el.scrollLeft + el.clientWidth < el.scrollWidth - 2;
		const izq = el.scrollLeft > 2;
		el.dataset.mas = der && izq ? 'ambos' : der ? 'der' : izq ? 'izq' : '';
	};
	const centrar = (suave: boolean) => {
		if (el.scrollWidth <= el.clientWidth + 2) return; // no se desliza (p. ej. en columna)
		const b = el.querySelector<HTMLElement>(ELEGIDA);
		if (!b) return;
		const caja = el.getBoundingClientRect();
		const r = b.getBoundingClientRect();
		// Ya entera a la vista: no se mueve (no salta al tocar una pestaña visible).
		if (suave && r.left >= caja.left && r.right <= caja.right) return;
		const left = el.scrollLeft + (r.left - caja.left) - (caja.width - r.width) / 2;
		const quieto = !suave || matchMedia('(prefers-reduced-motion: reduce)').matches;
		el.scrollTo({ left, behavior: quieto ? 'instant' : 'smooth' });
	};
	medir();
	// Después del primer pintado, cuando ya hay medidas.
	const raf = requestAnimationFrame(() => centrar(false));
	el.addEventListener('scroll', medir, { passive: true });
	const ro = new ResizeObserver(medir);
	ro.observe(el);
	const mo = new MutationObserver(() => centrar(true));
	mo.observe(el, {
		subtree: true,
		attributes: true,
		attributeFilter: ['aria-current', 'aria-selected']
	});
	return {
		destroy() {
			cancelAnimationFrame(raf);
			el.removeEventListener('scroll', medir);
			ro.disconnect();
			mo.disconnect();
		}
	};
}
