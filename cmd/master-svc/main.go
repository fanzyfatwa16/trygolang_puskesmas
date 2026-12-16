// Program master-svc: login, pasien, poli, dan dokter.
package main

import "GoLang/internal/app"

func main() {
	app.Run("master-svc", "MASTER_SVC_PORT", "8081", app.MasterRouter)
}
