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
`examples/` の実行可能なプログラムからはコマンドを送らない。livetest は 4 段に分け、どの段も別の環境変数で
明示的に有効にしたときだけコマンドを送る。1〜3 段目は、ユーザーが許可した可逆なコマンド（紛失モードの
有効化・音・解除）。4 段目は、使い捨ての iPhone 1 台に限って `CLEAR_PASSCODE` と `ERASE_DEVICE` を
1 回に 1 種類ずつ送る（ユーザーの決定 2026-12-09。送信は実行のたびにユーザーの許可を取る）。

#66（mdmDevices の読み取り）は 2026-12-09 に main へマージされた（PR #67）。設計時に衝突を避けるため
型を新規ファイルに置いた方針（NFR 2.1）はそのまま保つ。4 段目の送信前の確認は、#66 で追加された
`IsSupervised` / `ListMdmDevicesFiltered` と、既存の `ActivationLockStatus` を使う。

## Goals / Non-Goals

- **Goals**
  - 2 つのエンドポイントを型付きで呼べる（実行・取得）
  - 全端末の応答までの待機を、DocC に根拠のある終了条件で提供する
  - 破壊的なコマンドの誤送信を防ぐ手当て（送信前の検証・再送しない・警告・examples と livetest の範囲の限定）
  - DocC で確定しなかった点を ❓ と明示し、livetest で確かめる手段を用意する
  - 取り消せないコマンドの実機確認を、シリアルと IMEI の両方で照合した使い捨ての iPhone 1 台に閉じ込める（シリアルの打ち間違いで他の端末を消さない）
- **Non-Goals**
  - コマンドごとの専用メソッド（`EraseDevices` など）。入口を 1 つにし、呼び出し側が種別の定数を明示的に書く形にする
  - 実行の一覧取得、シリアル以外での対象の指定（API に無い）
  - `fields[mdmCommandExecutions]` による応答属性の絞り込み
  - コマンド種別とパラメータの組み合わせの検証（DocC に明記された `ENABLE_LOST_MODE` の条件を除く）
  - パスワード系パラメータの `String()` / `LogValue()` による伏せ字化（SDK に前例が無い。Security Considerations 参照）
  - Mac 向けのコマンド（`DEVICE_LOCK` / `SET_RECOVERY_LOCK` / `ROTATE_FILE_VAULT_KEY` / `SET_FIRMWARE_PASSWORD`）の実機確認（Mac を用意しない）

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

`ERASE_DEVICE` のパラメータ（📄 `mdmcommandparams`。どちらも boolean、必須の印なし、**既定値の記述なし**）:

