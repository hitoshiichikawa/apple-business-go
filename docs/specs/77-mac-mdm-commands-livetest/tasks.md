# Tasks

Issue: [#77](https://github.com/hitoshiichikawa/apple-business-go/issues/77) / Design: [design.md](./design.md)

前提: 実装は #76（`livetest/mdmcommands_live_test.go` の消去の後の記録）のマージ後の `main` から始める（NFR 2.1）。
`livetest/mdmcommands_live_test.go` で変えるのは `sendLiveCommand` の分岐だけにする。コマンドの送信は Task 6 だけで、
実行のたびにユーザーの許可を取る。

- [ ] 1. `MdmCommandParams.NewPassword` を `*string` にする (P)
  - `devices/mdmcommands.go`: 型と doc コメント（nil は省略、空文字列を指すと `"newPassword": ""`、解除はデバイス管理プロトコルの仕様で、API が受け付けるかは文書に無い）
  - `devices/mdmcommands_test.go`: nil・空・値の 3 ケース。既存の `NewPassword` を使うテスト（パスワードの値がエラーの文言に出ない確認）をポインタの書き方に直す
  - `CHANGELOG.md` の Unreleased の #68 の項に、`NewPassword` の型を書き添える
  - _Requirements: 6.1, 6.2, 6.3, 6.4, NFR 1.1, NFR 1.3_
  - _Boundary: MdmCommands API, MdmCommands Tests_
- [ ] 2. 5 段目の設定・照合・パスワードファイルの純粋関数を追加する (P)
  - `livetest/mdmcommands_mac_live_test.go`（新規）に、環境変数の名前の定数、`macConfig`、`parseMacConfig`、`normalizeUDID` / `matchUDID` / `udidShape`、`readMacPassword` を置く
  - 表駆動テスト `TestParseMacConfig` / `TestMatchUDID` / `TestReadMacPassword`（認証情報なしで動く。UDID とパスワードは架空の値。エラーの文言に値が無いことも確かめる）
  - _Requirements: 1.3, 1.4, 1.5, 1.6, 1.7, 2.1, 2.2, 2.4, 2.11, 3.3, 3.4, 3.5, 3.6, 3.7, 3.10, 4.2, 4.4, 5.1_
  - _Boundary: Mac Livetest_
- [ ] 3. 5 段目の送信と記録を追加する
  - `macCommandInput` と `TestMacCommandInput`（`set` / `clear` / ローテーションの `Params`。どれも `Password` が空）
  - `checkMacTarget`（design の確認 2〜5・7〜9。監視下では止めない）、`logMacState`（項目を指定して出す。UDID・MAC アドレス・IMEI の値を出さない）
  - `livetest/mdmcommands_live_test.go` の `sendLiveCommand` に Mac の 3 種の分岐を足す（`parseMacConfig`、種別と送信先の一致、`Params.Password` が空、`checkMacTarget`）。既存の分岐と `DEVICE_LOCK` の拒否は変えない
  - `TestMdmCommand_Mac`（1 回の実行で 1 種類・1 操作。応答・推移・前後の端末の情報は記録のみ。不明なら再送せずに失敗。後始末は置かない。最後に人が端末で確かめることをログに出す）
  - `TestMdmCommand_MacFollowUp`（読み取りのみ。UDID の一致、アーキテクチャの一致、パスワードファイルの可否を、設定されていれば記録する）
  - 本タスクではコマンドを送らない（コードと `go vet -tags livetest ./livetest` まで）
  - _Requirements: 1.1, 1.2, 1.8, 1.9, 1.10, 1.11, 1.12, 2.3, 2.5, 2.6, 2.7, 2.8, 2.9, 2.10, 2.12, 2.13, 2.14, 3.1, 3.2, 3.7, 3.8, 3.9, 4.1, 4.3, 5.1, NFR 2.1_
  - _Depends: 1, 2_
- [ ] 4. `livetest/README.md` に 5 段目の節を書く
  - 表に 2 テストを足す。「テストから送れる種別」の文を 5 段目に合わせる
  - 5 段目: 環境変数の表、Mac の準備（BYOD でない登録とその確かめ方・消えて困るデータを入れない・FileVault を有効にする手順と鍵を預ける設定）、識別子を Mac の「システム情報」から書き写す手順（API の出力から写さない理由）、アーキテクチャの見分け方、パスワードの保管（パスワード管理ツールと権限 600 のファイル、`echo` で書かない）、手順 0〜3 と各手順の後に端末で確かめること、解除できなかったときの扱い、結果が不明なときの確かめ方、`-run` の末尾の `$`
  - `DEVICE_LOCK` を送らない理由と、送れるようにする前に確かめること（design の「`DEVICE_LOCK` の扱い」）
  - 実機のシリアル・UDID・パスワード・復旧キーの値を書かない
  - _Requirements: 5.2, 7.1, 7.3_
  - _Depends: 3_
- [ ] 5. 全体の検証
  - `go build ./...` / `go vet ./...` / `go test -race ./...` / `go run github.com/golangci/golangci-lint/cmd/golangci-lint@v1.64.8 run` / `go vet -tags livetest ./livetest` / `gofmt -l` が差分なし
  - `go test -tags livetest ./livetest -run 'TestParseMacConfig|TestMatchUDID|TestReadMacPassword|TestMacCommandInput|TestClassifyMdmSend|TestMatchIMEI'` が認証情報なしで通る
  - `git diff origin/main -- livetest/mdmcommands_live_test.go` が `sendLiveCommand` の分岐だけ。`go.mod` に新規依存が無い
  - _Requirements: 1.12, NFR 1.1, NFR 1.2_
- [ ]* 6. 用意した Mac で確かめ、結果を文書に反映する
  - Mac の用意ができてから行う。実装 PR のマージまでにできなければ、後の PR で行う（PR 本文の確認事項に「未実施」と書く）
  - 手順 0（送信なし）: `TestMdmCommand_MacFollowUp` で UDID の一致（ハードウェア UUID → だめならプロビジョニング UDID）、監視下（記録のみ）、FileVault、ロックの状態、パスワードファイルを見る。一致しなければ送らずに止める
  - **送信のたびに、ユーザーの許可を取る**（シリアル、種別、操作、時間帯）。順序は design の「実行の手順」: パスワードの設定 → 端末で確かめる → 改めて許可を取って解除 → 端末で確かめる →（試すと決めたら）FileVault を有効にして手順 0 で確かめる → 改めて許可を取って復旧キーのローテーション（最後）
  - 観測値（確定しなかった点 1・3・5・6・8・11、端末ごとの `status`、応答までの時間）を `docs/specs/77-mac-mdm-commands-livetest/impl-notes.md` に記録する。実機のシリアル・UDID・パスワード・復旧キーの値は書かない
  - 確認できた挙動を docs（API リファレンス・データ型・SDK の doc コメント・`CHANGELOG.md`）の ✅（demo、日付）にする。`NewPassword` の doc コメントの解除についての文を結果に合わせる
  - 観測が design の仮案と食い違ったら、spec を書き換えずに PR 本文の「確認事項」に挙げる
  - _Requirements: 1.9, 1.10, 2.12, 2.13, 6.4, 7.2, 7.3_
  - _Depends: 4, 5_
