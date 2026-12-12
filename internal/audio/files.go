package audio

import (
	"path/filepath"
	"strings"
)

var audioExtensions = map[string]bool{
	".flac": true, ".ape": true, ".wv": true, ".tta": true, ".wav": true, ".aif": true, ".aiff": true,
	".m4a": true, ".alac": true, ".mp3": true, ".ogg": true, ".oga": true, ".opus": true, ".aac": true,
	".wma": true, ".dsf": true, ".dff": true, ".mpc": true, ".tak": true,
}

func IsAudioFile(name string) bool {
	return audioExtensions[strings.ToLower(filepath.Ext(name))]
}