- `preserveDataPlan`: "Whether to preserve the cellular data plan when erasing the device. Applies to `ERASE_DEVICE`."
- `disallowProximitySetup`: "Whether to prevent the erased device from using proximity setup. Applies to `ERASE_DEVICE`."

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
| MdmCommands Livetest | 実テナントでの確認（環境変数で有効化）と、その手順書 | `livetest/mdmcommands_live_test.go` `livetest/README.md` |
| Docs | API リファレンス・データ型・README・CHANGELOG・ROADMAP | `docs/apple-business-api-*.md` `README.md` `CHANGELOG.md` `ROADMAP.md` |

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
├── mdmcommands_live_test.go     # 新規: 404 の確認、環境変数で有効にするコマンド送信（1〜4 段目）、送信可能な種別の許可リスト、4 段目の送信前の確認
└── README.md                    # 変更: 有効化方法・送るコマンド・復旧手順、4 段目の端末の準備と実行手順
docs/
├── apple-business-api-reference.md  # 変更: §3.7 デバイス管理コマンド
└── apple-business-api-datatypes.md  # 変更: MdmCommand* 型と列挙
README.md / CHANGELOG.md / ROADMAP.md  # 変更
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
| 6.1, 6.2, 6.3, 6.4, 6.5, 6.7, 6.8 | `livetest/mdmcommands_live_test.go`（1〜3 段目、`sendLiveCommand` の許可リスト） | livetest |
| 6.6, 6.9, 6.10 | `TestMdmCommand_LostModeCycle` の後始末（有効化の送信前に登録し、`classifyMdmSend` の判定で解除を送るかを決める） | `TestClassifyMdmSend`（判定の表）/ Reviewer の確認 |
| 8.1, 8.2, 8.3, 8.4, 8.19 | 4 段目の環境変数（`AXM_LIVETEST_DESTRUCTIVE` に種別を 1 つ、`AXM_LIVETEST_DESTRUCTIVE_SERIAL` にシリアルを 1 つ、`AXM_LIVETEST_DESTRUCTIVE_IMEI` に IMEI を 1 つ） | livetest（不正な値で Fatal）/ `TestMatchIMEI`（IMEI の形式） |
| 8.5, 8.6, 8.7, 8.8, 8.9, 8.10, 8.11 | `checkDestructiveTarget`（`sendLiveCommand` が破壊的な種別の送信直前に必ず呼ぶ。IMEI の照合は `matchIMEI`） | `TestMatchIMEI`（8.5、8.10 の IMEI の部分）/ livetest / Reviewer の確認 |
| 8.12 | `ERASE_DEVICE` の `Params`（両方 true） | Reviewer の確認 |
| 8.13, 8.14 | `TestMdmCommand_Destructive` の `observeExecution` と前後のスナップショット（記録のみ） | livetest |
| 8.15, 8.21 | `TestMdmCommand_DestructiveFollowUp`（読み取りのみ。IMEI の環境変数があれば一致したかも記録する） | livetest |
| 8.16 | `livetest/README.md` の 4 段目の節 | Reviewer の確認 |
| 8.17 | `sendLiveCommand` の許可リスト（Mac 向けの 4 種は常に拒否） | Reviewer の確認 |
| 8.18 | `TestMdmCommand_Destructive` の手順 3（`classifyMdmSend` が「不明」なら再送せずに失敗） | `TestClassifyMdmSend` / Reviewer の確認 |
| 8.20 | `matchIMEI` のエラー文言に値を入れない。スナップショットは項目を指定して出し、IMEI を含めない | `TestMatchIMEI`（エラー文言に値が無い）/ Reviewer の確認 |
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

ユーザーの許可（2026-12-09、「可逆なコマンドまで」）に沿って、1〜3 段目で送る範囲を次のように分ける。
4 段目（破壊的なコマンド）は下の「4 段目」で別に定める。
既存の livetest は `AXM_*` があれば書き込み系も走るため、コマンドの送信は**別の環境変数**で有効にする。

| 段 | 環境変数 | 有効になるもの |
|---|---|---|
| 1 | （`AXM_*` のみ） | `TestMdmCommandExecution_BogusID_IsNotFound` だけ。コマンドは送らない（Req 6.1, 6.2） |
| 2 | `AXM_LIVETEST_MDM_COMMANDS=1` | `TestMdmCommand_UnknownSerial`（Req 6.3） |
| 3 | `AXM_LIVETEST_MDM_COMMANDS=1` ＋ `AXM_LIVETEST_LOST_MODE_SERIAL=<シリアル>` | `TestMdmCommand_LostModeCycle`（Req 6.4–6.6） |
| （3 の復旧用） | `AXM_LIVETEST_MDM_COMMANDS=1` ＋ `AXM_LIVETEST_LOST_MODE_RECOVER=<シリアル>` | `TestMdmCommand_RecoverLostMode`（Req 6.8） |
| 4 | `AXM_LIVETEST_MDM_COMMANDS=1` ＋ `AXM_LIVETEST_DESTRUCTIVE=<種別>` ＋ `AXM_LIVETEST_DESTRUCTIVE_SERIAL=<シリアル>` ＋ `AXM_LIVETEST_DESTRUCTIVE_IMEI=<IMEI>` | `TestMdmCommand_Destructive`（Req 8。下の「4 段目」） |
| （4 の読み取り） | `AXM_LIVETEST_DESTRUCTIVE_SERIAL=<シリアル>`（`AXM_LIVETEST_DESTRUCTIVE_IMEI` は任意） | `TestMdmCommand_DestructiveFollowUp`。コマンドは送らない（Req 8.15 / 8.21） |

