$ErrorActionPreference = "Stop"

$RootDir = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location $RootDir

if (Test-Path ".env") {
    Get-Content ".env" | ForEach-Object {
        $line = $_.Trim()
        if ($line -and -not $line.StartsWith("#") -and $line -match "^([^=]+)=(.*)$") {
            $k = $Matches[1].Trim()
            $v = $Matches[2].Trim().Trim('"').Trim("'")
            if (-not [Environment]::GetEnvironmentVariable($k)) {
                [Environment]::SetEnvironmentVariable($k, $v, "Process")
            }
        }
    }
}

if (-not (Test-Path "frontend\node_modules")) {
    npm --prefix frontend ci
}

npm --prefix frontend run build

# Embed Windows icon, DPI-aware manifest, and version metadata if go-winres is available
if (Get-Command go-winres -ErrorAction SilentlyContinue) {
    go-winres make --in build\winres\winres.json
} elseif (Test-Path "build\winres\winres.json") {
    Write-Host "Embedding Windows resources via go-winres..."
    go run github.com/tc-hib/go-winres@latest make --in build\winres\winres.json
}

$appVer = if ($env:APP_VERSION) { $env:APP_VERSION } elseif (Test-Path "VERSION") { (Get-Content "VERSION" -Raw).Trim() } else { "1.0.0" }
$ldflags = @("-H", "windowsgui", "-X", "main.appVersion=$appVer")
if ($env:TG_API_ID -and $env:TG_API_HASH) {
    $ldflags += "-X", "main.defaultAPIID=$($env:TG_API_ID)"
    $ldflags += "-X", "main.defaultAPIHash=$($env:TG_API_HASH)"
}

$out = if ($env:OUT) { $env:OUT } else { "tgcleaner.exe" }
go build -ldflags ($ldflags -join " ") -o $out .
Write-Host "Built $out"

if ($env:SIGN_CERT_PFX) {
    $signArgs = @("sign", "/fd", "SHA256", "/tr", "http://timestamp.digicert.com", "/td", "SHA256", "/f", $env:SIGN_CERT_PFX)
    if ($env:SIGN_CERT_PASSWORD) {
        $signArgs += "/p", $env:SIGN_CERT_PASSWORD
    }
    $signArgs += $out
    & signtool.exe @signArgs
    if ($LASTEXITCODE -ne 0) { throw "signtool failed" }
    Write-Host "Signed $out with PFX certificate"
} elseif ($env:SIGN_CERT_THUMBPRINT) {
    & signtool.exe sign /fd SHA256 /tr http://timestamp.digicert.com /td SHA256 /sha1 $env:SIGN_CERT_THUMBPRINT $out
    if ($LASTEXITCODE -ne 0) { throw "signtool failed" }
    Write-Host "Signed $out with certificate store thumbprint"
} elseif ($env:SIGN_SELF_SIGNED -eq "1") {
    $subject = "CN=TG Cleaner Local"
    $cert = Get-ChildItem Cert:\CurrentUser\My -CodeSigningCert | Where-Object { $_.Subject -eq $subject } | Select-Object -First 1
    if (-not $cert) {
        $cert = New-SelfSignedCertificate -Type CodeSigningCert -Subject $subject -CertStoreLocation Cert:\CurrentUser\My
    }
    $sig = Set-AuthenticodeSignature -FilePath $out -Certificate $cert -HashAlgorithm SHA256
    if ($sig.Status -eq "UnknownError") { throw "Self-signed Authenticode signing failed: $($sig.StatusMessage)" }
    Write-Host "Signed $out with local self-signed certificate ($($cert.Thumbprint))"
} else {
    Write-Host "Skipped Authenticode signing (set SIGN_CERT_PFX, SIGN_CERT_THUMBPRINT, or SIGN_SELF_SIGNED=1)"
}

Get-AuthenticodeSignature -FilePath $out | Format-List Status, SignerCertificate
