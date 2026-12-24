package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const orderSeed = 2026

func gitCommit() string {
	out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return NotAvailable
	}
	commit := strings.TrimSpace(string(out))
	status, err := exec.Command("git", "status", "--porcelain", "--", ".").Output()
	if err != nil || len(status) > 0 {
		commit += "-modificado"
	}
	return commit
}

func runPilot() error {
	envHash, err := hashObj([]string{runtime.Version(), runtime.GOOS, runtime.GOARCH})
	if err != nil {
		return err
	}
	var summaries []RunSummary
	var details []RequestDetail
	for _, plan := range BuildPlan(orderSeed, PilotSeeds()) {
		summary, detail, err := ExecuteRun(plan, BuildWorkload(plan.Seed, plan.OutageS))
		if err != nil {
			return err
		}
		summaries = append(summaries, summary)
		details = append(details, detail...)
	}

	outDir := filepath.Join("..", "experiments", "g2")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	summaryPath := filepath.Join(outDir, "raw_pilot.csv")
	if err := WriteCSV(summaryPath, summaryHeader, SummaryRecords(summaries, gitCommit(), envHash[:12])); err != nil {
		return err
	}
	detailPath := filepath.Join(outDir, "detalle_solicitudes.csv")
	if err := WriteCSV(detailPath, detailHeader, DetailRecords(details)); err != nil {
		return err
	}
	fmt.Printf("Generado %s con %d filas.\n", summaryPath, len(summaries))
	fmt.Printf("Generado %s con %d filas.\n", detailPath, len(details))
	return nil
}

func main() {
	command := "piloto"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}

	var err error
	switch command {
	case "piloto":
		err = runPilot()
	case "plan":
		err = WriteDesign(filepath.Join("..", "experiments", "g2", "fase2"))
	default:
		err = fmt.Errorf("comando desconocido %q, use piloto o plan", command)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
