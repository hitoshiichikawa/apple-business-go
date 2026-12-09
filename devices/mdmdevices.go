package devices

import (
	"context"
	"net/url"
	"strings"

	"github.com/hitoshiichikawa/apple-business-go/applebusiness"
)

// Values of the product family of a device enrolled in Apple's built-in device
// management service (MdmDeviceAttributes.ProductFamily), as accepted by
// filter[productFamily] on GET /v1/mdmDevices (API 2.9+). This spelling differs
// from both ProductFamily* (organization devices) and MdmProductFamily*
// (device management services).
const (
	MdmDeviceProductFamilyUnknown = "PRODUCT_FAMILY_UNKNOWN"
	MdmDeviceProductFamilyIPad    = "PRODUCT_FAMILY_IPAD"
	MdmDeviceProductFamilyIPod    = "PRODUCT_FAMILY_IPOD"
	MdmDeviceProductFamilyIPhone  = "PRODUCT_FAMILY_IPHONE"
	MdmDeviceProductFamilyAppleTV = "PRODUCT_FAMILY_APPLE_TV"
	MdmDeviceProductFamilyMac     = "PRODUCT_FAMILY_MAC"
	MdmDeviceProductFamilyWatch   = "PRODUCT_FAMILY_WATCH"
	MdmDeviceProductFamilyVision  = "PRODUCT_FAMILY_VISION"
)

// Values of Platform, as accepted by filter[platform] on GET /v1/mdmDevices
// (API 2.9+). MdmDeviceDetailAttributes.Platform does not use these values.
const (
	PlatformMacOS    = "PLATFORM_MACOS"
	PlatformIOS      = "PLATFORM_IOS"
	PlatformTVOS     = "PLATFORM_TVOS"
	PlatformVisionOS = "PLATFORM_VISIONOS"
)

// Values accepted by filter[enrollmentType] on GET /v1/mdmDevices (API 2.9+).
// They are case-sensitive; Apple lists them without describing them.
const (
	EnrollmentTypeORGO   = "ORGO"
	EnrollmentTypeUAORGO = "UAORGO"
	EnrollmentTypeBYOD   = "BYOD"
)

// The attributes Apple documents for fields[mdmDevices] and
// fields[mdmDeviceDetails] (API 2.9). Listing fields returns only the listed
// attributes, so the SDK sends every documented one when it has to name a
// field that is not returned by default. "details" is the relationship.
var (
	mdmDeviceFields = []string{
		"serialNumber", "deviceName", "productFamily", "enrolledUserId", "details",
		"model", "deviceCapacity", "installedAppCount",
	}
	mdmDeviceDetailFields = []string{
		"serialNumber", "deviceName", "deviceModel", "osVersion", "platform", "imei", "meid",
		"wifiMacAddress", "bluetoothMacAddress", "ethernetMacAddress", "lastCheckInDateTime",
		"isFirewallEnabled", "isFileVaultEnabled", "storageFreeCapacity", "storageTotalCapacity",
		"deviceLockStatus", "deviceEraseStatus", "lostModeStatus", "udid", "buildVersion",
		"isSupervised", "isAppleSilicon", "isMultiUser", "isSystemIntegrityProtectionEnabled",
		"isUserApprovedMdm", "isDeclarativeManagementEnabled", "lastEnrollment",
		"deviceCapacityInBytes", "availableDeviceCapacityInBytes", "installedApps",
	}
)

// MdmDeviceFilter narrows GET /v1/mdmDevices, the devices enrolled in Apple's
// built-in device management service (Apple Business API 2.9+, added
// 2026-12-08). The zero value applies no filter. Use Query to build the
// url.Values for ListMdmDevices, ListMdmDevicesFiltered, or
// applebusiness.ListSeq.
//
// Each non-empty slice is sent as one comma-separated parameter. Empty strings
// are skipped and values are passed through unchanged. A value must not itself
// contain a comma: on a real tenant filter[model]=iPhone14,4 matched no device,
// although devices with that model identifier were enrolled.
//
// On a real tenant (2026-12-09), filters on values the device reports, such as
// IsSupervised, OSVersion, LastCheckIn and DeviceCapacityInBytes, matched only
// the devices that had checked in recently (3 of 9). The other devices were
// left out even though their details held matching values. Filters on
// SerialNumbers, Platforms, EnrollmentTypes and DeviceCapacities matched every
// enrolled device. Do not treat a filtered list as complete for those
// attributes.
type MdmDeviceFilter struct {
	SerialNumbers    []string // filter[serialNumber]
	DeviceNames      []string // filter[deviceName]
	ProductFamilies  []string // filter[productFamily]: MdmDeviceProductFamily* values
	ModelNames       []string // filter[modelName]: marketing model name
	Models           []string // filter[model]: model identifier (see the comma caveat above)
	Platforms        []string // filter[platform]: Platform* values
	DeviceCapacities []string // filter[deviceCapacity]: as in MdmDeviceAttributes.DeviceCapacity, e.g. "128GB"
	EnrollmentTypes  []string // filter[enrollmentType]: EnrollmentType* values
	UDIDs            []string // filter[udid]
	BuildVersions    []string // filter[buildVersion]

	OSVersion          VersionFilter // filter[osVersion] and its [GT]/[GTE]/[LT]/[LTE] forms
	OSVersionIsRelease BoolFilter    // filter[osVersionIsRelease]

	IsSupervised                       BoolFilter // filter[isSupervised]
	IsAppleSilicon                     BoolFilter // filter[isAppleSilicon]
	IsMultiUser                        BoolFilter // filter[isMultiUser]
	IsSystemIntegrityProtectionEnabled BoolFilter // filter[isSystemIntegrityProtectionEnabled]
	IsFirewallEnabled                  BoolFilter // filter[isFirewallEnabled]
	IsFileVaultEnabled                 BoolFilter // filter[isFileVaultEnabled]

	LastCheckIn    TimeFilter // filter[lastCheckIn] and its range forms
	LastEnrollment TimeFilter // filter[lastEnrollment] and its range forms

	AvailableDeviceCapacityInBytes CapacityFilter // filter[availableDeviceCapacityInBytes] and its range forms
	DeviceCapacityInBytes          CapacityFilter // filter[deviceCapacityInBytes] and its range forms

	// Installed apps: a device matches when one of its apps does.
	BundleIDs  []string      // filter[bundleId]
	AppNames   []string      // filter[appName]
	AppVersion VersionFilter // filter[appVersion] and its range forms

	// IncludeInstalledAppCount also returns MdmDeviceAttributes.InstalledAppCount.
	// It adds installedAppCount to fields[mdmDevices]; when the base query has
	// no fields[mdmDevices], every attribute documented for API 2.9 is listed
	// as well, so attributes Apple adds later are not returned until the SDK
	// lists them.
	IncludeInstalledAppCount bool
}

