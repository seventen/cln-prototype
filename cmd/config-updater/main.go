package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type options struct {
	lockerEndpoint    string
	updatesEndpoint   string
	configEndpoint    string
	sessionJWT        string
	stubLatestVersion int
	configPath        string
	statePath         string
	useMockLocker     bool
}

func main() {
	opts := options{}

	flag.StringVar(&opts.lockerEndpoint, "locker-endpoint", "http://localhost:8100/identification", "local LockerServer3 identification endpoint")
	flag.StringVar(&opts.updatesEndpoint, "updates-endpoint", "https://api.example.com/api/v1/updates", "remote backend updates endpoint")
	flag.StringVar(&opts.configEndpoint, "config-endpoint", "https://api.example.com/api/v1/configs/latest", "remote backend config endpoint")
	flag.StringVar(&opts.sessionJWT, "session-jwt", "prototype-session-jwt", "session JWT used for backend authorization")
	flag.IntVar(&opts.stubLatestVersion, "stub-latest-version", defaultBackendStubConfigVersion, "latest config version returned by the backend stub")
	flag.StringVar(&opts.configPath, "config-path", "apps/touchscreen/public/config.json", "touchscreen config file path")
	flag.StringVar(&opts.statePath, "state-path", "", "local updater state file path; defaults to the config file directory")
	flag.BoolVar(&opts.useMockLocker, "mock-locker", false, "use sample kiosk identity instead of calling LockerServer3")
	flag.Parse()

	if opts.statePath == "" {
		opts.statePath = defaultStatePath(opts.configPath)
	}

	if err := run(opts); err != nil {
		fmt.Fprintf(os.Stderr, "Update failed: %v\n", err)
		os.Exit(1)
	}
}

func defaultStatePath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "config-updater-state.json")
}

func run(opts options) error {
	identity, err := loadKioskIdentity(opts)
	if err != nil {
		return err
	}

	fmt.Printf("Kiosk identity: locationCode=%d kioskURL=%s\n", identity.LocationCode, identity.KioskURL)

	configVersion, err := readConfigVersion(opts.configPath, opts.statePath)
	if err != nil {
		return fmt.Errorf("read config version: %w", err)
	}

	fmt.Printf("Current local config version: %d\n", configVersion)

	updatesRequest, err := buildBackendRequest(opts.updatesEndpoint, opts.sessionJWT)
	if err != nil {
		return fmt.Errorf("build updates request: %w", err)
	}

	updatesResponse, err := callBackendUpdates(updatesRequest, opts.stubLatestVersion)
	if err != nil {
		return fmt.Errorf("call updates endpoint: %w", err)
	}

	if updatesResponse.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected updates status code %d", updatesResponse.StatusCode)
	}

	latestConfigVersion := updatesResponse.Updates.Config.LatestVersion
	fmt.Printf("Latest remote config version: %d\n", latestConfigVersion)

	if latestConfigVersion <= configVersion {
		fmt.Println("Remote config is unchanged. No update needed.")
		return nil
	}

	configRequest, err := buildBackendRequest(opts.configEndpoint, opts.sessionJWT)
	if err != nil {
		return fmt.Errorf("build config request: %w", err)
	}

	configResponse, err := callBackendConfig(configRequest, identity, latestConfigVersion)
	if err != nil {
		return fmt.Errorf("call config endpoint: %w", err)
	}

	if configResponse.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected config status code %d", configResponse.StatusCode)
	}

	return applyConfigUpdate(opts, configResponse, configVersion, identity)
}

func loadKioskIdentity(opts options) (KioskIdentity, error) {
	if opts.useMockLocker {
		fmt.Println("Using mock LockerServer3 identity for local development.")
		identity, err := mockKioskIdentity()
		if err != nil {
			return KioskIdentity{}, fmt.Errorf("mock kiosk identity: %w", err)
		}
		return identity, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	identity, err := readKioskIdentity(ctx, opts.lockerEndpoint)
	if err != nil {
		return KioskIdentity{}, fmt.Errorf("read kiosk identity: %w", err)
	}

	return identity, nil
}
