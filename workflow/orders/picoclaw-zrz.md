BEAD: picoclaw-zrz
EPIC: picoclaw-tgy (openspec vcc-recall)
PERAN: worker (capability: go2)
REPO: /home/djs/project/picoclaw

WORKTREE (wajib): /home/djs/project/picoclaw/.worktrees/picoclaw-zrz (branch feat/picoclaw-zrz).
Kerjakan HANYA di worktree itu; checkout utama dipegang orc. Jalankan tes dari dalem
worktree. Jangan `git add`/`commit`/`push`/`checkout` branch lain.

CATATAN: branch ini sudah memuat picoclaw-97x, 91v, dan uyr. `pkg/vcc/compile.go`
sudah mendokumentasikan kontrak SourceIndices; `pkg/agent/context_vcc.go` sudah
mengirim SourceIndices. Jangan ubah keduanya - bead ini murni `pkg/vcc` recall.

KONTEKS:
Belum ada lapisan retrieval atas JSONL sesi. Referensi algoritma: pi-vcc `src/core/search-entries.ts` (BM25), `src/core/recall-run.ts` (mode), `src/core/format-recall.ts` (render).

TUGAS (paket murni, tanpa impor pkg/providers maupun picoclaw lain):
- pkg/vcc/recall.go: `Entry{Index int; Role string; Text string; Tools []string}`; `LoadEntries(path)` streaming per baris (lewati baris kosong/rusak, pertahankan posisi agar #N stabil, kembalikan nomor baris yang dilewati); `Recall(path string, req RecallRequest) (string, error)` yang mendispatch lima mode.
- pkg/vcc/recall_rank.go: tokenizer lowercase, BM25 k1=1.2 b=0.75 idf=log((N-df+0.5)/(df+0.5)+1), relative floor 0.35 dari skor teratas, tie-break deterministik per indeks, jalur regex dengan fallback keyword bila tidak ada match.
- pkg/vcc/recall_render.go: render `[#N] role` + body terpotong, agregasi `mode:"touched"` dari argumen tool call, hint paging (PAGE_SIZE=5, RANGE_PAGE_SIZE=20, RECENT_COUNT=25), cap 50 KB per panggilan dengan peringatan di baris pertama, dan sebutkan argumen yang tidak terpakai oleh mode terpilih.
- RecallRequest: Query, Range []int, Expand []int, Mode string, Page int. TANPA Scope (riwayat picoclaw linear).
- Tes: fixture di t.TempDir(); uji stabilitas indeks, urutan OR-ranking, fallback regex, pruning floor, pesan page di luar rentang, expand teks penuh vs terpotong, agregasi touched, clip 50 KB, baris rusak dilewati, determinisme (dua panggilan identik => byte identik).

BACA: AGENTS.md, pkg/AGENTS.md, pkg/vcc/compile.go, pkg/vcc/content.go, pkg/vcc/normalize.go, spesifikasi openspec/changes/vcc-recall/specs/vcc-recall/spec.md.

BATAS: tanpa LLM/jaringan, tanpa dependensi baru, file < 400 LOC, iterasi map selalu di-sort sebelum dirender.

VERIFIKASI:
go test -tags goolm,stdjson ./pkg/vcc/...

LAPOR:
Wajib: baris pertama isi laporan harus `BEAD: picoclaw-zrz` (dibaca orcflow untuk verifikasi + close).
orcmail report "[picoclaw-zrz] recall core selesai" --file <laporan>.md

BATAS KEWENANGAN: worker TIDAK commit, TIDAK push, TIDAK menutup bead. Serahkan
diff + saran pesan commit ke orc; hanya orc yang commit dan close.
