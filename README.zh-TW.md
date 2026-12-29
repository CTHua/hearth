# hearth

[English](README.md) | 繁體中文

hearth 幫團隊建立並維護 Home Repo：一個 Git repo，放工程師和 AI coding agent 共用的規則、記憶、workflows，以及團隊負責的產品 repo 清單。每個人照自己的 SSH 或 HTTPS 設定 clone 產品，再自己選 Claude Code 或 Codex 要載入哪些 skill、MCP server 和 subagent。團隊清單透過 PR 修改；個人選擇不進 Git。

- **單一執行檔。** 用 Go 寫，不用另外裝 Node.js 或 Python。
- **團隊清單、個人選擇分開。** `hearth.toml` 跟程式碼一樣走 review；`hearth.local.toml` 被 git 忽略，個人設定不會混進共用 repo。
- **一份定義，兩種 agent。** 同一份 skill、MCP server、subagent 設定，同時產生給 Claude Code 和 Codex。
- **skill 釘在 commit。** 外部 skill 釘在指定的 commit，所有人跑同一個版本。
- **檔案裡沒有秘密。** MCP 設定只寫環境變數名稱，沒有欄位可以放值。
- **不蓋掉你手改的檔。** 產生的檔被手改過，`hearth sync` 不覆寫也不刪，除非加 `--force`。

![hearth 終端介面的 Mine 分頁：protocol、agent，以及每個 skill、MCP server、subagent 的開關](docs/images/tui-mine.png)

## 目錄

