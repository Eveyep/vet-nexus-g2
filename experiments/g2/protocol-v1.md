# Protocolo Experimental - Grupo G2 (VET-NEXUS)

## 1. Objetivo e Hipótesis
Evaluar el impacto de la idempotencia (`IDEMPOTENT`) frente a una política sin deduplicación (`BASE`) sobre la integridad del inventario ante cortes de red WAN.

* **H0:** No existe diferencia en la tasa de violaciones por cada 1.000 solicitudes entre `BASE` e `IDEMPOTENT`.
* **H1:** La política `IDEMPOTENT` reduce significativamente las violaciones de integridad por cada 1.000 solicitudes.

## 2. Diseño
* **Políticas (tratamientos):** `BASE` (sin deduplicación) vs. `IDEMPOTENT` (deduplicación por `site_id:operation_id` + hash SHA-256).
* **Cortes WAN (`outage_s`):** 0, 30, 120 y 300 segundos.
* **Semillas:** 1 a 6 (piloto de 48 corridas en total: 6 semillas × 4 cortes × 2 tratamientos).
* **Unidad de análisis:** ejecución/semilla pareada por corte.

## 3. Métricas
* `violations_per_1000 = ((duplicate_effects + invalid_stock) / requested) * 1000`
* `latency_p95_ms`: latencia percentil 95 por corrida.
* `sync_s`: tiempo estimado de sincronización tras el corte.