**送信可能な種別の許可リスト（Req 6.7 / 8.2 / 8.17）**: テストからの送信はすべて
`sendLiveCommand(ctx, t, svc, in) (*devices.MdmCommandExecution, error)` を通す。
`AXM_LIVETEST_MDM_COMMANDS` が `1` でなければ `t.Skip` する（Req 6.2 の二重の守り。4 段目でも同じ）。

| 種別 | `sendLiveCommand` が送る条件 |
|---|---|
| `PLAY_LOST_MODE_SOUND` / `ENABLE_LOST_MODE` / `DISABLE_LOST_MODE` | `AXM_LIVETEST_MDM_COMMANDS=1` |
| `CLEAR_PASSCODE` / `ERASE_DEVICE` | 上に加えて、`AXM_LIVETEST_DESTRUCTIVE` の値がその種別と一致し、送信先が `AXM_LIVETEST_DESTRUCTIVE_SERIAL` の 1 台だけで、送信の直前に `checkDestructiveTarget` を通った |
| それ以外（Mac 向けの `DEVICE_LOCK` / `SET_RECOVERY_LOCK` / `ROTATE_FILE_VAULT_KEY` / `SET_FIRMWARE_PASSWORD`、未知の種別） | 送らない（`t.Fatalf`） |

破壊的な種別の確認を `sendLiveCommand` の中で行うのは、呼び出し側のテストが確認を書き忘れても送れないようにするため。

**送信の結果の判定 `classifyMdmSend(exec, err)`（Req 6.6 / 6.9 / 8.18）**: 送信がエラーになっても、Apple 側では
受け付けられていることがある。3 段目の後始末と 4 段目は、`err != nil` だけで判断せず、次の 3 つに分ける。
「不明」を既定にし、受け付けられなかったと言い切れるものだけを除く。

| 送信の結果 | 判定 | 根拠 |
|---|---|---|
| `*applebusiness.APIError` で 4xx（再送が尽きた 429 を含む） | 受け付けられていない | コアの再送方針と同じ前提（429 は「処理されなかった」） |
| 201 で `DevicesAccepted == 0` かつ `DevicesRejected == 1` | 受け付けられていない | 対象は 1 台 |
| 201 で `DevicesAccepted == 1` | 受け付けられた | 同上 |
| それ以外: `*applebusiness.APIError` で **5xx**、ネットワークエラー、ctx の期限切れ、応答の解析の失敗、201 だが受付数も拒否数も 0 | **不明** | POST の 5xx は「処理済みの可能性がある」ため、コアは再送せずに `*APIError` を返す。`*APIError` であることは、拒否の確定を意味しない |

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
  2. **有効化を送る前に**、`t.Cleanup` で後始末を登録する（下の「後始末」。Req 6.6）。1 の Skip より後に登録するので、何も送っていないときには動かない。
  3. `ENABLE_LOST_MODE`（`message` に livetest である旨と自動で解除される旨）を送り、`classifyMdmSend` の判定を後始末と共有する変数に入れる。変数の初期値は「不明」。「受け付けられた」以外なら `t.Fatalf` し、有効化は再送しない。受け付けられたら、待機（期限 5 分）して `acknowledged == 1` を確認する。
  4. `PLAY_LOST_MODE_SOUND` を送り、待機して結果を記録する。
  5. `DISABLE_LOST_MODE` を送り、待機して `acknowledged == 1` を確認する。確認できたら「解除済み」とする。
  6. `MdmDeviceDetails` の `LostModeStatus` を記録する（端末の報告が遅れることがあるため判定しない）。

  後始末（Req 6.6 / 6.9 / 6.10）:
  - 「解除済み」か、有効化が「受け付けられていない」なら、何も送らない。
  - それ以外（「受け付けられた」「不明」）なら、`DISABLE_LOST_MODE` を送って待機する。本体の ctx は切れていることがあるので、`context.Background()` から作った独自の期限（5 分）を使う。
  - `LostModeStatus` を見て送信を省くことはしない。端末の報告は遅れるので、`DISABLED` でも、有効化がこれから届くことがある。
  - 結果（エラー、受付数・拒否数、`perDeviceStatus`）を記録する。`acknowledged == 1` を確認できなければ、`AXM_LIVETEST_LOST_MODE_RECOVER` での解除の手順を出力する。有効化が「受け付けられた」ときは `t.Errorf`、「不明」のときは記録のみにする（紛失モードでない端末への解除の挙動が ❓ 点 13 のため。テストは手順 3 で失敗している）。
  - 「結果が不明なら再送しない」（Req 5.1 / 5.3）とは矛盾しない。送るのは有効化の再送ではなく、戻すための別のコマンドである。
  - `t.Cleanup` は、プロセスの強制終了（Ctrl-C など）と `go test -timeout` の超過では動かない。その場合は `TestMdmCommand_RecoverLostMode` で復旧する（README に書く）。
