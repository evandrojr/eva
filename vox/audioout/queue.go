package audioout

import (
	"context"
	"log/slog"
	"sync"
)

// Item é uma mensagem agendada para reprodução. Maior prioridade toca primeiro.
type Item struct {
	Audio    []byte
	Priority int
	Label    string
}

// Queue ordena mensagens por prioridade e as reproduz em sequência.
type Queue struct {
	player Player
	logger *slog.Logger

	mu    sync.Mutex
	items []Item
}

// NewQueue cria uma fila associada a um player.
func NewQueue(player Player, logger *slog.Logger) *Queue {
	if logger == nil {
		logger = slog.Default()
	}
	return &Queue{player: player, logger: logger}
}

// Enqueue adiciona um item à fila.
func (q *Queue) Enqueue(item Item) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.items = append(q.items, item)
	return len(q.items)
}

// Len devolve a quantidade de itens pendentes.
func (q *Queue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.items)
}

// Drain reproduz todos os itens pendentes em ordem de prioridade.
func (q *Queue) Drain(ctx context.Context) error {
	for {
		q.mu.Lock()
		if len(q.items) == 0 {
			q.mu.Unlock()
			return nil
		}
		index := 0
		for i := 1; i < len(q.items); i++ {
			if q.items[i].Priority > q.items[index].Priority {
				index = i
			}
		}
		item := q.items[index]
		q.items = append(q.items[:index], q.items[index+1:]...)
		q.mu.Unlock()

		q.logger.Debug("reproduzindo item da fila", "rotulo", item.Label, "prioridade", item.Priority)
		if err := q.player.Play(ctx, item.Audio); err != nil {
			return err
		}
	}
}

// Stop interrompe a reprodução atual.
func (q *Queue) Stop() error { return q.player.Stop() }
