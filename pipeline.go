package main

import (
	"bufio"
	"encoding/json"
	"os"
	"sync"
)

// ProcessPipeline usa um worker pool + channels (fan-out/fan-in)
func ProcessPipeline(files []string, numWorkers int) *Report {
	jobs := make(chan string, len(files))
	results := make(chan ProcessResult, 1000)
	report := NewReport()

	// --- Workers (fan-out) ---
	var wgWorkers sync.WaitGroup
	for i := 0; i < numWorkers; i++ {
		wgWorkers.Add(1)
		go func() {
			defer wgWorkers.Done()

			for filename := range jobs {
				file, err := os.Open(filename)
				if err != nil {
					continue
				}

				scanner := bufio.NewScanner(file)
				for scanner.Scan() {
					line := scanner.Text()

					var event Event
					if err := json.Unmarshal([]byte(line), &event); err != nil {
						results <- ProcessResult{Err: err}
					} else {
						results <- ProcessResult{Event: event}
					}
				}
				file.Close()
			}
		}()
	}

	// --- Aggregator (fan-in) ---
	done := make(chan struct{})
	go func() {
		for res := range results {
			if res.Err != nil {
				report.AddError() // sem lock: só esta goroutine escreve
			} else {
				report.AddEvent(res.Event)
			}
		}
		close(done)
	}()

	// --- Coordenação ---
	for _, f := range files {
		jobs <- f
	}
	close(jobs)      // não há mais arquivos pra processar
	wgWorkers.Wait() // espera todos os workers terminarem de ler e enviar
	close(results)   // não há mais resultados chegando
	<-done           // espera o agregador esvaziar o canal

	return report
}