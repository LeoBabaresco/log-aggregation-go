package main

import (
	"bufio"
	"encoding/json"
	"os"
	"sync"
)

// ProcessConcurrentNaive processa cada arquivo em uma goroutine separada,
// mas SEM proteção — isso vai causar race condition de propósito
func ProcessConcurrentNaive(files []string) *Report {
	report := NewReport()
	var wg sync.WaitGroup

	for _, path := range files {
		wg.Add(1)
		go func(filename string) {
			defer wg.Done()

			file, err := os.Open(filename)
			if err != nil {
				return
			}
			defer file.Close()

			scanner := bufio.NewScanner(file)
			for scanner.Scan() {
				line := scanner.Text()

				var event Event
				if err := json.Unmarshal([]byte(line), &event); err != nil {
					report.AddError() // SEM lock -> race
				} else {
					report.AddEvent(event) // SEM lock -> race
				}
			}
		}(path)
	}

	wg.Wait()
	return report
}