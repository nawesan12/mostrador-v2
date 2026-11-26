<script lang="ts">
	/**
	 * La sugerencia de la casa del Inicio (docs/laminas/sugerencia.html): otra app de Grupo Vimo
	 * según el rubro. Va debajo de las acciones y de «Para hacer»; nunca en la tienda ni en el cobro.
	 * Se pide al montarse: mientras carga, si falla, si viene null o si la imagen no carga, no se
	 * dibuja nada (ni hueco ni mensaje). La cruz abre «Ocultar por 30 días», «No mostrarla más» (esta
	 * marca, para siempre) y «Apagar las sugerencias» (todas: el retiro del art. 27, desde la tarjeta).
	 */
	import { onMount } from 'svelte';
	import Icon from '#lib/components/Icon.svelte';
	import * as I from '#lib/icons.ts';
	import type { Sugerencia } from '#lib/server/datos/tipos.ts';
	import { getUi } from '#lib/ui.svelte.ts';

	const ui = getUi();

	let s = $state<Sugerencia | null>(null);
	let lista = $state(false);
	let menu = $state(false);
	let caja = $state<HTMLElement>();

	onMount(() => {
		const c = new AbortController();
		fetch('/panel/sugerencia', { signal: c.signal })
			.then((r) => (r.ok ? (r.json() as Promise<{ sugerencia: Sugerencia | null }>) : null))
			.then((d) => (s = d?.sugerencia ?? null))
			.catch(() => {});
		return () => c.abort();
	});

	function mandar(cuerpo: Record<string, string>) {
		void fetch('/panel/sugerencia', {
			method: 'POST',
			headers: { 'content-type': 'application/json' },
			body: JSON.stringify(cuerpo),
			keepalive: true
		}).catch(() => {});
	}

	function cerrar(hasta: '30d' | 'siempre') {
		if (!s) return;
		mandar({ accion: 'cerrar', id: s.id, hasta });
		// Optimista: desaparece en el acto, y el aviso dice dónde se deshace.
		s = null;
		menu = false;
		ui.toast(
			hasta === 'siempre'
				? {
						k: 'ok',
						title: 'No te la mostramos más',
						desc: 'Se vuelve a prender en Configuración › Notificaciones'
					}
				: {
						k: 'ok',
						title: 'La ocultamos por 30 días',
						desc: 'Las sugerencias se manejan en Configuración › Notificaciones'
					}
		);
	}

	/** Todas, como el interruptor de Configuración › Notificaciones. Si no se guarda, la tarjeta vuelve. */
	async function apagar() {
		const antes = s;
		if (!antes) return;
		s = null;
		menu = false;
		const r = await fetch('/panel/sugerencia', {
			method: 'PUT',
			headers: { 'content-type': 'application/json' },
			body: JSON.stringify({ activas: false })
		}).catch(() => null);
		if (r?.ok) {
			ui.toast({
				k: 'ok',
				title: 'Sugerencias apagadas',
				desc: 'Las prendés de nuevo en Configuración › Notificaciones'
			});
		} else {
			s = antes;
			ui.toast({ k: 'err', title: 'No pudimos apagar las sugerencias', desc: 'Probá de nuevo.' });
		}
	}

	function fuera(e: PointerEvent) {
		if (menu && caja && !caja.contains(e.target as Node)) menu = false;
	}
</script>

<svelte:window
	onpointerdown={fuera}
	onkeydown={(e) => {
		if (e.key === 'Escape') menu = false;
	}}
/>

