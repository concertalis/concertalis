# Compatibility

Concertalis 0.2.0 pins these component versions:

| Component | Version |
| --- | --- |
| contracts | 0.1.0 |
| container | 0.3.0 |
| config | 0.2.0 |
| kernel | 0.2.0 |
| console | 0.2.0 |
| intelligence | 0.6.0 |

The compatibility matrix is the value returned by `Pinned`; `internal/compat` keeps this page, `go.mod` and `Pinned` in agreement. `container 0.3.0` is the version that carries the generator amendment. While the local replacement is in `go.mod`, the module requires the published `v0.2.0`; the replacement must be removed before publishing, and then the two versions must match.
