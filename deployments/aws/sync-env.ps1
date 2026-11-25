# Copyright 2026 Invariant Solutions LLC
# SPDX-License-Identifier: Apache-2.0

$ErrorActionPreference = 'Stop'
$envPath = Join-Path (Join-Path $PSScriptRoot '..\..') '.env'
if (-not (Test-Path -LiteralPath $envPath)) {
    throw 'Create .env from .env.example before synchronizing Cognito settings.'
}

$json = & terraform "-chdir=$PSScriptRoot" output -json edge_settings
if ($LASTEXITCODE -ne 0) {
    throw 'Could not read Terraform edge settings.'
}
$settings = $json | ConvertFrom-Json -AsHashtable
$lines = [System.Collections.Generic.List[string]]::new()
$seen = [System.Collections.Generic.HashSet[string]]::new()
foreach ($line in Get-Content -LiteralPath $envPath) {
    if ($line -match '^\s*([A-Za-z_][A-Za-z0-9_]*)=' -and $settings.ContainsKey($Matches[1])) {
        $key = $Matches[1]
        if ($seen.Add($key)) {
            $lines.Add("$key=`"$($settings[$key])`"")
        }
    } else {
        $lines.Add($line)
    }
}
foreach ($key in $settings.Keys) {
    if ($seen.Add($key)) {
        $lines.Add("$key=`"$($settings[$key])`"")
    }
}
Set-Content -LiteralPath $envPath -Value $lines -Encoding utf8NoBOM
Write-Output 'Updated .env with Terraform Cognito settings.'
