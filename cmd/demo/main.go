// Command demo menjalankan simulasi bug untuk latihan debugging dengan Delve.
package main

import (
	"GoLang/patient"
	"fmt"
)

func main() {
	ages := []int{25, 60, 61, 72, 59}

	// Pasang breakpoint di baris berikut, tekan F5, lalu F11 untuk masuk ke debug_sim.go.
	count := patient.CountElderlyPatientsBuggy(ages)
	fmt.Printf("Jumlah lansia : %d (seharusnya 3)\n", count)

	masked := patient.FormatBPJSMaskedBuggy("0001234567890")
	fmt.Printf("BPJS tersamar : %s (seharusnya 0001*****7890)\n", masked)
}
