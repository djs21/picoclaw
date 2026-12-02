BEAD: picoclaw-clv
EPIC: picoclaw-tgy (openspec vcc-recall)
PERAN: worker (capability: go) — fase ini bergerbang human
REPO: /home/djs/project/picoclaw

TUGAS:
Verifikasi akhir openspec change vcc-recall. Jalankan dan kutip output:
1. go build -tags goolm,stdjson ./...
2. go test -tags goolm,stdjson $(go list ./... | grep -v "github.com/sipeed/picoclaw/web/")
3. go test -tags goolm,stdjson $(go list ./... | grep "picoclaw/web/")
4. ./scripts/lint-docs.sh
5. orcflow plan --scope picoclaw (harus exit 0)
6. orcflow status --audit
7. Bukti end-to-end: satu sesi yang di-compact tetap punya baris JSONL, summary memuat (#N), dan vcc_recall mengembalikan isi yang lebih lama dari titik truncation.

BATAS:
Worker tidak menutup bead dan tidak commit; orc yang menutup setelah acceptance
lulus (policy: authority.close=orcflow, autonomy=true) dan orc yang commit.
Worker hanya boleh mengusulkan perbaikan tes atomik, bukan commit.

LAPOR:
Wajib: baris pertama isi laporan harus `BEAD: picoclaw-clv` (dibaca orcflow untuk verifikasi + close).
orcmail report "[picoclaw-clv] verifikasi vcc-recall selesai" --file <laporan>.md
Isi laporan: tujuh perintah di atas + output persisnya, plus daftar bead yang selesai.
