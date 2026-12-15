# 実装メモ: デバイス管理コマンド（#68）

実機での観測値（tasks.md 8.1 / 8.2）。design.md「DocC で確定しなかった点の扱い」の番号で書く。
対象端末のシリアル・IMEI と、実行 ID の実値はここに書かない。

## 8.1 1〜3 段目（✅ demo, 2026-12-15 18:41〜18:43 JST）

実行したテスト（いずれも PASS）:

| 段 | テスト | 環境変数 | 結果 |
|---|---|---|---|
| 1 | `TestMdmCommandExecution_BogusID_IsNotFound` | なし | 404（`IsNotFound`） |
| — | `TestMdmCommand_UnknownSerial` / `_LostModeCycle` / `_Destructive` | `AXM_LIVETEST_MDM_COMMANDS` なし | 3 つとも送らずに Skip（送信の入口の確認） |
| — | `TestMdmCommand_DestructiveFollowUp` | `AXM_LIVETEST_DESTRUCTIVE_SERIAL` のみ | 読み取りのみ。監視下・紛失モードでない・ロック種別 `NONE`・IMEI 1 件 |
| 2 | `TestMdmCommand_UnknownSerial` | `AXM_LIVETEST_MDM_COMMANDS=1` | 下の点 3・7 |
| 3 | `TestMdmCommand_LostModeCycle` | ＋ `AXM_LIVETEST_LOST_MODE_SERIAL`（監視下の iPhone SE 第 3 世代、iOS 26.6.1） | 34 秒で完了。後始末は動かなかった（解除を本体で確認できたため） |

紛失モードの 3 コマンドの記録（時刻は UTC。端末の応答までの時間は `respondedAtDateTime` − `createdDateTime`）:

| コマンド | POST の応答 | 取得の `statusSummary` | 端末ごとの `status` | 応答までの時間 |
|---|---|---|---|---|
| `ENABLE_LOST_MODE` | `devicesAccepted=1 devicesRejected=0 channel=DEVICE` | `total=1 pending=0 acknowledged=1 error=0` | `ACKNOWLEDGED` | 約 1.8 秒 |
| `PLAY_LOST_MODE_SOUND` | 同上 | 同上 | `ACKNOWLEDGED` | 約 1.7 秒 |
| `DISABLE_LOST_MODE` | 同上 | 同上 | `ACKNOWLEDGED` | 約 1.7 秒 |

解除の直後、端末の詳細の `lostModeStatus` は `DISABLED` だった。`errorChain` はどれにも無かった。

### 確定しなかった点への答え

| # | 点 | 観測 | 残る ❓ |
|---|---|---|---|
| 1 | `channel` の値 | POST の応答は `DEVICE`（送った値）。GET の応答は小文字の `device` | ほかの値 |
| 2 | 実行全体の `error` | 記録した 7 回の応答（POST 4・GET 3）すべてで空 | 空でなくなる条件と意味 |
| 3 | 拒否・オフラインの端末の数え方 | 全対象が拒否されると、実行そのものが作られない（ID が空。点 7） | 受け付けと拒否が混ざったとき。オフラインの端末 |
| 4 | `perDeviceStatus[].status` の値 | `ACKNOWLEDGED`（すべて大文字）。DocC の例の `Acknowledged` と異なる | `ERROR` などほかの値。応答前の端末が `perDeviceStatus` に現れるか（今回は応答が速く、観測できなかった） |
| 7 | 全対象が拒否されたときの応答 | 組織に無いシリアル 1 件: エラーではなく成功の応答（2xx）。`devicesAccepted=0 devicesRejected=1`、実行 ID は空、`createdDateTime` と `statusSummary` は無い | 状態コードの値（201 か）は記録していない。ほかの理由（BYOD、紛失モード中など）で拒否されたとき |
| 11 | 端末名の変更の反映 | 2026-12-12 の変更が、2026-12-15 には詳細の `deviceName` に出ていた。一覧の `deviceName` は機種名のまま | 反映までの時間（18 分〜約 3 日のどこか） |
| 13 | 紛失モードでない端末への `DISABLE_LOST_MODE` | 観測なし（後始末が動かなかった） | 全部 |

点 2・3・4 の扱いは design の仮案のままで困らない。点 4 だけは、design の定数の値（`"Acknowledged"` / `"Error"`）が
実際の応答と一致しないため、#72 で `ACKNOWLEDGED` / `ERROR` に変えた（`ERROR` は未観測で、同じ表記と仮定）。

### そのほかの観測

- 実行 ID は小文字の UUID（`xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx`）。1 段目の存在しない ID も、この形に変えた（#72）。
- GET の応答の `devicesAccepted` / `devicesRejected` は 0（DocC の取得の例には無い）。
- `createdDateTime` の小数秒は 2 桁（`…T09:43:01.63Z`）、`respondedAtDateTime` は 3 桁だった。桁数は一定でない。
- オンラインの端末は約 2 秒で応答した。プッシュで届いているとみられ、1 時間ごとのチェックインを待たない。
- 429 による待ち（`Retry-After: 60`）は無かった。紛失モードの各段階は、待機の間隔（10 秒）とほぼ同じ約 11 秒で進んだ。

## 8.2 4 段目

未実施。送信のたびにユーザーの許可を取ってから行う。
