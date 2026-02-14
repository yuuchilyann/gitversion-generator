# gitversion-generator 計畫草案

## 問題與目標
建立一個可開源、跨平台（macOS / Windows / Linux）使用的工具，從 Git 歷史自動產生「使用者可讀」版本更新資訊，並移除技術細節與敏感資訊。  
工具需優先支援本機掃描流程（不依賴 Git 帳號登入），必要時可選配遠端存取。

## 技術選型結論（Go vs Python）
- **建議主語言：Go（推薦）**
  - 單一靜態執行檔，安裝與散佈最簡單（對開源專案與跨平台最友善）。
  - 在 macOS（含 VSCode）可直接 `go build` 產生對應平台 binary，CI 也易做多平台發布。
  - 對 Git 掃描、CLI 工具、並行處理與效能表現穩定。
  - 讓使用者不需先安裝 Python runtime 或處理虛擬環境相依。
- **Python 適用情境**
  - 若要極快驗證 LLM prompt、資料清理規則、實驗型功能，Python 原型速度較快。
  - 若團隊主要是 Python 生態，可先 Python PoC，再轉 Go 正式化。

> 決策建議：**核心 CLI 以 Go 實作**；如需快速試驗，可先做小型 Python 腳本作為研究工具，不納入正式發行路徑。

## 系統範圍與架構
1. **輸入來源**
   - 本機 Git repository（預設）
   - 可選：遠端 clone/fetch 後再本機處理（不直接把內容送雲端）
2. **資料擷取層**
   - 只抓 commit metadata 與可控摘要（hash、subject、body、author、time、tag 範圍）
   - 預設不送完整 code diff 給 LLM（降低敏感暴露風險）
3. **資訊過濾層**
   - 規則式清洗（關鍵字、路徑、token pattern、ticket/internal id）
   - 分類（feat/fix/refactor/docs/chore）
4. **摘要生成層**
   - Provider 抽象介面（本地 LLM / API LLM）
   - 設定讀取順序：使用者目錄設定檔 -> 互動式輸入（缺少時）
   - 產出「使用者版」release notes（新功能、修復、相容性提醒）
5. **輸出層**
   - Markdown / JSON
   - 可輸出到 CHANGELOG、Release draft、stdout

## 執行流程邏輯（啟動時）
1. 使用者執行可執行檔（預設工作目錄 = 目前目錄）。
2. 程式先檢查目前目錄是否存在 `.git`（或可解析為 Git worktree）。
3. 若存在：直接以目前目錄作為目標專案，進入 Git 歷史擷取流程。
4. 若不存在：開啟 TUI 引導使用者貼上目標專案路徑。
5. 驗證輸入路徑是否存在且為 Git 專案；失敗則顯示原因並可重新輸入。
6. 驗證成功後，詢問是否將此路徑儲存為下次預設來源（可選）。
7. 進入版本資訊生成流程（過濾 -> 分類 -> LLM 摘要 -> 輸出）。

## 分段實作步驟與細節
### A. 讀取與分析 Git 目錄
- 啟動時檢查目前目錄是否為 Git 專案；若否則以 TUI 要求輸入目標路徑。
- 驗證路徑存在、可讀、且含 `.git`（或可由 `git rev-parse --is-inside-work-tree` 判定）。
- 取得版本區間（例如 `lastTag..HEAD` 或 `--since`）並抽取 commit metadata。
- 執行前置清洗：移除疑似敏感資訊（token、內部 URL、機密代碼模式）。
- CLI 預覽格式採 `short-hash + 日期時間 + subject`（例如：`abc1234 2026-02-13 10:20:30 feat: ...`）。

