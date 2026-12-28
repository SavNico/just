# History compaction
Branch feat/command-palette · base 6a04900. Lossless; no retention cutoff.
## Specs
S1 «Impleméntalo» — «la compactación del historial: actualmente genera un archivo por evento y puede crecer indefinidamente.» Preserve --history, --recent, --favorites and search, including existing events.
## Tasks
T1 S1 worker done | d8cfdb0 + 7d73882 (128 events to 1 archive; 278 concurrent-fixture events preserved; independent Unix recheck, suite 2.87s, vet, storage race and cross-builds passed)
## Log
L1 Impleméntalo
L2 Scope: automatic, lossless compaction; use isolated fixtures, leave untracked just2 untouched.
