package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// ---------------------------------------------------------------------
// Testes para as versões concorrentes "seguras" do processamento:
// ProcessConcurrentMutex e ProcessPipeline.
//
// Ambas devem produzir exatamente o mesmo resultado que ProcessSequential
// para a mesma entrada — a única diferença é a estratégia de concorrência.
// Rode com -race para confirmar que nenhuma delas tem data races:
//
//	go test -race -v -run "TestProcessConcurrentMutex|TestProcessPipeline"
// ---------------------------------------------------------------------

// setupLogFiles cria N arquivos de log temporários com conteúdo conhecido
// e devolve os paths junto com os totais esperados, para reaproveitar entre
// os testes de ProcessConcurrentMutex e ProcessPipeline.
func setupLogFiles(t *testing.T, dir string) (files []string, wantEvents, wantErrors int, wantByType, wantByRegion map[string]int) {
	t.Helper()

	// Arquivo 1: 3 eventos válidos + 1 linha inválida
	file1 := filepath.Join(dir, "log_001.json")
	writeLines(t, file1, []string{
		`{"event_type":"click","region":"us-east-1"}`,
		`{"event_type":"view","region":"eu-west-1"}`,
		`{"event_type":"click","region":"us-east-1"}`,
		`linha quebrada, nao e json`,
	})

	// Arquivo 2: 2 eventos válidos
	file2 := filepath.Join(dir, "log_002.json")
	writeLines(t, file2, []string{
		`{"event_type":"purchase","region":"sa-east-1"}`,
		`{"event_type":"login","region":"ap-southeast-2"}`,
	})

	// Arquivo 3: só linhas inválidas
	file3 := filepath.Join(dir, "log_003.json")
	writeLines(t, file3, []string{
		`{"broken`,
		`outra linha invalida`,
	})

	files = []string{file1, file2, file3}

	wantEvents = 5
	wantErrors = 3
	wantByType = map[string]int{
		"click":    2,
		"view":     1,
		"purchase": 1,
		"login":    1,
	}
	wantByRegion = map[string]int{
		"us-east-1":      2,
		"eu-west-1":      1,
		"sa-east-1":      1,
		"ap-southeast-2": 1,
	}
	return
}

func assertReport(t *testing.T, report *Report, wantEvents, wantErrors int, wantByType, wantByRegion map[string]int) {
	t.Helper()

	if report.TotalEvents != wantEvents {
		t.Errorf("TotalEvents = %d; esperado %d", report.TotalEvents, wantEvents)
	}
	if report.Errors != wantErrors {
		t.Errorf("Errors = %d; esperado %d", report.Errors, wantErrors)
	}

	for k, want := range wantByType {
		if got := report.ByType[k]; got != want {
			t.Errorf("ByType[%q] = %d; esperado %d", k, got, want)
		}
	}
	if len(report.ByType) != len(wantByType) {
		t.Errorf("ByType tem %d chaves; esperado %d (mapa: %+v)", len(report.ByType), len(wantByType), report.ByType)
	}

	for k, want := range wantByRegion {
		if got := report.ByRegion[k]; got != want {
			t.Errorf("ByRegion[%q] = %d; esperado %d", k, got, want)
		}
	}
	if len(report.ByRegion) != len(wantByRegion) {
		t.Errorf("ByRegion tem %d chaves; esperado %d (mapa: %+v)", len(report.ByRegion), len(wantByRegion), report.ByRegion)
	}
}

// TestProcessConcurrentMutex garante que a versão protegida por mutex
// produz o resultado correto quando vários arquivos são processados em
// paralelo (uma goroutine por arquivo).
func TestProcessConcurrentMutex(t *testing.T) {
	dir := t.TempDir()
	files, wantEvents, wantErrors, wantByType, wantByRegion := setupLogFiles(t, dir)

	report := ProcessConcurrentMutex(files)

	assertReport(t, report, wantEvents, wantErrors, wantByType, wantByRegion)
}

// TestProcessConcurrentMutex_ArquivoInexistente garante que um arquivo
// que não existe é ignorado, sem panic, também na versão concorrente.
func TestProcessConcurrentMutex_ArquivoInexistente(t *testing.T) {
	dir := t.TempDir()
	validFile := filepath.Join(dir, "valid.json")
	writeLines(t, validFile, []string{
		`{"event_type":"login","region":"us-east-1"}`,
	})

	missing := filepath.Join(dir, "nao_existe.json")

	report := ProcessConcurrentMutex([]string{missing, validFile})

	if report.TotalEvents != 1 {
		t.Errorf("TotalEvents = %d; esperado 1", report.TotalEvents)
	}
	if report.Errors != 0 {
		t.Errorf("Errors = %d; esperado 0", report.Errors)
	}
}

// TestProcessPipeline garante que a versão com worker pool + channels
// (fan-out/fan-in) produz o mesmo resultado que as demais versões,
// variando também o número de workers.
func TestProcessPipeline(t *testing.T) {
	workerCounts := []int{1, 3, 10}

	for _, numWorkers := range workerCounts {
		numWorkers := numWorkers
		t.Run(fmt.Sprintf("workers_%d", numWorkers), func(t *testing.T) {
			dir := t.TempDir()
			files, wantEvents, wantErrors, wantByType, wantByRegion := setupLogFiles(t, dir)

			report := ProcessPipeline(files, numWorkers)

			assertReport(t, report, wantEvents, wantErrors, wantByType, wantByRegion)
		})
	}
}

// TestProcessPipeline_MaisWorkersQueArquivos garante que pedir mais workers
// do que arquivos disponíveis não trava o pipeline (workers ociosos devem
// simplesmente terminar quando o canal `jobs` é fechado).
func TestProcessPipeline_MaisWorkersQueArquivos(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "log_001.json")
	writeLines(t, file, []string{
		`{"event_type":"click","region":"us-east-1"}`,
	})

	report := ProcessPipeline([]string{file}, 50) // 50 workers para 1 arquivo só

	if report.TotalEvents != 1 {
		t.Errorf("TotalEvents = %d; esperado 1", report.TotalEvents)
	}
}

// TestProcessPipeline_SemArquivos garante que o pipeline não trava
// (deadlock) quando a lista de arquivos é vazia.
func TestProcessPipeline_SemArquivos(t *testing.T) {
	report := ProcessPipeline([]string{}, 5)

	if report.TotalEvents != 0 || report.Errors != 0 {
		t.Errorf("esperado report vazio, obtido %+v", report)
	}
}

// TestConsistenciaEntreVersoes é um teste de "regressão de arquitetura":
// roda a MESMA entrada nas três versões (Sequential, Mutex, Pipeline) e
// garante que todas concordam no resultado final. Se alguém no futuro
// mudar a lógica de parsing/agregação em só uma das versões, este teste
// pega a divergência na hora.
func TestConsistenciaEntreVersoes(t *testing.T) {
	dir := t.TempDir()
	files, wantEvents, wantErrors, wantByType, wantByRegion := setupLogFiles(t, dir)

	seq := ProcessSequential(files)
	mtx := ProcessConcurrentMutex(files)
	pipe := ProcessPipeline(files, 4)

	for name, report := range map[string]*Report{
		"Sequential": seq,
		"Mutex":      mtx,
		"Pipeline":   pipe,
	} {
		t.Run(name, func(t *testing.T) {
			assertReport(t, report, wantEvents, wantErrors, wantByType, wantByRegion)
		})
	}
}

// garante que o compilador não reclame de import não usado caso os testes
// acima sejam ajustados no futuro para usar os.ReadFile, etc.
var _ = os.Getenv
