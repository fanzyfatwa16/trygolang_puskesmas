package patient

// File ini berisi bug logika yang DISENGAJA untuk latihan Delve (Handbook Hari ke-1, 2.4).
// Jangan dipakai di kode aplikasi.

// CountElderlyPatientsBuggy seharusnya menghitung pasien lansia (usia 60 tahun ke atas).
func CountElderlyPatientsBuggy(ages []int) int {
	count := 0
	for _, age := range ages {
		if age > 60 {
			count++
		}
	}
	return count
}

// FormatBPJSMaskedBuggy seharusnya menampilkan 4 digit pertama dan 4 digit terakhir nomor BPJS.
func FormatBPJSMaskedBuggy(noBPJS string) string {
	if len(noBPJS) != 13 {
		return ""
	}
	prefix := noBPJS[:4]
	suffix := noBPJS[len(noBPJS)-3:]
	return prefix + "*****" + suffix
}
