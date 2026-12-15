package devices

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hitoshiichikawa/apple-business-go/internal/testutil"
)

// 一覧の応答。実機（demo 2026-12-09）と同じ形で、未指定時の installedAppCount は null、
// DocC に無い modelName / osVersion / platform も null で返る。
const mdmDevicesListJSON = `{
  "data": [
    {
      "type": "mdmDevices", "id": "SER1",
      "attributes": {
        "serialNumber": "SER1", "deviceName": "iPhone 12", "productFamily": "PRODUCT_FAMILY_IPHONE",
        "enrolledUserId": "U1", "model": "iPhone13,2", "deviceCapacity": "64GB", "installedAppCount": 7,
        "modelName": null, "osVersion": null, "platform": null
      },
      "relationships": {"details": {"links": {"related": "https://example.invalid/v1/mdmDevices/SER1/details"}}}
    },
    {
      "type": "mdmDevices", "id": "SER2",
      "attributes": {
        "serialNumber": "SER2", "deviceName": "iPad", "productFamily": "PRODUCT_FAMILY_IPAD",
        "enrolledUserId": null, "model": "iPad13,1", "deviceCapacity": "128GB", "installedAppCount": null,
        "modelName": null, "osVersion": null, "platform": null
      }
    }
  ],
  "links": {"self": "https://example.invalid/v1/mdmDevices"},
  "meta": {"paging": {"limit": 100}}
}`

// 詳細の応答。API 2.9 の属性をすべて値ありで含む（installedApps は 2 件、うち 1 件は appName が null）。
const mdmDeviceDetailJSON = `{
  "data": {
    "type": "mdmDeviceDetails", "id": "SER1",
    "attributes": {
      "serialNumber": "SER1", "deviceName": "iPhone", "deviceModel": "iPhone", "osVersion": "26.1",
      "platform": "iPhone13,2", "storageFreeCapacity": 43, "storageTotalCapacity": 64,
      "udid": "00008101-000000000000001E", "buildVersion": "23B85",
      "isSupervised": true, "isAppleSilicon": true, "isMultiUser": true,
      "isSystemIntegrityProtectionEnabled": true, "isUserApprovedMdm": true, "isDeclarativeManagementEnabled": true,
      "lastEnrollment": "2026-10-03T08:45:49.8727721Z",
      "deviceCapacityInBytes": 64000000000, "availableDeviceCapacityInBytes": 43000000000,
      "installedApps": [
        {"bundleId": "com.example.notes", "appName": "Notes", "appVersion": "2.5.1", "installState": "INSTALLED", "updateAvailable": true},
        {"bundleId": "com.example.inhouse", "appName": null, "appVersion": "1.0"}
      ]
    }
  },
  "links": {"self": "https://example.invalid/v1/mdmDevices/SER1/details"}
}`

// 詳細の応答。実機（demo 2026-12-09）で観測した null（installedApps / isAppleSilicon / meid）を含む。
const mdmDeviceDetailNullsJSON = `{
  "data": {
    "type": "mdmDeviceDetails", "id": "SER1",
    "attributes": {
      "serialNumber": "SER1", "meid": null, "installedApps": null, "isAppleSilicon": null,
      "isSupervised": true, "lastEnrollment": "2026-10-03T08:45:49.8727721Z"
    }
  },
  "links": {"self": "https://example.invalid/v1/mdmDevices/SER1/details"}
}`

// rawJSONHandler は path が一致する GET に body をそのまま返し、受け取ったクエリを記録する。
func rawJSONHandler(t *testing.T, path, body string, gotQuery *url.Values) http.Handler {
	t.Helper()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.EscapedPath() != path {
			http.Error(w, "unexpected "+r.Method+" "+r.URL.EscapedPath(), http.StatusNotFound)
			return
		}
		if gotQuery != nil {
			*gotQuery = r.URL.Query()
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	})
}

