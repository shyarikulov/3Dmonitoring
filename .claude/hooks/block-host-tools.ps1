# PreToolUse hook: hostda toolchain buyruqlarini bloklaydi.
# Ruxsat: docker, docker compose, git va boshqa oddiy shell buyruqlari.
# Bloklanadi: npm/node/go/python/... to'g'ridan-to'g'ri hostda ishga tushirilsa.

$ErrorActionPreference = 'Stop'
try {
    $raw = [Console]::In.ReadToEnd()
    $data = $raw | ConvertFrom-Json
} catch {
    exit 0
}

$cmd = $data.tool_input.command
if (-not $cmd) { exit 0 }

$blocked = @(
    'npm','npx','pnpm','yarn','node','bun','deno','vite','tsc',
    'go','gofmt','golangci-lint','govulncheck',
    'python','python3','py','pip','pip3','uv','poetry','pytest',
    'cargo','rustc','make','cmake','gcc',
    'winget','choco','scoop','msiexec',
    'k6','trivy','psql','redis-cli','snmpwalk','snmpget','nmap'
)

# Qo'shtirnoq ichidagi matnni (masalan konteynerga uzatilgan "sh -c '...'" buyrug'ini)
# vaqtincha belgiga almashtiramiz, shunda undagi ; | && ajratuvchi sifatida hisoblanmaydi.
$quoted = New-Object System.Collections.Generic.List[string]
$masked = [regex]::Replace($cmd, '"[^"]*"|''[^'']*''', {
    param($m)
    $quoted.Add($m.Value)
    return "__Q$($quoted.Count - 1)__"
})

$segments = $masked -split '&&|\|\||;|\||\r?\n'
foreach ($seg in $segments) {
    $tokens = @($seg.Trim() -split '\s+' | Where-Object { $_ -ne '' })
    if ($tokens.Count -eq 0) { continue }
    $i = 0
    # PowerShell call operator va env o'zgaruvchilarni o'tkazib yuborish
    while ($i -lt $tokens.Count -and ($tokens[$i] -eq '&' -or $tokens[$i] -match '^[A-Za-z_][A-Za-z0-9_]*=')) { $i++ }
    if ($i -ge $tokens.Count) { continue }
    $first = $tokens[$i]
    if ($first -match '^__Q(\d+)__$') { $first = $quoted[[int]$Matches[1]] }
    $first = $first.Trim('"', "'")
    try { $name = [IO.Path]::GetFileNameWithoutExtension($first).ToLower() } catch { $name = $first.ToLower() }
    if ($blocked -contains $name) {
        [Console]::Error.WriteLine("BLOKLANDI: '$name' hostda ishga tushirilmaydi. Loyiha qoidasi: barcha build/test/dependency ishlari faqat Docker konteynerida. 'docker compose --profile tools run --rm <servis> ...' dan foydalaning (docker-only skill).")
        exit 2
    }
}
exit 0
