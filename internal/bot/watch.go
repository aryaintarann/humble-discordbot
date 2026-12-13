package bot

// watcher turns poll results into up/down transitions.
type watcher struct {
	known, online bool
	fails         int
}

// observe reports true when the server flips. Going down needs two failed polls
// in a row, and the first settled state is silent so a bot restart announces nothing.
func (w *watcher) observe(online bool) bool {
	if online {
		w.fails = 0
	} else if w.fails++; w.fails < 2 {
		return false
	}
	changed := w.known && w.online != online
	w.known, w.online = true, online
	return changed
}
