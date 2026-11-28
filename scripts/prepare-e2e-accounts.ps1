$ErrorActionPreference = 'Stop'
$taskRoot = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..'))
$taskDirectory = Join-Path $taskRoot '.data\staging-e2e'
$taskFile = Join-Path $taskDirectory 'accounts.json'
if (Test-Path -LiteralPath $taskFile) {
  Write-Host 'Konfigurasi akun uji sudah ada; tidak mengganti password atau identitas.'
  exit 0
}
[IO.Directory]::CreateDirectory($taskDirectory) | Out-Null
$taskSid = [Security.Principal.WindowsIdentity]::GetCurrent().User
$taskAcl = [Security.AccessControl.DirectorySecurity]::new()
$taskAcl.SetOwner($taskSid)
$taskAcl.SetAccessRuleProtection($true, $false)
foreach ($taskPrincipal in @($taskSid, [Security.Principal.SecurityIdentifier]::new('S-1-5-18'))) {
  $taskRule = [Security.AccessControl.FileSystemAccessRule]::new($taskPrincipal, 'FullControl', 'ContainerInherit,ObjectInherit', 'None', 'Allow')
  $taskAcl.AddAccessRule($taskRule)
}
Set-Acl -LiteralPath $taskDirectory -AclObject $taskAcl
$taskPeople = @()
$taskNames = @('E2E Farmer 261102', 'E2E Neighbor 261102', 'E2E Member 261102')
$taskLetters = @('a', 'b', 'c')
for ($taskIndex = 0; $taskIndex -lt 3; $taskIndex++) {
  $taskBytes = New-Object byte[] 32
  $taskRng = [Security.Cryptography.RandomNumberGenerator]::Create()
  try { $taskRng.GetBytes($taskBytes) } finally { $taskRng.Dispose() }
  $taskPassword = 'NusaE2E!' + [Convert]::ToBase64String($taskBytes).TrimEnd('=').Replace('+','-').Replace('/','_')
  $taskPeople += @{ email = "nusa-e2e-$($taskLetters[$taskIndex])-20261102@example.invalid"; password = $taskPassword; display_name = $taskNames[$taskIndex] }
}
$taskConfig = @{ format = 1; project_ref = 'hedaedikezigythywwsj'; origin = 'https://nusa-staging.vercel.app'; accounts = $taskPeople }
[IO.File]::WriteAllText($taskFile, ($taskConfig | ConvertTo-Json -Depth 4), [Text.UTF8Encoding]::new($false))
$taskPeople = $null; $taskPassword = $null; $taskConfig = $null; $taskBytes = $null
Write-Host 'Tiga kredensial calon akun uji disimpan privat; ACL hanya pengguna Windows aktif dan SYSTEM.'
Write-Host 'Belum membuat akun Supabase, mengirim email, login, atau mengubah dunia.'