{#if s}
	<div class="tarjeta sug" class:lista bind:this={caja} aria-hidden={!lista}>
		<!-- eslint-disable svelte/no-navigation-without-resolve -- link a otra app de Grupo Vimo -->
		<a
			class="sug-a"
			href={s.url}
			target="_blank"
			rel="noopener"
			onclick={() => s && mandar({ accion: 'clic', id: s.id })}
		>
			<picture>
				<source media="(min-width: 768px)" srcset={s.banner} />
				<img
					class="sug-img"
					src={s.imagen}
					alt=""
					width="72"
					height="72"
					style:background={s.color}
					onload={() => {
						lista = true;
						if (s) mandar({ accion: 'vista', id: s.id });
					}}
					onerror={() => (s = null)}
				/>
			</picture>
			<span class="sug-txt">
				<span class="sug-sello">{s.sello}</span>
				<span class="sug-t">{s.titulo}</span>
				<span class="sug-cta">{s.cta}&nbsp;<Icon icon={I.phArrowRight} size={13} /></span>
			</span>
		</a>
		<!-- eslint-enable svelte/no-navigation-without-resolve -->
		<button
			type="button"
			class="sug-x"
			aria-label="Ocultar sugerencia"
			aria-haspopup="menu"
			aria-expanded={menu}
			onclick={() => (menu = !menu)}><Icon icon={I.phXBold} size={15} /></button
		>
		{#if menu}
			<div class="menu" role="menu">
				<button type="button" role="menuitem" onclick={() => cerrar('30d')}
					>Ocultar por 30 días</button
				>
				<button type="button" role="menuitem" onclick={() => cerrar('siempre')}
					>No mostrarla más</button
				>
				<button type="button" role="menuitem" onclick={() => void apagar()}
					>Apagar las sugerencias</button
				>
			</div>
		{/if}
	</div>
{/if}

<style>
	.sug {
		position: relative;
		padding: 14px;
		border-radius: 24px;
		background: var(--sf);
		box-shadow: var(--shd);
	}
	/* Hasta que la imagen cargó no se ve ni ocupa lugar (si falla, se va sin dejar hueco); la imagen
	   igual carga. */
	.sug:not(.lista) {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
	}
	.sug-a {
		display: flex;
		gap: 14px;
		align-items: center;
		color: var(--tx);
		border-radius: 16px;
		padding-right: 36px;
	}
	.sug-a:focus-visible {
		outline: 2px solid var(--terracota);
		outline-offset: 4px;
	}
	.sug-img {
		display: block;
		width: 72px;
		height: 72px;
		flex: none;
		border-radius: 16px;
		object-fit: cover;
		box-shadow: 0 0 0 1px var(--ln);
	}
	.sug-txt {
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 3px;
	}
	.sug-sello {
		font-size: 12px;
		font-weight: 600;
		color: var(--mu);
		letter-spacing: 0.01em;
	}
	.sug-t {
		font-size: 15px;
		font-weight: 600;
		line-height: 1.25;
		text-wrap: balance;
	}
	.sug-cta {
		display: inline-flex;
		align-items: center;
		font-size: 13.5px;
		font-weight: 600;
		color: var(--ac-tx);
	}
	.sug-x {
		position: absolute;
		top: 4px;
		right: 4px;
		width: 44px;
		height: 44px;
		border: 0;
		border-radius: 12px;
		background: none;
		color: var(--fa);
		display: grid;
		place-items: center;
		cursor: pointer;
	}
	/* El fondo sólo con mouse: en el teléfono el :hover queda pegado después del toque y la cruz
	   parecía un botón trabado al lado del menú. Con teclado, el anillo de foco. */
	@media (hover: hover) {
		.sug-x:hover {
			background: var(--chip);
		}
	}
	.sug-x:focus-visible {
		outline: 2px solid var(--terracota);
		outline-offset: -2px;
	}
	/* El menú abre hacia arriba: abajo están la barra de pestañas y Tincho. */
	.menu {
		position: absolute;
		bottom: calc(100% - 6px);
		right: 8px;
		z-index: 5;
		min-width: 220px;
		padding: 6px;
		border-radius: 16px;
		background: var(--sf-flot);
		box-shadow: var(--sombra-menu);
	}
	.menu button {
		display: block;
		width: 100%;
		min-height: 44px;
		padding: 12px;
		border: 0;
		border-radius: 10px;
		background: none;
		font: inherit;
		font-size: 14px;
		font-weight: 500;
		color: var(--tx);
		text-align: left;
		cursor: pointer;
	}
	.menu button:focus-visible {
		background: var(--chip);
	}
	@media (hover: hover) {
		.menu button:hover {
			background: var(--chip);
		}
	}
	/* Desde 768 px, el banner 2:1 arriba y el texto abajo; la cruz junto al texto. */
	@media (min-width: 768px) {
		.sug-a {
			flex-direction: column;
			align-items: stretch;
			padding-right: 0;
		}
		.sug-img {
			width: 100%;
			height: auto;
			aspect-ratio: 2 / 1;
			border-radius: 14px;
		}
		.sug-txt {
			padding: 12px 40px 2px 4px;
		}
		.sug-x {
			top: auto;
			bottom: 12px;
			right: 8px;
		}
		.menu {
			bottom: 56px;
		}
	}
</style>
