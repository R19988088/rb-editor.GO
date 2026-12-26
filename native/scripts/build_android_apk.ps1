# 构建 Android APK：SDL3 原生库 + Go c-shared(libmain.so) + SDLActivity Java 壳 + 资源/清单。
# 不依赖 Gradle/AndroidX，只使用 Android SDK + NDK + JDK，便于在任意 Windows 开发机复现。
param(
    [ValidateSet('arm64-v8a', 'x86_64')]
    [string]$Abi = 'arm64-v8a',
    [string]$Ndk = 'E:\000 app\Android_dev\android-sdk\ndk\27.3.13750724',
    [string]$Sdk = 'E:\000 app\Android_dev\android-sdk',
    [string]$Jdk = 'E:\000 app\Android_dev\jdk21',
    [string]$BuildTools = '35.0.0',
    [string]$Platform = 'android-35',
    [int]$MinSdk = 28,
    [int]$TargetSdk = 35,
    [string]$SdlVersion = '3.4.0',
    [switch]$ForceRebuildSdl
)

$ErrorActionPreference = 'Stop'
$native = Split-Path -Parent $PSScriptRoot
$repo = Split-Path -Parent $native
$buildRoot = Join-Path $native 'build\android'
$work = Join-Path $buildRoot $Abi
$sdlCache = Join-Path $native "third_party\sdl3\android\$Abi\libSDL3.so"
$bt = Join-Path $Sdk "build-tools\$BuildTools"
$androidJar = Join-Path $Sdk "platforms\$Platform\android.jar"
$d8Jar = Join-Path $bt 'lib\d8.jar'
$apksignerJar = Join-Path $bt 'lib\apksigner.jar'
$aapt2 = Join-Path $bt 'aapt2.exe'
$zipalign = Join-Path $bt 'zipalign.exe'
$javac = Join-Path $Jdk 'bin\javac.exe'
$java = Join-Path $Jdk 'bin\java.exe'
$keytool = Join-Path $Jdk 'bin\keytool.exe'

foreach ($p in @($Ndk, $Sdk, $Jdk, $bt, $androidJar, $aapt2, $zipalign, $d8Jar, $apksignerJar, $javac, $java, $keytool)) {
    if (-not (Test-Path -LiteralPath $p)) { throw "缺少构建依赖: $p" }
}

function Invoke-Checked {
    param([string]$Exe, [string[]]$ArgList, [string]$Label)
    & $Exe @ArgList
    if ($LASTEXITCODE -ne 0) { throw "$Label 失败 (exit=$LASTEXITCODE)" }
}

function Ensure-SDL3-Android {
    if ((Test-Path -LiteralPath $sdlCache) -and -not $ForceRebuildSdl) { return }
    Write-Host "[1/5] 构建 SDL3 $SdlVersion ($Abi)..."
    $sdlRoot = Join-Path $native "third_party\sdl3\src\SDL-release-$SdlVersion"
    $archive = Join-Path $native "third_party\sdl3\SDL3-$SdlVersion-src.tar.gz"
    if (-not (Test-Path -LiteralPath (Join-Path $sdlRoot 'CMakeLists.txt'))) {
        New-Item -ItemType Directory -Force (Split-Path $archive) | Out-Null
        if (-not (Test-Path -LiteralPath $archive)) {
            & curl.exe -L --fail --retry 3 --max-time 300 -o $archive "https://github.com/libsdl-org/SDL/archive/refs/tags/release-$SdlVersion.tar.gz"
            if ($LASTEXITCODE -ne 0) { throw 'SDL3 源码下载失败' }
        }
        $extractDir = Join-Path $native 'third_party\sdl3\src'
        New-Item -ItemType Directory -Force $extractDir | Out-Null
        $archiveLeaf = Split-Path -Leaf $archive
        Push-Location $extractDir
        try { Invoke-Checked 'tar.exe' @('-xzf', (Join-Path '..' $archiveLeaf)) '解压 SDL3 源码' } finally { Pop-Location }
    }
    $sdlBuild = Join-Path $native "third_party\sdl3\build\android-$Abi"
    if (Test-Path -LiteralPath $sdlBuild) { Remove-Item -Recurse -Force -LiteralPath $sdlBuild }
    $cmake = Join-Path $PSScriptRoot '..\..\..\Android_dev\android-sdk\cmake\bin\cmake.exe'
    $cmakeCmd = Get-Command cmake -ErrorAction SilentlyContinue
    $cmakeExe = if ($cmakeCmd) { $cmakeCmd.Source } elseif (Test-Path -LiteralPath $cmake) { (Resolve-Path -LiteralPath $cmake).Path } else { 'cmake' }
    $toolchain = Join-Path $Ndk 'build\cmake\android.toolchain.cmake'
    Invoke-Checked $cmakeExe @(
        '-S', $sdlRoot, '-B', $sdlBuild, '-G', 'Ninja',
        "-DCMAKE_TOOLCHAIN_FILE=$toolchain",
        "-DANDROID_ABI=$Abi",
        "-DANDROID_PLATFORM=android-$MinSdk",
        '-DCMAKE_BUILD_TYPE=Release',
        '-DSDL_SHARED=ON', '-DSDL_STATIC=OFF', '-DSDL_TESTS=OFF', '-DSDL_EXAMPLES=OFF', '-DSDL_TEST_LIBRARY=OFF',
        '-DCMAKE_SHARED_LINKER_FLAGS=-Wl,-z,max-page-size=16384'
    ) 'SDL3 CMake 配置'
    Invoke-Checked $cmakeExe @('--build', $sdlBuild, '--target', 'SDL3-shared', '-j', '4') 'SDL3 编译'
    $so = (Get-ChildItem -LiteralPath $sdlBuild -Recurse -Filter 'libSDL3.so' | Select-Object -First 1).FullName
    if (-not $so) { throw '未找到编译出的 libSDL3.so' }
    New-Item -ItemType Directory -Force (Split-Path $sdlCache) | Out-Null
    Copy-Item -LiteralPath $so -Destination $sdlCache -Force
}

