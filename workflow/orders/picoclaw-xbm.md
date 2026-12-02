BEAD: picoclaw-xbm
EPIC: picoclaw-tgy (openspec vcc-recall)
PERAN: worker (capability: go)
REPO: /home/djs/project/picoclaw

WORKTREE (wajib): /home/djs/project/picoclaw/.worktrees/picoclaw-xbm (branch feat/picoclaw-xbm).
Kerjakan HANYA di worktree itu; checkout utama dipegang orc. Jalankan tes dari dalem
worktree. Jangan `git add`/`commit`/`push`/`checkout` branch lain.

CATATAN: branch ini sudah memuat picoclaw-97x dan picoclaw-91v. `context_vcc.go`
kini memakai `TruncateHistory`, `JSONLBackend.Save` tidak lagi merebut ruang, dan
ada `historyOffsetProvider` opsional - jangan mengembalikan `SetHistory`, dan
jangan menambah `HistoryOffset` kedua.

KONTEKS:
vccContextManager.Compact mengabaikan req.Reason, jadi jalur ContextCompressReasonSummarize (pkg/agent/pipeline_finalize.go:68-77, pkg/agent/pipeline_execute.go:835-841) memadatkan setiap turn. legacyContextManager hanya meringkas setelah melewati ambang (pkg/agent/context_legacy.go:85-106).

TUGAS:
- pkg/agent/context_vcc.go: switch req.Reason. proactive_budget & llm_retry => compile+truncate seperti sekarang. summarize => return nil kecuali len(history) > agent.SummarizeMessageThreshold ATAU estimasi token > agent.ContextWindow * agent.SummarizeTokenPercent / 100 (pakai vcc.EstimateTokensFromChars dan estimator yang sama dengan legacy).
- Tidak menulis summary dan tidak emit event pada jalur no-op.
- Tes: di bawah ambang (pesan & token) => history/summary utuh, tanpa event; di atas ambang pesan => compact; di atas ambang token => compact; proactive & llm_retry selalu compact; nil request tetap nil.

BACA: AGENTS.md, pkg/AGENTS.md, pkg/agent/AGENTS.md, pkg/agent/context_legacy.go, pkg/agent/context_vcc.go, pkg/agent/context_vcc_test.go.

BATAS: gunakan field AgentInstance yang sudah terisi dari defaults (instance.go:229,340), jangan baca config ulang. File < 400 LOC.

VERIFIKASI:
go test -tags goolm,stdjson ./pkg/agent/...

LAPOR:
Wajib: baris pertama isi laporan harus `BEAD: picoclaw-xbm` (dibaca orcflow untuk verifikasi + close).
orcmail report "[picoclaw-xbm] compact sadar-reason" --file <laporan>.md

BATAS KEWENANGAN: worker TIDAK commit, TIDAK push, TIDAK menutup bead. Serahkan
diff + saran pesan commit ke orc; hanya orc yang commit dan close.
