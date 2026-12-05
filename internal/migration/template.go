package migration

import (
	"encoding/json"
	"fmt"
)

// TemplateBackup lists selectable sections without copying any option values
// into the skeleton. Suffix choice and cohort validation remain import steps.
func TemplateBackup(archive string) (SelectionFile, error) {
	data, err := readDHCP(archive)
	if err != nil {
		return SelectionFile{}, err
	}
	skeleton := SelectionFile{Version: version}
	err = scanDHCP(data, func(sectionPosition) bool { return true }, func(s selectedSection) {
		const probeID = "candidate"
		r, err := s.record(probeID)
		if err != nil {
			return
		}
		// Use the shortest possible suffix to check the record without assuming
		// the operator's suffix. No probe value is written to the template.
		if _, err := normalizeRecord(r, "x", true); err != nil {
			return
		}
		id := s.name
		if id == "" {
			id = fmt.Sprintf("@%s[%d]", s.position.kind, s.position.index)
		}
		skeleton.Select = append(skeleton.Select, Selection{Type: s.position.kind, Index: s.position.index, ID: "<set id for " + id + ">"})
	})
	if err != nil {
		return SelectionFile{}, err
	}
	if len(skeleton.Select) == 0 {
		return SelectionFile{}, errSelection
	}
	// Check that the generated file fits the selection input limit, including
	// the publisher's indentation and trailing newline.
	encoded, err := json.MarshalIndent(skeleton, "", "  ")
	if err != nil || len(encoded) >= maxDocumentBytes {
		return SelectionFile{}, errDocument
	}
	return skeleton, nil
}
