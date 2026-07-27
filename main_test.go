package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// ---------------------------------------------------------------------
// Parte 1: Testes Unitários (A Base)
// ---------------------------------------------------------------------

// TestReportAddition testa AddEvent e AddError (versões SEM lock),
// verificando se os contadores e mapas ficam com os valores exatos esperados.
func TestReportAddition(t *testing.T) {
	report := NewReport()

	events := []Event{
		{EventType: "click", Region: "us-east-1"},
		{EventType: "click", Region: "us-east-1"},
		{EventType: "view", Region: "eu-west-1"},
		{EventType: "purchase", Region: "us-east-1"},
	}

	for _, e := range events {
		report.AddEvent(e)
	}

	report.AddError()
	report.AddError()

	// --- Contadores gerais ---
	if report.TotalEvents != len(events) {
		t.Errorf("TotalEvents = %d; esperado %d", report.TotalEvents, len(events))
	}

	if report.Errors != 2 {
		t.Errorf("Errors = %d; esperado 2", report.Errors)
	}

	// --- Mapa ByType ---
	wantByType := map[string]int{
		"click":    2,
		"view":     1,
		"purchase": 1,
	}
	for eventType, wantCount := range wantByType {
		if got := report.ByType[eventType]; got != wantCount {
			t.Errorf("ByType[%q] = %d; esperado %d", eventType, got, wantCount)
		}
	}
	if len(report.ByType) != len(wantByType) {
		t.Errorf("ByType tem %d chaves; esperado %d (mapa: %+v)", len(report.ByType), len(wantByType), report.ByType)
	}

	// --- Mapa ByRegion ---
	wantByRegion := map[string]int{
		"us-east-1": 3,
		"eu-west-1": 1,
	}
	for region, wantCount := range wantByRegion {
		if got := report.ByRegion[region]; got != wantCount {
			t.Errorf("ByRegion[%q] = %d; esperado %d", region, got, wantCount)
		}
	}
	if len(report.ByRegion) != len(wantByRegion) {
		t.Fatalf("ByRegion tem %d chaves; esperado %d (mapa: %+v)", len(report.ByRegion), len(wantByRegion), report.ByRegion)
	}
}

// TestReportConcurrency é o teste de estresse: dispara 1000 goroutines
// simultâneas usando as versões *Safe do Report e verifica que o
// resultado final é exatamente o esperado (sem race conditions).
//
// Rode com: go test -race -run TestReportConcurrency
func TestReportConcurrency(t *testing.T) {
	report := NewReport()

	const numGoroutines = 1000
	const eventsPerGoroutine = 5
	const errorsPerGoroutine = 2

	var wg sync.WaitGroup
	wg.Add(numGoroutines)

	for i := 0; i < numGoroutines; i++ {
		go func(id int) {
			defer wg.Done()

			for j := 0; j < eventsPerGoroutine; j++ {
				report.AddEventSafe(Event{
					EventType: "click",
					Region:    "us-east-1",
				})
			}

			for j := 0; j < errorsPerGoroutine; j++ {
				report.AddErrorSafe()
			}
		}(i)
	}

	wg.Wait()

	wantEvents := numGoroutines * eventsPerGoroutine
	wantErrors := numGoroutines * errorsPerGoroutine

	if report.TotalEvents != wantEvents {
		t.Errorf("TotalEvents = %d; esperado %d", report.TotalEvents, wantEvents)
	}
	if report.Errors != wantErrors {
		t.Errorf("Errors = %d; esperado %d", report.Errors, wantErrors)
	}
	if got := report.ByType["click"]; got != wantEvents {
		t.Errorf("ByType[\"click\"] = %d; esperado %d", got, wantEvents)
	}
	if got := report.ByRegion["us-east-1"]; got != wantEvents {
		t.Errorf("ByRegion[\"us-east-1\"] = %d; esperado %d", got, wantEvents)
	}
}

// ---------------------------------------------------------------------
// Parte 2: Testes de Tabela (Validando a Lógica de parsing/processamento)
// ---------------------------------------------------------------------

// Não existe uma função `parseLine` isolada no pacote: o parsing (json.Unmarshal)
// acontece embutido em cada versão de processamento. Por isso usamos
// ProcessSequential — a versão determinística e single-threaded — como alvo
// do table-driven test, escrevendo arquivos de log temporários para cada
// cenário e validando o Report resultante.
type processLineTestCase struct {
	name string   // nome do sub-teste
	log  []string // linhas do arquivo de log simulado

	wantTotalEvents int
	wantErrors      int
	wantByType      map[string]int
	wantByRegion    map[string]int
}

