# 🚀 Motor de Agregação de Logs em Go — Da Síncrona ao Worker Pool

Projeto que simula um cenário real de auditoria: um job de agregação de logs que levava **45 minutos** para processar dados precisava ser otimizado. Este repositório demonstra, na prática, a evolução de uma solução sequencial até um pipeline concorrente idiomático em Go — incluindo a prova formal de uma *race condition* real com o Race Detector.

## 📌 O Problema

Um diretório recebe milhares de arquivos de log em JSON. É preciso lê-los, agregá-los em um relatório (contagem de eventos por tipo, por região, e erros de parsing) e entregar isso o mais rápido possível — sem sacrificar a correção dos dados.

## 🧠 As 4 Implementações

| # | Abordagem | O que demonstra |
|---|-----------|------------------|
| 1 | **Sequencial** | Baseline: processamento simples, um arquivo por vez, na goroutine principal |
| 2 | **Concorrente Ingênua** | Uma goroutine por arquivo, escrevendo direto no relatório compartilhado — **quebrada de propósito**, para expor uma *data race* |
| 3 | **Concorrente com Mutex** | Mesma arquitetura da (2), mas com `sync.Mutex` protegendo as seções críticas |
| 4 | **Worker Pool + Channels** | Pipeline *Fan-Out/Fan-In*: workers processam arquivos em paralelo e enviam resultados por *channel* para um único agregador — sem lock nenhum |

## 📊 Resultados (100 arquivos × 10.000 linhas)

| Implementação | Tempo | Dados Corretos? | `go run -race` |
|---|---|---|---|
| Sequencial | 7.43s | ✅ | ✅ Limpo |
| Concorrente Ingênua | — | ❌ *(crash / dados corrompidos)* | ❌ **DATA RACE detectada** |
| Mutex | 2.36s | ✅ | ✅ Limpo |
| Worker Pool (10 workers) | 1.95s | ✅ | ✅ Limpo |

**Ganho de performance:** Mutex é ~3.1x mais rápido que a baseline; o Worker Pool chega a ~3.8x mais rápido — e ainda supera o Mutex, por eliminar a contenção de lock nos pontos quentes do processamento.

## 🔥 A Prova da Race Condition

Rodando a versão ingênua com o detector oficial do Go:

```bash
go run -race .
```

O resultado expõe múltiplos avisos `WARNING: DATA RACE` apontando leituras e escritas concorrentes no mesmo endereço de memória — e, em algumas execuções, o programa chega a **crashar** com:

```
fatal error: concurrent map read and map write
```

Isso acontece porque `map`s em Go não são seguros para escrita concorrente, e um `contador++` não é uma operação atômica (é ler → somar → escrever em 3 passos). Sem sincronização, duas goroutines podem se sobrepor nesse processo e corromper o resultado — ou derrubar o processo inteiro.

## ✅ Suíte de Testes Automatizados

Depois que o código foi para produção, um "pequeno ajuste de performance" no `ProcessPipeline` reintroduziu uma race condition que corrompeu relatórios por um dia inteiro — e ninguém percebeu, porque não havia testes automatizados. Esta suíte existe para que isso nunca mais aconteça.

| Arquivo | Cobre |
|---|---|
| `main_test.go` | Testes unitários do `Report` (`AddEvent`/`AddError`), teste de stress com **1.000 goroutines** validando `AddEventSafe`/`AddErrorSafe`, e table-driven tests para o parsing de logs (JSON válido, malformado, arquivos vazios/inexistentes, múltiplos arquivos) |
| `processing_test.go` | Testes de integração das versões `ProcessConcurrentMutex` e `ProcessPipeline` (variando número de workers), casos de borda (mais workers que arquivos, lista vazia) e um teste de consistência que roda a mesma entrada nas 3 versões seguras e garante que todas concordam |
| `racedemo_test.go` | Teste isolado (build tag `racedemo`) que dispara a *data race* real do `ProcessConcurrentNaive` — prova visual do bug, propositalmente fora da suíte padrão para não quebrar o `go test -race` do dia a dia |

**Rodar a suíte normal (deve passar 100%, inclusive com o Race Detector):**

```bash
go test -race -cover ./...
```

**Ver a data race do `ProcessConcurrentNaive` acontecendo de propósito** (espera-se `FAIL` com `WARNING: DATA RACE` — isso é o comportamento esperado, não um bug):

```bash
go test -race -tags racedemo -run TestProcessConcurrentNaive_RaceDemo -v ./...
```



- **Goroutines & `sync.WaitGroup`** — paralelismo controlado com ciclo de vida limpo
- **Race Conditions** — identificação e prova formal via `-race`
- **`sync.Mutex`** — exclusão mútua e o trade-off da contenção de lock
- **Padrão Fan-Out/Fan-In** — Worker Pool com `channels`, seguindo o princípio do Go: *"Don't communicate by sharing memory; share memory by communicating"*
- **Gerenciamento de recursos** — pool de workers para evitar sobrecarregar o sistema com goroutines ilimitadas

## ▶️ Como rodar

```bash
go run .              # execução normal, compara as 4 abordagens
go run -race .         # execução com detector de race conditions
```

## 📂 Estrutura

```
.
├── main.go             # orquestra a geração de dados e executa as 4 abordagens
├── models.go           # structs Event, Report, ProcessResult
├── generator.go        # gera arquivos de log mock para teste
├── sequential.go       # Parte 1 — baseline síncrona
├── native.go           # Parte 2 — concorrência sem proteção (data race proposital)
├── mutex.go            # Parte 3 — concorrência protegida por Mutex
├── pipeline.go         # Parte 4 — Worker Pool + Channels (Fan-Out/Fan-In)
├── main_test.go         # testes unitários do Report + table-driven tests de parsing
├── processing_test.go   # testes de integração das versões Mutex e Pipeline
└── racedemo_test.go     # (build tag racedemo) demonstração isolada da data race
```

---

💡 Projeto desenvolvido para aprofundar domínio prático de concorrência em Go — indo além do "funciona", até entender *por que* funciona e *quando* cada abordagem vale a pena.
