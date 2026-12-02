BEAD: picoclaw-97x
EPIC: picoclaw-tgy (openspec vcc-recall)
PERAN: worker (capability: go)
REPO: /home/djs/project/picoclaw

WORKTREE (wajib): /home/djs/project/picoclaw/.worktrees/picoclaw-97x (branch feat/picoclaw-97x).
Kerjakan HANYA di worktree itu; checkout utama dipegang orc. Jalankan tes dari dalem
worktree. Jangan `git add`/`commit`/`push`/`checkout` branch lain.

BACA DULU (wajib, urut):
1. AGENTS.md (root) — build tags, sbeads, larangan commit di sesi orc.
2. pkg/AGENTS.md
3. pkg/memory/*.go: jsonl.go (sanitizeKey, meta skip, TruncateHistory, rewriteJSONL)
4. pkg/session/jsonl_backend.go (pola type assertion metaAwareStore)

TUGAS:
Ekspor primitif yang dibutuhkan recall dan compiler, tanpa mengubah perilaku pemanggil lama.
- pkg/memory/jsonl.go: `SessionFileBase(key string) string` (aturan sanitize: ':' '/' '\' -> '_'), `SessionJSONLPath(dir, key string) string`, `(s *JSONLStore) HistoryOffset(ctx, sessionKey) (int, error)` membaca meta.Skip (meta tidak ada => 0, nil). sanitizeKey menjadi alias tipis.
- pkg/session/jsonl_backend.go: `(b *JSONLBackend) HistoryOffset(sessionKey string) int`, delegasi bila store mendukung, selain itu 0.
- Tes: tabel sanitize, SessionJSONLPath cocok dengan file hasil AddFullMessage, HistoryOffset 0 sebelum truncate dan sama dengan indeks baris window yang dipertahankan setelah TruncateHistory(key,N), HistoryOffset 0 untuk store tanpa metode.

BATAS:
- Jangan ubah interface session.SessionStore.
- Jangan ubah perilaku TruncateHistory/SetHistory.
- File < 400 LOC. Build tag goolm,stdjson.

VERIFIKASI (harus lulus sebelum lapor):
go test -tags goolm,stdjson ./pkg/memory/... ./pkg/session/...

LAPOR:
Wajib: baris pertama isi laporan harus `BEAD: picoclaw-97x` (dibaca orcflow untuk verifikasi + close).
orcmail report "[picoclaw-97x] helper path+offset selesai" --file <laporan>.md
Isi laporan: file diubah, perintah verifikasi + output, saran pesan commit.

BATAS KEWENANGAN: worker TIDAK commit, TIDAK push, TIDAK menutup bead. Serahkan
diff + saran pesan commit ke orc; hanya orc yang commit dan close
(policy: vcs.commit_by=orc, authority.close=orcflow).
