#!/bin/bash
set -euo pipefail

script_dir=$(cd "$(dirname "$0")" && pwd)
build_script="$script_dir/build-release.sh"

tmp=$(mktemp -d "${TMPDIR:-/tmp}/foxplay-test-build-release.XXXXXX")
trap 'rm -rf "$tmp"' EXIT

repo="$tmp/repo"
mkdir -p "$repo"
git -C "$repo" init -q
git -C "$repo" config user.name test
git -C "$repo" config user.email test@example.com
cat >"$repo/mygo.json" <<'EOF'
{
  "name": "FoxPlay",
  "identifier": "com.foxnangang.foxplay",
  "version": "0.2.99",
  "out": "build.noindex",
  "updates": {
    "github": "foxnangang/FoxPlay"
  }
}
EOF
git -C "$repo" add mygo.json
git -C "$repo" commit -qm "init"

fake_bin="$tmp/bin"
mkdir -p "$fake_bin"
cat >"$fake_bin/go" <<'EOF'
#!/bin/bash
set -euo pipefail
out=""
platform=""
prev=""
for arg in "$@"; do
  if [[ $prev == "-o" ]]; then
    out=$arg
  elif [[ $prev == "-platform" ]]; then
    platform=$arg
  fi
  prev=$arg
done
if [[ -n ${MOCK_GO_LOG:-} ]]; then
  printf '%s\n' "$platform" >>"$MOCK_GO_LOG"
fi
if [[ ${MOCK_GO_FAIL:-0} == 1 ]]; then
  mkdir -p "$out/windows-amd64"
  echo partial >"$out/windows-amd64/partial.bin"
  exit 1
fi
# Verify no external FFmpeg binaries are staged for Windows builds.
[[ ! -e resources/windows-amd64/ffmpeg.exe ]] || { echo "unexpected ffmpeg.exe in snapshot" >&2; exit 2; }
[[ ! -e resources/windows-arm64/ffmpeg.exe ]] || { echo "unexpected arm64 ffmpeg.exe in snapshot" >&2; exit 2; }
mkdir -p "$out/windows-amd64" "$out/windows-arm64" "$out/darwin-arm64"
printf 'ok-amd64\n' >"$out/windows-amd64/FoxPlay.exe"
printf 'ok-arm64\n' >"$out/windows-arm64/FoxPlay.exe"
printf 'ok\n' >"$out/darwin-arm64/FoxPlay.app"
EOF
chmod +x "$fake_bin/go"

# Seed 3 old releases (one with a leftover src/ dir) plus an unrelated darwin-arm64 dir.
mkdir -p "$repo/build.noindex/darwin-arm64" \
         "$repo/build.noindex/release-0.2.20/src" \
         "$repo/build.noindex/release-0.2.21/src" \
         "$repo/build.noindex/release-0.2.22/src"
touch -t 202611240100 "$repo/build.noindex/release-0.2.20"
touch -t 202611240200 "$repo/build.noindex/release-0.2.21"
touch -t 202611240300 "$repo/build.noindex/release-0.2.22"

# 1. --prune-only --keep 2 keeps 0.2.21 and 0.2.22, removes 0.2.20, strips leftover src/, leaves darwin-arm64.
FOXPLAY_REPO="$repo" "$build_script" --prune-only --keep 2
[[ ! -d "$repo/build.noindex/release-0.2.20" ]] || { echo "0.2.20 should be pruned" >&2; exit 1; }
[[ -d "$repo/build.noindex/release-0.2.21" && ! -d "$repo/build.noindex/release-0.2.21/src" ]] || { echo "0.2.21 kept without src" >&2; exit 1; }
[[ -d "$repo/build.noindex/release-0.2.22" && ! -d "$repo/build.noindex/release-0.2.22/src" ]] || { echo "0.2.22 kept without src" >&2; exit 1; }
[[ -d "$repo/build.noindex/darwin-arm64" ]] || { echo "darwin-arm64 must stay" >&2; exit 1; }

# 2. Failed build cleans up its partial output dir and leaves existing releases intact.
if PATH="$fake_bin:$PATH" FOXPLAY_REPO="$repo" MOCK_GO_FAIL=1 \
    "$build_script" >/dev/null 2>&1; then
  echo "expected failed build to exit non-zero" >&2
  exit 1
fi
count_after_fail=$(ls -d "$repo"/build.noindex/release-* | wc -l | tr -d ' ')
[[ $count_after_fail == "2" ]] || { echo "expected 2 releases after failed build, got $count_after_fail" >&2; exit 1; }

# 3. Successful build creates new release, includes windows/arm64 by default, prunes down to default KEEP_RELEASES=1, leaves no src/.
go_log="$tmp/go-platforms.log"
PATH="$fake_bin:$PATH" FOXPLAY_REPO="$repo" MOCK_GO_LOG="$go_log" \
  "$build_script" >/dev/null
