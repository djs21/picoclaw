BEAD: picoclaw-uyr
EPIC: picoclaw-tgy (openspec vcc-recall)
PERAN: worker (capability: go)
REPO: /home/djs/project/picoclaw

WORKTREE (wajib): /home/djs/project/picoclaw/.worktrees/picoclaw-uyr (branch feat/picoclaw-uyr).
Kerjakan HANYA di worktree itu; checkout utama dipegang orc. Jalankan tes dari dalem
worktree. Jangan `git add`/`commit`/`push`/`checkout` branch lain.

CATATAN: bead picoclaw-97x sudah merge ke branch ini, jadi `pkg/memory.SessionFileBase`,
`pkg/memory.SessionJSONLPath`, `JSONLStore.HistoryOffset`, dan
`session.JSONLBackend.HistoryOffset` sudah tersedia - pakai itu, jangan duplikasi.

KONTEKS:
Summary tidak pernah memuat (#N) karena CompileInput.SourceIndices tidak pernah diisi produksi. Ref sudah bisa dirender oleh pkg/vcc/brief_build.go:108-149.

TUGAS:
- pkg/vcc/compile.go: dokumentasikan kontrak indeks pada komentar SourceIndices: indeks baris 0-based di JSONL sesi, termasuk baris yang di-skip truncation.
- pkg/agent/context_vcc.go: ambil offset via type assertion interface opsional historyOffsetProvider (dari bead picoclaw-97x; absen => 0), susun SourceIndices = offset+i untuk history yang dikompilasi, dan alirkan juga pada fitSummaryToBudget (hitung ulang saat window digeser).
- Tes: (a) pkg/agent/context_vcc_test.go memastikan summary memuat (#N) dengan N == offset+posisi pesan tool-call; (b) pkg/vcc memastikan SourceIndices nil/pendek tidak merender ref dan tidak panic.

BACA: AGENTS.md, pkg/AGENTS.md, pkg/vcc/compile.go, pkg/vcc/normalize.go, pkg/vcc/brief_build.go, pkg/agent/context_vcc.go.

BATAS: jangan ubah rendering di brief_build.go; tanpa dependensi baru; file < 400 LOC.

VERIFIKASI:
go test -tags goolm,stdjson ./pkg/vcc/... ./pkg/agent/...

LAPOR:
Wajib: baris pertama isi laporan harus `BEAD: picoclaw-uyr` (dibaca orcflow untuk verifikasi + close).
orcmail report "[picoclaw-uyr] ref (#N) aktif" --file <laporan>.md

BATAS KEWENANGAN: worker TIDAK commit, TIDAK push, TIDAK menutup bead. Serahkan
diff + saran pesan commit ke orc; hanya orc yang commit dan close.
