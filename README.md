# VET-NEXUS - Grupo G2

Módulo Inventario seguro de VET-NEXUS, una plataforma ficticia para una veterinaria con dos sedes. Maneja lotes, reservas y consumos, y evita que un reintento descuente dos veces. Todos los datos son inventados.

## Estructura

| Ruta | Contenido |
|---|---|
| `stock-go/engine.go` | Motor de inventario: lotes, reservas FEFO, consumos y claves únicas |
| `stock-go/workload.go` | Generador de la carga: 500 solicitudes por semilla y corte |
| `stock-go/pilot.go` | Ejecución de las políticas y escritura de los CSV |
| `stock-go/*_test.go` | Pruebas del motor y del simulador |
| `experiments/g2/` | Protocolo, resultados del simulador y análisis en R |
| `contracts/openapi-v1.yaml` | Contrato de la API |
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

Análisis, desde la raíz del repositorio (necesita R con `dplyr`, `tidyr` y `ggplot2`):

```powershell
Rscript experiments/g2/analyze_g2.R
```

## Cómo leer los resultados

Son una prueba lógica del simulador, no el experimento final. La latencia y la sincronización aparecen como `NA` con motivo `NO_MEDIDO`, porque todavía no hay un servicio HTTP ni un enlace real entre sedes. La cantidad de duplicados de `BASE` depende de la pérdida de mensajes que supusimos: 2 % con enlace y 20 % durante el corte.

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
- Política FIFO y comparación con FEFO.
- Permisos por rol y topología de red.