func TestListMdmDevicesDecodesAPI29Attributes(t *testing.T) {
	c := testutil.NewClient(t, rawJSONHandler(t, "/v1/mdmDevices", mdmDevicesListJSON, nil))

	got, err := New(c).ListMdmDevices(context.Background(), nil)

	if err != nil {
		t.Fatal(err)
	}
	want := []MdmDeviceAttributes{
		{SerialNumber: "SER1", DeviceName: "iPhone 12", ProductFamily: MdmDeviceProductFamilyIPhone, EnrolledUserID: "U1",
			Model: "iPhone13,2", DeviceCapacity: "64GB", InstalledAppCount: 7},
		// null の installedAppCount（fields[mdmDevices] で要求していない）はゼロ値になる。
		{SerialNumber: "SER2", DeviceName: "iPad", ProductFamily: MdmDeviceProductFamilyIPad,
			Model: "iPad13,1", DeviceCapacity: "128GB"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d devices, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Attributes != want[i] {
			t.Errorf("device %d:\n got: %+v\nwant: %+v", i, got[i].Attributes, want[i])
		}
	}
}

func TestMdmDeviceDetailsDecodesAPI29Attributes(t *testing.T) {
	c := testutil.NewClient(t, rawJSONHandler(t, "/v1/mdmDevices/SER1/details", mdmDeviceDetailJSON, nil))

	got, err := New(c).MdmDeviceDetails(context.Background(), "SER1")

	if err != nil {
		t.Fatal(err)
	}
	a := got.Attributes
	want := MdmDeviceDetailAttributes{
		SerialNumber: "SER1", DeviceName: "iPhone", DeviceModel: "iPhone", OSVersion: "26.1", Platform: "iPhone13,2",
		StorageFreeCapacity: 43, StorageTotalCapacity: 64,
		UDID: "00008101-000000000000001E", BuildVersion: "23B85",
		IsSupervised: true, IsAppleSilicon: true, IsMultiUser: true,
		IsSystemIntegrityProtectionEnabled: true, IsUserApprovedMdm: true, IsDeclarativeManagementEnabled: true,
		LastEnrollment:        "2026-10-03T08:45:49.8727721Z",
		DeviceCapacityInBytes: 64000000000, AvailableDeviceCapacityInBytes: 43000000000,
		InstalledApps: []InstalledApp{
			{BundleID: "com.example.notes", AppName: "Notes", AppVersion: "2.5.1", InstallState: "INSTALLED", UpdateAvailable: true},
			{BundleID: "com.example.inhouse", AppVersion: "1.0"}, // appName が null（カスタム／社内アプリ）
		},
	}
	if !reflect.DeepEqual(a, want) {
		t.Fatalf("attributes mismatch\n got: %+v\nwant: %+v", a, want)
	}
}

func TestMdmDeviceDetailsDecodesNullsAsZeroValues(t *testing.T) {
	c := testutil.NewClient(t, rawJSONHandler(t, "/v1/mdmDevices/SER1/details", mdmDeviceDetailNullsJSON, nil))

	got, err := New(c).MdmDeviceDetails(context.Background(), "SER1")

	if err != nil {
		t.Fatal(err)
	}
	a := got.Attributes
	if a.InstalledApps != nil || a.IsAppleSilicon || a.MEID != nil || !a.IsSupervised {
		t.Fatalf("unexpected: %+v", a)
	}
}

func TestMdmDeviceDetailsWithInstalledAppsRequestsEveryField(t *testing.T) {
	var gotQuery url.Values
	c := testutil.NewClient(t, rawJSONHandler(t, "/v1/mdmDevices/SER%2F1/details", mdmDeviceDetailJSON, &gotQuery))

	got, err := New(c).MdmDeviceDetailsWithInstalledApps(context.Background(), "SER/1")

	if err != nil {
		t.Fatal(err)
	}
	if len(got.Attributes.InstalledApps) != 2 {
		t.Fatalf("installedApps: %+v", got.Attributes.InstalledApps)
	}
	fields := strings.Split(gotQuery.Get("fields[mdmDeviceDetails]"), ",")
	if !reflect.DeepEqual(fields, mdmDeviceDetailFields) {
		t.Fatalf("fields[mdmDeviceDetails] = %v\nwant %v", fields, mdmDeviceDetailFields)
	}
	if len(gotQuery) != 1 {
		t.Fatalf("unexpected query: %v", gotQuery)
	}
}

// fields を指定すると、指定した属性だけが返る（実機 demo 2026-12-09）。SDK が送る属性一覧に
// 構造体の属性が欠けていると、その属性が黙って返らなくなるため、json タグとの一致を確かめる。
func TestMdmDeviceFieldListsCoverEveryAttribute(t *testing.T) {
	for _, tc := range []struct {
		name   string
		typ    reflect.Type
		fields []string
	}{
		{"mdmDevices", reflect.TypeOf(MdmDeviceAttributes{}), mdmDeviceFields},
		{"mdmDeviceDetails", reflect.TypeOf(MdmDeviceDetailAttributes{}), mdmDeviceDetailFields},
	} {
		t.Run(tc.name, func(t *testing.T) {
			listed := map[string]bool{}
			for _, f := range tc.fields {
				listed[f] = true
			}
			for i := 0; i < tc.typ.NumField(); i++ {
				tag := strings.Split(tc.typ.Field(i).Tag.Get("json"), ",")[0]
				if !listed[tag] {
					t.Errorf("attribute %q is missing from fields[%s]", tag, tc.name)
				}
			}
		})
	}
}

func TestMdmDeviceFilterQueryZeroValue(t *testing.T) {
	q := MdmDeviceFilter{}.Query(nil)
	if q == nil || len(q) != 0 {
		t.Fatalf("zero filter should give empty, non-nil values: %v", q)
	}
}

func TestMdmDeviceFilterQueryAllFields(t *testing.T) {
	jst := time.FixedZone("JST", 9*60*60)
	f := MdmDeviceFilter{
		SerialNumbers:      []string{"SER1", "", "SER2"},
		DeviceNames:        []string{"iPhone 12"},
		ProductFamilies:    []string{MdmDeviceProductFamilyIPhone, MdmDeviceProductFamilyIPad},
		ModelNames:         []string{"iPhone 12"},
		Models:             []string{"iPhone13,2"},
		OSVersion:          VersionFilter{Equal: []string{"26.1", "", "26.2"}, GTE: "18.0", LT: "27"},
		OSVersionIsRelease: FilterTrue,
		Platforms:          []string{PlatformIOS},
		DeviceCapacities:   []string{"64GB", "128GB"},
		EnrollmentTypes:    []string{EnrollmentTypeORGO, EnrollmentTypeBYOD},
		UDIDs:              []string{"00008101-000000000000001E"},
		BuildVersions:      []string{"23B85"},

		IsSupervised:                       FilterTrue,
		IsAppleSilicon:                     FilterFalse,
		IsMultiUser:                        FilterFalse,
		IsSystemIntegrityProtectionEnabled: FilterTrue,
		IsFirewallEnabled:                  FilterTrue,
		IsFileVaultEnabled:                 FilterFalse,

		LastCheckIn:    TimeFilter{GTE: time.Date(2026, 12, 1, 9, 0, 0, 0, jst)}, // UTC に変換して送る
		LastEnrollment: TimeFilter{Equal: []time.Time{time.Date(2026, 10, 3, 8, 45, 49, 0, time.UTC)}, LT: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)},

		AvailableDeviceCapacityInBytes: CapacityFilter{LT: 10_000_000_000},
		DeviceCapacityInBytes:          CapacityFilter{Equal: []int64{64_000_000_000, 0, 128_000_000_000}, GTE: 64_000_000_000, LTE: 256_000_000_000},

		BundleIDs:  []string{"com.example.notes"},
		AppNames:   []string{"Notes"},
		AppVersion: VersionFilter{GT: "1.0", LTE: "2.5"},
	}
	want := url.Values{
		"filter[serialNumber]":                       {"SER1,SER2"},
		"filter[deviceName]":                         {"iPhone 12"},
		"filter[productFamily]":                      {"PRODUCT_FAMILY_IPHONE,PRODUCT_FAMILY_IPAD"},
		"filter[modelName]":                          {"iPhone 12"},
		"filter[model]":                              {"iPhone13,2"},
		"filter[osVersion]":                          {"26.1,26.2"},
		"filter[osVersion][GTE]":                     {"18.0"},
		"filter[osVersion][LT]":                      {"27"},
		"filter[osVersionIsRelease]":                 {"true"},
		"filter[platform]":                           {"PLATFORM_IOS"},
		"filter[deviceCapacity]":                     {"64GB,128GB"},
		"filter[enrollmentType]":                     {"ORGO,BYOD"},
		"filter[udid]":                               {"00008101-000000000000001E"},
		"filter[buildVersion]":                       {"23B85"},
		"filter[isSupervised]":                       {"true"},
		"filter[isAppleSilicon]":                     {"false"},
		"filter[isMultiUser]":                        {"false"},
		"filter[isSystemIntegrityProtectionEnabled]": {"true"},
		"filter[isFirewallEnabled]":                  {"true"},
		"filter[isFileVaultEnabled]":                 {"false"},
		"filter[lastCheckIn][GTE]":                   {"2026-12-01T00:00:00Z"},
		"filter[lastEnrollment]":                     {"2026-10-03T08:45:49Z"},
		"filter[lastEnrollment][LT]":                 {"2026-11-01T00:00:00Z"},
		"filter[availableDeviceCapacityInBytes][LT]": {"10000000000"},
		"filter[deviceCapacityInBytes]":              {"64000000000,128000000000"},
		"filter[deviceCapacityInBytes][GTE]":         {"64000000000"},
		"filter[deviceCapacityInBytes][LTE]":         {"256000000000"},
		"filter[bundleId]":                           {"com.example.notes"},
		"filter[appName]":                            {"Notes"},
		"filter[appVersion][GT]":                     {"1.0"},
		"filter[appVersion][LTE]":                    {"2.5"},
	}
	if got := f.Query(nil); !reflect.DeepEqual(got, want) {
		t.Fatalf("Query mismatch\n got: %v\nwant: %v", got, want)
	}
}

