#!/bin/sh
# Writes p11/embedded.blood: the seed and L3's standard library, which Blood has no way to put in a binary but as text. Run from anywhere; a test fails when it is out of date.
set -eu
here=$(dirname "$0")
fast=$here/../fast
out=$here/p11/embedded.blood
{
    echo '// Written by ../gen-embedded.sh from ../../fast/testdata/l3seed.p11 and ../../fast/std. Do not edit.'
    echo 'namespace p11'
    echo
    printf 'const SEED_BASE64: str = "%s"\n' "$(base64 -w 0 "$fast/testdata/l3seed.p11")"
    echo
    echo '// The files of the standard library, by name.'
    echo 'fn std_base64(name: str) -> Option<str> {'
    echo '    match name {'
    for f in "$fast"/std/*.l3; do
        printf '        "%s" => .Some("%s"),\n' "$(basename "$f" .l3)" "$(base64 -w 0 "$f")"
    done
    echo '        _ => .None,'
    echo '    }'
    echo '}'
} > "$out"
