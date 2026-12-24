# Protocolo del experimento G2 (VET-NEXUS)

Versión 1.0, borrador del 23/12/2026. Se congela con un commit antes del ensayo definitivo. Los datos son ficticios y el laboratorio está aislado.

## 1. Pregunta e hipótesis

Con la misma carga y cortes de 30, 120 y 300 segundos, ¿cambia la tasa media de descuentos duplicados por cada 1.000 solicitudes cuando el servicio usa una clave única por operación?

- D = tasa con `IDEMPOTENT` menos tasa con `BASE`, promediada por semilla en los tres cortes con interrupción.
- **H0:** la media de D es 0.
- **H1:** la media de D es distinta de 0.

La condición de 0 segundos es un control y se reporta aparte.

## 2. Diseño

| Elemento | Valor |
|---|---|
| Políticas (`treatment`) | `BASE` (sin deduplicación ni control de lo ya reservado, solo en simulador) e `IDEMPOTENT` (`site_id` + `operation_id` + hash del contenido) |
| Cortes (`outage_s`) | 0, 30, 120 y 300 s |
| Semillas | 1 a 12 |
| Total | 96 ejecuciones, 48 pares |
| Par | Dos ejecuciones con igual semilla y corte, una por política |
| Unidad de análisis | Semilla (n = 12) |
| Orden | Sorteado. En cada corte, 6 pares empiezan con `BASE` y 6 con `IDEMPOTENT` |

## 3. Carga y condiciones fijas

- 500 solicitudes de consumo autorizadas por ejecución, contando reintentos, a 1 por segundo.
- Ventana de 600 s. El corte empieza en el segundo 60.
- Cantidades de 1 a 3 unidades. Hasta 2 reintentos por operación, 5 s después de la pérdida.
- El reintento conserva `site_id`, `operation_id`, cantidad y contenido de la solicitud original.
- Pérdida de mensajes: 2 % con enlace y 20 % durante el corte; la mitad a la ida y la mitad a la vuelta. Son supuestos del simulador, por confirmar en el piloto.
- 1.500 unidades vigentes por sede y reservas creadas antes de empezar.
- Las dos políticas leen el mismo archivo de carga (`workload_sha256` igual en el par).
- Base reiniciada y 30 s de calentamiento antes de cada ejecución.

## 4. Medidas

- **Principal:** `1000 * duplicate_effects / requested`.
- `duplicate_effects`: movimientos físicos que exceden el primero para cada `site_id` + `operation_id`. Recibir un reintento no suma.
- `requested`: solicitudes autorizadas enviadas, incluidas las que se perdieron.
- **Secundarias:** `1000 * invalid_stock / requested`, `stock_diff_units`, `latency_p95_ms` y `sync_s`.
- `latency_p95_ms`: respuestas ordenadas de menor a mayor, posición `ceil(0.95 * n)`.
- `sync_s`: desde que vuelve el enlace hasta que no quedan eventos pendientes en ninguna sede.

## 5. Datos ausentes, fallos y exclusiones

- Un dato sin medir se escribe `NA` con su motivo en `missing_reason`: `SIN_CORTE`, `NO_CONVERGE`, `SIN_RESPUESTAS`, `NO_MEDIDO` o `FALLO_EQUIPO`.
- El 0 se escribe solo si se comprobó.
- 401 y 403 van en `denied`, fuera de `requested`. Si `denied` es mayor que 0, se revisa la ejecución y se anota en `errores.csv`.
- Un par se repite completo solo por `FALLO_EQUIPO`. La ejecución original se conserva.
- Ningún resultado se elimina por ser raro o desfavorable.

## 6. Análisis

1. Tablas y gráfico de pares por corte, con media, mediana y dispersión.
2. Media de D con IC del 95 % por bootstrap sobre las 12 semillas.
3. Prueba de permutación pareada de dos colas, nivel 0,05.
4. Resultados por corte como análisis secundario.

## 7. Prueba del simulador (24/12/2026)

`raw_pilot.csv` tiene 96 ejecuciones lógicas con las semillas 1 a 12. Sirve para comprobar la carga, el conteo y el análisis. No mide latencia ni sincronización, y no reemplaza el piloto con servicios reales. Las políticas comparadas y las reglas de análisis estaban escritas antes de generarla.

## 8. Cambios

| Versión | Fecha | Cambio |
|---|---|---|
| 1.0 (borrador) | 23/12/2026 | H1 pasa a dos colas, 12 semillas, carga igual en el par, orden sorteado y nueva definición de `duplicate_effects` |
| 1.0 (borrador) | 24/12/2026 | Se agrega `NO_MEDIDO`, se aclara qué no revisa `BASE` y se anota la prueba del simulador |
