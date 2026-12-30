package models

import (
	"fmt"
	"io"
	"strconv"
)

// SidecarFiles are the Sidecar files of a set of videos, split by what
// happens to them when the videos are deleted.
type SidecarFiles struct {
	// Delete has the paths of the files that are deleted with the videos.
	Delete []string `json:"delete"`
	// Keep has the files that match, but stay on disk.
	Keep []*KeptSidecarFile `json:"keep"`
}

// KeptSidecarFile is a Sidecar file that is not deleted with its video.
type KeptSidecarFile struct {
	Path   string            `json:"path"`
	Reason SidecarKeepReason `json:"reason"`
	// UsedBy is the path of the remaining video that uses the file. Only set
	// for SidecarKeepReasonUsedByVideo.
	UsedBy *string `json:"used_by"`
}

// SidecarKeepReason is the reason why a Sidecar file is not deleted.
type SidecarKeepReason string

const (
	// SidecarKeepReasonTracked is a file that Stash tracks itself, for example
	// a poster that was scanned as an image.
	SidecarKeepReasonTracked SidecarKeepReason = "TRACKED"
	// SidecarKeepReasonUsedByVideo is a file that also belongs to a video that
	// is not deleted.
	SidecarKeepReasonUsedByVideo SidecarKeepReason = "USED_BY_VIDEO"
)

var AllSidecarKeepReason = []SidecarKeepReason{
	SidecarKeepReasonTracked,
	SidecarKeepReasonUsedByVideo,
}

func (e SidecarKeepReason) IsValid() bool {
	switch e {
	case SidecarKeepReasonTracked, SidecarKeepReasonUsedByVideo:
		return true
	}
	return false
}

func (e SidecarKeepReason) String() string {
	return string(e)
}

func (e *SidecarKeepReason) UnmarshalGQL(v interface{}) error {
	str, ok := v.(string)
	if !ok {
		return fmt.Errorf("enums must be strings")
	}

	*e = SidecarKeepReason(str)
	if !e.IsValid() {
		return fmt.Errorf("%s is not a valid SidecarKeepReason", str)
	}
	return nil
}

func (e SidecarKeepReason) MarshalGQL(w io.Writer) {
	fmt.Fprint(w, strconv.Quote(e.String()))
}
