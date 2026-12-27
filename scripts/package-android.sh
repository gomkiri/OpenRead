#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
project_root=$PWD
generated="$project_root/android/app/build/openread"
dictionary=${ECDICT_DB:-"$project_root/dictionary/ecdict.db"}

: "${ANDROID_HOME:?Set ANDROID_HOME to an SDK with platform 35, build tools 35.0.0 and NDK 28.2.13676358}"
export ANDROID_NDK_HOME=${ANDROID_NDK_HOME:-"$ANDROID_HOME/ndk/28.2.13676358"}
gradle_command=${OPENREAD_GRADLE:-gradle}

if [[ ! -f "$dictionary" ]]; then
  printf 'Prepared ECDICT database missing. Generate it with scripts/package-release.sh or set ECDICT_DB.\n' >&2
  exit 1
fi

mkdir -p "$generated/assets" "$generated/bin" "$project_root/dist"
npm --prefix web run build:android
python3 - "$generated/assets/web" <<'PY'
import pathlib
import shutil
import sys

target = pathlib.Path(sys.argv[1])
if target.exists():
    shutil.rmtree(target)
shutil.copytree('web/dist-android', target)
PY
cp "$dictionary" "$generated/assets/ecdict.db"
cp licenses/ECDICT.txt "$generated/assets/ECDICT.txt"
python3 - "$generated/assets/ecdict.db" "$generated/assets/dictionary.version" <<'PY'
import hashlib
import pathlib
import sys

dictionary, metadata = map(pathlib.Path, sys.argv[1:])
with dictionary.open('rb') as source:
    digest = hashlib.file_digest(source, 'sha256').hexdigest()
metadata.write_text(f'{digest}\n{dictionary.stat().st_size}\n', encoding='ascii')
PY

(
  cd android/bind
  GOBIN="$generated/bin" go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
  export PATH="$generated/bin:$PATH"
  gomobile bind -target=android/arm64 -androidapi 26 -javapkg org.openread.bridge \
    -o "$generated/openread.aar" openread/mobile
)

"$gradle_command" --project-dir "$project_root/android" --no-daemon :app:assembleDebug
cp android/app/build/outputs/apk/debug/app-debug.apk dist/openread-android-arm64.apk
printf 'Created dist/openread-android-arm64.apk\n'