// Query returns a new url.Values holding base's parameters (for example limit)
// plus the filter's. base may be nil and is not modified. A non-empty filter
// field replaces the same-named parameter in base.
func (f MdmDeviceFilter) Query(base url.Values) url.Values {
	q := cloneValues(base)
	for key, vals := range f.lists() {
		setFilterList(q, key, vals)
	}
	for key, v := range f.bools() {
		v.apply(q, key)
	}
	f.OSVersion.apply(q, "osVersion")
	f.AppVersion.apply(q, "appVersion")
	f.LastCheckIn.apply(q, "lastCheckIn")
	f.LastEnrollment.apply(q, "lastEnrollment")
	f.AvailableDeviceCapacityInBytes.apply(q, "availableDeviceCapacityInBytes")
	f.DeviceCapacityInBytes.apply(q, "deviceCapacityInBytes")
	if f.IncludeInstalledAppCount {
		includeField(q, "fields[mdmDevices]", "installedAppCount", mdmDeviceFields)
	}
	return q
}

func (f MdmDeviceFilter) lists() map[string][]string {
	return map[string][]string{
		"filter[serialNumber]":   f.SerialNumbers,
		"filter[deviceName]":     f.DeviceNames,
		"filter[productFamily]":  f.ProductFamilies,
		"filter[modelName]":      f.ModelNames,
		"filter[model]":          f.Models,
		"filter[platform]":       f.Platforms,
		"filter[deviceCapacity]": f.DeviceCapacities,
		"filter[enrollmentType]": f.EnrollmentTypes,
		"filter[udid]":           f.UDIDs,
		"filter[buildVersion]":   f.BuildVersions,
		"filter[bundleId]":       f.BundleIDs,
		"filter[appName]":        f.AppNames,
	}
}

func (f MdmDeviceFilter) bools() map[string]BoolFilter {
	return map[string]BoolFilter{
		"filter[osVersionIsRelease]":                 f.OSVersionIsRelease,
		"filter[isSupervised]":                       f.IsSupervised,
		"filter[isAppleSilicon]":                     f.IsAppleSilicon,
		"filter[isMultiUser]":                        f.IsMultiUser,
		"filter[isSystemIntegrityProtectionEnabled]": f.IsSystemIntegrityProtectionEnabled,
		"filter[isFirewallEnabled]":                  f.IsFirewallEnabled,
		"filter[isFileVaultEnabled]":                 f.IsFileVaultEnabled,
	}
}

// ListMdmDevicesFiltered returns the devices enrolled in Apple's built-in
// device management service that match f (API 2.9+, pagination handled
// automatically). q holds other query parameters such as limit and may be nil;
// it is not modified. To iterate lazily instead, pass f.Query(q) to
// applebusiness.ListSeq[MdmDeviceAttributes] with the path "/v1/mdmDevices".
// See MdmDeviceFilter for the filters that can leave out matching devices.
func (s *Service) ListMdmDevicesFiltered(ctx context.Context, f MdmDeviceFilter, q url.Values) ([]MdmDevice, error) {
	return applebusiness.List[MdmDeviceAttributes](ctx, s.c, "/v1/mdmDevices", f.Query(q))
}

// MdmDeviceDetailsWithInstalledApps is MdmDeviceDetails that also returns the
// device's installed apps (MdmDeviceDetailAttributes.InstalledApps, up to 100;
// API 2.9+). Apple returns installedApps only when it is listed in
// fields[mdmDeviceDetails], which returns only the listed attributes, so this
// requests every attribute documented for API 2.9. Attributes Apple adds later
// are not returned until the SDK lists them; use MdmDeviceDetails for those.
func (s *Service) MdmDeviceDetailsWithInstalledApps(ctx context.Context, id string) (*MdmDeviceDetail, error) {
	q := url.Values{"fields[mdmDeviceDetails]": {strings.Join(mdmDeviceDetailFields, ",")}}
	return applebusiness.Get[MdmDeviceDetailAttributes](ctx, s.c, "/v1/mdmDevices/"+url.PathEscape(id)+"/details?"+q.Encode())
}

// includeField は fields[...] に field を加える。q に fields[...] が無ければ all を
// 指定する（fields を指定すると、指定した属性だけが返るため）。すでにあれば何もしない。
func includeField(q url.Values, key, field string, all []string) {
	cur := strings.Join(q[key], ",")
	if cur == "" {
		q.Set(key, strings.Join(all, ","))
		return
	}
	for _, f := range strings.Split(cur, ",") {
		if f == field {
			return
		}
	}
	q.Set(key, cur+","+field)
}
