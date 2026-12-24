package source

import "testing"

func TestCleanRemovesMachineFolders(t *testing.T) {
	t.Parallel()

	c := &cleaner{folders: func() []folder {
		return []folder{
			newFolder("/home/me/app", ""),
			newFolder(`C:\work\app`, ""),
			newFolder("/opt/go", "$GOROOT/"),
		}
	}}
	cases := map[string]string{
		"undefined: name":                              "undefined: name",
		"\tother declaration of App":                   "other declaration of App",
		"load:\n/home/me/app/a/b.go:3:4: undefined: x": "load:\na/b.go:3:4: undefined: x",
		`C:\work\app\a\b.go:3:4: undefined: x`:         "a/b.go:3:4: undefined: x",
		"nosuch is not in std (/opt/go/src/nosuch)":    "nosuch is not in std ($GOROOT/src/nosuch)",
		"/home/me/application/x.go:1:1: other folder":  "/home/me/application/x.go:1:1: other folder",
	}
	for message, want := range cases {
		if got := c.clean(message); got != want {
			t.Errorf("clean(%q) = %q, want %q", message, got, want)
		}
	}
}
