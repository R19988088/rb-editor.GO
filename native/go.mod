module rbeditor

go 1.27

require (
	github.com/hajimehoshi/go-mp3 v0.3.4
	github.com/jfreymuth/oggvorbis v1.0.6
	github.com/jupiterrider/purego-sdl3 v0.0.0-20260514083405-8523da70a041
	github.com/mewkiz/flac v1.0.14
	github.com/tphakala/go-aac v0.7.2
	github.com/tphakala/go-m4a v0.9.0
	golang.org/x/image v0.49.0
)

require (
	github.com/ebitengine/purego v0.8.3 // indirect
	github.com/icza/bitio v1.1.0 // indirect
	github.com/mewkiz/pkg v0.0.0-20250417130911-3f050ff8c56d // indirect
	github.com/mewpkg/term v0.0.0-20241026122259-37a80af23985 // indirect
	github.com/tphakala/simd v1.16.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

replace github.com/jupiterrider/purego-sdl3 => ./thirdparty/purego-sdl3
