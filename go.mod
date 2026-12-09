module github.com/LaPingvino/inquire

go 1.26.0

require github.com/BurntSushi/toml v1.5.0

require github.com/LaPingvino/lexington v1.79.0

require (
	github.com/fyne-io/oksvg v0.2.1-0.20260918172519-a9af55fa95d9 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/phpdave11/gofpdf v1.4.3 // indirect
	github.com/srwiley/rasterx v0.0.0-20220730225603-2ab79fcdd4ef // indirect
	github.com/yuin/goldmark v1.8.2 // indirect
	golang.org/x/image v0.46.0 // indirect
	golang.org/x/net v0.50.0 // indirect
	golang.org/x/sys v0.48.0 // indirect
	golang.org/x/text v0.42.0 // indirect
)

// InQuire needs prose's looks and frame layouts (Lexington branch
// inquire-layout, a worktree beside this one) until they are released.
replace github.com/LaPingvino/lexington => ../lexington-inquire
