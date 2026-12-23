# VET-NEXUS - Grupo G2

Proyecto de gestión de inventario multi-sede con lotes, vencimientos, política FEFO, idempotencia y análisis estadístico de resiliencia ante cortes WAN.

## Estructura
* `stock-go/`: motor de inventario en Go, simulador piloto y pruebas unitarias/concurrencia.
* `experiments/g2/`: protocolo, dataset generado (`raw_pilot.csv`), script `analyze_g2.R` y gráficos.
* `fixtures/`: datos semilla en JSON (`stock_seed.json`).
* `contracts/`: especificación OpenAPI (`openapi-v1.yaml`).
* `auth-fastapi/`, `network/`, `tests/`, `documents/`: módulos de seguridad, redes, pruebas e informes.

## Ejecución rápida
```powershell
cd stock-go
go test -v ./...
go run .

2. Guarda **`README.md`** (`Ctrl + S`).
3. En el explorador izquierdo, haz clic en **`.gitignore`** (justo encima de `README.md`)[cite: 8], pega ahí las líneas de exclusión y guarda (`Ctrl + S`):

```gitignore
*.exe
*.out
.env
.Rhistory
.RData
