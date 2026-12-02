BEAD: picoclaw-crm
EPIC: picoclaw-tgy (openspec vcc-recall)
PERAN: worker (capability: docs)
REPO: /home/djs/project/picoclaw

WORKTREE (wajib): /home/djs/project/picoclaw/.worktrees/picoclaw-crm (branch feat/picoclaw-crm).
Kerjakan HANYA di worktree itu; checkout utama dipegang orc. Jalankan
`./scripts/lint-docs.sh` dari dalam worktree. Jangan `git add`/`commit`/`push`.

FAKTA KODE YANG BOLEH DIDOKUMENTASIKAN (verifikasi sendiri, jangan mengarang):
- `pkg/tools/vcc_recall.go` + registrasi kondisional di `pkg/agent/instance.go`
- `pkg/vcc/recall*.go` (lima mode, cap 50 KB, PAGE_SIZE=5, RANGE_PAGE_SIZE=20, RECENT_COUNT=25)
- `JSONLBackend.Save` = durability barrier; `JSONLBackend.CompactHistory()` = satu-satunya reclaim
- `TruncateHistory` append-only + `HistoryOffset` -> `#N` stabil

TUGAS:
- docs/guides/configuration.md: tulis ulang paragraf VCC agar sesuai perilaku nyata (seksi summary, note recall, ketersediaan tool vcc_recall, transkrip append-only). Jangan menulis default dari ingatan - baca pkg/config/defaults.go.
- docs/reference/tools_configuration.md: subseksi `### vcc_recall` di bawah Lazy Tool Loading: hanya terdaftar saat agents.defaults.context_manager=vcc; deferred saat lazy_loading (schema tersembunyi, baris manifest, jalur load_tool/tool_search_tool_regex/AutoPromote); lima mode; arti #N; cap 50 KB; catatan auto_intercept=false.
- docs/guides/session-guide.md: subbagian singkat summary vs transkrip mentah: TruncateHistory mempertahankan baris, `JSONLBackend.Save` hanya durability barrier (tidak lagi merebut ruang), `JSONLBackend.CompactHistory()` adalah satu-satunya jalur reclaim eksplisit dan menghapus riwayat yang bisa di-recall, vcc_recall hanya membaca sesi saat ini.

BACA: AGENTS.md, docs/AGENTS.md, docs/guides/configuration.md, docs/reference/tools_configuration.md, docs/guides/session-guide.md, pkg/config/defaults.go.

BATAS: English-only, satu file kanonik per dokumen; setiap nama tool yang disebut harus benar-benar terdaftar (docs/AGENTS.md Work Guidance).

VERIFIKASI:
./scripts/lint-docs.sh

LAPOR:
Wajib: baris pertama isi laporan harus `BEAD: picoclaw-crm` (dibaca orcflow untuk verifikasi + close).
orcmail report "[picoclaw-crm] docs recall selesai" --file <laporan>.md

BATAS KEWENANGAN: worker TIDAK commit, TIDAK push, TIDAK menutup bead. Serahkan
diff + saran pesan commit ke orc; hanya orc yang commit dan close.
