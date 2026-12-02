BEAD: picoclaw-mx4
EPIC: picoclaw-tgy (openspec vcc-recall)
PERAN: worker (capability: go)
REPO: /home/djs/project/picoclaw

KONTEKS:
Note di setiap summary menyuruh model memanggil vcc_recall, tetapi tool itu tidak terdaftar di mana pun.

TUGAS:
- pkg/tools/vcc_recall.go: `VCCRecallTool{sessionsDir string}` implementasi tools.Tool. Name "vcc_recall"; Description menyatakan: recall bagian awal sesi termasuk yang dibuang compaction, pakai sebelum bilang konteks hilang, sebutkan lima mode dan arti #N. Parameters: query, range (2 item), expand, mode (hybrid|touched), page. Execute: `tools.ToolSessionKey(ctx)` -> `memory.SessionJSONLPath(sessionsDir, key)` -> `vcc.Recall` -> `&ToolResult{ForLLM: text, Silent: true}`. File belum ada => hasil ramah "belum ada transkrip", bukan IsError.
- pkg/agent/instance.go: daftarkan lewat closure `registerTool` yang sudah ada, hanya bila cfg.Agents.Defaults.ContextManager == "vcc", memakai sessionsDir yang sudah dihitung. Tanpa field config baru, tanpa entri katalog dashboard.
- Tes: pkg/tools/vcc_recall_test.go (resolusi path dari ToolSessionKey, pesan file hilang, Silent=true); pkg/agent (hidden vs core saat lazy_loading on/off, muncul di SnapshotManifest saat hidden, AutoPromote saat dipanggil langsung dengan auto_intercept=true, dan TIDAK terdaftar untuk context_manager legacy).

BACA: AGENTS.md, pkg/AGENTS.md, pkg/tools/AGENTS.md, pkg/tools/load_tool.go, pkg/tools/registry.go, pkg/agent/instance.go, pkg/agent/prompt_contributors.go.

BATAS: pkg/tools tidak boleh impor pkg/agent (import cycle); hanya baca sesi saat ini; file < 400 LOC.

VERIFIKASI:
go test -tags goolm,stdjson ./pkg/tools/... ./pkg/agent/... ./pkg/vcc/...

LAPOR:
Wajib: baris pertama isi laporan harus `BEAD: picoclaw-mx4` (dibaca orcflow untuk verifikasi + close).
orcmail report "[picoclaw-mx4] vcc_recall terdaftar (lazy)" --file <laporan>.md

BATAS KEWENANGAN: worker TIDAK commit, TIDAK push, TIDAK menutup bead. Serahkan
diff + saran pesan commit ke orc; hanya orc yang commit dan close.