- `TestMdmCommand_RecoverLostMode`: 指定の端末へ `DISABLE_LOST_MODE` だけを送り、待機して結果を記録する。紛失モードが残ったときの復旧用。

**実行条件と README**: 3 段目は 3 段階の待機があるので `go test -timeout 30m` を README に書く。最近チェックインした
端末を選ぶよう書く（✅ #66: demo の 9 台中、最近チェックインしたのは 3 台）。実行前にユーザーへ最終確認を
取る運用は tasks.md に書く。

#### 4 段目: 破壊的なコマンド（使い捨ての iPhone 1 台、Req 8）

ユーザーの決定（2026-12-09、親セッションでの発言）: 破壊的な操作を試す環境として iPhone 1 台を用意する。
Mac は用意しない。これは段を設計に加えることへの同意で、demo テナントへコマンドを送る許可ではない。
送信は端末の用意ができた後、実行のたびにユーザーの許可を取る（Task 8.2）。

ユーザーの決定（2026-12-14、親セッションでの発言）: 対象端末の照合を、端末名からシリアルと IMEI に変える。
端末で変えた端末名が API に出てこなかったため（点 11）。許可の範囲は設計の変更だけで、コマンドの送信は含まない。

対象は `CLEAR_PASSCODE` と `ERASE_DEVICE` の 2 種。`DEVICE_LOCK` は DocC 上 Mac / Apple Vision Pro 向けなので
含めない。Mac 向けの 4 種は範囲外（Req 8.17）。

| 環境変数 | 値 | 役割 |
|---|---|---|
| `AXM_LIVETEST_MDM_COMMANDS` | `1` | すべての段に共通の送信スイッチ。4 段目でも必須にする（送信の入口を `sendLiveCommand` の 1 つに保つため） |
| `AXM_LIVETEST_DESTRUCTIVE` | `CLEAR_PASSCODE` または `ERASE_DEVICE` | この実行で送る破壊的なコマンドを 1 種類だけ指定する。他の値（`1` を含む）は送らずに Fatal（Req 8.3） |
| `AXM_LIVETEST_DESTRUCTIVE_SERIAL` | シリアル 1 つ | 対象端末。空・`,` を含む・空白を含む値は送らずに Fatal（Req 8.4） |
| `AXM_LIVETEST_DESTRUCTIVE_IMEI` | IMEI 1 つ | 対象端末の照合に使う。人が iPhone の「設定 > 一般 > 情報」から書き写す。途中に空白があってもよい。空白を除いて数字 15 桁でない値（空を含む）は送らずに Fatal（Req 8.19） |

**値で種別を 1 つに絞る理由**: 依頼の例は `AXM_LIVETEST_DESTRUCTIVE=1` だったが、`1` で 2 種をまとめて送る
形にすると、`CLEAR_PASSCODE` だけを試すつもりの実行で端末が消える。種別を値にすると、1 回の実行で送られる
のは指定した 1 種だけになり、「実行のたびにユーザーの許可を取る」単位とテストの実行単位が一致する。
順序（`CLEAR_PASSCODE` を先、`ERASE_DEVICE` を最後）は README と Task 8.2 の手順で守る。IMEI は端末に
固有の番号で、消去しても変わらない。そのため、消去して再登録した端末への 2 回目の送信を、確認 3 は止めない。
止めるのは、実行のたびに許可を取る運用と、環境変数を実行のコマンドにだけ付けて残さない手順（README）である。

