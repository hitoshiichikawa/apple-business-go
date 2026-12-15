# Requirements Document

Issue: [#77](https://github.com/hitoshiichikawa/apple-business-go/issues/77)

## Introduction

Apple Business API 2.9 のデバイス管理コマンドは #68 で実装した。iPhone 向けの 5 種は 2026-12-15 に demo テナントで
確かめた（#72 / #74）。Mac 向けの 4 種（`DEVICE_LOCK` / `SET_RECOVERY_LOCK` / `ROTATE_FILE_VAULT_KEY` /
`SET_FIRMWARE_PASSWORD`）は、SDK から送れるが、実機で確かめていない。#68 では Mac を用意しなかったため、
livetest はこの 4 種を送らない（#68 の Req 8.17）。

ユーザーの決定（2026-12-15、親セッションでの発言）: Mac のテスト機を用意する。これは段を設計に加えることへの同意で、
コマンドの送信の許可ではない。送信は Mac の用意ができた後、実行のたびにユーザーの許可を取る。

用意する Mac（2026-12-16 のユーザーの回答）: Apple シリコン、macOS 26、消えて困るデータは無い、FileVault はオフ、
demo テナントへの登録は手動（自動デバイス登録ではない）、リカバリロックもファームウェアパスワードも未設定。
手動の登録では監視下でない見込み（❓）で、Apple のデバイス管理プロトコルは 4 種に監視下を求めない（📄）。
そのため、監視下かどうかを送信の条件にしない（Requirement 2.7）。影響の詳細は design.md の「用意する Mac」。

本書は、livetest に Mac 1 台だけを対象にする 5 段目を加える要件を定める。5 段目は #68 の Req 8.17 のうち
`SET_RECOVERY_LOCK` / `ROTATE_FILE_VAULT_KEY` / `SET_FIRMWARE_PASSWORD` の 3 種について、本書の条件を満たす場合に
限って送信を認める。`DEVICE_LOCK` は、本書でも送らない（Requirement 5）。#68 の spec は書き換えない。

対象の Mac は、シリアルと、人が Mac の画面から書き写した識別子の両方で照合する。iPhone の 4 段目（#68 の Req 8）の
シリアル＋IMEI に当たる。Mac には IMEI が無いので、API の端末の詳細にある `udid` を使う。

仕様の出所は [api-doc の表記](../../apple-business-api-reference.md)に従い、✅ 実機確認済み /
📄 DocC 確認済み / ❓ 推測 で区別する。本書の要件は 📄 の範囲で書き、❓ の点は Open Questions に置く。

用語:

- **5 段目**: 本書で加える、Mac 1 台にコマンドを送る livetest の段
- **対象 UDID**: 人が Mac の「システム情報」から書き写して、環境変数で渡す識別子
- **アーキテクチャの宣言**: 人が Mac の「この Mac について」で見て、環境変数で渡す値（Apple シリコンか Intel か）
- **パスワードファイル**: テストで設定・解除するパスワードを 1 つだけ書いた、リポジトリの外のファイル
- **パスワード系の種別**: `SET_RECOVERY_LOCK` と `SET_FIRMWARE_PASSWORD`

## Requirements

### Requirement 1: 5 段目の有効化と送れる範囲

**Objective:** As a メンテナ, I want 用意した Mac 1 台に限って、Mac 向けのコマンドを 1 回に 1 種類ずつ送れること, so that Mac 向けのコマンドの応答と端末の挙動を、テナントの他の端末を巻き込まずに確かめられる

#### Acceptance Criteria

1. Where コマンド送信を許可する環境変数（#68 の Req 6）、Mac のコマンド種別を指定する環境変数、対象シリアルを指定する環境変数、対象 UDID を指定する環境変数、アーキテクチャの宣言の環境変数の 5 つと、種別ごとの環境変数（Requirement 3 / 4）が設定されている場合, the livetest Suite shall 指定された 1 種類のコマンドだけを、その Mac 1 台に 1 回だけ送る
2. Where Mac のコマンド種別を指定する環境変数が設定されていない場合, the livetest Suite shall `SET_RECOVERY_LOCK` / `ROTATE_FILE_VAULT_KEY` / `SET_FIRMWARE_PASSWORD` を送らない
3. If Mac のコマンド種別を指定する環境変数の値が `SET_RECOVERY_LOCK` / `ROTATE_FILE_VAULT_KEY` / `SET_FIRMWARE_PASSWORD` のどれでもないとき（`DEVICE_LOCK` を含む）, the livetest Suite shall コマンドを送らずにテストを失敗させる
4. If 対象シリアルが空、複数（カンマ区切り）、または空白を含むとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
5. If アーキテクチャの宣言の値が、Apple シリコンを表す値でも Intel を表す値でもないとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
6. If 種別が `SET_RECOVERY_LOCK` で、アーキテクチャの宣言が Apple シリコンでないとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
7. If 種別が `SET_FIRMWARE_PASSWORD` で、アーキテクチャの宣言が Intel でないとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
8. If Mac のコマンドが受け付けられたか不明なとき（5xx のエラー応答、応答を受け取れない、応答を解析できない）, the livetest Suite shall 再送せずにテストを失敗させる
9. When Mac のコマンドを送ったとき（1.8 の場合を除く）, the livetest Suite shall 実行の応答（受付数・拒否数、またはエラーのステータスとコード）、待機中に取得した `statusSummary` の推移、端末ごとの `status` と `errorChain` を記録し、成否を判定しない
10. When Mac のコマンドの記録を終えたとき, the livetest Suite shall 送信前と送信後の端末の詳細（端末名・OS の版・Apple シリコンか・FileVault が有効か・監視下か・ロックの状態・紛失モードの状態・最終チェックイン日時）を記録し、成否を判定しない
11. The livetest Suite shall Mac 向けのコマンドを、iPhone の 4 段目（#68 の Req 8）の環境変数では送らない
12. The livetest Suite shall 1〜4 段目（#68 の Req 6 / 8）で送る種別と、送る条件を変えない

### Requirement 2: 対象 Mac の照合（送信前の確認）

**Objective:** As a メンテナ, I want 送信の直前に、対象の Mac がシリアルと書き写した識別子の両方で指定の 1 台と一致することを確かめられること, so that シリアルの打ち間違いで別の端末にコマンドを送らない

#### Acceptance Criteria

1. If 対象 UDID が、空白とハイフンを除いた後に 16 進数字 24 桁でも 32 桁でもないとき（空を含む）, the livetest Suite shall コマンドを送らずにテストを失敗させる
2. If 対象 UDID が、対象端末の詳細の `udid` と一致しないとき（どちらも空白とハイフンを除き、英字の大文字と小文字を区別せずに比べる）, the livetest Suite shall コマンドを送らずにテストを失敗させる
3. If 対象端末の情報（シリアルで絞り込んだ端末の一覧、端末の詳細）を取得できないか、一覧が 1 件でないか、取得した端末のシリアルが指定と一致しないとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
4. If 端末の詳細に `udid` が無いか、詳細の `udid` が 2.1 の形式に合わないとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
5. If 対象端末の製品ファミリが Mac でないとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
6. If アーキテクチャの宣言と、端末の詳細の「Apple シリコンか」が一致しないとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
7. The livetest Suite shall 対象端末が監視下かどうかを、送信を止める条件にしない（監視下かどうかは 1.10 で記録する）
8. If 対象端末のロックの状態がロック済みのとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
9. If 対象端末の紛失モードの状態が有効のとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
10. The livetest Suite shall 2.2〜2.6、2.8、2.9 と 4.3 の確認を、送信の直前にその時点の端末情報で行う
11. The livetest Suite shall UDID の値（対象 UDID と端末の詳細の `udid` の両方）を、ログ・失敗の文面・端末の記録に出力しない（出力するのは、一致したかどうか、形式が正しいかどうか、桁数とハイフンの位置だけ）
12. Where 対象シリアルが設定され、Mac のコマンド種別が設定されていない場合, the livetest Suite shall コマンドを送らずに、その端末の一覧・詳細（1.10 の項目）・アクティベーションロックの状態と、端末の詳細の `udid` の桁数とハイフンの位置を記録する
13. Where 対象シリアルと対象 UDID が設定され、Mac のコマンド種別が設定されていない場合, the livetest Suite shall 対象 UDID が端末の詳細の `udid` と一致するかを記録する
14. Where 対象シリアルとパスワードファイルが設定され、Mac のコマンド種別が設定されていない場合, the livetest Suite shall パスワードファイルが Requirement 3 の条件を満たすかどうか（満たさないときは理由）を、値を出さずに記録する

### Requirement 3: パスワード系の種別（`SET_RECOVERY_LOCK` / `SET_FIRMWARE_PASSWORD`）

**Objective:** As a メンテナ, I want テストで設定したパスワードを、値を漏らさずに設定し、元に戻せること, so that リカバリロックやファームウェアのパスワードで、テスト機を使えなくしない

#### Acceptance Criteria

1. Where パスワード系の種別で、パスワードの操作を指定する環境変数の値が「設定」の場合, the livetest Suite shall `newPassword` にパスワードファイルの値を入れ、`currentPassword` を送らない
2. Where パスワード系の種別で、パスワードの操作を指定する環境変数の値が「解除」の場合, the livetest Suite shall `currentPassword` にパスワードファイルの値を、`newPassword` に空文字列を入れて送る
3. If パスワード系の種別で、パスワードの操作を指定する環境変数の値が「設定」でも「解除」でもないとき（未設定を含む）, the livetest Suite shall コマンドを送らずにテストを失敗させる
4. If パスワード系の種別で、パスワードファイルを読めないとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
5. If パスワードファイルを、所有者以外（グループ・その他）が読み書きできる権限のとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
6. If パスワードファイルの値（末尾の改行 1 つを除く）が空か、半角の英字と数字以外の文字を含むとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
7. The livetest Suite shall パスワードの値を、ログ・失敗の文面・端末の記録に出力しない
8. If パスワード系の種別の送信がエラー応答になったとき, the livetest Suite shall ステータスとエラーコードだけを記録し、エラーの詳細の文面を出力しない
9. The livetest Suite shall `SET_FIRMWARE_PASSWORD` の `password` パラメータを送らない
10. If 種別が `ROTATE_FILE_VAULT_KEY` で、パスワードの操作またはパスワードファイルの環境変数が設定されているとき, the livetest Suite shall コマンドを送らずにテストを失敗させる

### Requirement 4: FileVault の復旧キーのローテーション（`ROTATE_FILE_VAULT_KEY`）

**Objective:** As a メンテナ, I want 文書に値の一覧が無い `keyType` を、限られた値で 1 回ずつ試せること, so that 復旧キーのローテーションの応答と、必要な `keyType` の値を確かめられる

#### Acceptance Criteria

1. When `ROTATE_FILE_VAULT_KEY` を送るとき, the livetest Suite shall `keyType` に、キーの種類を指定する環境変数の値をそのまま入れる
2. If 種別が `ROTATE_FILE_VAULT_KEY` で、キーの種類を指定する環境変数の値が `personal` でも `PERSONAL` でもないとき（未設定を含む）, the livetest Suite shall コマンドを送らずにテストを失敗させる
3. If 種別が `ROTATE_FILE_VAULT_KEY` で、対象端末の詳細の「FileVault が有効か」が真でないとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
4. If 種別が `ROTATE_FILE_VAULT_KEY` でなく、キーの種類を指定する環境変数が設定されているとき, the livetest Suite shall コマンドを送らずにテストを失敗させる

### Requirement 5: `DEVICE_LOCK` を送らないこと

**Objective:** As a メンテナ, I want 解除の手段を確かめられていない `DEVICE_LOCK` を、livetest から送れないこと, so that テスト機をロックしたまま戻せなくなる事故を防げる

#### Acceptance Criteria

1. The livetest Suite shall `DEVICE_LOCK` を、どの環境変数の組み合わせでも送らない
2. The livetest の README shall `DEVICE_LOCK` を送らない理由と、送れるようにする前に確かめること（API から送ったロックの解除の手段）を記載する

### Requirement 6: 空の新しいパスワードの送信（SDK）

**Objective:** As a SDK 利用者, I want `newPassword` に空文字列を明示して送れること, so that リカバリロックやファームウェアのパスワードの解除を試せる

#### Acceptance Criteria

1. Where 利用者が新しいパスワードに空文字列を明示した場合, the Devices Service shall `commandParam` に `newPassword` を空文字列として含めて送る
2. Where 利用者が新しいパスワードを指定しなかった場合, the Devices Service shall `commandParam` に `newPassword` のキーを含めない
3. Where 利用者が新しいパスワードに空でない値を指定した場合, the Devices Service shall その値を `newPassword` として送る
4. The 新しいパスワードの doc コメント shall 空文字列での解除は Apple のデバイス管理プロトコルの仕様であり、Apple Business API が受け付けるかは Apple の文書に無いこと（実機で確かめた場合はその結果）を記載する

### Requirement 7: ドキュメント

**Objective:** As a SDK 利用者・メンテナ, I want Mac 向けのコマンドの確からしさと、5 段目の手順が文書で分かること, so that 推測の仕様を事実と取り違えず、テスト機を安全に扱える

#### Acceptance Criteria

1. The livetest の README shall 5 段目の節に、Mac の準備（BYOD でない登録であることの確かめ方、`ROTATE_FILE_VAULT_KEY` を試すときに FileVault を有効にする手順を含む）、対象 UDID を API の出力からではなく Mac の画面から書き写す手順、送信なしの準備の確認、有効化方法、1 回に 1 種類ずつ実行する手順、パスワードの保管と元に戻す手順、端末での確かめ方、結果が不明なときの確かめ方を記載する
2. When 5 段目で挙動を確認できたとき, the 文書（API リファレンス・データ型・SDK の doc コメント）shall その挙動の出所マークを ✅（demo、日付）にする
3. The 文書・spec・Issue・PR・コミット shall 実機のシリアル・UDID・パスワード・復旧キーの値を含まない

## Non-Functional Requirements

### NFR 1: 互換性・依存

1. The 変更 shall リリース済みの版（v0.15.0 以前）の公開 API のシグネチャと挙動を変えない
2. The 変更 shall 新規の外部依存を追加しない
3. The 公開シンボルの doc コメント shall 英語で書く

### NFR 2: 並行開発との衝突回避

1. The 実装 shall #76 が `livetest/mdmcommands_live_test.go` に加える変更の後に作る

## Out of Scope

- `DEVICE_LOCK` の送信（Requirement 5。解除の手段を確かめた後に、別 Issue で扱う）
- Mac の消去（`ERASE_DEVICE`）。4 段目の送信前の確認は iPhone だけを通す（#68 の Req 8.8）
- Apple Vision Pro
- 2 台以上の Mac、Mac と iPhone を混ぜた送信
- パスワードの「変更」（`currentPassword` と空でない `newPassword` の両方を送る）。元に戻すのは「解除」で行う
- `SET_FIRMWARE_PASSWORD` の `password` パラメータの送信（意味が文書に無い）
- `keyType` の `institutional` などの、`personal` / `PERSONAL` 以外の値（デバイス管理プロトコルでは証明書が必要で、API に渡す項目が無い）
- 種別とアーキテクチャが合わない Mac への送信（Apple シリコンへの `SET_FIRMWARE_PASSWORD` など）の観測
- 端末での確認（recoveryOS・起動ディスクの選択画面・ターミナルでの操作）の自動化。人が行い、記録する
- SDK の送信前の検証の追加（種別とパラメータの組み合わせ、パスワードの文字種）。#68 の Non-Goals のまま

## Open Questions

DocC で確定しなかった点。設計の仮案と確かめる手段は [design.md](./design.md) の「確定しなかった点の扱い」。

1. Mac の端末の詳細の `udid` が、Mac の「システム情報」のどの識別子（ハードウェア UUID、Apple シリコンのプロビジョニング UDID）と一致するか。`udid` の形式（桁数・ハイフン・大文字小文字）
2. Mac の詳細で、`isAppleSilicon` / `isFileVaultEnabled` / `isSupervised` が null になることがあるか（SDK は null を false と読む）
3. Apple Business API が `newPassword` の空文字列を受け付け、パスワードを解除するか
4. `SET_FIRMWARE_PASSWORD` の `password`（"A password value."）の意味と、`newPassword` との使い分け
5. `ROTATE_FILE_VAULT_KEY` の `keyType` の値。省略したときの扱い
6. `ROTATE_FILE_VAULT_KEY` で、組み込みのデバイス管理サービスが、デバイス管理プロトコルで必須の FileVault のロック解除の情報（利用者のパスワードか現在の復旧キー）をどう用意するか。新しい復旧キーが Apple Business に預けられるか
7. API から送った `DEVICE_LOCK` の PIN（Apple Business のユーザーガイドでは、画面から Mac をロックすると 6 桁の PIN で、PIN は Apple Business の画面で見られる。API から送ったときの扱いは文書に無い）
8. Mac の端末ごとの `status` の値と、応答までの時間。パスワードの設定が、再起動の後に効くか
9. パスワードの値が、API のエラー応答の詳細の文面に含まれることがあるか（#68 の Security Considerations）
10. 監視下でない（手動で登録した）Mac に、API が 3 種を受け付け、端末が実行するか。手動の登録で、デバイス管理プロトコルが 3 種に求めるアクセス権（デバイスのロックとパスコードの削除）が端末に与えられているか
