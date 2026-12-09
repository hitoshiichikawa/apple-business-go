# Design Document

Issue: [#68](https://github.com/hitoshiichikawa/apple-business-go/issues/68) / Requirements: [requirements.md](./requirements.md)

## Overview

Apple Business API 2.9 のデバイス管理コマンドを、`devices` パッケージの新規ファイル
`devices/mdmcommands.go` に追加する。公開するのは、実行（`ExecuteMdmCommand`）・状態の取得
（`GetMdmCommandExecution`）・全端末の応答までの待機（`PollMdmCommandExecution`）の 3 メソッドと、
その入出力の型・定数である。既存の `Assign` → `PollActivity`（`devices/activities.go`）と同じく、
「書き込みで ID を受け取り、その ID をポーリングする」形にそろえる。

コマンドには取り消せないもの（端末の消去など）がある。安全策として、DocC の制約を送信前に検証し、
実行の POST を 5xx やネットワークエラーで再送しない（コアの既存方針）。あわせて doc コメントで警告し、
`examples/` の実行可能なプログラムからはコマンドを送らない。livetest で送るのは、ユーザーが許可した
可逆なコマンド（紛失モードの有効化・音・解除）だけで、別の環境変数で明示的に有効にしたときに限る。

並行して #66（mdmDevices の読み取り）が `devices/types.go` などを変更している。衝突を避けるため、
型は新規ファイルに置き、文書の更新は #66 のマージ後に行う。

## Goals / Non-Goals

- **Goals**
  - 2 つのエンドポイントを型付きで呼べる（実行・取得）
  - 全端末の応答までの待機を、DocC に根拠のある終了条件で提供する
  - 破壊的なコマンドの誤送信を防ぐ手当て（送信前の検証・再送しない・警告・examples と livetest の範囲の限定）
  - DocC で確定しなかった点を ❓ と明示し、livetest で確かめる手段を用意する
- **Non-Goals**
  - コマンドごとの専用メソッド（`EraseDevices` など）。入口を 1 つにし、呼び出し側が種別の定数を明示的に書く形にする
  - 実行の一覧取得、シリアル以外での対象の指定（API に無い）
  - `fields[mdmCommandExecutions]` による応答属性の絞り込み
  - コマンド種別とパラメータの組み合わせの検証（DocC に明記された `ENABLE_LOST_MODE` の条件を除く）
  - パスワード系パラメータの `String()` / `LogValue()` による伏せ字化（SDK に前例が無い。Security Considerations 参照）

## DocC で確定した仕様（📄、2026-12-09 取得）

取得元は `https://developer.apple.com/tutorials/data/documentation/applebusinessapi/<name>.json`。
すべてのページの `introducedAt` は `2.9`。changelog は 2.9（2026/12/08）の項に 2 エンドポイントを載せている。

| 項目 | DocC の記述 | 出典 |
|---|---|---|
| 実行 | `POST /v1/mdmCommandExecutions`、本文は `MdmCommandExecutionCreateRequest`、成功は `201 Created`（`MdmCommandExecutionResponse`） | `create-a-mdmcommandexecution` |
| 実行のエラー | 400 / 401 / 403 / 409（Request entity error(s)）/ 422（Unprocessable request entity error(s)）/ 429 | 同上 |
| 必須属性 | Note: "The `targets`, `commandType`, and `channel` attributes are required." | 同上 |
| 紛失モード中 | Important: "While a device is in Lost Mode, it rejects other device management commands with error 12078 until Lost Mode is disabled." | 同上 |
| 実行の応答例 | `attributes` は `commandType` / `channel` / `devicesAccepted` / `devicesRejected` | 同上（Example） |
| 取得 | `GET /v1/mdmCommandExecutions/{id}`、成功は 200、エラーは 400 / 401 / 403 / 404 / 429 | `get-mdmcommandexecution-information` |
| 取得の用途 | "Use this endpoint to poll the status of a previously submitted command execution." | 同上 |
| `fields[mdmCommandExecutions]` | `commandType` `channel` `devicesAccepted` `devicesRejected` `error` `createdDateTime` `statusSummary` `perDeviceStatus`（`commandParam` は無い） | 同上 |
| 本文の `data` | `type`（必須、`mdmCommandExecutions`）、`attributes`（必須） | `mdmcommandexecutioncreaterequest/data-data.dictionary` |
| 本文の `attributes` | `channel`(string, 必須)、`commandType`(`MdmCommandType`, 必須)、`targets`(`[MdmCommandTarget]`, 必須)、`commandParam`(`MdmCommandParams`) | `.../attributes-data.dictionary` |
| `MdmCommandTarget` | `serialNumber`(string, 必須)。"There is a max limit of 100 serial numbers." | `mdmcommandtarget` |
| `MdmCommandExecution.Attributes` | `channel` `commandType` `createdDateTime`(date-time) `devicesAccepted`(integer) `devicesRejected`(integer) `error`(string) `perDeviceStatus`(`[MdmPerDeviceStatus]`) `statusSummary`(`MdmCommandStatusSummary`)。いずれも必須の印なし、説明なし | `mdmcommandexecution/attributes-data.dictionary` |
| `MdmCommandStatusSummary` | すべて必須の integer。`total`: "The total number of devices targeted by the command." `pending`: "The number of devices that have not yet responded." `acknowledged`: "...successfully acknowledged the command." `error`: "...reported an error." | `mdmcommandstatussummary` |
| `MdmPerDeviceStatus` | `serialNumber`(必須) `status`(string, 必須、値の一覧なし) `errorChain`(`[MdmErrorChainItem]`, "if the command failed") `respondedAtDateTime`(date-time) | `mdmperdevicestatus` |
| `MdmErrorChainItem` | `localizedDescription`(string) `errorCode`(integer) `errorDomain`(string)。すべて必須 | `mdmerrorchainitem` |
| 取得の応答例 | `status` は `"Acknowledged"` / `"Error"`。`errorChain` の例は `errorCode: 12064`, `errorDomain: "MCMDMErrorDomain"` | `get-mdmcommandexecution-information`（Example） |

コマンド種別とパラメータ（📄 `mdmcommandtype` の Discussion と `mdmcommandparams` の各プロパティ説明）:

| `commandType` | 使う `commandParam` | 対象・前提（DocC） |
|---|---|---|
| `DEVICE_LOCK` | `message` / `phoneNumber` | Mac または Apple Vision Pro をロック。BYOD 不可、ロック保留中・ロック済みは不可 |
| `ERASE_DEVICE` | `preserveDataPlan` / `disallowProximitySetup` | 全コンテンツと設定を消去。BYOD 不可、消去保留中は不可 |
| `CLEAR_PASSCODE` | なし | 監視下の iPhone / iPad のパスコードを外す。パスコードとエスクロー済みアンロックトークンが必要、紛失モード中は不可。BYOD 不可 |
| `SET_RECOVERY_LOCK` | `newPassword` / `currentPassword`（設定済みの場合） | Apple シリコンの Mac のリカバリロックのパスワードを設定・変更 |
| `ROTATE_FILE_VAULT_KEY` | `keyType` | Mac の FileVault 復旧キーをローテーション |
| `SET_FIRMWARE_PASSWORD` | `newPassword` / `currentPassword` / `password` | Intel の Mac のファームウェアパスワードを設定・変更 |
| `ENABLE_LOST_MODE` | `message` / `phoneNumber`（どちらか必須）、`footnote` | 監視下の iPhone / iPad を紛失モードにする。BYOD 不可 |
| `DISABLE_LOST_MODE` | なし | iPhone / iPad の紛失モードを解除。BYOD 不可 |
| `PLAY_LOST_MODE_SOUND` | なし | 紛失モード中の iPhone / iPad で音を鳴らす。BYOD 不可 |

## Architecture Pattern & Boundary Map

既存の `Service` メソッド ＋ コアの汎用ヘルパ（`applebusiness.Create` / `applebusiness.Get`）の組み合わせ。
新しい抽象は作らない。

```mermaid
sequenceDiagram
    participant App as 呼び出し側
    participant Svc as devices.Service
    participant Core as applebusiness (Create / Get / Do)
    participant API as Apple Business API
    participant Dev as 端末

    App->>Svc: ExecuteMdmCommand(ctx, in)
    Svc->>Svc: validateMdmCommandInput（違反なら送信せず ErrInvalidMdmCommand）
    Svc->>Core: Create(POST /v1/mdmCommandExecutions)
    Core->>API: POST（429 のみ再送。5xx / ネットワークエラーは再送しない）
    API-->>Core: 201 id, devicesAccepted, devicesRejected
    API--)Dev: MDM コマンド（APNs → チェックイン）
    Core-->>App: *MdmCommandExecution
    App->>Svc: PollMdmCommandExecution(ctx, id, interval)
    loop 終了条件を満たすまで（ctx が期限の上限）
        Svc->>Core: Get(GET /v1/mdmCommandExecutions/{id})
        Core->>API: GET（429 / 5xx は再送）
        API-->>Svc: statusSummary, perDeviceStatus, error
    end
    Svc-->>App: 最終の *MdmCommandExecution（ctx 切れなら最後の状態 + ctx.Err()）
```

境界:

| コンポーネント | 責務 | 変更してよい範囲 |
|---|---|---|
| MdmCommands API | 公開型・定数・3 メソッド・送信前の検証 | `devices/mdmcommands.go` |
| MdmCommands Tests | httptest による単体テスト | `devices/mdmcommands_test.go` |
| MdmCommands Example | godoc の Example（実行されない） | `devices/mdmcommands_example_test.go` |
| MdmCommands Livetest | 実テナントでの確認（環境変数で有効化） | `livetest/mdmcommands_live_test.go` |
| Docs | API リファレンス・データ型・README・CHANGELOG・ROADMAP・livetest の README | `docs/apple-business-api-*.md` `README.md` `CHANGELOG.md` `ROADMAP.md` `livetest/README.md` |

## Technology Stack

| レイヤ | 選定 | 備考 |
|---|---|---|
| 言語 | Go 1.23（`go.mod`） | `new(true)` は使えないため、`*bool` の生成は呼び出し側が行う |
| HTTP / 認証 / 再送 | 既存の `applebusiness` コア | POST は 429 のみ再送（`(*Client).Do`、spec 11） |
| テスト | 標準 `testing` + `net/http/httptest` + `internal/testutil` | 新規依存なし |
| 実機確認 | `livetest`（build タグ `livetest`） | 既存の `mustClient` を使う |

## File Structure Plan

```
devices/
├── mdmcommands.go               # 新規: 定数・型・ErrInvalidMdmCommand・検証・Execute / Get / Poll
├── mdmcommands_test.go          # 新規: 単体テスト（httptest + internal/testutil）
└── mdmcommands_example_test.go  # 新規: ExampleService_ExecuteMdmCommand（// Output: なし）
livetest/
├── mdmcommands_live_test.go     # 新規: 404 の確認、環境変数で有効にするコマンド送信、送信可能な種別の許可リスト
└── README.md                    # 変更（#66 のマージ後）: 有効化方法・送るコマンド・復旧手順
docs/
├── apple-business-api-reference.md  # 変更（#66 のマージ後）: §3.7 デバイス管理コマンド
└── apple-business-api-datatypes.md  # 変更（#66 のマージ後）: MdmCommand* 型と列挙
README.md / CHANGELOG.md / ROADMAP.md  # 変更（#66 のマージ後）
```

変更しないファイル（NFR 2.1）: `devices/types.go` / `devices/filter.go` / `livetest/live_test.go`。
404 の確認は既存の `TestGet_BogusID_IsNotFound` に足さず、新規ファイルに独立したテストとして置く。

## Requirements Traceability

| Req | 設計要素 | 検証 |
|---|---|---|
| 1.1 | `ExecuteMdmCommand` → `mdmCommandExecutionCreate` 本文 → `applebusiness.Create` | 単体: 本文の JSON 一致 |
| 1.2, 1.3 | `ExecuteMdmCommandInput.Channel`、空なら `MdmCommandChannelDevice` | 単体 |
| 1.4 | `Params *MdmCommandParams` と `commandParam,omitempty` | 単体: キーの有無 |
| 1.5 | `PreserveDataPlan` / `DisallowProximitySetup` を `*bool` | 単体 |
| 1.6 | `MdmCommandExecutionAttributes`（201 の DocC 例をデコード） | 単体 |
| 1.7 | コアの `*applebusiness.APIError` をそのまま返す | 単体: 422 |
| 1.8 | `MdmCommand*` 定数 9 個 | 単体: 値の表 |
| 1.9 | `CommandType` は string。未知の値も検証を通す | 単体 |
| 2.1, 2.2, 2.3, 2.4, 2.5, 2.6 | `validateMdmCommandInput` | 単体: 表駆動 + サーバの受信回数 0 |
| 2.7 | `ErrInvalidMdmCommand` を `%w` で包む | 単体: `errors.Is` |
| 2.8 | エラーメッセージは理由と添字だけ | 単体: パスワードの値を含まない |
| 3.1 | `GetMdmCommandExecution`、`url.PathEscape(id)` | 単体 |
| 3.2, 3.3, 3.4 | `MdmCommandStatusSummary` / `MdmPerDeviceStatus` / `MdmErrorChainItem` | 単体: 取得の DocC 例 |
| 3.5 | `StatusSummary *MdmCommandStatusSummary` | 単体: キー無し → nil |
| 3.6 | コアの `IsNotFound` | 単体 / livetest 6.1 |
| 3.7 | `encoding/json` の既定（未知キーは無視） | 単体 |
| 3.8 | `MdmCommandDeviceStatusAcknowledged` / `...Error` | 単体 |
| 4.1, 4.2, 4.3, 4.4, 4.5, 4.6, 4.7 | `PollMdmCommandExecution` と `mdmCommandExecutionDone` | 単体 |
| 5.1, 5.2 | コアの POST 再送方針（変更なし） | 単体: 5xx で 1 回、429 で 2 回 |
| 5.3, 5.4, 5.5, 5.6 | doc コメント | Reviewer の確認 |
| 5.7 | `examples/` を変更しない | Reviewer の確認（`grep ExecuteMdmCommand examples/` が空） |
| 5.8 | Example に `// Output:` を書かない | Reviewer の確認 |
| 6.1, 6.2, 6.3, 6.4, 6.5, 6.6, 6.7, 6.8 | `livetest/mdmcommands_live_test.go` | livetest |
| 7.1, 7.2, 7.3, 7.4 | Docs | Reviewer の確認 |
| NFR 1.1, NFR 1.2, NFR 1.3, NFR 2.1 | 追加のみ・標準ライブラリのみ・英語の doc・対象ファイルの限定 | `go build` / Reviewer |

## Components and Interfaces

### MdmCommands API（`devices/mdmcommands.go`）

```go
// ErrInvalidMdmCommand reports an ExecuteMdmCommandInput that violates a
// constraint documented by Apple. No request is sent when it is returned.
var ErrInvalidMdmCommand = errors.New("devices: invalid MDM command")

// MaxMdmCommandTargets is the maximum number of serial numbers per command
// execution (Apple documents "a max limit of 100 serial numbers").
const MaxMdmCommandTargets = 100

// Device management command types (MdmCommandType, API 2.9+).
// 各定数の doc コメントに、DocC の対象・前提と端末への影響を書く（Req 5.4 / 5.5）。
const (
	MdmCommandDeviceLock          = "DEVICE_LOCK"
	MdmCommandEraseDevice         = "ERASE_DEVICE" // Irreversible: erases all content and settings.
	MdmCommandClearPasscode       = "CLEAR_PASSCODE"
	MdmCommandSetRecoveryLock     = "SET_RECOVERY_LOCK"
	MdmCommandRotateFileVaultKey  = "ROTATE_FILE_VAULT_KEY"
	MdmCommandSetFirmwarePassword = "SET_FIRMWARE_PASSWORD"
	MdmCommandEnableLostMode      = "ENABLE_LOST_MODE"
	MdmCommandDisableLostMode     = "DISABLE_LOST_MODE"
	MdmCommandPlayLostModeSound   = "PLAY_LOST_MODE_SOUND"
)

// MdmCommandChannelDevice is the device channel. It is the only channel value
// shown in Apple's documentation, and ExecuteMdmCommand sends it when
// ExecuteMdmCommandInput.Channel is empty.
const MdmCommandChannelDevice = "DEVICE"

// Per-device command status values that appear in Apple's documentation
// examples (MdmPerDeviceStatus.Status). Apple does not list the possible
// values, so others may appear.
const (
	MdmCommandDeviceStatusAcknowledged = "Acknowledged"
	MdmCommandDeviceStatusError        = "Error"
)

// ExecuteMdmCommandInput is the input of ExecuteMdmCommand.
type ExecuteMdmCommandInput struct {
	CommandType   string            // required: one of the MdmCommand* constants
	Channel       string            // optional: defaults to MdmCommandChannelDevice
	SerialNumbers []string          // required: 1 to MaxMdmCommandTargets serial numbers
	Params        *MdmCommandParams // optional: command-specific parameters
}

// MdmCommandParams holds command-specific parameters (MdmCommandParams).
// Which fields apply depends on the command type.
type MdmCommandParams struct {
	Message                string `json:"message,omitempty"`     // DEVICE_LOCK, ENABLE_LOST_MODE
	PhoneNumber            string `json:"phoneNumber,omitempty"` // DEVICE_LOCK, ENABLE_LOST_MODE
	Footnote               string `json:"footnote,omitempty"`    // ENABLE_LOST_MODE
	NewPassword            string `json:"newPassword,omitempty"`     // SET_RECOVERY_LOCK, SET_FIRMWARE_PASSWORD
	CurrentPassword        string `json:"currentPassword,omitempty"` // SET_RECOVERY_LOCK, SET_FIRMWARE_PASSWORD
	Password               string `json:"password,omitempty"`        // SET_FIRMWARE_PASSWORD
	PreserveDataPlan       *bool  `json:"preserveDataPlan,omitempty"`       // ERASE_DEVICE
	DisallowProximitySetup *bool  `json:"disallowProximitySetup,omitempty"` // ERASE_DEVICE
	KeyType                string `json:"keyType,omitempty"` // ROTATE_FILE_VAULT_KEY
}

// MdmCommandExecution is a device management command execution
// (resource type "mdmCommandExecutions").
type MdmCommandExecution = applebusiness.ResourceObject[MdmCommandExecutionAttributes]

func (s *Service) ExecuteMdmCommand(ctx context.Context, in ExecuteMdmCommandInput) (*MdmCommandExecution, error)
func (s *Service) GetMdmCommandExecution(ctx context.Context, id string) (*MdmCommandExecution, error)
func (s *Service) PollMdmCommandExecution(ctx context.Context, id string, interval time.Duration) (*MdmCommandExecution, error)
```

命名は既存にそろえる: 入力型は `CreateMdmServerInput` / `webhooks.CreateInput` にならい
`ExecuteMdmCommandInput`、待機は `PollActivity` にならい `Poll...`、定数は `Activity*` のような
「接頭辞 + 値」の untyped string。応答の型名は DocC の名前（`MdmCommandStatusSummary` など）に合わせる。

対象を `[]string`（シリアル）で受け取り、`MdmCommandTarget` 型は公開しない。DocC の `targets` は
`serialNumber` しか持たないので、利用者に包ませる必要が無い。

#### 本文の組み立て（Req 1.1–1.5）

```go
type mdmCommandExecutionCreate struct {
	Data struct {
		Type       string `json:"type"` // "mdmCommandExecutions"
		Attributes struct {
			CommandType  string             `json:"commandType"`
			Channel      string             `json:"channel"`
			Targets      []mdmCommandTarget `json:"targets"`
			CommandParam *MdmCommandParams  `json:"commandParam,omitempty"`
		} `json:"attributes"`
	} `json:"data"`
}

type mdmCommandTarget struct {
	SerialNumber string `json:"serialNumber"`
}
```

- `Channel` が空なら `MdmCommandChannelDevice` を入れる（Req 1.2）。空でなければそのまま（Req 1.3）。
- `Params` が nil なら `commandParam` は出ない（Req 1.4）。
- 送信は `applebusiness.Create[MdmCommandExecutionAttributes](ctx, s.c, "/v1/mdmCommandExecutions", body)`。
  コアは 201 の `SingleResponse` をデコードする。

#### 送信前の検証（Req 2）

`validateMdmCommandInput(in ExecuteMdmCommandInput) error` を `ExecuteMdmCommand` の先頭で呼ぶ。
違反は `fmt.Errorf("%w: <理由>", ErrInvalidMdmCommand)` で返し、HTTP は送らない。

| 条件 | 理由の文言（例） | Req |
|---|---|---|
| `CommandType == ""` | `commandType is required` | 2.1 |
| `len(SerialNumbers) == 0` | `at least one serial number is required` | 2.2 |
| `len(SerialNumbers) > MaxMdmCommandTargets` | `101 serial numbers exceed the limit of 100` | 2.3 |
| `SerialNumbers[i] == ""` | `serial number at index 3 is empty` | 2.4 |
| `CommandType == MdmCommandEnableLostMode` かつ（`Params == nil` または `Message == "" && PhoneNumber == ""`） | `ENABLE_LOST_MODE requires message or phoneNumber` | 2.5 |

- 文言には件数・添字・フィールド名だけを入れ、パラメータの値は入れない（Req 2.8）。
- コマンド種別が定数に無くてもエラーにしない（Req 1.9。API の追加に SDK の更新なしで追従するため）。
- シリアルの重複・前後の空白、種別とパラメータの組み合わせは検証しない（DocC に記述が無い。API の 4xx に任せる）。

#### 状態の取得（Req 3）

`applebusiness.Get[MdmCommandExecutionAttributes](ctx, s.c, "/v1/mdmCommandExecutions/"+url.PathEscape(id))`。
`GetActivity` と同じ形。`fields` は送らない（全属性が返る）。

#### 待機（Req 4）

```go
// mdmCommandPollDefaultInterval はテストで差し替えるため var にする（spec 14 の maxResponseBytes と同じ扱い）。
var mdmCommandPollDefaultInterval = 10 * time.Second

// mdmCommandExecutionDone は待機を終えてよいかを返す。
func mdmCommandExecutionDone(a MdmCommandExecutionAttributes) bool {
	if a.Error != "" { // ❓ 実行全体の失敗とみなす（下の「確定しなかった点」2）
		return true
	}
	return a.StatusSummary != nil && a.StatusSummary.Pending == 0
}
```

処理の流れ（`PollActivity` と同じく、最初の取得は待たずに行う）:

1. `interval <= 0` なら `mdmCommandPollDefaultInterval`（Req 4.7）。
2. 取得する。エラーなら、`ctx.Err() != nil` のときは `(last, ctx.Err())`（Req 4.5）、それ以外は `(last, err)`（Req 4.6）。
   `last` は最後に取得できた実行状態で、1 回も取得できていなければ nil。
3. `mdmCommandExecutionDone` なら `(exec, nil)`（Req 4.2 / 4.4）。
4. `select` で `ctx.Done()` なら `(last, ctx.Err())`、ticker なら 2 へ（Req 4.3 / 4.5）。

**終了条件の根拠（📄）**:

- 実行リソースには、`OrgDeviceActivity` の `status`（`IN_PROGRESS` → `COMPLETED` など）に当たる
  「実行全体の状態」が無い。完了を示す DocC 上の手がかりは `statusSummary` だけである。
- `pending` は "The number of devices that have not yet responded."。0 は「全対象端末が応答した」を意味する。
  応答した端末は `acknowledged`（成功）か `error`（失敗）に数えられる。
- `statusSummary` は Attributes の中で必須の印が無く、無い応答がありうる。無いときは終了しない。
  `*MdmCommandStatusSummary` にして、無い場合と「全項目 0」を区別する（Req 3.5）。
- 取得のページは "poll the status of a previously submitted command execution" と、ポーリングでの利用を想定している。

**ctx を必須の上限とする理由**: MDM のコマンドは、端末がチェックインするまで応答しない。電源が切れて
いる端末やオフラインの端末では、`pending` がいつ 0 になるか分からない（✅ #66 の実機記録では、demo の
iPhone 9 台のうち 6 台の最終チェックインが 1 か月以上前）。拒否された端末が `pending` に数えられる
場合も同様（❓ 確定しなかった点 3）。doc コメントで「ctx に期限を付けること」と「期限切れでも
最後の状態が返ること」を書く。

**既定の間隔を 10 秒にする理由**: `PollActivity` の 3 秒より長くする。✅ demo（2026-10-14）では、
13 件程度の連続した読み取りで 429（`Retry-After: 60`）になった。端末の応答は APNs とチェックインを
経るため、数秒単位で取得しても得るものが少ない。呼び出し側は `interval` で変えられる。

### 安全策（Req 5）

| 対策 | 内容 | Req |
|---|---|---|
| 送信前の検証 | DocC の制約違反は送信しない（上の表） | 2 |
| 再送しない | 実行の POST は 5xx・ネットワークエラーで再送しない。429 は「処理されていない」ので再送する（コアの既存方針。本機能で変更しない） | 5.1, 5.2 |
| 応答が不明なときの案内 | 実行の一覧 API が無いため、応答を受け取れなかった実行は ID で追えない。doc コメントで「再実行の前に `MdmDeviceDetails` の `DeviceEraseStatus` / `DeviceLockStatus` / `LostModeStatus` などで端末の状態を確かめる」と案内する | 5.3 |
| 種別ごとの警告 | 各定数の doc コメントに、DocC の対象・前提と影響を書く。`ERASE_DEVICE` は "Irreversible"、`CLEAR_PASSCODE` は端末のパスコードを外すこと、`SET_RECOVERY_LOCK` / `SET_FIRMWARE_PASSWORD` はパスワードを失うと Mac の復旧に支障が出ること、`ENABLE_LOST_MODE` は解除まで他のコマンドが 12078 で拒否されること | 5.4, 5.5 |
| パスワード | `NewPassword` / `CurrentPassword` / `Password` の doc コメントに「API の応答では返らない（📄 `fields` の許容値に `commandParam` が無い）、保管は呼び出し側の責務」と書く | 5.6 |
| 入口を 1 つに | 専用メソッド（`EraseDevices` など）を作らない。呼び出し側は種別の定数を明示的に書く | — |
| examples | `examples/` の実行可能なプログラムを変更しない（`write-test` にも足さない） | 5.7 |
| godoc Example | `ExampleService_ExecuteMdmCommand` は `ENABLE_LOST_MODE` → `PollMdmCommandExecution` → `PerDeviceStatus` の確認を示す。`// Output:` を書かないので `go test` はコンパイルだけ行い、実行しない | 5.8 |
| アプリ層への推奨 | `activities.go` の「アプリ層では admin 限定 + 監査を推奨」と同じ注意を、実行メソッドの doc コメントに書く | 5.3 |

### MdmCommands Livetest（`livetest/mdmcommands_live_test.go`）

ユーザーの許可（2026-12-09、「可逆なコマンドまで」）に沿って、送る範囲を次の 3 段に分ける。
既存の livetest は `AXM_*` があれば書き込み系も走るため、コマンドの送信は**別の環境変数**で有効にする。

| 環境変数 | 有効になるもの |
|---|---|
| （`AXM_*` のみ） | `TestMdmCommandExecution_BogusID_IsNotFound` だけ。コマンドは送らない（Req 6.1, 6.2） |
| `AXM_LIVETEST_MDM_COMMANDS=1` | `TestMdmCommand_UnknownSerial`（Req 6.3） |
| `AXM_LIVETEST_MDM_COMMANDS=1` ＋ `AXM_LIVETEST_LOST_MODE_SERIAL=<シリアル>` | `TestMdmCommand_LostModeCycle`（Req 6.4–6.6） |
| `AXM_LIVETEST_MDM_COMMANDS=1` ＋ `AXM_LIVETEST_LOST_MODE_RECOVER=<シリアル>` | `TestMdmCommand_RecoverLostMode`（Req 6.8） |

**送信可能な種別の許可リスト（Req 6.7）**: テストからの送信はすべて `sendLiveCommand(t, svc, in)` を通す。
`in.CommandType` が `{PLAY_LOST_MODE_SOUND, ENABLE_LOST_MODE, DISABLE_LOST_MODE}` に無ければ、送信前に
`t.Fatalf` する。`AXM_LIVETEST_MDM_COMMANDS` が `1` でなければ `t.Skip` する（Req 6.2 の二重の守り）。

**各テスト**:

- `TestMdmCommandExecution_BogusID_IsNotFound`: 存在しない ID の取得が `IsNotFound`。403 はログを出して Skip（既存の慣習）。
- `TestMdmCommand_UnknownSerial`: 組織に無いシリアル（例 `ZZLIVETEST00`）に `PLAY_LOST_MODE_SOUND` を送る。
  事前に `MdmDeviceDetails(serial)` が 404 であることを確かめる（✅ #66: mdmDevices の ID はシリアル）。
  種別は、万一一致する端末があっても紛失モード中でなければ何も起きないものを選ぶ。結果は**記録のみ**
  （成否を判定しない）: 201 かエラーか、エラーなら status と code、201 なら `devicesAccepted` /
  `devicesRejected`、続けて取得した `statusSummary` / `perDeviceStatus`、2 分待って `pending` が 0 に
  なったか。確定しなかった点 3・4・7 の答えになる。
- `TestMdmCommand_LostModeCycle`:
  1. `MdmDeviceDetails(serial)` で `IsSupervised`（#66 で追加）と `LostModeStatus == LostModeDisabled` を確かめる。満たさなければ Skip（Req 6.5）。`LastCheckInDateTime` をログに出す。
  2. `ENABLE_LOST_MODE`（`message` に livetest である旨と自動で解除される旨）。受け付けられたら直ちに `t.Cleanup` で `DISABLE_LOST_MODE` を登録する（Req 6.6。本体で解除に成功したら送らない。後始末は `context.Background()` から作った独自の期限で行う）。`devicesAccepted == 1` を確認し、待機（期限 5 分）して `acknowledged == 1` を確認する。
  3. `PLAY_LOST_MODE_SOUND` を送り、待機して結果を記録する。
  4. `DISABLE_LOST_MODE` を送り、待機して `acknowledged == 1` を確認する。
  5. `MdmDeviceDetails` の `LostModeStatus` を記録する（端末の報告が遅れることがあるため判定しない）。
- `TestMdmCommand_RecoverLostMode`: 指定の端末へ `DISABLE_LOST_MODE` だけを送り、待機して結果を記録する。紛失モードが残ったときの復旧用。

**実行条件と README**: 3 段階の待機があるので `go test -timeout 30m` を README に書く。最近チェックインした
端末を選ぶよう書く（✅ #66: demo の 9 台中、最近チェックインしたのは 3 台）。実行前にユーザーへ最終確認を
取る運用は tasks.md に書く。

### Docs

#66 のマージ後に、出所マーク付きで更新する（Req 7.1–7.4）。

- `docs/apple-business-api-reference.md`: §3.7「デバイス管理コマンド（📄 API 2.9、2026-12-08 追加）」に
  2 エンドポイント、必須属性、エラーコード、紛失モード中の 12078、待機の終了条件と ❓ の点。
- `docs/apple-business-api-datatypes.md`: `MdmCommandType`（9 値とパラメータ・前提の表）、
  `MdmCommandParams`、`MdmCommandExecution.Attributes`、`MdmCommandStatusSummary`、`MdmPerDeviceStatus`、`MdmErrorChainItem`。
- `README.md`: 機能一覧と、警告つきの短い使用例。`CHANGELOG.md`: Unreleased の Added。`ROADMAP.md`: API 2.9 の完了。
- `livetest/README.md`: 表に 4 テストを追加。環境変数、送るコマンド、`-timeout 30m`、復旧手順（`AXM_LIVETEST_LOST_MODE_RECOVER`）。

## Data Models

| JSON（DocC） | Go | 型の判断 |
|---|---|---|
| `MdmCommandExecution.Attributes.commandType` | `CommandType string` | 📄 |
| `.channel` | `Channel string` | 📄（値の一覧なし） |
| `.devicesAccepted` / `.devicesRejected` | `DevicesAccepted int` / `DevicesRejected int` | 📄 integer。取得の DocC 例には無く、無ければ 0 |
| `.error` | `Error string` | 📄 string、説明なし |
| `.createdDateTime` | `CreatedDateTime string` | 📄 date-time。既存（`ActivityAttributes.CreatedDateTime`）にそろえて string |
| `.statusSummary` | `StatusSummary *MdmCommandStatusSummary` | 無い場合を区別するためポインタ |
| `.perDeviceStatus` | `PerDeviceStatus []MdmPerDeviceStatus` | 📄 |
| `MdmCommandStatusSummary.{total,pending,acknowledged,error}` | `Total, Pending, Acknowledged, Error int` | 📄 すべて必須。`omitempty` を付けない |
| `MdmPerDeviceStatus.serialNumber` / `.status` | `SerialNumber string` / `Status string` | 📄 |
| `.respondedAtDateTime` | `RespondedAtDateTime string` | 📄 date-time |
| `.errorChain` | `ErrorChain []MdmErrorChainItem` | 📄 |
| `MdmErrorChainItem.{localizedDescription,errorCode,errorDomain}` | `LocalizedDescription string`, `ErrorCode int`, `ErrorDomain string` | 📄 |

Attributes の各フィールドには `omitempty` を付ける（既存の応答型と同じ）。応答のデコード専用で、送信には使わない。

## DocC で確定しなかった点の扱い

| # | 点 | DocC にあること | 仮案（本設計） | 確かめる手段 |
|---|---|---|---|---|
| 1 | `channel` の値 | 必須の string。値の一覧なし。例は `"DEVICE"` のみ | 定数は `MdmCommandChannelDevice` だけ。未指定なら SDK が `DEVICE` を補う。他の値も渡せる。❓ 9 種はいずれも MDM プロトコルではデバイスチャネルのコマンド | livetest の応答の `channel` を記録。Apple の DocC 更新 |
| 2 | 実行全体の `error` | string。説明なし | 空でなければ待機を終える（待ち続けないため。早く終わっても呼び出し側は再度待機できる） | livetest で観測できれば ✅。観測できなければ ❓ のまま doc に書く |
| 3 | 拒否・オフラインの端末の数え方 | `total` は "targeted by the command"、`pending` は "not yet responded" | 終了条件は変えない。`pending` が 0 にならない場合は ctx の期限で打ち切る。doc コメントで期限の指定を求める | `TestMdmCommand_UnknownSerial` |
| 4 | `perDeviceStatus[].status` の値 | 値の一覧なし。例は `"Acknowledged"` / `"Error"`（他の列挙と異なり先頭だけ大文字） | この 2 つだけ定数にする。比較は呼び出し側に任せる（SDK は status で分岐しない） | livetest の記録 |
| 5 | `keyType`、`password` と `newPassword` | `keyType`: "The type of FileVault key to rotate."、`password`: "A password value. Applies to SET_FIRMWARE_PASSWORD." | 定数化・検証をせず、DocC の説明を doc コメントに写す | 破壊的なため実機確認しない。Apple の DocC 更新 |
| 6 | `DEVICE_LOCK`（Mac）の PIN | `MdmCommandParams` に PIN が無い | 扱わない。doc コメントに「PIN の扱いは Apple が文書化していない」と書く | 破壊的なため実機確認しない |
| 7 | 全対象が拒否されたときの応答 | 201 と 409 / 422 の両方が定義されている | どちらでも SDK の振る舞いは同じ（201 なら `DevicesAccepted == 0` を返し、エラーなら `APIError`）。doc コメントで「`DevicesAccepted == 0` なら待機しても進まない」と書く | `TestMdmCommand_UnknownSerial` |
| 8 | エラー 12078 が現れる場所 | Important の注記で「12078 で拒否」 | 定数は作らない。`ENABLE_LOST_MODE` の doc コメントに注記を写す | `TestMdmCommand_LostModeCycle` で解除前に別コマンドは送らない（許可リスト外のため）。観測は将来 |

livetest の結果が仮案と食い違った場合（例: 拒否された端末が `pending` に残り続ける）は、実装 PR で
spec を書き換えず、PR 本文の「確認事項」に挙げる（CLAUDE.md の実装 PR の規約）。

## Error Handling

| 状況 | 返すもの | 呼び出し側の判定 |
|---|---|---|
| 入力が DocC の制約に違反 | `fmt.Errorf("%w: ...", ErrInvalidMdmCommand)`。HTTP は送らない | `errors.Is(err, devices.ErrInvalidMdmCommand)` |
| 実行の 4xx（400 / 403 / 409 / 422） | `*applebusiness.APIError`（`StatusCode`、`Errors[].Code`） | `errors.As` / `applebusiness.IsForbidden` など |
| 実行の 429 | コアが `Retry-After` に従って再送。尽きたら `*APIError` | `applebusiness.IsRateLimited` |
| 実行の 5xx・ネットワークエラー | 再送せず 1 回で返す。実行されたかは分からない | doc コメントの案内に従い、端末の状態を確かめる |
| 取得の 404 | `*APIError` | `applebusiness.IsNotFound` |
| 待機中の ctx の期限切れ | 最後の実行状態と `ctx.Err()` | `errors.Is(err, context.DeadlineExceeded)`、`exec.Attributes.StatusSummary` で途中経過 |
| 端末ごとの失敗 | エラーにしない。`PerDeviceStatus[i].ErrorChain` と `StatusSummary.Error` に現れる | 呼び出し側が確認する |

SDK はログを出さない（既存どおり）。

## Security Considerations

- **認可**: コマンドの実行は、API キーの役割に権限が無ければ 403 になる。SDK は区別して返すだけ。
- **パスワード**: `NewPassword` / `CurrentPassword` / `Password` は送信にだけ使う。SDK のエラーメッセージに値を
  入れない（Req 2.8）。API の応答に `commandParam` は返らない（📄）。`APIError` の `detail` に Apple が
  入力を含めるかは不明（❓）。
- **伏せ字化（採用しない）**: `MdmCommandParams` に `String()` / `GoString()` / `LogValue()` を実装して
  パスワードを伏せる案は、SDK に前例が無く（`webhooks.CreateInput.Secret` も平文のフィールド）、
  本機能では採らない。doc コメントで「入力を `%+v` でログに出さない」と注意する。
- **誤操作**: 破壊的なコマンドの安全策は上の「安全策」の表のとおり。アプリ層での権限制御と監査を推奨する。

## Testing Strategy

単体テスト（`devices/mdmcommands_test.go`、`internal/testutil.NewClient` と `httptest`）。テスト名は
`<対象>: <条件>のとき<期待結果>` が読める形にし、Arrange / Act / Assert を分ける。

- **実行**
  - DocC の要求例（`DEVICE_LOCK`、2 台、message / phoneNumber）と同じ入力で、POST・パス・本文の JSON が DocC の例と一致する（1.1）
  - `Channel` 未指定で `"DEVICE"`、指定で指定値（1.2 / 1.3）
  - `Params` nil で `commandParam` キーが無い（1.4）。`PreserveDataPlan` に false を明示すると `false` が送られる（1.5）
  - DocC の 201 の例をデコードし、ID・受付数・拒否数が取れる（1.6）。422 の JSON:API エラーで `StatusCode` と `Code` が取れる（1.7）
  - 9 定数の値が DocC の値と一致する（1.8）。未知の種別 `"FUTURE_COMMAND"` がそのまま送られる（1.9）
  - 500 で POST が 1 回だけ（5.1）。429（`Retry-After: 1`）の後 201 で 2 回（5.2）
- **検証**（表駆動。サーバの受信回数が 0）: 空の種別・0 件・101 件・空のシリアル・`ENABLE_LOST_MODE` で
  Params nil / 両方空（2.1–2.5）。100 件ちょうどは送られる（2.6）。すべて `errors.Is` が真（2.7）。
  パスワードを設定した不正入力のエラー文字列に、パスワードの値が含まれない（2.8）
- **取得**: ID に `/` を含めてエスケープされる（3.1）。DocC の 200 の例（2 台、うち 1 台は `errorChain`）を
  デコードできる（3.2–3.4）。`statusSummary` が無い応答で nil（3.5）。404 で `IsNotFound`（3.6）。
  未知のキーを含む応答をデコードできる（3.7）。状態の定数が DocC の例の値と一致する（3.8）
- **待機**: 応答を「summary 無し → pending 1 → pending 0」と変えるサーバで、3 回取得して最後の状態を返す
  （4.1–4.3）。`error` が空でない応答で 1 回で終わる（4.4）。常に pending 1 のサーバと短い期限で、最後の状態と
  `DeadlineExceeded`（4.5）。2 回目の取得が 404 で、1 回目の状態とエラー（4.6）。
  `mdmCommandPollDefaultInterval` を 1ms に差し替えて `interval = 0` が動く（4.7）
- **Example**: `ExampleService_ExecuteMdmCommand` はコンパイルだけ（5.8）
- **livetest**: 上の 4 テスト。単体テストでは検証しない
- **全体**: `go build ./...` / `go vet ./...` / `go test -race ./...` / `golangci-lint run` / `go vet -tags livetest ./livetest`

新規テストは一度失敗することを確かめてから実装で通す（Red → Green）。

## Rollout / 並行開発

- 実装 PR は #66 のマージ後に、最新の `main` から作る。Task 1–5 は #66 と衝突しないファイルだけを触るので
  先に進めてもよいが、Task 6（`IsSupervised` を使う）と Task 7（#66 と同じ文書を触る）は #66 のマージが前提。
- リリースは #66 と合わせて API 2.9 対応として出す想定（版番号はリリース手順で決める）。
