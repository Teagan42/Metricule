#!/bin/sh
# Run Metricule inside an application's container, then exec the application's
# own entrypoint so it keeps PID 1 and its signal handling.
#
# Usage: with-metricule <application entrypoint> [arguments...]
#
#   METRICULE_ENABLED       "false" runs only the application (default true)
#   METRICULE_CONFIG        configuration file or directory
#                           (default /etc/metricule/metricule.yaml)
#   METRICULE_DATABASE      SQLite file to wait for; Metricule runs as its owner
#   METRICULE_USER          uid:gid to run Metricule as, instead of the file owner
#   METRICULE_VERSION       release to download when metricule is not on PATH
#                           (default latest)
#   METRICULE_HOME          directory for the downloaded binary (default /tmp/metricule)
#   METRICULE_RELEASES_URL  release download base
#                           (default https://github.com/teagan42/metricule/releases)
#
# A failed download is retried, and Metricule is restarted if it exits, both
# with capped backoff. Neither ever takes the application down with it.
set -eu

log() { echo "with-metricule: $*" >&2; }

if [ "$#" -eq 0 ]; then
	log "usage: with-metricule <application entrypoint> [arguments...]"
	exit 2
fi

case ${METRICULE_ENABLED:-true} in
false | 0 | no) exec "$@" ;;
esac

config=${METRICULE_CONFIG:-/etc/metricule/metricule.yaml}
database=${METRICULE_DATABASE:-}
user=${METRICULE_USER:-}
version=${METRICULE_VERSION:-latest}
home=${METRICULE_HOME:-/tmp/metricule}
releases=${METRICULE_RELEASES_URL:-https://github.com/teagan42/metricule/releases}

numeric() { case $1 in '' | *[!0-9]*) return 1 ;; esac }

if [ -n "$user" ]; then
	case $user in
	*:*) numeric "${user%%:*}" && numeric "${user#*:}" ;;
	*) false ;;
	esac || {
		log "METRICULE_USER must be numeric uid:gid, got '$user'"
		exit 2
	}
fi

fetch() {
	if command -v curl >/dev/null; then
		curl -fsSL -o "$2" "$1"
	else
		wget -q -O "$2" "$1"
	fi
}

# Returns 2 when retrying cannot help, 1 when it might.
download() {
	case $(uname -m) in
	x86_64 | amd64) asset=metricule-linux-amd64 ;;
	aarch64 | arm64) asset=metricule-linux-arm64 ;;
	*)
		log "no metricule release is built for $(uname -m)"
		return 2
		;;
	esac
	if ! command -v curl >/dev/null && ! command -v wget >/dev/null; then
		log "neither curl nor wget is installed to download metricule"
		return 2
	fi
	if ! command -v sha256sum >/dev/null; then
		log "sha256sum is not installed, so a download cannot be verified"
		return 2
	fi
	case $version in
	latest) url=$releases/latest/download ;;
	*) url=$releases/download/v${version#v} ;;
	esac

	mkdir -p "$home" && tmp=$(mktemp -d "$home/download.XXXXXX") || return 1
	if ! fetch "$url/$asset" "$tmp/$asset" || ! fetch "$url/$asset.sha256" "$tmp/sha256"; then
		log "could not download $url/$asset"
		rm -rf "$tmp"
		return 1
	fi
	expected=$(cut -d ' ' -f 1 "$tmp/sha256")
	actual=$(sha256sum "$tmp/$asset" | cut -d ' ' -f 1)
	if [ -z "$expected" ] || [ "$expected" != "$actual" ]; then
		log "checksum mismatch for $url/$asset"
		rm -rf "$tmp"
		return 1
	fi
	# Rename within one directory so the cached fallback is never half-written.
	chmod 0755 "$tmp/$asset" && mv -f "$tmp/$asset" "$home/metricule"
	status=$?
	rm -rf "$tmp"
	return "$status"
}

# Sets bin. A binary already on PATH wins, so images that bake one in never download.
resolve() {
	if bin=$(command -v metricule); then
		return 0
	fi
	log "downloading metricule $version"
	status=0
	download || status=$?
	if [ "$status" -eq 0 ]; then
		bin=$home/metricule
		log "installed $("$bin" version | head -n 1)"
	elif [ -x "$home/metricule" ]; then
		bin=$home/metricule
		log "download failed; using the copy already in $home"
	else
		return "$status"
	fi
}

# A root reader would create a root-owned -shm file and lock the application out.
run_metricule() {
	if [ "$(id -u)" != 0 ]; then
		"$bin" serve --config "$config"
		return
	fi
	owner=$user
	if [ -z "$owner" ] && [ -n "$database" ]; then
		owner=$(stat -c '%u:%g' "$database")
		if [ "${owner%%:*}" = 0 ]; then
			log "refusing to run as root: $database is owned by root; set METRICULE_USER"
			return 1
		fi
	fi
	if [ -z "$owner" ]; then
		log "running as root; set METRICULE_USER to drop privileges"
		"$bin" serve --config "$config"
	elif command -v gosu >/dev/null; then
		gosu "$owner" "$bin" serve --config "$config"
	elif command -v su-exec >/dev/null; then
		su-exec "$owner" "$bin" serve --config "$config"
	elif command -v s6-applyuidgid >/dev/null; then
		s6-applyuidgid -u "${owner%%:*}" -g "${owner##*:}" -G "" \
			"$bin" serve --config "$config"
	# BusyBox setpriv has no --reuid, so only util-linux's qualifies.
	elif command -v setpriv >/dev/null && setpriv --help 2>&1 | grep -q -- --reuid; then
		setpriv --reuid "${owner%%:*}" --regid "${owner##*:}" --clear-groups \
			"$bin" serve --config "$config"
	else
		log "running as root with no gosu, su-exec, s6-applyuidgid, or util-linux setpriv to drop privileges"
		return 1
	fi
}

backoff() {
	sleep "$delay"
	if [ "$delay" -lt 60 ]; then delay=$((delay * 2)); fi
}

supervise() {
	delay=1
	while :; do
		status=0
		resolve || status=$?
		if [ "$status" -eq 0 ]; then break; fi
		if [ "$status" -eq 2 ]; then
			log "metricule will not run"
			return
		fi
		log "retrying download in ${delay}s"
		backoff
	done

	# metricule serve exits when the database is absent, so wait for first boot.
	if [ -n "$database" ] && [ ! -f "$database" ]; then
		log "waiting for $database"
		until [ -f "$database" ]; do sleep 2; done
	fi
	delay=1
	while :; do
		started=$(date +%s)
		status=0
		run_metricule || status=$?
		# A run that lasted a minute was healthy, so the backoff starts over.
		if [ $(($(date +%s) - started)) -ge 60 ]; then delay=1; fi
		log "metricule exited with status $status; restarting in ${delay}s"
		backoff
	done
}

supervise &
exec "$@"
