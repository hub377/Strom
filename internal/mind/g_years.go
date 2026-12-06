package mind

import "strings"

// isBareYear reports whether name is only a four-digit year (1900–2099).
// Such a name is a year, never a customer, project, person or topic: the
// year rules link it as the year entity, and nothing else may create an
// entity of another type from it (junk entities, 1.2.0 backlog).
func isBareYear(name string) bool {
	name = strings.TrimSpace(name)
	return len(name) == 4 && isDigits(name) && (strings.HasPrefix(name, "19") || strings.HasPrefix(name, "20"))
}
