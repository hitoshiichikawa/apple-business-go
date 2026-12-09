package devices_test

import (
	"context"
	"fmt"
	"time"

	"github.com/hitoshiichikawa/apple-business-go/applebusiness"
	"github.com/hitoshiichikawa/apple-business-go/devices"
)

// List supervised iOS devices enrolled in Apple's built-in device management
// service that checked in during the last week, with their installed-app
// counts (Apple Business API 2.9+).
func ExampleService_ListMdmDevicesFiltered() {
	var c *applebusiness.Client // in practice, create this with applebusiness.NewClient
	svc := devices.New(c)
	list, err := svc.ListMdmDevicesFiltered(context.Background(), devices.MdmDeviceFilter{
		Platforms:                []string{devices.PlatformIOS},
		IsSupervised:             devices.FilterTrue,
		LastCheckIn:              devices.TimeFilter{GTE: time.Now().AddDate(0, 0, -7)},
		IncludeInstalledAppCount: true,
	}, nil)
	if err != nil {
		return
	}
	for _, d := range list {
		fmt.Println(d.Attributes.SerialNumber, d.Attributes.Model, d.Attributes.InstalledAppCount)
	}
}

// Find the devices that have an app installed, then read the device's apps.
func ExampleService_MdmDeviceDetailsWithInstalledApps() {
	var c *applebusiness.Client // in practice, create this with applebusiness.NewClient
	svc := devices.New(c)
	list, err := svc.ListMdmDevicesFiltered(context.Background(), devices.MdmDeviceFilter{
		BundleIDs: []string{"com.example.notes"},
	}, nil)
	if err != nil || len(list) == 0 {
		return
	}
	detail, err := svc.MdmDeviceDetailsWithInstalledApps(context.Background(), list[0].ID)
	if err != nil {
		return
	}
	for _, app := range detail.Attributes.InstalledApps {
		fmt.Println(app.BundleID, app.AppVersion, app.UpdateAvailable)
	}
}
