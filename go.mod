module github.com/concertalis/concertalis

go 1.27

require (
	github.com/concertalis/config v0.2.0
	github.com/concertalis/console v0.2.0
	github.com/concertalis/container v0.2.0
	github.com/concertalis/contracts v0.1.0
	github.com/concertalis/intelligence v0.6.0
	github.com/concertalis/kernel v0.2.0
)

// Remove this replacement before publishing. It points at the local container
// module carrying the Proposed 2026-12-24 generator amendment; Pinned names the
// container version the reviewer will publish.
replace github.com/concertalis/container => ../container
