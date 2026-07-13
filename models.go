package main

import "sync"

// Event representa um evento de log individual
type Event struct {
	EventType string `json:"event_type"`
	Region    string `json:"region"`
}

// Report acumula as estatísticas de todos os eventos processados
type Report struct {
	TotalEvents int
	ByType      map[string]int
	ByRegion    map[string]int
	Errors      int
	mu          sync.Mutex
}

// NewReport cria um Report vazio, já com os mapas inicializados
func NewReport() *Report {
	return &Report{
		ByType:   make(map[string]int),
		ByRegion: make(map[string]int),
	}
}

// AddEvent adiciona um evento SEM proteção de lock
func (r *Report) AddEvent(e Event) {
	r.TotalEvents++
	r.ByType[e.EventType]++
	r.ByRegion[e.Region]++
}

// AddError incrementa o contador de erros SEM proteção de lock
func (r *Report) AddError() {
	r.Errors++
}

// AddEventSafe adiciona um evento COM proteção de lock
func (r *Report) AddEventSafe(e Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.AddEvent(e)
}

// AddErrorSafe incrementa o contador de erros COM proteção de lock
func (r *Report) AddErrorSafe() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.AddError()
}

// ProcessResult carrega o resultado de processar UMA linha:
// ou um Event válido, ou um erro
type ProcessResult struct {
	Event Event
	Err   error
}