### B. 串接 LLM 服務
- 先讀使用者目錄設定檔（URL、model、API key）；缺少時進入 TUI 互動輸入。
- 輸入完成後詢問是否儲存，若同意則寫回使用者目錄設定檔供下次重用。
- 透過 provider 介面呼叫 LLM（本地 Ollama / 遠端 API），並統一 timeout、retry、錯誤訊息格式。
- Prompt 僅送出清洗後的 commit 資訊與分類結果，不傳原始程式碼 diff（預設）。
- Prompt 預設以 commit 第一行 subject 為主，僅在後續需求再擴充納入 body。
- Prompt 明確要求輸出語言為「繁體中文（台灣）」。
- Prompt 輸入可依 `day` 或 `month` 分組 commit，讓 LLM 依日期版本產生段落。
- 分組資料採逐組送入 LLM，並回報處理進度（progress）。

### C. 整理與輸出資料
- 將結果整理為固定結構：新功能、修正、相容性提醒、已知限制（可選）。
- 以「版本日期」為主軸條列更新內容（例如：`## 2026-02-13`）。
- 支援 Markdown（預設）與 JSON 輸出，並可寫入檔案或 stdout。
- 輸出前做一次內容檢查（敏感詞二次過濾 + 空內容保護）。
- 產生完成後回報統計（掃描 commit 數、被過濾筆數、輸出路徑）。
- 提供 CLI 參數：`--group-by day|month`、`--format markdown|json`、`--output <path>`。

## 工作計畫（Workplan）
- [x] 初始化 Go CLI 專案骨架（cobra 或 stdlib flag）
- [ ] 設計設定檔格式（`gitversion-generator.yaml`）與預設值
- [x] 設計設定檔格式（使用者目錄 `config.json`）與預設值
- [x] 實作啟動目錄 Git 偵測與 fallback TUI 路徑輸入流程（含路徑驗證與重試）
- [x] 實作 Git 歷史擷取（tag..HEAD、commit range、latest N）
- [x] 實作敏感資訊過濾器（規則集 + 可自訂）
- [ ] 實作變更分類器（Conventional Commits + fallback heuristic）
- [x] 定義 LLM provider 介面與本地 provider（Ollama/API 相容）最小可行版本
- [x] 實作 LLM 連線設定流程（讀取使用者目錄設定檔，缺少時互動詢問並可選擇儲存）
- [x] 產出 Markdown release notes（繁中模板，含日期版本段落）
- [x] 加入 `--output`、`--group-by`、`--format` CLI 參數
- [ ] 建立測試（單元測試：過濾/分類；整合測試：fixture repo）
- [ ] 建立 GitHub Actions（test、lint、cross-build）
- [ ] 建立 release 流程（goreleaser 或 actions artifact）
- [ ] 撰寫開源文件（README、安全聲明、隱私聲明、範例）

## 開源與安全注意事項
- 預設本地模式，不要求帳號登入。
- 若啟用遠端或雲端 LLM，需明確告知「哪些資料會被送出」。
- Token 採最小權限（repo:read），並支援環境變數讀取。
- 提供 `--no-diff` 為預設，避免程式碼內容被摘要模型處理。
- 在 README 加入 threat model 與資料流圖（簡化版）。

## LLM 設定存取策略
- 預設讀取使用者目錄設定檔（例如：`~/.config/gitversion-generator/config.yaml`）。
- 若設定檔不存在或欄位不完整，進入互動式輸入（CLI/TUI）要求填寫必要欄位（POST URL、Model、API Key）。
- 輸入後詢問是否儲存；選擇儲存則寫入使用者目錄設定檔，供下次直接讀取。
- API Key 不寫入專案目錄與程式碼，並於文件中標示權限最小化與輪替建議。

## 里程碑（建議）
1. **MVP（可用）**：本機 Git 掃描 + 規則過濾 + Markdown 輸出  
2. **M2（可發布）**：LLM provider 抽象 + 本地模型支援 + 測試覆蓋  
3. **M3（開源成熟）**：CI/CD、跨平台 binary、文件與範例完善

## 先決假設
- 使用者願意在本機保有可讀取的 Git 歷史（必要時先 fetch/clone）。
- release notes 目標讀者為一般使用者，而非工程內部。
- 專案初期以 CLI 為主，不先做 GUI。
