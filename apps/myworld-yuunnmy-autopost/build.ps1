# 오토 포스팅 빌드: venv → requirements 설치 → pytest → PyInstaller(--onedir) → zip(make_zip.py, 경로 구분자 /)과 sha256 출력.
# 쓰는 법(Windows PowerShell): powershell -ExecutionPolicy Bypass -File build.ps1
$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath $PSScriptRoot
$env:PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD = '1'

function Invoke-Step([string]$Name, [scriptblock]$Block) {
    Write-Host "▶ $Name"
    & $Block
    if ($LASTEXITCODE -ne 0) { throw "$Name 실패 (종료 코드 $LASTEXITCODE)" }
}

if (-not (Test-Path -LiteralPath '.venv\Scripts\python.exe')) {
    Invoke-Step 'venv 만들기 (Python 3.12)' { py -3.12 -m venv .venv }
}
$python = Join-Path $PSScriptRoot '.venv\Scripts\python.exe'

Invoke-Step 'requirements 설치' { & $python -m pip install --disable-pip-version-check -q -r requirements-dev.txt }
Invoke-Step 'pytest' { & $python -m pytest }

$version = (& $python -c 'from autopost.version import VERSION; print(VERSION)').Trim()
foreach ($dir in 'build', 'dist') {
    if (Test-Path -LiteralPath $dir) { Remove-Item -LiteralPath $dir -Recurse -Force }
}

Invoke-Step 'PyInstaller' {
    & $python -m PyInstaller --noconfirm --clean --onedir --windowed --name AutoPosting `
        --paths $PSScriptRoot --add-data "$PSScriptRoot\autopost\naver-editor.json;autopost" `
        --specpath build "$PSScriptRoot\autopost\__main__.py"
}

$zip = Join-Path 'dist' "autopost-$version-win64.zip"
Invoke-Step 'zip (경로 구분자 /)' { & $python make_zip.py 'dist\AutoPosting' $zip }
$hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $zip).Hash.ToLowerInvariant()
$size = (Get-Item -LiteralPath $zip).Length
Write-Host ''
Write-Host "zip: $((Resolve-Path -LiteralPath $zip).Path)"
Write-Host "크기: $size bytes"
Write-Host "sha256: $hash"
