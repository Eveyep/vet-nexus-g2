# VET-NEXUS - Grupo G2

Módulo Inventario seguro de VET-NEXUS, una plataforma ficticia para una veterinaria con dos sedes. Maneja lotes, reservas y consumos, y evita que un reintento descuente dos veces. Todos los datos son inventados.

## Estructura

| Ruta | Contenido |
|---|---|
| `stock-go/engine.go` | Motor de inventario: lotes, reservas FEFO, consumos y claves únicas |
| `stock-go/workload.go` | Generador de la carga: 500 solicitudes por semilla y corte |
| `stock-go/design.go` | Semillas, matriz, cargas y escenarios de la fase 2 |
| `stock-go/pilot.go` | Ejecución de las políticas y escritura de los CSV |
| `stock-go/*_test.go` | Pruebas del motor y del simulador |
| `experiments/g2/` | Protocolos, resultados del simulador y análisis en R |
| `experiments/g2/fase2/` | Matriz de 96 ejecuciones, cargas, plantillas y diccionario |
| `contracts/openapi-v1.yaml` | Contrato de la API |
| `contracts/examples-v1.json` | Respuestas simuladas de éxito y error |
| `fixtures/stock_seed.json` | Datos ficticios de lotes |
| `documents/` | Informes entregados |

## Cómo ejecutarlo

Pruebas y simulador (necesita Go y Git):

```powershell
cd stock-go
go test ./...
go run .
```

El simulador genera `raw_pilot.csv`, con una fila por ejecución, y `detalle_solicitudes.csv`, con una fila por solicitud. El detalle no se sube porque pesa unos 8 MB y se vuelve a generar igual con las mismas semillas.

Para volver a generar el plan de la fase 2, sin ejecutar ninguna política:

```powershell
go run . plan
```

Análisis de la prueba del simulador, desde la raíz del repositorio (necesita R con `dplyr`, `tidyr` y `ggplot2`):

```powershell
Rscript experiments/g2/analyze_g2.R
```

## Cómo leer los resultados

`raw_pilot.csv` usa las semillas 1 a 12 y el protocolo 1.0. El experimento de la fase 2 usa 12 semillas nuevas y el protocolo 2.0, y todavía no se ejecuta.

Los resultados son una prueba lógica del simulador, no el experimento final. La latencia y la sincronización aparecen como `NA` con motivo `NO_MEDIDO`, porque todavía no hay un servicio HTTP ni un enlace real entre sedes. La cantidad de duplicados de `BASE` depende de la pérdida de mensajes que supusimos: 2 % con enlace y 20 % durante el corte.

## Nombres del código y del diagrama de clases

| Diagrama | Código |
|---|---|
| Lote | `Lot` |
| Reserva | `Reservation` |
| Movimiento | `Movement` |
| CitaID | `AppointmentID` |
| Unidades | `QtyPhysical` |
| FechaCaducidad | `ExpiresAt` |

## Pendiente

- Servicio HTTP con base de datos por sede.
- Outbox y sincronización entre sedes.
- Ejecutar la comparación FIFO y FEFO.
- Ejecutor de las 96 pruebas con la cabecera del protocolo 2.0.
- Permisos por rol y topología de red.