**送信前の確認 `checkDestructiveTarget(t, svc, serial, imei)`（Req 8.5–8.11）**: `sendLiveCommand` が破壊的な種別の
送信の直前に毎回呼ぶ。1 つでも満たさないか、取得がエラー（403 を含む）なら、送らずに `t.Fatalf` する
（Skip にしない。シリアルの打ち間違いを、成功に見える Skip で見逃さないため）。

| # | 確認 | 使う値 | 出所 | Req |
|---|---|---|---|---|
| 1 | 送信先が 1 台で、`AXM_LIVETEST_DESTRUCTIVE_SERIAL` と一致する | `in.SerialNumbers` | — | 8.1, 8.4 |
| 2 | `ListMdmDevicesFiltered`（`SerialNumbers: [serial]`）が 1 件で、`SerialNumber` が一致する。`MdmDeviceDetails(serial)` を取得でき、`SerialNumber` が一致する | 一覧・詳細 | ✅ #66: `filter[serialNumber]` が機能し、mdmDevices の ID はシリアル | 8.10 |
| 3 | `AXM_LIVETEST_DESTRUCTIVE_IMEI` の値が、詳細の `IMEI` のどれか 1 つと一致する（下の `matchIMEI`）。端末名は見ない | 詳細の `IMEI`（`[]string`） | ✅ demo 2026-12-12: 対象の iPhone の詳細に `imei` が 1 件入っている | 8.5, 8.10 |
| 4 | `IsSupervised` が true | 詳細 | 📄 API 2.9 | 8.6 |
| 5 | `LostModeStatus` が `LostModeDisabled` | 詳細 | 📄 `CLEAR_PASSCODE` は紛失モード中は不可。紛失モード中は他のコマンドが 12078 で拒否される | 8.7 |
| 6 | 一覧の `ProductFamily` が `MdmDeviceProductFamilyIPhone` | 一覧 | ✅ #66: demo の iPhone で `PRODUCT_FAMILY_IPHONE` | 8.8 |
| 7 | `ActivationLockStatus(serial)` の `LockType` が `ActivationLockTypeUser` でない | アクティベーションロック | 📄 API 2.5（`USER` は個人の Apple アカウントによるロック） | 8.9 |

**IMEI の照合 `matchIMEI(want string, got []string) (bool, error)`（Req 8.5 / 8.10 / 8.19 / 8.20）**: 環境変数の値と
詳細の値の両方から空白（`unicode.IsSpace`）を除いて比べる。

| 入力 | 戻り値 | 4 段目 | 読み取りのテスト |
|---|---|---|---|
| `want` が空、または半角数字 15 桁でない | エラー | Fatal（環境変数を読む時点で止まる） | 記録のみ |
| `got` が 0 件、または半角数字 15 桁でない値を 1 つでも含む | エラー | Fatal | 記録のみ |
| どれとも一致しない | `false` | Fatal | 記録のみ |
| どれか 1 つと一致する | `true` | 確認 4 へ進む | 記録のみ |

- エラーの文言には理由と件数だけを書き、IMEI の値を入れない（Req 8.20）。`false` のときに呼び出し側が出すのも「一致しない」と件数だけ。
- 防げるのは、シリアルの打ち間違いである。別の iPhone を手に取り、シリアルも IMEI もその端末から写した場合は防げない。シリアルには、ユーザーが送信を許可したときの値を使う（Task 8.2）。

端末名・`LastEnrollment`・`LastCheckInDateTime`・`DeviceEraseStatus`・`LostModeStatus`・アクティベーションロックの状態を、
送信前のスナップショットとして記録する（Req 8.14）。端末名は記録だけで、判定に使わない。IMEI は、一致したかどうかと
件数だけを記録する。詳細の構造体を `%+v` で丸ごと出すと IMEI も出るので、項目を指定して出す（Req 8.20）。

**`TestMdmCommand_Destructive`**（1 回の実行で 1 種類だけ送る）:

1. 環境変数を読む。`AXM_LIVETEST_MDM_COMMANDS` が `1` でないか、`AXM_LIVETEST_DESTRUCTIVE` が未設定なら Skip（Req 8.2）。値が不正なら Fatal（Req 8.3 / 8.4 / 8.19）。
2. 送る（`sendLiveCommand` の中で `checkDestructiveTarget` → 送信）。
   - `CLEAR_PASSCODE`: `Params` なし。
   - `ERASE_DEVICE`: `Params` の `PreserveDataPlan` / `DisallowProximitySetup` に true を指すポインタを入れる（Req 8.12。値の理由は下の表）。
