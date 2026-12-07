//go:build !darwin && !linux

package fsapi

import (
	"os"
	"time"
)

// ruleDateAdded falls back to the modification time.
func ruleDateAdded(fi os.FileInfo) time.Time { return fi.ModTime() }

// ruleChangeTime falls back to the modification time.
func ruleChangeTime(fi os.FileInfo) time.Time { return fi.ModTime() }
