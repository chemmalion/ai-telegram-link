package handler

import (
	"context"
	"sync"

	"github.com/go-telegram/bot/models"
)

type threadKey struct {
	chatID  int64
	topicID int
}

type threadTicket struct {
	key      threadKey
	ready    chan struct{}
	released bool // guarded by Handler.threadQueuesMu
}

type threadQueue struct {
	busy    bool
	waiters []*threadTicket
}

func (h *Handler) reserveThread(key threadKey) *threadTicket {
	h.threadQueuesMu.Lock()
	defer h.threadQueuesMu.Unlock()

	if h.threadQueues == nil {
		h.threadQueues = make(map[threadKey]*threadQueue)
	}
	q := h.threadQueues[key]
	if q == nil {
		q = &threadQueue{}
		h.threadQueues[key] = q
	}
	t := &threadTicket{
		key:   key,
		ready: make(chan struct{}),
	}
	if !q.busy {
		q.busy = true
		close(t.ready)
	} else {
		q.waiters = append(q.waiters, t)
	}
	return t
}

func (h *Handler) waitTicket(ctx context.Context, t *threadTicket) bool {
	if ctx.Err() != nil {
		h.cancelOrReleaseTicket(t)
		return false
	}
	select {
	case <-t.ready:
		return true
	default:
	}
	select {
	case <-t.ready:
		return true
	case <-ctx.Done():
		h.cancelOrReleaseTicket(t)
		return false
	}
}

func (h *Handler) cancelOrReleaseTicket(t *threadTicket) {
	h.threadQueuesMu.Lock()
	defer h.threadQueuesMu.Unlock()

	if t.released {
		return
	}
	q := h.threadQueues[t.key]
	if q == nil {
		t.released = true
		return
	}
	for i, w := range q.waiters {
		if w == t {
			copy(q.waiters[i:], q.waiters[i+1:])
			q.waiters[len(q.waiters)-1] = nil
			q.waiters = q.waiters[:len(q.waiters)-1]
			t.released = true
			return
		}
	}
	// Ownership was already transferred to t concurrently; pass it on.
	h.releaseTicketLocked(t)
}

func (h *Handler) releaseTicket(t *threadTicket) {
	h.threadQueuesMu.Lock()
	defer h.threadQueuesMu.Unlock()
	h.releaseTicketLocked(t)
}

func (h *Handler) releaseTicketLocked(t *threadTicket) {
	if t.released {
		return
	}
	t.released = true
	q := h.threadQueues[t.key]
	if q == nil {
		return
	}
	if len(q.waiters) > 0 {
		next := q.waiters[0]
		q.waiters[0] = nil
		q.waiters = q.waiters[1:]
		close(next.ready)
		return
	}
	q.busy = false
	delete(h.threadQueues, t.key)
}

func (h *Handler) shouldReserveChatTicket(ctx context.Context, upd *models.Update) bool {
	if upd == nil || upd.CallbackQuery != nil || upd.Message == nil || upd.Message.From == nil {
		return false
	}
	msg := upd.Message
	if !h.isAuthorized(msg.From.ID) {
		return false
	}
	if _, _, ok := h.parseCommand(msg); ok {
		return false
	}
	if msg.Text != "" {
		has, err := h.pending.Has(ctx, PendingKey{
			ChatID:  msg.Chat.ID,
			TopicID: msg.MessageThreadID,
			UserID:  msg.From.ID,
		})
		if err != nil || has {
			return false
		}
	}
	text := msg.Text
	if text == "" {
		text = msg.Caption
	}
	if text == "" && len(msg.Photo) == 0 && msg.Voice == nil && msg.Audio == nil {
		return false
	}
	if _, err := h.store.GetMappedProject(ctx, msg.Chat.ID, msg.MessageThreadID); err != nil {
		return false
	}
	return true
}

// Dispatcher schedules incoming Telegram updates while preserving per-thread FIFO order
// for ChatGPT requests and allowing graceful drain on shutdown.
type Dispatcher struct {
	h  *Handler
	wg sync.WaitGroup
}

// NewDispatcher creates a Dispatcher bound to h for long-polling update delivery.
func NewDispatcher(h *Handler) *Dispatcher {
	return &Dispatcher{h: h}
}

// Dispatch reserves per-thread FIFO slots synchronously for ChatGPT requests and
// runs update handling asynchronously in a tracked goroutine.
func (d *Dispatcher) Dispatch(ctx context.Context, upd *models.Update) {
	if d == nil || d.h == nil {
		return
	}
	var ticket *threadTicket
	if d.h.shouldReserveChatTicket(ctx, upd) {
		ticket = d.h.reserveThread(threadKey{
			chatID:  upd.Message.Chat.ID,
			topicID: upd.Message.MessageThreadID,
		})
	}
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		d.h.handleUpdate(ctx, upd, ticket)
	}()
}

// Wait blocks until all dispatched update goroutines finish.
func (d *Dispatcher) Wait() {
	if d == nil {
		return
	}
	d.wg.Wait()
}
