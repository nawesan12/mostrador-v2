-- +goose Up
-- Sugerencias de la casa (planes/promos-cruzadas-produccion-corregido.md): en el Inicio del panel,
-- una tarjeta chica que sugiere otra app de Grupo Vimo según el rubro de la tienda. Todo aditivo.
--
-- Lo que la tienda cerró: «Ocultar por 30 días» (hasta = la fecha) o «Ya la uso» (hasta NULL: para
-- siempre). Una fila por marca sugerida. Se borra con la tienda (ON DELETE CASCADE de la purga).
CREATE TABLE sugerencias_cerradas (
	tienda_id uuid NOT NULL REFERENCES tiendas (id) ON DELETE CASCADE,
	marca text NOT NULL CHECK (marca ~ '^[a-z]{2,20}$'),
	hasta timestamptz,
	creada_en timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (tienda_id, marca)
);
SELECT app.aplicar_rls('sugerencias_cerradas');
GRANT SELECT, INSERT, UPDATE, DELETE ON sugerencias_cerradas TO mostrador_app;

-- El interruptor «Sugerencias» de Ajustes (art. 27 de la Ley 25.326: retiro o bloqueo).
ALTER TABLE tiendas ADD COLUMN sugerencias_apagadas boolean NOT NULL DEFAULT false;
GRANT UPDATE (sugerencias_apagadas) ON tiendas TO mostrador_app;

-- Veces mostrada y clics por día y sugerencia, sumados: sin tienda ni persona (como app.ia_gasto,
-- fuera de public y sin datos de nadie).
CREATE TABLE app.sugerencias_metricas (
	dia date NOT NULL,
	sugerencia_id text NOT NULL CHECK (sugerencia_id ~ '^[a-z-]{3,40}$'),
	mostradas int NOT NULL DEFAULT 0 CHECK (mostradas >= 0),
	clics int NOT NULL DEFAULT 0 CHECK (clics >= 0),
	PRIMARY KEY (dia, sugerencia_id)
);
GRANT SELECT, INSERT, UPDATE ON app.sugerencias_metricas TO mostrador_app;
GRANT SELECT ON app.sugerencias_metricas TO mostrador_staff;

-- +goose Down
DROP TABLE app.sugerencias_metricas;
ALTER TABLE tiendas DROP COLUMN sugerencias_apagadas;
DROP TABLE sugerencias_cerradas;
