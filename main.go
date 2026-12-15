package main

import (
	"GoLang/patient"
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

func main() {
	repo := patient.NewInMemoryRepository()
	svc := patient.NewService(repo)
	scanner := bufio.NewScanner(os.Stdin)

	fmt.Println("=== Sistem Registrasi Pasien Puskesmas (Golang Fundamental) ===")

	for {
		printMenu()
		choice, ok := readLine(scanner, "Pilih menu (1-5): ")
		if !ok {
			fmt.Println("\nInput berakhir. Program selesai.")
			return
		}

		switch choice {
		case "1":
			handleRegister(scanner, svc)
		case "2":
			handleListAll(svc)
		case "3":
			handleFindByNIK(scanner, svc)
		case "4":
			handleUpdateName(scanner, svc)
		case "5":
			fmt.Println("Terima kasih. Program selesai.")
			return
		default:
			fmt.Println("Pilihan tidak valid. Silakan pilih angka 1 sampai 5.")
		}
		fmt.Println()
	}
}

func printMenu() {
	fmt.Println("----------------------------------------")
	fmt.Println("1. Register Pasien Baru")
	fmt.Println("2. Lihat Daftar Pasien")
	fmt.Println("3. Cari Pasien berdasarkan NIK")
	fmt.Println("4. Update Nama Pasien")
	fmt.Println("5. Keluar")
	fmt.Println("----------------------------------------")
}

func readLine(scanner *bufio.Scanner, prompt string) (string, bool) {
	fmt.Print(prompt)
	if !scanner.Scan() {
		return "", false
	}
	return strings.TrimSpace(scanner.Text()), true
}

func handleRegister(scanner *bufio.Scanner, svc *patient.Service) {
	fmt.Println("\n[Input Registrasi Pasien]")
	nik, _ := readLine(scanner, "NIK (16 digit angka)         : ")
	fullName, _ := readLine(scanner, "Nama Lengkap                 : ")
	birthDate, _ := readLine(scanner, "Tanggal Lahir (YYYY-MM-DD)   : ")
	address, _ := readLine(scanner, "Alamat                       : ")
	noBPJS, _ := readLine(scanner, "Nomor BPJS (13 digit angka)  : ")
	genderRaw, _ := readLine(scanner, "Gender (L/P)                 : ")

	input := patient.RegisterInput{
		NIK:       nik,
		FullName:  fullName,
		BirthDate: birthDate,
		Address:   address,
		NoBPJS:    noBPJS,
		Gender:    strings.ToUpper(genderRaw),
	}

	p, err := svc.Register(input)
	if err != nil {
		printFriendlyError(err)
		return
	}

	fmt.Println("\nRegistrasi pasien berhasil!")
	printPatientJSON(p)
}

func handleListAll(svc *patient.Service) {
	patients, err := svc.ListAll()
	if err != nil {
		fmt.Printf("Gagal mengambil daftar pasien: %v\n", err)
		return
	}
	if len(patients) == 0 {
		fmt.Println("Belum ada pasien yang terdaftar.")
		return
	}

	fmt.Printf("\nDaftar Pasien Terdaftar (%d):\n", len(patients))
	for _, p := range patients {
		fmt.Printf("- [%d] NIK: %s | Nama: %s | Tgl Lahir: %s | Gender: %s | BPJS: %s | Alamat: %s\n",
			p.ID, p.NIK, p.FullName, p.BirthDate.Format("2006-01-02"), p.Gender, p.NoBPJS, p.Address)
	}
}

func handleFindByNIK(scanner *bufio.Scanner, svc *patient.Service) {
	nik, _ := readLine(scanner, "Masukkan NIK (16 digit): ")
	p, err := svc.FindByNIK(nik)
	if err != nil {
		printFriendlyError(err)
		return
	}

	fmt.Println("\nData pasien ditemukan:")
	printPatientJSON(p)
}

func handleUpdateName(scanner *bufio.Scanner, svc *patient.Service) {
	nik, _ := readLine(scanner, "Masukkan NIK pasien (16 digit): ")
	newName, _ := readLine(scanner, "Masukkan Nama Lengkap baru    : ")

	p, err := svc.UpdateName(nik, newName)
	if err != nil {
		printFriendlyError(err)
		return
	}

	fmt.Println("\nNama pasien berhasil diperbarui:")
	printPatientJSON(p)
}

func printPatientJSON(p *patient.Patient) {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		fmt.Printf("%+v\n", p)
		return
	}
	fmt.Println(string(data))
}

func printFriendlyError(err error) {
	switch {
	case errors.Is(err, patient.ErrInvalidNIK),
		errors.Is(err, patient.ErrInvalidBPJS),
		errors.Is(err, patient.ErrInvalidGender),
		errors.Is(err, patient.ErrEmptyFullName),
		errors.Is(err, patient.ErrInvalidBirthDate):
		fmt.Printf("Validasi gagal -> %v\n", err)
	case errors.Is(err, patient.ErrDuplicateNIK):
		fmt.Printf("Konflik data   -> %v\n", err)
	case errors.Is(err, patient.ErrPatientNotFound):
		fmt.Printf("Tidak ditemukan -> %v\n", err)
	default:
		fmt.Printf("Terjadi kesalahan -> %v\n", err)
	}
}
