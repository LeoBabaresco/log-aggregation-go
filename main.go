package main

import (
	"fmt"
	"path/filepath"
	"time"
)

func main() {
	dir := "logs"

	fmt.Println("Gerando arquivos de teste...")
	if err := GenerateMockFiles(dir, 100, 10000); err != nil {
		panic(err)
	}

	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		panic(err)
	}
	fmt.Printf("Total de arquivos: %d\n\n", len(files))

	start := time.Now()
	r1 := ProcessSequential(files)
	fmt.Printf("Sequencial: %v | %+v\n", time.Since(start), r1)

	// start = time.Now()
	// r2 := ProcessConcurrentNaive(files)
	// fmt.Printf("Naive:      %v | %+v\n", time.Since(start), r2)

	start = time.Now()
	r3 := ProcessConcurrentMutex(files)
	fmt.Printf("Mutex:      %v | %+v\n", time.Since(start), r3)

	start = time.Now()
	r4 := ProcessPipeline(files, 10)
	fmt.Printf("Pipeline:   %v | %+v\n", time.Since(start), r4)
}