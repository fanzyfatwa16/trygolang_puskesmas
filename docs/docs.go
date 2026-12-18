// Package docs menyimpan dokumentasi OpenAPI di dalam binary, supaya Swagger UI selalu
// menampilkan dokumen yang sesuai dengan versi program yang sedang berjalan.
package docs

import _ "embed"

// OpenAPI adalah isi docs/openapi.yaml.
//
//go:embed openapi.yaml
var OpenAPI []byte
