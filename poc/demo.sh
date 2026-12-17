#!/usr/bin/env bash
# Sites on localhost: witnesses, a follow chain, a crawl, an allowlist, a
# move, and a stolen key. Pass --keep to leave the servers running afterward.
set -euo pipefail
cd "$(dirname "$0")"
go build -o mm .
rm -rf demo
mkdir demo

declare -A pid
serve() { ./mm serve "demo/$1" ${2:-} >/dev/null 2>&1 & pid[$1${2:+ $2}]=$!; sleep 0.3; }
cleanup() { kill "${pid[@]}" 2>/dev/null || true; }
trap cleanup EXIT
step() { printf '\n== %s\n' "$*"; }
witnesses=http://localhost:8091,http://localhost:8092
poll() { ./mm crawl demo/wendy; ./mm crawl demo/walt; }

step "two volunteers, Wendy and Walt, stand up sites to act as witnesses"
./mm init -name Wendy -url http://localhost:8091 -member wendy demo/wendy
./mm init -name Walt -url http://localhost:8092 -member walt demo/walt
serve wendy
serve walt

step "four people stand up sites naming Wendy and Walt as witnesses; Bob's is shared with Bea, and Dave keeps a mirror"
./mm init -name Alice -url http://localhost:8081 -member alice -witnesses $witnesses demo/alice
./mm init -name Bob -url http://localhost:8082 -member bob -witnesses $witnesses demo/bob
./mm member demo/bob bea
./mm init -name Carol -url http://localhost:8083 -member carol -witnesses $witnesses demo/carol
./mm init -name Dave -url http://localhost:8084 -member dave -witnesses $witnesses demo/dave
./mm mirror demo/dave http://localhost:8094

step "they publish; every post is signed by its author"
echo "First post from a site that is mine." | ./mm post -title "Hello" demo/alice
echo "Bob here." | ./mm post -author bob -title "Bob's first" demo/bob
echo "Bea here. Same site, my own key." | ./mm post -author bea -title "Bea's first" demo/bob
echo "Carol writes about gardens." | ./mm post -title "Gardens" demo/carol
echo "Dave writes things people would rather he didn't." | ./mm post -title "Uncomfortable" demo/dave
for s in alice bob carol dave; do serve "$s"; done
serve dave http://localhost:8094

step "Wendy and Walt agree to witness them, and poll"
for port in 8081 8082 8083 8084; do
	./mm witness demo/wendy http://localhost:$port
	./mm witness demo/walt http://localhost:$port
done
poll

step "Carol follows Dave, Bob follows Carol, Alice follows Bob"
./mm follow demo/carol http://localhost:8084
./mm follow demo/bob http://localhost:8083
./mm follow demo/alice http://localhost:8082

step "Alice crawls outward from the sites she follows"
./mm crawl demo/alice
./mm directory demo/alice

step "Alice allowlists Dave, three hops away, from her own directory"
./mm follow demo/alice Dave

step "Dave's host drops him; he comes back at a new address, and his mirror carries the news"
kill "${pid[dave]}"
./mm seturl demo/dave http://localhost:8085
serve dave

step "his witnesses poll every address he listed, and pick up the move from the mirror"
poll

step "Mallory grabs Dave's old address"
./mm init -name Mallory -url http://localhost:8084 -member mallory demo/mallory
serve mallory

step "Alice crawls: her hint for Dave leads to Mallory, so she asks Dave's witnesses where he went"
./mm crawl demo/alice
./mm directory demo/alice

step "Bob's laptop is stolen; the thief has his site key, but not the recovery sheet in his drawer"
cp -r demo/bob demo/thief
rm demo/thief/keys/recovery.key

step "Bob rotates with his recovery sheet: new site key, same identity; his witnesses see it"
./mm rotate demo/bob
poll
./mm crawl demo/alice

step "the thief stands up Bob's site elsewhere with the stolen key and the old log"
./mm seturl demo/thief http://localhost:8086
serve thief
./mm follow demo/alice http://localhost:8086 || true

step "Carol has never seen Bob, but his witnesses have"
./mm follow demo/carol http://localhost:8086 || true

step "and the thief cannot rotate Bob out with a key of his own, because the next key was committed in advance"
cp demo/mallory/keys/recovery.key demo/thief/keys/recovery.key
./mm rotate demo/thief || true
./mm directory demo/alice

if [[ ${1:-} == --keep ]]; then
	step "sites running at http://localhost:8081 through 8094; Ctrl-C to stop"
	wait
fi
