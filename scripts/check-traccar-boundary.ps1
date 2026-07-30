# Fails if packages outside internal/traccar import the traccar package.
# Composition roots (cmd/api, cmd/seed, cmd/simulate) may wire the adapter.
$root = Split-Path -Parent $PSScriptRoot
$hits = Get-ChildItem -Path (Join-Path $root "internal") -Recurse -Filter *.go |
  Where-Object { $_.FullName -notmatch '\\traccar\\' } |
  Select-String -Pattern 'github.com/ostoul/ostoul-api/internal/traccar' |
  Where-Object { $_.Line -notmatch '^\s*//' }

$cmdHits = Get-ChildItem -Path (Join-Path $root "cmd") -Recurse -Filter *.go |
  Select-String -Pattern 'github.com/ostoul/ostoul-api/internal/traccar'

# Composition roots may wire the Traccar adapter.
$bad = @($hits) + @($cmdHits | Where-Object {
  $_.Path -notmatch '\\cmd\\api\\' -and
  $_.Path -notmatch '\\cmd\\seed\\' -and
  $_.Path -notmatch '\\cmd\\simulate\\'
})

if ($bad.Count -gt 0) {
  Write-Host "Traccar boundary violation:"
  $bad | ForEach-Object { Write-Host $_.Path ":" $_.Line.Trim() }
  exit 1
}
Write-Host "Traccar boundary OK"
