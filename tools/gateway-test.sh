#!/usr/bin/env bash
# The deployment test of the access gateway (FR-GW-01, ADR-038), run with: make test-gateway
#
# It uses the files of deploy/gateway/ as they are, with addresses filled in, and the real sshd, sudo, nftables,
# PostgreSQL and programs. The machines (gateway, Server 1, storage, Auditor server, an administrator's computer)
# are network namespaces of one Linux computer, joined by a virtual switch.
#
# It does NOT prove: separate computers and kernels, the real switches and firewalls, the machines' own sshd and
# nftables services and systemd units, a storage appliance, or anything about a console. All machines share one
# file system and one list of accounts.
#
# It needs root (in a container or a test machine), and changes nothing outside its own namespaces and its
# temporary folder. Needed: sshd ssh ssh-keygen ip nft sudo sudoreplay openssl python3, PostgreSQL's server
# programs, Go. Without installing anything, the packages can be unpacked into a folder:
#   apt-get download openssh-server openssh-client libwrap0 iproute2 libbpf1 libmnl0 libelf1t64
#   for f in *.deb; do dpkg -x "$f" tools; done
#   CMS_GATEWAY_TOOLS=$PWD/tools make test-gateway
set -euo pipefail

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
tools=${CMS_GATEWAY_TOOLS:-}
if [ -n "$tools" ]; then
	PATH=$PATH:$tools/usr/sbin:$tools/usr/bin:$tools/bin:$tools/sbin
	export LD_LIBRARY_PATH=$tools/usr/lib/x86_64-linux-gnu:$tools/lib/x86_64-linux-gnu
