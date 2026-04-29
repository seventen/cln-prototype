package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

type KioskIdentity struct {
	KioskURL     string `json:"kioskURL"`
	LocationCode int    `json:"locationCode"`
}

func readKioskIdentity(ctx context.Context, endpoint string) (KioskIdentity, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return KioskIdentity{}, err
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return KioskIdentity{}, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return KioskIdentity{}, fmt.Errorf("unexpected status %d from LockerServer3", response.StatusCode)
	}

	var identity KioskIdentity
	if err := json.NewDecoder(response.Body).Decode(&identity); err != nil {
		return KioskIdentity{}, err
	}

	if err := validateKioskIdentity(identity); err != nil {
		return KioskIdentity{}, err
	}

	return identity, nil
}

func mockKioskIdentity() (KioskIdentity, error) {
	identity := KioskIdentity{
		KioskURL:     "https://example.myturn.com/library",
		LocationCode: 5847,
	}

	if err := validateKioskIdentity(identity); err != nil {
		return KioskIdentity{}, err
	}

	return identity, nil
}

func validateKioskIdentity(identity KioskIdentity) error {
	if identity.KioskURL == "" {
		return fmt.Errorf("missing kioskURL")
	}
	if identity.LocationCode == 0 {
		return fmt.Errorf("missing locationCode")
	}
	return nil
}
