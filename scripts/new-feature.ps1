# Create a new feature doc from the template (PowerShell).
# Usage: .\scripts\new-feature.ps1 live-map-positions

param(
  [Parameter(Mandatory = $true)][string]$Name
)

$root = Split-Path -Parent $PSScriptRoot
$dest = Join-Path $root "docs\features\$Name.md"
if (Test-Path $dest) {
  Write-Error "Already exists: $dest"
  exit 1
}

$template = Get-Content (Join-Path $root "docs\templates\FEATURE.md") -Raw
$today = Get-Date -Format "yyyy-MM-dd"
$content = $template.Replace("{{FEATURE_NAME}}", $Name).Replace("YYYY-MM-DD", $today)
Set-Content -Path $dest -Value $content -Encoding UTF8
Write-Output "Created $dest"
