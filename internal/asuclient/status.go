package asuclient

import (
	"context"
	"encoding/json"
	"net/http"
)

// State is the projected build state. The pending/failed markers below
// are the combinations observed and supported on 2026-12-03; anything
// else fails closed instead of being guessed. This is supported behavior
// of this client, not a claim about every live ASU version.
type State string

const (
	StatePending  State = "pending"
	StateDone     State = "done"
	StateFailed   State = "failed"
	StateNotFound State = "not-found"
)

// doneMarkers is the only signal pair that reports a completed build.
var doneMarkers = map[string]bool{"done": true}

// failedMarkers are the explicit build-failure signals. A failed build is
// a result, not an error.
var failedMarkers = map[string]bool{"failed": true}

// pendingMarkers are the in-progress signals. Queued and building builds
// are pending; the operator decides when to look again.
var pendingMarkers = map[string]bool{
	"queued": true, "pending": true, "running": true, "building": true,
}

// Image is one image entry of a completed build, projected without any
// response-supplied URL or path.
type Image struct {
	Name       string
	Filesystem string
	Type       string
	Size       int64
	SHA256     string
}

// BuildStatus is the safe projection of one build: state, identity, and
// image summaries. Build logs, echoed requests, and raw response fields
// are never projected or printed.
type BuildStatus struct {
	State         State
	Target        string
	RequestTarget string
	Profile       string
	BinDir        string
	Images        []Image
}

// ValidBuildID reports whether id is a 64-digit lowercase hex build
// identifier, the request_hash ASU returns on acceptance.
func ValidBuildID(id string) bool {
	if len(id) != 64 {
		return false
	}
	for _, c := range id {
		switch {
		case c >= '0' && c <= '9':
		case c >= 'a' && c <= 'f':
		default:
			return false
		}
	}
	return true
}

// statusResponse mirrors only the observed ASU status fields this client
// uses. Everything else in the response is ignored and never printed.
type statusResponse struct {
	Detail            *string `json:"detail"`
	ImagebuilderState *string `json:"imagebuilder_status"`
	Target            string  `json:"target"`
	BinDir            string  `json:"bin_dir"`
	Request           *struct {
		Target  string `json:"target"`
		Profile string `json:"profile"`
	} `json:"request"`
	Images []struct {
		Name       string `json:"name"`
		Filesystem string `json:"filesystem"`
		Type       string `json:"type"`
		Size       int64  `json:"size"`
		SHA256     string `json:"sha256"`
	} `json:"images"`
}

// Status performs exactly one GET of the build document for a validated
// build identifier and returns the safe projection. It never polls and
// never retries.
func (c *Client) Status(ctx context.Context, id string) (BuildStatus, error) {
	if !ValidBuildID(id) {
		return BuildStatus{}, failure("invalid build identifier")
	}
	response, err := c.get(ctx, "/api/v1/build/"+id, c.metadata)
	if err != nil {
		return BuildStatus{}, err
	}
	defer response.Body.Close()

	switch {
	case response.StatusCode == http.StatusAccepted:
		return BuildStatus{State: StatePending}, nil
	case response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusGone:
		return BuildStatus{State: StateNotFound}, nil
	case response.StatusCode >= 300 && response.StatusCode < 400:
		return BuildStatus{}, failure("redirects are refused")
	case response.StatusCode != http.StatusOK:
		return BuildStatus{}, failure("unexpected HTTP status %d", response.StatusCode)
	}

	body, oversized, err := limitedBody(response, MetadataLimit)
	if err != nil {
		return BuildStatus{}, err
	}
	if oversized {
		return BuildStatus{}, failure("metadata response exceeds %d bytes", MetadataLimit)
	}
	return decodeStatus(body)
}

// decodeStatus validates one JSON object and projects it. Unknown state
// combinations fail closed.
func decodeStatus(body []byte) (BuildStatus, error) {
	var decoded statusResponse
	// json.Unmarshal rejects trailing content after the single object.
	if err := json.Unmarshal(body, &decoded); err != nil {
		return BuildStatus{}, failure("response is not a single valid JSON object")
	}

	detail, builder := "", ""
	if decoded.Detail != nil {
		detail = *decoded.Detail
	}
	if decoded.ImagebuilderState != nil {
		builder = *decoded.ImagebuilderState
	}
	if detail == "" || builder == "" {
		return BuildStatus{}, failure("response does not report a build state")
	}

	switch {
	case doneMarkers[detail] && doneMarkers[builder]:
	case doneMarkers[detail] != doneMarkers[builder]:
		// One signal says done and the other does not: never guess which
		// one is right.
		return BuildStatus{}, failure("conflicting build state signals")
	case failedMarkers[detail] || failedMarkers[builder]:
		return BuildStatus{State: StateFailed}, nil
	case pendingMarkers[detail] && pendingMarkers[builder]:
		return BuildStatus{State: StatePending}, nil
	default:
		return BuildStatus{}, failure("unknown build state combination")
	}

	// A completed build must carry the request identity the projection
	// reports. Missing identity fails closed rather than half-reporting.
	if decoded.Request == nil || decoded.Request.Target == "" || decoded.Request.Profile == "" {
		return BuildStatus{}, failure("completed build does not report its request identity")
	}

	status := BuildStatus{
		State:         StateDone,
		Target:        decoded.Target,
		RequestTarget: decoded.Request.Target,
		Profile:       decoded.Request.Profile,
		BinDir:        decoded.BinDir,
	}
	for _, image := range decoded.Images {
		status.Images = append(status.Images, Image{
			Name:       image.Name,
			Filesystem: image.Filesystem,
			Type:       image.Type,
			Size:       image.Size,
			SHA256:     image.SHA256,
		})
	}
	return status, nil
}
