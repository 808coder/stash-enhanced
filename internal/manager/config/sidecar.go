package config

import (
	"fmt"
	"slices"
	"strings"
)

// Sidecar file options. Kept in their own file to limit merge conflicts with
// upstream config.go.
const (
	// SidecarFileExtensions is the list of extensions of Sidecar files.
	SidecarFileExtensions = "sidecar_file_extensions"
	// DeleteSidecarFilesDefault is the initial state of the option to delete
	// Sidecar files in the delete dialogs. Defaults to false.
	DeleteSidecarFilesDefault = "defaults.delete_sidecar_files"
)

var defaultSidecarFileExtensions = []string{
	"srt", "vtt", "ass", "ssa", "sub", "idx",
	"nfo", "txt", "text", "tsv", "json", "info.json",
	"jpg", "jpeg", "png", "webp",
}

// GetSidecarFileExtensions returns the extensions of Sidecar files, in lower
// case and without a leading dot. An empty list is a valid setting that turns
// Sidecar files off; the defaults only apply when nothing is configured.
func (i *Config) GetSidecarFileExtensions() []string {
	i.RLock()
	defer i.RUnlock()

	v := i.forKey(SidecarFileExtensions)
	if !v.Exists(SidecarFileExtensions) {
		return slices.Clone(defaultSidecarFileExtensions)
	}
	return cleanSidecarFileExtensions(v.Strings(SidecarFileExtensions))
}

// GetDeleteSidecarFilesDefault returns true if the option to delete Sidecar
// files is initially on in the delete dialogs.
func (i *Config) GetDeleteSidecarFilesDefault() bool {
	return i.getBool(DeleteSidecarFilesDefault)
}

// NormaliseSidecarFileExtensions removes leading dots, converts to lower case
// and drops empty and duplicate entries. It returns an error if the last
// segment of an entry is one of mediaExtensions, the configured video and
// gallery extensions.
func NormaliseSidecarFileExtensions(in, mediaExtensions []string) ([]string, error) {
	media := cleanSidecarFileExtensions(mediaExtensions)

	ret := cleanSidecarFileExtensions(in)
	for _, ext := range ret {
		last := ext[strings.LastIndex(ext, ".")+1:]
		if slices.Contains(media, last) {
			return nil, fmt.Errorf("invalid sidecar file extension %q: %q is a video or gallery extension", ext, last)
		}
	}
	return ret, nil
}

func cleanSidecarFileExtensions(in []string) []string {
	ret := make([]string, 0, len(in))
	for _, ext := range in {
		ext = strings.ToLower(strings.TrimLeft(strings.TrimSpace(ext), "."))
		if ext != "" && !slices.Contains(ret, ext) {
			ret = append(ret, ext)
		}
	}
	return ret
}