Ensure-SDL3-Android

New-Item -ItemType Directory -Force $work | Out-Null
$goArch = switch ($Abi) { 'arm64-v8a' { 'arm64' } 'x86_64' { 'amd64' } }
$clangPrefix = switch ($Abi) { 'arm64-v8a' { 'aarch64-linux-android' } 'x86_64' { 'x86_64-linux-android' } }
$ndkBin = Join-Path $Ndk 'toolchains\llvm\prebuilt\windows-x86_64\bin'
$clangCmd = Join-Path $ndkBin "$clangPrefix$MinSdk-clang.cmd"
$clangXXCmd = Join-Path $ndkBin "$clangPrefix$MinSdk-clang++.cmd"
if (-not (Test-Path -LiteralPath $clangCmd)) { throw "未找到 NDK clang: $clangCmd" }

# cgo 在 Windows 下不能直接接受带空格的编译器路径，生成无空格 .cmd 包装器。
$ccWrap = Join-Path $env:TEMP "rbeditor_android_cc_$Abi.cmd"
$cxxWrap = Join-Path $env:TEMP "rbeditor_android_cxx_$Abi.cmd"
Set-Content -LiteralPath $ccWrap -Encoding Ascii -Value "@`"$clangCmd`" %*"
Set-Content -LiteralPath $cxxWrap -Encoding Ascii -Value "@`"$clangXXCmd`" %*"

Write-Host "[2/5] 构建 Go libmain.so ($goArch)..."
$libMain = Join-Path $work 'libmain.so'
$tmpDir = Join-Path $native 'build\tmp'
New-Item -ItemType Directory -Force $tmpDir | Out-Null
$oldEnv = @{
    GOOS = $env:GOOS; GOARCH = $env:GOARCH; CGO_ENABLED = $env:CGO_ENABLED
    CC = $env:CC; CXX = $env:CXX; CGO_CFLAGS = $env:CGO_CFLAGS
    CGO_LDFLAGS = $env:CGO_LDFLAGS; GOTMPDIR = $env:GOTMPDIR
}
try {
    $env:GOOS = 'android'; $env:GOARCH = $goArch; $env:CGO_ENABLED = '1'
    $env:CC = $ccWrap; $env:CXX = $cxxWrap
    $env:CGO_CFLAGS = '-O2'
    $env:CGO_LDFLAGS = '-Wl,-z,max-page-size=16384'
    $env:GOTMPDIR = $tmpDir
    Push-Location $native
    try {
        Invoke-Checked 'go' @('build', '-p', '1', '-buildmode=c-shared', '-trimpath', '-ldflags', '-s -w', '-o', $libMain, './cmd/sdl3app') 'Go Android 构建'
    } finally { Pop-Location }
} finally {
    foreach ($k in $oldEnv.Keys) {
        if ($null -eq $oldEnv[$k]) { Remove-Item "Env:$k" -ErrorAction SilentlyContinue } else { Set-Item "Env:$k" $oldEnv[$k] }
    }
}