func TestProcessLine(t *testing.T) {
	tests := []processLineTestCase{
		{
			name: "linha valida unica",
			log: []string{
				`{"event_type":"click","region":"us-east-1"}`,
			},
			wantTotalEvents: 1,
			wantErrors:      0,
			wantByType:      map[string]int{"click": 1},
			wantByRegion:    map[string]int{"us-east-1": 1},
		},
		{
			name: "multiplas linhas validas de tipos diferentes",
			log: []string{
				`{"event_type":"click","region":"us-east-1"}`,
				`{"event_type":"view","region":"eu-west-1"}`,
				`{"event_type":"click","region":"eu-west-1"}`,
			},
			wantTotalEvents: 3,
			wantErrors:      0,
			wantByType:      map[string]int{"click": 2, "view": 1},
			wantByRegion:    map[string]int{"us-east-1": 1, "eu-west-1": 2},
		},
		{
			name: "linha invalida (json malformado) conta como erro",
			log: []string{
				`this is not valid json`,
			},
			wantTotalEvents: 0,
			wantErrors:      1,
			wantByType:      map[string]int{},
			wantByRegion:    map[string]int{},
		},
		{
			name: "mix de linhas validas e invalidas",
			log: []string{
				`{"event_type":"purchase","region":"sa-east-1"}`,
				`not json at all`,
				`{"event_type":"login","region":"ap-southeast-2"}`,
				`{"broken json`,
			},
			wantTotalEvents: 2,
			wantErrors:      2,
			wantByType:      map[string]int{"purchase": 1, "login": 1},
			wantByRegion:    map[string]int{"sa-east-1": 1, "ap-southeast-2": 1},
		},
		{
			name:            "arquivo vazio",
			log:             []string{},
			wantTotalEvents: 0,
			wantErrors:      0,
			wantByType:      map[string]int{},
			wantByRegion:    map[string]int{},
		},
		{
			name: "json valido mas com campos vazios",
			log: []string{
				`{"event_type":"","region":""}`,
			},
			wantTotalEvents: 1,
			wantErrors:      0,
			wantByType:      map[string]int{"": 1},
			wantByRegion:    map[string]int{"": 1},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			logFile := filepath.Join(dir, "test_log.json")

			f, err := os.Create(logFile)
			if err != nil {
				t.Fatalf("falha ao criar arquivo de log temporario: %v", err)
			}
			for _, line := range tc.log {
				if _, err := fmt.Fprintln(f, line); err != nil {
					t.Fatalf("falha ao escrever linha no arquivo temporario: %v", err)
				}
			}
			f.Close()

			report := ProcessSequential([]string{logFile})

			if report.TotalEvents != tc.wantTotalEvents {
				t.Errorf("TotalEvents = %d; esperado %d", report.TotalEvents, tc.wantTotalEvents)
			}
			if report.Errors != tc.wantErrors {
				t.Errorf("Errors = %d; esperado %d", report.Errors, tc.wantErrors)
			}

			for eventType, wantCount := range tc.wantByType {
				if got := report.ByType[eventType]; got != wantCount {
					t.Errorf("ByType[%q] = %d; esperado %d", eventType, got, wantCount)
				}
			}
			if len(report.ByType) != len(tc.wantByType) {
				t.Errorf("ByType tem %d chaves; esperado %d (mapa: %+v)", len(report.ByType), len(tc.wantByType), report.ByType)
			}

			for region, wantCount := range tc.wantByRegion {
				if got := report.ByRegion[region]; got != wantCount {
					t.Errorf("ByRegion[%q] = %d; esperado %d", region, got, wantCount)
				}
			}
			if len(report.ByRegion) != len(tc.wantByRegion) {
				t.Errorf("ByRegion tem %d chaves; esperado %d (mapa: %+v)", len(report.ByRegion), len(tc.wantByRegion), report.ByRegion)
			}
		})
	}
}

// TestProcessSequentialMultiplosArquivos garante que os totais são
// corretamente agregados quando há mais de um arquivo de log.
func TestProcessSequentialMultiplosArquivos(t *testing.T) {
	dir := t.TempDir()

	file1 := filepath.Join(dir, "log_001.json")
	file2 := filepath.Join(dir, "log_002.json")

	writeLines(t, file1, []string{
		`{"event_type":"click","region":"us-east-1"}`,
		`invalid`,
	})
	writeLines(t, file2, []string{
		`{"event_type":"view","region":"eu-west-1"}`,
		`{"event_type":"view","region":"eu-west-1"}`,
	})

	report := ProcessSequential([]string{file1, file2})

	if report.TotalEvents != 3 {
		t.Errorf("TotalEvents = %d; esperado 3", report.TotalEvents)
	}
	if report.Errors != 1 {
		t.Errorf("Errors = %d; esperado 1", report.Errors)
	}
	if report.ByType["view"] != 2 {
		t.Errorf("ByType[\"view\"] = %d; esperado 2", report.ByType["view"])
	}
}

// TestProcessSequentialArquivoInexistente garante que um arquivo que não
// existe é simplesmente ignorado (skip), sem panic e sem quebrar o processamento
// dos demais arquivos.
func TestProcessSequentialArquivoInexistente(t *testing.T) {
	dir := t.TempDir()
	validFile := filepath.Join(dir, "valid.json")
	writeLines(t, validFile, []string{
		`{"event_type":"login","region":"us-east-1"}`,
	})

	missingFile := filepath.Join(dir, "nao_existe.json")

	report := ProcessSequential([]string{missingFile, validFile})

	if report.TotalEvents != 1 {
		t.Errorf("TotalEvents = %d; esperado 1 (arquivo inexistente deveria ser ignorado)", report.TotalEvents)
	}
	if report.Errors != 0 {
		t.Errorf("Errors = %d; esperado 0", report.Errors)
	}
}

// writeLines é um helper de teste para escrever linhas em um arquivo.
func writeLines(t *testing.T, path string, lines []string) {
	t.Helper()

	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("falha ao criar arquivo %s: %v", path, err)
	}
	defer f.Close()

	for _, line := range lines {
		if _, err := fmt.Fprintln(f, line); err != nil {
			t.Fatalf("falha ao escrever em %s: %v", path, err)
		}
	}
}
