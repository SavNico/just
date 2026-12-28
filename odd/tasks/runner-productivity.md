# Runner productivity
Branch feat/command-palette · base 2f6ef26. Preserve existing global JSON and shell integrations.
## Specs
S1 «paso 3. Problemas que solucionaría antes de agregar features» — “Argumentos reinterpretados por el shell”: literal extra arguments, including delegated execution, preserve script semantics.
S2 «paso 3. Problemas que solucionaría antes de agregar features» — “Eliminación sin confirmación”, “Escritura no atómica”, “Errores de configuración ocultos”: TUI confirmation and undo, atomic private replacement with backup, surface errors.
S3 «4. Refactor de arquitectura» — “la CLI y la TUI deberían consumir la misma lógica de negocio”. Separate internal/domain, storage, runner, completion, cli and tui with thin main.
S4 «Fuzzy Search interactivo» — “Búsqueda por alias, descripción y comando.” Keyboard navigation, preview, run, edit, copy, just -s and TUI entry.
S5 «Historial, favoritos y frecuencia de uso» — just --history, just --favorites, just --recent; last execution, duration, exit code, counts, favorite toggle, search ranking.
## Tasks
T1 S1 worker done | cc2126a + 28ad2b8 (CLI tests and independent recheck passed)
T2 S2 worker done | 7728741 + 34b343a (storage verified, help restored and tested; stability slice ends)
T3 S3 worker done | 9d6347d (refactor slice; suite, vet, 19 differential and 17 independent comparisons passed)
T4 S4 worker done | caecfad (palette slice; tests, vet, 80/140/180 columns and independent PTY passed)
T5 S5 worker done | 33fcf68 (usage slice; 36 concurrent runs verified, 13 differential probes, suite 1.65s / 54.1%, vet, Linux and Windows cross-builds passed; native Windows not tested)
## Log
L1 Arranquemos por el paso 3. Problemas que solucionaría antes de agregar features, 4. Refactor de arquitectura. Luego implementa Fuzzy Search interactivo, Historial, favoritos y frecuencia de uso
