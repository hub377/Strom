//go:build !linux && !darwin

package fsapi

// Other OSes: the 2 s signature poll alone (DESIGN §15.2).
func newWatchBackend(emit func(string)) watchBackend {
	return newPollBackend(emit, 0)
}