3. 実行の応答を記録し、`classifyMdmSend` で分ける。
   - 受け付けられていない: ステータスとコード（または拒否数）を記録して終える（記録のみ。全対象が拒否されたときの応答は ❓ 点 7）。
   - 受け付けられた: 手順 4 へ進む。
   - 不明（5xx を含む）: `t.Errorf` し、**再送しない**（Req 8.18）。実行 ID があれば手順 4 へ、無ければ手順 5 へ進む。再実行の前に端末を確かめることを README に書く。
4. `observeExecution(t, svc, id, interval, timeout)` で、15 秒ごとに `GetMdmCommandExecution` を呼び、`statusSummary` が変わるたびに記録する。`pending == 0`、`error` が空でない、期限（`CLEAR_PASSCODE` は 5 分、`ERASE_DEVICE` は 10 分）のいずれかで終える。最後に `perDeviceStatus`（`status` / `respondedAtDateTime` / `errorChain`）を記録する（Req 8.13）。期限切れも記録のみ。
   - `PollMdmCommandExecution` を使わないのは、推移を記録するため（`Poll` は最後の状態しか返さない）。終了条件は `mdmCommandExecutionDone` と同じものをテスト側に書く。`Poll` の実機確認は 3 段目が担う。
   - 間隔を 15 秒にするのは、✅ demo の 429（`Retry-After: 60`）を避けるため。
5. 送信後のスナップショット（`MdmDeviceDetails` と `ActivationLockStatus`）を記録する（Req 8.14）。詳細が 404 なら「mdmDevices から消えた」と記録する（判定しない）。`ERASE_DEVICE` の後は、人が設定アシスタントを進めるまで待たない。
6. 後始末は無い。2 種とも取り消す操作が無く、紛失モードの段のような `t.Cleanup` は置けない。

`CLEAR_PASSCODE` の結果も記録のみとする。DocC は「パスコードとエスクロー済みのアンロックトークンが必要」と
書くが、組み込みのデバイス管理サービスがアンロックトークンを預かっているかを API で確かめる手段が無い
（❓ 点 9）。端末でパスコードが外れたかは、人が端末を見て Task 8.2 の記録に残す。

**`TestMdmCommand_DestructiveFollowUp`**（読み取りのみ、Req 8.15）: `AXM_LIVETEST_DESTRUCTIVE_SERIAL` が設定され、
`AXM_LIVETEST_DESTRUCTIVE` が未設定のときに実行する。一覧（serial で絞り込み）・詳細・アクティベーションロックの
状態を記録する。404 や 0 件も記録のみ。`AXM_LIVETEST_DESTRUCTIVE_IMEI` があれば、`matchIMEI` の結果（一致したか、
またはエラーの理由）も記録する。無ければ照合を省き、ほかの記録はそのまま行う（Req 8.21）。用途は 2 つ:

- 準備の確認: 実行の前に、IMEI が一致するか、監視下か、ロックの種別を、コマンドを送らずに確かめる
- 消去後の確認: 人が設定アシスタントを進めた後に、端末が mdmDevices に戻ったか、`LastEnrollment` が送信前のスナップショットから変わったかを確かめる（❓ 点 10）

**`ERASE_DEVICE` のパラメータの値（Req 8.12）**: DocC に既定値の記述が無いので、両方を明示する。

| パラメータ | 値 | 理由 |
|---|---|---|
| `preserveDataPlan` | true | 使い捨ての端末でも、eSIM の通信プランが入っていれば、消すと戻せない。プランが無い端末での扱いは ❓ |
| `disallowProximitySetup` | true | 消去後の設定アシスタントで、近くにある個人の iPhone から設定や Apple アカウントを引き継がないようにする（準備手順の「個人の Apple アカウントでサインインしない」と同じ目的） |

省略したときの既定値（❓ 点 10）は livetest では確かめない。消去は 1 回の準備で 1 度しか試せないため。

