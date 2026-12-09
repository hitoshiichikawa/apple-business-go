package devices

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hitoshiichikawa/apple-business-go/applebusiness"
)

// Values of an organization device's product family, as accepted by
// filter[productFamily] (Apple Business API 2.7+ / Apple School Manager API
// 1.8+). They use the same spelling as DeviceAttributes.ProductFamily, which
// differs from the upper-case MdmProductFamily* values used by device
// management services.
const (
	ProductFamilyMac     = "Mac"
	ProductFamilyIPhone  = "iPhone"
	ProductFamilyIPad    = "iPad"
	ProductFamilyIPod    = "iPod"
	ProductFamilyAppleTV = "AppleTV"
	ProductFamilyWatch   = "Watch"
	ProductFamilyVision  = "Vision"
)

// Values of an organization device's purchase source type, as accepted by
// filter[purchaseSourceType].
const (
	PurchaseSourceTypeApple         = "APPLE"
	PurchaseSourceTypeReseller      = "RESELLER"
	PurchaseSourceTypeManuallyAdded = "MANUALLY_ADDED"
)

// Values of an organization device's assignment status
// (DeviceAttributes.Status), as accepted by filter[status].
const (
	DeviceStatusAssigned   = "ASSIGNED"
	DeviceStatusUnassigned = "UNASSIGNED"
)

// DeviceFilter narrows GET /v1/orgDevices (Apple Business API 2.7+ / Apple
// School Manager API 1.8+, added 2026-10-29). The zero value applies no
// filter.
//
// Each non-empty slice is sent as one comma-separated parameter, as the API
// documents. Empty strings are skipped, and a value must not itself contain a
// comma. Values are passed through unchanged, so values Apple adds later work
// without an SDK update. Use Query to build the url.Values for List,
// ListFiltered, or applebusiness.ListSeq.
type DeviceFilter struct {
	SerialNumbers       []string // filter[serialNumber]
	OrderNumbers        []string // filter[orderNumber]
	ProductFamilies     []string // filter[productFamily]: ProductFamily* values
	PurchaseSourceTypes []string // filter[purchaseSourceType]: PurchaseSourceType* values
	Statuses            []string // filter[status]: DeviceStatusAssigned / DeviceStatusUnassigned

	AddedToOrgDateTime TimeFilter // filter[addedToOrgDateTime] and its [GT]/[GTE]/[LT]/[LTE] forms
	OrderDateTime      TimeFilter // filter[orderDateTime] and its [GT]/[GTE]/[LT]/[LTE] forms
}

// TimeFilter filters on a date-time attribute of a device. Zero times are
// omitted. Times are sent in UTC as RFC 3339 (ISO 8601) with second
// precision, e.g. 2025-01-01T00:00:00Z.
type TimeFilter struct {
	// Equal is sent as filter[<attribute>] (comma-separated), which Apple
	// documents as filtering by the given date and time.
	Equal []time.Time
	GT    time.Time // filter[<attribute>][GT]: after
	GTE   time.Time // filter[<attribute>][GTE]: at or after
	LT    time.Time // filter[<attribute>][LT]: before
	LTE   time.Time // filter[<attribute>][LTE]: at or before
}

// Query returns a new url.Values holding base's parameters (for example limit
// or fields[orgDevices]) plus the filter's. base may be nil and is not
// modified. A non-empty filter field replaces the same-named parameter in base.
func (f DeviceFilter) Query(base url.Values) url.Values {
	q := cloneValues(base)
	setFilterList(q, "filter[serialNumber]", f.SerialNumbers)
	setFilterList(q, "filter[orderNumber]", f.OrderNumbers)
	setFilterList(q, "filter[productFamily]", f.ProductFamilies)
	setFilterList(q, "filter[purchaseSourceType]", f.PurchaseSourceTypes)
	setFilterList(q, "filter[status]", f.Statuses)
	f.AddedToOrgDateTime.apply(q, "addedToOrgDateTime")
	f.OrderDateTime.apply(q, "orderDateTime")
	return q
}

// ListFiltered returns the organization devices matching f (pagination
// handled automatically). q holds other query parameters such as limit and
// may be nil; it is not modified. To iterate lazily instead, pass f.Query(q)
// to applebusiness.ListSeq[DeviceAttributes] with the path "/v1/orgDevices".
func (s *Service) ListFiltered(ctx context.Context, f DeviceFilter, q url.Values) ([]Device, error) {
	return applebusiness.List[DeviceAttributes](ctx, s.c, "/v1/orgDevices", f.Query(q))
}