// 範囲指定の型は、空文字列・ゼロ値・空の BoolFilter を送らない。
func TestMdmDeviceFilterQueryOmitsEmptyRangeAndBoolValues(t *testing.T) {
	f := MdmDeviceFilter{
		OSVersion:             VersionFilter{Equal: []string{""}},
		AppVersion:            VersionFilter{},
		DeviceCapacityInBytes: CapacityFilter{Equal: []int64{0}},
		LastCheckIn:           TimeFilter{Equal: []time.Time{{}}},
		IsSupervised:          "",
	}
	if q := f.Query(nil); len(q) != 0 {
		t.Fatalf("expected no parameters, got %v", q)
	}
}

func TestMdmDeviceFilterQueryKeepsBaseUnmodified(t *testing.T) {
	base := url.Values{"limit": {"100"}, "filter[platform]": {"PLATFORM_MACOS"}, "filter[udid]": {"KEEP"}}
	snapshot := url.Values{"limit": {"100"}, "filter[platform]": {"PLATFORM_MACOS"}, "filter[udid]": {"KEEP"}}

	got := MdmDeviceFilter{Platforms: []string{PlatformIOS}}.Query(base)

	if !reflect.DeepEqual(base, snapshot) {
		t.Fatalf("base was modified: %v", base)
	}
	want := url.Values{"limit": {"100"}, "filter[platform]": {"PLATFORM_IOS"}, "filter[udid]": {"KEEP"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Query mismatch\n got: %v\nwant: %v", got, want)
	}
}

func TestMdmDeviceFilterIncludeInstalledAppCount(t *testing.T) {
	const key = "fields[mdmDevices]"
	for _, tc := range []struct {
		name string
		base url.Values
		want string
	}{
		{"without fields in base requests every documented field", nil, strings.Join(mdmDeviceFields, ",")},
		{"appends to fields in base", url.Values{key: {"serialNumber,model"}}, "serialNumber,model,installedAppCount"},
		{"keeps fields in base that already list it", url.Values{key: {"installedAppCount,serialNumber"}}, "installedAppCount,serialNumber"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := MdmDeviceFilter{IncludeInstalledAppCount: true}.Query(tc.base)
			if got.Get(key) != tc.want {
				t.Fatalf("%s = %q, want %q", key, got.Get(key), tc.want)
			}
		})
	}
}

func TestListMdmDevicesFilteredSendsFilterQuery(t *testing.T) {
	var gotQuery url.Values
	c := testutil.NewClient(t, rawJSONHandler(t, "/v1/mdmDevices", mdmDevicesListJSON, &gotQuery))
	q := url.Values{"limit": {"1000"}}

	got, err := New(c).ListMdmDevicesFiltered(context.Background(), MdmDeviceFilter{
		ProductFamilies:          []string{MdmDeviceProductFamilyIPhone},
		IsSupervised:             FilterTrue,
		IncludeInstalledAppCount: true,
	}, q)

	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Attributes.InstalledAppCount != 7 {
		t.Fatalf("unexpected: %+v", got)
	}
	for k, v := range map[string]string{
		"limit":                 "1000",
		"filter[productFamily]": "PRODUCT_FAMILY_IPHONE",
		"filter[isSupervised]":  "true",
		"fields[mdmDevices]":    strings.Join(mdmDeviceFields, ","),
	} {
		if gotQuery.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, gotQuery.Get(k), v)
		}
	}
	if len(q) != 1 || q.Get("limit") != "1000" {
		t.Errorf("q was modified: %v", q)
	}
}
