param([string]$OutputDir = '', [switch]$Test)
$ErrorActionPreference = 'Stop'
$repoRoot = Split-Path -Parent $PSScriptRoot
if ([string]::IsNullOrWhiteSpace($OutputDir)) { $OutputDir = Join-Path $repoRoot '.codex-cache\native-dll-build' }
$OutputDir = [IO.Path]::GetFullPath($OutputDir)
New-Item -ItemType Directory -Path $OutputDir -Force | Out-Null
# Import the installed x64 toolchain into this process only. TDM-GCC's static
# pthread runtime shares state across DLLs and cannot safely unload here.
if (-not (Get-Command cl.exe -ErrorAction SilentlyContinue)) {
    $vswhere = Join-Path ${env:ProgramFiles(x86)} 'Microsoft Visual Studio\Installer\vswhere.exe'
    $installation = & $vswhere -latest -products '*' -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 -property installationPath
    if (-not $installation) { throw 'MSVC x64 build tools are required to build the native LiteApp DLL' }
    & (Join-Path $installation 'Common7\Tools\Launch-VsDevShell.ps1') -Arch amd64 -HostArch amd64 -SkipAutomaticLocation
}
$nativeRoot = Join-Path $repoRoot 'native\liteapp'
$minhookRoot = Join-Path $repoRoot 'native\third_party\minhook'
$objects = @()
foreach ($file in @('buffer.c','hook.c','trampoline.c','hde\hde64.c')) {
    $object = Join-Path $OutputDir (([IO.Path]::GetFileNameWithoutExtension($file))+'.obj')
    & cl.exe /nologo /c /O2 /MT /DUNICODE /D_UNICODE (Join-Path $minhookRoot ('src\'+$file)) "/Fo$object"
    if ($LASTEXITCODE -ne 0) { throw "Compile MinHook failed: $file" }
    $objects += $object
}
$assembly = Join-Path $OutputDir 'hooks_x64.obj'
& ml64.exe /nologo /c "/Fo$assembly" (Join-Path $nativeRoot 'hooks_x64.asm')
if ($LASTEXITCODE -ne 0) { throw 'Compile x64 hook stubs failed' }
$objects += $assembly
$flags = @('/nologo','/std:c++17','/O2','/W4','/EHsc','/MT','/DUNICODE','/D_UNICODE','/D_WIN32_WINNT=0x0A00',"/Fo$OutputDir\")
if ($Test) {
    $testExe = Join-Path $OutputDir 'native-hooks-test.exe'
    & cl.exe @flags (Join-Path $nativeRoot 'hooks_test.cpp') @objects /link "/OUT:$testExe" /MACHINE:X64
    if ($LASTEXITCODE -ne 0) { throw 'Native hook ABI test build failed' }
    & $testExe
    if ($LASTEXITCODE -ne 0) { throw 'Native hook ABI test failed' }
} else {
    $sources = @('memory.cpp','capture.cpp','pages.cpp','bridge.cpp') | ForEach-Object { Join-Path $nativeRoot $_ }
    $dll = Join-Path $OutputDir 'wx_channel_liteapp.dll'
    & cl.exe @flags /LD @sources @objects /link "/OUT:$dll" "/IMPLIB:$OutputDir\wx_channel_liteapp.lib" /MACHINE:X64 bcrypt.lib advapi32.lib user32.lib
    if ($LASTEXITCODE -ne 0) { throw 'Native LiteApp DLL build failed' }
    Get-Item -LiteralPath $dll | Select-Object FullName,Length
}
