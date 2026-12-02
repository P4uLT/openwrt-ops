// Package manifest loads and validates the public firmware request.
package manifest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"unicode/utf8"
)

var ErrManifest = errors.New("invalid firmware manifest")

type ManifestRule interface {
	Check(map[string]json.RawMessage) error
}

type ruleFunc func(map[string]json.RawMessage) error

func (f ruleFunc) Check(data map[string]json.RawMessage) error { return f(data) }

type Validator struct {
	rules []ManifestRule
}

func NewValidator(rules ...ManifestRule) *Validator {
	return &Validator{rules: append([]ManifestRule(nil), rules...)}
}

func DefaultValidator() *Validator {
	return NewValidator(
		ruleFunc(checkFields), ruleFunc(checkIdentity), ruleFunc(checkVersion),
		ruleFunc(checkRootfs), ruleFunc(checkDefaults), ruleFunc(checkPackages),
		ruleFunc(checkUniquePackages),
	)
}

func (v *Validator) Validate(data map[string]json.RawMessage) error {
	for _, rule := range v.rules {
		if err := rule.Check(data); err != nil {
			return err
		}
	}
	return nil
}

func violation(message string) error { return fmt.Errorf("%w: %s", ErrManifest, message) }

func checkFields(data map[string]json.RawMessage) error {
	fields := [...]string{"distro", "version", "target", "profile", "rootfs_size_mb", "diff_packages", "packages"}
	if len(data) == len(fields) {
		for _, field := range fields {
			if _, ok := data[field]; !ok {
				return violation("expected exactly the public manifest fields")
			}
		}
		return nil
	}
	return violation("expected exactly the public manifest fields")
}

func checkIdentity(data map[string]json.RawMessage) error {
	for _, pair := range [...]struct{ field, want string }{
		{"distro", "openwrt"}, {"target", "bcm27xx/bcm2711"}, {"profile", "rpi-4"},
	} {
		var value string
		if json.Unmarshal(data[pair.field], &value) != nil || value != pair.want {
			return violation(pair.field + " does not match the first hardware target")
		}
	}
	return nil
}

var versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
var packagePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.+-]*$`)

func checkVersion(data map[string]json.RawMessage) error {
	var value string
	if json.Unmarshal(data["version"], &value) != nil || !versionPattern.MatchString(value) {
		return violation("version must have major.minor.patch form")
	}
	return nil
}

func checkRootfs(data map[string]json.RawMessage) error {
	var size int64
	if json.Unmarshal(data["rootfs_size_mb"], &size) != nil || size != 1024 {
		return violation("rootfs_size_mb must be the integer 1024")
	}
	return nil
}

func checkDefaults(data map[string]json.RawMessage) error {
	if !bytes.Equal(bytes.Trim(data["diff_packages"], " \t\r\n"), []byte("false")) {
		return violation("diff_packages must be false")
	}
	return nil
}

func checkPackages(data map[string]json.RawMessage) error {
	var names []string
	if json.Unmarshal(data["packages"], &names) != nil || len(names) == 0 {
		return violation("packages must be a non-empty array of names")
	}
	for _, name := range names {
		if !packagePattern.MatchString(name) {
			return violation("invalid package name")
		}
	}
	return nil
}

func checkUniquePackages(data map[string]json.RawMessage) error {
	var names []string
	if json.Unmarshal(data["packages"], &names) != nil {
		return violation("packages must be an array of names")
	}
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		if seen[name] {
			return violation("duplicate package names")
		}
		seen[name] = true
	}
	return nil
}

const maxManifestBytes = 1 << 20

type Loader struct {
	validator *Validator
}

func NewLoader(validator *Validator) *Loader {
	return &Loader{validator: validator}
}

func (l *Loader) Load(path string) (map[string]json.RawMessage, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, violation("cannot open manifest")
	}
	defer file.Close()

	body, err := io.ReadAll(io.LimitReader(file, maxManifestBytes+1))
	if err != nil {
		return nil, violation("cannot read manifest")
	}
	if len(body) > maxManifestBytes {
		return nil, violation("manifest exceeds 1 MiB")
	}
	if !utf8.Valid(body) {
		return nil, violation("manifest is not UTF-8")
	}

	data, err := decodeObject(body)
	if err != nil {
		return nil, err
	}
	if err := l.validator.Validate(data); err != nil {
		return nil, err
	}
	return data, nil
}

func decodeObject(body []byte) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, violation("expected a JSON object")
	}
	data := make(map[string]json.RawMessage)
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		if err != nil || !ok {
			return nil, violation("invalid JSON field")
		}
		if _, exists := data[name]; exists {
			return nil, violation("duplicate JSON field")
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, violation("invalid JSON value")
		}
		data[name] = value
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return nil, violation("invalid JSON object")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, violation("unexpected content after JSON object")
	}
	return data, nil
}
