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
