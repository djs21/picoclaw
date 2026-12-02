BEAD: picoclaw-re8
EPIC: picoclaw-tgy (openspec vcc-recall)
PERAN: worker (capability: docs)
REPO: /home/djs/project/picoclaw

WORKTREE (wajib): /home/djs/project/picoclaw/.worktrees/picoclaw-re8 (branch feat/picoclaw-re8).
Kerjakan HANYA di worktree itu. Verifikasi dengan `grep` dari dalam worktree.
Jangan `git add`/`commit`/`push`.

FAKTA YANG SUDAH MENDARAT (baca kodenya, jangan mengarang):
- `pkg/tools/vcc_recall.go`, registrasi kondisional di `pkg/agent/instance.go`
- `pkg/vcc/recall*.go`, `pkg/vcc/compile.go` (`CompileInput.RecallNote`), `pkg/vcc/merge.go`
  (`RECALL_NOTE`/`TRANSCRIPT_NOTE`, `stripRecallNote`)
- `pkg/agent/vcc_note_guard_test.go` (guard anti-instruksi-hantu)
- `pkg/memory.SessionFileBase/SessionJSONLPath`, `session.JSONLBackend.HistoryOffset`
- `JSONLBackend.Save` = durability barrier, `JSONLBackend.CompactHistory()` = reclaim eksplisit

TUGAS:
- pkg/tools/AGENTS.md Local Contracts: (a) tool yang butuh state runtime per-turn wajib mengambilnya dari context (tools.ToolSessionKey/ToolSessionContext), bukan session ID yang di-capture; (b) tool yang membaca penyimpanan sesi wajib memakai memory.SessionFileBase/SessionJSONLPath supaya aturan nama file punya satu pemilik; (c) catat bahwa vcc_recall didaftarkan bersyarat context_manager=vcc sehingga tidak masuk tabel dashboard/IsToolEnabled.
- pkg/agent/AGENTS.md: catat kontrak compaction ContextManager - compact wajib mempertahankan transkrip mentah (TruncateHistory, bukan SetHistory kosong), wajib sadar-reason, dan wajib mengirim SourceIndices agar ref (#N) tetap bisa diresolusi.
- Rapikan Child DOX Index bila kepemilikan berubah. Hapus teks basi yang bertentangan.

BACA: AGENTS.md (root, termasuk blok kontrak DOX), pkg/AGENTS.md, pkg/tools/AGENTS.md, pkg/agent/AGENTS.md.

BATAS: ringkas, operasional, English, tanpa catatan harian.

VERIFIKASI:
grep -q vcc_recall pkg/tools/AGENTS.md && grep -q TruncateHistory pkg/agent/AGENTS.md

LAPOR:
Wajib: baris pertama isi laporan harus `BEAD: picoclaw-re8` (dibaca orcflow untuk verifikasi + close).
orcmail report "[picoclaw-re8] kontrak DOX tercatat" --file <laporan>.md

BATAS KEWENANGAN: worker TIDAK commit, TIDAK push, TIDAK menutup bead. Serahkan
diff + saran pesan commit ke orc; hanya orc yang commit dan close.
