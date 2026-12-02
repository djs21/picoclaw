BEAD: picoclaw-gmd
EPIC: picoclaw-tgy (openspec vcc-recall)
PERAN: worker (capability: go)
REPO: /home/djs/project/picoclaw

KONTEKS:
Kelas bug "instruksi hantu" belum dijaga: RECALL_NOTE (pkg/vcc/merge.go:10) adalah konstanta yang bisa menyebut tool yang tak terdaftar, dan pkg/vcc/compile_test.go:72 hanya menguji string muncul sekali.

TUGAS:
- pkg/vcc: tambah `TRANSCRIPT_NOTE` dan `CompileInput.RecallNote`; compile.go menambahkan note hanya bila tidak kosong; merge.go stripRecallNote menghapus kedua jenis note sebelum merge.
- pkg/agent/context_vcc.go: kirim vcc.RECALL_NOTE bila agent memiliki HasRegistered("vcc_recall"), selain itu vcc.TRANSCRIPT_NOTE.
- Tes pkg/vcc: note absen saat RecallNote kosong; hanya satu note setelah dua compaction; stripRecallNote menangani note fallback.
- Tes guard baru di pkg/agent: pindai sumber penghasil summary untuk nama tool yang disebut note/template dan pastikan semuanya ada di registry tool bawaan, sehingga note yang menyebut tool fiktif gagal di CI, bukan di turn.

BACA: AGENTS.md, pkg/AGENTS.md, pkg/agent/AGENTS.md, pkg/vcc/compile.go, pkg/vcc/merge.go, pkg/vcc/compile_test.go, pkg/agent/context_vcc.go.

BATAS: pkg/vcc tetap bebas registry (keputusan ketersediaan milik adapter); file < 400 LOC.

VERIFIKASI:
go test -tags goolm,stdjson ./pkg/vcc/... ./pkg/agent/... ./pkg/tools/...
Buktikan guard gagal bila nama tool di note diubah menjadi nama fiktif.

LAPOR:
Wajib: baris pertama isi laporan harus `BEAD: picoclaw-gmd` (dibaca orcflow untuk verifikasi + close).
orcmail report "[picoclaw-gmd] note hanya menyebut tool nyata" --file <laporan>.md

BATAS KEWENANGAN: worker TIDAK commit, TIDAK push, TIDAK menutup bead. Serahkan
diff + saran pesan commit ke orc; hanya orc yang commit dan close.
Pengecualian: bead ini menutup bug workspace-p20 secara substansi; serahkan bukti
ke orc agar orc yang menjalankan `sbeads close workspace-p20`.
