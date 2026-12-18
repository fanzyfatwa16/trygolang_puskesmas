# Menjalankan MinIO di laptop tanpa Docker, memakai kunci dari file .env.
# Cara pakai (dari folder proyek):  powershell -ExecutionPolicy Bypass -File scripts\start-minio.ps1
# Halaman web MinIO: http://localhost:9001 (login dengan MINIO_ACCESS_KEY dan MINIO_SECRET_KEY di .env)
param(
    [string]$MinioExe = (Join-Path $PSScriptRoot "..\..\tools\minio.exe"),
    [string]$DataDir = (Join-Path $PSScriptRoot "..\..\tools\minio-data")
)

$envFile = Join-Path $PSScriptRoot "..\.env"
if (-not (Test-Path $envFile)) { throw "File .env tidak ditemukan di folder proyek." }
if (-not (Test-Path $MinioExe)) { throw "minio.exe tidak ditemukan di $MinioExe" }

$vars = @{}
foreach ($line in Get-Content $envFile) {
    if ($line -match '^\s*(MINIO_[A-Z_]+)\s*=\s*(.*)$') { $vars[$Matches[1]] = $Matches[2].Trim().Trim('"') }
}
if (-not $vars["MINIO_ACCESS_KEY"] -or -not $vars["MINIO_SECRET_KEY"]) {
    throw "MINIO_ACCESS_KEY dan MINIO_SECRET_KEY wajib diisi di .env"
}

# Kunci hanya dipasang untuk proses ini, tidak disimpan permanen di Windows.
$env:MINIO_ROOT_USER = $vars["MINIO_ACCESS_KEY"]
$env:MINIO_ROOT_PASSWORD = $vars["MINIO_SECRET_KEY"]
New-Item -ItemType Directory -Force $DataDir | Out-Null

Write-Host "MinIO berjalan di http://localhost:9000 (API) dan http://localhost:9001 (halaman web). Tekan Ctrl+C untuk berhenti."
& $MinioExe server $DataDir --address 127.0.0.1:9000 --console-address 127.0.0.1:9001
