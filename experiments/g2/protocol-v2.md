# Protocolo estadístico G2 (VET-NEXUS)

- **Versión:** 2.0
- **Fecha:** 24/12/2026
- **Autores:** Evelyn Yépez, Evelyn Pin, Jerry Serna, Johan Castillo, Kevin Chávez y Omar Caguana
- **Versión estable:** etiqueta `protocolo-v2.0` del repositorio
- **Anterior:** `protocol-v1.md`, que se conserva sin cambios

Datos ficticios y laboratorio aislado. Ninguna política se ha ejecutado con las 12 semillas de este protocolo.

## 1. Objetivo e hipótesis

Comprobar si la clave única por operación cambia la tasa de descuentos duplicados.

- **Medida principal:** `1000 * duplicate_effects / requested`, en duplicados por 1.000 solicitudes.
- **D:** tasa con `IDEMPOTENT` menos tasa con `BASE`, dentro de cada par.
- **Comparación principal:** media de D por semilla en los cortes de 30, 120 y 300 s.
- **H0:** la media de D es 0. **H1:** la media de D es distinta de 0.
- **Cambio mínimo importante:** 5 duplicados por 1.000 solicitudes.
- **Nivel de significación:** 0,05, dos colas.

## 2. Diseño

| Elemento | Decisión |
|---|---|
| `BASE` | Simulador aislado que no revisa si la operación o la reserva ya se usaron |
| `IDEMPOTENT` | Revisa `site_id` + `operation_id` + contenido. Repetido igual: 200. Contenido distinto: 409 |
| Cortes | 0, 30, 120 y 300 s |
| Semillas | 1246, 1641, 2495, 4727, 5081, 5215, 5826, 6200, 6773, 8591, 8850 y 9397 |
| Sorteo de semillas | Generador de Go con semilla 20261224, entre 1000 y 9999, sin repetir |
| Sorteo del orden | Generador de Go con semilla 20261225. En cada corte, 6 pares empiezan con `BASE` y 6 con `IDEMPOTENT` |
| Total | 48 pares y 96 ejecuciones, en 6 sesiones de 16 |
| Unidad de inferencia | Semilla, n = 12 |

Archivos en `fase2/`: `matriz_ejecuciones.csv`, `workload.csv`, `estado_inicial.json` y `diccionario.csv`. Se reconstruyen con `go run . plan` desde `stock-go`.

`workload_sha256` es la huella SHA-256 de las 500 filas de cada carga en `workload.csv`, sin encabezado, con saltos de línea LF.

## 3. Condiciones de cada ejecución

1. Restablecer la base con `estado_inicial.json` y crear las reservas de la carga.
2. Comprobar la huella de la carga y del estado inicial.
3. Calentar el servicio 30 s con solicitudes ajenas a la carga y volver a restablecer la base.
4. Ventana de 600 s: envío del segundo 0 al 499, corte desde el segundo 60 y espera hasta el 600.
5. Corte de 0 s: misma ventana y misma carga, con el enlace activo. El tramo de referencia es del segundo 60 al 180, igual que en el corte de 120 s.

Carga: 500 solicitudes autorizadas, 1 por segundo, cantidades de 1 a 3, hasta 2 reintentos a los 5 s y 1.500 unidades por sede. Pérdida supuesta: 2 % con enlace y 20 % durante el corte, mitad al ir y mitad al volver.

Si falta la respuesta de G1, `appointment_id` se toma de `workload.csv` y las respuestas de `contracts/examples-v1.json`. Se anota en `errores.csv` como respuesta simulada.

## 4. Umbrales

| Regla | Valor |
|---|---|
| Tiempo de espera del cliente | 2 s |
| Duración real del corte | Máximo 2 s de diferencia con lo previsto |
| Solicitudes enviadas | 500 de 500 |
| Convergencia | 0 eventos pendientes en las dos sedes durante 5 revisiones seguidas, una por segundo |
| Límite de convergencia | Fin de la ventana. Después: `NA` con `NO_CONVERGE` |
| Semillas mínimas para el contraste | 10 con sus tres pares con corte |

## 5. Fallos, faltantes y exclusiones

