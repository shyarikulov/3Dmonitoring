# Builds the offline server package: release/infra3d-<version>.tar.gz
# Runs on the developer PC and uses only docker (images are built and packed inside Docker).
#   powershell -ExecutionPolicy Bypass -File scripts/release.ps1
param([string]$Version)
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)

if (-not $Version) {
  $Version = (Select-String -Path docker-compose.yml -Pattern 'image: infra3d/backend:(\S+)').Matches[0].Groups[1].Value
}
$name = "infra3d-$Version"
$dir = "release/$name"

Write-Host "==> Image'lar yig'ilmoqda ($Version)"
docker compose build api web
if ($LASTEXITCODE) { throw 'build failed' }

# exactly the images the production services use (lab/tools profiles are not included)
$images = docker compose config --images | Sort-Object -Unique
if ($LASTEXITCODE -or -not $images) { throw 'compose config failed' }
foreach ($i in $images) {
  docker image inspect $i *> $null
  if ($LASTEXITCODE) { docker pull $i; if ($LASTEXITCODE) { throw "image not available: $i" } }
}

if (Test-Path $dir) { Remove-Item -Recurse -Force $dir }
if (Test-Path "release/$name.tar.gz") { Remove-Item -Force "release/$name.tar.gz" }
New-Item -ItemType Directory -Force "$dir/scripts" | Out-Null

Write-Host "==> Image'lar arxivlanmoqda: $($images -join ', ')"
docker save -o "$dir/images.tar" @images
if ($LASTEXITCODE) { throw 'docker save failed' }

Copy-Item docker-compose.yml, .env.example -Destination $dir
Copy-Item deploy/install.sh, deploy/upgrade.sh, deploy/deploy.sh, deploy/DEPLOY.md -Destination $dir
Copy-Item scripts/init-env.sh, scripts/backup.sh -Destination "$dir/scripts"
$built = Get-Date -Format 'yyyy-MM-dd HH:mm'
@("Infra3D $Version", "Yig'ilgan: $built", 'Image''lar:') + ($images | ForEach-Object { "  $_" }) |
  Set-Content -Encoding ascii "$dir/VERSION"

Write-Host "==> Nazorat yig'indilari va arxiv"
docker run --rm -v "${PWD}/release:/r" -w "/r/$name" alpine:3.20 sh -c @"
set -e
sed -i 's/\r`$//' *.sh scripts/*.sh VERSION
chmod 755 *.sh scripts/*.sh
sha256sum images.tar docker-compose.yml install.sh upgrade.sh deploy.sh scripts/init-env.sh scripts/backup.sh > SHA256SUMS
cd .. && tar czf $name.tar.gz $name && sha256sum $name.tar.gz > $name.tar.gz.sha256 && cp $name/deploy.sh deploy.sh && cp $name/DEPLOY.md DEPLOY.md
ls -lh $name.tar.gz
"@
if ($LASTEXITCODE) { throw 'packing failed' }
Write-Host "==> Tayyor. Serverdagi /home/user/3Ddeploy ga yuklang: release/$name.tar.gz, release/$name.tar.gz.sha256, release/deploy.sh"
Write-Host "    So'ng serverda: sudo sh /home/user/3Ddeploy/deploy.sh"