**README の 4 段目の節（Req 8.16）**:

- 端末の準備: 監視下で組み込みのデバイス管理サービスに登録された iPhone を使う。パスコードを設定する
  （`CLEAR_PASSCODE` の前提）。個人の Apple アカウントでサインインしない（「探す」のアクティベーションロックで、
  消去後に設定アシスタントで止まらないように）。消えて困るデータを入れない。電源を入れて Wi-Fi につなぎ、
  チェックインできる状態にする
- IMEI の書き写し: 消す iPhone を手に取り、「設定 > 一般 > 情報」の IMEI を書き写す。同じ画面のシリアルが、送信の許可を
  取ったシリアルと同じことも見る。**API の出力から写さない**（シリアルを打ち間違えていても、その端末の IMEI と
  一致してしまい、照合の意味がなくなる）。IMEI が 2 つ表示されるときは、1 つ目を使う。API に両方が入っているとは
  限らない（❓。✅ demo 2026-12-12: 対象の iPhone の詳細には 1 件）ので、準備の確認で一致しなければ、画面のもう一方を試す。
  シリアルと IMEI の実値を、リポジトリや PR に書かない
- 準備の確認: `AXM_LIVETEST_DESTRUCTIVE_SERIAL` と `AXM_LIVETEST_DESTRUCTIVE_IMEI` を設定し、`AXM_LIVETEST_DESTRUCTIVE` は設定せずに
  `TestMdmCommand_DestructiveFollowUp` を実行し、IMEI の一致・監視下・ロックの種別を見る
- 実行: `AXM_LIVETEST_DESTRUCTIVE=CLEAR_PASSCODE` で 1 回 → 端末でパスコードが外れたかを見る →
  `AXM_LIVETEST_DESTRUCTIVE=ERASE_DEVICE` で 1 回。どちらも `-run 'TestMdmCommand_Destructive$' -timeout 20m`。
  4 つの環境変数は実行のコマンドにだけ付け、`export` や設定ファイルに残さない（消去して再登録した端末でも IMEI は一致するため）
- 消去後: 人が設定アシスタントを進める。再登録は `TestMdmCommand_DestructiveFollowUp` で確かめる。もう一度試すときは、
  パスコードを設定し直す
- 送信の結果が不明になったとき（5xx、ネットワークエラー、応答の解析の失敗）: 再実行の前に `TestMdmCommand_DestructiveFollowUp` で端末の状態を確かめる

### Docs

出所マーク付きで更新する（Req 7.1–7.4）。

- `docs/apple-business-api-reference.md`: §3.7「デバイス管理コマンド（📄 API 2.9、2026-12-08 追加）」に
  2 エンドポイント、必須属性、エラーコード、紛失モード中の 12078、待機の終了条件と ❓ の点。
- `docs/apple-business-api-datatypes.md`: `MdmCommandType`（9 値とパラメータ・前提の表）、
  `MdmCommandParams`、`MdmCommandExecution.Attributes`、`MdmCommandStatusSummary`、`MdmPerDeviceStatus`、`MdmErrorChainItem`。
