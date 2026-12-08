#!/usr/bin/env fish
# Private values are read from files, never command-line arguments or stdout.
# Run only on an isolated Garuda test workspace. Never set deletion policies.
# Optional selection: LIBNUP_TEST_PROTOCOL=torrent|nzb, LIBNUP_TEST_QUERY,
# LIBNUP_TEST_TORRENT_INDEXER=<Prowlarr ID>, LIBNUP_TEST_TORRENT_SOURCE=<label>.
set -l root (path resolve (path dirname (status filename))/..)
cd $root; or exit 1
for variable in LIBNUP_TEST_ACCESS LIBNUP_TEST_DATA LIBNUP_TEST_REPORT LIBNUP_REQUIRED_PROXY
    if not set -q $variable
        echo "Variable requise : $variable" >&2
        exit 2
    end
end
set -l phase $argv[1]
switch $phase
    case selection envoi
        if not set -q LIBNUP_TEST_PROWLARR
            echo "LIBNUP_TEST_PROWLARR doit désigner le fichier privé de connexion Prowlarr." >&2
            exit 2
        end
        if test $phase = selection
            set -lx LIBNUP_TEST_SEARCH_ONLY 1
        else
            if not set -q LIBNUP_TEST_APPROVED_RELEASES
                echo "La liste privée des noms de releases explicitement autorisées est requise." >&2
                exit 2
            end
        end
        go test -tags libnup_live ./internal/debrid -run '^TestLibnupLiveAcceptance$' -count=1 -v -timeout 35m
    case lecture
        go test -tags libnup_live ./internal/app -run '^TestLibnupLivePlayback$' -count=1 -v -timeout 10m
    case '*'
        echo "Usage : scripts/libnup-validation.fish selection|envoi|lecture" >&2
        echo "Clé/manifest/proxy et Prowlarr : fichiers JSON privés, hors dépôt. Conservation keep obligatoire." >&2
        exit 2
end
