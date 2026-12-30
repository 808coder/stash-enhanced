package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfig_SidecarDefaults(t *testing.T) {
	i := InitializeEmpty()

	assert.False(t, i.GetDeleteSidecarFilesDefault())
	assert.Equal(t, []string{
		"srt", "vtt", "ass", "ssa", "sub", "idx", "nfo", "txt", "text", "tsv",
		"json", "info.json", "jpg", "jpeg", "png", "webp",
	}, i.GetSidecarFileExtensions())
}

func TestConfig_SidecarFileExtensionsRoundTripThroughFile(t *testing.T) {
	for _, want := range [][]string{{"srt", "info.json"}, {}} {
		i := InitializeEmpty()
		i.SetInterface(SidecarFileExtensions, want)

		data, err := i.Marshal()
		require.NoError(t, err)

		assert.Equal(t, want, loadConfigYAML(t, data).GetSidecarFileExtensions())
	}
}

func TestConfig_SidecarFileExtensionsFromFile(t *testing.T) {
	i := loadConfigYAML(t, []byte("sidecar_file_extensions:\n  - .SRT\n  - srt\n  - \" nfo \"\n  - \"\"\n"))

	assert.Equal(t, []string{"srt", "nfo"}, i.GetSidecarFileExtensions())
}

func TestNormaliseSidecarFileExtensions(t *testing.T) {
	media := []string{"mp4", ".MKV", "zip"}

	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{"unchanged", []string{"srt", "info.json"}, []string{"srt", "info.json"}},
		{"leading dot", []string{".srt", ".info.json"}, []string{"srt", "info.json"}},
		{"case", []string{"SRT", "Info.JSON"}, []string{"srt", "info.json"}},
		{"spaces and empty entries", []string{" srt ", "", " ", "."}, []string{"srt"}},
		{"duplicates", []string{"srt", ".SRT"}, []string{"srt"}},
		{"empty list", []string{}, []string{}},
		{"media extension is not the last segment", []string{"mp4.nfo"}, []string{"mp4.nfo"}},
		{"similar to a media extension", []string{"xmp4"}, []string{"xmp4"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormaliseSidecarFileExtensions(tt.in, media)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}

	// maps the rejected entry to how the error names it
	for ext, want := range map[string]string{
		"mp4":        `"mp4"`,
		".MP4":       `"mp4"`,
		"backup.mp4": `"backup.mp4"`,
		"mkv":        `"mkv"`,
		"zip":        `"zip"`,
	} {
		t.Run("rejects "+ext, func(t *testing.T) {
			_, err := NormaliseSidecarFileExtensions([]string{"srt", ext}, media)
			assert.ErrorContains(t, err, want)
		})
	}
}
