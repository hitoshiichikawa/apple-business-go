# livetest — 実テナントに対する応答期待の網羅検証

Apple Business API の応答（成功・エラーコード）を、実テナントに対して確認する検証テストです。
`//go:build livetest` タグが付いているため、通常の `go build ./...` / `go test ./...` / CI からは
除外され、ネットワークにも触れません。

## 実行

```bash
export AXM_CLIENT_ID="BUSINESSAPI.xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
export AXM_KEY_ID="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
export AXM_PRIVATE_KEY_PATH="$HOME/.config/apple-business/<tenant>/private-key.pem"
# 任意: AXM_TEAM_ID / AXM_SCOPE / AXM_BASE_URL / AXM_TOKEN_URL

go test -tags livetest ./livetest -v
```

`AXM_CLIENT_ID` が未設定なら、各テストは `t.Skip` で自動的にスキップします。

## ⚠️ 実組織への書き込み

読み取りに加えて、テスト用の **Configuration / Blueprint / MDM サーバ / Webhook を作成・削除**します。
後始末は `t.Cleanup` で必ず行いますが、実行は影響の少ないテナント（例: 検証用）で行ってください。
デバイスへの割り当てや、既存リソースの変更はしません。トークン・秘密鍵は出力しません。

## 検証内容

| テスト | 確認する応答 |
|---|---|
| `TestAuth_AccessTokenSucceeds` | トークン取得が成功する |
| `TestReads_SucceedOrPermission403` | 各読み取り（devices / orgDevices の絞り込み（API 2.7。`filter[status]` / `filter[serialNumber]`（1 値・カンマ区切り 2 値） / `filter[productFamily]`（同じ・別のファミリ） / `filter[addedToOrgDateTime][GTE]`（1 台目の日時・10 年後で 0 台）で返った端末が条件を満たすこと） / activationLockStatus（API 2.5、観測値を記録） / mdmServers / mdmDevices / mdmDevices の絞り込み（API 2.9。`filter[serialNumber]` に `IncludeInstalledAppCount` を付けても他の属性が欠けないこと、`filter[productFamily]`（別のファミリ）・`filter[deviceCapacity]`（1 台目自身を含む）・`filter[lastCheckIn][GTE]`（10 年後で 0 台）で返った端末が条件を満たすこと） / `MdmDeviceDetailsWithInstalledApps`（API 2.9。既定の詳細と同じ属性が返ること） / users / userGroups / orgunits / apps / packages / configurations / blueprints / auditEvents（終了日時をゼロ値にした `ListRange`、`filter[type]` に API 2.6 の新種別を渡す読み取りを含む））が成功する（権限 403 はログのみ） |
| `TestGet_BogusID_IsNotFound` | 存在しない id の取得が 404（`IsNotFound`）。configurations / blueprints / activationLockStatus（存在しないシリアル） |
| `TestBlueprintCreate_Validation` | メンバー無しの作成 → 409 `MISSING_MEMBERS`／リソース無しの作成 → 409 `MISSING_RESOURCES` |
| `TestBlueprintRelationships` | `AddTo`/`RemoveFrom`(apps) 成功、`Replace`(apps / configurations) → 403 `FORBIDDEN_ERROR`（REPLACE 非対応）。`Replace`(orgDevices / packages) は結果を記録のみ |
| `TestMdmServer_CertAlgorithm` | EC 証明書 → 400 `PARAMETER_ERROR.INVALID`、RSA 証明書 → Create/Get/Update/Delete 成功 |
| `TestWebhook_Lifecycle` | Webhook（API 2.8）の作成 → 取得 → 更新 → ping → 配信一覧 → 再配信 → 削除（削除後の取得は 404）。URL は名前解決できない `.invalid` ドメインで、通知は外部に届かない。配信の状態と、作成・更新・削除の監査イベントの `eventData` は記録のみ。ping のイベントの `payload` が `webhooks.ParseNotification` で読めることも確認する |

「記録のみ」の項目（メンバー系関連への REPLACE、packages への REPLACE、mdmDevices の `filter[isSupervised]` の true / false と `filter[model]` にモデル識別子を渡したときの件数）は、Apple の挙動が未確認のため
`t.Logf` で観測結果を出すだけで、成否は判定しません（`-v` で確認）。

関連: [#44](https://github.com/hitoshiichikawa/apple-business-go/issues/44)
