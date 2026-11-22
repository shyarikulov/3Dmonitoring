# PreToolUse hook: Write/Edit/NotebookEdit faqat loyiha papkasi ichida ruxsat etiladi.

$ErrorActionPreference = 'Stop'
try {
    $data = [Console]::In.ReadToEnd() | ConvertFrom-Json
} catch {
    exit 0
}

$path = $data.tool_input.file_path
if (-not $path) { $path = $data.tool_input.notebook_path }
if (-not $path) { exit 0 }

$root = $env:CLAUDE_PROJECT_DIR
if (-not $root) { $root = Split-Path (Split-Path $PSScriptRoot -Parent) -Parent }

try {
    $rootFull = [IO.Path]::GetFullPath($root).TrimEnd('\', '/') + '\'
    $target = [IO.Path]::GetFullPath(($path -replace '/', '\'))
} catch {
    [Console]::Error.WriteLine("BLOKLANDI: yo'lni aniqlab bo'lmadi: $path")
    exit 2
}

if (-not $target.StartsWith($rootFull, [StringComparison]::OrdinalIgnoreCase)) {
    [Console]::Error.WriteLine("BLOKLANDI: '$target' loyiha papkasidan tashqarida. Faqat '$rootFull' ichida ishlash mumkin. Vaqtinchalik fayllar uchun loyiha ichidagi .tmp/ papkasidan foydalaning.")
    exit 2
}
exit 0