// BoolFilter filters on a Boolean attribute. The zero value applies no filter.
type BoolFilter string

// Values of BoolFilter.
const (
	FilterTrue  BoolFilter = "true"
	FilterFalse BoolFilter = "false"
)

// VersionFilter filters on a version string such as an OS or app version
// (e.g. "26.1"). Empty strings are omitted. Apple compares the values; the
// SDK sends them unchanged.
type VersionFilter struct {
	Equal []string // filter[<attribute>] (comma-separated)
	GT    string   // filter[<attribute>][GT]: greater than
	GTE   string   // filter[<attribute>][GTE]: greater than or equal to
	LT    string   // filter[<attribute>][LT]: less than
	LTE   string   // filter[<attribute>][LTE]: less than or equal to
}

// CapacityFilter filters on a storage capacity in bytes. Zero values are
// omitted, so use GTE 1 rather than GT 0.
type CapacityFilter struct {
	Equal []int64 // filter[<attribute>] (comma-separated)
	GT    int64   // filter[<attribute>][GT]: greater than
	GTE   int64   // filter[<attribute>][GTE]: greater than or equal to
	LT    int64   // filter[<attribute>][LT]: less than
	LTE   int64   // filter[<attribute>][LTE]: less than or equal to
}

// apply は filter[<attr>] と範囲指定 filter[<attr>][GT|GTE|LT|LTE] を q に設定する。
func (t TimeFilter) apply(q url.Values, attr string) {
	eq := make([]string, 0, len(t.Equal))
	for _, v := range t.Equal {
		eq = append(eq, filterTimeString(v))
	}
	setRange(q, attr, eq, filterTimeString(t.GT), filterTimeString(t.GTE), filterTimeString(t.LT), filterTimeString(t.LTE))
}

func (v VersionFilter) apply(q url.Values, attr string) {
	setRange(q, attr, v.Equal, v.GT, v.GTE, v.LT, v.LTE)
}

func (c CapacityFilter) apply(q url.Values, attr string) {
	eq := make([]string, 0, len(c.Equal))
	for _, v := range c.Equal {
		eq = append(eq, capacityString(v))
	}
	setRange(q, attr, eq, capacityString(c.GT), capacityString(c.GTE), capacityString(c.LT), capacityString(c.LTE))
}

func (b BoolFilter) apply(q url.Values, key string) {
	if b != "" {
		q.Set(key, string(b))
	}
}

// setRange は filter[<attr>]（空文字列を除いてカンマ区切り）と、空でない範囲指定
// filter[<attr>][GT|GTE|LT|LTE] を q に設定する。
func setRange(q url.Values, attr string, eq []string, gt, gte, lt, lte string) {
	key := "filter[" + attr + "]"
	setFilterList(q, key, eq)
	for _, op := range []struct{ suffix, v string }{{"[GT]", gt}, {"[GTE]", gte}, {"[LT]", lt}, {"[LTE]", lte}} {
		if op.v != "" {
			q.Set(key+op.suffix, op.v)
		}
	}
}

// cloneValues は base の複製を返す（base は nil でもよく、変更しない）。
func cloneValues(base url.Values) url.Values {
	q := make(url.Values, len(base)+8)
	for k, v := range base {
		q[k] = append([]string(nil), v...)
	}
	return q
}

// setFilterList は空文字列を除いた値をカンマ区切りで 1 つのパラメータに設定する。
// 値が 1 つも無ければ何もしない（base の同名パラメータは残る）。
func setFilterList(q url.Values, key string, vals []string) {
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		if v != "" {
			out = append(out, v)
		}
	}
	if len(out) > 0 {
		q.Set(key, strings.Join(out, ","))
	}
}

// filterTimeString は UTC の RFC 3339（秒精度）を返す。ゼロ値は空文字列（送らない）。
func filterTimeString(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// capacityString は 10 進の文字列を返す。0 は空文字列（送らない）。
func capacityString(n int64) string {
	if n == 0 {
		return ""
	}
	return strconv.FormatInt(n, 10)
}
