#!/usr/bin/env bash
# Downloads and stages the portable JRE and Python runtimes shipped with the
# app. The archives are cached under .mygo/ and the staged directories under
# resources/<platform>/ are ignored by Git; both are recreated on demand.
set -euo pipefail
cd "$(dirname "$0")/.."

RUNTIMES_STAMP="jre25.0.5.1_2-python3.12.16_20261215-1"
CACHE=".mygo/runtime-cache"
STAMPS=".mygo/runtime-stamps"

JRE_VERSION="jdk-25.0.5.1+2"
JRE_LINUX_URL="https://github.com/adoptium/temurin25-binaries/releases/download/jdk-25.0.5.1%2B2/OpenJDK25U-jre_x64_linux_hotspot_25.0.5.1_2.tar.gz"
JRE_LINUX_SHA="2edef9e4f81ec5ee426d023336d4cfbd7b4644e99884e7a73a6a867b70b17acf"
JRE_WINDOWS_URL="https://github.com/adoptium/temurin25-binaries/releases/download/jdk-25.0.5.1%2B2/OpenJDK25U-jre_x64_windows_hotspot_25.0.5.1_2.zip"
JRE_WINDOWS_SHA="3260a1b9899f30ac80d737daafc053042c525249f52d066101fbf81d78d73f25"

PYTHON_LINUX_URL="https://github.com/astral-sh/python-build-standalone/releases/download/20261215/cpython-3.12.16%2B20261215-x86_64-unknown-linux-gnu-install_only_stripped.tar.gz"
PYTHON_LINUX_SHA="482ab7e324d42b0701f9ae88a8a86e9591b84a9a89d69e91d760796474609aad"
PYTHON_WINDOWS_URL="https://github.com/astral-sh/python-build-standalone/releases/download/20261215/cpython-3.12.16%2B20261215-x86_64-pc-windows-msvc-install_only_stripped.tar.gz"
PYTHON_WINDOWS_SHA="51ce1061f62891598a63d3adefd55d4e6381ac82f2d2dbc7fe352511789831da"

mkdir -p "$CACHE" "$STAMPS"

fetch() {
	local file="$1" url="$2" sha="$3"
	local path="$CACHE/$file"
	if [ -f "$path" ] && printf '%s  %s\n' "$sha" "$path" | sha256sum -c - >/dev/null 2>&1; then
		return
	fi
	rm -f "$path"
	echo "Downloading $file..." >&2
	curl -fsSL --retry 3 --retry-delay 2 -m 300 -o "$path.tmp" "$url"
	printf '%s  %s\n' "$sha" "$path.tmp" | sha256sum -c - >/dev/null
	mv "$path.tmp" "$path"
}

stage_linux() {
	local dest="resources/linux-amd64"
	local stamp="$STAMPS/linux-amd64"
	if [ -f "$stamp" ] && [ "$(cat "$stamp")" = "$RUNTIMES_STAMP" ] &&
		[ -x "$dest/runtime/jre/bin/java" ] && [ -x "$dest/bridge/pyruntime/bin/python3" ]; then
		return
	fi
	fetch "jre25-linux-amd64.tar.gz" "$JRE_LINUX_URL" "$JRE_LINUX_SHA"
	fetch "python-linux-amd64.tar.gz" "$PYTHON_LINUX_URL" "$PYTHON_LINUX_SHA"

	rm -rf "$dest/runtime" "$dest/bridge/pyruntime"
	mkdir -p "$dest/runtime" "$dest/bridge/pyruntime"
	tar -xzf "$CACHE/jre25-linux-amd64.tar.gz" -C "$dest/runtime"
	mv "$dest/runtime"/jdk-*-jre "$dest/runtime/jre"
	tar -xzf "$CACHE/python-linux-amd64.tar.gz" -C "$dest/bridge/pyruntime" --strip-components=1

	local py="$dest/bridge/pyruntime"
	cp "$py/lib/python3.12/site-packages/pip/_vendor/certifi/cacert.pem" "$py/cacert.pem"
	rm -rf "$py/include" "$py/share" "$py/lib/pkgconfig" \
		"$py/lib/tcl9" "$py/lib/tcl9.0" "$py/lib/tk9.0" "$py/lib/tk9" "$py/lib/itcl4.3.9" "$py/lib/thread3.0.7" \
		"$py"/lib/libtcl* "$py"/lib/libtk* "$py"/lib/libncursesw* \
		"$py/lib/python3.12/idlelib" "$py/lib/python3.12/tkinter" "$py/lib/python3.12/turtledemo" \
		"$py/lib/python3.12/ensurepip" "$py/lib/python3.12/test" \
		"$py/lib/python3.12/site-packages/pip" "$py"/lib/python3.12/site-packages/pip-*.dist-info
	rm -f "$py"/bin/2to3* "$py"/bin/idle* "$py"/bin/pip* "$py"/bin/pydoc* "$py"/bin/python-config*

	"$dest/runtime/jre/bin/java" -version >/dev/null 2>&1
	"$py/bin/python3" -c 'import ssl, sqlite3, urllib.request' >/dev/null
	echo "$RUNTIMES_STAMP" >"$stamp"
}

stage_windows() {
	local dest="resources/windows-amd64"
	local stamp="$STAMPS/windows-amd64"
	if [ -f "$stamp" ] && [ "$(cat "$stamp")" = "$RUNTIMES_STAMP" ] &&
		[ -f "$dest/runtime/jre/bin/java.exe" ] && [ -f "$dest/bridge/pyruntime/python.exe" ]; then
		return
	fi
	fetch "jre25-windows-amd64.zip" "$JRE_WINDOWS_URL" "$JRE_WINDOWS_SHA"
	fetch "python-windows-amd64.tar.gz" "$PYTHON_WINDOWS_URL" "$PYTHON_WINDOWS_SHA"

	rm -rf "$dest/runtime" "$dest/bridge/pyruntime"
	mkdir -p "$dest/runtime" "$dest/bridge/pyruntime"
	unzip -q "$CACHE/jre25-windows-amd64.zip" -d "$dest/runtime"
	mv "$dest/runtime"/jdk-*-jre "$dest/runtime/jre"
	tar -xzf "$CACHE/python-windows-amd64.tar.gz" -C "$dest/bridge/pyruntime" --strip-components=1

	local py="$dest/bridge/pyruntime"
	cp "$py/Lib/site-packages/pip/_vendor/certifi/cacert.pem" "$py/cacert.pem"
	rm -rf "$py/include" "$py/libs" "$py/Scripts" "$py/tcl" \
		"$py/Lib/idlelib" "$py/Lib/tkinter" "$py/Lib/turtledemo" "$py/Lib/ensurepip" "$py/Lib/test" "$py/Lib/tests" \
		"$py/Lib/site-packages/pip" "$py"/Lib/site-packages/pip-*.dist-info
	rm -f "$py/pythonw.exe" "$py"/DLLs/*test*.pyd

	[ -f "$dest/runtime/jre/bin/java.exe" ]
	[ -f "$py/python.exe" ]
	[ -f "$py/cacert.pem" ]
	echo "$RUNTIMES_STAMP" >"$stamp"
}

if [ "$#" -eq 0 ]; then
	set -- linux/amd64 windows/amd64
fi

for platform in "$@"; do
	case "$platform" in
	linux/amd64) stage_linux ;;
	windows/amd64) stage_windows ;;
	*) echo "No bundled runtime for $platform, skipping" >&2 ;;
	esac
done
