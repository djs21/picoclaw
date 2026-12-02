BEAD: picoclaw-91v
EPIC: picoclaw-tgy (openspec vcc-recall)
PERAN: worker (capability: go)
REPO: /home/djs/project/picoclaw

WORKTREE (wajib): /home/djs/project/picoclaw/.worktrees/picoclaw-91v (branch feat/picoclaw-91v).
Kerjakan HANYA di worktree itu; checkout utama dipegang orc. Jalankan tes dari dalem
worktree. Jangan `git add`/`commit`/`push`/`checkout` branch lain.

KONTEKS BUG:
pkg/agent/context_vcc.go Compact memanggil SetHistory(key, []providers.Message{}) dan JSONLStore.SetHistory menulis ulang file (pkg/memory/jsonl.go:749 -> rewriteJSONL:837), sehingga transkrip mentah hilang. Terukur: 61 sesi ber-note vcc_recall punya 0 baris JSONL. Spec arsip REQ-4 (openspec/specs/vcc-context-manager/spec.md) sudah mewajibkan TruncateHistory.

TUGAS:
- Ganti pemanggilan itu menjadi TruncateHistory(req.SessionKey, 0). Pertahankan SetSummary, Save, dan payload event (DroppedMessages/RemainingMessages) apa adanya.
- Tambah tes regresi di pkg/agent/context_vcc_test.go memakai backend nyata (memory.NewJSONLStore(t.TempDir()) + session.NewJSONLBackend): setelah Compact, GetHistory kosong tetapi file .jsonl masih memuat semua baris lama, dan append berikutnya menambah baris (bukan menulis ulang).
- Jangan sentuh legacy/seahorse.

BACA: AGENTS.md, pkg/AGENTS.md, pkg/agent/AGENTS.md, pkg/agent/context_vcc.go, pkg/memory/jsonl.go.

BATAS: bentuk summary tidak berubah; error tetap log-and-continue (spec REQ-10); file < 400 LOC.

VERIFIKASI:
go test -tags goolm,stdjson ./pkg/memory/... ./pkg/agent/...

LAPOR:
Wajib: baris pertama isi laporan harus `BEAD: picoclaw-91v` (dibaca orcflow untuk verifikasi + close).
orcmail report "[picoclaw-91v] transkrip tetap di disk" --file <laporan>.md
Sertakan output verifikasi dan bukti bahwa tes gagal bila SetHistory dikembalikan.

BATAS KEWENANGAN: worker TIDAK commit, TIDAK push, TIDAK menutup bead. Serahkan
diff + saran pesan commit ke orc; hanya orc yang commit dan close.
