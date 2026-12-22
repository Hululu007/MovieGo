#!/usr/bin/env bash
# Build the bridge service jar (companion-service.jar).
# Requires JDK 25+ (javac, jar, java) on PATH or in JAVA_HOME.
set -euo pipefail
cd "$(dirname "$0")"

BUILD_DIR="build"
CLASSES="$BUILD_DIR/classes"
DEPS="$BUILD_DIR/deps"
DIST="../resources/bridge"

if ! command -v javac >/dev/null 2>&1; then
  if [ -n "${JAVA_HOME:-}" ] && [ -x "$JAVA_HOME/bin/javac" ]; then
    PATH="$JAVA_HOME/bin:$PATH"
  else
    echo "error: javac not found. Install a JDK 25+ or set JAVA_HOME." >&2
    exit 1
  fi
fi

rm -rf "$CLASSES" "$DEPS"
mkdir -p "$CLASSES" "$DEPS" "$DIST"

# Classpath for compilation: lib/*.jar plus lib-unidbg/*.jar (compile-time only).
CP=""
for jarfile in lib/*.jar lib-unidbg/*.jar; do
  [ -e "$jarfile" ] || continue
  CP="${CP:+$CP:}$jarfile"
done

# 1. Compile all Java sources.
find src -name '*.java' | LC_ALL=C sort > "$BUILD_DIR/sources.txt"
echo "[bridge] compiling $(wc -l < "$BUILD_DIR/sources.txt") source files..."
javac -J-Dfile.encoding=UTF-8 -encoding UTF-8 -nowarn \
  -d "$CLASSES" -cp "$CP" "@$BUILD_DIR/sources.txt"

# 2. Unpack runtime dependency jars into the classes directory (fat jar),
#    with Android-flavoured org.json taking precedence over the plain one.
echo "[bridge] unpacking $(ls lib/*.jar | wc -l) dependency jars..."
for lib in lib/*.jar; do
  name="$(basename "$lib" .jar)"
  depdir="$DEPS/$name"
  mkdir -p "$depdir"
  (cd "$depdir" && jar xf "../../../$lib")
  case "$name" in
    json-2*)
      rm -rf "$depdir/org"
      ;;
  esac
  rm -rf "$depdir/META-INF/MANIFEST.MF"
  cp -R "$depdir/." "$CLASSES/"
done

# Merge META-INF/services entries contributed by the dependencies.
mkdir -p "$CLASSES/META-INF/services"
for depdir in "$DEPS"/*; do
  [ -d "$depdir/META-INF/services" ] || continue
  for svc in "$depdir/META-INF/services"/*; do
    [ -f "$svc" ] || continue
    fname="$(basename "$svc")"
    out="$CLASSES/META-INF/services/$fname"
    while IFS= read -r line; do
      trimmed="$(printf '%s' "$line" | tr -d '\r' | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
      [ -n "$trimmed" ] || continue
      grep -qxF "$trimmed" "$out" 2>/dev/null || printf '%s\n' "$trimmed" >> "$out"
    done < "$svc"
  done
done

# 3. Instrument OkHttp's builder for optional debug logging (best effort).
BUILDER="$CLASSES/okhttp3/OkHttpClient\$Builder.class"
if [ -f "$BUILDER" ]; then
  echo "[bridge] patching OkHttp builder..."
  java -cp "$CLASSES:$CP" com.fongmi.companion.agent.PatchOkHttp "$BUILDER" || \
    echo "[bridge] warning: PatchOkHttp failed; HTTP debug logging will be off" >&2
fi

# 4. Bundle bridge resources (rules, scripts, licenses).
if [ -d resources ]; then
  cp -R resources/. "$CLASSES/"
fi

# 5. Manifest and jar.
cat > "$BUILD_DIR/MANIFEST.MF" <<'EOF'
Manifest-Version: 1.0
Main-Class: com.fongmi.companion.Main
Class-Path: libs/bcprov-jdk18on-1.78.1.jar lib-unidbg/jna-5.14.0.jar lib-unidbg/jna-platform-5.14.0.jar
Premain-Class: com.fongmi.companion.agent.HttpLogAgent
Agent-Class: com.fongmi.companion.agent.HttpLogAgent
Can-Retransform-Classes: true

EOF

TMP_JAR="$DIST/companion-service.tmp.jar"
rm -f "$TMP_JAR"
jar cfm "$TMP_JAR" "$BUILD_DIR/MANIFEST.MF" -C "$CLASSES" .
mv -f "$TMP_JAR" "$DIST/companion-service.jar"

# 6. Runtime side directories next to the jar.
rm -rf "$DIST/libs" "$DIST/lib-unidbg" "$DIST/pyshell"
mkdir -p "$DIST/libs" "$DIST/lib-unidbg"
cp libs/*.jar "$DIST/libs/" 2>/dev/null || true
cp lib-unidbg/*.jar "$DIST/lib-unidbg/" 2>/dev/null || true
cp -R pyshell "$DIST/pyshell"

echo "[bridge] built $DIST/companion-service.jar ($(du -h "$DIST/companion-service.jar" | cut -f1))"
