package source

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

// cleaner removes this machine's folders from messages of the Go tools, so the
// same source gives the same output everywhere.
type cleaner struct {
	folders func() []folder
}

type folder struct {
	pattern *regexp.Regexp
	name    string
}

// newFolder matches a path below folder, up to the next space, colon, quote or
// bracket.
func newFolder(path, name string) folder {
	return folder{pattern: regexp.MustCompile(regexp.QuoteMeta(path) + `[/\\][^\s:"')]*`), name: name}
}

func newCleaner(moduleRoot, dir string) *cleaner {
	return &cleaner{folders: sync.OnceValue(func() []folder {
		var folders []folder
		add := func(path, name string) {
			// A file system root would match every path.
			if path == "" || filepath.Dir(path) == path {
				return
			}
			folders = append(folders, newFolder(path, name))
			if resolved, err := filepath.EvalSymlinks(path); err == nil && resolved != path {
				folders = append(folders, newFolder(resolved, name))
			}
		}
		add(moduleRoot, "")
		cmd := exec.Command("go", "env", "GOROOT", "GOMODCACHE")
		cmd.Dir = dir
		if output, err := cmd.Output(); err == nil {
			lines := strings.Split(strings.ReplaceAll(string(output), "\r\n", "\n"), "\n")
			add(lines[0], "$GOROOT/")
			if len(lines) > 1 {
				add(lines[1], "$GOMODCACHE/")
			}
		}
		return folders
	})}
}

func (c *cleaner) clean(message string) string {
	message = strings.TrimSpace(message)
	if c == nil || !strings.ContainsAny(message, `/\`) {
		return message
	}
	for _, folder := range c.folders() {
		message = folder.pattern.ReplaceAllStringFunc(message, func(path string) string {
			prefix, _ := folder.pattern.LiteralPrefix()
			rest := strings.ReplaceAll(path[len(prefix):], `\`, "/")
			return folder.name + strings.TrimPrefix(rest, "/")
		})
	}
	return message
}
