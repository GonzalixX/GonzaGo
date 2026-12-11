// Command nnconvert converts a KataGo version-8 text model (.txt.gz) into the
// compact ownership-only format read by internal/katago.
//
//	go run ./cmd/nnconvert kata1-b6c96-s175395328-d26788732.txt.gz web/models/b6c96-ownership.bin
package main

import (
	"compress/gzip"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/gonzabobillo/gonzago/internal/katago"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: nnconvert <model.txt[.gz]> <out.bin>")
	}
	f, err := os.Open(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	var r io.Reader = f
	if strings.HasSuffix(os.Args[1], ".gz") {
		gz, err := gzip.NewReader(f)
		if err != nil {
			log.Fatal(err)
		}
		r = gz
	}
	m, err := katago.ParseText(r)
	if err != nil {
		log.Fatal(err)
	}
	out, err := os.Create(os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	if err := m.WriteBinary(out); err != nil {
		log.Fatal(err)
	}
	if err := out.Close(); err != nil {
		log.Fatal(err)
	}
	st, _ := os.Stat(os.Args[2])
	fmt.Printf("%s -> %s (%d bytes)\n", m.Name, os.Args[2], st.Size())
}