- [環境需求](#環境需求)
- [安裝](#安裝)
- [快速開始](#快速開始)
- [運作方式](#運作方式)
- [終端介面](#終端介面)
- [指令](#指令)
- [升級](#升級)
- [已知限制](#已知限制)
- [開發](#開發)
- [授權](#授權)

## 環境需求

- macOS 或 Linux，amd64 或 arm64。
- Git。
- 從原始碼安裝需要 Go 1.27.4 以上。
- 對產品 repo 有讀取權限；用 SSH 的話要先設好 SSH key。
- 選用：`claude` 或 `codex` CLI。選了的 agent 不在 `PATH` 上時，hearth 只會警告。

## 安裝

### 下載發布版

```sh
curl -fsSL https://raw.githubusercontent.com/CTHua/hearth/main/install.sh | sh
```

腳本會挑這台平台的壓縮檔（`darwin` 或 `linux`，`amd64` 或 `arm64`），連同 `SHA256SUMS` 從 Release 下載，驗過 SHA-256 後把 `hearth` 裝到 `~/.local/bin`。不用 sudo，也不改 shell 設定檔；安裝目錄不在 `PATH` 上時，會印出要加的那一行。checksum 不符時什麼都不裝，原本的 `hearth` 不動。

| 環境變數 | 預設值 | 用途 |
| --- | --- | --- |
| `HEARTH_VERSION` | 最新的 Release | 要裝的版本，`0.1.0` 或 `v0.1.0` 都可以 |
| `HEARTH_INSTALL_DIR` | `$HOME/.local/bin` | 安裝目錄，不存在時會建立 |
| `HEARTH_BASE_URL` | `https://github.com/CTHua/hearth/releases` | 下載來源的根，給鏡像和測試用 |

```sh
curl -fsSL https://raw.githubusercontent.com/CTHua/hearth/main/install.sh | HEARTH_VERSION=0.1.0 sh
```

每個 Release 的壓縮檔都有 build provenance attestation。腳本不驗它；要自己驗下載的壓縮檔，用 GitHub CLI：

```sh
gh attestation verify hearth_linux_amd64.tar.gz --repo CTHua/hearth
```

### 從原始碼

```sh
go install github.com/CTHua/hearth/cmd/hearth@latest
```

或從 checkout 建置：

```sh
go build -o bin/hearth ./cmd/hearth
```

沒有注入版本的 build，`hearth version` 印 `dev`。發布用的 build 這樣注入：

```sh
go build -ldflags "-X github.com/CTHua/hearth/internal/version.Version=0.1.0" -o bin/hearth ./cmd/hearth
```

## 快速開始

### 1. 建立 Home Repo（每個團隊做一次）

```sh
hearth init team-home             # 目錄要不存在或是空的；會跑 git init，不會 commit
cd team-home
hearth repo add git@git.example.com:acme/web-app.git --description "Customer-facing web app"
hearth repo add https://git.example.com/acme/api.git --name api-service --branch develop
hearth repo describe api-service "Orders API"
```

`repo add` 從 URL 取名稱和路徑（`products/<name>`）；沒給 `--branch` 時問遠端的預設分支。選填的 `description` 寫這個產品做什麼，agent 靠它判斷任務屬於哪個產品；之後用 `repo describe` 補上或修改，`doctor` 會提醒沒寫的 repo。做完照一般 repo 的方式 commit，推到你們的 Git host。

想把相關的產品放在同一個資料夾，加的時候帶 `--group`：`hearth repo add <url> --group case` 會把 repo 放在 `products/case/<name>`，`--group client/case` 可以再深一層。它是 `--path` 的捷徑，兩個不能同時給。組是從 `path` 算出來的，`hearth.toml` 不會多欄位；直接放在 `products/` 底下的 repo 不屬於任何組。

### 2. clone 產品（每位成員）

```sh
git clone <你的 Home Repo URL> team-home
cd team-home
hearth config protocol ssh        # 或 https；不設的話，第一次 clone 時實際連線偵測
hearth clone                      # clone 有選取、還沒 clone 的產品
hearth repo list
```

```text
NAME         PATH                  BRANCH   STATUS  DETAIL  DESCRIPTION
web-app      products/web-app      main     ok              Customer-facing web app
api-service  products/api-service  develop  ok              Orders API
```

每個產品是 `products/` 底下獨立的 Git repo，Home Repo 忽略這個目錄。

不必 clone 每個產品。`hearth.local.toml` 的 `repos` 列出你要的 repo；沒有這個 key 時，`hearth.toml` 裡的 repo 全部算選取。寫了這個 key 之後，團隊之後新增的 repo 預設不選，要自己加進去；`repos = []` 代表一個都不選。終端介面的 Mine 分頁可以逐一開關 repo。`hearth clone` 不帶名稱時只 clone 選取的 repo（`hearth clone <name>` 不管有沒有選取都會 clone 那個 repo），`hearth repo list` 對沒選取、也還沒 clone 的 repo 顯示 `not-selected`。取消選取不會刪掉已經 clone 的 checkout。

`hearth clone --group case` 會 clone `products/case/` 底下所有 repo，包含更深層的資料夾，不管有沒有選取；可以重複給，也可以和名稱混用。終端介面和桌面 app 會把同一個資料夾的 repo 排在一起，Mine 分頁可以一次開關整組。整組開關存的是當下組裡的 repo 名稱，團隊之後加進同一個資料夾的 repo 不會跟著被選取。

```toml
schema_version = 3
protocol = "ssh"
repos = ["web-app"]
```

### 3. 選 skill、MCP server 和 subagent

```sh
hearth config agents claude,codex
hearth skill enable pdf
hearth mcp enable docs
hearth subagent enable reviewer
hearth sync                       # clone 選取但還沒 clone 的 repo，安裝 skill，寫出 MCP 設定和 subagent 檔
hearth doctor                     # 檢查 git、兩個設定檔、每個 checkout 和每個選擇
```

不帶參數跑 `hearth`，可以在終端介面做同樣的事。

## 個人專案的 skill

先把同一個 skill 移出 `~/.claude/skills/`，專案開關才會生效。在 Home Repo 以外的 Git worktree 執行以下指令。

```sh
hearth skill add <url> --name demo --subdir skills/demo
hearth skill enable demo
hearth sync
```

清單、各專案開關與選填的 `[projects.pins]` 都在 `$HEARTH_HOME/config.toml`，預設為 `~/.hearth/config.toml`。啟用的 agent 會取得指向共用 checkout 的連結。在 Git repo 以外也能用 `skill list`、`skill update` 和 `skill remove` 管理清單。在專案執行 `skill disable demo` 再 `sync` 會移除連結。`sync --force` 和 `skill sync --force` 會重建被改過的 store checkout，連同裡面的未追蹤檔一起替換。

已註冊的專案（開過 skill 或設過 pin）另外會有一個內建的 `hearth` skill，每個啟用的 agent 各有一個連結。它告訴 agent 該跑哪個 `hearth` 指令，不要自己建 skill 連結或手改個人設定檔。所有專案共用一份 `$HEARTH_HOME/skills/_builtin/hearth/SKILL.md`，內容和這一版不同時 `sync` 會整份重寫。它不能單獨關掉：`agents` 是空的，或跑過 `hearth project remove`，連結才會移除。worktree 裡如果已經有你自己放的 `.claude/skills/hearth` 或 `.agents/skills/hearth`，`sync` 會回報 unmanaged path、不動它，加 `--force` 也一樣。exclude 區塊是整個 repo 的 worktree 共用的，照樣會列出這個路徑，所以它沒被 git 追蹤時不會出現在 `git status`；把它改名，兩件事都解決。

同一個 repo 的 worktree 共用開關和 Git exclude 檔。預設的 `sync` 只更新目前的 worktree。
關掉 skill 並在第一個 worktree 同步後，其他 worktree 的 Git status 會看見舊連結，直到在各自的 worktree 跑過 `sync`。

要讓目前專案使用其他版本，指定清單項目名稱（group 用整組的名稱）和完整的小寫 commit SHA。用 `unpin` 就會恢復使用清單指定的版本。

```sh
hearth skill pin demo <commit>
hearth sync
hearth skill unpin demo
hearth sync --all
```

`sync --all` 和 `skill sync --all` 會更新每個登記專案的所有 worktree。在 Home Repo 以外都能執行，包括 Git repo 以外的目錄。加上 `--force` 會重建被修改過的 store checkout。

| 指令 | 用途 |
| --- | --- |
| `hearth project list` | 列出登記路徑和各專案啟用的 skill 數。 |
| `hearth project remove [path]` | 移除指定專案的登記，預設是目前的 repo。清掉它在每個 worktree 管理的連結和共用的 exclude 標記區段。 |
| `hearth store list` | 列出每個已安裝版本的路徑、大小（bytes）和引用它的專案數。 |
| `hearth store prune --dry-run` | 預覽會刪除的版本和總大小。 |
| `hearth store prune` | 刪除這些版本，並清理變空的上層目錄。 |

`project` 和 `store` 指令可以在任何目錄執行。大小以檔案內容的 bytes 計算，包含 Git metadata。
Prune 會保留清單及專案的 pin，也會保留登記專案中任何 worktree 仍連到的版本。
被移除的 checkout 裡，未追蹤檔、ignored 檔及追蹤檔的修改都會一起刪除。有追蹤檔被修改的版本會在刪除前標出 `modified`。

## 運作方式

hearth 讀 Home Repo 根目錄的兩個檔案。它從目前目錄往上找 `hearth.toml` 決定根目錄，所以在 `products/<name>/` 裡也能跑；要從別處開始用 `-C <dir>`。

同一時間只有一個 hearth 程序能寫入同一個 Home Repo 或個人的 `$HEARTH_HOME`。另一個程序嘗試寫入時會立即收到 `error [locked]`，exit code 為 `2`。

| 檔案 | 內容 | 誰改 | 進 Git |
| --- | --- | --- | --- |
| `hearth.toml` | 產品 repo、外部 skill、MCP server | 團隊，走 PR | 是 |
| `hearth.local.toml` | protocol、agent、選取的 repo、選用的 skill、MCP server、subagent | 每個人自己 | 否 |

團隊自己寫的 skill 放 `skills/<name>/`，subagent 放 `subagents/<name>.md`，都進版控。`hearth sync` 先 clone 選取但還沒有 checkout 的 repo，印的行和 `hearth clone` 相同；已經 clone 的 repo 不碰。某個 repo clone 失敗不會擋住後面的步驟，但 exit code 會是 `1`。接著把選用的項目轉成各 agent 讀的檔案：

| 項目 | Claude Code | Codex |
| --- | --- | --- |
| Skills | `.claude/skills/` | `.agents/skills/` |
| MCP servers | `.mcp.json` | `.codex/config.toml` |
| Subagents | `.claude/agents/<name>.md` | `.codex/agents/<name>.toml` |

這些檔案都被 git 忽略。hearth 把寫出的 MCP 和 subagent 檔的 SHA-256 記在 `.hearth/state.json`，用來判斷有沒有被手改；路徑上有 symlink 時，加 `--force` 也不寫。hearth 只寫 Home Repo 裡面，不碰 `~/.claude`、`~/.codex`。

agent 請從 Home Repo 根目錄啟動。Claude Code 從 `products/<name>/` 啟動時讀得到根目錄的 `CLAUDE.md`，但讀不到 `.claude/skills/` 的 skill。

## 終端介面

在 Home Repo 裡、在終端機跑 `hearth` 會開介面；`hearth ui` 一定會開。終端機至少要 80×24。

![Repos 分頁：每個產品的分支和 checkout 狀態，上次 commit 之後新增的 repo 標 +](docs/images/tui-repos.png)

- **Mine** 改 `hearth.local.toml`：protocol、agent，以及每個 repo、skill、MCP server、subagent 的開關。`s` 跑 `hearth sync`，也會 clone 選取的 repo。改過 agent、repo、skill、MCP server 或 subagent 的選擇、之後還沒 sync 過就按 `q`，介面關掉後會在終端機跑一次 `hearth sync`，輸出和 exit code 都跟直接跑相同；用 `ctrl+c` 離開不會 sync，只改 protocol 也不算。
- **Repos** 對沒選取、也還沒 clone 的 repo 顯示 `not-selected`；`c` clone 選取的 repo。
- **Repos、Skills、MCP** 改 `hearth.toml`。`a` 新增，`d` 按兩次移除。頁首列出跟 `HEAD` 比的改動數，有改動的列標 `+`（新增）或 `~`（內容不同）。
- `?` 列出所有按鍵。`y` 用 OSC 52 複製選到那列的 URL。`m` 關掉滑鼠，讓你能拖曳選字。

新增 MCP server 的表單只收 command、URL 和環境變數名稱；bearer token 和 header 變數用 `hearth mcp add` 設。

### 個人專案的介面

在個人專案（Home Repo 以外的 Git worktree）裡，在終端機不帶參數跑 `hearth`，或跑 `hearth ui`，會開一個只有一個畫面的介面，改的是 `$HEARTH_HOME/config.toml`。清單裡每個 skill 一列，有開關、群組、commit（`(project pin)` 表示用 `[projects.pins]` 覆寫的版本），以及在目前 worktree 的狀態。標題列出專案、目前的 worktree（linked worktree 才列）、agent 和已開的數量。已註冊的專案，清單最後一列是內建的 `hearth` skill，標成 `[■]`，不能切換。清單是空的時候，畫面會提示用 `hearth skill add <url>` 加 skill。

- `space` 開或關這個專案的 skill，馬上存檔，效果和 `hearth skill enable`、`disable` 相同；在群組的標題列按會切整組。無效且沒開的 skill 不能開。
- `s` 同步目前的 worktree，效果和 `hearth sync` 相同（不帶 `--force`）。失敗時每個 skill 的原因留在那一列，直到下一次同步，或切換開關而重新讀取狀態。
- 切過開關、之後還沒成功同步就按 `q`，介面關掉後會在終端機跑一次 `hearth sync`，輸出和 exit code 都跟直接跑相同。`ctrl+c` 會取消執行中的同步並留在畫面；沒有東西在跑時，`ctrl+c` 直接離開，不會同步。
- `?` 列出按鍵，`y` 複製選到那列的訊息或名稱，`m` 關掉滑鼠，點一列會把游標移過去。

## 指令

| 類別 | 指令 |
| --- | --- |
| Repo | `repo add`、`repo remove`、`repo describe`、`repo list`、`repo fix-remote`、`clone` |
| Skill | `skill add`、`skill update`、`skill remove`、`skill enable`、`skill disable`、`skill sync`、`skill list` |
| MCP server | `mcp add`、`mcp remove`、`mcp enable`、`mcp disable`、`mcp sync`、`mcp list` |
| Subagent | `subagent enable`、`subagent disable`、`subagent sync`、`subagent list` |
| VS Code | `code workspace` |
| 個人設定 | `config protocol`、`config agents` |
| 整個 repo | `init`、`sync`、`doctor`、`upgrade`、`ui`、`version` |

`hearth help` 列出每個指令和旗標。幾個例子：

```sh
hearth skill add https://git.example.com/acme/skills.git --subdir pdf   # 釘在遠端 HEAD
hearth skill add https://git.example.com/acme/toolkit.git               # 列出 repo 裡的 skill，多個就建成一個群組
hearth skill enable toolkit                                             # 給群組名就開整組
hearth code workspace                                                   # 根據 hearth.toml 的 repo 建立 hearth.code-workspace
hearth mcp add docs --env-var DOCS_TOKEN -- npx -y @acme/docs-mcp       # stdio server
hearth mcp add tracker --url https://mcp.example.com/mcp --bearer-token-env TRACKER_TOKEN
hearth repo fix-remote            # origin 只差協定時，改成預期的 URL
```

`hearth repo remove` 只改 `hearth.toml`，checkout 留著。

一個 repo 有多個 skill 時加成一個群組：`hearth.toml` 只有一筆 `[[skills]]`，用 `subdirs` 取代 `subdir`，整組共用一個 commit，`vendor/skills/<群組名>` 只有一份 checkout。`skill add` 沒給 `--subdir` 時，會在系統暫存目錄 clone 一份（不 checkout）、列出所有 `SKILL.md`，用完就刪；repo 有 `.claude-plugin/plugin.json` 時，成員照它的 `skills` 路徑挑，群組名用它的 `name`。每個 skill 的名字是目錄的最後一段，所以 `skill enable grilling` 開一個、`skill enable <群組名>` 開整組。`skill remove <成員>` 只把那個 skill 拿出群組（多個群組有同名成員時寫 `skill remove <群組名>/<成員>`），`skill update <群組名>` 換整組的 pin。`skill list` 多一欄 `GROUP`。

exit code：`0` 成功；`1` 有 repo、skill 或產生的檔案失敗；`2` 設定、用法、環境或版本錯誤；`130` 中斷。錯誤格式是 `error [<類別>] <說明>`。

`hearth init` 產生的 Home Repo 有自己的 README，寫了完整的檔案格式、規則和錯誤類別，來源在 [`template/home/README.md`](template/home/README.md)。

### 預覽同步結果

跑 `hearth sync --check` 可以預覽變更，不寫檔、不拿目錄鎖，也不連網。例如，在 Home Repo 手改 Claude 的 MCP 設定檔後再停用一個 server，sync 仍會更新 Codex 的設定檔。

```text
$ hearth sync --check
update           .codex/config.toml
hand-edited      .mcp.json
```

在個人專案裡，`--check` 只預覽目前的 worktree，不能和 `--all` 一起用。連結的路徑從 worktree 根目錄算起。store checkout 和共用的 Git exclude 檔會列出絕對路徑，方便找到 worktree 以外的檔案。

```text
$ hearth sync --check
create           .agents/skills/demo
create           .claude/skills/demo
clone            /home/alex/.hearth/skills/git.example.invalid/acme/skills@1111111111111111111111111111111111111111
update           /home/alex/work/app/.git/info/exclude
```

如果 store checkout 裡有已追蹤的檔案被修改、HEAD 不在指定的 commit，或 HEAD 仍指向分支，預覽會列出 `conflict` 並附註 `modified`。加上 `--check --force`，就能看到哪些 checkout 會被整個替換（`overwrite`）。如果只多了未追蹤的檔案，即使加上 `--force` 也算 `unchanged`。

| 狀態 | sync 會怎麼做 |
| --- | --- |
| `clone` | 嘗試 clone 選取的 repo 或外部 skill。 |
| `create`、`update`、`delete` | 建立、更新或刪除檔案或連結。外部 skill 的 `update` 表示會嘗試把 checkout 換到新 pin。 |
| `hand-edited` | 檔案被手改過，或原本就不是 sync 寫的。sync 會跳過並報錯。 |
| `overwrite` | 加上 `--check --force` 時，預覽會覆寫的手改檔。要強制刪除的檔案會列成 `delete`，附註 `hand-edited`。 |
| `symlink-blocked` | 路徑上有 symlink，即使加了 `--force` 也拒絕寫入。 |
| `conflict` | 路徑類型不符、連結不歸 hearth 管理，或替換 checkout 可能遺失本機變更。sync 會保留原狀。 |
| `invalid` | 選取的 skill 或 subagent 來源無效，sync 會報錯。 |
| `unchanged` | 不需變更。加上 `--check --verbose` 才會列出。 |

全部都已同步時 exit code 是 `0`，有任何變更或上述問題是 `1`，設定、用法或環境錯誤是 `2`。沒有要列的項目時會印出 `already up to date`。

離線預覽無法保證 clone 或換 pin 一定成功，可能遇到權限問題，或遠端沒有目前的 commit。預覽會假設新 pin、還沒 clone 或即將替換的 checkout 都包含每個選取的 `SKILL.md`。如果缺檔，實際 sync 會回報該 skill 無效，跳過原本預計建立的連結。

## 升級

裝了新版 hearth 之後，在每個 Home Repo 跑：

```sh
hearth upgrade --check            # 列出會改的地方；有要改的就 exit 1
hearth upgrade
```

`upgrade` 只重寫 `AGENTS.md`、`.gitignore` 裡 `hearth:begin` 和 `hearth:end` 標記之間的內容，並把每個設定檔升到它目前的 `schema_version`。標記外的內容逐 byte 不變。標記缺少、重複或順序錯時 exit 2，什麼都不寫。

hearth 0.2.0 只讀 `schema_version = 2`（加了 skill 群組）。它的 `upgrade` 只在原地改兩個值：兩個設定檔的 `schema_version` 從 1 改成 2，`hearth.toml` 的 `min_hearth_version` 低於 `0.2.0` 時改成 `0.2.0`；註解、空行和 key 的順序都保留。升級後的 `hearth.toml` 走 PR 合併；還在用 0.1.0 的同事要先裝 0.2.0，每個人也要各跑一次 `hearth upgrade` 升自己的 `hearth.local.toml`。

這個版本讀 `schema_version = 2` 的 `hearth.toml`（跟 0.2.0 相同）和 `schema_version = 3` 的 `hearth.local.toml`（加了 `repos`）。它的 `upgrade` 只把個人檔的 `schema_version` 從 2 改成 3（從 1 開始的會一路升到 3）；`hearth.toml` 和它的 `min_hearth_version` 不動，還在用 0.2.0 的同事照樣讀得了團隊檔。沒有 `repos` key 等於全選，所以升級後第一次 `hearth sync` 會把所有還沒 clone 的 repo 都 clone 下來，團隊 repo 多的話會花不少時間。不想這樣的話，sync 之前先在 Mine 分頁取消選取，或在 `hearth.local.toml` 寫 `repos = []`（或你要的清單）。`AGENTS.md` 標記區段裡 `hearth clone` 那一行也改了，跑 `upgrade` 之前 `doctor` 會警告那段跟範本不同。

用 hearth 0.2.0 或更早的版本建的 Home Repo，檔案是繁體中文。`upgrade` 只會把 `AGENTS.md` 的標記區段換成英文，其他檔案不變；想要一致就自己翻。

## 已知限制

- Codex 的 subagent 還沒實測生效。`.codex/agents/<name>.toml` 照 Codex 官方文件產生，但 2026-11-18 用 Codex 0.162.1 試時，指名的角色沒有套用定義。
- Codex 只在 trusted project 讀專案的 `.codex/config.toml`；Claude Code 會要求你核准 `.mcp.json` 裡的 server。
- repo URL 只收 `git@<host>:<path>`、`ssh://git@<host>/<path>`、`https://<host>/<path>` 三種寫法。

## 開發

```sh
gofmt -l .
go vet ./...
go test ./...
```

測試不連網路：遠端是暫存的 bare repo，URL 用 git 的 `insteadOf` 導到本機。套件結構和修改規則見 [`AGENTS.md`](AGENTS.md)。

## 授權

MIT，見 [`LICENSE`](LICENSE)。