fi
pgbin=${PGBIN:-$(ls -d /usr/lib/postgresql/*/bin 2>/dev/null | sort -V | tail -1)}

# ---- outside the namespaces: check the tools and build the programs
if [ "${1:-}" != inside ]; then
	[ "$(id -u)" = 0 ] || { echo "gateway-test: needs root (namespaces)" >&2; exit 1; }
	for p in sshd ssh ssh-keygen ip nft sudo sudoreplay visudo openssl python3 setpriv unshare go "$pgbin/initdb"; do
		command -v "$p" >/dev/null || { echo "gateway-test: $p is not installed (see the head of this script)" >&2; exit 1; }
	done
	work=$(mktemp -d /tmp/cms-gateway-test.XXXXXX)
	trap 'rm -rf -- "$work"' EXIT
	chmod 755 "$work"
	(cd "$repo/server" && go build -o "$work/bin/" ./cmd/cms-server ./cmd/cms-auditor)
	# Every process started inside ends with the namespace, also when this script is stopped.
	unshare --mount --net --pid --fork --mount-proc --kill-child bash "$repo/tools/gateway-test.sh" inside "$work" &
	child=$!
	trap 'kill -KILL $child 2>/dev/null; exit 130' INT TERM
	wait $child
	exit
fi

# ---- inside
work=$2
cd "$work"
failures=0
pass() { echo "  ok    $1"; }
fail() { echo "  FAIL  $1"; failures=$((failures + 1)); }
# expect <what> <command...>: the command must succeed. refuse: it must fail.
expect() { local what=$1; shift; if "$@" >"$work/last" 2>&1; then pass "$what"; else fail "$what"; sed 's/^/        /' "$work/last"; fi; }
refuse() { local what=$1; shift; if "$@" >"$work/last" 2>&1; then fail "$what"; sed 's/^/        /' "$work/last"; else pass "$what"; fi; }
# within <seconds> <command...>: tried until it succeeds.
within() { local end=$((SECONDS + $1)); shift; until "$@" >/dev/null 2>&1; do [ $SECONDS -lt $end ] || return 1; sleep 0.5; done; }

gw=10.90.0.20 s1=10.90.0.10 st=10.90.0.11 au=10.90.0.30 pc=10.90.0.40
on() { local m=$1; shift; ip netns exec "$m" "$@"; }
# ends <pid>: the session ends by itself within 30 seconds; else it is stopped and counted.
ends() { if within 30 sh -c "! kill -0 $1 2>/dev/null"; then wait "$1" || true; else fail "the session did not end"; kill "$1"; fi; }

echo "== machines"
mount -t tmpfs none /run
mkdir -p /run/sshd /run/sudo /run/netns
python3 -I -c 'import socket,fcntl,struct;fcntl.ioctl(socket.socket(socket.AF_INET,socket.SOCK_DGRAM),0x8914,struct.pack("16sh14x",b"lo",0x49))'
ip link add br0 type bridge
ip link set br0 up
n=0
for m in "gw $gw" "s1 $s1" "st $st" "au $au" "pc $pc"; do
	read -r name address <<<"$m"
	n=$((n + 1))
	ip netns add "$name"
	ip link add "v$n" type veth peer name "p$n"
	ip link set "p$n" netns "$name"
	ip link set "v$n" master br0
	ip link set "v$n" up
	on "$name" ip addr add "$address/24" dev "p$n"
	on "$name" ip link set "p$n" up
	on "$name" ip link set lo up
done

# A private copy of /etc and /var/log: accounts and settings of this test only.
cp -a /etc "$work/etc"
mount --bind "$work/etc" /etc
mkdir "$work/log"
mount --bind "$work/log" /var/log
mount -t tmpfs none /usr/local/sbin
ln -s "$(command -v ssh)" /usr/local/sbin/ssh
ln -s "$pgbin/psql" /usr/local/sbin/psql

account() { # <name> <uid> <shell> <group>
	getent group "$4" >/dev/null || echo "$4:x:$2:" >>/etc/group
	echo "$1:x:$2:$(getent group "$4" | cut -d: -f3)::/nonexistent:$3" >>/etc/passwd
	echo "$1:*:19000:0:99999:7:::" >>/etc/shadow
}
getent passwd sshd >/dev/null || account sshd 7000 /usr/sbin/nologin sshd
account cms-gwssh 7001 /usr/sbin/nologin cms-gwssh
account cms-gwdb 7002 /usr/sbin/nologin cms-gwdb
account cms-gwlog 7003 /usr/sbin/nologin cms-gwlog
account asha 7011 /bin/sh cms-server-admins
account ravi 7012 /bin/sh cms-db-admins
account pgrun 7020 /bin/sh pgrun

# ---- the shipped files, with the addresses of this test
src=$repo/deploy/gateway
install -d -m 0755 /etc/cms-gateway /etc/cms-gateway/admin-keys /etc/ssh/cms-keys
install -d -o cms-gwssh -m 0700 /etc/cms-gateway/keys
fill() { # <file> <target> <mode>
	sed -e "s|<gateway address>|$gw|g" -e "s|<server 1 address>|$s1|g" -e "s|<storage address>|$st|g" \
		-e "s|<auditor server address>|$au|g" -e "s|<administrators' computers>|$pc|g" \
		-e "s|<network of the officers' computers>|$pc|g" -e "s|<port of gateway_listen>|8447|g" "$src/$1" >"$2"
	chmod "$3" "$2"
}
fill sshd_config /etc/cms-gateway/sshd_config 0644
fill cms-gateway-shell /etc/cms-gateway/cms-gateway-shell 0755
fill cms-gateway-connect /etc/cms-gateway/cms-gateway-connect 0755
fill ssh_config /etc/cms-gateway/ssh_config 0644
fill pg_service.conf /etc/cms-gateway/pg_service.conf 0644
fill sudoers /etc/sudoers.d/cms-gateway 0440
for f in gateway.nft managed/server1.nft managed/storage.nft; do fill "$f" "$work/$(basename "$f")" 0644; done
expect "sudo accepts the shipped rules" visudo -c -f /etc/sudoers.d/cms-gateway

key() { ssh-keygen -q -t ed25519 -N '' -C test -f "$1"; }
key /etc/cms-gateway/ssh_host_ed25519_key
mkdir "$work/admin" # the keys on the administrators' own computer
for a in asha ravi; do
	key "$work/admin/$a"
	cp "$work/admin/$a.pub" "/etc/cms-gateway/admin-keys/$a"
done
for a in asha; do
	key "/etc/cms-gateway/keys/$a"
	chown cms-gwssh "/etc/cms-gateway/keys/$a"
	chmod 0400 "/etc/cms-gateway/keys/$a"
	install -m 0644 "/etc/cms-gateway/keys/$a.pub" "/etc/ssh/cms-keys/$a"
done
: >/etc/cms-gateway/known_hosts
sshd=$(command -v sshd)
serve_ssh() { # <machine> <config>
	on "$1" "$sshd" -f "$2" -E "$work/sshd-$1.log"
}
for m in "s1 $s1" "st $st"; do
	read -r name address <<<"$m"
	key "$work/host-$name"
	echo "$address $(cut -d' ' -f1,2 "$work/host-$name.pub")" >>/etc/cms-gateway/known_hosts
	# The machine's ordinary sshd_config, which reads the shipped file first, as the distribution's does.
	{
		fill managed/sshd-managed.conf "$work/managed-$name.conf" 0644
		cat "$work/managed-$name.conf"
		printf 'ListenAddress %s\nHostKey %s\nUsePAM no\nPidFile none\n' "$address" "$work/host-$name"
	} >"$work/sshd_config-$name"
	serve_ssh "$name" "$work/sshd_config-$name"
done
serve_ssh gw /etc/cms-gateway/sshd_config
echo "$gw $(cut -d' ' -f1,2 /etc/cms-gateway/ssh_host_ed25519_key.pub)" >"$work/admin/known_hosts"

# ---- certificates, the database of Server 1, the Auditor server
new_key() { openssl ecparam -name prime256v1 -genkey -noout | openssl pkcs8 -topk8 -nocrypt -out "$1"; }
mkdir "$work/pki"
cd "$work/pki"
new_key ca.key
openssl req -x509 -new -key ca.key -days 2 -subj "/CN=test CA" -out ca.crt \
	-addext keyUsage=critical,keyCertSign,cRLSign
cert() { # <name> <common name> <extensions>
	new_key "$1.key"
	openssl req -new -key "$1.key" -subj "/CN=$2" -out "$1.csr"
	printf '%b' "$3" >"$1.ext"
	openssl x509 -req -in "$1.csr" -CA ca.crt -CAkey ca.key -CAcreateserial -days 2 -extfile "$1.ext" -out "$1.crt" 2>/dev/null
}
cert postgres "Server 1" "subjectAltName=IP:$s1\n"
cert auditor "Auditor server" "subjectAltName=IP:$au\nextendedKeyUsage=serverAuth\n"
cert gateway "Gateway" "extendedKeyUsage=clientAuth\n"
cert main "Server 1 web" "extendedKeyUsage=clientAuth\n"
new_key signing.key
: >index.txt
echo 01 >crlnumber
printf '[ca]\ndefault_ca=c\n[c]\ndatabase=index.txt\ncrlnumber=crlnumber\ndefault_md=sha256\ndefault_crl_days=2\n' >ca.cnf
mkdir crl
openssl ca -config ca.cnf -gencrl -keyfile ca.key -cert ca.crt 2>/dev/null | openssl crl -outform DER -out crl/list.crl
fingerprint() { openssl x509 -in "$1" -outform DER | sha256sum | cut -d' ' -f1; }
cd "$work"

pg=$work/pg
install -d -o pgrun "$pg" "$pg/data"
install -o pgrun -m 0600 pki/postgres.key "$pg/server.key"
install -o pgrun -m 0644 pki/postgres.crt "$pg/server.crt"
install -o pgrun -m 0644 pki/ca.crt "$pg/ca.crt"
cp pki/ca.crt /etc/cms-gateway/ca.crt
asdb() { setpriv --reuid=pgrun --regid=pgrun --clear-groups env HOME="$pg" "$@"; }
asdb "$pgbin/initdb" -D "$pg/data" -U pgrun --auth=trust >"$work/initdb.log"
cat >>"$pg/data/postgresql.conf" <<CONF
listen_addresses = '$s1'
port = 5432
unix_socket_directories = '$pg'
password_encryption = scram-sha-256
ssl = on
ssl_cert_file = '$pg/server.crt'
ssl_key_file = '$pg/server.key'
ssl_ca_file = '$pg/ca.crt'
CONF
on s1 setpriv --reuid=pgrun --regid=pgrun --clear-groups env HOME="$pg" "$pgbin/pg_ctl" -D "$pg/data" -l "$pg/log" -w start >/dev/null
sql() { asdb "$pgbin/psql" -X -q -v ON_ERROR_STOP=1 -h "$pg" -U pgrun "$@"; }
sql -d postgres -c 'CREATE DATABASE cms' -c 'CREATE DATABASE auditor'
# The programs run as root here and sign in as the cluster's superuser.
"$work/bin/cms-server" bootstrap -db "host=$pg user=pgrun dbname=cms"
"$work/bin/cms-server" migrate -db "host=$pg user=pgrun dbname=cms"
password=$(openssl rand -hex 16)
sql -d cms -c 'CREATE ROLE cms_admin_ravi LOGIN' -c 'GRANT cms_health TO cms_admin_ravi' \
	-c "ALTER ROLE cms_admin_ravi PASSWORD '$password'"
"$work/bin/cms-auditor" install -db "host=$pg user=pgrun dbname=auditor" >/dev/null
# The sign-in rules of the installation guide, section 8.1, with the gateway's address for the administrator.
# The two "trust" lines are for this test's own set-up.
cat >"$pg/data/pg_hba.conf" <<HBA
local     all        pgrun                                        trust
local     auditor    all                                          trust
local     cms        cms_app                                      scram-sha-256
hostssl   postgres   cms_admin_ravi     $gw/32                    scram-sha-256
HBA
sql -d postgres -c 'SELECT pg_reload_conf()' >/dev/null

cat >"$work/auditor.json" <<JSON
{"listen":"$au:8445","database":"postgres://cms_auditor@/auditor?host=$pg",
 "signing_key":"$work/pki/signing.key","tls_cert":"$work/pki/auditor.crt","tls_key":"$work/pki/auditor.key",
 "main_fingerprint":"$(fingerprint pki/main.crt)","roots":"$work/pki/ca.crt",
 "main_database":"postgres://cms_auditor_ro:unused@$s1:1/cms?sslmode=verify-full","crl_dir":"$work/pki/crl",
 "storage":"$work/pki/crl","auditor_address":"$au","admins":{"cms_admin_ravi":"$gw"},
 "gateway_listen":"$au:8447","gateway_fingerprint":"$(fingerprint pki/gateway.crt)"}
JSON
chmod 0600 "$work/auditor.json"
on au "$work/bin/cms-auditor" serve -config "$work/auditor.json" >"$work/auditor.log" 2>&1 &
asql() { sql -d auditor -At -c "$1"; }
alerted() { asql "SELECT reason FROM alerts WHERE kind = 'log'" | grep -q -- "$1"; }

# The gateway's sender, as its own account: it reads the recordings through their group and nothing else.
install -d -o cms-gwlog -m 0700 "$work/gwlog"
install -o cms-gwlog -m 0600 pki/gateway.key "$work/gwlog/gateway.key"
install -o cms-gwlog -m 0644 pki/gateway.crt "$work/gwlog/gateway.crt"
io=/var/log/cms-gateway
install -d -o root -g cms-gwlog -m 0750 $io
cat >"$work/gwlog/gatewaylog.json" <<JSON
{"log_dir":"$io","place":"$work/gwlog/place","auditor_url":"https://$au:8447",
 "auditor_fingerprint":"$(fingerprint pki/auditor.crt)",
 "tls_cert":"$work/gwlog/gateway.crt","tls_key":"$work/gwlog/gateway.key"}
JSON
chown cms-gwlog "$work/gwlog/gatewaylog.json"
chmod 0600 "$work/gwlog/gatewaylog.json"
# Not through "on": $! must be the sender itself, so that stopping it stops it.
start_sender() {
	ip netns exec gw setpriv --reuid=cms-gwlog --regid=cms-gwlog --clear-groups "$work/bin/cms-server" gatewaylog \
		-config "$work/gwlog/gatewaylog.json" >>"$work/gatewaylog.log" 2>&1 &
	sender=$!
}
start_sender
within 30 on pc bash -c "exec 3<>/dev/tcp/$au/8447" || { echo "the Auditor did not start"; cat "$work/auditor.log"; exit 1; }

# ssh from the administrator's computer, with his own key.
admin() { # <name> <ssh arguments...>
	local a=$1
	shift
	on pc ssh -F /dev/null -i "$work/admin/$a" -o IdentitiesOnly=yes -o BatchMode=yes -o ConnectTimeout=5 \
		-o UserKnownHostsFile="$work/admin/known_hosts" "$@"
}
# direct <from machine> <user> <host> <key>: an SSH connection that does not pass the gateway.
direct() {
	on "$1" ssh -F /dev/null -i "$4" -o IdentitiesOnly=yes -o BatchMode=yes -o ConnectTimeout=5 \
		-o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null "$2@$3" true
}
dbdirect() { # <from machine>
	on "$1" env PGPASSWORD="$password" "$pgbin/psql" -X -At \
		"host=$s1 port=5432 dbname=postgres user=cms_admin_ravi sslmode=verify-full sslrootcert=$work/pki/ca.crt connect_timeout=5" \
		-c 'SELECT 1'
}

echo "== refused by sshd and PostgreSQL alone (no firewall)"
# Even with the key that the gateway holds, taken to another computer.
cp /etc/cms-gateway/keys/asha "$work/admin/stolen"
chmod 0600 "$work/admin/stolen"
refuse "server 1: SSH from the administrator's computer, with the gateway's key" direct pc asha $s1 "$work/admin/stolen"
refuse "storage: SSH from the administrator's computer, with the gateway's key" direct pc asha $st "$work/admin/stolen"
expect "server 1: the same key is accepted from the gateway (the test can sign in at all)" direct gw asha $s1 "$work/admin/stolen"
refuse "server 1: the administrator's own key opens nothing, even from the gateway" direct gw asha $s1 "$work/admin/asha"
refuse "server 1: no password sign-in is offered" on gw ssh -F /dev/null -o PreferredAuthentications=password,keyboard-interactive \
	-o BatchMode=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null asha@$s1 true
refuse "database: sign-in from the administrator's computer with the right password" dbdirect pc
if grep -q 'pg_hba.conf' "$work/last"; then pass "  and PostgreSQL says why: no line of pg_hba.conf"; else fail "  refused for another reason: $(cat "$work/last")"; fi
expect "database: the same sign-in from the gateway's address" dbdirect gw

echo "== the gateway gives the recorded way and nothing else"
refuse "no target named" admin asha asha@$gw
refuse "a command of the caller's" admin asha asha@$gw 'id'
refuse "a target with a command after it" admin asha asha@$gw 'server; id'
refuse "a port forwarded through the gateway" admin asha -W $s1:22 asha@$gw
refuse "a file copy (sftp subsystem)" admin asha -s asha@$gw sftp
refuse "a server administrator asks for the database" admin asha asha@$gw database
refuse "a database administrator asks for a server" admin ravi ravi@$gw server

echo "== a recorded session on Server 1"
# The session stays open until the pipe is closed.
mkfifo "$work/typing"
admin asha -tt asha@$gw server <"$work/typing" >"$work/session.out" 2>&1 &
session=$!
exec 7>"$work/typing"
sleep 3
printf 'echo MARKER-$((6*7)) from=$SSH_CONNECTION\r' >&7
expect "the session runs on Server 1, from the gateway's address" within 20 grep -q "MARKER-42 from=$gw " "$work/session.out"
first=$(ls -d $io/00/00/* | tail -1)
expect "the gateway's recording has it while the session is open" within 10 grep -a -q MARKER-42 "$first/ttyout"
expect "the Auditor server has it while the session is open" within 10 sh -c \
	"setpriv --reuid=pgrun --regid=pgrun --clear-groups $pgbin/psql -X -At -h $pg -U pgrun -d auditor -c \
	\"SELECT position('MARKER-42'::bytea in data) FROM gateway_parts WHERE file = 'ttyout'\" | grep -qv '^0$'"
# The way the installation guide (section 6.1) has a password typed into a shell on a server.
secret=$(openssl rand -hex 16)
printf 'bash -c "read -rsp Password: X; echo TYPED-\$((6*7))"\r' >&7
expect "the server asks for a password" within 20 grep -q 'Password:' "$work/session.out"
sleep 1
printf '%s\r' "$secret" >&7
expect "the password was taken" within 20 grep -q TYPED-42 "$work/session.out"
refuse "a password typed at a shell's prompt is not in the recording" grep -r -a -q -- "$secret" $io
refuse "the administrator cannot read the recording" setpriv --reuid=asha --regid=cms-server-admins --clear-groups cat "$first/ttyout"
refuse "the administrator cannot remove the recording" setpriv --reuid=asha --regid=cms-server-admins --clear-groups rm -f "$first/ttyout"
refuse "the sender's account cannot change the recording" setpriv --reuid=cms-gwlog --regid=cms-gwlog --clear-groups \
	sh -c "echo x >>$first/ttyout"
printf 'exit\r' >&7
exec 7>&-
ends $session
expect "the recording is marked ended when the session ends" within 10 sh -c "[ -z \"\$(find $first/timing -perm /222)\" ]"

echo "== a recorded database session; the password is not recorded"
rm "$work/typing"
mkfifo "$work/typing"
admin ravi -tt ravi@$gw database <"$work/typing" >"$work/db.out" 2>&1 &
session=$!
exec 7>"$work/typing"
expect "psql asks for the password" within 20 grep -q 'Password' "$work/db.out"
sleep 1
printf '%s\r' "$password" >&7
sleep 2
printf "SELECT 'MARKER-' || 6*7;\r" >&7
expect "the database answers" within 20 grep -q 'MARKER-42' "$work/db.out"
# The session's account is shared: no command of psql may start a program under it (installation guide, section 15.8).
printf '\\! echo ESCAPE-$((6*7))\r' >&7
printf 'SELECT 1 \\g |echo PIPE-$((6*7))\r' >&7
printf '\\echo `echo TICK-$((6*7))`\r' >&7
printf "SELECT 'AFTER-' || 6*7;\r" >&7
expect "psql goes on" within 20 grep -q 'AFTER-42' "$work/db.out"
refuse "no program is started from psql" grep -Eq 'ESCAPE-42|PIPE-42|TICK-42' "$work/db.out"
printf '\\q\r' >&7
exec 7>&-
ends $session
second=$(ls -d $io/00/00/* | tail -1)
[ "$second" != "$first" ] || fail "the database session has no recording of its own"
expect "the statement typed is in the recording" grep -a -q "SELECT 'MARKER-'" "$second/ttyin"
refuse "the password is nowhere in the recordings" grep -r -a -q -- "$password" $io

echo "== the Auditor's copy"
ended() { [ "$(asql 'SELECT count(*) FROM gateway_parts WHERE ended')" -ge "$1" ]; }
expect "both sessions have arrived, ended" within 15 ended 2
"$work/bin/cms-auditor" recordings -config "$work/auditor.json" "$work/export" >"$work/recordings.txt"
sed 's/^/        /' "$work/recordings.txt"
copy_of() { ls -d "$work/export"/*-"$(basename "$(dirname "$(dirname "$1")")")$(basename "$(dirname "$1")")$(basename "$1")"; }
for dir in "$first" "$second"; do
	for f in log ttyin ttyout timing; do
		expect "the same bytes: $(basename "$dir")/$f" cmp "$dir/$f" "$(copy_of "$dir")/$f"
	done
done
expect "sudoreplay replays the Auditor's copy" sh -c \
	"sudoreplay -d $work/export -m 0.1 -s 100 $(basename "$(copy_of "$first")")/ | grep -a -q MARKER-42"

echo "== what is done to a recording on the gateway is seen by the Auditor"
cp "$second/ttyout" "$work/before"
: >"$work/gwlog/place" && rm "$work/gwlog/place"
kill $sender && wait $sender || true
refuse "the sender is stopped" pgrep -f "cms-server gatewaylog"
sed 's/MARKER-42/MARKER-00/g' "$work/before" >"$second/ttyout"
start_sender
expect "a recording rewritten after it arrived raises an alert" within 20 alerted "other bytes"
"$work/bin/cms-auditor" recordings -config "$work/auditor.json" "$work/export2" >/dev/null
expect "and the Auditor keeps what arrived first" cmp "$work/before" "$work/export2/$(basename "$(copy_of "$second")")/ttyout"

echo "== a recording stopped halfway"
rm "$work/typing"
mkfifo "$work/typing"
admin asha -tt asha@$gw server <"$work/typing" >"$work/killed.out" 2>&1 &
session=$!
exec 7>"$work/typing"
sleep 3
third=$(ls -d $io/00/00/* | tail -1)
# Only root of the gateway can do this: kill the recording sudo.
recorder=$(pgrep -o -f "^/usr/bin/sudo -n -u cms-gwssh")
kill -9 "$recorder"
sleep 2
printf 'echo AFTER-$((6*7))\r' >&7 2>/dev/null || true
sleep 3
refuse "nothing typed after the recorder was killed reaches the server" grep -q AFTER-42 "$work/killed.out"
exec 7>&-
kill $session 2>/dev/null || true
wait $session 2>/dev/null || true
expect "the recording stays not ended on the gateway" sh -c "[ -n \"\$(find $third/timing -perm /222)\" ]"
"$work/bin/cms-auditor" recordings -config "$work/auditor.json" "$work/export3" >"$work/recordings3.txt"
expect "and the Auditor's list says so" grep -q "not ended" "$work/recordings3.txt"

echo "== with the shipped firewall rules"
# Stands for the web server of Server 1.
ip netns exec s1 python3 -I -c 'import socket,time;s=socket.create_server(("'$s1'",8443));time.sleep(600)' &
expect "the web port of Server 1 listens" within 30 ip netns exec pc bash -c "exec 3<>/dev/tcp/$s1/8443"
expect "nftables takes the rules of Server 1" on s1 nft -f "$work/server1.nft"
expect "nftables takes the rules of the storage" on st nft -f "$work/storage.nft"
expect "nftables takes the rules of the gateway" on gw nft -f "$work/gateway.nft"
check() { on "$1" "$work/bin/cms-server" gateway-check -open "$2" -refused $s1:22,$s1:5432,$st:22; }
expect "gateway-check from the administrator's computer: every direct way is refused" check pc $gw:22,$s1:8443
sed 's/^/        /' "$work/last"
# The gateway's firewall lets one account reach the servers by SSH: for that account the way is open.
refuse "gateway-check reports the open ways when run where they are open (on the gateway)" \
	on gw setpriv --reuid=cms-gwssh --regid=cms-gwssh --clear-groups "$work/bin/cms-server" gateway-check \
	-open $s1:22 -refused $s1:22,$s1:5432,$st:22
sed 's/^/        /' "$work/last"
expect "a session through the gateway still works (server)" sh -c \
	"echo exit | ip netns exec pc ssh -F /dev/null -i $work/admin/asha -o BatchMode=yes -o UserKnownHostsFile=$work/admin/known_hosts -tt asha@$gw server"
expect "a session through the gateway still works (storage)" sh -c \
	"echo exit | ip netns exec pc ssh -F /dev/null -i $work/admin/asha -o BatchMode=yes -o UserKnownHostsFile=$work/admin/known_hosts -tt asha@$gw storage"
reach() { on gw setpriv --reuid="$1" --regid="$1" --clear-groups timeout 3 bash -c "exec 3<>/dev/tcp/$2/$3"; }
refuse "the database account of the gateway reaches no SSH" reach cms-gwdb $s1 22
refuse "the SSH account of the gateway reaches no database" reach cms-gwssh $s1 5432
expect "the database account reaches the database" reach cms-gwdb $s1 5432

echo "== a gateway that stops sending"
kill $sender && wait $sender || true
expect "silence raises an alert within 90 seconds" within 90 alerted "gateway is silent"

echo
if [ "$failures" != 0 ]; then
	echo "gateway-test: $failures checks FAILED. Logs: the Auditor's and the gateway's sender:"
	tail -n 20 "$work/auditor.log" "$work/gatewaylog.log" "$work"/sshd-*.log
	exit 1
fi
echo "gateway-test: all checks passed"
