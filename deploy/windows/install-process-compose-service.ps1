<#
.SYNOPSIS
Install process-compose as an auto-starting Windows service (via WinSW).

.DESCRIPTION
Runs process-compose headless in the background as a real Windows service -
no console window, no TUI, starts automatically at boot and restarts on exit.

The script downloads WinSW (the Windows service wrapper) once, writes the
service XML, installs the service and starts it. It can also restart or
uninstall the service.

Run it from an elevated PowerShell prompt.

.PARAMETER ProcessComposeExe
Full path to process-compose.exe.

.PARAMETER ConfigFile
Full path to the process-compose.yaml to load.

.PARAMETER WrapperScript
Optional .cmd/.ps1 to run instead of process-compose directly (e.g. one that
maps a network drive first). ProcessComposeExe/ConfigFile are then ignored.

.PARAMETER ServiceAccountUser / ServiceAccountPassword
Run the service as this account (needed if the stack uses per-user mapped
drives). Defaults to LocalSystem.

.EXAMPLE
.\install-process-compose-service.ps1 `
    -ProcessComposeExe C:\tools\process-compose.exe `
    -ConfigFile C:\tools\process-compose.yaml

.EXAMPLE
.\install-process-compose-service.ps1 -Restart

.EXAMPLE
.\install-process-compose-service.ps1 -Uninstall
#>
#Requires -RunAsAdministrator
[CmdletBinding()]
param(
    [string]$ServiceName = 'process-compose',
    [string]$DisplayName = 'Process Compose',
    [string]$Description = 'process-compose scheduler for local services',
    [string]$ProcessComposeExe,
    [string]$ConfigFile,
    [string]$Address = '0.0.0.0',
    [int]$Port = 9001,
    [string]$WorkingDirectory,
    [string]$WrapperScript,
    [string]$ServiceAccountUser,
    [string]$ServiceAccountPassword,
    [string]$InstallDir = (Join-Path $env:ProgramData 'process-compose-service'),
    [string]$TemplatePath,
    [string]$WinSWExe,
    [string]$WinSWUrl = 'https://github.com/winsw/winsw/releases/download/v2.12.0/WinSW-x64.exe',
    [switch]$Restart,
    [switch]$Uninstall
)

$ErrorActionPreference = 'Stop'
if (-not $TemplatePath) {
    $TemplatePath = Join-Path $PSScriptRoot 'process-compose-service.xml.template'
}
$serviceExe = Join-Path $InstallDir "$ServiceName-service.exe"
$serviceXml = Join-Path $InstallDir "$ServiceName-service.xml"

if ($Uninstall) {
    if (Test-Path $serviceExe) {
        & $serviceExe stop 2>$null
        & $serviceExe uninstall
    } else {
        sc.exe stop $ServiceName 2>$null
        sc.exe delete $ServiceName 2>$null
    }
    Write-Host "Service '$ServiceName' removed."
    return
}

if ($Restart) {
    Restart-Service -Name $ServiceName
    Write-Host "Service '$ServiceName' restarted."
    return
}

if ($WrapperScript) {
    $WrapperScript = (Resolve-Path $WrapperScript).Path
} else {
    if (-not $ProcessComposeExe -or -not $ConfigFile) {
        throw 'Pass -ProcessComposeExe and -ConfigFile, or -WrapperScript.'
    }
    $ProcessComposeExe = (Resolve-Path $ProcessComposeExe).Path
    $ConfigFile = (Resolve-Path $ConfigFile).Path
}
if (-not $WorkingDirectory) {
    $WorkingDirectory = Split-Path -Parent $ConfigFile
}

New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
$logDir = Join-Path $InstallDir 'logs'
New-Item -ItemType Directory -Force -Path $logDir | Out-Null

if ($WinSWExe) {
    if (-not (Test-Path $serviceExe)) {
        Copy-Item (Resolve-Path $WinSWExe).Path $serviceExe -Force
    }
} elseif (-not (Test-Path $serviceExe)) {
    Write-Host "Downloading WinSW from $WinSWUrl"
    Invoke-WebRequest -UseBasicParsing -Uri $WinSWUrl -OutFile $serviceExe
}

if ($WrapperScript) {
    $executable = "$env:ComSpec"
    $arguments = "/c `"$WrapperScript`""
} else {
    $executable = $ProcessComposeExe
    $arguments = "up -f `"$ConfigFile`" --address $Address -p $Port -t=false"
}

$accountXml = ''
if ($ServiceAccountUser) {
    if (-not $ServiceAccountPassword) { throw 'Pass -ServiceAccountPassword with -ServiceAccountUser.' }
    $accountXml = @"
  <serviceaccount>
    <username>$ServiceAccountUser</username>
    <password>$ServiceAccountPassword</password>
  </serviceaccount>
"@
}

if (-not (Test-Path $TemplatePath)) { throw "Missing service XML template: $TemplatePath" }
$escape = { param($v) [System.Security.SecurityElement]::Escape([string]$v) }
$xml = Get-Content -Raw -Path $TemplatePath
$xml = $xml.Replace('{{SERVICE_NAME}}', (& $escape $ServiceName))
$xml = $xml.Replace('{{DISPLAY_NAME}}', (& $escape $DisplayName))
$xml = $xml.Replace('{{DESCRIPTION}}', (& $escape $Description))
$xml = $xml.Replace('{{EXECUTABLE}}', (& $escape $executable))
$xml = $xml.Replace('{{ARGUMENTS}}', (& $escape $arguments))
$xml = $xml.Replace('{{WORKING_DIRECTORY}}', (& $escape $WorkingDirectory))
$xml = $xml.Replace('{{LOG_PATH}}', (& $escape (Join-Path $logDir $ServiceName)))
$xml = $xml.Replace('{{SERVICE_ACCOUNT}}', $accountXml.TrimEnd())
# WinSW expects the XML next to the exe with the same base name.
Set-Content -Path $serviceXml -Value $xml -Encoding UTF8

& $serviceExe stop 2>$null
& $serviceExe uninstall 2>$null
& $serviceExe install
sc.exe config $ServiceName start= auto | Out-Null
& $serviceExe start

Get-Service -Name $ServiceName | Format-List Name, Status, StartType
Write-Host "Done. Logs: $logDir"
