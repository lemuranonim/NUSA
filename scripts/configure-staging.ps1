param([switch]$Replace)

$ErrorActionPreference = 'Stop'
$taskRoot = [System.IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..'))
$taskEnv = Join-Path $taskRoot '.env.staging.local'
$taskKey = 'NUSA_STAGING_MIGRATION_DATABASE_URL'
$taskSource = if (Test-Path -LiteralPath $taskEnv) { [System.IO.File]::ReadAllText($taskEnv) } else { '' }
$taskExisting = [regex]::Match($taskSource, '(?m)^NUSA_STAGING_MIGRATION_DATABASE_URL\s*=\s*(.*)$')
if ($taskExisting.Success -and $taskExisting.Groups[1].Value.Trim(' ', '"', "'") -ne '' -and $taskExisting.Groups[1].Value -notmatch '\[YOUR-PASSWORD\]' -and -not $Replace) {
  throw 'Koneksi staging sudah terisi. Tidak diubah. Gunakan -Replace hanya jika memang ingin menggantinya.'
}

Write-Host 'Konfigurasi privat database NUSA untuk migrasi staging.'
Write-Host 'Tujuan: Supabase hedaedikezigythywwsj, session pooler eu-west-1:5432.'
Write-Host 'Ini tidak mengubah password, menjalankan migrasi, atau mengunggah data.'
Write-Host 'Masukkan password PostgreSQL yang dibuat saat menyiapkan proyek Supabase.'
$taskSecure = Read-Host 'Password database (ketikan disembunyikan)' -AsSecureString
$taskPointer = [IntPtr]::Zero
try {
  if ($taskSecure.Length -eq 0) { throw 'Password kosong; konfigurasi tidak disimpan.' }
  $taskPointer = [System.Runtime.InteropServices.Marshal]::SecureStringToBSTR($taskSecure)
  $taskPlain = [System.Runtime.InteropServices.Marshal]::PtrToStringBSTR($taskPointer)
  $taskEncoded = [Uri]::EscapeDataString($taskPlain)
  $taskUri = 'postgresql://postgres.hedaedikezigythywwsj:' + $taskEncoded + '@aws-0-eu-west-1.pooler.supabase.com:5432/postgres?sslmode=require'
  $taskLine = $taskKey + '="' + $taskUri + '"'
  if ($taskExisting.Success) {
    $taskSource = [regex]::Replace($taskSource, '(?m)^NUSA_STAGING_MIGRATION_DATABASE_URL\s*=.*$', [System.Text.RegularExpressions.MatchEvaluator]{ param($match) $taskLine })
  } else { $taskSource = $taskSource.TrimEnd() + [Environment]::NewLine + $taskLine + [Environment]::NewLine }
  [System.IO.File]::WriteAllText($taskEnv, $taskSource, [System.Text.UTF8Encoding]::new($false))
  Write-Host 'Tersimpan di .env.staging.local. Nilai koneksi tidak ditampilkan.'
  Write-Host 'Belum ada koneksi jaringan atau perubahan database. Beri tahu setelah selesai.'
} catch {
  throw 'Konfigurasi tidak selesai. Periksa file lokal; jangan kirim password atau URI berkredensial ke chat.'
} finally {
  if ($taskPointer -ne [IntPtr]::Zero) { [System.Runtime.InteropServices.Marshal]::ZeroFreeBSTR($taskPointer) }
  if ($taskSecure) { $taskSecure.Dispose() }
  $taskPlain = $null; $taskEncoded = $null; $taskUri = $null; $taskLine = $null; $taskSource = $null
}