- `README.md`: 機能一覧と、警告つきの短い使用例。`CHANGELOG.md`: Unreleased の Added。`ROADMAP.md`: API 2.9 の完了。
- `livetest/README.md`（Task 6 で書く）: 表に 6 テストを追加。環境変数、送るコマンド、`-timeout 30m`、復旧手順（`AXM_LIVETEST_LOST_MODE_RECOVER`）、4 段目の節。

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
| 9 | `CLEAR_PASSCODE` のアンロックトークン | "The device needs to have a passcode and an escrowed unlock token"。預かっているかを示す属性は無い | 結果は記録のみ。SDK の doc コメントには DocC の前提を写す | 4 段目（`CLEAR_PASSCODE`）の `perDeviceStatus` / `errorChain` と、端末の目視 |
| 10 | 消去の既定値と消去後の端末 | `preserveDataPlan` / `disallowProximitySetup` に既定値の記述なし。消去後の mdmDevices の扱いの記述なし | livetest では両方 true を明示する。消去後は記録のみ（`DeviceEraseStatus` / `LastEnrollment` / 一覧に残るか） | 4 段目（`ERASE_DEVICE`）の前後のスナップショットと `TestMdmCommand_DestructiveFollowUp` |
| 11 | 端末名の変更の反映 | `deviceName` の説明のみ。✅ demo 2026-12-12（GET のみ）: ユーザーが 8:30 JST より後に端末名を変え、端末は 9:30 JST にチェックインしたが、9:48 JST の時点で詳細は `iPhone`、一覧は機種名のままだった。demo の 9 台すべてで、詳細は `iPhone`、一覧は機種名（marketing name）と同じ値。❓ もっと遅い周期で反映される可能性は残る。iPhone 本体に表示されている名前は確かめていない | 端末名は判定に使わず、記録だけにする。対象端末はシリアルと IMEI で照合する（確認 2・3） | 4 段目の前後のスナップショットと `TestMdmCommand_DestructiveFollowUp` に記録する端末名 |
| 12 | 種別 `MDM` のアクティベーションロックがある端末の消去 | `ActivationLockType` に `MDM` がある。消去後に組織側で解除されるかの記述なし | 確認 7 は `USER` だけを拒否し、`MDM` は記録して進める | 4 段目の前後のスナップショット |
| 13 | 紛失モードでない端末への `DISABLE_LOST_MODE` | "Take an iPhone or iPad out of Lost Mode." のみ。紛失モードでないときの扱いの記述なし | 3 段目の有効化の結果が「不明」のとき、後始末で送ることがある。結果は記録のみ | `TestMdmCommand_LostModeCycle` の後始末（「不明」になったときだけ観測できる。確かめるために故意には送らない） |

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
- **livetest の 4 段目**: 送れるのは使い捨ての iPhone 1 台への 2 種だけ。種別とシリアルを環境変数で 1 つずつ指定し、
  送信の直前に IMEI・監視下・紛失モード・製品ファミリ・アクティベーションロックを確かめる（`checkDestructiveTarget`）。
  テストのログにはシリアルと端末名が出る（demo テナントの端末であり、既存の livetest もシリアルを出力している）。
  IMEI の値は出さない（Req 8.20）。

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
- **livetest**: 上の 6 テスト（1〜3 段目の 4 つと、4 段目の 2 つ）。ほかに、`classifyMdmSend` の判定の表を確かめる
  `TestClassifyMdmSend`（4xx / 429 / 5xx / ネットワークエラー / 解析の失敗 / 201 の受付・拒否・両方 0）を同じファイルに置く。
  同じく `matchIMEI` の表を確かめる `TestMatchIMEI` を置く（一致 / 2 件目と一致 / 空白入りで一致 / 不一致 / `want` が空・空白だけ・
  14 桁・16 桁・数字以外を含む / `got` が 0 件・15 桁でない値を含む / エラー文言に値が無い。IMEI は架空の値を使う）。
  どちらも純粋な関数なので、認証情報が無くても `go test -tags livetest ./livetest -run 'TestClassifyMdmSend|TestMatchIMEI'` で動く。
  `checkDestructiveTarget` のほかの確認と、IMEI 以外の環境変数の解釈は livetest のタグの中にあるので単体テストを持たない。代わりに、4 段目の実行前に Reviewer が
  確認 1〜7 と許可リストをコードで確かめ、`TestMdmCommand_DestructiveFollowUp`（送信なし）で確認に使う値を実機で見る
- **全体**: `go build ./...` / `go vet ./...` / `go test -race ./...` / `golangci-lint run` / `go vet -tags livetest ./livetest`

新規テストは一度失敗することを確かめてから実装で通す（Red → Green）。

## Rollout / 並行開発

- #66 は 2026-12-09 に main へマージ済み（PR #67）。実装 PR は最新の `main` から作る。
- 4 段目の実機確認（Task 8.2）は、端末の用意ができてから行う。実装 PR のマージ時に端末が用意できていなければ、
  4 段目はコードのレビューだけでマージし、実機確認と文書の ✅ への更新は後の PR で行う（PR 本文の確認事項に「未実施」と書く）。
- リリースは #66 と合わせて API 2.9 対応として出す想定（版番号はリリース手順で決める）。