Write-Host '[3/5] 编译资源与 Java...'
$androidDir = Join-Path $native 'android'
$manifest = Join-Path $androidDir 'AndroidManifest.xml'
$resDir = Join-Path $androidDir 'res'
$javaDir = Join-Path $androidDir 'java'
$resZip = Join-Path $work 'res.zip'
$genDir = Join-Path $work 'gen'
$classesDir = Join-Path $work 'classes'
$dexDir = Join-Path $work 'dex'
$baseApk = Join-Path $work 'base.apk'
foreach ($d in @($genDir, $classesDir, $dexDir)) {
    if (Test-Path -LiteralPath $d) { Remove-Item -Recurse -Force -LiteralPath $d }
    New-Item -ItemType Directory -Force $d | Out-Null
}
Invoke-Checked $aapt2 @('compile', '--dir', $resDir, '-o', $resZip) 'aapt2 compile'
Invoke-Checked $aapt2 @(
    'link', '-o', $baseApk,
    '-I', $androidJar,
    '--manifest', $manifest,
    '-R', $resZip,
    '--java', $genDir,
    '--min-sdk-version', "$MinSdk",
    '--target-sdk-version', "$TargetSdk",
    '--version-code', '1', '--version-name', '1.0.0',
    '--auto-add-overlay'
) 'aapt2 link'

$javaFiles = @(Get-ChildItem -LiteralPath $javaDir -Recurse -Filter '*.java' | ForEach-Object FullName)
$javaFiles += @(Get-ChildItem -LiteralPath $genDir -Recurse -Filter '*.java' | ForEach-Object FullName)
$javaArgs = @('-encoding', 'UTF-8', '-source', '8', '-target', '8', '-classpath', $androidJar, '-d', $classesDir) + $javaFiles
Invoke-Checked $javac $javaArgs 'javac'

$classFiles = @(Get-ChildItem -LiteralPath $classesDir -Recurse -Filter '*.class' | ForEach-Object FullName)
$d8Args = @('-cp', $d8Jar, 'com.android.tools.r8.D8', '--lib', $androidJar, '--min-api', "$MinSdk", '--output', $dexDir) + $classFiles
Invoke-Checked $java $d8Args 'd8'

Write-Host '[4/5] 打包与签名...'
$unsigned = Join-Path $work 'unsigned.apk'
$aligned = Join-Path $work 'aligned.apk'
$outApk = Join-Path $buildRoot "RBEditor-android-$Abi.apk"
Copy-Item -LiteralPath $baseApk -Destination $unsigned -Force
Add-Type -AssemblyName System.IO.Compression.FileSystem
$zip = [System.IO.Compression.ZipFile]::Open($unsigned, [System.IO.Compression.ZipArchiveMode]::Update)
try {
    [System.IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, (Join-Path $dexDir 'classes.dex'), 'classes.dex', [System.IO.Compression.CompressionLevel]::Optimal) | Out-Null
    $libs = @(
        @{ Path = $libMain; Name = "lib/$Abi/libmain.so" },
        @{ Path = $sdlCache; Name = "lib/$Abi/libSDL3.so" }
    )
    foreach ($lib in $libs) {
        [System.IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, $lib.Path, $lib.Name, [System.IO.Compression.CompressionLevel]::Optimal) | Out-Null
    }
} finally { $zip.Dispose() }

Invoke-Checked $zipalign @('-f', '-P', '16', '4', $unsigned, $aligned) 'zipalign'

$keystore = Join-Path $androidDir 'debug.keystore'
if (-not (Test-Path -LiteralPath $keystore)) {
    Invoke-Checked $keytool @(
        '-genkeypair', '-keystore', $keystore, '-storepass', 'android',
        '-alias', 'androiddebugkey', '-keypass', 'android',
        '-keyalg', 'RSA', '-keysize', '2048', '-validity', '10000',
        '-dname', 'CN=Android Debug,O=Android,C=US'
    ) '生成 debug keystore'
}
Invoke-Checked $java @(
    '-jar', $apksignerJar, 'sign',
    '--ks', $keystore, '--ks-key-alias', 'androiddebugkey',
    '--ks-pass', 'pass:android', '--key-pass', 'pass:android',
    '--out', $outApk, $aligned
) 'apksigner sign'
Invoke-Checked $java @('-jar', $apksignerJar, 'verify', '--verbose', $outApk) 'apksigner verify'

Write-Host "[5/5] 完成: $outApk ($((Get-Item -LiteralPath $outApk).Length) bytes)"