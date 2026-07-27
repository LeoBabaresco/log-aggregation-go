//go:build racedemo

package main

import (
	"fmt"
	"path/filepath"
	"testing"
)

// ---------------------------------------------------------------------
// Este arquivo só é compilado quando você passa a build tag "racedemo".
// Ele existe para um único propósito: PROVAR visualmente que
// ProcessConcurrentNaive tem uma race condition — exatamente o tipo de
// bug que o engenheiro júnior reintroduziu na história do desafio.
//
// Ele fica de fora da suíte normal de propósito. Se ele rodasse junto
// com "go test -race ./...", o detector de race ia sempre acusar essa
// função e derrubar a build inteira — o que não é o que você quer no
// dia a dia (você quer saber se o SEU código atual tem race, não ficar
// reprovando por causa de uma função que é intencionalmente insegura).
//
// Para ver a race acontecendo, rode:
//
//	go test -race -tags racedemo -run TestProcessConcurrentNaive_RaceDemo -v
//
// O go test vai IMPRIMIR "WARNING: DATA RACE" no terminal e terminar
// com FAIL — e é exatamente isso que se espera ver. Isso é a prova de
// que AddEvent/AddError (sem lock) não são seguros para uso concorrente,
// e por isso ProcessConcurrentNaive nunca deveria ir para produção.
// ---------------------------------------------------------------------

func TestProcessConcurrentNaive_RaceDemo(t *testing.T) {
	dir := t.TempDir()

	// Vários arquivos, cada um processado em sua própria goroutine,
	// todos escrevendo no MESMO *Report sem nenhuma proteção.
	var files []string
	for i := 0; i < 20; i++ {
		file := filepath.Join(dir, fmt.Sprintf("log_%03d.json", i))
		writeLines(t, file, []string{
			`{"event_type":"click","region":"us-east-1"}`,
			`{"event_type":"view","region":"eu-west-1"}`,
		})
		files = append(files, file)
	}

	// Este chamada, sob -race, deve disparar "WARNING: DATA RACE".
	report := ProcessConcurrentNaive(files)

	// Não fazemos asserts fortes aqui de propósito: o objetivo deste
	// teste não é validar o resultado (que pode até vir "certo" por
	// sorte em uma execução sem -race), e sim expor a race em si.
	t.Logf("Report final (pode estar corrompido por causa da race): %+v", report)
}
