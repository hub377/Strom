package mind

import "strom/internal/store"

// Versioned stores of Strom Mind (PLAN AD-3): a damaged file is moved
// aside as <name>.corrupt-<timestamp> and its previous generation
// (<name>.bak) is used; a file from a newer Strom is used read-only and never
// overwritten. Version 1 is the first versioned format: roots.json files
// written before it have no version field and load unchanged; learn.json
// already carried "version": 1.
//
// learn.json is derived from file and folder names, so it keeps no previous
// generation: a copy must not outlive the purge of a folder set to Off
// (AD-5). A damaged learn.json starts over and is learned again.
var (
	rootsSpec = store.Spec{Name: "Strom Mind folders", Version: 1, Indent: true}
	learnSpec = store.Spec{Name: "Strom Mind learning", Version: 1, NoBackup: true}
)
