#!/bin/sh
/usr/sbin/sshd -E /var/log/sshd.log
exec dockerd-entrypoint.sh dockerd --host=unix:///var/run/docker.sock
