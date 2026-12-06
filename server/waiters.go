package server

import "slices"

type waiters []chan struct{}

func (w *waiters) add() chan struct{} {
	ch := make(chan struct{})
	*w = append(*w, ch)
	return ch
}

func (w *waiters) remove(ch chan struct{}) bool {
	if idx := slices.Index(*w, ch); idx >= 0 {
		*w = slices.Delete(*w, idx, idx+1)
		return true // Was waiting.
	}
	return false
}

func (w *waiters) wakeOne() {
	if len(*w) > 0 {
		close((*w)[0])
		*w = (*w)[1:]
	}
}

func (w *waiters) wakeAll() {
	for _, ch := range *w {
		close(ch)
	}
	*w = nil
}

func (inst *instance) pushAndWake(value []byte, priority float64) {
	inst.queue.Push(value, priority)
	inst.queueWaiters.wakeOne()
}

func (inst *instance) keyWaitersFor(key string) *waiters {
	ws, ok := inst.keyWaiters[key]
	if !ok {
		ws = &waiters{}
		inst.keyWaiters[key] = ws
	}
	return ws
}

func (inst *instance) wakeKey(key string) {
	if ws, ok := inst.keyWaiters[key]; ok {
		ws.wakeAll()
		delete(inst.keyWaiters, key)
	}
}

func (inst *instance) unwaitKey(key string, ch chan struct{}) {
	if ws, ok := inst.keyWaiters[key]; ok {
		ws.remove(ch)
		if len(*ws) == 0 {
			delete(inst.keyWaiters, key)
		}
	}
}
