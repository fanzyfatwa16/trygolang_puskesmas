// Program visit-svc: kunjungan, antrean, dan TTV.
package main

import "GoLang/internal/app"

func main() {
	app.Run("visit-svc", "VISIT_SVC_PORT", "8082", app.VisitRouter)
}
