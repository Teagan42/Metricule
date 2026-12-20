#!/bin/sh
# Run Metricule inside an application's container, then exec the application's
# own entrypoint so it keeps PID 1 and its signal handling.
#
# Usage: with-metricule <application entrypoint> [arguments...]
#
#   METRICULE_CONFIG    configuration file (default /etc/metricule/metricule.yaml)
#   METRICULE_DATABASE  SQLite file to wait for; Metricule runs as its owner
#
# Metricule is restarted with capped backoff if it exits. It never takes the
# application down with it.
set -eu

config=${METRICULE_CONFIG:-/etc/metricule/metricule.yaml}
database=${METRICULE_DATABASE:?METRICULE_DATABASE must name the application database}

log() { echo "with-metricule: $*" >&2; }

# A root reader would create a root-owned -shm file and lock the application out.
run_metricule() {
	if [ "$(id -u)" != 0 ]; then
		metricule serve --config "$config"
		return
	fi
	owner=$(stat -c '%u:%g' "$database")
	if [ "${owner%%:*}" = 0 ]; then
		log "refusing to run as root: $database is owned by root"
		return 1
	fi
	if command -v gosu >/dev/null; then
		gosu "$owner" metricule serve --config "$config"
	elif command -v su-exec >/dev/null; then
		su-exec "$owner" metricule serve --config "$config"
	elif command -v setpriv >/dev/null; then
		setpriv --reuid "${owner%%:*}" --regid "${owner##*:}" --clear-groups \
			metricule serve --config "$config"
	else
		log "running as root with no gosu, su-exec, or setpriv to drop privileges"
		return 1
	fi
}

supervise() {
	# metricule serve exits when the database is absent, so wait for first boot.
	if [ ! -f "$database" ]; then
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
		sleep "$delay"
		if [ "$delay" -lt 60 ]; then delay=$((delay * 2)); fi
	done
}

supervise &
exec "$@"
