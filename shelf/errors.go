package shelf

import "writer/config"

// NoBookError identifies a folder without book metadata.
type NoBookError struct{ Path string }

func (e *NoBookError) Error() string {
	return "shelf: no " + config.BookFile + " in " + e.Path
}
