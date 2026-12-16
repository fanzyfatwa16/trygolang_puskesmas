// Program medical-svc: diagnosis dan resep.
package main

import "GoLang/internal/app"

func main() {
	app.Run("medical-svc", "MEDICAL_SVC_PORT", "8083", app.MedicalRouter)
}
