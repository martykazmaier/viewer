module bbsview

go 1.26.0

require (
	github.com/kpfaulkner/jxl-go v0.0.0-20260623205201-d6826b04db87
	github.com/ledongthuc/pdf v0.0.0-20261125152515-e8918f005efa
	github.com/pdfcpu/pdfcpu v0.16.4
	github.com/sirupsen/logrus v1.9.3
	golang.org/x/image v0.47.0
)

require (
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/hhrutter/tiff v1.0.7 // indirect
	github.com/mattn/go-runewidth v0.0.31 // indirect
	github.com/xdg-go/stringprep v1.0.4 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/crypto v0.58.0 // indirect
	golang.org/x/exp v0.0.0-20241004190924-225e2abe05e6 // indirect
	golang.org/x/sys v0.49.0 // indirect
	golang.org/x/text v0.43.0 // indirect
)

replace github.com/kpfaulkner/jxl-go => ./third_party/jxl-go
