# Build the bridge service jar (companion-service.jar) on Windows.
# Requires JDK 17+ (javac, jar, java) on PATH.
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location $root

$buildDir = Join-Path $root "build"
$classes = Join-Path $buildDir "classes"
$deps = Join-Path $buildDir "deps"
$dist = Join-Path $root "../resources/bridge"
$sep = [System.IO.Path]::PathSeparator

foreach ($cmd in @("javac", "jar", "java")) {
    if (-not (Get-Command $cmd -ErrorAction SilentlyContinue)) {
        throw "$cmd not found. Install a JDK 17+ and add its bin directory to PATH."
    }
}

if (Test-Path $classes) { Remove-Item -Recurse -Force $classes }
if (Test-Path $deps) { Remove-Item -Recurse -Force $deps }
New-Item -ItemType Directory -Force -Path $classes, $deps, $dist | Out-Null

$compileJars = @()
$compileJars += Get-ChildItem -Path (Join-Path $root "lib") -Filter "*.jar"
$compileJars += Get-ChildItem -Path (Join-Path $root "lib-unidbg") -Filter "*.jar"
$classpath = ($compileJars | ForEach-Object { $_.FullName }) -join $sep

$sources = Get-ChildItem -Path (Join-Path $root "src") -Filter "*.java" -Recurse | ForEach-Object { $_.FullName }
$sourceList = Join-Path $buildDir "sources.txt"
$paths = $sources | ForEach-Object { '"' + $_.Replace('\', '/') + '"' }
[IO.File]::WriteAllLines($sourceList, [string[]]$paths, [Text.UTF8Encoding]::new($false))
Write-Host "[bridge] compiling $($sources.Count) source files..."
& javac "-J-Dfile.encoding=UTF-8" -encoding UTF-8 -nowarn -d $classes -cp $classpath "@$sourceList"
if ($LASTEXITCODE -ne 0) { throw "javac failed with exit code $LASTEXITCODE" }

Write-Host "[bridge] unpacking dependencies..."
foreach ($lib in (Get-ChildItem -Path (Join-Path $root "lib") -Filter "*.jar")) {
    $depDir = Join-Path $deps ([System.IO.Path]::GetFileNameWithoutExtension($lib.Name))
    New-Item -ItemType Directory -Force -Path $depDir | Out-Null
    Push-Location $depDir
    & jar xf $lib.FullName
    Pop-Location
    if ($LASTEXITCODE -ne 0) { throw "Failed to unpack $($lib.Name)" }
    if ($lib.Name -like "json-2*") {
        $orgJson = Join-Path $depDir "org"
        if (Test-Path $orgJson) { Remove-Item -Recurse -Force $orgJson }
    }
    $depManifest = Join-Path $depDir "META-INF/MANIFEST.MF"
    if (Test-Path $depManifest) { Remove-Item -Force $depManifest }
    Copy-Item -Path (Join-Path $depDir "*") -Destination $classes -Recurse -Force
}

$serviceDirOut = Join-Path $classes "META-INF/services"
New-Item -ItemType Directory -Force -Path $serviceDirOut | Out-Null
$serviceLines = @{}
foreach ($depDir in (Get-ChildItem -Path $deps -Directory)) {
    $svcDir = Join-Path $depDir.FullName "META-INF/services"
    if (-not (Test-Path $svcDir)) { continue }
    foreach ($svc in (Get-ChildItem -Path $svcDir -File)) {
        if (-not $serviceLines.ContainsKey($svc.Name)) {
            $serviceLines[$svc.Name] = [System.Collections.Generic.List[string]]::new()
        }
        foreach ($line in (Get-Content -Path $svc.FullName)) {
            $t = $line.Trim()
            if ($t -and -not $serviceLines[$svc.Name].Contains($t)) {
                [void]$serviceLines[$svc.Name].Add($t)
            }
        }
    }
}
foreach ($name in $serviceLines.Keys) {
    [System.IO.File]::WriteAllLines((Join-Path $serviceDirOut $name), $serviceLines[$name])
}

$builder = Join-Path $classes 'okhttp3\OkHttpClient$Builder.class'
if (Test-Path $builder) {
    Write-Host "[bridge] patching OkHttp builder..."
    & java -cp "$classes$sep$classpath" com.fongmi.companion.agent.PatchOkHttp $builder
    if ($LASTEXITCODE -ne 0) {
        Write-Host "[bridge] warning: PatchOkHttp failed; HTTP debug logging will be off"
    }
}

$resourcesDir = Join-Path $root "resources"
if (Test-Path $resourcesDir) {
    Copy-Item -Path (Join-Path $resourcesDir "*") -Destination $classes -Recurse -Force
}

$manifest = @"
Manifest-Version: 1.0
Main-Class: com.fongmi.companion.Main
Class-Path: libs/bcprov-jdk18on-1.78.1.jar lib-unidbg/jna-5.14.0.jar lib-unidbg/jna-platform-5.14.0.jar
Premain-Class: com.fongmi.companion.agent.HttpLogAgent
Agent-Class: com.fongmi.companion.agent.HttpLogAgent
Can-Retransform-Classes: true

"@
$manifestFile = Join-Path $buildDir "MANIFEST.MF"
[System.IO.File]::WriteAllText($manifestFile, $manifest, [System.Text.Encoding]::ASCII)

$tmpJar = Join-Path $dist "companion-service.tmp.jar"
if (Test-Path $tmpJar) { Remove-Item -Force $tmpJar }
Push-Location $classes
& jar cfm $tmpJar $manifestFile .
Pop-Location
if ($LASTEXITCODE -ne 0) { throw "jar failed with exit code $LASTEXITCODE" }
Move-Item -Force -LiteralPath $tmpJar -Destination (Join-Path $dist "companion-service.jar")

foreach ($pair in @(@("libs", "libs"), @("lib-unidbg", "lib-unidbg"), @("pyshell", "pyshell"))) {
    $src = Join-Path $root $pair[0]
    $dst = Join-Path $dist $pair[1]
    if (Test-Path $dst) { Remove-Item -Recurse -Force $dst }
    if (Test-Path $src) { Copy-Item -Path $src -Destination $dst -Recurse -Force }
}

Write-Host "[bridge] built $(Join-Path $dist 'companion-service.jar')"
