module moviego

go 1.27.5

tool github.com/egoist/mygo/cmd/mygo

require (
	github.com/arixbit/mygo-player v0.9.4
	github.com/egoist/mygo v1.0.0-beta.14
	golang.org/x/image v0.46.0
	golang.org/x/net v0.59.0
	golang.org/x/sys v0.50.0
)

require (
	github.com/ProtonMail/go-crypto v1.4.1 // indirect
	github.com/cloudflare/circl v1.6.2 // indirect
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/klauspost/compress v1.18.6 // indirect
	github.com/ulikunitz/xz v0.5.15 // indirect
	go.digitalxero.dev/rpm v0.3.4 // indirect
	golang.org/x/crypto v0.57.0 // indirect
	golang.org/x/text v0.43.0 // indirect
)

// Local copies patched for this project:
//   third_party/mygo/ui/netimage: image downloads run 30 workers.
//   third_party/mygo-player/network_range.go: parallel range reads use 20 workers.
replace (
	github.com/arixbit/mygo-player => ./third_party/mygo-player
	github.com/egoist/mygo => ./third_party/mygo
)
