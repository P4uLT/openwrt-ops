package migration

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	errUCI     = errors.New("unsupported DHCP/DNS configuration syntax")
	errOptions = errors.New("unsupported options in selected DHCP/DNS section")
)

type sectionPosition struct {
	kind  string
	index int
}

type selectedSection struct {
	position    sectionPosition
	name        string
	options     [4][2]string
	count       int
	unsupported bool
}

// SelectDHCP scans the whole UCI member before validating the selected rows.
// Header positions count all sections of that type, regardless of options.
func SelectDHCP(data []byte, pick SelectionFile) (Desired, error) {
	pick, err := normalizeSelection(pick)
	if err != nil {
		return Desired{}, err
	}
	wanted := make(map[sectionPosition]string, len(pick.Select))
	for _, selection := range pick.Select {
		wanted[sectionPosition{selection.Type, selection.Index}] = selection.ID
	}
	var found []selectedSection
	if err := scanDHCP(data, func(p sectionPosition) bool { return wanted[p] != "" }, func(s selectedSection) {
		found = append(found, s)
	}); err != nil {
		return Desired{}, err
	}
	if len(found) != len(wanted) {
		return Desired{}, errSelection
	}
	candidate := Desired{Version: version, LocalDNSSuffix: pick.LocalDNSSuffix, Records: make([]Record, 0, len(found))}
	for _, section := range found {
		r, err := section.record(wanted[section.position])
		if err != nil {
			return Desired{}, err
		}
		candidate.Records = append(candidate.Records, r)
	}
	candidate, err = normalizeDesired(candidate)
	if err != nil {
		return Desired{}, err
	}
	slices.SortFunc(candidate.Records, func(a, b Record) int { return strings.Compare(a.ID, b.ID) })
	return candidate, nil
}

// scanDHCP visits complete selected sections in source order. The caller must
// discard visited sections if a later statement is structurally invalid.
func scanDHCP(raw []byte, want func(sectionPosition) bool, visit func(selectedSection)) error {
	if !utf8.Valid(raw) {
		return errUCI
	}
	data := string(raw)
	indices := make(map[string]int)
	var current selectedSection
	var collecting, seenHeader bool
	for data != "" {
		line, rest, newline := strings.Cut(data, "\n")
		data = rest
		if newline {
			line = strings.TrimSuffix(line, "\r")
		}
		tokens, err := lexLine(line)
		if err != nil {
			return err
		}
		if len(tokens) == 0 {
			continue
		}
		switch tokens[0] {
		case "config":
			if len(tokens) < 2 || !uciID.MatchString(tokens[1]) || (len(tokens) == 3 && !uciID.MatchString(tokens[2])) {
				return errUCI
			}
			if collecting {
				visit(current)
			}
			seenHeader, collecting = true, false
			if kind := tokens[1]; supportedType(kind) {
				position := sectionPosition{kind, indices[kind]}
				indices[kind]++
				collecting = want(position)
				if collecting {
					current = selectedSection{position: position}
					if len(tokens) == 3 {
						current.name = tokens[2]
					}
				}
			}
		case "option", "list":
			if !seenHeader || len(tokens) != 3 || !uciID.MatchString(tokens[1]) {
				return errUCI
			}
			if collecting {
				current.addOption(tokens)
			}
		default:
			return errUCI
		}
	}
	if collecting {
		visit(current)
	}
	return nil
}

func (s *selectedSection) addOption(tokens []string) {
	if tokens[0] == "list" || s.count == len(s.options) {
		s.unsupported = true
		return
	}
	s.options[s.count] = [2]string{tokens[1], tokens[2]}
	s.count++
}

func (s *selectedSection) record(id string) (Record, error) {
	if s.unsupported {
		return Record{}, errOptions
	}
	r := Record{ID: id, Type: s.position.kind}
	seen := make(map[string]bool, s.count)
	for _, pair := range s.options[:s.count] {
		key, value := pair[0], pair[1]
		if value == "" || seen[key] {
			return Record{}, errOptions
		}
		seen[key] = true
		switch key {
		case "ip":
			r.IPv4 = value
		case "name":
			r.Name = value
		case "mac":
			if r.Type != "host" {
				return Record{}, errOptions
			}
			r.MAC = value
		case "dns":
			if r.Type != "host" || (value != "0" && value != "1") {
				return Record{}, errOptions
			}
			r.PublishDNS = new(value == "1")
		default:
			return Record{}, errOptions
		}
	}
	return r, nil
}

func lexLine(line string) ([]string, error) {
	// Reject control bytes, including bare CR. Tabs delimit tokens outside quotes.
	for i := range len(line) {
		b := line[i]
		if (b < ' ' && b != '\t') || b == 0x7f {
			return nil, errUCI
		}
	}
	var storage [3]string
	tokens := storage[:0]
	for {
		line = strings.TrimLeft(line, " \t")
		if line == "" || line[0] == '#' {
			return tokens, nil
		}
		if len(tokens) == len(storage) {
			return nil, errUCI
		}
		var token string
		var err error
		if line[0] == '\'' || line[0] == '"' {
			if len(tokens) == 0 {
				return nil, errUCI
			}
			token, line, err = quotedToken(line)
		} else {
			n := strings.IndexAny(line, " \t#")
			if n < 0 {
				n = len(line)
			}
			token, line = line[:n], line[n:]
			if strings.ContainsAny(token, "\\'\";") {
				return nil, errUCI
			}
		}
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, token)
	}
}

func quotedToken(line string) (string, string, error) {
	token, rest, ok := strings.Cut(line[1:], line[:1])
	if !ok || strings.ContainsRune(token, '\\') || (rest != "" && !strings.ContainsRune(" \t#", rune(rest[0]))) {
		return "", "", errUCI
	}
	return token, rest, nil
}
