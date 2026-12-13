module tipitaka.app/server

go 1.27

require (
	github.com/klauspost/compress v1.20.2
	github.com/mattn/go-sqlite3 v1.14.52
	github.com/pnfo/pali-converter v0.0.0-00010101000000-000000000000
	github.com/skratchdot/open-golang v0.0.0-20200116055534-eef842397966
	golang.org/x/text v0.42.0
)

replace github.com/pnfo/pali-converter => ./pali-converter
