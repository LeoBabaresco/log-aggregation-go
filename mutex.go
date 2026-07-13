package main

import (
	"bufio"
	"encoding/json"
	"os"
	"sync"
)

// ProcessConcurrentMutex é igual ao Naive, mas usa as versões
// "Safe" do Report, protegidas por mutex
func ProcessConcurrentMutex(files []string) *Report {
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
					report.AddErrorSafe() // COM lock
				} else {
					report.AddEventSafe(event) // COM lock
				}
			}
		}(path)
	}

	wg.Wait()
	return report
}