package migration

import (
	"errors"
	"slices"
	"strings"
)

var (
	errOwnership      = errors.New("DHCP/DNS section is not owned")
	errIdentity       = errors.New("cannot change DHCP/DNS section identity")
	errSuffixMismatch = errors.New("local DNS suffixes differ")
)

type Plan struct {
	Version int      `json:"version"`
	Counts  Counts   `json:"counts"`
	Changes []Change `json:"changes"`
}
type Counts struct {
	Create    int `json:"create"`
	Update    int `json:"update"`
	Delete    int `json:"delete"`
	Unchanged int `json:"unchanged"`
}
type Change struct {
	Op     string  `json:"op"`
	ID     string  `json:"id"`
	Before *Record `json:"before,omitempty"`
	After  *Record `json:"after,omitempty"`
}

// BuildPlan validates the full resulting cohort before returning any changes.
// Rows omitted from desired and delete remain in the projection.
func BuildPlan(desired Desired, baseline Baseline) (Plan, error) {
	d, err := normalizeDesired(desired)
	if err != nil {
		return Plan{}, err
	}
	b, err := normalizeBaseline(baseline)
	if err != nil {
		return Plan{}, err
	}
	if d.LocalDNSSuffix != b.LocalDNSSuffix {
		return Plan{}, errSuffixMismatch
	}

	rows := make(map[string]BaselineRecord, len(b.Records))
	for _, row := range b.Records {
		rows[row.ID] = row
	}
	reserved := make(map[string]bool, len(b.UnmanagedIDs))
	for _, id := range b.UnmanagedIDs {
		reserved[id] = true
	}

	plan := Plan{Version: version, Changes: []Change{}}
	for _, next := range d.Records {
		if reserved[next.ID] {
			return Plan{}, errOwnership
		}
		if err := plan.put(rows, next); err != nil {
			return Plan{}, err
		}
	}
	for _, id := range d.Delete {
		row, exists := rows[id]
		if reserved[id] || (exists && !row.Owned) {
			return Plan{}, errOwnership
		}
		if exists {
			delete(rows, id)
			plan.Counts.Delete++
			plan.Changes = append(plan.Changes, Change{Op: "delete", ID: id, Before: &row.Record})
		}
	}

	projected := make([]Record, 0, len(rows))
	for _, row := range rows {
		projected = append(projected, row.Record)
	}
	if err := validateRecords(projected, d.LocalDNSSuffix); err != nil {
		return Plan{}, err
	}
	slices.SortFunc(plan.Changes, func(a, b Change) int { return strings.Compare(a.ID, b.ID) })
	return plan, nil
}

func (p *Plan) put(rows map[string]BaselineRecord, next Record) error {
	previous, exists := rows[next.ID]
	if !exists {
		p.Counts.Create++
		p.Changes = append(p.Changes, Change{Op: "create", ID: next.ID, After: &next})
	} else {
		if !previous.Owned {
			return errOwnership
		}
		if previous.Type != next.Type || previous.MAC != next.MAC {
			return errIdentity
		}
		if sameRecord(previous.Record, next) {
			p.Counts.Unchanged++
			return nil
		}
		p.Counts.Update++
		p.Changes = append(p.Changes, Change{Op: "update", ID: next.ID, Before: &previous.Record, After: &next})
	}
	rows[next.ID] = BaselineRecord{Record: next, Owned: true}
	return nil
}

func sameRecord(a, b Record) bool {
	x, y := a.PublishDNS, b.PublishDNS
	a.PublishDNS, b.PublishDNS = nil, nil
	return a == b && (x == y || (x != nil && y != nil && *x == *y))
}
