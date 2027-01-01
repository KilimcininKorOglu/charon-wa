#!/bin/sh
# Collects the license texts of every third-party component in a release
# archive, because their licenses require the text beside a binary or a bundle.
# Fails when a component has no text. Run it with `make licenses`.
#
# Usage: scripts/third-party-licenses.sh <output file>
set -eu
export LC_ALL=C

out=$1
tmp=$out.tmp
trap 'rm -f "$tmp"' EXIT

# webp-go links prebuilt libwebp archives without their license. Keep this
# version equal to the one inside webp-go.
LIBWEBP_VERSION=1.6.0

# The C compilers of goreleaser-cross link parts of their own runtime into the
# API. check_package keeps these versions equal to the ones in the image.
MINGW_VERSION=11.0.1
GCC_VERSION=13.2.0

WEB_LICENSES=web/dist/licenses.json

fail() {
	echo "third-party-licenses: $1" >&2
	exit 1
}

header() {
	line="================================================================"
	printf '%s\n%s\n%s\n\n' "$line" "$1" "$line"
}

# fetch <component> <base URL> <file>...
fetch() {
	header "$1"
	base=$2
	shift 2
	for file in "$@"; do
		curl -fsSL --retry 3 "$base/$file"
		echo
	done
}

# check_package <Debian package> <expected upstream version>
# Only the release image has these packages, so other hosts skip the check.
check_package() {
	command -v dpkg-query >/dev/null 2>&1 || return 0
	installed=$(dpkg-query -W -f '${Version}' "$1" 2>/dev/null) || return 0
	case $installed in
	"" | "$2"-*) ;;
	*) fail "$1 is $installed, but this script names $2" ;;
	esac
}

# The platforms and the two binaries use different modules, so the list covers
# all of them. The API needs CGO, and the worker builds without it.
go_modules() {
	for target in linux/amd64 linux/arm64 windows/amd64 darwin/amd64 darwin/arm64; do
		for build in "1 ." "0 ./cmd/worker/"; do
			CGO_ENABLED=${build%% *} GOOS=${target%/*} GOARCH=${target#*/} go list -deps \
				-f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}|{{.Dir}}{{end}}{{end}}' \
				"${build#* }" || return 1
		done
	done
}

go_licenses() {
	# Homebrew keeps the license of Go one directory above GOROOT.
	goroot=$(go env GOROOT)
	[ -f "$goroot/LICENSE" ] || goroot=$goroot/..
	modules=$(go_modules)
	{
		echo "Go standard library $(go env GOVERSION)|$goroot"
		echo "$modules" | sort -u
	} | while IFS='|' read -r name dir; do
		[ -n "$name" ] || continue
		files=$(find "$dir" -maxdepth 1 -type f \( -iname 'LICEN[CS]E*' -o -iname 'COPYING*' -o -iname 'NOTICE*' \) ! -name '*.go' | sort)
		[ -n "$files" ] || fail "no license file for $name"
		header "$name"
		echo "$files" | while read -r file; do
			cat "$file"
			echo
		done
	done
}

# Vite lists the packages inside the JavaScript bundle. A package can hold a
# nested package.json without a license, such as libphonenumber-js/max. Its
# parent package covers it, so only an entry without such a parent fails.
web_licenses() {
	[ -f "$WEB_LICENSES" ] || fail "$WEB_LICENSES is missing, run make build-web first"
	missing=$(jq -r '
		[.[] | select((.text // "") != "") | .name + "/"] as $covered
		| .[] | select((.text // "") == "") | .name
		| select(. as $name | any($covered[]; . as $parent | $name | startswith($parent)) | not)
	' "$WEB_LICENSES")
	[ -z "$missing" ] || fail "no license text for the npm package $missing"

	jq -r '.[] | select((.text // "") != "") | "\(.name) \(.version)"' "$WEB_LICENSES" |
		while read -r name version; do
			header "$name $version"
			jq -r --arg name "$name" --arg version "$version" \
				'.[] | select(.name == $name and .version == $version) | .text' "$WEB_LICENSES"
			echo
		done

	# The stylesheet contains Tailwind code and loads the font. Vite lists neither.
	for package in tailwindcss @fontsource-variable/jetbrains-mono; do
		dir=web/node_modules/$package
		[ -s "$dir/LICENSE" ] || fail "no license text for the npm package $package"
		header "$package $(jq -r .version "$dir/package.json")"
		cat "$dir/LICENSE"
		echo
	done
}

native_licenses() {
	fetch "libwebp $LIBWEBP_VERSION" \
		"https://raw.githubusercontent.com/webmproject/libwebp/v$LIBWEBP_VERSION" COPYING PATENTS
	fetch "mingw-w64 runtime $MINGW_VERSION (Windows binary)" \
		"https://raw.githubusercontent.com/mingw-w64/mingw-w64/v$MINGW_VERSION" \
		COPYING.MinGW-w64-runtime/COPYING.MinGW-w64-runtime.txt
	fetch "GCC runtime library $GCC_VERSION (Linux and Windows binaries)" \
		"https://raw.githubusercontent.com/gcc-mirror/gcc/releases/gcc-$GCC_VERSION" COPYING.RUNTIME COPYING3
}

check_package mingw-w64-common "$MINGW_VERSION"
check_package gcc-mingw-w64-base "$GCC_VERSION"

mkdir -p "$(dirname "$out")"
go_licenses >"$tmp"
web_licenses >>"$tmp"
native_licenses >>"$tmp"
mv "$tmp" "$out"
echo "License texts written: $out"
