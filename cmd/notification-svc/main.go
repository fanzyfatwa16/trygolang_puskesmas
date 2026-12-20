// Program notification-svc: menerima event lewat gRPC dan meneruskannya ke petugas lewat SSE.
package main

import "GoLang/internal/app"

func main() {
	app.Run(app.NotificationService)
}
