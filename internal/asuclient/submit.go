package asuclient

import (
	"bytes"
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/P4uLT/openwrt-ops/internal/asu"
	"github.com/P4uLT/openwrt-ops/internal/manifest"
)

// ErrSubmit marks a rejected submit: bad input, a failed contract
// check, or a definitive service refusal before acceptance.
var ErrSubmit = errors.New("ASU submit failed")

// ErrOutcomeUnknown marks a send whose acceptance could not be
// confirmed: the service may have consumed the request. It is never
// permission to resend.
var ErrOutcomeUnknown = errors.New("ASU submit outcome is unknown")

// submitPath is the build endpoint on the fixed origin.
const submitPath = "/api/v1/build"

// maxRequestBytes bounds the accepted request file (1 MiB).
const maxRequestBytes int64 = 1 << 20

// approvedDigestPattern accepts a 64-digit hex SHA-256, case-insensitive:
// the operator's approval is compared by value, not by typography.
var approvedDigestPattern = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

// submitFields are exactly the nine fields of a prepared request. Any
// other field — including service-supported custom fields like
// repositories or first-boot scripts — is rejected.
var submitFields = [...]string{
	"distro", "version", "target", "profile", "rootfs_size_mb",
	"diff_packages", "packages", "version_code", "filesystem",
}

// ValidSHA256 reports whether s is a 64-digit hexadecimal SHA-256.
func ValidSHA256(s string) bool {
	return approvedDigestPattern.MatchString(s)
}

func submitFailure(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrSubmit, fmt.Sprintf(format, args...))
}

func unknownOutcome(reason string) error {
	return fmt.Errorf("%w: %s", ErrOutcomeUnknown, reason)
}

// Submit validates one prepared request file against its approved digest
// and the supported RPi4 contract, then sends the exact validated bytes
// in one explicit POST against the fixed public origin. On acceptance it
// returns the service's build identifier. It never retries or polls. A
// lost or ambiguous response is reported as ErrOutcomeUnknown: the
// service may still have accepted the request.
func (c *Client) Submit(ctx context.Context, requestPath, approvedSHA256 string) (string, error) {
	if !ValidSHA256(approvedSHA256) {
		return "", submitFailure("the approved digest must be 64 hexadecimal digits")
	}
	if requestPath == "" {
		return "", submitFailure("request path is required")
	}

	// Preflight before opening: a FIFO would block the open until a
	// writer appears, and a device would be consumed. Only bounded
	// regular files are accepted.
	info, err := os.Stat(requestPath)
	if err != nil || !info.Mode().IsRegular() {
		return "", submitFailure("request must be an existing regular file")
	}
	file, err := os.Open(requestPath)
	if err != nil {
		return "", submitFailure("cannot open the request")
	}
	defer file.Close()
	// Recheck on the descriptor: the path may have been swapped between
	// the preflight and the open.
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", submitFailure("request is not a regular file")
	}

	body, err := io.ReadAll(io.LimitReader(file, maxRequestBytes+1))
	if err != nil {
		return "", submitFailure("cannot read the request")
	}
	if int64(len(body)) > maxRequestBytes {
		return "", submitFailure("request exceeds 1 MiB")
	}
	if !utf8.Valid(body) {
		return "", submitFailure("request is not UTF-8")
	}

	fields, err := decodeRequestObject(body)
	if err != nil {
		return "", submitFailure("request is not a single JSON object with unique fields")
	}
	if len(fields) != len(submitFields) {
		return "", submitFailure("request must contain exactly the nine prepared fields")
	}
	shared := make(map[string]json.RawMessage, 7)
	for _, name := range submitFields[:7] {
		raw, ok := fields[name]
		if !ok {
			return "", submitFailure("request is missing the field %s", name)
		}
		shared[name] = raw
	}
	if err := manifest.ValidateManifest(shared); err != nil {
		return "", submitFailure("request does not match the supported RPi4 manifest contract")
	}
	var versionCode, filesystem string
	if json.Unmarshal(fields["version_code"], &versionCode) != nil || !asu.ValidVersionCode(versionCode) {
		return "", submitFailure("version_code must match the revision guard pattern")
	}
	if json.Unmarshal(fields["filesystem"], &filesystem) != nil || !asu.ValidFilesystem(filesystem) {
		return "", submitFailure("filesystem must be a supported selector")
	}

	// The approval pins the exact bytes about to be sent. The bytes read
	// above are the bytes sent: no reopening, no re-encoding.
	if !strings.EqualFold(asu.Digest(body), approvedSHA256) {
		return "", submitFailure("request digest does not match the approved SHA-256")
	}

	ctx, cancel := context.WithTimeout(ctx, c.metadata)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	response, err := c.post(ctx, submitPath, body)
	if err != nil {
		// Once the attempt starts, even cancellation may leave a build
		// on the service. Report an unknown outcome, not a refusal.
		unknown := unknownOutcome("the request may have reached the service")
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", fmt.Errorf("%w: %w", unknown, ctxErr)
		}
		return "", unknown
	}
	defer response.Body.Close()

	switch {
	case response.StatusCode == http.StatusAccepted:
		acceptance, oversized, err := limitedBody(ctx, response, MetadataLimit)
		if err != nil || oversized {
			unknown := unknownOutcome("the acceptance response was unreadable")
			if ctxErr := ctx.Err(); ctxErr != nil {
				return "", fmt.Errorf("%w: %w", unknown, ctxErr)
			}
			return "", unknown
		}
		var accepted struct {
			RequestHash string `json:"request_hash"`
		}
		if jsonv2.Unmarshal(acceptance, &accepted) != nil || !ValidBuildID(accepted.RequestHash) {
			return "", unknownOutcome("the acceptance response did not carry a valid build identifier")
		}
		return accepted.RequestHash, nil
	case response.StatusCode == http.StatusBadRequest || response.StatusCode == http.StatusUnprocessableEntity:
		// A definitive validation denial: the service did not accept
		// this request. Any later attempt needs a fresh approval.
		return "", submitFailure("the service refused the request (HTTP %d)", response.StatusCode)
	case response.StatusCode >= 300 && response.StatusCode < 400:
		return "", unknownOutcome("the service redirected; the request was not followed")
	default:
		return "", unknownOutcome(fmt.Sprintf("unexpected HTTP status %d", response.StatusCode))
	}
}

// decodeRequestObject decodes one JSON object, rejecting duplicate keys
// and any content after the object.
func decodeRequestObject(body []byte) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, errors.New("expected a JSON object")
	}
	fields := make(map[string]json.RawMessage)
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		if err != nil || !ok {
			return nil, errors.New("invalid JSON field")
		}
		if _, exists := fields[name]; exists {
			return nil, errors.New("duplicate JSON field")
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, errors.New("invalid JSON value")
		}
		fields[name] = value
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return nil, errors.New("invalid JSON object")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("unexpected content after the JSON object")
	}
	return fields, nil
}
