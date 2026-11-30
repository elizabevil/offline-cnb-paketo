#!/bin/sh
# Minimal useradd for distroless base: no adduser applet, write passwd/group directly.
set -eu
uid=""
name=""
home=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -u) uid="$2"; shift 2 ;;
    -d) home="$2"; shift 2 ;;
    -g|-G|-s|-c) shift 2 ;;
    -m|-M|-r) shift ;;
    *) name="$1"; shift ;;
  esac
done
[ -n "$name" ] || { echo "useradd: missing name" >&2; exit 2; }
[ -n "$uid" ] || uid=1000
[ -n "$home" ] || home="/home/$name"
grep -q "^$name:" /etc/passwd 2>/dev/null && exit 0
grep -q "^$name:" /etc/group 2>/dev/null || echo "$name:x:$uid:" >> /etc/group
echo "$name:x:$uid:$uid::$home:/bin/sh" >> /etc/passwd
mkdir -p "$home"
chown "$uid:$uid" "$home"
