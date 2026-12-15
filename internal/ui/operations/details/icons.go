package details

import (
	"path"
	"strings"
)

// Nerd Font glyphs, a subset of the table lazygit uses.
const (
	fileIcon      = "\uf15b"
	directoryIcon = "\uf07b"
)

var nameIcons = map[string]string{
	".gitattributes": "\U000f02a2",
	".gitignore":     "\U000f02a2",
	".gitmodules":    "\U000f02a2",
	"Cargo.lock":     "\ue7a8",
	"Cargo.toml":     "\ue7a8",
	"Dockerfile":     "\uf308",
	"LICENSE":        "\uf02d",
	"Makefile":       "\ue673",
	"README.md":      "\U000f00ba",
	"go.mod":         "\ue627",
	"go.sum":         "\ue627",
	"justfile":       "\uf0ad",
	"package.json":   "\ued0d",
}

var extIcons = map[string]string{
	".bash":  "\uebca",
	".c":     "\ue61e",
	".cc":    "\ue61d",
	".cfg":   "\uf013",
	".conf":  "\uf013",
	".cpp":   "\ue61d",
	".css":   "\ue749",
	".csv":   "\U000f021b",
	".diff":  "\uf4d2",
	".el":    "\ue632",
	".env":   "\uf462",
	".erl":   "\uf23f",
	".ex":    "\ue62d",
	".fish":  "\U000f023a",
	".gif":   "\U000f021f",
	".go":    "\ue627",
	".gz":    "\uf410",
	".h":     "\uf0fd",
	".hpp":   "\uf0fd",
	".hs":    "\ue61f",
	".html":  "\uf13b",
	".ini":   "\uf013",
	".java":  "\uf0f4",
	".jpeg":  "\U000f021f",
	".jpg":   "\U000f021f",
	".js":    "\U000f031e",
	".json":  "\ue60b",
	".jsx":   "\ued46",
	".kt":    "\ue634",
	".lock":  "\uf023",
	".log":   "\uf0f6",
	".lua":   "\ue620",
	".md":    "\ueb1d",
	".ml":    "\ue67a",
	".nix":   "\uf313",
	".nu":    "\U000f018d",
	".patch": "\uf440",
	".pdf":   "\uf1c1",
	".php":   "\U000f031f",
	".png":   "\U000f021f",
	".py":    "\ued1b",
	".rb":    "\U000f0d2d",
	".rs":    "\ue68b",
	".scss":  "\ue603",
	".sh":    "\U000f018d",
	".sql":   "\uf1c0",
	".svg":   "\U000f0721",
	".swift": "\U000f06e5",
	".tar":   "\uf410",
	".tex":   "\ue69b",
	".tf":    "\ue69a",
	".toml":  "\ue6b2",
	".ts":    "\U000f06e6",
	".tsx":   "\ued46",
	".txt":   "\U000f0219",
	".typ":   "\uf37f",
	".vim":   "\ue62b",
	".xml":   "\U000f022e",
	".yaml":  "\ue6a8",
	".yml":   "\ue6a8",
	".zig":   "\ue6a9",
	".zip":   "\uf410",
	".zsh":   "\U000f018d",
}

func iconFor(it *item) string {
	if it.dir {
		return directoryIcon
	}
	name := path.Base(it.fileName.Path())
	if icon, ok := nameIcons[name]; ok {
		return icon
	}
	if icon, ok := extIcons[strings.ToLower(path.Ext(name))]; ok {
		return icon
	}
	return fileIcon
}
