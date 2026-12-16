# Design Document

Issue: [#77](https://github.com/hitoshiichikawa/apple-business-go/issues/77) / Requirements: [requirements.md](./requirements.md)

## Overview

livetest に、用意した Mac 1 台だけにデバイス管理コマンドを送る 5 段目を加える。送れるのは
`SET_RECOVERY_LOCK` / `SET_FIRMWARE_PASSWORD` / `ROTATE_FILE_VAULT_KEY` の 3 種で、1 回の実行で 1 種類・1 操作だけ。
`DEVICE_LOCK` は、API から送ったロックの解除の手段が文書に無いため、送らない。

形は iPhone の 4 段目（#68 の Req 8）にそろえる。種別と対象を環境変数で 1 つずつ指定し、送信の直前にその時点の
端末の情報で確かめ、応答と前後の端末の情報は記録だけにする。4 段目との違いは 3 つある。

- **照合の識別子**: IMEI の代わりに、人が Mac の「システム情報」から書き写した識別子を、端末の詳細の `udid` と比べる。
  どの識別子が `udid` と一致するかは ❓ なので、送信なしの準備の確認で先に確かめる。
- **パスワード**: リカバリロックとファームウェアのパスワードは、リポジトリの外のファイルから読む。値はログに出さない。
  元に戻すのは「解除」（`currentPassword` と空の `newPassword`）で行い、送る前に人が端末で確かめる。
- **SDK の小さな変更**: 今の `MdmCommandParams.NewPassword` は `string` に `omitempty` が付いていて、空文字列を送れない。
  解除を試せるように `*string` に変える（v0.16.0 は未リリースなので、リリース済みの API は変わらない）。

ユーザーの決定（2026-12-15、親セッションでの発言）: Mac のテスト機を用意する。これは段を設計に加えることへの同意で、
コマンドの送信の許可ではない。送信は Mac の用意ができた後、実行のたびにユーザーの許可を取る（Task 6）。

## Goals / Non-Goals

- **Goals**
  - Mac 向けの 3 種を、照合した Mac 1 台に、1 回に 1 種類・1 操作ずつ送れる
  - 対象の Mac を、シリアルと Mac の画面から書き写した識別子の両方で照合する（シリアルの打ち間違いで別の端末に送らない）
  - テストで設定したパスワードを、ログ・リポジトリに出さずに扱い、解除の手順まで用意する
  - DocC で確定しなかった点（識別子・`keyType`・空の `newPassword`・FileVault の鍵の扱い）を、記録で確かめる手段を用意する
- **Non-Goals**
  - `DEVICE_LOCK` の送信（解除の手段を確かめた後に別 Issue。下の「`DEVICE_LOCK` の扱い」）
  - Mac の消去、Apple Vision Pro、2 台以上への送信
  - パスワードの「変更」、`password` パラメータ、`keyType` の `institutional`
  - 端末での確認（recoveryOS・起動ディスクの選択画面・ターミナル）の自動化
  - SDK の送信前の検証の追加（種別とパラメータの組み合わせ、パスワードの文字種）

## 出所（2026-12-15 取得）

### Apple Business API の DocC（📄）

取得元は `https://developer.apple.com/tutorials/data/documentation/applebusinessapi/<name>.json`。
索引（`applebusinessapi.json`）の `introducedAt` は `2.9`、changelog の最新は 2.9（2026/12/08）で、#68 の取得（2026-12-09）から
Mac 向けの記述は変わっていない。

| 項目 | DocC の記述 | 出典 |
|---|---|---|
| `DEVICE_LOCK` | "Lock a Mac or Apple Vision Pro with an optional message and phone number. Not available for devices with the BYOD enrollment type, while a lock is pending, or when the device is already locked." | `mdmcommandtype` |
| `SET_RECOVERY_LOCK` | "Set or change the recovery lock password on a Mac with Apple silicon." | 同上 |
| `ROTATE_FILE_VAULT_KEY` | "Rotate the FileVault recovery key on a Mac." | 同上 |
| `SET_FIRMWARE_PASSWORD` | "Set or change the firmware password on an Intel-based Mac." | 同上 |
| `newPassword` | "The new password to set. Applies to SET_RECOVERY_LOCK and SET_FIRMWARE_PASSWORD." 必須の印なし | `mdmcommandparams` |
| `currentPassword` | "The current password, if one is already set. Applies to SET_RECOVERY_LOCK and SET_FIRMWARE_PASSWORD." | 同上 |
| `password` | "A password value. Applies to SET_FIRMWARE_PASSWORD." | 同上 |
| `keyType` | "The type of FileVault key to rotate. Applies to ROTATE_FILE_VAULT_KEY." 値の一覧なし（型は string、`allowedValues` なし） | 同上 |
| PIN | `MdmCommandParams` に PIN の項目は無い | 同上 |
| 詳細の `udid` | "The unique device identifier (UDID) of the device." | `mdmdevicedetail/attributes-data.dictionary` |
| 詳細の `isAppleSilicon` / `isFileVaultEnabled` / `isSupervised` | いずれも boolean。"whether the device uses Apple silicon" など | 同上 |
| 詳細の `deviceLockStatus` | `DeviceLockStatus`（`LOCKED` / `UNLOCKED`。説明なし） | 同上、`devicelockstatus` |

### Apple のデバイス管理プロトコルの DocC（📄、参考）

取得元は `https://developer.apple.com/tutorials/data/documentation/devicemanagement/<name>.json`。MDM サーバと端末の
あいだの仕様で、Apple Business API の仕様ではない。組み込みのデバイス管理サービスが、API の `commandParam` を
どう変換して端末に送るかは文書に無い（❓）。仮案を立てる根拠にだけ使う。

| コマンド | 記述 | 出典 |
|---|---|---|
| `DeviceLock` | `PIN`: "The six-character PIN for Find My."（macOS 10.8+、必須の印なし）。`PhoneNumber` は Apple シリコンの Mac だけ（macOS 11.5+） | `devicelockcommand/command-data.dictionary` |
| `SetRecoveryLock` | macOS 11.5+。`NewPassword`（必須）: "Set as an empty string to clear the Recovery Lock password."。`CurrentPassword`: 設定済みなら必要 | `setrecoverylockcommand/command-data.dictionary` |
| `SetFirmwarePassword` | macOS 10.13+。`NewPassword`（必須）: "Set to an empty string to clear the password." 文字は 0x20〜0x7E（EFI のログイン画面で入力できるように）。`CurrentPassword`: 設定済みなら必要。`AllowOroms` | `setfirmwarepasswordcommand/command-data.dictionary` |
| `RotateFileVaultKey` | `KeyType`（必須）: `personal` / `institutional`。`FileVaultUnlock`（必須）: 利用者のパスワードか、CoreStorage では個人用の復旧キー。`institutional` には証明書が要る | `rotatefilevaultkeycommand/command-data.dictionary`、`.../filevaultunlock-data.dictionary` |
| 確かめるコマンド | `VerifyRecoveryLock` / `VerifyFirmwarePassword` はあるが、Apple Business API の 9 種に無い | `verifyrecoverylockcommand` / `verifyfirmwarepasswordcommand` |

### Apple の device-management リポジトリ（📄、参考、2026-12-16 取得）

デバイス管理プロトコルのコマンドの定義（[apple/device-management](https://github.com/apple/device-management) の `release`
ブランチ、`mdm/commands/` の YAML）。DocC の JSON には監視下や登録の種類の条件が無いため、こちらで確かめた。
これもプロトコルの仕様で、Apple Business API が同じ条件で送るかは文書に無い（❓ 点 11）。

| コマンド | macOS | 監視下 | 自動登録 | ユーザ登録（BYOD） | 端末に要るアクセス権 | YAML |
|---|---|---|---|---|---|---|
| `DeviceLock` | 10.7 以降 | 要らない | 要らない | 不可 | デバイスのロックとパスコードの削除 | `device.lock.yaml` |
| `SetRecoveryLock` | 11.5 以降（Apple シリコンだけ） | 要らない | 要らない | 不可 | 同上 | `passcode.recovery.set.yaml` |
| `SetFirmwarePassword` | 10.13 以降（Apple シリコンでは使えない） | 要らない | 要らない | 不可 | 同上 | `passcode.firmware.set.yaml` |
| `RotateFileVaultKey` | 10.9 以降 | 要らない | 要らない | 不可 | 同上 | `rotate.file.vault.key.yaml` |

4 種とも、端末のデバイスチャネルで送る（ユーザチャネルではない）。

### Apple Business のユーザーガイド（画面の操作。2026-04-14 公開の版）

API の仕様ではないが、組み込みのデバイス管理サービスの挙動の手がかりになる。

| 項目 | 記述 | 出典 |
|---|---|---|
| Mac のロック | 監視下の Mac を 6 桁の PIN でロックできる。再起動後にロック画面が出て、PIN を入れるまで macOS に戻れない | [Locate, lock, and erase devices](https://support.apple.com/guide/business/axmc3c3e0b1e/web) |
| ロックの解除 | Apple Business の端末のページに出る 6 桁の PIN を Mac で入れる（手順では「Lost Mode」を選ぶと PIN が見える）。遠隔での解除の記述は無い | 同上 |
| ロック中のコマンド | Mac がロックされているあいだは、解除されて Apple Business に戻るまで、ほかのコマンドを送れない | 同上 |
| 対象の登録方法 | 位置の確認・ロック・消去は、Device Enrollment か Automated Device Enrollment で登録した端末だけ | 同上 |
| FileVault の復旧キー | 暗号化用の証明書をアップロードすると、復旧キーが暗号化されて Apple Business に預けられる。端末のページの FileVault の欄から暗号化された CSV を取り出し、手元の秘密鍵で復号する。既に暗号化済みの Mac では、鍵をローテーションするまで端末のページに出ない。`fdesetup changerecovery -personal` で鍵を変えると、新しい鍵が Apple Business に出る | [FileVault configuration](https://support.apple.com/guide/business/filevault-configuration-axm1dd824baf/web) |

## Architecture Pattern & Boundary Map

4 段目と同じく、livetest の送信の入口 `sendLiveCommand` を 1 つに保ち、そこで種別ごとの条件を確かめる。
Mac の段の関数は新しいファイルに置き、#76 が変える既存ファイルとの重なりを `sendLiveCommand` の 1 か所にとどめる。

```mermaid
sequenceDiagram
    participant Human as 人（メンテナ）
    participant Test as TestMdmCommand_Mac
    participant Send as sendLiveCommand
    participant Svc as devices.Service
    participant API as Apple Business API
    participant Mac as Mac

    Human->>Test: 環境変数（種別・シリアル・UDID・アーキテクチャ・操作）とパスワードファイル
    Test->>Test: parseMacConfig / readMacPassword（不正なら送らずに失敗）
    Test->>Send: ExecuteMdmCommandInput（1 種・1 台）
    Send->>Send: 種別と送信先が環境変数と一致するか
    Send->>Svc: 一覧（シリアルで絞り込み）・詳細・アクティベーションロック
    Send->>Send: checkMacTarget（UDID・Mac・アーキテクチャ・ロック・紛失モード・FileVault）
    Send->>Svc: ExecuteMdmCommand
    Svc->>API: POST /v1/mdmCommandExecutions
    API--)Mac: MDM コマンド
    Test->>Svc: observeExecution（15 秒ごと、最大 5 分。記録のみ）
    Test->>Svc: 送信後の端末の情報（記録のみ）
    Human->>Mac: 端末で確かめる（recoveryOS / 起動ディスクの選択画面 / fdesetup）
```

| コンポーネント | 責務 | 変更してよい範囲 |
|---|---|---|
| MdmCommands API | `MdmCommandParams.NewPassword` を `*string` にする。doc コメント | `devices/mdmcommands.go` |
| MdmCommands Tests | `NewPassword` の 3 通り（nil・空・値）と、既存のテストの書き換え | `devices/mdmcommands_test.go` |
| Mac Livetest | 5 段目の環境変数の解釈、UDID の照合、パスワードファイル、送信前の確認、2 つのテスト、純粋関数のテスト | `livetest/mdmcommands_mac_live_test.go`（新規） |
| Send Gate | `sendLiveCommand` の許可リストに Mac の 3 種を加える（`DEVICE_LOCK` は拒否のまま） | `livetest/mdmcommands_live_test.go` の `sendLiveCommand` だけ |
| Livetest Docs | 5 段目の節、送れる種別の説明 | `livetest/README.md` |
| Docs | 実機で確かめた挙動の出所マーク | `docs/apple-business-api-reference.md` `docs/apple-business-api-datatypes.md` `CHANGELOG.md` |

## Technology Stack

| レイヤ | 選定 | 備考 |
|---|---|---|
| 言語 | Go 1.23（`go.mod`） | `new("")` は使えないため、`*string` は変数のアドレスで作る |
| HTTP / 認証 / 再送 | 既存の `applebusiness` コア | POST は 429 のみ再送（変更なし） |
| 実機確認 | `livetest`（build タグ `livetest`） | 既存の `mustClient` / `fetchMdmDeviceState` / `classifyMdmSend` / `observeExecution` / `logResult` を使う |
| 実行する環境 | Linux か macOS | パスワードファイルの権限の確認に Unix のファイルモードを使う |

## File Structure Plan

```
devices/
├── mdmcommands.go             # 変更: MdmCommandParams.NewPassword を *string に。doc コメント（Req 6）
└── mdmcommands_test.go        # 変更: NewPassword の nil・空・値の 3 ケース。既存の NewPassword を使うテストの書き換え
livetest/
├── mdmcommands_live_test.go       # 変更: sendLiveCommand の許可リストに Mac の 3 種（checkMacTarget を通す）
├── mdmcommands_mac_live_test.go   # 新規: 5 段目（下の Components）
└── README.md                      # 変更: 5 段目の節、DEVICE_LOCK を送らない理由
docs/
├── apple-business-api-reference.md  # 変更（実機確認の後）: §3.7 の Mac 向けの挙動
├── apple-business-api-datatypes.md  # 変更（実機確認の後）: MdmCommandParams / MdmCommandType の Mac 向けの記述
└── specs/77-mac-mdm-commands-livetest/impl-notes.md  # 新規（実機確認の後）: 観測値
CHANGELOG.md  # 変更: Unreleased（NewPassword の型、livetest の 5 段目、実機確認の結果）
```

`examples/` は変更しない（#68 の Req 5.7）。

## Requirements Traceability

| Req | 設計要素 | 検証 |
|---|---|---|
| 1.1 | `TestMdmCommand_Mac` と `sendLiveCommand` の Mac の分岐 | livetest / Reviewer |
| 1.2 | `TestMdmCommand_Mac` の Skip（種別が未設定）、`sendLiveCommand` の Mac の分岐が `parseMacConfig` を通す | Reviewer |
| 1.3, 1.4, 1.5, 1.6, 1.7 | `parseMacConfig` | `TestParseMacConfig` |
| 1.8 | `classifyMdmSend` が「不明」なら再送せずに `t.Errorf` | `TestClassifyMdmSend`（既存）/ Reviewer |
| 1.9 | `observeExecution`（既存）と `logResult`（既存） | livetest |
| 1.10 | `logMacState`（送信前・送信後） | livetest / Reviewer（UDID の値を出さない） |
| 1.11 | 5 段目の環境変数は `AXM_LIVETEST_MAC_*`。`destructiveConfig`（既存）は Mac の種別を通さない | Reviewer |
| 1.12 | `sendLiveCommand` の既存の分岐を変えない | Reviewer（差分） |
| 2.1 | `normalizeUDID` | `TestMatchUDID` |
| 2.2, 2.4 | `matchUDID` | `TestMatchUDID` |
| 2.3, 2.5, 2.6, 2.8, 2.9, 2.10 | `checkMacTarget` | livetest / Reviewer |
| 2.7 | `checkMacTarget` に監視下の確認を入れない（確認 6 は欠番）。`logMacState` が `isSupervised` を記録する | Reviewer |
| 2.11 | `matchUDID` の文言、`udidShape`、`logMacState` | `TestMatchUDID`（文言に値が無い）/ Reviewer |
| 2.12, 2.13, 2.14 | `TestMdmCommand_MacFollowUp` | livetest（送信なし） |
| 3.1, 3.2 | `macCommandInput` | `TestMacCommandInput` |
| 3.3, 3.10 | `parseMacConfig` | `TestParseMacConfig` |
| 3.4, 3.5, 3.6 | `readMacPassword` | `TestReadMacPassword` |
| 3.7 | `readMacPassword` の文言、`sendLiveCommand` のログ（種別とシリアルだけ）、`Params` を出さない | `TestReadMacPassword` / Reviewer |
| 3.8 | `logResult`（既存。`APIError` はステータスとコードだけ） | Reviewer |
| 3.9 | `macCommandInput` は `Password` を入れない。`sendLiveCommand` は `Params.Password` が空でなければ送らない | `TestMacCommandInput` / Reviewer |
| 4.1 | `macCommandInput` | `TestMacCommandInput` |
| 4.2, 4.4 | `parseMacConfig` | `TestParseMacConfig` |
| 4.3 | `checkMacTarget` | Reviewer |
| 5.1 | `sendLiveCommand` の `default`（`DEVICE_LOCK` と未知の種別）、`parseMacConfig` が `DEVICE_LOCK` を拒否 | `TestParseMacConfig` / Reviewer |
| 5.2, 7.1, 7.3 | `livetest/README.md` の 5 段目の節 | Reviewer |
| 6.1, 6.2, 6.3, 6.4 | `MdmCommandParams.NewPassword *string` と doc コメント | `devices` の単体テスト |
| 7.2 | Task 6 の docs の更新 | Reviewer |
| NFR 1.1, NFR 1.2, NFR 1.3 | 変更は未リリースの型と livetest だけ。標準ライブラリのみ。英語の doc | `go build` / Reviewer |
| NFR 2.1 | 実装は #76 のマージ後の `main` から | Rollout |

## Components and Interfaces

### MdmCommands API: 空の新しいパスワード（Req 6）

```go
type MdmCommandParams struct {
	// ...（ほかは変更なし）

	// NewPassword is the new password to set (SET_RECOVERY_LOCK,
	// SET_FIRMWARE_PASSWORD). nil omits newPassword. A pointer to an empty
	// string sends "newPassword": "", which Apple's device management protocol
	// defines as clearing the password; Apple's API documentation does not say
	// whether the API accepts it. The API never returns the password; store it
	// yourself.
	NewPassword *string `json:"newPassword,omitempty"`
}
```

- 今は `NewPassword string` に `omitempty` が付いていて、空文字列のキーを送れない。解除（デバイス管理プロトコルで
  `NewPassword` が空）を試すには、空文字列と未指定を区別する必要がある。
- `*string` にするのは、同じ型の `PreserveDataPlan *bool` / `DisallowProximitySetup *bool` と同じ「未指定と値を区別する」書き方に
  そろえるため。`omitempty` はポインタでは nil のときだけ省く（Go の `encoding/json`）。
- `CurrentPassword` / `Password` は `string` のまま（空を送る必要が無い）。
- #68 で入れた型で、v0.16.0 は未リリース。リリース済みの版の利用者には影響しない（NFR 1.1）。CHANGELOG の Unreleased の
  #68 の項に、型を書き添える。
- 実機で解除を確かめたら（Task 6）、doc コメントの解除についての文を、結果に合わせて書き換える（Req 6.4）。

**採らなかった案**: `ClearPassword bool` を足して `MarshalJSON` で `"newPassword": ""` を出す案。意図は明示的になるが、
独自の `MarshalJSON` と、`NewPassword` と両方が設定されたときの扱いが要る。ほかのフィールドと書き方がそろわない。

### 5 段目の環境変数

4 段目の `AXM_LIVETEST_DESTRUCTIVE*` とは別の名前にする（Req 1.11）。iPhone の段の設定で Mac に送らず、
Mac の段の設定で iPhone に送らない。

| 環境変数 | 値 | 使う種別 |
|---|---|---|
| `AXM_LIVETEST_MDM_COMMANDS` | `1` | すべて（全段に共通の送信スイッチ） |
| `AXM_LIVETEST_MAC_COMMAND` | `SET_RECOVERY_LOCK` / `SET_FIRMWARE_PASSWORD` / `ROTATE_FILE_VAULT_KEY` | すべて。この実行で送る 1 種類 |
| `AXM_LIVETEST_MAC_SERIAL` | シリアル 1 つ | すべて。準備の確認でも使う |
| `AXM_LIVETEST_MAC_UDID` | Mac の「システム情報」から書き写した識別子 | すべて。準備の確認では任意 |
| `AXM_LIVETEST_MAC_ARCH` | `apple-silicon` / `intel` | すべて。準備の確認では任意 |
| `AXM_LIVETEST_MAC_PASSWORD_ACTION` | `set` / `clear` | パスワード系だけ（ほかの種別では設定しない） |
| `AXM_LIVETEST_MAC_PASSWORD_FILE` | パスワードファイルのパス | パスワード系だけ。準備の確認では任意 |
| `AXM_LIVETEST_MAC_KEY_TYPE` | `personal` / `PERSONAL` | `ROTATE_FILE_VAULT_KEY` だけ |

**アーキテクチャを人に宣言させる理由（Req 1.5–1.7 / 2.6）**: SDK は詳細の boolean が null のとき false と読む。
`isAppleSilicon` だけで判断すると、null を返す Apple シリコンの Mac を Intel と取り違え、`SET_FIRMWARE_PASSWORD` の確認を
通してしまう。人が「この Mac について」で見た値（「チップ」なら Apple シリコン、「プロセッサ」が Intel なら Intel）と、
API の値の両方が一致したときだけ送る。

**パスワードを環境変数で渡さない理由（Req 3.4–3.7）**: 実行のコマンドに付けた環境変数はシェルの履歴に残る。
ファイルなら、値は履歴にもコマンドにも出ない。

### 設定の解釈 `parseMacConfig`（Req 1.3–1.7 / 3.3 / 3.10 / 4.2 / 4.4 / 5.1）

```go
type macConfig struct {
	kind         string // MdmCommand* の 3 種のどれか
	serial       string
	udid         string // normalizeUDID の結果
	arch         string // "apple-silicon" | "intel"
	action       string // "set" | "clear"（パスワード系だけ）
	passwordFile string // パスワード系だけ
	keyType      string // ROTATE_FILE_VAULT_KEY だけ
}

// parseMacConfig は 5 段目の環境変数を解釈する。getenv を引数にして、認証情報なしで表駆動テストができるようにする。
// エラーの文言に UDID とパスワードの値を入れない（シリアルは既存の慣習どおり出してよい）。
func parseMacConfig(getenv func(string) string) (macConfig, error)
```

確かめる順（最初の違反でエラーを返す）:

| # | 条件 | エラーにする場合 | Req |
|---|---|---|---|
| 1 | 種別 | 3 種のどれでもない。`DEVICE_LOCK` は「livetest は送らない」と理由を変える | 1.3, 5.1 |
| 2 | シリアル | 空、`,` を含む、空白を含む | 1.4 |
| 3 | UDID | `normalizeUDID` が不正（空を含む） | 2.1 |
| 4 | アーキテクチャ | `apple-silicon` でも `intel` でもない | 1.5 |
| 5 | 種別とアーキテクチャ | `SET_RECOVERY_LOCK` で `intel`、`SET_FIRMWARE_PASSWORD` で `apple-silicon` | 1.6, 1.7 |
| 6 | パスワード系の追加 | 操作が `set` でも `clear` でもない、パスワードファイルのパスが空、キーの種類が設定されている | 3.3, 4.4 |
| 7 | `ROTATE_FILE_VAULT_KEY` の追加 | キーの種類が `personal` でも `PERSONAL` でもない、操作かパスワードファイルが設定されている | 4.2, 3.10 |

`TestMdmCommand_Mac` は、エラーなら送らずに `t.Fatalf` する。`sendLiveCommand` も同じ関数で環境変数を読み直す（下）。

### UDID の照合（Req 2.1 / 2.2 / 2.4 / 2.11）

```go
// normalizeUDID は空白（unicode.IsSpace）と '-' を除き、英字を大文字にした値と、それが 16 進数字 24 桁か 32 桁かを返す。
func normalizeUDID(s string) (string, bool)

// matchUDID は want（環境変数の値）が got（端末の詳細の udid）と一致するかを返す。
// want が不正、got が空、got が不正のときはエラー。文言に値を入れず、理由と udidShape だけを書く。
func matchUDID(want, got string) (bool, error)

// udidShape は、値を出さずに形だけを表す文字列を返す。例: "8-4-4-4-12 upper" / "8-16 upper" / "40 lower"。
// 前後の空白を除き、'-' で区切った各部分の桁数と、英字の大文字・小文字（upper / lower / mixed / none）。
func udidShape(s string) string
```

- 24 桁と 32 桁を受け付けるのは、Mac の「システム情報」に出る 2 つの識別子の形に合わせるため。
  ハードウェア UUID は `8-4-4-4-12`（32 桁）、Apple シリコンのプロビジョニング UDID は `8-16`（24 桁）。
  どちらが `udid` と一致するかは ❓（確定しなかった点 1）。
- ハイフンを除いて比べるのは、API の `udid` にハイフンがあるかが ❓ だから。桁数の違う 2 つの形が、ハイフンを除いて
  一致することはない。
- 大文字と小文字を区別しないのは、API の `udid` の表記が ❓ だから（✅ #68: GET の `channel` は小文字で返った）。
- UDID の値はログに出さない（Req 2.11）。IMEI と同じく、ログに値があると、人が Mac の画面ではなくログから写してしまい、
  照合の意味がなくなる。形（`udidShape`）は値ではないので出す。準備の確認で、どの形が API に入っているかが分かる。

### パスワードファイル `readMacPassword`（Req 3.4–3.7）

```go
// readMacPassword は、パスワードファイルからパスワードを読む。
// 所有者以外が読み書きできる権限（mode & 0o077 != 0）、通常のファイルでない、値（末尾の "\n" か "\r\n" を 1 つ除く）が空、
// 半角の英字と数字以外を含む、のどれかならエラー。文言には理由とファイルの権限だけを書き、値・長さ・位置を入れない。
func readMacPassword(path string) (string, error)
```

**英字と数字だけにする理由**: 人がパスワードを Mac の recoveryOS やファームウェアの画面で打つ。記号はキーボードの配列
（JIS と US）で位置が違い、画面の配列が分からないと打てないことがある。デバイス管理プロトコルが許すのは 0x20〜0x7E
（📄 `SetFirmwarePassword`）なので、英字と数字はその範囲に収まる。長さの下限は決めない（README で 12 文字以上を勧める）。

### パラメータの組み立て `macCommandInput`（Req 3.1 / 3.2 / 3.9 / 4.1）

```go
// macCommandInput は、設定とパスワードから送信の入力を作る。password はパスワード系だけで使う。
func macCommandInput(cfg macConfig, password string) devices.ExecuteMdmCommandInput
```

| 種別 | 操作 | `Params` |
|---|---|---|
| `SET_RECOVERY_LOCK` / `SET_FIRMWARE_PASSWORD` | `set` | `NewPassword: &password`（`CurrentPassword` は空） |
| 同上 | `clear` | `CurrentPassword: password`、`NewPassword: &""` |
| `ROTATE_FILE_VAULT_KEY` | — | `KeyType: cfg.keyType` |

どの場合も `Password` は入れない（Req 3.9。意味が文書に無い）。`set` で `CurrentPassword` を送らないのは、準備で
「パスワードが設定されていない」ことを人が確かめてから送るため（下の「実行の手順」）。既に設定されていた場合は、
デバイス管理プロトコルでは端末がエラーを返す（📄 `CurrentPassword` は設定済みなら必要）。

### 送信の入口 `sendLiveCommand` の変更（Req 1.1 / 1.2 / 1.12 / 3.9 / 5.1）

既存の分岐はそのままにし、Mac の 3 種の分岐を 1 つ足す。

| 種別 | `sendLiveCommand` が送る条件 |
|---|---|
| 紛失モードの 3 種 | 変更なし（`AXM_LIVETEST_MDM_COMMANDS=1`） |
| `CLEAR_PASSCODE` / `ERASE_DEVICE` | 変更なし（4 段目） |
| `SET_RECOVERY_LOCK` / `SET_FIRMWARE_PASSWORD` / `ROTATE_FILE_VAULT_KEY` | `parseMacConfig(os.Getenv)` が通り、種別がその値と一致し、送信先が `AXM_LIVETEST_MAC_SERIAL` の 1 台だけで、`Params.Password` が空で、送信の直前に `checkMacTarget` を通った |
| それ以外（`DEVICE_LOCK`、未知の種別） | 送らない（`t.Fatalf`） |

確認を `sendLiveCommand` の中で行うのは、4 段目と同じく、呼び出し側のテストが確認を書き忘れても送れないようにするため。
`sendLiveCommand` のログは今のまま種別とシリアルだけで、`Params` を出さない（Req 3.7）。

### 送信前の確認 `checkMacTarget`（Req 2.2–2.10 / 4.3）

`checkMacTarget(ctx, t, svc, cfg)` は、既存の `fetchMdmDeviceState`（シリアルで絞り込んだ一覧・詳細・アクティベーションロック）で
その時点の情報を読み、次を確かめる。1 つでも満たさないか、一覧・詳細の取得がエラー（403 を含む）なら、送らずに
`t.Fatalf` する（Skip にしない。4 段目と同じ理由）。

| # | 確認 | 使う値 | 出所 | Req |
|---|---|---|---|---|
| 1 | 送信先が 1 台で、`AXM_LIVETEST_MAC_SERIAL` と一致する | `in.SerialNumbers` | — | 1.1, 1.4 |
| 2 | 一覧が 1 件でシリアルが一致し、詳細を取得でき、シリアルが一致する | 一覧・詳細 | ✅ #66: `filter[serialNumber]` が効き、mdmDevices の ID はシリアル | 2.3 |
| 3 | `matchUDID(cfg.udid, 詳細の UDID)` が true | 詳細の `udid` | 📄 API 2.9（Mac での値は ❓ 点 1） | 2.2, 2.4 |
| 4 | 一覧の `ProductFamily` が `MdmDeviceProductFamilyMac` | 一覧 | 📄 `PRODUCT_FAMILY_MAC`（✅ #66 は iPhone で同じ表記を確認） | 2.5 |
| 5 | 詳細の `IsAppleSilicon` が、`cfg.arch == "apple-silicon"` と一致する | 詳細 | 📄 API 2.9（null は false と読む。❓ 点 2） | 2.6 |
| 6 | （欠番。監視下かどうかでは止めない。`logMacState` で記録する） | 詳細 | 📄 プロトコルは監視下を求めない | 2.7 |
| 7 | `DeviceLockStatus` が `LockStatusLocked` でない | 詳細 | ユーザーガイド: ロック中の Mac にはほかのコマンドを送れない | 2.8 |
| 8 | `LostModeStatus` が `LostModeEnabled` でない | 詳細 | 📄 紛失モード中はほかのコマンドが 12078 で拒否される | 2.9 |
| 9 | `ROTATE_FILE_VAULT_KEY` なら `IsFileVaultEnabled` が true | 詳細 | 📄 API 2.9 | 4.3 |

- アクティベーションロックの状態は記録だけにする（取得のエラーも記録のみ）。3 種とも、端末の消去や初期化をしない。
- 監視下は送信の条件にしない（2026-12-16 に変更。下の「監視下の扱い」）。
- 確認 7・8 は、null（空文字列）を「ロックしていない」「紛失モードでない」と読む。値が `LOCKED` / `ENABLED` のときだけ止める。

#### 監視下の扱い（Req 2.7、2026-12-16 に変更）

最初の案では、組織が持つ Mac だけを対象にするため、監視下でない Mac には送らなかった。用意する Mac は手動の登録で、
監視下でない見込み（❓。手順 0 の `isSupervised` で確かめる）。最初の案のままでは、この Mac に 1 つも送れない。

- デバイス管理プロトコルは 4 種に監視下も自動登録も求めない（📄 上の device-management の表）。監視下を求めていたのは、
  この設計の安全策だけだった。
- 送る相手を 1 台に限ることは、シリアルと、人が Mac の画面から書き写した UDID の一致で確かめる（確認 1〜3）。
  監視下の確認は、この照合に何も足さない。
- プロトコルは、ユーザ登録（BYOD）では 4 種とも不可とする。API の詳細には登録の種類の項目が無い
  （`MdmDeviceDetailAttributes` に無い）。そこで、組織の端末として登録したこと（BYOD でないこと）は、人が手順 0 の前に
  Apple Business の端末のページで確かめる（画面の表記は ❓）。
- API が監視下でない Mac への送信を拒むかは、文書に無い（❓ 点 11）。拒まれたら（4xx、受付 0 件・拒否 1 件、端末ごとの
  `ERROR`）、記録して止める。そのあと、自動登録し直すかをユーザーが決める。

退けた案: 監視下を条件に残し、Mac を自動登録し直す（Apple Business に Mac を加え、消去して設定アシスタントから登録する）。
データは無いので消去はできる。ただし手間がかかり、Apple Business に Mac を加える手順もまだ確かめていない（❓）。
上のように拒まれて、監視下が要ると分かったときの手段に回す。

監視下でない Mac では、次のリスクが残る。

- Mac の管理者が、登録のプロファイルを外せるかもしれない（❓ 組み込みのデバイス管理サービスのプロファイルを外せるか）。
  `set` の後に外れると、`clear` を送れない。`clear` を端末で確かめるまで、プロファイルを外さない。
- 外れても、パスワードは保管してあるので、recoveryOS には入れる。

### 端末の情報の記録 `logMacState`（Req 1.10 / 2.11 / 2.12 / 2.13）

送信前・送信後・準備の確認で、項目を指定して記録する。構造体を `%+v` で出さない（`udid`・MAC アドレス・IMEI が出るため）。

- 一覧: 件数、シリアル、端末名、`productFamily`、`model`
- 詳細: シリアル、端末名、`osVersion`、`buildVersion`、`isAppleSilicon`、`isFileVaultEnabled`、`isSupervised`、
  `isUserApprovedMdm`、`deviceLockStatus`、`lostModeStatus`、`lastEnrollment`、`lastCheckInDateTime`、`udidShape(udid)`
- UDID: 対象 UDID が設定されていれば `matchUDID` の結果（一致したか、またはエラーの理由）
- アクティベーションロック: `isLocked`、`lockType`

### `TestMdmCommand_Mac`（Req 1 / 2 / 3 / 4）

1. `AXM_LIVETEST_MDM_COMMANDS` が `1` でないか、`AXM_LIVETEST_MAC_COMMAND` が未設定なら Skip（Req 1.2）。
   `parseMacConfig` がエラーなら、送らずに Fatal。
2. パスワード系なら `readMacPassword`。エラーなら、送らずに Fatal（ネットワークに触れる前）。
3. `macCommandInput` で入力を作り、`sendLiveCommand` で送る（中で `checkMacTarget`）。期限は 4 段目と同じく
   `deviceReadWait + lostModeWait`。
4. `logResult`（`APIError` はステータスとコードだけ。Req 3.8）と `logMdmExecution` で応答を記録し、`classifyMdmSend` で分ける。
   - 受け付けられていない: 記録して終える（記録のみ。`keyType` の値違いなどは、ここで分かる）。
   - 受け付けられた: 手順 5 へ。
   - 不明: `t.Errorf` し、再送しない（Req 1.8）。実行 ID があれば手順 5 へ、無ければ手順 6 へ。
5. `observeExecution(t, svc, id, observeInterval, macCommandWait)`（`macCommandWait` は 5 分）。推移と端末ごとの状態を記録する（Req 1.9）。
6. 送信後の端末の情報を `logMacState` で記録する（Req 1.10）。
7. 人が端末で確かめることを、種別と操作ごとにログに出す（例: `set` の後は「recoveryOS でパスワードを求められるか」）。

後始末（`t.Cleanup`）は置かない。解除を自動で送ると、人が端末で「設定されたこと」を確かめる前に元に戻ってしまう。
解除は、人が確かめた後に、改めて許可を取って `clear` で送る。

### `TestMdmCommand_MacFollowUp`（読み取りのみ、Req 2.12–2.14）

`AXM_LIVETEST_MAC_SERIAL` が設定され、`AXM_LIVETEST_MAC_COMMAND` が未設定のときに動く。`AXM_LIVETEST_MDM_COMMANDS` は要らない。
`fetchMdmDeviceState` と `logMacState` で記録する。加えて、設定されていれば次も記録する（どれもエラーにしない）。

- `AXM_LIVETEST_MAC_UDID`: 一致したか（点 1 の確かめ方）
- `AXM_LIVETEST_MAC_ARCH`: 値が正しいか、`isAppleSilicon` と一致するか
- `AXM_LIVETEST_MAC_PASSWORD_FILE`: `readMacPassword` が通るか、通らなければ理由

用途は 3 つ: 識別子の確認（点 1）、準備の確認（監視下・FileVault・ロックの状態）、送信後の状態の確認。

### `DEVICE_LOCK` の扱い（Req 5）

`DEVICE_LOCK` は、この Issue では送らない。`sendLiveCommand` の `default` に残し、`parseMacConfig` も拒否する。

| 分かっていること | 出所 |
|---|---|
| API の `commandParam` に PIN が無い | 📄 `mdmcommandparams` |
| デバイス管理プロトコルの `DeviceLock` には、Mac 用の 6 文字の PIN がある（必須の印なし） | 📄 `devicelockcommand/command-data.dictionary` |
| Apple Business の画面から Mac をロックすると 6 桁の PIN になり、PIN は Apple Business の端末のページで見られる。遠隔での解除は無く、PIN を Mac で入れて解除する | ユーザーガイド |
| API から送ったロックの PIN が、画面と同じく作られて端末のページに出るか | ❓（文書に無い） |
| PIN が分からないときに Mac を戻す手段 | ❓（文書に無い） |

送れるようにする前に確かめること（README に書く。別 Issue で扱う）:

1. Apple が API から送ったロックの PIN の扱いを文書化する（DocC の `MdmCommandParams` か `DEVICE_LOCK` の説明）。または、
2. ユーザーが Apple Business の画面からテスト機をロックし、PIN が端末のページに出て、その PIN で解除できることを確かめる
   （API の送信ではない）。そのうえで、API から送ったロックでは PIN が出ないかもしれない、という残るリスクを、ユーザーが受け入れる。

## 用意する Mac（ユーザーの回答）

2026-12-16 のユーザーの回答（親セッション経由）。シリアル・UDID などの実値は書かない。

| 項目 | 回答 | 設計への影響 |
|---|---|---|
| Apple シリコンか Intel か | Apple シリコン | `SET_RECOVERY_LOCK` を試す。`SET_FIRMWARE_PASSWORD` は Intel 専用なので、この Mac では送らない（Req 1.7・2.6 で止まる）。実装には残し、実機の確認は Intel の Mac を用意できたときにする（それまで 📄 のまま） |
| macOS の版 | macOS 26（細かい版は聞いていない） | `SetRecoveryLock`（11.5 以降）と `RotateFileVaultKey`（10.9 以降）の条件を満たす（📄 プロトコル）。細かい版は手順 0 の `osVersion` / `buildVersion` で記録する |
| 消えて困るデータ | 無い | パスワードや復旧キーを失っても、データは失わない。Mac を使えなくなる恐れは残る（点 10） |
| FileVault の状態 | オフ | このままでは `ROTATE_FILE_VAULT_KEY` は確認 9 で止まる（送らない）。試すなら、手順 3 の前に「FileVault を有効にする」を行う。試さないなら、点 5・6 は ❓ のまま |
| 登録の方法 | 手動（自動デバイス登録ではない） | 監視下でない見込み（❓）。監視下を送信の条件から外した（Req 2.7、上の「監視下の扱い」）。BYOD でないことを人が確かめる。API が監視下でない Mac への送信を受け付けるかは ❓（点 11） |
| 今のリカバリロック・ファームウェアパスワード | どちらも設定されていない | 手順 1 は `set`（`currentPassword` なし）から始められる。送る前に、端末でもパスワードを求められないことを確かめる |

## 実行の手順（Task 6）

送信は、どれも実行のたびにユーザーの許可を取る（シリアル、種別、操作、時間帯）。1 回の許可で送るのは 1 種類・1 操作だけ。
環境変数は実行のコマンドの前にだけ付け、`export` や設定ファイルに残さない。

### 準備（人）

- Mac に消えて困るデータを入れない。demo テナントの組み込みのデバイス管理サービスに、組織の端末として登録する
  （手動でも自動でもよい。BYOD のユーザ登録では 4 種とも送れない）。登録の種類を Apple Business の端末のページで確かめる。
- 識別子の書き写し: Option キーを押しながらアップルメニューの「システム情報」を開き、「ハードウェア」の
  「ハードウェア UUID」を書き写す。Apple シリコンなら「プロビジョニング UDID」も書き写す。**API の出力から写さない。**
- アーキテクチャ: 「この Mac について」に「チップ」があれば `apple-silicon`、「プロセッサ」が Intel なら `intel`。
- FileVault を試すなら: 下の「FileVault を有効にする」を、手順 3 の前に行う。
- パスワード系を試すなら: リカバリロック（Apple シリコン）かファームウェアパスワード（Intel）が設定されていないことを、
  端末で確かめる（下の「端末での確かめ方」で、パスワードを求められないこと）。

### パスワードの保管

1. 英字と数字だけで 12 文字以上のパスワードを決め、パスワード管理ツールに保存する。
2. リポジトリの外に権限 600 のファイルを作り、パスワードだけを書く（例: `~/.config/apple-business/demo/mac-livetest-password`）。
   `echo` で書かない（シェルの履歴に残る）。`install -m 600 /dev/null <パス>` で作ってから、エディタで書く。
3. 解除を端末で確かめたら、ファイルを消す。解除できなかったときは、パスワード管理ツールの記録を残し、Mac に
   パスワードが残っていることを分かるようにしておく。

### FileVault を有効にする（手順 3 の前。試すと決めたときだけ）

用意する Mac は FileVault がオフで、そのままでは手順 3 は確認 9 で止まる。1・2 は demo テナントの設定の変更なので、
ユーザーが決める。

1. 組織の暗号化用の証明書を Apple Business にアップロードする。秘密鍵はリポジトリの外に置く。
2. FileVault の構成を作り、この Mac に割り当てる。
3. 構成に従って、Mac で FileVault を有効にする。個人用の復旧キーが画面に出たら、パスワード管理ツールに控える
   （出るかどうかは構成による。❓）。
4. 端末のページの FileVault の欄から鍵を取り出して復号し、`sudo fdesetup validaterecovery` で有効かを見る。
   構成を割り当ててから有効にすれば、有効にしたときの鍵が預けられる想定（❓ ユーザーガイドの「暗号化済みの Mac では、
   ローテーションするまで出ない」からの推測）。
5. 手順 0 をもう一度実行し、`isFileVaultEnabled` が true になったことを見る。

### 順序

| # | 実行 | 環境変数（共通の `AXM_LIVETEST_MAC_SERIAL` / `_UDID` / `_ARCH` に加えて） | 人が端末で確かめること |
|---|---|---|---|
| 0 | 識別子と準備の確認（送信なし）。`-run 'TestMdmCommand_MacFollowUp$'` | （`AXM_LIVETEST_MAC_PASSWORD_FILE` も付けて、ファイルを確かめる） | ログの UDID の一致・監視下（記録のみ）・FileVault・ロックの状態 |
| 1 | パスワードの設定 | `AXM_LIVETEST_MDM_COMMANDS=1` `AXM_LIVETEST_MAC_COMMAND=<SET_RECOVERY_LOCK か SET_FIRMWARE_PASSWORD>`（用意する Mac では `SET_RECOVERY_LOCK`） `AXM_LIVETEST_MAC_PASSWORD_ACTION=set` `AXM_LIVETEST_MAC_PASSWORD_FILE=<パス>` | パスワードを求められ、そのパスワードで進める |
| 2 | パスワードの解除 | 1 の `set` を `clear` に | パスワードを求められない |
| — | FileVault を有効にする（人。送信なし。上の節） | — | 手順 0 で `isFileVaultEnabled` が true |
| 3 | 復旧キーのローテーション | `AXM_LIVETEST_MDM_COMMANDS=1` `AXM_LIVETEST_MAC_COMMAND=ROTATE_FILE_VAULT_KEY` `AXM_LIVETEST_MAC_KEY_TYPE=personal` | 前の復旧キーが無効になり、Apple Business に新しい鍵が出る |

- 0 で UDID が一致しなければ、Apple シリコンならプロビジョニング UDID で試す。どちらも一致しなければ、送らずに止め、
  ログの `udidShape` を Issue に書く（値は書かない）。照合の方法を見直す。
- 1 が受け付けられなかった（4xx、または受付 0 件・拒否 1 件）ら、2 は送らない。1 の端末ごとの状態が `ERROR` でも、
  端末で確かめる（パスワードを求められなければ、2 は送らない）。拒まれた理由が監視下でないことや登録の種類だと
  みられるときは、自動登録し直すかをユーザーが決める（点 11）。
- 2 が受け付けられないか、端末で解除を確かめられないとき: Intel なら、recoveryOS の「ファームウェアパスワードユーティリティ」で、
  パスワードを入れて外せるかを人が試す（❓ MDM で設定したパスワードでも外せるか）。Apple シリコンのリカバリロックを
  手元で外す手段は文書で確かめていない（❓）。どちらも、パスワードを保管したまま残し、Issue に記録する。
- 3 が受け付けられなかったら、改めて許可を取って `AXM_LIVETEST_MAC_KEY_TYPE=PERSONAL` で 1 回送る。それも受け付けられなければ止める。
- 3 は取り消せない（前の復旧キーは使えなくなる）。最後に行う。

### 端末での確かめ方

| 種別 | 確かめ方 |
|---|---|
| `SET_RECOVERY_LOCK`（Apple シリコン） | Mac をシステム終了し、電源ボタンを押し続けて起動オプションを出し、「オプション」を選ぶ。recoveryOS がリカバリロックのパスワードを求めるか |
| `SET_FIRMWARE_PASSWORD`（Intel） | Option キーを押しながら再起動する。起動ディスクの選択画面の前にファームウェアパスワードを求められるか。設定が再起動の後に効くかは ❓（点 8）なので、この確かめ方で再起動も兼ねる |
| `ROTATE_FILE_VAULT_KEY` | 送る前と後に、Mac のターミナルで `sudo fdesetup validaterecovery` を実行し、控えた前の復旧キーが有効かを見る（後は無効になる想定）。Apple Business の端末のページから鍵を取り出して復号し、新しい鍵が有効かも同じ方法で見る |

復旧キーの値、復号した CSV、復号に使う秘密鍵は、リポジトリ・Issue・PR に書かない。

## 確定しなかった点の扱い

| # | 点 | 分かっていること | 仮案（本設計） | 確かめる手段 |
|---|---|---|---|---|
| 1 | Mac の `udid` と一致する識別子、形式 | 📄 説明は "The unique device identifier (UDID) of the device." のみ。demo に Mac は無い | ハードウェア UUID を先に試し、一致しなければプロビジョニング UDID。24 桁か 32 桁の 16 進数字だけを受け付ける | 手順 0（送信なし）の一致と `udidShape` |
| 2 | Mac の詳細の boolean の null | SDK は null を false と読む（区別できない） | アーキテクチャは人の宣言と一致させる。FileVault は false なら止める（安全側）。監視下は記録だけ | 手順 0 の記録（null と false は区別できないまま） |
| 3 | 空の `newPassword` で解除できるか | 📄 デバイス管理プロトコルでは空で解除。API の DocC は "The new password to set." のみ | SDK を `*string` にし、`clear` で `currentPassword` と空の `newPassword` を送る | 手順 2 の応答と端末の確認 |
| 4 | `SET_FIRMWARE_PASSWORD` の `password` | 📄 "A password value." のみ | 送らない | 確かめない（Out of Scope） |
| 5 | `keyType` の値 | API の DocC に値の一覧なし。📄 デバイス管理プロトコルでは `personal` / `institutional` | `personal` を先に送り、受け付けられなければ `PERSONAL` | 手順 3 の応答（4xx のコードと端末ごとの状態） |
| 6 | ローテーションのロック解除の情報と、新しい鍵の預け先 | 📄 デバイス管理プロトコルは `FileVaultUnlock`（利用者のパスワードか復旧キー）を必須にする。API にその項目は無い。ユーザーガイドでは、鍵は暗号化して Apple Business に預けられる | 鍵を預ける設定ができていて、端末のページに鍵が出る Mac で試す | 手順 3 の応答、端末ごとの `errorChain`、`fdesetup validaterecovery`、端末のページの鍵 |
| 7 | API から送った `DEVICE_LOCK` の PIN | 上の「`DEVICE_LOCK` の扱い」 | 送らない | 別 Issue |
| 8 | Mac の端末ごとの `status`、応答までの時間、再起動の要否 | ✅ #72 / #74: iPhone では `ACKNOWLEDGED` / `PENDING`、オンラインなら数秒 | 記録のみ（観察は最大 5 分） | 手順 1〜3 の記録と端末の確認 |
| 9 | API のエラーの詳細にパスワードが入るか | #68 の Security Considerations で ❓ | パスワード系の送信のエラーは、ステータスとコードだけを記録する（既存の `logResult`） | 確かめない |
| 10 | リカバリロックを API で解除できないときに、手元で外す手段 | 文書で確かめていない | パスワードを保管したまま残す | Apple の文書。故意には試さない |
| 11 | 監視下でない（手動で登録した）Mac に送れるか。手動の登録で、端末に要るアクセス権があるか | 📄 プロトコルは 4 種に監視下も自動登録も求めず、ユーザ登録（BYOD）は不可。アクセス権は「デバイスのロックとパスコードの削除」。API の DocC は、`DEVICE_LOCK` の BYOD 以外に、登録の種類の条件を書いていない | 監視下で止めずに送る。BYOD でないことは人が確かめる。拒まれたら記録して止め、自動登録し直すかをユーザーが決める | 手順 1 の応答と端末ごとの `status` / `errorChain`、手順 0 の `isSupervised` |

livetest の結果が仮案と食い違った場合は、実装 PR では spec を書き換えず、PR 本文の「確認事項」に挙げる（CLAUDE.md の実装 PR の規約）。

## Data Models

新しい型は無い。SDK の変更は `MdmCommandParams.NewPassword` の型だけ（`string` → `*string`）。

| JSON | Go（変更後） | 送られる値 |
|---|---|---|
| `commandParam.newPassword` | `NewPassword *string` | nil: キーなし / `&""`: `""` / `&"x"`: `"x"` |

## Error Handling

| 状況 | 扱い | Req |
|---|---|---|
| 環境変数が不正 | 送らずに `t.Fatalf`。文言に UDID とパスワードの値を入れない | 1.3–1.7, 3.3, 3.10, 4.2, 4.4 |
| パスワードファイルが読めない・権限が広い・値が不正 | 送らずに `t.Fatalf`。文言は理由と権限だけ | 3.4–3.6 |
| 一覧・詳細の取得のエラー（403 を含む）、確認 1〜5・7〜9 の不一致 | 送らずに `t.Fatalf` | 2.2–2.10, 4.3 |
| 送信が 4xx、または受付 0 件・拒否 1 件 | 記録して終える（成否を判定しない） | 1.9 |
| 送信が 5xx・ネットワークエラー・解析の失敗 | 再送せずに `t.Errorf`。実行 ID があれば観察を続ける | 1.8 |
| 観察の期限切れ・取得のエラー | 記録のみ | 1.9 |
| 準備の確認のエラー | 記録のみ（`TestMdmCommand_MacFollowUp` は失敗しない） | 2.12–2.14 |

## Security Considerations

- **パスワード**: リポジトリの外の権限 600 のファイルから読む。環境変数やコマンドの引数で渡さない。テストは値を
  ログ・失敗の文面に出さず、`Params` を出力しない。送信のエラーはステータスとコードだけを記録する。
- **UDID**: 値をログに出さない。理由は照合の意味を保つため（人が Mac ではなくログから写さないように）。
  シリアルは既存の livetest と同じく出す（demo テナントの端末）。MAC アドレスも出さない。
- **FileVault の復旧キー**: テストは扱わない。人が Apple Business から取り出して復号するときも、値・CSV・秘密鍵を
  リポジトリ・Issue・PR に書かない。
- **誤送信**: 送れるのは、照合した Mac 1 台への 3 種だけ。種別・操作・対象を 1 回の実行で 1 つずつ指定し、送信の直前に
  確かめる。`DEVICE_LOCK` は送らない。

## Testing Strategy

- **SDK の単体テスト**（`devices/mdmcommands_test.go`）
  - `NewPassword` が nil のとき `commandParam` に `newPassword` が無い（6.2）
  - `NewPassword` が空文字列を指すとき `"newPassword":""` が送られる（6.1）
  - `NewPassword` が値を指すとき、その値が送られる（6.3）
  - 既存の「エラーの文言にパスワードの値が無い」テストを、ポインタの書き方に直す（#68 の Req 2.8 を保つ）
- **livetest の純粋関数のテスト**（認証情報なしで `go test -tags livetest ./livetest -run 'TestParseMacConfig|TestMatchUDID|TestReadMacPassword|TestMacCommandInput'`）
  - `TestParseMacConfig`: 3 種それぞれの正しい組み合わせ、`DEVICE_LOCK`・未知の種別・空、シリアルの空・カンマ・空白、
    UDID の空・23 桁・33 桁・16 進以外、アーキテクチャの不正値、種別とアーキテクチャの不一致、パスワード系で操作が無い・不正・
    ファイルが無い・キーの種類がある、`ROTATE_FILE_VAULT_KEY` でキーの種類が無い・不正・操作がある。エラーの文言に UDID が無い
  - `TestMatchUDID`: 32 桁（ハイフンあり・なし）で一致、24 桁で一致、大文字と小文字の違いで一致、空白入りで一致、不一致、
    `want` が不正、`got` が空・不正、文言に値が無い（架空の値を使う）。`udidShape` の例
  - `TestReadMacPassword`（`t.TempDir()`）: 正しい値、末尾の `\n` と `\r\n` を除く、権限 644・640、空、記号・空白・非 ASCII を含む、
    ファイルが無い、ディレクトリ、文言に値が無い
  - `TestMacCommandInput`: `set` / `clear` / ローテーションの `Params`、どれも `Password` が空
- **livetest（実機）**: `TestMdmCommand_MacFollowUp`（送信なし）を、送信の前に必ず実行する。`TestMdmCommand_Mac` は Task 6 で、
  許可を取ってから 1 回ずつ
- **Reviewer の確認**: `sendLiveCommand` の差分（既存の分岐が変わらず、`DEVICE_LOCK` が `default` に残る）、`checkMacTarget` の確認 1〜5・7〜9（監視下で止めないこと）、
  ログにパスワード・UDID の値が出ないこと
- **全体**: `go build ./...` / `go vet ./...` / `go test -race ./...` / `golangci-lint run`（v1.64.8）/ `go vet -tags livetest ./livetest` / `gofmt -l`

新規テストは一度失敗することを確かめてから実装で通す（Red → Green）。

## Rollout / 並行開発

- 親セッションが #76 で `livetest/mdmcommands_live_test.go`（消去の後の記録）を変えている。実装は #76 のマージ後の
  `main` から作る（NFR 2.1）。5 段目の関数は新しいファイルに置き、既存のファイルの変更は `sendLiveCommand` の分岐 1 つにする。
- SDK の型の変更（Req 6）は v0.16.0 のリリースの前に入れる。ユーザーは「まだリリースしない」と決めている（2026-12-15）。
- 実機の確認（Task 6）は、Mac の用意ができ、ユーザーが許可したときに行う。実装 PR のマージまでに行えなければ、
  #68 と同じく、コードのレビューだけでマージし、実機の確認と docs の ✅ への更新は後の PR で行う。
