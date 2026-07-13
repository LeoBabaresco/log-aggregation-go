package main

import (
	"bufio"
	"encoding/json"
	"os"
)

// ProcessSequential lê todos os arquivos, um de cada vez, sem concorrência
func ProcessSequential(files []string) *Report {
	report := NewReport()

	for _, path := range files {
		file, err := os.Open(path)
		if err != nil {
			continue // se não conseguir nem abrir o arquivo, pula pro próximo
		}

		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := scanner.Text()

			var event Event
			if err := json.Unmarshal([]byte(line), &event); err != nil {
				report.AddError()
			} else {
				report.AddEvent(event)
			}
		}

		file.Close()
	}

	return report
}