grep -q "windows/arm64" "$go_log" || { echo "default platforms must include windows/arm64, got: $(cat "$go_log")" >&2; exit 1; }
grep -q "windows/amd64" "$go_log" || { echo "default platforms must include windows/amd64, got: $(cat "$go_log")" >&2; exit 1; }
releases=("$repo"/build.noindex/release-*)
[[ ${#releases[@]} == 1 ]] || { echo "expected 1 release after build, got ${#releases[@]}" >&2; exit 1; }
[[ -f "${releases[0]}/SOURCE_COMMIT" ]] || { echo "missing SOURCE_COMMIT" >&2; exit 1; }
[[ ! -d "${releases[0]}/src" ]] || { echo "release must not contain src/" >&2; exit 1; }
[[ -d "$repo/build.noindex/darwin-arm64" ]] || { echo "darwin-arm64 must stay" >&2; exit 1; }

# 4. --prune-only --keep 0 clears all release-* dirs.
FOXPLAY_REPO="$repo" "$build_script" --prune-only --keep 0
shopt -s nullglob
remaining=("$repo"/build.noindex/release-*)
[[ ${#remaining[@]} == 0 ]] || { echo "expected 0 releases after --keep 0" >&2; exit 1; }

# 5. --prune-only succeeds cleanly on an empty build.noindex (Bash 3.2 set -u safe).
FOXPLAY_REPO="$repo" "$build_script" --prune-only

publish_script="$script_dir/publish-release.sh"
pub_rel="$tmp/release-0.2.99"
mkdir -p "$pub_rel"
for i in 1 2 3 4; do
  printf 'archive-%d\n' "$i" >"$pub_rel/foxplay-0.2.99-part${i}.tar.gz"
done
printf '{"version":"0.2.99"}\n' >"$pub_rel/update-darwin-arm64.json"
printf 'deadbeef  foxplay-0.2.99-part1.tar.gz\n' >"$pub_rel/SHA256SUMS"

pub_log="$tmp/publish.log"
cat >"$fake_bin/wrangler" <<'EOF'
#!/bin/bash
set -euo pipefail
[[ $1 == "whoami" ]] && exit 0
sleep 0.05
if [[ ${MOCK_WRANGLER_FAIL:-0} == 1 && "$*" == *"part2"* ]]; then
  exit 1
fi
ts=$(python3 -c 'import time; print(f"{time.time():.6f}")')
printf '%s %s\n' "$ts" "$*" >>"$MOCK_PUB_LOG"
EOF
cat >"$fake_bin/gh" <<'EOF'
#!/bin/bash
set -euo pipefail
[[ $2 == "view" ]] && exit 0
printf 'GH %s\n' "$*" >>"$MOCK_PUB_LOG"
EOF
chmod +x "$fake_bin/wrangler" "$fake_bin/gh"

: >"$pub_log"
if PATH="$fake_bin:$PATH" FOXPLAY_REPO="$repo" MOCK_PUB_LOG="$pub_log" MOCK_WRANGLER_FAIL=1 \
    "$publish_script" --no-site --jobs 4 "$pub_rel" >/dev/null 2>&1; then
  echo "expected failed R2 upload to exit non-zero" >&2
  exit 1
fi
if grep -q "no-cache" "$pub_log"; then
  echo "mutable manifests must not upload when an immutable upload fails" >&2
  exit 1
fi

: >"$pub_log"
PATH="$fake_bin:$PATH" FOXPLAY_REPO="$repo" MOCK_PUB_LOG="$pub_log" \
  "$publish_script" --no-site --jobs 4 "$pub_rel" >/dev/null
python3 - "$pub_log" <<'PY'
import sys
lines = open(sys.argv[1]).read().splitlines()
imm = [float(l.split()[0]) for l in lines if "immutable" in l]
mut = [float(l.split()[0]) for l in lines if "no-cache" in l]
gh = [l for l in lines if l.startswith("GH ")]
assert len(imm) == 4 and len(mut) == 2 and len(gh) == 1, lines
assert max(imm) <= min(mut), f"immutable {max(imm)} finished after mutable {min(mut)}"
PY

# 6. Dual Windows arches (windows-amd64 + windows-arm64) with distinct bare FoxPlay.exe
#    and identical install.ps1 publish cleanly without basename collision.
win_rel="$tmp/release-win-dual-0.2.99"
mkdir -p "$win_rel/windows-amd64" "$win_rel/windows-arm64"
printf 'pe-amd64-bytes\n' >"$win_rel/windows-amd64/FoxPlay.exe"
printf 'pe-arm64-bytes-different\n' >"$win_rel/windows-arm64/FoxPlay.exe"
printf 'installer-ps1-v1\n' >"$win_rel/windows-amd64/install.ps1"
printf 'installer-ps1-v1\n' >"$win_rel/windows-arm64/install.ps1"
printf 'setup-amd64\n' >"$win_rel/windows-amd64/foxplay-setup-0.2.99-amd64.exe"
printf 'setup-arm64\n' >"$win_rel/windows-arm64/foxplay-setup-0.2.99-arm64.exe"
printf 'tar-amd64\n' >"$win_rel/windows-amd64/foxplay-0.2.99-windows-amd64.tar.gz"
printf 'tar-arm64\n' >"$win_rel/windows-arm64/foxplay-0.2.99-windows-arm64.tar.gz"
printf '{"version":"0.2.99"}\n' >"$win_rel/windows-amd64/update-windows-amd64.json"
printf '{"version":"0.2.99"}\n' >"$win_rel/windows-arm64/update-windows-arm64.json"

: >"$pub_log"
PATH="$fake_bin:$PATH" FOXPLAY_REPO="$repo" MOCK_PUB_LOG="$pub_log" \
  "$publish_script" --no-site --jobs 4 "$win_rel" >/dev/null
python3 - "$pub_log" <<'PY'
import sys
lines = open(sys.argv[1]).read().splitlines()
imm = [l for l in lines if "immutable" in l]
mut = [l for l in lines if "no-cache" in l]
gh = [l for l in lines if l.startswith("GH ")]

imm_keys = {l.split()[4] for l in imm}
mut_keys = {l.split()[4] for l in mut}
assert imm_keys == {
    "almago-releases/foxplay/foxplay-setup-0.2.99-amd64.exe",
    "almago-releases/foxplay/foxplay-setup-0.2.99-arm64.exe",
    "almago-releases/foxplay/foxplay-0.2.99-windows-amd64.tar.gz",
    "almago-releases/foxplay/foxplay-0.2.99-windows-arm64.tar.gz",
}, imm_keys
assert len(mut) == 3, mut
assert mut_keys == {
    "almago-releases/foxplay/install.ps1",
    "almago-releases/foxplay/update-windows-amd64.json",
    "almago-releases/foxplay/update-windows-arm64.json",
}, mut_keys
assert len(gh) == 1, gh
gh_line = gh[0]
assert "windows-amd64/FoxPlay.exe" in gh_line, gh_line
assert "windows-arm64/FoxPlay.exe" not in gh_line, gh_line
for want in (
    "foxplay-setup-0.2.99-amd64.exe",
    "foxplay-setup-0.2.99-arm64.exe",
    "foxplay-0.2.99-windows-amd64.tar.gz",
    "foxplay-0.2.99-windows-arm64.tar.gz",
    "update-windows-amd64.json",
    "update-windows-arm64.json",
    "install.ps1",
):
    assert want in gh_line, f"missing {want} in {gh_line}"
PY

# 7. Differing shared install.ps1 across Windows arches must still fail loudly.
printf 'installer-ps1-different\n' >"$win_rel/windows-arm64/install.ps1"
if PATH="$fake_bin:$PATH" FOXPLAY_REPO="$repo" MOCK_PUB_LOG="$pub_log" \
    "$publish_script" --no-site --jobs 4 "$win_rel" >/dev/null 2>&1; then
  echo "expected mismatched install.ps1 to fail" >&2
  exit 1
fi

# 8. R2 SigV4 pruning across desktop, mobile, companion, tvbox, and plugins scopes
#    preserves sibling root alma-go-* objects, active manifests, and proves zero
#    cross-track clobbering between desktop and mobile (APK + iOS IPA).
cat >"$tmp/prune_check.go" <<'GO'
//go:build ignore

package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

func main() {
	pruneBin := os.Args[1]
	workDir := os.Args[2]

	var mu sync.Mutex
	store := map[string][]byte{
		"alma-go-0.12.190-darwin-arm64.tar.gz":                []byte("root-almago"),
		"foxplay/hg-playback.json":                           []byte("{}"),
		"foxplay/install.sh":                                 []byte("sh"),
		"foxplay/install.ps1":                                []byte("ps1"),
		"foxplay/install-companion.sh":                       []byte("comp-sh"),
		"foxplay/foxplay-0.3.1-to-0.3.2-darwin-arm64.delta": []byte("old-delta"),
		"foxplay/foxplay-0.3.2-darwin-arm64.tar.gz":         []byte("old-tar"),
		"foxplay/foxplay-setup-0.3.2-amd64.exe":             []byte("old-setup"),
		"foxplay/foxplay_0.3.2_amd64.deb":                   []byte("old-deb"),
		"foxplay/foxplay-0.3.2-to-0.3.3-darwin-arm64.delta": []byte("cur-delta"),
		"foxplay/foxplay-0.3.3-darwin-arm64.tar.gz":         []byte("cur-tar"),
		"foxplay/foxplay-setup-0.3.3-amd64.exe":             []byte("cur-setup"),
		"foxplay/foxplay_0.3.3_amd64.deb":                   []byte("cur-deb"),
		"foxplay/foxplay-0.3.3-1.x86_64.rpm":                []byte("cur-rpm"),
		"foxplay/foxplay-tv-0.3.2-universal.apk":            []byte("old-apk"),
		"foxplay/foxplay-tv-api22-0.3.2-arm64-v8a.apk":      []byte("old-apk22"),
		"foxplay/foxplay-ios-0.3.2-unsigned.ipa":            []byte("old-ipa"),
		"foxplay/foxplay-tv-0.4.0-universal.apk":            []byte("cur-apk"),
		"foxplay/foxplay-tv-api22-0.4.0-arm64-v8a.apk":      []byte("cur-apk22"),
		"foxplay/foxplay-ios-0.4.0-unsigned.ipa":            []byte("cur-ipa"),
		"foxplay/update-darwin-arm64.json": []byte(`{
  "version": "0.3.3",
  "url": "https://dl.example.invalid/foxplay/foxplay-0.3.3-darwin-arm64.tar.gz",
  "deltas": [{"from": "0.3.2", "url": "https://dl.example.invalid/foxplay/foxplay-0.3.2-to-0.3.3-darwin-arm64.delta"}]
}`),
		"foxplay/SHA256SUMS": []byte(strings.Join([]string{
			strings.Repeat("1", 64) + "  install.sh",
			strings.Repeat("2", 64) + "  foxplay-0.3.2-darwin-arm64.tar.gz",
			strings.Repeat("3", 64) + "  foxplay-0.3.3-darwin-arm64.tar.gz",
			strings.Repeat("4", 64) + "  foxplay-tv-0.3.2-universal.apk",
			strings.Repeat("5", 64) + "  foxplay-ios-0.3.2-unsigned.ipa",
			strings.Repeat("6", 64) + "  foxplay-tv-0.4.0-universal.apk",
			strings.Repeat("7", 64) + "  foxplay-tv-api22-0.4.0-arm64-v8a.apk",
			strings.Repeat("8", 64) + "  foxplay-ios-0.4.0-unsigned.ipa",
		}, "\n") + "\n"),
		"foxplay/foxplay-companion-0.3.2-linux-amd64.tar.gz": []byte("old-comp"),
		"foxplay/foxplay-companion-0.3.3-linux-amd64.tar.gz": []byte("cur-comp"),
		"foxplay/companion-latest.json": []byte(`{
  "version": "0.3.3",
  "packages": {"linux-amd64": {"url": "https://dl.example.invalid/foxplay/foxplay-companion-0.3.3-linux-amd64.tar.gz"}}
}`),
		"foxplay/tvbox-engine-1.3.2-jvm.zip":       []byte("old-tvbox"),
		"foxplay/tvbox-engine-1.3.2-source.tar.gz": []byte("old-tvbox-src"),
		"foxplay/tvbox-engine-1.6.1-jvm.zip":       []byte("cur-tvbox"),
		"foxplay/tvbox-engine-1.6.1-source.tar.gz": []byte("cur-tvbox-src"),
		"foxplay/tvbox-engine.json": []byte(`{
  "version": "1.6.1",
  "packages": {"jvm": {"url": "https://dl.example.invalid/foxplay/tvbox-engine-1.6.1-jvm.zip"}}
}`),
		"foxplay/plugins/dist/radio-0.1.0.mdp":    []byte("old-radio"),
		"foxplay/plugins/dist/radio-0.1.1.mdp":    []byte("cur-radio"),
		"foxplay/plugins/dist/dongpian-0.1.3.mdp": []byte("cur-dongpian"),
		"foxplay/plugins/plugins/radio/icon.png":  []byte("icon"),
		"foxplay/plugins/index.json": []byte(`{
  "plugins": [
    {"id": "dongpian", "version": "0.1.3", "downloadUrl": "https://dl.example.invalid/foxplay/plugins/dist/dongpian-0.1.3.mdp"},
    {"id": "radio", "version": "0.1.1", "downloadUrl": "https://dl.example.invalid/foxplay/plugins/dist/radio-0.1.1.mdp"}
  ]
}`),
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=test-ak/") {
			http.Error(w, "missing auth", http.StatusForbidden)
			return
		}
		key := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/almago-releases"), "/")
		mu.Lock()
		defer mu.Unlock()
		if key == "" && r.Method == http.MethodGet && r.URL.Query().Get("list-type") == "2" {
			pfx := r.URL.Query().Get("prefix")
			delim := r.URL.Query().Get("delimiter")
			var keys []string
			for k := range store {
				if !strings.HasPrefix(k, pfx) {
					continue
				}
				rest := strings.TrimPrefix(k, pfx)
				if delim == "/" && strings.Contains(rest, "/") {
					continue
				}
				keys = append(keys, k)
			}
			slices.Sort(keys)
			var buf bytes.Buffer
			buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?><ListBucketResult><IsTruncated>false</IsTruncated>`)
			for _, k := range keys {
				var esc bytes.Buffer
				_ = xml.EscapeText(&esc, []byte(k))
				fmt.Fprintf(&buf, "<Contents><Key>%s</Key><Size>%d</Size></Contents>", esc.String(), len(store[k]))
			}
			buf.WriteString(`</ListBucketResult>`)
			_, _ = w.Write(buf.Bytes())
			return
		}
		switch r.Method {
		case http.MethodGet:
			b, ok := store[key]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(b)
		case http.MethodDelete:
			delete(store, key)
			w.WriteHeader(http.StatusNoContent)
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			store[key] = b
			w.WriteHeader(http.StatusOK)
		default:
			http.Error(w, "bad method", http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	cfgPath := filepath.Join(workDir, "prune-mygo.json")
	cfg := fmt.Sprintf(`{"name":"FoxPlay","version":"0.3.3","updates":{"url":"https://dl.example.invalid/foxplay","deltas":1,"s3":{"bucket":"almago-releases","prefix":"foxplay","endpoint":%q}}}`, srv.URL)
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		panic(err)
	}

	execPrune := func(args ...string) (string, error) {
		cmd := exec.Command(pruneBin, append([]string{"-config", cfgPath}, args...)...)
		cmd.Env = append(os.Environ(), "AWS_ACCESS_KEY_ID=test-ak", "AWS_SECRET_ACCESS_KEY=test-sk", "ALMAGO_R2_ENV="+filepath.Join(workDir, "no.env"))
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	run := func(args ...string) string {
		out, err := execPrune(args...)
		if err != nil {
			fmt.Fprintf(os.Stderr, "prune %v failed: %v\n%s\n", args, err, out)
			os.Exit(1)
		}
		return out
	}

	// Explicit -scope mobile must error when mobile-latest.json is absent.
	if out, err := execPrune("-scope", "mobile"); err == nil {
		fmt.Fprintf(os.Stderr, "expected -scope mobile to fail without mobile-latest.json, got: %s\n", out)
		os.Exit(1)
	}

	// -scope all -dry-run must skip absent mobile-latest.json cleanly without mutating store.
	before := len(store)
	dryOut := run("-scope", "all", "-dry-run")
	if len(store) != before {
		fmt.Fprintf(os.Stderr, "dry-run mutated store: %d -> %d\n", before, len(store))
		os.Exit(1)
	}
	if !strings.Contains(dryOut, "mobile") || !strings.Contains(dryOut, "skipped") {
		fmt.Fprintf(os.Stderr, "expected -scope all without mobile-latest.json to log skip, got:\n%s\n", dryOut)
		os.Exit(1)
	}

	// (a) -scope desktop deletes old desktop 0.3.2 while preserving mobile 0.4.0 APKs,
	//     foxplay-ios-0.4.0-unsigned.ipa, and ALL mobile lines in SHA256SUMS.
	run("-scope", "desktop", "-version", "0.3.3")
	for _, gone := range []string{
		"foxplay/foxplay-0.3.1-to-0.3.2-darwin-arm64.delta",
		"foxplay/foxplay-0.3.2-darwin-arm64.tar.gz",
		"foxplay/foxplay-setup-0.3.2-amd64.exe",
		"foxplay/foxplay_0.3.2_amd64.deb",
	} {
		if _, ok := store[gone]; ok {
			fmt.Fprintf(os.Stderr, "[desktop] expected %s to be deleted\n", gone)
			os.Exit(1)
		}
	}
	for _, kept := range []string{
		"foxplay/foxplay-0.3.2-to-0.3.3-darwin-arm64.delta",
		"foxplay/foxplay-0.3.3-darwin-arm64.tar.gz",
		"foxplay/foxplay-setup-0.3.3-amd64.exe",
		"foxplay/foxplay_0.3.3_amd64.deb",
		"foxplay/foxplay-0.3.3-1.x86_64.rpm",
		"foxplay/foxplay-tv-0.3.2-universal.apk",
		"foxplay/foxplay-tv-api22-0.3.2-arm64-v8a.apk",
		"foxplay/foxplay-ios-0.3.2-unsigned.ipa",
		"foxplay/foxplay-tv-0.4.0-universal.apk",
		"foxplay/foxplay-tv-api22-0.4.0-arm64-v8a.apk",
		"foxplay/foxplay-ios-0.4.0-unsigned.ipa",
	} {
		if _, ok := store[kept]; !ok {
			fmt.Fprintf(os.Stderr, "[desktop] protected key deleted: %s\n", kept)
			os.Exit(1)
		}
	}
	sumsAfterDesktop := string(store["foxplay/SHA256SUMS"])
	if strings.Contains(sumsAfterDesktop, "0.3.2-darwin-arm64.tar.gz") {
		fmt.Fprintf(os.Stderr, "[desktop] stale desktop line remained in SHA256SUMS:\n%s\n", sumsAfterDesktop)
		os.Exit(1)
	}
	for _, wantLine := range []string{
		"install.sh",
		"foxplay-0.3.3-darwin-arm64.tar.gz",
		"foxplay-tv-0.3.2-universal.apk",
		"foxplay-ios-0.3.2-unsigned.ipa",
		"foxplay-tv-0.4.0-universal.apk",
		"foxplay-tv-api22-0.4.0-arm64-v8a.apk",
		"foxplay-ios-0.4.0-unsigned.ipa",
	} {
		if !strings.Contains(sumsAfterDesktop, wantLine) {
			fmt.Fprintf(os.Stderr, "[desktop] SHA256SUMS lost %s:\n%s\n", wantLine, sumsAfterDesktop)
			os.Exit(1)
		}
	}

	// Backward-compatible -scope release alias also preserves mobile.
	run("-scope", "release", "-version", "0.3.3")
	if _, ok := store["foxplay/foxplay-ios-0.4.0-unsigned.ipa"]; !ok {
		fmt.Fprintf(os.Stderr, "[release alias] deleted mobile IPA\n")
		os.Exit(1)
	}

	// (b) Add mobile-latest.json (0.4.0) plus a decoy old desktop 0.3.1 archive & sum line,
	//     then run -scope mobile: deletes ONLY old mobile 0.3.2 APKs/IPA + their SHA256SUMS
	//     lines, while preserving ALL desktop archives and desktop SHA256SUMS lines.
	mu.Lock()
	store["foxplay/mobile-latest.json"] = []byte(`{
  "version": "0.4.0",
  "notes": "Mobile 0.4.0",
  "assets": {
    "foxplay-tv-0.4.0-universal.apk": {"sha256": "` + strings.Repeat("6", 64) + `"},
    "foxplay-tv-api22-0.4.0-arm64-v8a.apk": {"sha256": "` + strings.Repeat("7", 64) + `"},
    "foxplay-ios-0.4.0-unsigned.ipa": {"sha256": "` + strings.Repeat("8", 64) + `"}
  }
}`)
	store["foxplay/foxplay-0.3.1-darwin-arm64.tar.gz"] = []byte("decoy-old-desktop")
	store["foxplay/SHA256SUMS"] = append(store["foxplay/SHA256SUMS"], []byte(strings.Repeat("9", 64)+"  foxplay-0.3.1-darwin-arm64.tar.gz\n")...)
	mu.Unlock()

	run("-scope", "mobile", "-version", "0.4.0")
	for _, gone := range []string{
		"foxplay/foxplay-tv-0.3.2-universal.apk",
		"foxplay/foxplay-tv-api22-0.3.2-arm64-v8a.apk",
		"foxplay/foxplay-ios-0.3.2-unsigned.ipa",
	} {
		if _, ok := store[gone]; ok {
			fmt.Fprintf(os.Stderr, "[mobile] expected %s to be deleted\n", gone)
			os.Exit(1)
		}
	}
	for _, kept := range []string{
		"foxplay/foxplay-tv-0.4.0-universal.apk",
		"foxplay/foxplay-tv-api22-0.4.0-arm64-v8a.apk",
		"foxplay/foxplay-ios-0.4.0-unsigned.ipa",
		"foxplay/foxplay-0.3.3-darwin-arm64.tar.gz",
		"foxplay/foxplay-setup-0.3.3-amd64.exe",
		"foxplay/foxplay-0.3.1-darwin-arm64.tar.gz",
	} {
		if _, ok := store[kept]; !ok {
			fmt.Fprintf(os.Stderr, "[mobile] protected key deleted: %s\n", kept)
			os.Exit(1)
		}
	}
	sumsAfterMobile := string(store["foxplay/SHA256SUMS"])
	for _, stale := range []string{
		"foxplay-tv-0.3.2-universal.apk",
		"foxplay-ios-0.3.2-unsigned.ipa",
	} {
		if strings.Contains(sumsAfterMobile, stale) {
			fmt.Fprintf(os.Stderr, "[mobile] stale mobile line %s remained in SHA256SUMS:\n%s\n", stale, sumsAfterMobile)
			os.Exit(1)
		}
	}
	for _, wantLine := range []string{
		"install.sh",
		"foxplay-0.3.3-darwin-arm64.tar.gz",
		"foxplay-0.3.1-darwin-arm64.tar.gz",
		"foxplay-tv-0.4.0-universal.apk",
		"foxplay-tv-api22-0.4.0-arm64-v8a.apk",
		"foxplay-ios-0.4.0-unsigned.ipa",
	} {
		if !strings.Contains(sumsAfterMobile, wantLine) {
			fmt.Fprintf(os.Stderr, "[mobile] SHA256SUMS lost %s:\n%s\n", wantLine, sumsAfterMobile)
			os.Exit(1)
		}
	}

	// Full -scope all prunes decoy old desktop, companion, tvbox, and plugins while keeping current desktop + mobile.
	run("-scope", "all")
	for _, gone := range []string{
		"foxplay/foxplay-0.3.1-darwin-arm64.tar.gz",
		"foxplay/foxplay-companion-0.3.2-linux-amd64.tar.gz",
		"foxplay/tvbox-engine-1.3.2-jvm.zip",
		"foxplay/tvbox-engine-1.3.2-source.tar.gz",
		"foxplay/plugins/dist/radio-0.1.0.mdp",
	} {
		if _, ok := store[gone]; ok {
			fmt.Fprintf(os.Stderr, "[all] expected %s to be deleted\n", gone)
			os.Exit(1)
		}
	}
	for _, kept := range []string{
		"alma-go-0.12.190-darwin-arm64.tar.gz",
		"foxplay/hg-playback.json",
		"foxplay/foxplay-0.3.2-to-0.3.3-darwin-arm64.delta",
		"foxplay/foxplay-0.3.3-darwin-arm64.tar.gz",
		"foxplay/foxplay-setup-0.3.3-amd64.exe",
		"foxplay/foxplay_0.3.3_amd64.deb",
		"foxplay/foxplay-0.3.3-1.x86_64.rpm",
		"foxplay/foxplay-tv-0.4.0-universal.apk",
		"foxplay/foxplay-tv-api22-0.4.0-arm64-v8a.apk",
		"foxplay/foxplay-ios-0.4.0-unsigned.ipa",
		"foxplay/foxplay-companion-0.3.3-linux-amd64.tar.gz",
		"foxplay/tvbox-engine-1.6.1-jvm.zip",
		"foxplay/tvbox-engine-1.6.1-source.tar.gz",
		"foxplay/plugins/dist/radio-0.1.1.mdp",
		"foxplay/plugins/dist/dongpian-0.1.3.mdp",
		"foxplay/plugins/plugins/radio/icon.png",
	} {
		if _, ok := store[kept]; !ok {
			fmt.Fprintf(os.Stderr, "[all] protected key deleted: %s (have=%v)\n", kept, slices.Sorted(maps.Keys(store)))
			os.Exit(1)
		}
	}
}
GO
go build -o "$tmp/prune-r2" "$script_dir/prune-r2.go"
go run "$tmp/prune_check.go" "$tmp/prune-r2" "$tmp"

# 9. merge-sha256sums.py cleanly replaces only the target track and preserves the other track.
merge_script="$script_dir/merge-sha256sums.py"
merge_dir="$tmp/merge-test"
mkdir -p "$merge_dir"
cat >"$merge_dir/existing" <<'EOF'
1111111111111111111111111111111111111111111111111111111111111111  install.sh
2222222222222222222222222222222222222222222222222222222222222222  foxplay-0.3.18-darwin-arm64.tar.gz
3333333333333333333333333333333333333333333333333333333333333333  foxplay-setup-0.3.18-amd64.exe
4444444444444444444444444444444444444444444444444444444444444444  foxplay_0.3.18_amd64.deb
5555555555555555555555555555555555555555555555555555555555555555  foxplay-tv-0.4.0-arm64-v8a.apk
6666666666666666666666666666666666666666666666666666666666666666  foxplay-tv-api22-0.4.0-universal.apk
7777777777777777777777777777777777777777777777777777777777777777  foxplay-ios-0.4.0-unsigned.ipa
8888888888888888888888888888888888888888888888888888888888888888  foxplay-companion-0.3.18-linux-amd64.tar.gz
EOF
cat >"$merge_dir/new-desktop" <<'EOF'
aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  foxplay-0.3.19-darwin-arm64.tar.gz
bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb  foxplay-setup-0.3.19-amd64.exe
EOF
python3 "$merge_script" --track desktop --existing "$merge_dir/existing" --new "$merge_dir/new-desktop" --out "$merge_dir/after-desktop"

cat >"$merge_dir/new-mobile" <<'EOF'
cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc  foxplay-tv-0.4.1-arm64-v8a.apk
dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd  foxplay-ios-0.4.1-unsigned.ipa
EOF
python3 "$merge_script" --track mobile --existing "$merge_dir/after-desktop" --new "$merge_dir/new-mobile" --out "$merge_dir/after-mobile"

python3 - "$merge_dir/after-desktop" "$merge_dir/after-mobile" <<'PY'
import sys

def parse(path):
    lines = open(path, encoding="utf-8").read().splitlines()
    names = [l.split("  ", 1)[1] for l in lines]
    assert names == sorted(names), f"not sorted deterministically: {names}"
    return dict(reversed(l.split("  ", 1)) for l in lines)

d = parse(sys.argv[1])
assert set(d) == {
    "install.sh",
    "foxplay-0.3.19-darwin-arm64.tar.gz",
    "foxplay-setup-0.3.19-amd64.exe",
    "foxplay-tv-0.4.0-arm64-v8a.apk",
    "foxplay-tv-api22-0.4.0-universal.apk",
    "foxplay-ios-0.4.0-unsigned.ipa",
    "foxplay-companion-0.3.18-linux-amd64.tar.gz",
}, d

m = parse(sys.argv[2])
assert set(m) == {
    "install.sh",
    "foxplay-0.3.19-darwin-arm64.tar.gz",
    "foxplay-setup-0.3.19-amd64.exe",
    "foxplay-tv-0.4.1-arm64-v8a.apk",
    "foxplay-ios-0.4.1-unsigned.ipa",
    "foxplay-companion-0.3.18-linux-amd64.tar.gz",
}, m
PY

# 10. publish-release.sh with EXISTING_SHA256SUMS_FILE containing mobile APK/IPA lines
#     preserves those mobile lines in the uploaded R2 SHA256SUMS.
desk_pub_rel="$tmp/release-desktop-merge-0.2.99"
mkdir -p "$desk_pub_rel"
printf 'desk-archive\n' >"$desk_pub_rel/foxplay-0.2.99-darwin-arm64.tar.gz"
printf '{"version":"0.2.99"}\n' >"$desk_pub_rel/update-darwin-arm64.json"
printf 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  foxplay-0.2.99-darwin-arm64.tar.gz\n' >"$desk_pub_rel/SHA256SUMS"

existing_r2_sums="$tmp/existing-r2-sha256sums"
cat >"$existing_r2_sums" <<'EOF'
1111111111111111111111111111111111111111111111111111111111111111  install.sh
2222222222222222222222222222222222222222222222222222222222222222  foxplay-0.2.98-darwin-arm64.tar.gz
5555555555555555555555555555555555555555555555555555555555555555  foxplay-tv-0.4.0-arm64-v8a.apk
6666666666666666666666666666666666666666666666666666666666666666  foxplay-tv-api22-0.4.0-universal.apk
7777777777777777777777777777777777777777777777777777777777777777  foxplay-ios-0.4.0-unsigned.ipa
EOF

capture_dir="$tmp/r2-capture"
mkdir -p "$capture_dir"
cat >"$fake_bin/wrangler" <<'EOF'
#!/bin/bash
set -euo pipefail
[[ $1 == "whoami" ]] && exit 0
sleep 0.05
if [[ ${MOCK_WRANGLER_FAIL:-0} == 1 && "$*" == *"part2"* ]]; then
  exit 1
fi
key=""
file=""
prev=""
for arg in "$@"; do
  if [[ $prev == "put" ]]; then
    key=$arg
  elif [[ $prev == "--file" ]]; then
    file=$arg
  fi
  prev=$arg
done
if [[ -n ${MOCK_CAPTURE_DIR:-} && -n $file && -f $file ]]; then
  cp "$file" "$MOCK_CAPTURE_DIR/$(basename "$key")"
fi
ts=$(python3 -c 'import time; print(f"{time.time():.6f}")')
printf '%s %s\n' "$ts" "$*" >>"$MOCK_PUB_LOG"
EOF
chmod +x "$fake_bin/wrangler"

: >"$pub_log"
PATH="$fake_bin:$PATH" FOXPLAY_REPO="$repo" MOCK_PUB_LOG="$pub_log" \
  MOCK_CAPTURE_DIR="$capture_dir" EXISTING_SHA256SUMS_FILE="$existing_r2_sums" \
  "$publish_script" --r2-only --no-site --no-prune --jobs 4 "$desk_pub_rel" >/dev/null

python3 - "$capture_dir/SHA256SUMS" "$desk_pub_rel/SHA256SUMS" <<'PY'
import sys

uploaded = open(sys.argv[1], encoding="utf-8").read()
local = open(sys.argv[2], encoding="utf-8").read()
assert "foxplay-0.2.99-darwin-arm64.tar.gz" in uploaded, uploaded
assert "foxplay-0.2.98-darwin-arm64.tar.gz" not in uploaded, uploaded
assert "install.sh" in uploaded, uploaded
assert "foxplay-tv-0.4.0-arm64-v8a.apk" in uploaded, uploaded
assert "foxplay-tv-api22-0.4.0-universal.apk" in uploaded, uploaded
assert "foxplay-ios-0.4.0-unsigned.ipa" in uploaded, uploaded
# Local release dir SHA256SUMS must remain untouched for GitHub release.
assert "foxplay-tv-0.4.0-arm64-v8a.apk" not in local, local
PY

# 11. release-mobile.sh with mocked build-android-tv.sh, build-ios-ipa.sh, wrangler, gh
#     generates valid mobile-latest.json, uploads immutable before mutable, merges SHA256SUMS,
#     and calls GitHub with --latest=false on both mobile-v<ver> and mobile-latest.
mob_repo="$tmp/mobile-repo"
mkdir -p "$mob_repo/scripts"
cat >"$mob_repo/mygo.json" <<'EOF'
{
  "name": "FoxPlay",
  "version": "0.3.19",
  "updates": {}
}
EOF
printf '0.4.0\n' >"$mob_repo/mobile-version.txt"
cat >"$mob_repo/CHANGELOG.md" <<'EOF'
# Changelog

## [mobile-v0.4.0]
- Decoupled mobile release track
- Added unsigned iOS IPA build

## 0.3.19
- Desktop release notes
EOF

cat >"$mob_repo/scripts/build-android-tv.sh" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
api22=0
ver=""
rel_dir=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --api22) api22=1 ;;
    --skip-core) ;;
    --version) ver=$2; shift ;;
    --release-dir) rel_dir=$2; shift ;;
    release|debug) ;;
    *) echo "unexpected mock android arg: $1" >&2; exit 2 ;;
  esac
  shift
done
pfx="foxplay-tv"
[[ $api22 -eq 1 ]] && pfx="foxplay-tv-api22"
mkdir -p "$rel_dir/android-tv"
for abi in arm64-v8a armeabi-v7a universal; do
  printf 'mock-%s-%s-%s\n' "$pfx" "$ver" "$abi" >"$rel_dir/android-tv/${pfx}-${ver}-${abi}.apk"
done
EOF
cat >"$mob_repo/scripts/build-ios-ipa.sh" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
ver=""
rel_dir=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --skip-core) ;;
    --version) ver=$2; shift ;;
    --release-dir) rel_dir=$2; shift ;;
    *) echo "unexpected mock ios arg: $1" >&2; exit 2 ;;
  esac
  shift
done
mkdir -p "$rel_dir/ios"
python3 - "$ver" "$rel_dir/ios/foxplay-ios-${ver}-unsigned.ipa" <<'PY'
import plistlib, sys, zipfile
with zipfile.ZipFile(sys.argv[2], "w") as z:
    z.writestr("Payload/FoxPlay.app/Info.plist", plistlib.dumps({
        "CFBundleIdentifier": "com.foxnangang.foxplay.ios", "CFBundleShortVersionString": sys.argv[1],
        "CFBundleVersion": "7", "MinimumOSVersion": "16.0", "NSCameraUsageDescription": "scan",
    }, fmt=plistlib.FMT_BINARY))
PY
EOF
chmod +x "$mob_repo/scripts/build-android-tv.sh" "$mob_repo/scripts/build-ios-ipa.sh"

mob_gh_bin="$tmp/mob-gh-bin"
mkdir -p "$mob_gh_bin"
cat >"$mob_gh_bin/gh" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
if [[ $1 == "release" && $2 == "view" ]]; then
  # Simulate mobile-v0.4.0 not existing yet, while rolling mobile-latest already exists.
  if [[ $3 == "mobile-latest" ]]; then
    exit 0
  fi
  exit 1
fi
printf 'GH %s\n' "$*" >>"$MOCK_PUB_LOG"
EOF
chmod +x "$mob_gh_bin/gh"

mob_existing_sums="$tmp/mob-existing-sums"
cat >"$mob_existing_sums" <<'EOF'
1111111111111111111111111111111111111111111111111111111111111111  install.sh
2222222222222222222222222222222222222222222222222222222222222222  foxplay-0.3.19-darwin-arm64.tar.gz
3333333333333333333333333333333333333333333333333333333333333333  foxplay-tv-0.3.19-universal.apk
EOF

mob_capture="$tmp/mob-r2-capture"
mob_out="$tmp/mob-out"
mob_log="$tmp/mob-pub.log"
mkdir -p "$mob_capture"
: >"$mob_log"

PATH="$mob_gh_bin:$fake_bin:$PATH" FOXPLAY_REPO="$mob_repo" \
  MOCK_PUB_LOG="$mob_log" MOCK_CAPTURE_DIR="$mob_capture" \
  EXISTING_SHA256SUMS_FILE="$mob_existing_sums" \
  "$script_dir/release-mobile.sh" --out "$mob_out" --no-prune --jobs 4 >/dev/null

python3 - "$mob_out" "$mob_log" "$mob_capture" <<'PY'
import hashlib
import json
import os
import pathlib
import sys

mob_out = pathlib.Path(sys.argv[1])
lines = pathlib.Path(sys.argv[2]).read_text(encoding="utf-8").splitlines()
capture = pathlib.Path(sys.argv[3])

manifest = json.loads((mob_out / "mobile-latest.json").read_text(encoding="utf-8"))
assert manifest["version"] == "0.4.0", manifest
assert manifest["notes"] == "- Decoupled mobile release track\n- Added unsigned iOS IPA build", manifest["notes"]

want_assets = {
    "foxplay-tv-0.4.0-arm64-v8a.apk",
    "foxplay-tv-0.4.0-armeabi-v7a.apk",
    "foxplay-tv-0.4.0-universal.apk",
    "foxplay-tv-api22-0.4.0-arm64-v8a.apk",
    "foxplay-tv-api22-0.4.0-armeabi-v7a.apk",
    "foxplay-tv-api22-0.4.0-universal.apk",
    "foxplay-ios-0.4.0-unsigned.ipa",
}
assert set(manifest["assets"].keys()) == want_assets, manifest["assets"]
for name, info in manifest["assets"].items():
    sub = "ios" if name.endswith(".ipa") else "android-tv"
    digest = hashlib.sha256((mob_out / sub / name).read_bytes()).hexdigest()
    assert info["sha256"] == digest, (name, info, digest)

source = json.loads((mob_out / "sidestore-source.json").read_text(encoding="utf-8"))
assert source["identifier"] == "com.foxnangang.foxplay.source", source
assert source["sourceURL"] == "https://foxnangang.github.io/FoxPlay/sidestore-source.json", source
assert len(source["apps"]) == 1, source
app = source["apps"][0]
assert app["bundleIdentifier"] == "com.foxnangang.foxplay.ios", app
assert len(app["versions"]) == 1, app
version = app["versions"][0]
ipa = mob_out / "ios" / "foxplay-ios-0.4.0-unsigned.ipa"
assert version["version"] == "0.4.0", version
assert version["downloadURL"] == "https://foxnangang.github.io/FoxPlay/foxplay-ios-0.4.0-unsigned.ipa", version
assert version["size"] == ipa.stat().st_size, version
# Read from the IPA: the stores refuse one that differs from its source.
assert (version["buildVersion"], version["minOSVersion"]) == ("7", "16.0"), version
assert app["appPermissions"] == {"entitlements": [], "privacy": {"NSCameraUsageDescription": "scan"}}, app

imm = [l for l in lines if "immutable" in l]
mut = [l for l in lines if "no-cache" in l]
assert len(imm) == 7, imm
assert len(mut) == 3, mut
imm_ts = [float(l.split()[0]) for l in imm]
mut_ts = [float(l.split()[0]) for l in mut]
assert max(imm_ts) <= min(mut_ts), f"immutable {max(imm_ts)} finished after mutable {min(mut_ts)}"

mut_keys = {l.split()[4] for l in mut}
assert mut_keys == {
    "almago-releases/foxplay/mobile-latest.json",
    "almago-releases/foxplay/SHA256SUMS",
    "almago-releases/foxplay/sidestore-source.json",
}, mut_keys

# Uploaded R2 SHA256SUMS must preserve desktop 0.3.19 + install.sh and drop old mobile 0.3.19.
r2_sums = (capture / "SHA256SUMS").read_text(encoding="utf-8")
assert "foxplay-0.3.19-darwin-arm64.tar.gz" in r2_sums, r2_sums
assert "install.sh" in r2_sums, r2_sums
assert "foxplay-tv-0.3.19-universal.apk" not in r2_sums, r2_sums
for name in want_assets:
    assert name in r2_sums, (name, r2_sums)

gh_lines = [l for l in lines if l.startswith("GH ")]
v_create = [l for l in gh_lines if "release create mobile-v0.4.0" in l]
assert len(v_create) == 1, gh_lines
assert "--latest=false" in v_create[0], v_create[0]
assert "mobile-latest.json" in v_create[0] and "SHA256SUMS" in v_create[0], v_create[0]
assert "sidestore-source.json" in v_create[0], v_create[0]
for name in want_assets:
    assert name in v_create[0], (name, v_create[0])

latest_upload = [l for l in gh_lines if "release upload mobile-latest" in l]
latest_edit = [l for l in gh_lines if "release edit mobile-latest" in l]
assert len(latest_upload) == 1 and "--clobber" in latest_upload[0], gh_lines
assert "mobile-latest.json" in latest_upload[0] and "SHA256SUMS" in latest_upload[0], latest_upload[0]
assert "sidestore-source.json" in latest_upload[0], latest_upload[0]
for name in want_assets:
    assert name in latest_upload[0], (name, latest_upload[0])
assert len(latest_edit) == 1 and "--latest=false" in latest_edit[0], gh_lines
PY

# 12. Partial mobile release (--only ios) preserves live Android APKs in mobile-latest.json and SHA256SUMS.
ios_only_out="$tmp/mobile-ios-only"
ios_only_log="$tmp/mobile-ios-only.log"
: >"$ios_only_log"
PATH="$fake_bin:$PATH" FOXPLAY_REPO="$mob_repo" MOCK_PUB_LOG="$ios_only_log" \
  EXISTING_MOBILE_MANIFEST_FILE="$mob_out/mobile-latest.json" \
  EXISTING_SHA256SUMS_FILE="$mob_existing_sums" \
  BUILD_ANDROID_TV_SCRIPT="$mob_repo/scripts/build-android-tv.sh" \
  BUILD_IOS_IPA_SCRIPT="$mob_repo/scripts/build-ios-ipa.sh" \
  R2_PRUNE=0 \
  "$script_dir/release-mobile.sh" --only ios --version 0.4.1 --no-upload --out "$ios_only_out" >/dev/null
python3 - "$ios_only_out/mobile-latest.json" "$ios_only_out/SHA256SUMS" <<'PY'
import json, pathlib, sys
m = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
sums = pathlib.Path(sys.argv[2]).read_text(encoding="utf-8")
assert m["version"] == "0.4.1", m
assert "foxplay-ios-0.4.1-unsigned.ipa" in m["assets"], m["assets"]
assert "foxplay-tv-0.4.0-arm64-v8a.apk" in m["assets"], m["assets"]
assert "foxplay-tv-api22-0.4.0-universal.apk" in m["assets"], m["assets"]
assert "foxplay-ios-0.4.0-unsigned.ipa" not in m["assets"], m["assets"]
assert "foxplay-tv-0.4.0-arm64-v8a.apk" in sums and "foxplay-ios-0.4.1-unsigned.ipa" in sums, sums
source = json.loads((pathlib.Path(sys.argv[1]).parent / "sidestore-source.json").read_text(encoding="utf-8"))
assert source["apps"][0]["versions"][0]["version"] == "0.4.1", source
PY

# Android-only releases preserve the previous IPA manifest but do not upload a stale SideStore source.
android_only_out="$tmp/mobile-android-only"
mkdir -p "$android_only_out"
printf '{"stale":true}\n' >"$android_only_out/sidestore-source.json"
PATH="$fake_bin:$PATH" FOXPLAY_REPO="$mob_repo" \
  EXISTING_MOBILE_MANIFEST_FILE="$mob_out/mobile-latest.json" \
  EXISTING_SHA256SUMS_FILE="$mob_existing_sums" \
  BUILD_ANDROID_TV_SCRIPT="$mob_repo/scripts/build-android-tv.sh" \
  BUILD_IOS_IPA_SCRIPT="$mob_repo/scripts/build-ios-ipa.sh" \
  R2_PRUNE=0 \
  "$script_dir/release-mobile.sh" --only android --version 0.4.2 --no-upload --out "$android_only_out" >/dev/null
[[ ! -e "$android_only_out/sidestore-source.json" ]] || { echo "android-only release retained stale SideStore source" >&2; exit 1; }
python3 - "$android_only_out/mobile-latest.json" <<'PY'
import json, pathlib, sys
m = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
assert "foxplay-ios-0.4.0-unsigned.ipa" in m["assets"], m["assets"]
assert "foxplay-tv-0.4.2-universal.apk" in m["assets"], m["assets"]
PY

# 13. inject-signed-windows-exe.sh replaces FoxPlay.exe by arch and skips non-app files.
sig_test="$tmp/signpath-inject"
mkdir -p "$sig_test/signed/windows-amd64" "$sig_test/signed/windows-arm64" \
         "$sig_test/stage/.staging-windows-amd64-1" "$sig_test/stage/.staging-windows-arm64-2"
printf 'signed-amd64' >"$sig_test/signed/windows-amd64/FoxPlay.exe"
printf 'signed-arm64' >"$sig_test/signed/windows-arm64/FoxPlay.exe"
printf 'unsigned-amd64' >"$sig_test/stage/.staging-windows-amd64-1/FoxPlay.exe"
printf 'unsigned-arm64' >"$sig_test/stage/.staging-windows-arm64-2/FoxPlay.exe"
printf 'setup-bin' >"$sig_test/stage/.staging-windows-amd64-1/foxplay-setup-0.2.99-amd64.exe"
SIGNPATH_SIGNED_EXE_DIR="$sig_test/signed" SIGNPATH_ALLOW_UNSIGNED_TEST=1 \
  "$script_dir/inject-signed-windows-exe.sh" "$sig_test/stage/.staging-windows-amd64-1/FoxPlay.exe" >/dev/null
SIGNPATH_SIGNED_EXE_DIR="$sig_test/signed" SIGNPATH_ALLOW_UNSIGNED_TEST=1 \
  "$script_dir/inject-signed-windows-exe.sh" "$sig_test/stage/.staging-windows-arm64-2/FoxPlay.exe" >/dev/null
SIGNPATH_SIGNED_EXE_DIR="$sig_test/signed" SIGNPATH_ALLOW_UNSIGNED_TEST=1 \
  "$script_dir/inject-signed-windows-exe.sh" "$sig_test/stage/.staging-windows-amd64-1/foxplay-setup-0.2.99-amd64.exe" >/dev/null
[[ $(cat "$sig_test/stage/.staging-windows-amd64-1/FoxPlay.exe") == "signed-amd64" ]] || { echo "amd64 exe not replaced" >&2; exit 1; }
[[ $(cat "$sig_test/stage/.staging-windows-arm64-2/FoxPlay.exe") == "signed-arm64" ]] || { echo "arm64 exe not replaced" >&2; exit 1; }
[[ $(cat "$sig_test/stage/.staging-windows-amd64-1/foxplay-setup-0.2.99-amd64.exe") == "setup-bin" ]] || { echo "setup exe should not be modified" >&2; exit 1; }

# 14. release-desktop.sh --windows-run-id merges signed Windows artifacts and SHA256SUMS.
desk_sp_rel="$tmp/release-signpath-0.2.99"
desk_sp_win="$tmp/win-signed-0.2.99"
mkdir -p "$desk_sp_rel/darwin-arm64" "$desk_sp_win/windows-amd64" "$desk_sp_win/windows-arm64"
printf 'darwin-archive\n' >"$desk_sp_rel/darwin-arm64/foxplay-0.2.99-darwin-arm64.tar.gz"
printf '{"version":"0.2.99"}\n' >"$desk_sp_rel/darwin-arm64/update-darwin-arm64.json"
printf 'deadbeef\n' >"$desk_sp_rel/SOURCE_COMMIT"
printf 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  foxplay-0.2.99-darwin-arm64.tar.gz\n' >"$desk_sp_rel/SHA256SUMS"
printf '9999999999999999999999999999999999999999999999999999999999999999  foxplay-setup-0.2.99-amd64.exe\n' >>"$desk_sp_rel/SHA256SUMS"

printf 'deadbeef\n' >"$desk_sp_win/SOURCE_COMMIT"
printf 'win-amd64-signed\n' >"$desk_sp_win/windows-amd64/FoxPlay.exe"
printf 'win-arm64-signed\n' >"$desk_sp_win/windows-arm64/FoxPlay.exe"
printf 'setup-amd64-signed\n' >"$desk_sp_win/windows-amd64/foxplay-setup-0.2.99-amd64.exe"
printf 'setup-arm64-signed\n' >"$desk_sp_win/windows-arm64/foxplay-setup-0.2.99-arm64.exe"
printf 'install-ps1\n' >"$desk_sp_win/windows-amd64/install.ps1"
printf 'install-ps1\n' >"$desk_sp_win/windows-arm64/install.ps1"
printf '{"version":"0.2.99"}\n' >"$desk_sp_win/windows-amd64/update-windows-amd64.json"
printf '{"version":"0.2.99"}\n' >"$desk_sp_win/windows-arm64/update-windows-arm64.json"
cat >"$desk_sp_win/SHA256SUMS" <<'EOF'
1111111111111111111111111111111111111111111111111111111111111111  install.ps1
2222222222222222222222222222222222222222222222222222222222222222  foxplay-setup-0.2.99-amd64.exe
3333333333333333333333333333333333333333333333333333333333333333  foxplay-setup-0.2.99-arm64.exe
EOF

desk_sp_log="$tmp/desk-sp.log"
: >"$desk_sp_log"
PATH="$fake_bin:$PATH" FOXPLAY_REPO="$repo" MOCK_PUB_LOG="$desk_sp_log" \
  EXISTING_SHA256SUMS_FILE="" \
  SIGNPATH_WINDOWS_ARTIFACT_DIR="$desk_sp_win" \
  SIGNPATH_ALLOW_UNSIGNED_TEST=1 \
  "$script_dir/release-desktop.sh" --release-dir "$desk_sp_rel" --windows-run-id 12345 --r2-only --no-site --no-prune >/dev/null

python3 - "$desk_sp_rel/SHA256SUMS" "$desk_sp_rel/windows-amd64/FoxPlay.exe" "$desk_sp_rel/windows-arm64/FoxPlay.exe" <<'PY'
import pathlib, sys
sums = pathlib.Path(sys.argv[1]).read_text(encoding="utf-8")
assert "9999999999999999999999999999999999999999999999999999999999999999" not in sums, sums
assert "2222222222222222222222222222222222222222222222222222222222222222  foxplay-setup-0.2.99-amd64.exe" in sums, sums
assert "3333333333333333333333333333333333333333333333333333333333333333  foxplay-setup-0.2.99-arm64.exe" in sums, sums
assert "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  foxplay-0.2.99-darwin-arm64.tar.gz" in sums, sums
assert pathlib.Path(sys.argv[2]).read_text(encoding="utf-8").strip() == "win-amd64-signed"
assert pathlib.Path(sys.argv[3]).read_text(encoding="utf-8").strip() == "win-arm64-signed"
PY

echo "PASS: test-build-release.sh"
