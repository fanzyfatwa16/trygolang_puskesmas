// Program gencsv membuat file CSV pasien dummy untuk mencoba import massal.
//
//	go run ./scripts/gencsv -n 100000 -o pasien_100rb.csv
//
// NIK dan nomor BPJS dibuat berurutan dari awalan -prefix, jadi bukan data orang sungguhan.
// Ganti -prefix jika ingin mengimport ulang, karena NIK yang sama akan ditolak sebagai duplikat.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"os"
)

func main() {
	n := flag.Int("n", 100_000, "jumlah baris pasien")
	out := flag.String("o", "pasien_100rb.csv", "nama file hasil")
	prefix := flag.String("prefix", "317290", "6 digit awal NIK")
	flag.Parse()
	if len(*prefix) != 6 || *n < 1 || *n > 100_000 {
		log.Fatal("-prefix harus 6 digit dan -n antara 1 sampai 100000")
	}

	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	w := bufio.NewWriter(f)
	fmt.Fprintln(w, "nik,no_bpjs,full_name,birth_date,gender,phone")
	for i := range *n {
		gender := "L"
		if i%2 == 1 {
			gender = "P"
		}
		fmt.Fprintf(w, "%s%010d,9%s%06d,Pasien Dummy %d,%04d-%02d-%02d,%s,08%010d\n",
			*prefix, i, *prefix, i, i+1, 1950+i%60, 1+i%12, 1+i%28, gender, i)
	}
	if err := w.Flush(); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%d baris ditulis ke %s\n", *n, *out)
}