| Caso | Regla |
|---|---|
| Falla del sistema evaluado (5xx, sin respuesta, no converge) | Se conserva y cuenta. No se repite |
| Falla del instrumento (equipo, generador de carga, reloj o corte fuera de umbral) | Se repite el par completo una sola vez, en el mismo orden. Los intentos originales se guardan |
| El par repetido vuelve a fallar | Par faltante. Esa semilla sale del análisis principal y se informa |
| Denegación 401 o 403 | Va en `denied`, fuera de `requested`. Se investiga y se anota |
| Rechazo correcto 409 | Va en `rejected_ok` |
| Resultado raro o desfavorable | Nunca es motivo para excluir |

La decisión de repetir se toma antes de calcular la tasa y la aprueba alguien que no ejecutó la prueba.

## 6. Análisis

1. Por política y corte: ejecuciones y pares válidos, media, desviación estándar, mediana, rango intercuartílico, mínimo y máximo.
2. **Efecto:** media de D con IC del 95 % por t pareada (11 grados de libertad).
3. **Contraste:** permutación pareada exacta. Se cambia el signo de D en las 4.096 combinaciones de las 12 semillas.
4. **Complemento:** IC bootstrap percentil con 10.000 remuestreos de semillas completas (semilla 2026).
5. **Por corte:** media de D e IC del 95 %, incluido el de 0 s. Son complementarios y no llevan prueba.
6. **Secundarias:** violaciones del saldo, diferencia de saldo, p95 y convergencia, con el mismo cálculo de D y sin prueba.

**Supuestos.** Las semillas son independientes por el sorteo. Se revisan las D con un gráfico de puntos y uno cuantil-cuantil. Si la asimetría pasa de 1 en valor absoluto, o una D queda a más de 3 rangos intercuartílicos de los cuartiles, el IC principal será bootstrap-t. Se mostrarán los dos.

**Si todas las D son iguales,** no se informa IC, porque no hay variación para estimarlo. **Si hay cero duplicados en las dos políticas,** no se concluye que sean iguales. Se prepara una carga con más pérdida, en otra versión del protocolo.

| IC del 95 % de la media de D | Lectura |
|---|---|
| Todo por debajo de -5 | Mejora detectable y útil |
| Por debajo de 0, pero incluye -5 o queda sobre -5 | Mejora detectable, utilidad no asegurada |
| Incluye 0 | Sin evidencia suficiente de diferencia |
| Todo por encima de 0 | La política evaluada empeora la tasa |

## 7. Figuras previstas

1. Pares unidos por una línea, con un panel por corte. Eje Y: duplicados por 1.000 solicitudes.
2. D por corte con cada punto, la media, su IC, la línea de 0 y la de -5.
3. Convergencia por corte, con los `NO_CONVERGE` marcados aparte.

Los pares faltantes se escriben en el pie de cada figura.

## 8. Comparación complementaria FIFO y FEFO

- **Escenario:** 90 días, 3 lotes iniciales y uno nuevo cada 5 días, de 18 a 28 unidades y vida de 7 a 45 días. Demanda de 0 a 10 unidades diarias.
- **Pares:** 12, con las mismas semillas. Los dos métodos leen `escenarios_fifo_fefo.csv`. Son 24 ejecuciones lógicas aparte de las 96.
- **Orden del día:** se retiran los vencidos, entra el lote y se atiende la demanda.
- **Medidas:** `100 * unidades vencidas / unidades demandadas` y `100 * unidades desatendidas / unidades demandadas`.
- **Análisis:** diferencia FEFO menos FIFO, media e IC del 95 %. Es descriptivo y no lleva prueba.
- Los lotes que siguen vigentes el día 89 no cuentan como pérdida. Se informa cuántas unidades quedan.

## 9. Cambios

| Versión | Fecha | Cambio |
|---|---|---|
| 1.0 | 24/12/2026 | Protocolo de la fase 1 |
| 2.0 | 24/12/2026 | Semillas nuevas, IC por t pareada, cambio mínimo, umbrales, reglas de fallo, `errores.csv` ampliado y diseño FIFO/FEFO |

Si el piloto obliga a cambiar algo, se conserva esta versión, se justifica el cambio y se fija otra antes del ensayo principal.
